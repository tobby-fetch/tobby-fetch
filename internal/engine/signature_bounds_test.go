// SPDX-License-Identifier: GPL-3.0-only
// Copyright © 2026 infraBuilder SASU and contributors

package engine

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/json"
	"io"
	"strings"
	"testing"

	"github.com/opencontainers/go-digest"

	"github.com/tobby-fetch/tobby-fetch/internal/config"
	"github.com/tobby-fetch/tobby-fetch/internal/sigverify"
	"github.com/tobby-fetch/tobby-fetch/internal/store"
	"github.com/tobby-fetch/tobby-fetch/internal/tasks"
	"github.com/tobby-fetch/tobby-fetch/internal/taxonomy"
)

// Upstream signature and attestation artifacts under their size bounds
// (B-099). Cilium publishes, next to the signature of its image, an SPDX
// SBOM as a cosign attestation bundle of 8.1 MiB in a single layer; the
// copy read every artifact blob under the 4 MiB recipe-document bound,
// refused it, and the zone received the image without its upstream
// signatures, with nothing but a log line to say so.

// attachAttestation publishes, in storeRepo, an attestation artifact
// referring to subjectDigest with one layer of random bytes per size
// given, and adds it to the subject's referrers fallback index (creating
// the index when there is none). It returns the attestation manifest
// digest.
func attachAttestation(t *testing.T, st *store.Store, storeRepo, subjectDigest string, sizes ...int) string {
	t.Helper()
	ctx := context.Background()
	const bundleType = "application/vnd.dev.sigstore.bundle.v0.3+json"

	cfg := []byte("{}")
	cfgDigest := digest.FromBytes(cfg)
	if err := st.WriteBlob(ctx, storeRepo, cfgDigest, bytes.NewReader(cfg)); err != nil {
		t.Fatal(err)
	}
	var layers []any
	for _, size := range sizes {
		layer := make([]byte, size)
		if _, err := rand.Read(layer); err != nil {
			t.Fatal(err)
		}
		layerDigest := digest.FromBytes(layer)
		if err := st.WriteBlob(ctx, storeRepo, layerDigest, bytes.NewReader(layer)); err != nil {
			t.Fatal(err)
		}
		layers = append(layers, map[string]any{
			"mediaType": bundleType, "digest": layerDigest.String(), "size": size,
		})
	}
	raw, err := json.Marshal(map[string]any{
		"schemaVersion": 2,
		"mediaType":     mediaTypeOCIManifest,
		"artifactType":  bundleType,
		"config": map[string]any{
			"mediaType": "application/vnd.oci.empty.v1+json",
			"digest":    cfgDigest.String(), "size": len(cfg),
		},
		"layers":      layers,
		"subject":     map[string]any{"mediaType": mediaTypeOCIManifest, "digest": subjectDigest, "size": 0},
		"annotations": map[string]string{"dev.sigstore.bundle.predicateType": "https://spdx.dev/Document"},
	})
	if err != nil {
		t.Fatal(err)
	}
	attDigest, err := st.PutManifest(ctx, storeRepo, mediaTypeOCIManifest, raw, "")
	if err != nil {
		t.Fatal(err)
	}

	fallback := strings.Replace(subjectDigest, "sha256:", "sha256-", 1)
	var idx struct {
		SchemaVersion int              `json:"schemaVersion"`
		MediaType     string           `json:"mediaType"`
		Manifests     []map[string]any `json:"manifests"`
	}
	idx.SchemaVersion, idx.MediaType = 2, "application/vnd.oci.image.index.v1+json"
	if payload, _, _, err := st.RawManifest(ctx, storeRepo, fallback); err == nil {
		if err := json.Unmarshal(payload, &idx); err != nil {
			t.Fatal(err)
		}
	}
	idx.Manifests = append(idx.Manifests, map[string]any{
		"mediaType": mediaTypeOCIManifest, "digest": attDigest.String(),
		"size": len(raw), "artifactType": bundleType,
	})
	idxRaw, err := json.Marshal(idx)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := st.PutManifest(ctx, storeRepo, idx.MediaType, idxRaw, fallback); err != nil {
		t.Fatal(err)
	}
	return attDigest.String()
}

