// SPDX-License-Identifier: GPL-3.0-only
// Copyright © 2026 infraBuilder SASU and contributors

package api_test

import (
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/tobby-fetch/tobby-fetch/internal/api"
	"github.com/tobby-fetch/tobby-fetch/internal/auth"
	"github.com/tobby-fetch/tobby-fetch/internal/engine"
	"github.com/tobby-fetch/tobby-fetch/internal/media"
	"github.com/tobby-fetch/tobby-fetch/internal/mediagate"
	"github.com/tobby-fetch/tobby-fetch/internal/tasks"
)

// The destination-side media endpoints (FR-052, FR-060, FR-061). The
// engine is stubbed here on purpose: what a real verification decides is
// locked in the engine's own tests, against real media and a real
// registry. What this surface owes is a contract — the report travels
// whole, the waivers are an administrator's, and an import becomes a
// tracked task — and a stub is the only way to assert that contract
// without re-testing the engine through HTTP.

// stubVerifier answers a fixed report and records what it was asked.
type stubVerifier struct {
	zone    string
	report  *media.Report
	err     error
	lastOpt engine.MediaOptions
	calls   int
	// noDest is an instance without destination.registry (B-079).
	noDest bool
}

func (s *stubVerifier) Zone() string { return s.zone }

func (s *stubVerifier) Destination() *engine.Destination {
	if s.noDest {
		return nil
	}
	return &engine.Destination{}
}

func (s *stubVerifier) MediaSummary() engine.MediaSummary {
	return engine.MediaSummary{
		Zone: s.zone, Root: "/mnt/medium", MediaID: "20260826T000000Z-abcdef",
		LastImport: &media.ImportRecord{MediaID: "20260701T000000Z-999999", RunID: "run_old"},
	}
}

func (s *stubVerifier) VerifyMedia(_ context.Context, _ *slog.Logger, opts engine.MediaOptions) (*media.Report, error) {
	s.calls++
	s.lastOpt = opts
	return s.report, s.err
}

// newMediaAPI mounts the media endpoints behind real authentication, with
// one account per role (FR-076).
func newMediaAPI(t *testing.T, v *stubVerifier) (*http.ServeMux, *tasks.Queue, *mediagate.Gate) {
	t.Helper()
	mux, q, gate, _ := newMediaAPIWithLogs(t, v)
	return mux, q, gate
}

// newMediaAPIWithLogs is newMediaAPI with the API's log stream kept, for
// the tests that read the FR-094 audit trail it carries.
func newMediaAPIWithLogs(t *testing.T, v *stubVerifier) (*http.ServeMux, *tasks.Queue, *mediagate.Gate, *lockedBuffer) {
	t.Helper()
	logs := &lockedBuffer{}
	root := t.TempDir()
	q, err := tasks.Open(root, slog.New(slog.DiscardHandler))
	if err != nil {
		t.Fatal(err)
	}
	accounts, err := auth.Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	now := time.Now()
	for _, a := range []struct {
		name string
		role auth.Role
		pass string
	}{
		{"lecteur", auth.RoleViewer, "Tb.2026_pw-v13w-ok"},
		{"op", auth.RoleOperator, "Tb.2026_pw-0p-ok"},
		{"chef", auth.RoleAdmin, "Tb.2026_pw-4dm1n-ok"},
	} {
		if err := accounts.AddAccount(a.name, a.role, a.pass, now); err != nil {
			t.Fatal(err)
		}
	}
	authn := &auth.Authenticator{
		Store: accounts, Sessions: auth.NewSessions(time.Hour),
		Logger: slog.New(slog.DiscardHandler),
	}
	a := api.New(authn, slog.New(slog.NewJSONHandler(logs, nil)))
	opts := &api.MediaOptions{Queue: q, StorageRoot: "/mnt/medium"}
	var gate *mediagate.Gate
	if v != nil {
		opts.Engine = v
		// The gate is wired over a store that is NOT a medium, so it
		// guards nothing: what these tests own is the endpoint contract,
		// and the guard itself is proved in internal/mediagate against
		// the real handlers it withholds.
		gate = mediagate.Open(t.Context(), t.TempDir(), v.zone, slog.New(slog.DiscardHandler))
		opts.Gate = gate
	}
	api.RegisterMedia(a, opts)
	mux := http.NewServeMux()
	mux.Handle("/api/v1/", a.Handler())
	return mux, q, gate, logs
}

