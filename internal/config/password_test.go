// SPDX-License-Identifier: GPL-3.0-only
// Copyright © 2026 infraBuilder SASU and contributors

package config

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/tobby-fetch/tobby-fetch/internal/auth"
)

// TestPasswordPolicyDefaults: an instance configured with nothing gets the
// secure default (FR-075), identical to the store's own.
func TestPasswordPolicyDefaults(t *testing.T) {
	cfg := Default()
	p := cfg.Auth.Password
	if p.MinLength != 15 || p.MaxLength != 128 || p.MinCharClasses != 3 || p.PassphraseLength != 24 ||
		p.MinUniqueChars != 6 || !p.RejectAccountName || p.ForbiddenFile != "" {
		t.Errorf("auth.password defaults = %+v", p)
	}
	pol, err := p.PasswordPolicy()
	if err != nil {
		t.Fatal(err)
	}
	d := auth.DefaultPasswordPolicy()
	if pol.MinLength != d.MinLength || pol.MaxLength != d.MaxLength || pol.MinCharClasses != d.MinCharClasses ||
		pol.PassphraseLength != d.PassphraseLength || pol.MinUniqueChars != d.MinUniqueChars ||
		pol.RejectAccountName != d.RejectAccountName {
		t.Errorf("configured default %+v differs from the store default %+v", pol, d)
	}
}

// TestPasswordPolicyFileKeys: every key is settable from the file,
// including turning the boolean off over its true default.
func TestPasswordPolicyFileKeys(t *testing.T) {
	list := filepath.Join(t.TempDir(), "breached.txt")
	if err := os.WriteFile(list, []byte("Winter2026!-tobby\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	path := writeFile(t, `mode: mirror
auth:
  password:
    minLength: 20
    maxLength: 256
    minCharClasses: 4
    passphraseLength: 0
    minUniqueChars: 10
    rejectAccountName: false
    forbiddenFile: `+list+`
`)
	cfg, err := Load(path, true)
	if err != nil {
		t.Fatal(err)
	}
	want := AuthPassword{MinLength: 20, MaxLength: 256, MinCharClasses: 4, MinUniqueChars: 10, ForbiddenFile: list}
	if cfg.Auth.Password != want {
		t.Errorf("auth.password = %+v, want %+v", cfg.Auth.Password, want)
	}
	pol, err := cfg.Auth.Password.PasswordPolicy()
	if err != nil {
		t.Fatal(err)
	}
	if _, ok := pol.Forbidden["winter2026!-tobby"]; !ok || pol.ForbiddenSource != "breached.txt" {
		t.Errorf("forbidden list not loaded: %v %q", pol.Forbidden, pol.ForbiddenSource)
	}
}

// TestPasswordPolicyBounds: below the hard floors a setting no longer
// describes a password policy, and the configuration is refused.
func TestPasswordPolicyBounds(t *testing.T) {
	for name, c := range map[string]struct {
		mutate func(*AuthPassword)
		want   string
	}{
		"minLength below 8":       {func(p *AuthPassword) { p.MinLength = 3 }, "auth.password.minLength must be at least 8"},
		"maxLength below 64":      {func(p *AuthPassword) { p.MaxLength = 32 }, "auth.password.maxLength must lie between 64 and 1024"},
		"maxLength above 1024":    {func(p *AuthPassword) { p.MaxLength = 4096 }, "auth.password.maxLength must lie between 64 and 1024"},
		"max below min":           {func(p *AuthPassword) { p.MinLength, p.MaxLength = 100, 64 }, "is below auth.password.minLength"},
		"five classes":            {func(p *AuthPassword) { p.MinCharClasses = 5 }, "auth.password.minCharClasses must lie between 0 and 4"},
		"passphrase below min":    {func(p *AuthPassword) { p.PassphraseLength = 10 }, "auth.password.passphraseLength (10) must be 0 or at least"},
		"unique above min length": {func(p *AuthPassword) { p.MinUniqueChars = 16 }, "auth.password.minUniqueChars must lie between 0 and"},
		"negative unique":         {func(p *AuthPassword) { p.MinUniqueChars = -1 }, "auth.password.minUniqueChars must lie between 0 and"},
	} {
		t.Run(name, func(t *testing.T) {
			cfg := Default()
			cfg.Mode = ModeMirror
			c.mutate(&cfg.Auth.Password)
			err := cfg.Validate()
			if err == nil || !strings.Contains(err.Error(), c.want) {
				t.Errorf("Validate = %v, want %q", err, c.want)
			}
		})
	}

	// The floor itself, with every optional rule off, is accepted: it is
	// an explicit opt-in, announced at startup, not an error.
	cfg := Default()
	cfg.Mode = ModeMirror
	cfg.Auth.Password = AuthPassword{MinLength: 8, MaxLength: 64}
	if err := cfg.Validate(); err != nil {
		t.Errorf("the minimal policy is refused: %v", err)
	}
}