// withSignatureBounds swaps the signature-artifact bounds for one test.
// The engine tests run sequentially (none calls t.Parallel), so the swap
// is not observed by any other test.
func withSignatureBounds(t *testing.T, b artifactBounds) {
	t.Helper()
	saved := signatureArtifactBounds
	signatureArtifactBounds = b
	t.Cleanup(func() { signatureArtifactBounds = saved })
}

// TestLargeUpstreamAttestationTravels is B-099 itself: an attestation
// artifact well above the former 4 MiB bound reaches the store and the
// destination with its subject, and the signature next to it still
// verifies.
func TestLargeUpstreamAttestationTravels(t *testing.T) {
	ctx := context.Background()
	env := newHappyEnv(t)
	dest := newDestRegistry(t)
	withDestination(t, env.eng, dest, config.Destination{}, nil)
	signManifestBundle(t, env.src.st, "ingredients/wordpress", env.idx.digest, env.kp)
	attDig := attachAttestation(t, env.src.st, "ingredients/wordpress", env.idx.digest, 5<<20)

	task, err := runSync(t, env.eng)
	if err != nil {
		t.Fatalf("run: %v", err)
	}
	if agg := task.Aggregate(); agg.Failed != 0 {
		t.Fatalf("aggregates = %+v (items %s), want nothing failed", agg, itemNames(task))
	}
	local := env.hostRepo + "/ingredients/wordpress"
	if _, _, _, err := env.dst.RawManifest(ctx, local, attDig); err != nil {
		t.Fatalf("the 5 MiB attestation did not reach the store: %v", err)
	}
	fp := fingerprintOf(t, env.kp)
	for _, name := range []string{wordpressRID + "/app", pushItemPrefix + wordpressRID + "/app"} {
		sig := itemByName(t, task, name).Signature
		wantSignature(t, name, sig, sigverify.StateVerified, fp)
		if sig != nil && len(sig.NotCopied) != 0 {
			t.Errorf("%s: not copied = %v, want everything copied", name, sig.NotCopied)
		}
	}
	// The referrers index crossed, and it lists the attestation.
	fallback := "sha256-" + strings.TrimPrefix(env.idx.digest, "sha256:")
	if d := destDigest(t, dest, local, fallback); d == "" {
		t.Error("the referrers fallback index did not travel to the destination")
	}
}

// TestUpstreamSignatureAboveTheBoundIsVisible: an artifact beyond the
// bounds is refused — per blob, and per artifact in all — and the refusal
// is on the item and its report row, in words, not only in the log. By
// default it blocks nothing.
func TestUpstreamSignatureAboveTheBoundIsVisible(t *testing.T) {
	for _, tc := range []struct {
		name   string
		bounds artifactBounds
		layers []int
		want   string
	}{
		{
			name: "per_blob", bounds: artifactBounds{perBlob: 1 << 20, total: 8 << 20},
			layers: []int{2 << 20}, want: "per-blob bound",
		},
		{
			name: "per_artifact", bounds: artifactBounds{perBlob: 1 << 20, total: 1 << 20},
			layers: []int{600 << 10, 600 << 10}, want: "per-artifact bound",
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			ctx := context.Background()
			withSignatureBounds(t, tc.bounds)
			env := newHappyEnv(t)
			signManifestBundle(t, env.src.st, "ingredients/wordpress", env.idx.digest, env.kp)
			attDig := attachAttestation(t, env.src.st, "ingredients/wordpress", env.idx.digest, tc.layers...)

			task, err := runSync(t, env.eng)
			if err != nil {
				t.Fatalf("run: %v", err)
			}
			if agg := task.Aggregate(); agg.Failed != 0 {
				t.Fatalf("aggregates = %+v (items %s): an oversized upstream signature must not block by default",
					agg, itemNames(task))
			}
			local := env.hostRepo + "/ingredients/wordpress"
			if _, _, _, err := env.dst.RawManifest(ctx, local, attDig); err == nil {
				t.Errorf("the oversized artifact %s reached the store", attDig)
			}
			item := itemByName(t, task, wordpressRID+"/app")
			// What did arrive still verifies; what did not is stated.
			wantSignature(t, "fetch item app", item.Signature, sigverify.StateVerified, fingerprintOf(t, env.kp))
			for where, sig := range map[string]*sigverify.Inspection{
				"item": item.Signature, "row": fetchResolution(t, task, wordpressRID, "app").Signature,
			} {
				if sig == nil || len(sig.NotCopied) != 1 || !strings.Contains(sig.NotCopied[0], attDig) ||
					!strings.Contains(sig.NotCopied[0], tc.want) {
					t.Fatalf("%s: not copied = %+v, want the artifact %s named with %q", where, sig, attDig, tc.want)
				}
				if !strings.Contains(sig.String(), "not copied") {
					t.Errorf("%s: rendered %q, want the failure in the text a report row prints", where, sig)
				}
			}
		})
	}
}