// TestMediaVerificationMirrorsWhatTheScreenPolls (FR-061): the state the
// Media screen refreshes every two seconds is a document a machine can
// read too — the serving gate of FR-054, the run in flight, and the last
// verdict — and it must be a read, so that polling it costs nothing.
func TestMediaVerificationMirrorsWhatTheScreenPolls(t *testing.T) {
	v := &stubVerifier{zone: "zone-alpha", report: blockedReport()}
	mux, _, _ := newMediaAPI(t, v)

	w := mediaCall(t, mux, http.MethodGet, "/api/v1/media/verification", "lecteur", "Tb.2026_pw-v13w-ok", "")
	if w.Code != http.StatusOK {
		t.Fatalf("GET /api/v1/media/verification as viewer = %d, want 200", w.Code)
	}
	var got struct {
		Guarded bool          `json:"guarded"`
		Serving bool          `json:"serving"`
		Running bool          `json:"running"`
		Report  *media.Report `json:"report"`
	}
	if err := json.Unmarshal(w.Body.Bytes(), &got); err != nil {
		t.Fatalf("decoding the verification state: %v", err)
	}
	if got.Guarded || !got.Serving {
		t.Errorf("an instance whose store is not a medium reports guarded=%v serving=%v",
			got.Guarded, got.Serving)
	}
	if v.calls != 0 {
		t.Errorf("reading the verification state re-verified the medium %d time(s)", v.calls)
	}
}

// TestMediaVerifyRefusesASecondWalkOfTheSameDisk: the Media screen runs
// its verification in the background, because a full medium is minutes of
// I/O. A machine caller arriving while that run is in flight is told to
// read its verdict (TBY-MED-031) rather than being queued behind a second
// walk of the same disk, which would halve both and answer nothing new.
func TestMediaVerifyRefusesASecondWalkOfTheSameDisk(t *testing.T) {
	v := &stubVerifier{zone: "zone-alpha", report: blockedReport()}
	mux, _, gate := newMediaAPI(t, v)

	held := make(chan struct{})
	started := make(chan struct{})
	gate.SetVerify(func(_ context.Context, _ mediagate.Options, _ func(media.Progress)) (*media.Report, error) {
		close(started)
		<-held
		return blockedReport(), nil
	})
	if e := gate.Start(mediagate.Options{}); e != nil {
		t.Fatalf("starting the screen's verification: %v", e)
	}
	<-started

	w := mediaCall(t, mux, http.MethodPost, "/api/v1/media/verify", "op", "Tb.2026_pw-0p-ok", "{}")
	close(held)
	if w.Code != http.StatusConflict {
		t.Fatalf("a concurrent verification = %d, want 409", w.Code)
	}
	if !strings.Contains(w.Body.String(), "TBY-MED-031") {
		t.Errorf("body = %s, want TBY-MED-031", w.Body.String())
	}
	if v.calls != 0 {
		t.Errorf("the refused call still re-hashed the medium (%d engine calls)", v.calls)
	}
}

// TestMediaVerificationNeedsAMedium: an instance that is not the
// destination side of a transfer has no gate to report on, and says so
// with the same TBY-CFG-001 the other media endpoints answer rather than
// inventing an empty document.
func TestMediaVerificationNeedsAMedium(t *testing.T) {
	mux, _, _ := newMediaAPI(t, nil)
	w := mediaCall(t, mux, http.MethodGet, "/api/v1/media/verification", "lecteur", "Tb.2026_pw-v13w-ok", "")
	if w.Code < 400 {
		t.Errorf("GET /api/v1/media/verification with no medium = %d, want a refusal", w.Code)
	}
	if !strings.Contains(w.Body.String(), "TBY-CFG-001") {
		t.Errorf("body = %s, want TBY-CFG-001", w.Body.String())
	}
}

