// SPDX-License-Identifier: GPL-3.0-only
// Copyright © 2026 infraBuilder SASU and contributors

package engine

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"runtime/debug"
	"sort"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	v1 "github.com/google/go-containerregistry/pkg/v1"
	"github.com/google/go-containerregistry/pkg/v1/remote"
	"github.com/google/go-containerregistry/pkg/v1/types"
	"github.com/opencontainers/go-digest"

	spec "github.com/tobby-fetch/recipe-spec/recipe/v1alpha1"

	"github.com/tobby-fetch/tobby-fetch/internal/assurance"
	"github.com/tobby-fetch/tobby-fetch/internal/config"
	"github.com/tobby-fetch/tobby-fetch/internal/importer"
	"github.com/tobby-fetch/tobby-fetch/internal/logging"
	"github.com/tobby-fetch/tobby-fetch/internal/media"
	"github.com/tobby-fetch/tobby-fetch/internal/preflight"
	"github.com/tobby-fetch/tobby-fetch/internal/relocate"
	"github.com/tobby-fetch/tobby-fetch/internal/scan"
	"github.com/tobby-fetch/tobby-fetch/internal/sigverify"
	"github.com/tobby-fetch/tobby-fetch/internal/store"
	"github.com/tobby-fetch/tobby-fetch/internal/tasks"
	"github.com/tobby-fetch/tobby-fetch/internal/taxonomy"
)

// MetaStore extends the write surface with the bookkeeping the engine
// maintains: provenance (FR-045 groundwork) and the recipe graph
// (FR-044 reachability), implemented by the embedded store.
//
// PlanStore is embedded rather than optional so the FR-055 gate cannot
// be wired out by accident: an engine that could not read the store's
// size and free space would be an engine that starts transfers it cannot
// finish, and making that state unrepresentable is cheaper than a test
// that checks somebody remembered to call a setter.
type MetaStore interface {
	Store
	StoreReader
	PlanStore
	SetProvenance(repo string, p *store.Provenance) error
	PutRecipeRecord(r *store.RecipeRecord) error
	// Root and MediaID describe the store as a physical object, which is
	// what it becomes in mirror mode (FR-050): destination-side
	// verification re-hashes it file by file — a filesystem walk, not an
	// API call — and every log record of the operation names the medium
	// it was about (R-28).
	Root() string
	MediaID() string
	// RecipeRecords is the recipe graph: on a transported store it is the
	// authority on where each delivery landed, and the only place the
	// producing instance's relocated paths are written down (FR-054).
	RecipeRecords() ([]store.RecipeRecord, error)
}

// Meters are the engine's observability hooks (NFR-008: the parallelism
// bound is visible in metrics; FR-091). Nil funcs are skipped — the
// engine never depends on the metrics library.
type Meters struct {
	TransferStarted func()
	TransferDone    func()
	BytesMoved      func(int64)

	// Promotion counters (FR-013, FR-028, FR-091). PushSkipped is the one
	// worth watching on a continuous promotion service: a healthy steady
	// state is almost entirely skips, and a sudden run of PushDone without
	// a matching change upstream is how a destination that keeps losing
	// content announces itself.
	PushDone    func()
	PushSkipped func()
	PushedBytes func(int64)
	PushRefused func(code string)
}

// Engine turns a Retriever into verified content in the local store: the
// milestone-3 core. One Engine serves the whole instance; each triggered
// synchronization is a tracked task (FR-014).
type Engine struct {
	store   MetaStore
	remotes *Remotes
	trust   *TrustPolicy
	dest    *Destination
	source  string
	base    string
	cfg     config.Sync
	meters  Meters
	// media writes the transport medium's manifest at the end of a run
	// (FR-054); nil outside mirror mode.
	media MediaManifestWriter
	// planner is the FR-055 pre-flight and the R-04 plan mode. It is
	// built with the engine, from the same store, so there is no wiring
	// step to forget and no nil to guard against on the gate path.
	planner *Planner
	// prune is what an unqualified trigger does about content the
	// resolved Retriever no longer references (FR-045). The per-run
	// decision lives on the task; this is only the default the surfaces
	// offer and report.
	prune bool
	// zone is the identity of the zone this instance serves and imports
	// media for (FR-052); empty on a source-side instance, which decides
	// nothing about a medium.
	zone string
	// imports is the per-zone freshness register (R-28), held in the
	// INSTANCE state directory and never on the medium.
	imports *media.Imports
	// scan is vulnerability scanning at retrieval (FR-031, FR-032); its
	// zero value scans nothing (no Scanner installed).
	scan ScanSettings
	// zoneThresholdSet remembers whether the last served Retriever posed
	// a scan threshold, which makes the policy blocking for its zone.
	zoneThresholdSet atomic.Bool
	// zoneExceptions holds the exceptions of the last served Retriever,
	// for the effective policy view and the exception gauge (R-15); nil
	// until a Retriever has been served.
	zoneExceptions atomic.Pointer[[]scan.Exception]
	// verdicts receives every verification report this engine produces,
	// whichever surface asked for one — the serving gate of FR-054 is
	// built on it (internal/mediagate). Nil on an instance that serves
	// no medium.
	verdicts func(*media.Report)
}

// New assembles the engine.
func New(st MetaStore, remotes *Remotes, trust *TrustPolicy, retrieverSource, basePrefix string, cfg config.Sync) *Engine {
	e := &Engine{store: st, remotes: remotes, trust: trust, source: retrieverSource, base: basePrefix, cfg: cfg}
	e.planner = NewPlanner(st, remotes, trust, retrieverSource, PlanConfig{BasePrefix: basePrefix})
	return e
}

// SetPreflight refines the pre-flight parameters with the instance's own
// (FR-055 safety margin, FR-001 mode). Not calling it leaves the engine
// on the defaults, which is the secure position: the margin applies, the
// gate is armed.
func (e *Engine) SetPreflight(mode string, pf config.Preflight) {
	e.planner.cfg.Mode = mode
	e.planner.cfg.MarginPercent = pf.SafetyMarginPercent
	e.planner.cfg.MarginDisabled = pf.Disabled
}

// Planner exposes the plan engine to the surfaces that report one (the
// CLI, the API and the UI), so they run the same computation the gate
// runs rather than a second one that could disagree with it.
func (e *Engine) Planner() *Planner { return e.planner }