// TestRequiredSignatureNotCopiedBlocks: under
// trust.requireIngredientSignatures, a signature that could not be copied
// is a signature the zone does not hold — the recipe is withheld whole,
// as before B-099, and the item says why the signature is missing.
func TestRequiredSignatureNotCopiedBlocks(t *testing.T) {
	// Every real signature bundle is larger than this.
	withSignatureBounds(t, artifactBounds{perBlob: 64, total: 1 << 20})
	env := newHappyEnv(t)
	env.eng.trust = requiringTrust(t, nil, env.kp)
	signManifest(t, env.src.st, "charts/wordpress", env.chartDig, env.kp)
	signManifest(t, env.src.st, "models/embedding", env.modelDig, env.kp)
	signManifestBundle(t, env.src.st, "ingredients/wordpress", env.idx.digest, env.kp)

	task, err := runSync(t, env.eng)
	if err != nil {
		t.Fatalf("run: %v", err)
	}
	item := itemByName(t, task, wordpressRID+"/app")
	if item.Status != tasks.StatusFailed || item.Error == nil || item.Error.Code != taxonomy.CodeSignature {
		t.Fatalf("app item = %s / %+v, want failed with %s", item.Status, item.Error, taxonomy.CodeSignature)
	}
	if it := itemByName(t, task, wordpressRID+"/recipe"); it.Status != tasks.StatusFailed {
		t.Errorf("recipe item = %s, want failed: the recipe is withheld whole (R-19)", it.Status)
	}
	if item.Signature == nil || item.Signature.State != sigverify.StateNone || len(item.Signature.NotCopied) == 0 {
		t.Fatalf("app signature = %+v, want none, with the copy failure stated", item.Signature)
	}
	if recs, _ := env.dst.RecipeRecords(); len(recs) != 0 {
		t.Errorf("a withheld recipe was recorded: %+v", recs)
	}
}

// TestBoundedReaderRefusesMoreThanTheBound: the stream itself is bounded,
// whatever the manifest declared — a source serving more bytes than its
// descriptor said fails the read, so the store cancels the upload.
func TestBoundedReaderRefusesMoreThanTheBound(t *testing.T) {
	ok := &boundedReader{r: bytes.NewReader(make([]byte, 5)), left: 5, limit: 5, dgst: "sha256:x"}
	if n, err := io.Copy(io.Discard, ok); err != nil || n != 5 {
		t.Fatalf("exactly the bound: n=%d err=%v, want 5 bytes and no error", n, err)
	}
	over := &boundedReader{r: bytes.NewReader(make([]byte, 6)), left: 5, limit: 5, dgst: "sha256:x"}
	_, err := io.Copy(io.Discard, over)
	if err == nil || !strings.Contains(err.Error(), "5-byte per-blob bound") || !strings.Contains(err.Error(), "sha256:x") {
		t.Fatalf("one byte over: err=%v, want the bound and the blob named", err)
	}
}