// mediaCall issues one authenticated request.
func mediaCall(t *testing.T, mux *http.ServeMux, method, path, user, pass, body string) *httptest.ResponseRecorder {
	t.Helper()
	r := httptest.NewRequest(method, path, strings.NewReader(body))
	r.Header.Set("Content-Type", "application/json")
	r.SetBasicAuth(user, pass)
	w := httptest.NewRecorder()
	mux.ServeHTTP(w, r)
	return w
}

// blockedReport is a medium refused for the zone it is addressed to.
func blockedReport() *media.Report {
	return &media.Report{
		Verdict: media.VerdictBlocked,
		Blocks: []media.Block{{
			Code:        "TBY-MED-006",
			Params:      map[string]string{"expected": "zone-alpha", "found": "zone-beta"},
			Overridable: true,
		}},
		Zone: media.ZoneCheck{Expected: "zone-alpha", Found: "zone-beta"},
		Recipes: []media.RecipeVerdict{{
			Name: "wordpress", Version: "6.8.2", Pushable: false,
			Reason: &media.Reason{Code: "TBY-MED-012", Path: "docker/registry/v2/blobs/sha256/ab/abcd/data"},
		}},
		Findings: []media.Finding{{Code: "TBY-MED-020", Path: "meta/stray.pub"}},
	}
}

// TestMediaVerifyAnswersTheReportWhateverTheVerdict: a blocked medium is
// a successful verification of a bad medium. Answering an error status
// would deny the caller the one document that says why — and that
// document is what the screen, the CLI and a caller's own tooling all
// render (FR-061, FR-063).
func TestMediaVerifyAnswersTheReportWhateverTheVerdict(t *testing.T) {
	v := &stubVerifier{zone: "zone-alpha", report: blockedReport()}
	mux, _, _ := newMediaAPI(t, v)

	w := mediaCall(t, mux, http.MethodPost, "/api/v1/media/verify", "op", "Tb.2026_pw-0p-ok", "{}")
	if w.Code != http.StatusOK {
		t.Fatalf("verify = %d, want 200 with the report: %s", w.Code, w.Body)
	}
	var got media.Report
	if err := json.Unmarshal(w.Body.Bytes(), &got); err != nil {
		t.Fatalf("the response is not a report: %v\n%s", err, w.Body)
	}
	if got.Verdict != media.VerdictBlocked {
		t.Errorf("verdict = %q, want %q", got.Verdict, media.VerdictBlocked)
	}
	// The refusal names why and WHICH FILE, both halves (FR-054).
	if len(got.Recipes) != 1 || got.Recipes[0].Reason == nil ||
		got.Recipes[0].Reason.Path != "docker/registry/v2/blobs/sha256/ab/abcd/data" {
		t.Errorf("recipe verdicts = %+v, want the offending file named", got.Recipes)
	}
	// And it carries codes, never sentences: a surface re-renders it in
	// the reader's language long after the fact.
	if strings.Contains(w.Body.String(), "addressed to another zone") {
		t.Error("the report carries a rendered sentence; it must carry codes and parameters")
	}
	if len(got.Findings) != 1 {
		t.Errorf("findings = %+v, want the extraneous content reported (FR-054)", got.Findings)
	}
}