// SetMeters installs the observability hooks.
func (e *Engine) SetMeters(m Meters) { e.meters = m }

// SetDestination installs the promotion target (FR-013). A nil
// destination is the default and means this instance fetches into its own
// store and stops there — the mirror-mode behaviour, and the passthrough
// behaviour before a destination is configured.
//
// It is a setter rather than a constructor argument for the same reason
// SetMeters is: an engine without a destination is a complete engine, and
// every existing caller that never promotes should keep reading as one
// that never promotes.
func (e *Engine) SetDestination(d *Destination) {
	e.dest = d
	e.planner.SetDestination(d)
}

// Destination reports the configured promotion target, for the surfaces
// that show where this instance pushes to (FR-035 mapping, FR-065).
func (e *Engine) Destination() *Destination { return e.dest }

// MediaManifestWriter writes the media manifest into the transportable
// store at the end of a synchronization (FR-054), given the zone the
// medium is addressed to, the run that produced it, and the instant the
// Retriever was resolved — the freshness instant of R-28.
//
// A function rather than an interface, and installed rather than
// constructed in: mirror mode is the only mode whose store IS a medium,
// and an engine with no writer installed is a complete engine, exactly
// like an engine with no destination.
type MediaManifestWriter func(ctx context.Context, zone, runID string, resolvedAt time.Time) error

// SetMediaManifest installs the end-of-run media manifest writer.
//
// Nil — the default — is the passthrough behaviour: that store is not a
// transport medium, it is a cache in front of a destination registry, and
// inventorying it every cycle would cost real time for a document nobody
// would carry anywhere.
func (e *Engine) SetMediaManifest(w MediaManifestWriter) { e.media = w }

// Source reports the configured retriever source (FR-010: shown in the
// UI and the API).
func (e *Engine) Source() string { return e.source }

// RelaxedScopes surfaces the declared allowUnsigned scopes (banner).
func (e *Engine) RelaxedScopes() []string { return e.trust.RelaxedScopes() }

// Runner returns the task runner for tasks.TypeSync. The runner works
// on its own task clone, wrapped in a taskSink so every mutation and
// its save() run under one lock (B-016).
func (e *Engine) Runner() tasks.Runner {
	return func(ctx context.Context, t *tasks.Task, logger *slog.Logger, save func()) error {
		return e.run(ctx, newTaskSink(t, save), logger)
	}
}

// run is one synchronization: load and validate the Retriever, resolve
// every entry from its cookbook, verify, fetch, record. Failures are
// isolated per item (§12.3 point 4: fail closed, per item, reported);
// only a Retriever that cannot be loaded fails the task as a whole.
func (e *Engine) run(ctx context.Context, sink *taskSink, logger *slog.Logger) error {
	retr, err := LoadRetriever(ctx, e.remotes, e.source)
	if err != nil {
		return e.mapError(err, e.source)
	}
	zone := retr.Metadata.Name
	// The zone's scan policy (RECIPE-SPEC §10.4): its threshold and
	// exceptions refine the instance's for every recipe of this run.
	zonePol := zonePolicyOf(retr.Spec.ScanPolicy)
	e.zoneThresholdSet.Store(zonePol.threshold != nil)
	zoneExceptions := append([]scan.Exception(nil), zonePol.exceptions...)
	e.zoneExceptions.Store(&zoneExceptions)
	// A v1alpha1 Retriever may declare an exception without expiry: it is
	// applied, and stated as unbounded wherever it shows (R-15).
	for _, ex := range zoneExceptions {
		if ex.Unbounded() {
			logger.LogAttrs(ctx, slog.LevelWarn, "Retriever scan exception without expiry: applied, unbounded",
				slog.String("id", ex.ID), slog.String("zone", retr.Metadata.Name),
				slog.String("code", string(taxonomy.CodeScanExceptionUnbounded)),
				slog.String("requirement", "FR-031/R-15"))
		}
	}
	// The instant this run resolved its Retriever. It dates the DELIVERY,
	// which is what the destination's freshness guard compares against
	// (R-28) — not the moment the bookkeeping was written, which would
	// drift with the size of the transfer.
	resolvedAt := time.Now().UTC()
	logger.LogAttrs(ctx, slog.LevelInfo, "retriever loaded",
		slog.String("source", e.source), slog.String("zone", zone),
		slog.Int("recipes", len(retr.Spec.Recipes)))

	// FR-055: does it fit, and will it go through — decided BEFORE the
	// first byte moves, because that is the only moment at which the
	// answer is worth anything. A refusal fails the whole task rather
	// than an item: there is nothing partial about "the volume cannot
	// hold this".
	if err := e.preflightGate(ctx, logger); err != nil {
		return err
	}
	sink.update(func(t *tasks.Task) bool {
		// A resumed task's resolution report is rebuilt from scratch: the
		// rows describe THIS run's decisions.
		t.Resolutions = nil
		return true
	})

	resolved := newResolvedRecipes()
	for i := range retr.Spec.Recipes {
		entry := &retr.Spec.Recipes[i]
		cookbookRef := entry.Cookbook
		if cookbookRef == "" {
			cookbookRef = retr.Spec.Cookbook
		}
		e.syncRecipe(ctx, sink, logger, cookbookRef, entry, zone, zonePol, resolved)
	}

	// Prune last, and only here (FR-045). It is the only scope that knows
	// the WHOLE resolved Retriever — one entry cannot tell whether content
	// it does not reference is still referenced by another — and it must
	// come after every graph entry has been recorded, or reachability
	// would be computed against a graph the run has not finished writing.
	//
	// It must also stay the LAST mutation of the run: FR-054 requires the
	// media manifest to describe the store after any prune, so whatever
	// writes that manifest belongs below this call, never above it.
	if sink.prune() {
		e.pruneToRetriever(ctx, sink, logger, resolved)
	}

	// FR-054: in mirror mode the store IS the transport medium, so every
	// synchronization that produced it ends by writing the media manifest
	// — after the content, and after any prune (FR-045), so the inventory
	// describes what the medium finally holds.
	//
	// Unlike a per-item failure this one fails the task: a medium without
	// a manifest is refused whole on the destination side (R-19), so
	// reporting the run as successful would promise a delivery that
	// cannot be delivered.
	if e.media != nil {
		if err := e.media(ctx, zone, sink.runID(), resolvedAt); err != nil {
			logger.LogAttrs(ctx, slog.LevelError, "media manifest not written",
				slog.String("zone", zone), slog.String("error", err.Error()))
			return e.mapError(err, zone)
		}
		logger.LogAttrs(ctx, slog.LevelInfo, "media manifest written",
			slog.String("zone", zone), slog.Time("resolved_at", resolvedAt))
	}
	return nil
}

