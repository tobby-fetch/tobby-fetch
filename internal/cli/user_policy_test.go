// SPDX-License-Identifier: GPL-3.0-only
// Copyright © 2026 infraBuilder SASU and contributors

package cli

import (
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/tobby-fetch/tobby-fetch/internal/auth"
	"github.com/tobby-fetch/tobby-fetch/internal/taxonomy"
)

// TestUserCommandsEnforceThePasswordPolicy: the host commands set
// passwords too, so they apply auth.password exactly as the running
// instance does — the secure default without configuration, the
// configured policy with one (FR-075).
func TestUserCommandsEnforceThePasswordPolicy(t *testing.T) {
	state := t.TempDir()
	if _, err := runWithStdin("abc\n", "user", "add", "alexis",
		"--state-root", state, "--password-stdin"); !isTaxonomy(err, taxonomy.CodePasswordPolicy) {
		t.Fatalf("user add with a 3-character password = %v, want TBY-AUTH-020", err)
	}
	if _, err := runWithStdin("Tb.2026_pw-pass-ok\n", "user", "add", "alexis",
		"--state-root", state, "--password-stdin"); err != nil {
		t.Fatal(err)
	}
	if _, err := runWithStdin("abc\n", "user", "passwd", "alexis",
		"--state-root", state, "--password-stdin"); !isTaxonomy(err, taxonomy.CodePasswordPolicy) {
		t.Fatalf("user passwd with a 3-character password = %v, want TBY-AUTH-020", err)
	}

	// A configuration raising the policy is honoured by the host command.
	cfg := filepath.Join(t.TempDir(), "tobby.yaml")
	if err := os.WriteFile(cfg, []byte("auth:\n  password:\n    minLength: 30\n    passphraseLength: 40\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := runWithStdin("Tb.2026_n3w-pw-ok\n", "user", "passwd", "alexis", "--config", cfg,
		"--state-root", state, "--password-stdin"); !isTaxonomy(err, taxonomy.CodePasswordPolicy) {
		t.Errorf("user passwd under minLength 30 = %v, want TBY-AUTH-020", err)
	}
	s, err := auth.Open(state)
	if err != nil {
		t.Fatal(err)
	}
	if _, ok := s.VerifyPassword("alexis", "Tb.2026_pw-pass-ok", time.Now()); !ok {
		t.Error("a refused change replaced the password")
	}
}