// TestMediaWaiversAreAdministratorOnly is the enforcement of what FR-054
// calls "admin-overridable": a role floor on the endpoint cannot express
// it, because verifying and importing are operator actions and waiving is
// not.
func TestMediaWaiversAreAdministratorOnly(t *testing.T) {
	v := &stubVerifier{zone: "zone-alpha", report: blockedReport()}
	mux, q, _ := newMediaAPI(t, v)

	for _, path := range []string{"/api/v1/media/verify", "/api/v1/media/import"} {
		w := mediaCall(t, mux, http.MethodPost, path, "op", "Tb.2026_pw-0p-ok", `{"allowZoneMismatch":true}`)
		if w.Code != http.StatusForbidden || !strings.Contains(w.Body.String(), "TBY-AUTH-003") {
			t.Errorf("%s waived by an operator = %d %s, want the role refusal", path, w.Code, w.Body)
		}
	}
	if v.calls != 0 {
		t.Errorf("verification ran %d times for a refused waiver: the refusal must precede the work", v.calls)
	}
	if n := len(q.List("", tasks.TypeMediaImport, "")); n != 0 {
		t.Errorf("%d import tasks were created by a refused waiver", n)
	}

	// The same request from an administrator carries the waiver through
	// to the engine, named.
	w := mediaCall(t, mux, http.MethodPost, "/api/v1/media/verify", "chef", "Tb.2026_pw-4dm1n-ok",
		`{"allowZoneMismatch":true,"allowStale":true}`)
	if w.Code != http.StatusOK {
		t.Fatalf("admin verify = %d: %s", w.Code, w.Body)
	}
	if !v.lastOpt.AllowZoneMismatch || !v.lastOpt.AllowStale {
		t.Errorf("the engine received %+v, want both waivers", v.lastOpt)
	}

	// An operator without a waiver is not refused: the floor is operator.
	w = mediaCall(t, mux, http.MethodPost, "/api/v1/media/verify", "op", "Tb.2026_pw-0p-ok", "")
	if w.Code != http.StatusOK {
		t.Errorf("plain operator verify = %d, want 200: the floor is operator, not admin", w.Code)
	}
}

// TestMediaImportEnqueuesATaskCarryingItsWaivers: the waiver is persisted
// on the task, not merely logged — FR-075 asks a lowered barrier to be
// visible, and the task record is what an operator opens weeks later.
func TestMediaImportEnqueuesATaskCarryingItsWaivers(t *testing.T) {
	v := &stubVerifier{zone: "zone-alpha", report: blockedReport()}
	mux, q, _ := newMediaAPI(t, v)

	w := mediaCall(t, mux, http.MethodPost, "/api/v1/media/import", "chef", "Tb.2026_pw-4dm1n-ok",
		`{"allowStale":true}`)
	if w.Code != http.StatusCreated {
		t.Fatalf("import = %d, want 201: %s", w.Code, w.Body)
	}
	var resp struct {
		Task struct {
			ID             string   `json:"id"`
			Type           string   `json:"type"`
			Reference      string   `json:"reference"`
			Actor          string   `json:"actor"`
			MediaOverrides []string `json:"media_overrides"`
		} `json:"task"`
	}
	if err := json.Unmarshal(w.Body.Bytes(), &resp); err != nil {
		t.Fatal(err)
	}
	if resp.Task.Type != tasks.TypeMediaImport {
		t.Errorf("task type = %q, want %q", resp.Task.Type, tasks.TypeMediaImport)
	}
	if resp.Task.Reference != "/mnt/medium" {
		t.Errorf("task reference = %q, want the transported store", resp.Task.Reference)
	}
	if resp.Task.Actor != "chef" {
		t.Errorf("task actor = %q, want the authenticated identity (FR-094)", resp.Task.Actor)
	}
	if len(resp.Task.MediaOverrides) != 1 || resp.Task.MediaOverrides[0] != tasks.OverrideFreshness {
		t.Errorf("task overrides = %v, want [%s] named on the record",
			resp.Task.MediaOverrides, tasks.OverrideFreshness)
	}
	// The import is verification's business, not the endpoint's: creating
	// the task must not have verified anything yet.
	if v.calls != 0 {
		t.Errorf("the endpoint verified %d times; the task runner owns the FR-054 order", v.calls)
	}
	if _, ok := q.Get(resp.Task.ID); !ok {
		t.Error("the task was answered but not enqueued")
	}
}