// syncRecipe resolves, verifies and fetches one Retriever entry. Failures
// land on the entry's items; other entries continue.
func (e *Engine) syncRecipe(ctx context.Context, sink *taskSink, logger *slog.Logger, cookbookRef string, entry *spec.RecipeSelector, zone string, zonePol zonePolicy, resolved *resolvedRecipes) {
	logger = logger.With(slog.String("recipe", entry.Name))
	cb := NewCookbook(e.remotes, cookbookRef)

	fail := func(itemName string, err error) {
		// The run is no longer complete, and prune reads that: content of
		// an entry that failed to resolve is indistinguishable from
		// content the Retriever dropped (FR-045).
		resolved.failed()
		te := tasks.FromTaxonomy(e.mapError(err, entry.Name))
		sink.update(func(t *tasks.Task) bool {
			item := itemFor(t, itemName)
			item.Status = tasks.StatusFailed
			item.Error = te
			return true
		})
		logger.LogAttrs(ctx, slog.LevelWarn, "recipe entry failed",
			slog.String("item", itemName), slog.String("error", err.Error()))
	}

	// FR-021: resolve the entry's version expression against the cookbook.
	versions, err := cb.Versions(ctx, entry.Name)
	if err != nil {
		fail(entry.Name, err)
		return
	}
	tag, err := ResolveVersion(entry.Version, versions)
	if err != nil {
		fail(entry.Name, err)
		return
	}
	rid := entry.Name + "@" + tag

	// §12.3 order: fetch the manifest, verify the signature over its
	// digest, only then read the document.
	fetched, err := cb.FetchArtifact(ctx, entry.Name, tag)
	if err != nil {
		fail(rid, err)
		return
	}
	nominalRepo := fetched.NominalRepo
	// Trust scopes match the CANONICAL nominal repository (Docker Hub
	// aliases folded, ports folded per ADR-0013) — the documented pattern
	// space, invariant across cascade hops (FR-036: trust follows the
	// nominal ref, never the endpoint).
	trustRepo, err := nominalRepoOf(cookbookRef, entry.Name)
	if err != nil {
		fail(rid, err)
		return
	}
	decision := e.trust.Decide(trustRepo)
	verified, scopeName, err := e.verifyRecipe(ctx, fetched, decision)
	if err != nil {
		fail(rid, err)
		return
	}
	if err := cb.LoadDocument(ctx, fetched, entry.Name); err != nil {
		fail(rid, err)
		return
	}
	recipe := fetched.Recipe

	sink.update(func(t *tasks.Task) bool {
		t.Resolutions = append(t.Resolutions, tasks.Resolution{
			Recipe: rid, Requested: entry.Version, Resolved: tag,
			Digest: fetched.ManifestDigest, TrustScope: scopeName,
		})
		return true
	})
	// FR-037 (R-22): content admitted under a relaxed scope carries the
	// reduced-assurance marker on every surface — the log records from
	// here on (a field present only on reduced assurance), and the task
	// items of this recipe, which the deferred pass below stamps once
	// they all exist (they are created as the run goes).
	marker := assurance.ForAdmission(verified, scopeName)
	logger = withAssurance(logger, marker)
	if marker != nil {
		stamp := func() { sink.update(func(t *tasks.Task) bool { return stampAssurance(t, rid, marker) }) }
		stamp()
		defer stamp()
	}
	logger.LogAttrs(ctx, slog.LevelInfo, "recipe verified",
		slog.String("digest", fetched.ManifestDigest),
		slog.Bool("signature_verified", verified),
		slog.String("trust_scope", scopeName))

	// Ingredients: bounded parallelism (NFR-008), per-item isolation.
	sem := make(chan struct{}, max(1, e.cfg.Parallelism))
	var wg sync.WaitGroup
	records := make([]store.IngredientRecord, len(recipe.Spec.Ingredients))
	// notCopied holds, per ingredient, the upstream signature artifacts
	// that did not reach the store (B-099), for the signature verdict to
	// carry onto the item and the report row.
	notCopied := make([][]string, len(recipe.Spec.Ingredients))
	for i := range recipe.Spec.Ingredients {
		ing := &recipe.Spec.Ingredients[i]
		itemName := rid + "/" + ing.Name
		settled := false
		sink.update(func(t *tasks.Task) bool {
			item := itemFor(t, itemName)
			if item.Status == tasks.StatusDone || item.Status == tasks.StatusSkipped {
				// Resumed task: settled items stay settled (FR-029).
				settled = true
				return false
			}
			item.Status = tasks.StatusRunning
			item.Digest = ing.Digest
			return true
		})
		if settled {
			// Still recompute the record row for the recipe graph.
			records[i] = e.ingredientRecord(ing)
			continue
		}

		wg.Add(1)
		sem <- struct{}{}
		go func(i int, ing *spec.Ingredient, itemName string) {
			defer wg.Done()
			defer func() { <-sem }()
			// Panic barrier (2026-08 robustness audit): the queue's own
			// recover covers the runner goroutine only — a panic here, in a
			// goroutine the engine spawned, would still kill the whole
			// long-lived process. Per-item isolation (§12.3 point 4)
			// extends to panics: the item fails with the internal code, the
			// stack goes to the task log, the other ingredients finish.
			defer func() {
				if r := recover(); r != nil {
					logger.LogAttrs(ctx, slog.LevelError, "ingredient synchronization panicked",
						slog.String("item", itemName),
						slog.String("panic", fmt.Sprint(r)),
						slog.String("stack", string(debug.Stack())))
					resolved.failed()
					sink.update(func(t *tasks.Task) bool {
						item := itemFor(t, itemName)
						item.Status = tasks.StatusFailed
						item.Error = tasks.FromTaxonomy(taxonomy.New(taxonomy.CodeInternal, nil))
						return true
					})
				}
			}()
			rec, res, nc, err := e.syncIngredient(ctx, sink, logger, ing, rid)
			if err == nil {
				// records and notCopied are written index-per-goroutine: no
				// two goroutines share a slot, so the slices need no lock
				// of their own.
				records[i] = rec
				notCopied[i] = nc
			}
			var te *taxonomy.Error
			if err != nil {
				// Both halves matter and they came from two branches: the
				// run is no longer complete, which prune reads (FR-045),
				// and the item needs its taxonomy error to carry a cause
				// (B-021).
				resolved.failed()
				te = e.mapError(err, ing.Ref)
			}
			sink.update(func(t *tasks.Task) bool {
				item := itemFor(t, itemName)
				if te != nil {
					item.Status = tasks.StatusFailed
					item.Error = tasks.FromTaxonomy(te)
				} else {
					t.Resolutions = append(t.Resolutions, res)
				}
				return true
			})
			if te != nil {
				// B-021: this path recorded the code on the item and said
				// nothing anywhere else — unlike "recipe entry failed"
				// above and "promotion refused" on the push side. Several
				// codes, TBY-SRV-001 first among them, answer "follow the
				// correlation identifier in the logs" (FR-090), which is
				// only an answer if a record exists to be found.
				logger.LogAttrs(ctx, slog.LevelWarn, "ingredient synchronization failed",
					slog.String("ingredient", ing.Name), slog.String("item", itemName),
					slog.String("digest", ing.Digest), slog.String("code", string(te.Code())),
					slog.String("error", err.Error()))
			}
		}(i, ing, itemName)
	}
	wg.Wait()

	// FR-033 (B-062): each ingredient's own signature, read in the local
	// store where it was just copied (§12.2). Recorded on every surface
	// and, by default, nothing more: the recipe signature verified above
	// pins every digest. Under trust.requireIngredientSignatures, an
	// ingredient without a verifiable one withholds the recipe whole
	// (R-19) — before it is scanned, stored, recorded or pushed.
	if refusals := e.checkFetchedSignatures(ctx, sink, logger, recipe, records, notCopied, rid); len(refusals) > 0 {
		resolved.failed()
		e.withholdRecipe(ctx, sink, logger, fetched, rid, refusals, withheldBySignatures)
		return
	}

	// FR-031: every image is scanned at retrieval — a declared container
	// image, and any ingredient whose content is one (ADR-0017) — in
	// passthrough as in mirror mode, and before anything of the recipe is
	// published anywhere. A refusal withholds the recipe whole (R-19
	// granularity): not stored as a cookbook entry, not recorded on the
	// medium, not pushed.
	system := recipe.Metadata.Name == scan.SystemRecipe && verified && scopeName == ""
	if refusals := e.scanRecipe(ctx, sink, logger, fetched, rid, zonePol, system); len(refusals) > 0 {
		resolved.failed()
		e.withholdRecipe(ctx, sink, logger, fetched, rid, refusals, withheldByScan)
		return
	}

	// The recipe artifact itself: stored with its signature so the local
	// store is a cookbook for the zone below (cascade; FR-034 groundwork).
	recipeItemName := rid + "/recipe"
	recipeSettled := false
	sink.update(func(t *tasks.Task) bool {
		item := itemFor(t, recipeItemName)
		if item.Status == tasks.StatusDone || item.Status == tasks.StatusSkipped {
			recipeSettled = true
			return false
		}
		item.Status = tasks.StatusRunning
		return true
	})
	if !recipeSettled {
		status, err := e.storeRecipeArtifact(ctx, fetched)
		if err != nil {
			resolved.failed()
			te := tasks.FromTaxonomy(e.mapError(err, rid))
			sink.update(func(t *tasks.Task) bool {
				item := itemFor(t, recipeItemName)
				item.Status = tasks.StatusFailed
				item.Error = te
				return true
			})
			return
		}
		sink.update(func(t *tasks.Task) bool {
			item := itemFor(t, recipeItemName)
			item.Status = tasks.StatusDone
			if status == string(importer.StatusUpToDate) {
				item.Status = tasks.StatusSkipped
			}
			item.Digest = fetched.ManifestDigest
			return true
		})
	}

	// Promotion (FR-013, FR-028, FR-034): the content is in the store,
	// verified and complete, so it can now cross into the destination
	// zone. It runs after the fetch and never during it — pushing an
	// ingredient the local store has not finished committing would put
	// content on the destination that this instance cannot prove it holds.
	e.promoteRecipe(ctx, sink, logger, fetched, rid, e.ownContent())

	// Record the graph: reachability for GC/prune (FR-044/FR-045), zone
	// identity and resolution timestamp for the milestone-5 media manifest
	// (FR-054), correlation for R-09.
	kept := records[:0]
	for i, r := range records {
		if r.Repo != "" {
			// What the recipe retained of an index, for the store
			// verification to tell a lost platform from an unselected one
			// (R-31). records is indexed like the recipe's ingredients.
			r.Children = e.retainedChildren(ctx, &recipe.Spec.Ingredients[i], r.Repo)
			kept = append(kept, r)
		}
	}
	// Where the artifact itself landed in this store. A reader of the
	// store — destination-side media verification above all (FR-054) —
	// cannot recompute it from the nominal repository, because the base
	// prefix belongs to this instance and not to the content.
	artifactRepo, err := relocate.PathWithBase(e.base, nominalRepo)
	if err != nil {
		artifactRepo = ""
	}
	if err := e.store.PutRecipeRecord(&store.RecipeRecord{
		Name: recipe.Metadata.Name, Version: recipe.Metadata.Version,
		CookbookRepo: nominalRepo, ArtifactRepo: artifactRepo, ArtifactTag: fetched.Tag,
		Digest: fetched.ManifestDigest,
		RunID:  sink.runID(), Zone: zone, ResolvedAt: time.Now().UTC(),
		Verified: verified, TrustScope: scopeName, Ingredients: kept,
	}); err != nil {
		fail(rid, err)
		return
	}
	// The entry resolved: its graph key is what prune keeps (FR-045). The
	// key is the RECORD's, not the Retriever entry's — a recipe may be
	// selected by a version expression and recorded under the concrete
	// version it resolved to, and prune joins on the recorded one.
	resolved.keep(recipe.Metadata.Name, recipe.Metadata.Version)
	e.refreshAfter(ctx, recipe)
}

