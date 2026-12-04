// SPDX-License-Identifier: GPL-3.0-only
// Copyright © 2026 infraBuilder SASU and contributors

package specver_test

import (
	"errors"
	"strings"
	"testing"

	spec "github.com/tobby-fetch/recipe-spec/recipe/v1alpha1"

	"github.com/tobby-fetch/tobby-fetch/internal/specver"
)

func doc(apiVersion string) []byte {
	return []byte("apiVersion: " + apiVersion + "\nkind: Recipe\nmetadata:\n  name: x\n")
}

func TestExplainRecognisedButUnreadVersions(t *testing.T) {
	cases := []struct {
		apiVersion string
		want       []string
	}{
		{"recipe.tobbyfetch.dev/v1", []string{"does not read yet", "arrives with Tobby 1.0", "recipe.tobbyfetch.dev/v1alpha1"}},
		{"recipe.tobbyfetch.dev/v1beta1", []string{"not a version", "recipe.tobbyfetch.dev/v1alpha1", "Tobby 1.0"}},
		{"recipe.tobbyfetch.dev/v2", []string{"not a version", "recipe.tobbyfetch.dev/v1alpha1"}},
	}
	for _, tc := range cases {
		t.Run(tc.apiVersion, func(t *testing.T) {
			_, err := spec.ParseRecipe(doc(tc.apiVersion))
			if err == nil {
				t.Fatal("the SDK accepted the document")
			}
			got := specver.Explain(err)
			msg := got.Error()
			for _, w := range tc.want {
				if !strings.Contains(msg, w) {
					t.Errorf("message %q lacks %q", msg, w)
				}
			}
			if strings.Contains(msg, "this package supports") {
				t.Errorf("the SDK wording leaked through: %q", msg)
			}
			var list spec.ErrorList
			if !errors.As(got, &list) || len(list.ByRule(spec.RuleAPIVersion)) != 1 {
				t.Errorf("the rewritten error no longer unwraps to the api-version rule: %v", got)
			}
		})
	}
}

func TestExplainLeavesOtherErrorsAlone(t *testing.T) {
	_, foreign := spec.ParseRecipe(doc("apps/v1"))
	_, missing := spec.ParseRecipe([]byte("kind: Recipe\n"))
	for name, err := range map[string]error{"foreign group": foreign, "missing": missing, "plain": errors.New("boom")} {
		if err == nil {
			t.Fatalf("%s: no error to test", name)
		}
		if got := specver.Explain(err); got.Error() != err.Error() {
			t.Errorf("%s: %q became %q", name, err, got)
		}
	}
	if specver.Explain(nil) != nil {
		t.Error("nil became an error")
	}
}