// TestMediaSummaryNeedsOnlyAViewer: reading which medium is plugged in
// and when the zone last imported is an inventory view, and it costs
// nothing — unlike verification, which re-hashes the whole disk.
func TestMediaSummaryNeedsOnlyAViewer(t *testing.T) {
	v := &stubVerifier{zone: "zone-alpha"}
	mux, _, _ := newMediaAPI(t, v)

	w := mediaCall(t, mux, http.MethodGet, "/api/v1/media", "lecteur", "Tb.2026_pw-v13w-ok", "")
	if w.Code != http.StatusOK {
		t.Fatalf("summary = %d: %s", w.Code, w.Body)
	}
	var got engine.MediaSummary
	if err := json.Unmarshal(w.Body.Bytes(), &got); err != nil {
		t.Fatal(err)
	}
	if got.Zone != "zone-alpha" || got.MediaID == "" {
		t.Errorf("summary = %+v, want the zone and the medium's identity (R-28)", got)
	}
	if got.LastImport == nil || got.LastImport.MediaID == "" {
		t.Errorf("summary carries no freshness record: %+v", got.LastImport)
	}

	// Verifying is not: it is work, and a viewer may not start it.
	w = mediaCall(t, mux, http.MethodPost, "/api/v1/media/verify", "lecteur", "Tb.2026_pw-v13w-ok", "{}")
	if w.Code != http.StatusForbidden {
		t.Errorf("viewer verify = %d, want 403", w.Code)
	}
}

// TestMediaEndpointsRefuseAnInstanceWithNoMedium: an instance that is not
// the destination side of a physical transfer says so, with the
// configuration code and the setting to change — never a 500 and never an
// empty report.
func TestMediaEndpointsRefuseAnInstanceWithNoMedium(t *testing.T) {
	mux, _, _ := newMediaAPI(t, nil)
	for _, c := range []struct{ method, path, user, pass string }{
		{http.MethodGet, "/api/v1/media", "lecteur", "Tb.2026_pw-v13w-ok"},
		{http.MethodPost, "/api/v1/media/verify", "op", "Tb.2026_pw-0p-ok"},
		{http.MethodPost, "/api/v1/media/import", "op", "Tb.2026_pw-0p-ok"},
	} {
		w := mediaCall(t, mux, c.method, c.path, c.user, c.pass, "{}")
		if w.Code == http.StatusOK || w.Code == http.StatusCreated {
			t.Errorf("%s %s = %d on an instance with no medium", c.method, c.path, w.Code)
		}
		if !strings.Contains(w.Body.String(), "TBY-CFG-001") {
			t.Errorf("%s %s = %s, want the configuration code", c.method, c.path, w.Body)
		}
	}
}

// TestMediaVerifyPropagatesAnInfrastructureFailure: a store that cannot
// be opened at all is not a verdict about the medium, and must not be
// dressed up as one.
func TestMediaVerifyPropagatesAnInfrastructureFailure(t *testing.T) {
	v := &stubVerifier{zone: "zone-alpha", err: errors.New("opening the transported store: input/output error")}
	mux, _, _ := newMediaAPI(t, v)

	w := mediaCall(t, mux, http.MethodPost, "/api/v1/media/verify", "op", "Tb.2026_pw-0p-ok", "{}")
	if w.Code == http.StatusOK {
		t.Fatalf("verify = 200 although the store could not be read: %s", w.Body)
	}
	if !strings.Contains(w.Body.String(), "TBY-SRV-001") {
		t.Errorf("body = %s, want the internal code, not a media verdict", w.Body)
	}
	// NFR-015: the wrapped cause is for logs, never for the response.
	if strings.Contains(w.Body.String(), "input/output error") {
		t.Error("the problem document leaks the wrapped technical cause")
	}
}

// auditRecords returns the media.override records of a JSON log stream,
// decoded.
func auditRecords(t *testing.T, logs, action string) []map[string]any {
	t.Helper()
	var out []map[string]any
	for _, line := range strings.Split(strings.TrimSpace(logs), "\n") {
		if line == "" {
			continue
		}
		var rec map[string]any
		if err := json.Unmarshal([]byte(line), &rec); err != nil {
			t.Fatalf("log line is not JSON: %v\n%s", err, line)
		}
		if rec["log_type"] == "audit" && rec["action"] == action {
			out = append(out, rec)
		}
	}
	return out
}

