// SPDX-License-Identifier: GPL-3.0-only
// Copyright © 2026 infraBuilder SASU and contributors

package auth

import (
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/tobby-fetch/tobby-fetch/internal/taxonomy"
)

// TestDefaultPolicyRules pins the secure default: what passes, what is
// refused and for which rule. The three-character password that motivated
// the policy is the first case.
func TestDefaultPolicyRules(t *testing.T) {
	p := DefaultPasswordPolicy()
	for name, c := range map[string]struct {
		account, password string
		want              PasswordPolicyError // only the flags are compared
		ok                bool
	}{
		"three characters":            {"alexis", "abc", PasswordPolicyError{TooShort: true, Classes: true, Unique: true}, false},
		"long but one class":          {"alexis", "abcdefghijklmnop", PasswordPolicyError{Classes: true}, false},
		"two classes, under 24":       {"alexis", "abcdefgh12345678", PasswordPolicyError{Classes: true}, false},
		"three classes, 15 chars":     {"alexis", "Abcdefgh1234567", PasswordPolicyError{}, true},
		"passphrase exempt":           {"alexis", "correct horse battery staple", PasswordPolicyError{}, true},
		"repeated character":          {"alexis", strings.Repeat("a", 30), PasswordPolicyError{Unique: true}, false},
		"two characters alternating":  {"alexis", strings.Repeat("aB1", 10), PasswordPolicyError{Unique: true}, false},
		"contains the account name":   {"alexis", "Alexis-2026-secure", PasswordPolicyError{Name: true}, false},
		"short account names ignored": {"op", "Operator-2026-secure", PasswordPolicyError{}, true},
		"too long":                    {"alexis", strings.Repeat("Ab1-xyz", 20), PasswordPolicyError{TooLong: true}, false},
		"length counts characters":    {"alexis", "Élégance-çà-été-1", PasswordPolicyError{}, true},
	} {
		t.Run(name, func(t *testing.T) {
			err := p.Check(c.account, c.password)
			if c.ok {
				if err != nil {
					t.Fatalf("Check = %v, want accepted", err)
				}
				return
			}
			var pe *PasswordPolicyError
			if !errors.As(err, &pe) || !errors.Is(err, ErrPasswordPolicy) {
				t.Fatalf("Check = %v, want a *PasswordPolicyError", err)
			}
			got := [6]bool{pe.TooShort, pe.TooLong, pe.Classes, pe.Unique, pe.Name, pe.Forbidden}
			want := [6]bool{c.want.TooShort, c.want.TooLong, c.want.Classes, c.want.Unique, c.want.Name, c.want.Forbidden}
			if got != want {
				t.Errorf("broken rules = %v, want %v", got, want)
			}
			if strings.Contains(err.Error(), c.password) {
				t.Error("the refusal quotes the password (NFR-015)")
			}
		})
	}
}

// TestPolicyIsEnforcedByTheStore proves the policy holds at the store, the
// one place every surface goes through, and is secure from Open on.
func TestPolicyIsEnforcedByTheStore(t *testing.T) {
	s := newStore(t)
	if err := s.AddAccount("alexis", RoleAdmin, "abc", t0); !errors.Is(err, ErrPasswordPolicy) {
		t.Fatalf("AddAccount with a 3-character password = %v, want ErrPasswordPolicy", err)
	}
	if s.HasAccounts() {
		t.Fatal("a refused account was written")
	}
	if err := s.AddAccount("alexis", RoleAdmin, "Tb.2026_pw-pass-ok", t0); err != nil {
		t.Fatal(err)
	}
	if err := s.SetPassword("alexis", "abc", t0); !errors.Is(err, ErrPasswordPolicy) {
		t.Fatalf("SetPassword with a 3-character password = %v, want ErrPasswordPolicy", err)
	}
	if _, ok := s.VerifyPassword("alexis", "Tb.2026_pw-pass-ok", t0); !ok {
		t.Error("a refused change replaced the password")
	}

	// A configured policy replaces the default.
	s.SetPasswordPolicy(PasswordPolicy{MinLength: 8, MaxLength: 64})
	if err := s.SetPassword("alexis", "abcdefgh", t0); err != nil {
		t.Errorf("SetPassword under a relaxed policy = %v", err)
	}
}

// TestTakenNameIsReportedBeforeThePassword: a refused password for an
// account that cannot be created anyway would be wasted effort.
func TestTakenNameIsReportedBeforeThePassword(t *testing.T) {
	s := newStore(t)
	if err := s.AddAccount("alexis", RoleAdmin, "Tb.2026_pw-pass-ok", t0); err != nil {
		t.Fatal(err)
	}
	if err := s.AddAccount("alexis", RoleViewer, "x", t0); !errors.Is(err, ErrExists) {
		t.Errorf("AddAccount on a taken name with a weak password = %v, want ErrExists", err)
	}
}

