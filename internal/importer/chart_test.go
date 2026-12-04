// SPDX-License-Identifier: GPL-3.0-only
// Copyright © 2026 infraBuilder SASU and contributors

package importer

import (
	"context"
	"encoding/json"
	"os"
	"strings"
	"testing"

	"github.com/google/go-containerregistry/pkg/name"
	v1 "github.com/google/go-containerregistry/pkg/v1"
	"github.com/google/go-containerregistry/pkg/v1/mutate"
	"github.com/google/go-containerregistry/pkg/v1/remote"
	"github.com/google/go-containerregistry/pkg/v1/static"
	"github.com/google/go-containerregistry/pkg/v1/types"
)

// helmChartProvenanceMediaType is the layer `helm push` adds for a signed
// chart: the clear-signed .prov file, not a gzip archive.
const helmChartProvenanceMediaType = "application/vnd.cncf.helm.chart.provenance.v1.prov"

// provLayer is a fake provenance layer — PGP clear-signed text, which is
// exactly what made `gzip: invalid header` surface when read as the chart.
func provLayer() v1.Layer {
	return static.NewLayer([]byte("-----BEGIN PGP SIGNED MESSAGE-----\nHash: SHA512\n\nname: wordpress\n"),
		types.MediaType(helmChartProvenanceMediaType))
}

// chartWithLayers rebuilds the chartImage content layer into an artifact
// whose layers come in the given order: "prov", "content", or "other".
func chartWithLayers(t *testing.T, order ...string) v1.Image {
	t.Helper()
	ls, err := chartImage(t, true).Layers()
	if err != nil {
		t.Fatal(err)
	}
	content := ls[0]
	var layers []v1.Layer
	for _, k := range order {
		switch k {
		case "prov":
			layers = append(layers, provLayer())
		case "content":
			layers = append(layers, content)
		case "other":
			layers = append(layers, static.NewLayer([]byte("x"), types.MediaType("application/octet-stream")))
		}
	}
	img, err := mutate.AppendLayers(emptyImage(), layers...)
	if err != nil {
		t.Fatal(err)
	}
	return mutate.ConfigMediaType(img, helmConfigMediaType)
}

// TestChartContentLayerSelection locks B-097: the chart archive is the
// layer of the Helm content media type wherever it sits — a provenance
// layer listed first (cert-manager) no longer breaks the FR-024 read —
// and the plain one-layer chart still reads.
func TestChartContentLayerSelection(t *testing.T) {
	for _, tc := range []struct {
		name    string
		img     v1.Image
		wantErr string
	}{
		{"single content layer", chartImage(t, true), ""},
		{"provenance first", chartWithLayers(t, "prov", "content"), ""},
		{"provenance last", chartWithLayers(t, "content", "prov"), ""},
		{"no content layer", chartWithLayers(t, "prov", "other"), "no content layer"},
		{"two content layers", chartWithLayers(t, "content", "prov", "content"), "2 content layers"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			rows, err := VerifyChart(tc.img)
			if tc.wantErr != "" {
				if err == nil || !strings.Contains(err.Error(), tc.wantErr) {
					t.Fatalf("err = %v, want %q", err, tc.wantErr)
				}
				return
			}
			if err != nil {
				t.Fatalf("VerifyChart: %v", err)
			}
			if len(rows) != 1 || rows[0].Name != "mariadb" || !rows[0].Embedded {
				t.Errorf("dependency report = %+v", rows)
			}
		})
	}
}

// TestImportChartWithProvenanceFirst runs the whole unit import of a signed
// chart (provenance layer first): it lands bit-exactly — both layers, the
// upstream digest — with its dependency report.
func TestImportChartWithProvenanceFirst(t *testing.T) {
	host := upstream(t)
	dst := destStore(t)
	ctx := context.Background()

	ref := host + "/jetstack/charts/signed:1.0.0"
	r, _ := name.ParseReference(ref)
	img := chartWithLayers(t, "prov", "content")
	if err := remote.Write(r, img); err != nil {
		t.Fatal(err)
	}
	want, err := img.Digest()
	if err != nil {
		t.Fatal(err)
	}
	rep, err := Inspect(ctx, ref, dst)
	if err != nil {
		t.Fatal(err)
	}
	task := runTask(t, dst, ref, itemsFromReport(rep, nil))
	if agg := task.Aggregate(); agg.Done != 1 {
		t.Fatalf("signed chart import failed: %+v / %+v", task.Error, task.Items)
	}
	if len(task.ChartDependencies) != 1 || !task.ChartDependencies[0].Embedded {
		t.Errorf("dependency report = %+v", task.ChartDependencies)
	}
	payload, _, got, err := dst.RawManifest(ctx, rep.Repository, "1.0.0")
	if err != nil {
		t.Fatal(err)
	}
	man := &storedManifest{}
	if err := json.Unmarshal(payload, man); err != nil {
		t.Fatal(err)
	}
	if got != want.String() || len(man.Layers) != 2 {
		t.Errorf("stored %s with %d layers, want bit-exact %s with 2", got, len(man.Layers), want)
	}
}

// TestCertManagerChartReal reads the real B-097 reproducer from quay.io —
// opt-in (TOBBY_TEST_NETWORK=1), the unit suite never touches the network.
func TestCertManagerChartReal(t *testing.T) {
	if os.Getenv("TOBBY_TEST_NETWORK") != "1" {
		t.Skip("set TOBBY_TEST_NETWORK=1 to read quay.io/jetstack/charts/cert-manager")
	}
	const ref = "quay.io/jetstack/charts/cert-manager@sha256:e482675aec32862d323a9218293ff7de81192337998615e4378c56498473f240"
	r, err := name.ParseReference(ref)
	if err != nil {
		t.Fatal(err)
	}
	img, err := remote.Image(r)
	if err != nil {
		t.Fatal(err)
	}
	man, err := img.Manifest()
	if err != nil {
		t.Fatal(err)
	}
	if len(man.Layers) < 2 || string(man.Layers[0].MediaType) != helmChartProvenanceMediaType {
		t.Fatalf("reproducer no longer lists provenance first: %+v", man.Layers)
	}
	rows, err := VerifyChart(img)
	if err != nil {
		t.Fatalf("VerifyChart(cert-manager v1.21.3): %v", err)
	}
	t.Logf("cert-manager v1.21.3 read: %d layers, dependency rows %+v", len(man.Layers), rows)
}