// TestMediaVerifyAuditsAnAppliedWaiver (B-073, FR-094): a waived
// verification can end pushable and open the serving gate, so the waiver
// is recorded when it is applied — at the verification, not only at an
// import — with the actor, the origin and the guard. A Verify followed by
// an import under the same waiver leaves one record per application,
// each naming its operation; a plain verification and a refused one
// leave no success record.
//
// Proved fallible: removing the auditOverrides call from the verify
// handler leaves the first assertion with no record.
func TestMediaVerifyAuditsAnAppliedWaiver(t *testing.T) {
	v := &stubVerifier{zone: "zone-alpha", report: blockedReport()}
	mux, _, _, logs := newMediaAPIWithLogs(t, v)

	w := mediaCall(t, mux, http.MethodPost, "/api/v1/media/verify", "chef", "Tb.2026_pw-4dm1n-ok",
		`{"allowZoneMismatch":true}`)
	if w.Code != http.StatusOK {
		t.Fatalf("admin verify = %d: %s", w.Code, w.Body)
	}
	recs := auditRecords(t, logs.String(), "media.override")
	if len(recs) != 1 {
		t.Fatalf("media.override records after a waived verification = %d, want 1:\n%s", len(recs), logs)
	}
	r := recs[0]
	if r["outcome"] != "success" || r["actor"] != "chef" || r["target"] != tasks.OverrideZone ||
		r["origin"] == "" || r["origin"] == nil {
		t.Errorf("record = %v, want success by chef on %q with an origin", r, tasks.OverrideZone)
	}
	if d, _ := r["detail"].(string); !strings.Contains(d, "operation=verify") ||
		!strings.Contains(d, "zone=zone-alpha") || !strings.Contains(d, "media=20260826T000000Z-abcdef") {
		t.Errorf("detail = %q, want the operation, the zone and the medium named", d)
	}

	// The import under the same waiver is a second application: a second
	// record, naming the import.
	w = mediaCall(t, mux, http.MethodPost, "/api/v1/media/import", "chef", "Tb.2026_pw-4dm1n-ok",
		`{"allowZoneMismatch":true}`)
	if w.Code != http.StatusCreated {
		t.Fatalf("admin import = %d: %s", w.Code, w.Body)
	}
	recs = auditRecords(t, logs.String(), "media.override")
	if len(recs) != 2 {
		t.Fatalf("media.override records after verify then import = %d, want 2", len(recs))
	}
	if d, _ := recs[1]["detail"].(string); !strings.Contains(d, "operation=import") {
		t.Errorf("second record detail = %q, want operation=import", d)
	}

	// No waiver, no record; a refused waiver, a denied record only.
	mediaCall(t, mux, http.MethodPost, "/api/v1/media/verify", "op", "Tb.2026_pw-0p-ok", "{}")
	mediaCall(t, mux, http.MethodPost, "/api/v1/media/verify", "op", "Tb.2026_pw-0p-ok", `{"allowStale":true}`)
	recs = auditRecords(t, logs.String(), "media.override")
	if len(recs) != 3 || recs[2]["outcome"] != "denied" {
		t.Errorf("after a plain and a refused verification: %d records, last %v; want one more, denied",
			len(recs), recs[len(recs)-1])
	}
}