// verifyRecipe applies FR-033: verify against the decision's key set;
// an unsigned recipe passes only inside a declared allowUnsigned scope.
func (e *Engine) verifyRecipe(ctx context.Context, f *FetchedRecipe, d Decision) (verified bool, scope string, err error) {
	src := e.remotes.Manifests(f.NominalRepo)
	if d.Keys != nil {
		_, err := sigverify.Verify(ctx, src, f.NominalRepo, f.ManifestDigest, d.Keys)
		if err == nil {
			return true, d.Scope, nil
		}
		if errors.Is(err, sigverify.ErrNoSignature) && d.AllowUnsigned {
			return false, d.Scope, nil
		}
		return false, d.Scope, refused(ctx, src, f.NominalRepo, f.ManifestDigest, d, err)
	}
	// B-068: with no key to try, allowUnsigned admits only a recipe that
	// carries no signature at all — the verdict a present signature gets
	// when keys apply and none verifies it.
	if d.AllowUnsigned && media.Unsigned(ctx, src, f.NominalRepo, f.ManifestDigest) {
		return false, d.Scope, nil
	}
	return false, d.Scope, noKeyRefusal(ctx, src, f.NominalRepo, f.ManifestDigest, f.NominalRepo+":"+f.Tag, d)
}

// syncIngredient fetches one ingredient by its pinned digest into its
// relocated repository (FR-035), with source substitution (FR-036),
// platform selection (FR-022), artifactType enforcement (§7.3), chart
// dependency verification (FR-024), and bounded retries (FR-029).
//
// notCopied lists the ingredient's upstream signature artifacts that did
// not reach the store (copyAttachedSignature); it blocks nothing here.
func (e *Engine) syncIngredient(ctx context.Context, sink *taskSink, logger *slog.Logger, ing *spec.Ingredient, rid string) (rec store.IngredientRecord, res tasks.Resolution, notCopied []string, err error) {
	logger = logger.With(slog.String("ingredient", ing.Name), slog.String("digest", ing.Digest))
	rec = e.ingredientRecord(ing)
	res = tasks.Resolution{
		Recipe: rid, Ingredient: ing.Name,
		Requested: ing.Version, Resolved: ing.Version, Digest: ing.Digest,
	}
	repo := rec.Repo

	effective, err := e.remotes.Effective(ing.Ref)
	if err != nil {
		return rec, res, nil, err
	}
	if effective != ing.Ref {
		res.Effective = effective
		logger.LogAttrs(ctx, slog.LevelInfo, "source substituted",
			slog.String("nominal", ing.Ref), slog.String("effective", effective))
	}

	// FR-026: per-digest status before any transfer.
	switch {
	case !e.store.HasManifest(ctx, repo, ing.Digest):
		res.Status = string(importer.StatusNew)
	default:
		if d, ok := e.store.ResolveTag(ctx, repo, ing.Version); ok && d == ing.Digest {
			res.Status = string(importer.StatusUpToDate)
			// B-081: same rule as the recipe artifact — a signature added
			// upstream to an unchanged digest still has to reach the store.
			notCopied = e.copyAttachedSignature(ctx, logger, ing.Ref, repo, ing.Digest)
			sink.update(func(t *tasks.Task) bool {
				itemFor(t, rid+"/"+ing.Name).Status = tasks.StatusSkipped
				return true
			})
			e.recordProvenance(repo, rid, sink.runID())
			return rec, res, notCopied, nil
		}
		res.Status = string(importer.StatusOutdated)
	}

	if e.meters.TransferStarted != nil {
		e.meters.TransferStarted()
		defer e.meters.TransferDone()
	}
	var transferred int64
	err = withRetries(ctx, e.cfg.Retries, func() error {
		n, err := e.transferIngredient(ctx, sink, ing, repo, rid)
		transferred += n
		return err
	})
	if e.meters.BytesMoved != nil && transferred > 0 {
		e.meters.BytesMoved(transferred)
	}
	if err != nil {
		return rec, res, nil, err
	}
	// Best effort: an ingredient may carry its own attached signature —
	// transfer tools MUST copy signature artifacts along (§12.2). What
	// could not be copied is recorded with the signature verdict (B-099).
	notCopied = e.copyAttachedSignature(ctx, logger, ing.Ref, repo, ing.Digest)
	e.recordProvenance(repo, rid, sink.runID())

	sink.update(func(t *tasks.Task) bool {
		item := itemFor(t, rid+"/"+ing.Name)
		item.Status = tasks.StatusDone
		item.SizeBytes = transferred
		return true
	})
	logger.LogAttrs(ctx, slog.LevelInfo, "ingredient synchronized",
		slog.String("repository", repo), slog.String("status", res.Status),
		slog.Int64("transferred_bytes", transferred))
	return rec, res, notCopied, nil
}

