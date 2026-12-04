// SPDX-License-Identifier: GPL-3.0-only
// Copyright © 2026 infraBuilder SASU and contributors

// Package specver turns the recipe-spec SDK's refusal of a document's
// apiVersion into a message that says what is actually going on (B-098).
//
// The SDK this build links reads one version, v1alpha1, and says so in a
// terse "this package supports ... only". That is accurate and useless to
// an author who wrote recipe.tobbyfetch.dev/v1 because the format is
// versioned and v1 sounds like the right one: the version is real, it is
// just not read by Tobby 0.x. The wrapper lives here, not in the SDK
// (a dependency), and every path that reads a recipe document goes through
// it, so the refusal reads the same from the CLI, the API and the UI.
package specver

import (
	"errors"
	"fmt"
	"strings"

	spec "github.com/tobby-fetch/recipe-spec/recipe/v1alpha1"
)

const (
	group = "recipe.tobbyfetch.dev/"
	// unsupportedPrefix is how the SDK opens its apiVersion refusal; the
	// declared value follows, quoted.
	unsupportedPrefix = "unsupported apiVersion "
)

// Explain rewrites the apiVersion refusal inside err when the declared
// version belongs to the recipe group but is not the one this build reads.
// Any other error, including an apiVersion refusal for a foreign group
// (or none at all), is returned untouched.
func Explain(err error) error {
	var list spec.ErrorList
	if err == nil || !errors.As(err, &list) {
		return err
	}
	changed := false
	out := make(spec.ErrorList, len(list))
	for i, fe := range list {
		out[i] = fe
		if fe == nil || fe.Rule != spec.RuleAPIVersion {
			continue
		}
		msg, ok := explainMessage(fe.Message)
		if !ok {
			continue
		}
		cp := *fe
		cp.Message = msg
		out[i] = &cp
		changed = true
	}
	if !changed {
		return err
	}
	return out
}

func explainMessage(msg string) (string, bool) {
	rest, ok := strings.CutPrefix(msg, unsupportedPrefix+`"`)
	if !ok {
		return "", false
	}
	declared, _, ok := strings.Cut(rest, `"`)
	if !ok || !strings.HasPrefix(declared, group) || declared == spec.APIVersion {
		return "", false
	}
	if declared == group+"v1" {
		return fmt.Sprintf("%q is a version of the recipe format that this version of Tobby does not read yet: "+
			"the v1 format arrives with Tobby 1.0, and Tobby 0.x reads %q only. "+
			"Write the document as apiVersion: %s", declared, spec.APIVersion, spec.APIVersion), true
	}
	return fmt.Sprintf("%q is not a version of the recipe format that this version of Tobby reads: "+
		"it reads %q only (the v1 format arrives with Tobby 1.0). "+
		"Write the document as apiVersion: %s", declared, spec.APIVersion, spec.APIVersion), true
}