// TestMediaImportRefusesAnInstanceWithNoZone (B-077): an instance whose
// engine serves no zone cannot run the import, so the endpoint refuses at
// the door with TBY-CFG-001 — no task, no media.import success record, no
// waiver recorded — instead of answering 201 for a task bound to fail.
// The two reads answer what they know, 200 with an empty zone.
func TestMediaImportRefusesAnInstanceWithNoZone(t *testing.T) {
	v := &stubVerifier{zone: "", report: blockedReport()}
	mux, q, _, logs := newMediaAPIWithLogs(t, v)

	for _, path := range []string{"/api/v1/media/import", "/api/v1/media/verify"} {
		w := mediaCall(t, mux, http.MethodPost, path, "chef", "Tb.2026_pw-4dm1n-ok", `{"allowStale":true}`)
		if w.Code < 400 {
			t.Errorf("POST %s with no zone = %d, want a refusal", path, w.Code)
		}
		if !strings.Contains(w.Body.String(), "TBY-CFG-001") {
			t.Errorf("POST %s with no zone = %s, want TBY-CFG-001", path, w.Body)
		}
	}
	if n := len(q.List("", tasks.TypeMediaImport, "")); n != 0 {
		t.Errorf("%d import tasks were enqueued on an instance with no zone", n)
	}
	if recs := auditRecords(t, logs.String(), "media.import"); len(recs) != 0 {
		t.Errorf("media.import audited on a refused import: %v", recs)
	}
	if recs := auditRecords(t, logs.String(), "media.override"); len(recs) != 0 {
		t.Errorf("a waiver was recorded on a refused operation: %v", recs)
	}
	if v.calls != 0 {
		t.Errorf("the engine was asked to verify %d times on an instance with no zone", v.calls)
	}

	for _, path := range []string{"/api/v1/media", "/api/v1/media/verification"} {
		w := mediaCall(t, mux, http.MethodGet, path, "lecteur", "Tb.2026_pw-v13w-ok", "")
		if w.Code != http.StatusOK {
			t.Errorf("GET %s with no zone = %d, want 200 (a read reports what it knows): %s", path, w.Code, w.Body)
		}
	}
	var sum engine.MediaSummary
	w := mediaCall(t, mux, http.MethodGet, "/api/v1/media", "lecteur", "Tb.2026_pw-v13w-ok", "")
	if err := json.Unmarshal(w.Body.Bytes(), &sum); err != nil || sum.Zone != "" {
		t.Errorf("summary = %+v (%v), want an empty zone", sum, err)
	}
	var st mediagate.Status
	w = mediaCall(t, mux, http.MethodGet, "/api/v1/media/verification", "lecteur", "Tb.2026_pw-v13w-ok", "")
	if err := json.Unmarshal(w.Body.Bytes(), &st); err != nil || st.Guarded || !st.Serving {
		t.Errorf("verification = %+v (%v), want an unguarded, serving gate", st, err)
	}
}

// TestMediaImportRefusesAnInstanceWithNoDestination (B-079): a destination
// instance with a zone but no destination.registry can verify a medium —
// verification pushes nothing — but not import it, so the import endpoint
// refuses at the door with TBY-CFG-001: no task, no waiver record, no
// media.import success.
func TestMediaImportRefusesAnInstanceWithNoDestination(t *testing.T) {
	v := &stubVerifier{zone: "zone-alpha", report: blockedReport(), noDest: true}
	mux, q, _, logs := newMediaAPIWithLogs(t, v)

	w := mediaCall(t, mux, http.MethodPost, "/api/v1/media/import", "chef", "Tb.2026_pw-4dm1n-ok", `{"allowStale":true}`)
	if w.Code < 400 || !strings.Contains(w.Body.String(), "TBY-CFG-001") {
		t.Fatalf("import with no destination = %d %s, want a TBY-CFG-001 refusal", w.Code, w.Body)
	}
	if !strings.Contains(w.Body.String(), "destination.registry") {
		t.Errorf("the refusal does not name the setting: %s", w.Body)
	}
	if n := len(q.List("", tasks.TypeMediaImport, "")); n != 0 {
		t.Errorf("%d import tasks were enqueued with nowhere to push", n)
	}
	if recs := auditRecords(t, logs.String(), "media.import"); len(recs) != 0 {
		t.Errorf("media.import audited on a refused import: %v", recs)
	}
	if recs := auditRecords(t, logs.String(), "media.override"); len(recs) != 0 {
		t.Errorf("a waiver was recorded on a refused import: %v", recs)
	}

	// Verification still works: it pushes nothing.
	w = mediaCall(t, mux, http.MethodPost, "/api/v1/media/verify", "op", "Tb.2026_pw-0p-ok", "{}")
	if w.Code != http.StatusOK {
		t.Errorf("verify with no destination = %d, want 200: %s", w.Code, w.Body)
	}
}