// transferIngredient performs the bit-exact copy of one ingredient.
func (e *Engine) transferIngredient(ctx context.Context, sink *taskSink, ing *spec.Ingredient, repo, rid string) (int64, error) {
	desc, err := e.remotes.Get(ctx, ing.Ref, ing.Digest)
	if err != nil {
		return 0, err
	}
	bl, err := e.blobsFor(ing.Ref, e.itemTracker(sink, rid+"/"+ing.Name))
	if err != nil {
		return 0, err
	}
	if desc.Digest.String() != ing.Digest {
		return 0, taxonomy.New(taxonomy.CodeDigestMismatch, taxonomy.Params{
			"reference": ing.Ref, "expected": ing.Digest, "actual": desc.Digest.String()})
	}

	// §7.3: an OCIArtifact declaring an artifactType only accepts content
	// of that type (anti tag-reuse / repository confusion).
	if ing.Kind == spec.IngredientOCIArtifact && ing.ArtifactType != "" {
		if got := artifactTypeOf(desc.Manifest); got != ing.ArtifactType {
			return 0, taxonomy.New(taxonomy.CodeArtifactType, taxonomy.Params{
				"reference": ing.Ref, "expected": ing.ArtifactType, "actual": got})
		}
	}

	if desc.MediaType.IsIndex() {
		selected, err := selectPlatforms(desc, ing)
		if err != nil {
			return 0, err
		}
		return copyIndexChildren(ctx, e.store, repo, ing.Version, desc, selected, bl)
	}

	img, err := desc.Image()
	if err != nil {
		return 0, err
	}
	if ing.Kind == spec.IngredientHelmChart {
		rows, err := importer.VerifyChart(img)
		if len(rows) > 0 {
			sink.update(func(t *tasks.Task) bool {
				t.ChartDependencies = append(t.ChartDependencies, rows...)
				return true
			})
		}
		if err != nil {
			return 0, err
		}
	}
	return copyImage(ctx, e.store, repo, ing.Version, img, bl)
}