func TestForbiddenPasswordsFile(t *testing.T) {
	path := filepath.Join(t.TempDir(), "breached.txt")
	list := "# breached passwords\n\nCorrectHorse2026!\r\nTr0ub4dor&3-xxxxx\n"
	if err := os.WriteFile(path, []byte(list), 0o600); err != nil {
		t.Fatal(err)
	}
	set, err := ReadForbiddenPasswords(path)
	if err != nil {
		t.Fatal(err)
	}
	if len(set) != 2 {
		t.Fatalf("read %d entries, want 2 (comments and blank lines skipped)", len(set))
	}
	p := DefaultPasswordPolicy()
	p.Forbidden, p.ForbiddenSource = set, "breached.txt"
	err = p.Check("alexis", "correcthorse2026!") // case-insensitive
	var pe *PasswordPolicyError
	if !errors.As(err, &pe) || !pe.Forbidden {
		t.Fatalf("Check of a listed password = %v, want the forbidden rule", err)
	}
	m := taxonomy.Localize("en", pe.Taxonomy())
	if !strings.Contains(m.Cause, "breached.txt") || strings.Contains(m.Cause, "orrect") {
		t.Errorf("cause = %q: want the list named, never the password", m.Cause)
	}
	if _, err := ReadForbiddenPasswords(filepath.Join(t.TempDir(), "missing")); err == nil {
		t.Error("a missing list was accepted")
	}
}

// TestPolicyRefusalNamesEveryBrokenRule checks the TBY-AUTH-020 rendering
// in both languages: every broken rule, nothing about the unbroken ones.
func TestPolicyRefusalNamesEveryBrokenRule(t *testing.T) {
	p := DefaultPasswordPolicy()
	_, ok := PolicyProblem(errors.New("unrelated"))
	if ok {
		t.Fatal("PolicyProblem matched an unrelated error")
	}
	e, ok := PolicyProblem(p.Check("alexis", "alexis"))
	if !ok {
		t.Fatal("no TBY-AUTH-020 for a policy refusal")
	}
	if e.Code() != taxonomy.CodePasswordPolicy {
		t.Fatalf("code = %s", e.Code())
	}
	en := taxonomy.Localize("en", e)
	for _, want := range []string{"shorter than 15", "fewer than 3", "24 characters", "account name alexis"} {
		if !strings.Contains(en.Cause, want) {
			t.Errorf("en cause misses %q: %s", want, en.Cause)
		}
	}
	if strings.Contains(en.Cause, "longer than") || strings.Contains(en.Cause, "forbidden") {
		t.Errorf("en cause names an unbroken rule: %s", en.Cause)
	}
	fr := taxonomy.Localize("fr", e)
	if !strings.Contains(fr.Cause, "moins de 15") || !strings.Contains(fr.Action, "auth.password") {
		t.Errorf("fr message = %q / %q", fr.Cause, fr.Action)
	}
}

func TestWeakerThanDefault(t *testing.T) {
	d := DefaultPasswordPolicy()
	if w := d.WeakerThanDefault(); len(w) != 0 {
		t.Errorf("the default reports itself weaker: %v", w)
	}
	strong := d
	strong.MinLength, strong.MinCharClasses = 20, 4
	if w := strong.WeakerThanDefault(); len(w) != 0 {
		t.Errorf("a stronger policy reports itself weaker: %v", w)
	}
	weak := PasswordPolicy{MinLength: 8, MaxLength: 64}
	w := weak.WeakerThanDefault()
	for _, key := range []string{"auth.password.minLength", "auth.password.minCharClasses", "auth.password.minUniqueChars", "auth.password.rejectAccountName"} {
		if !slices.Contains(w, key) {
			t.Errorf("weaker settings %v miss %s", w, key)
		}
	}
}

// TestWeakPasswordFlaggedAtSignIn: a password set before the policy (or
// under a weaker one) is caught at the next full verification — the only
// other moment the tool sees it in clear — and cleared by a change.
func TestWeakPasswordFlaggedAtSignIn(t *testing.T) {
	s := newStore(t)
	s.SetPasswordPolicy(PasswordPolicy{MinLength: 8, MaxLength: 64}) // the "before" world
	if err := s.AddAccount("alexis", RoleAdmin, "abcdefgh", t0); err != nil {
		t.Fatal(err)
	}
	if s.WeakPassword("alexis") {
		t.Fatal("flagged before any sign-in")
	}
	s.SetPasswordPolicy(DefaultPasswordPolicy())
	if _, ok := s.VerifyPassword("alexis", "abcdefgh", t0); !ok {
		t.Fatal("a weak existing password must still sign in")
	}
	if !s.WeakPassword("alexis") || !slices.Equal(s.WeakPasswords(), []string{"alexis"}) {
		t.Fatal("a password below the policy was not flagged at sign-in")
	}
	// The flag is persisted with the account.
	reopened, err := Open(filepath.Dir(s.path))
	if err != nil {
		t.Fatal(err)
	}
	if !reopened.WeakPassword("alexis") {
		t.Error("the flag did not survive a reopen")
	}
	if err := s.SetPassword("alexis", "Tb.2026_pw-pass-ok", t0); err != nil {
		t.Fatal(err)
	}
	if s.WeakPassword("alexis") || len(s.WeakPasswords()) != 0 {
		t.Error("a password change did not clear the flag")
	}
	if _, ok := s.VerifyPassword("alexis", "Tb.2026_pw-pass-ok", t0.Add(2*verifyCacheTTL)); !ok || s.WeakPassword("alexis") {
		t.Error("a compliant password was flagged at sign-in")
	}
}