// blobsFor builds the resumable-fetch context of one ingredient: the
// effective source repository (FR-036 substitution applied — the bytes
// come from the endpoint actually contacted, not from the nominal one)
// and the instance resumer.
func (e *Engine) blobsFor(nominalRef string, track func(string, int64, int64, bool, bool)) (blobs, error) {
	repo, _, err := e.remotes.Repository(nominalRef)
	if err != nil {
		return blobs{}, err
	}
	return blobs{src: repo, resumer: e.remotes.Resumer(), track: track}, nil
}

// itemTracker records per-blob progress on one task item and persists it.
// Ingredients are transferred concurrently (NFR-008), so every write goes
// through the task sink the rest of the run already uses (B-016).
func (e *Engine) itemTracker(sink *taskSink, itemName string) func(string, int64, int64, bool, bool) {
	return func(dgst string, received, total int64, resumed, done bool) {
		sink.update(func(t *tasks.Task) bool {
			item := itemFor(t, itemName)
			if done {
				item.TrackBlobDone(dgst)
			} else {
				item.TrackBlob(dgst, received, total, resumed, false)
			}
			return true
		})
	}
}

// selectPlatforms maps the ingredient's platforms field (FR-022,
// RECIPE-SPEC §7.1) onto index child digests. nil means every child
// (platforms absent: transfer everything, attestations included).
func selectPlatforms(desc *remote.Descriptor, ing *spec.Ingredient) (map[string]bool, error) {
	if len(ing.Platforms) == 0 {
		return nil, nil
	}
	idx, err := desc.ImageIndex()
	if err != nil {
		return nil, err
	}
	man, err := idx.IndexManifest()
	if err != nil {
		return nil, err
	}
	// The match is the format's rule, not a string comparison on rendered
	// labels (B-020): the variant is optional in the selector, and one
	// selector may legitimately match several children.
	matched := make(map[string]bool, len(ing.Platforms))
	selected := map[string]bool{}
	var available []string
	for i := range man.Manifests {
		child := &man.Manifests[i]
		if child.Platform == nil {
			continue
		}
		available = append(available, platformLabel(child.Platform.OS, child.Platform.Architecture, child.Platform.Variant))
		for _, want := range ing.Platforms {
			if !importer.MatchesPlatform(want, child.Platform.OS, child.Platform.Architecture, child.Platform.Variant) {
				continue
			}
			selected[child.Digest.String()] = true
			matched[want] = true
		}
	}
	var missing []string
	for _, want := range ing.Platforms {
		if !matched[want] {
			missing = append(missing, want)
		}
	}
	if len(missing) > 0 {
		sort.Strings(missing)
		sort.Strings(available)
		// A code of its own rather than the bare error this used to be
		// (R-08, found while fixing B-020): an unpublished platform is
		// the operator's own document to fix, and TBY-SRV-001 sent them
		// to the logs instead. The available list is in the message
		// because the fix is a comparison — "linux/arm64" against
		// "linux/arm64/v8" is unreadable without both sides.
		return nil, taxonomy.New(taxonomy.CodePlatformMissing, taxonomy.Params{
			"reference": ing.Ref,
			"platforms": strings.Join(missing, ", "),
			"available": platformList(available),
		})
	}
	return selected, nil
}

// platformLabel renders one index child the way RECIPE-SPEC §7.1 writes a
// selector, so the refusal shows the two sides in the same notation.
func platformLabel(os, arch, variant string) string {
	label := os + "/" + arch
	if variant != "" {
		label += "/" + variant
	}
	return label
}

// platformList renders the children an index actually carries. An index
// whose every child is platform-less (an attestation-only index, or a
// malformed one) yields no labels at all, and "publishes " followed by
// nothing reads as a truncated message rather than as a fact.
func platformList(available []string) string {
	if len(available) == 0 {
		return "no platform-tagged child at all"
	}
	return strings.Join(available, ", ")
}

// storeRecipeArtifact copies the recipe artifact and its attached
// signature into the local store under the relocated cookbook path — the
// local store is the cookbook of the zone below (cascade). Recipes pulled
// through hops accumulate their provenance chain in the path; the
// zone-cookbook push of FR-034 (milestone 4) re-publishes them at the
// zone's own cookbook location.
func (e *Engine) storeRecipeArtifact(ctx context.Context, f *FetchedRecipe) (string, error) {
	local, err := relocate.PathWithBase(e.base, f.NominalRepo)
	if err != nil {
		return "", err
	}
	if d, ok := e.store.ResolveTag(ctx, local, f.Tag); ok && d == f.ManifestDigest {
		// B-081: the recipe is unchanged, its signatures need not be. A
		// key rotation re-signs the SAME digest with a new key, and a
		// store that stopped at "digest present" kept only the old
		// signature: the fetch-side verification (and --dry-run) accepted
		// the recipe on the source's new signature, then the push-side
		// re-verification of the local copy refused it under the new
		// trust root. The copy is idempotent and writes nothing when the
		// store already holds what the source carries.
		e.copyAttachedSignature(ctx, slog.Default(), f.NominalRepo, local, f.ManifestDigest)
		return string(importer.StatusUpToDate), nil
	}
	if err := copyArtifact(ctx, e.store, e.remotes, f.NominalRepo, local, f.Tag, f.ManifestBytes, f.MediaType, recipeArtifactBounds); err != nil {
		return "", err
	}
	e.copyAttachedSignature(ctx, slog.Default(), f.NominalRepo, local, f.ManifestDigest)
	if err := e.store.SetProvenance(local, &store.Provenance{
		Class: store.ProvenanceRecipe, Recipe: f.Recipe.Metadata.Name,
		RecipeVersion: f.Recipe.Metadata.Version,
	}); err != nil {
		return "", err
	}
	return string(importer.StatusNew), nil
}

// copyAttachedSignature copies the cosign signature and attestation
// artifacts of a manifest when the source carries them (§12.2: signatures
// travel with the content). Their absence is not an error — the trust
// decision already ran.
//
// A copy that fails is not an error either, but it is never silent
// (B-099): every failure is logged and returned, one "<layout>: <reason>"
// per artifact, for the caller to record on the item it concerns. Both
// layouts go through copyArtifact under signatureArtifactBounds — the one
// rule for every upstream signature or attestation that enters the store.
func (e *Engine) copyAttachedSignature(ctx context.Context, logger *slog.Logger, nominalRepo, localRepo, manifestDigest string) (notCopied []string) {
	warn := func(what string, err error) {
		logger.LogAttrs(ctx, slog.LevelWarn, "signature artifact copy failed",
			slog.String("repository", nominalRepo), slog.String("layout", what),
			slog.String("error", err.Error()))
		notCopied = append(notCopied, what+": "+err.Error())
	}

	// The tag-attached layout of §12.2: one artifact under
	// "sha256-<hex>.sig".
	//
	// cosign appends a new signature to this same artifact, so a re-signed
	// subject shows up as the tag moving to a new digest: re-pointing the
	// local tag is what carries a rotated key's signature (B-081). An
	// unmoved tag is left alone, which keeps the steady state write-free.
	// A source that cannot answer is not one that has no signature: only
	// a "not found" means the layout is not the publisher's.
	tag := SignatureTag(manifestDigest)
	desc, err := e.remotes.Get(ctx, nominalRepo, tag)
	switch {
	case err == nil:
		if !e.storeTagIs(ctx, localRepo, tag, desc.Digest.String()) {
			if err := copyArtifact(ctx, e.store, e.remotes, nominalRepo, localRepo, tag, desc.Manifest, string(desc.MediaType), signatureArtifactBounds); err != nil {
				warn("tag "+tag, err)
			}
		}
	case !isNotFound(err):
		warn("tag "+tag, err)
	}

	// The bundle layout, which cosign 3.x emits by default: the signature
	// is an artifact REFERRING to the subject, found through the
	// Referrers API or through the "sha256-<hex>" fallback tag.
	//
	// Copying it is not optional. The verifier learned to read both
	// layouts; if the copy only carries one, a signature verifies here and
	// is simply absent one hop down — the zone below refuses content its
	// upstream accepted, for a reason no operator can act on. Signatures
	// travel with the content (§12.2), whichever shape they arrive in.
	e.copyReferringSignatures(ctx, nominalRepo, localRepo, manifestDigest, warn)
	return notCopied
}

// copyReferringSignatures copies the bundle-layout signature artifacts of
// a manifest and publishes the referrers fallback tag for them.
//
// The fallback tag is written even when the source served the Referrers
// API instead: the embedded registry has no Referrers API, so the tag is
// the only way a destination — or a downstream zone reading this store —
// will find these artifacts again. What the source used to tell us is not
// what the next reader can use.
func (e *Engine) copyReferringSignatures(ctx context.Context, nominalRepo, localRepo, manifestDigest string, warn func(string, error)) {
	hex := strings.TrimPrefix(manifestDigest, "sha256:")
	var digests []string
	// Checked assertion (2026-08 robustness audit): the one-value form
	// would panic the whole sync the day a Manifests implementation stops
	// carrying Referrers — a compile-time guard in remote.go keeps the
	// current one honest. The degradation is deliberately NOT silent:
	// signatures travel as referring artifacts in the cosign 3.x bundle
	// layout (§12.2, B-015), so a source without the lookup means those
	// signatures can only be found through the fallback tag below, and an
	// operator must be able to see why one hop down suddenly refuses
	// content its upstream accepted.
	if lister, ok := e.remotes.Manifests(nominalRepo).(sigverify.ReferrersLister); ok {
		var err error
		digests, err = lister.Referrers(ctx, nominalRepo, manifestDigest)
		if err != nil && !errors.Is(err, sigverify.ErrNotFound) {
			warn("referrers", err)
		}
	} else {
		warn("referrers", errors.New("manifest source implements no referrers lookup; bundle-layout signatures are only found through the fallback tag"))
	}

	// The source may carry the fallback tag rather than the API — a store
	// that already travelled once does.
	fallbackTag := "sha256-" + hex
	desc, ferr := e.remotes.Get(ctx, nominalRepo, fallbackTag)
	if ferr != nil && !isNotFound(ferr) {
		warn("referrers tag "+fallbackTag, ferr)
	}
	if ferr == nil {
		var idx struct {
			Manifests []struct {
				Digest string `json:"digest"`
			} `json:"manifests"`
		}
		if json.Unmarshal(desc.Manifest, &idx) == nil {
			for _, m := range idx.Manifests {
				digests = append(digests, m.Digest)
			}
		}
	}

	seen := map[string]bool{}
	var copied []v1.Descriptor
	for _, d := range digests {
		if d == "" || seen[d] {
			continue
		}
		seen[d] = true
		desc, err := e.remotes.Get(ctx, nominalRepo, d)
		if err != nil {
			// Listed by the source, and not served: that is a signature
			// this zone does not get, and it says so.
			warn("bundle "+d, err)
			continue
		}
		// Stored by digest, with NO tag: "sha256:…" is not a legal tag
		// name, and these artifacts are never reached by name anyway —
		// the fallback index below points at them by digest, which is
		// how a referring artifact is meant to be found. One the store
		// already holds is not copied again (re-synchronized subjects,
		// B-081), but it stays listed in the index below.
		if !e.store.HasManifest(ctx, localRepo, desc.Digest.String()) {
			if err := copyArtifact(ctx, e.store, e.remotes, nominalRepo, localRepo, "", desc.Manifest, string(desc.MediaType), signatureArtifactBounds); err != nil {
				warn("bundle "+d, err)
				continue
			}
		}
		copied = append(copied, v1.Descriptor{
			MediaType:    desc.MediaType,
			Size:         desc.Size,
			Digest:       desc.Digest,
			ArtifactType: artifactTypeOf(desc.Manifest),
		})
	}
	if len(copied) == 0 {
		return
	}

	// Publish the index the next reader will look for.
	idx, err := json.Marshal(v1.IndexManifest{
		SchemaVersion: 2,
		MediaType:     types.OCIImageIndex,
		Manifests:     copied,
	})
	if err != nil {
		warn("referrers index", err)
		return
	}
	if e.storeTagIs(ctx, localRepo, fallbackTag, digest.FromBytes(idx).String()) {
		return
	}
	if _, err := e.store.PutManifest(ctx, localRepo, string(types.OCIImageIndex), idx, fallbackTag); err != nil {
		warn("referrers index", err)
	}
}

// storeTagIs reports whether the local store's tag already resolves to
// want: what keeps a re-synchronization of unchanged signatures from
// rewriting them every cycle.
func (e *Engine) storeTagIs(ctx context.Context, repo, tag, want string) bool {
	d, ok := e.store.ResolveTag(ctx, repo, tag)
	return ok && d == want
}

// ingredientRecord derives the graph row of one ingredient.
func (e *Engine) ingredientRecord(ing *spec.Ingredient) store.IngredientRecord {
	repo, err := relocate.PathWithBase(e.base, ing.Ref)
	if err != nil {
		repo = ""
	}
	return store.IngredientRecord{
		Name: ing.Name, Kind: string(ing.Kind), Repo: repo,
		Tag: ing.Version, Digest: ing.Digest,
	}
}

// retainedChildren lists, by digest, the children of an index ingredient
// the recipe retained: every child without a platforms field, the
// selected ones with it — the rule selectPlatforms applies, read back
// from the index the store holds. Nil for an ingredient that is not an
// index, or whose index cannot be read.
func (e *Engine) retainedChildren(ctx context.Context, ing *spec.Ingredient, repo string) []string {
	payload, _, _, err := e.store.RawManifest(ctx, repo, ing.Digest)
	if err != nil {
		return nil
	}
	var idx struct {
		Manifests []struct {
			Digest   string `json:"digest"`
			Platform *struct {
				OS           string `json:"os"`
				Architecture string `json:"architecture"`
				Variant      string `json:"variant"`
			} `json:"platform"`
		} `json:"manifests"`
		Layers []json.RawMessage `json:"layers"`
	}
	if json.Unmarshal(payload, &idx) != nil || len(idx.Manifests) == 0 || len(idx.Layers) > 0 {
		return nil
	}
	var out []string
	for _, c := range idx.Manifests {
		keep := len(ing.Platforms) == 0
		for _, want := range ing.Platforms {
			if c.Platform != nil && importer.MatchesPlatform(want, c.Platform.OS, c.Platform.Architecture, c.Platform.Variant) {
				keep = true
				break
			}
		}
		if keep && c.Digest != "" {
			out = append(out, c.Digest)
		}
	}
	return out
}

// recordProvenance marks a repository as recipe-managed (FR-045 classes).
func (e *Engine) recordProvenance(repo, rid, runID string) {
	name, version, _ := strings.Cut(rid, "@")
	_ = e.store.SetProvenance(repo, &store.Provenance{
		Class: store.ProvenanceRecipe, Recipe: name, RecipeVersion: version, RunID: runID,
	})
}

// itemFor finds or creates the named task item. Callers hold the task
// mutation lock when running concurrently.
func itemFor(t *tasks.Task, name string) *tasks.Item {
	for i := range t.Items {
		if t.Items[i].Name == name {
			return &t.Items[i]
		}
	}
	t.Items = append(t.Items, tasks.Item{Name: name, Status: tasks.StatusPending})
	return &t.Items[len(t.Items)-1]
}

// withRetries runs fn with bounded backoff on failure (FR-029).
func withRetries(ctx context.Context, retries int, fn func() error) error {
	var err error
	for attempt := 0; ; attempt++ {
		err = fn()
		if err == nil || attempt >= retries {
			return err
		}
		// FR-055: "file too large" is a property of the target, not a
		// transient. Retrying it burns the backoff budget to reach the
		// same ceiling three times, and delays the clean failure the
		// requirement asks for.
		if preflight.IsFileTooLarge(err) {
			return err
		}
		var te *taxonomy.Error
		if errors.As(err, &te) {
			// Policy and verification refusals are deterministic: a retry
			// cannot change the verdict.
			if te.Entry().Class != taxonomy.ClassOperational {
				return err
			}
		}
		select {
		case <-ctx.Done():
			return err
		case <-time.After(time.Duration(1<<attempt) * 500 * time.Millisecond):
		}
	}
}

// artifactTypeOf reads a manifest's artifactType, falling back to the
// config media type for older producers (§7.3 — artifactType wins when
// both are present).
func artifactTypeOf(manifest []byte) string {
	var man artifactManifest
	if err := json.Unmarshal(manifest, &man); err != nil {
		return ""
	}
	if man.ArtifactType != "" {
		return man.ArtifactType
	}
	return man.Config.MediaType
}

// withAssurance adds the FR-037 log fields to a logger when the marker is
// reduced, and returns it untouched otherwise: the fields exist only on
// records concerning content of reduced assurance.
func withAssurance(logger *slog.Logger, m *assurance.Marker) *slog.Logger {
	level, ok := m.Log()
	if !ok {
		return logger
	}
	return logger.With(
		slog.String(logging.KeyAssurance, level),
		slog.String(logging.KeyAssuranceScope, m.Scope))
}

// stampAssurance sets the reduced-assurance marker on every task item
// that belongs to the recipe rid ("name@version"): the entry's own row,
// its ingredients and artifact ("rid/…"), the promotion halves
// ("push/rid/…") and the media-import verdict ("media/rid"). The marker
// is set whole and shared, never mutated afterwards (tasks.Item). It
// reports whether it changed anything, which is the sink's "persist me".
func stampAssurance(t *tasks.Task, rid string, m *assurance.Marker) bool {
	changed := false
	for i := range t.Items {
		name := t.Items[i].Name
		if name != rid && name != mediaItemPrefix+rid &&
			!strings.HasPrefix(name, rid+"/") && !strings.HasPrefix(name, pushItemPrefix+rid+"/") {
			continue
		}
		if t.Items[i].Assurance != m {
			t.Items[i].Assurance = m
			changed = true
		}
	}
	return changed
}
