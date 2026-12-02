// SPDX-License-Identifier: GPL-3.0-only
// Copyright © 2026 infraBuilder SASU and contributors

package auth

import (
	"bufio"
	"errors"
	"fmt"
	"io"
	"os"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/tobby-fetch/tobby-fetch/internal/taxonomy"
)

// Password policy (FR-075: secure by default).
//
// Local accounts are a single authentication factor: whoever holds the
// password holds the role, admin included, and the machine surfaces
// (docker, helm, oras, the API) accept it on every request. The policy
// is therefore the one a single-factor credential calls for in 2026:
//
//   - length first. NIST SP 800-63B rev. 4 (2025) sets 15 characters as
//     the floor of a password used as the only factor, and asks verifiers
//     to accept at least 64. Length is what defeats offline guessing.
//   - composition, kept but bounded. NIST no longer requires it; the ANSSI
//     guide on passwords still weighs the alphabet in its entropy table,
//     and so do most of the audit grids a tool like this one is measured
//     against. Three of the four classes are required — unless the
//     password is a passphrase of passphraseLength characters or more,
//     whose length alone carries more entropy than the composition rule
//     would add.
//   - no degenerate strings: a minimum count of distinct characters
//     refuses "aaaaaaaaaaaaaaaa" and "abababababababab", which satisfy a
//     length rule and nothing else.
//   - no password built on the account name.
//   - an optional list of forbidden passwords, read from a file the
//     operator provides — typically a breached-password corpus. Nothing
//     is fetched (NFR-019): the list travels like any other file.
//
// Deliberately absent: periodic expiry (NIST and ANSSI both advise
// against forced rotation) and any rule on existing hashes — the policy
// applies when a password is set, the only moment the tool sees it in
// clear outside a login.

// The secure defaults of the policy. A configuration may raise them freely;
// lowering one is a visible opt-in (WeakerThanDefault).
const (
	DefaultPasswordMinLength        = 15
	DefaultPasswordMaxLength        = 128
	DefaultPasswordMinCharClasses   = 3
	DefaultPasswordPassphraseLength = 24
	DefaultPasswordMinUniqueChars   = 6
)

// Hard bounds no configuration crosses: below them the setting no longer
// describes a password policy.
const (
	// PasswordMinLengthFloor is the absolute minimum of minLength (NIST
	// SP 800-63B rev. 4: 8 characters even with a second factor).
	PasswordMinLengthFloor = 8
	// PasswordMaxLengthFloor is the smallest maxLength accepted: verifiers
	// must take passwords of at least 64 characters (NIST SP 800-63B).
	PasswordMaxLengthFloor = 64
	// PasswordMaxLengthCeiling bounds maxLength. argon2id hashes any length
	// at the same cost, so the bound only keeps request documents small.
	PasswordMaxLengthCeiling = 1024
	// accountNameMinCheck is the shortest account name looked for inside a
	// password: a one- or two-letter login would refuse half the alphabet.
	accountNameMinCheck = 3
)

// PasswordPolicy is the rule set a new password must satisfy. The zero
// value checks nothing; DefaultPasswordPolicy is the secure default.
type PasswordPolicy struct {
	// MinLength and MaxLength bound the length, in Unicode code points.
	MinLength int
	MaxLength int
	// MinCharClasses is how many of the four classes — lower case, upper
	// case, digits, symbols (everything else, space included) — the
	// password must mix. 0 disables the rule.
	MinCharClasses int
	// PassphraseLength exempts a password at least this long from
	// MinCharClasses. 0 disables the exemption.
	PassphraseLength int
	// MinUniqueChars is the minimum count of distinct characters. 0
	// disables the rule.
	MinUniqueChars int
	// RejectAccountName refuses a password containing the account name,
	// case-insensitively.
	RejectAccountName bool
	// Forbidden is the set of refused passwords, lower-cased. Nil checks
	// nothing.
	Forbidden map[string]struct{}
	// ForbiddenSource names the list in refusals: the file's base name,
	// never its contents.
	ForbiddenSource string
}

// DefaultPasswordPolicy returns the secure default policy.
func DefaultPasswordPolicy() PasswordPolicy {
	return PasswordPolicy{
		MinLength:         DefaultPasswordMinLength,
		MaxLength:         DefaultPasswordMaxLength,
		MinCharClasses:    DefaultPasswordMinCharClasses,
		PassphraseLength:  DefaultPasswordPassphraseLength,
		MinUniqueChars:    DefaultPasswordMinUniqueChars,
		RejectAccountName: true,
	}
}

// ErrPasswordPolicy is matched by every *PasswordPolicyError.
var ErrPasswordPolicy = errors.New("the password does not meet the password policy")

// PasswordPolicyError lists the rules a refused password broke, with the
// policy that was applied, so every surface can say exactly what to fix.
// It never carries the password (NFR-015).
type PasswordPolicyError struct {
	Policy PasswordPolicy
	// Account is the account the password was meant for: the name rule
	// quotes it.
	Account   string
	TooShort  bool
	TooLong   bool
	Classes   bool
	Unique    bool
	Name      bool
	Forbidden bool
}

func (e *PasswordPolicyError) Error() string {
	var broken []string
	if e.TooShort {
		broken = append(broken, fmt.Sprintf("shorter than %d characters", e.Policy.MinLength))
	}
	if e.TooLong {
		broken = append(broken, fmt.Sprintf("longer than %d characters", e.Policy.MaxLength))
	}
	if e.Classes {
		broken = append(broken, fmt.Sprintf("fewer than %d character classes", e.Policy.MinCharClasses))
	}
	if e.Unique {
		broken = append(broken, fmt.Sprintf("fewer than %d distinct characters", e.Policy.MinUniqueChars))
	}
	if e.Name {
		broken = append(broken, "contains the account name")
	}
	if e.Forbidden {
		broken = append(broken, "in the list of forbidden passwords")
	}
	return "auth: " + ErrPasswordPolicy.Error() + ": " + strings.Join(broken, ", ")
}

// Is makes errors.Is(err, ErrPasswordPolicy) hold.
func (e *PasswordPolicyError) Is(target error) bool { return target == ErrPasswordPolicy }

// Check reports whether password may be set on account. It returns nil or
// a *PasswordPolicyError naming every broken rule — all of them at once,
// so a refused user fixes the password in one attempt.
func (p *PasswordPolicy) Check(account, password string) error {
	e := &PasswordPolicyError{Policy: *p, Account: account}
	n := utf8.RuneCountInString(password)
	if n < p.MinLength {
		e.TooShort = true
	}
	if p.MaxLength > 0 && n > p.MaxLength {
		e.TooLong = true
	}
	if p.MinCharClasses > 0 && (p.PassphraseLength == 0 || n < p.PassphraseLength) &&
		charClasses(password) < p.MinCharClasses {
		e.Classes = true
	}
	if p.MinUniqueChars > 0 && uniqueChars(password) < p.MinUniqueChars {
		e.Unique = true
	}
	if p.RejectAccountName && utf8.RuneCountInString(account) >= accountNameMinCheck &&
		strings.Contains(strings.ToLower(password), strings.ToLower(account)) {
		e.Name = true
	}
	if p.Forbidden != nil {
		if _, ok := p.Forbidden[strings.ToLower(password)]; ok {
			e.Forbidden = true
		}
	}
	if e.TooShort || e.TooLong || e.Classes || e.Unique || e.Name || e.Forbidden {
		return e
	}
	return nil
}

// WeakerThanDefault names the settings of p set below the secure default,
// in configuration-key form, so the opt-in can be logged at startup
// (FR-075: removing security is explicit and visible, never silent).
func (p *PasswordPolicy) WeakerThanDefault() []string {
	d := DefaultPasswordPolicy()
	var weaker []string
	if p.MinLength < d.MinLength {
		weaker = append(weaker, "auth.password.minLength")
	}
	if p.MinCharClasses < d.MinCharClasses {
		weaker = append(weaker, "auth.password.minCharClasses")
	}
	if p.MinCharClasses > 0 && p.PassphraseLength > 0 && p.PassphraseLength < d.PassphraseLength {
		weaker = append(weaker, "auth.password.passphraseLength")
	}
	if p.MinUniqueChars < d.MinUniqueChars {
		weaker = append(weaker, "auth.password.minUniqueChars")
	}
	if !p.RejectAccountName {
		weaker = append(weaker, "auth.password.rejectAccountName")
	}
	return weaker
}

// charClasses counts the classes present in s among lower case, upper
// case, digits and symbols. Letters without case (most non-Latin scripts)
// count as symbols: they enlarge the alphabet just as much.
func charClasses(s string) int {
	var lower, upper, digit, other bool
	for _, r := range s {
		switch {
		case unicode.IsLower(r):
			lower = true
		case unicode.IsUpper(r):
			upper = true
		case unicode.IsDigit(r):
			digit = true
		default:
			other = true
		}
	}
	n := 0
	for _, b := range []bool{lower, upper, digit, other} {
		if b {
			n++
		}
	}
	return n
}

// uniqueChars counts the distinct code points of s.
func uniqueChars(s string) int {
	seen := make(map[rune]struct{}, len(s))
	for _, r := range s {
		seen[r] = struct{}{}
	}
	return len(seen)
}

// maxForbiddenLine bounds one line of a forbidden-password list: longer
// lines cannot be passwords any surface accepts anyway.
const maxForbiddenLine = 4 << 10

// ReadForbiddenPasswords loads a list of forbidden passwords: one per
// line, blank lines and lines starting with "#" ignored, compared
// case-insensitively. The format of every breached-password corpus
// distributed as plain text.
func ReadForbiddenPasswords(path string) (map[string]struct{}, error) {
	f, err := os.Open(path) //nolint:gosec // G304: the path is the operator's own configuration
	if err != nil {
		return nil, fmt.Errorf("auth.password.forbiddenFile: %w", err)
	}
	defer func() { _ = f.Close() }()
	set, err := parseForbidden(f)
	if err != nil {
		return nil, fmt.Errorf("auth.password.forbiddenFile %s: %w", path, err)
	}
	return set, nil
}

func parseForbidden(r io.Reader) (map[string]struct{}, error) {
	set := make(map[string]struct{})
	sc := bufio.NewScanner(r)
	sc.Buffer(make([]byte, 0, 64<<10), maxForbiddenLine)
	for sc.Scan() {
		line := strings.TrimRight(sc.Text(), "\r")
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		set[strings.ToLower(line)] = struct{}{}
	}
	if err := sc.Err(); err != nil {
		return nil, err
	}
	return set, nil
}

// Taxonomy renders the refusal as TBY-AUTH-020, identically on every
// surface (FR-061). Each broken rule carries its threshold; an unbroken
// one is empty, and the message leaves it out.
func (e *PasswordPolicyError) Taxonomy() *taxonomy.Error {
	p := &e.Policy
	when := func(b bool, v string) string {
		if b {
			return v
		}
		return ""
	}
	passphrase := ""
	if p.MinCharClasses > 0 && p.PassphraseLength > 0 {
		passphrase = strconv.Itoa(p.PassphraseLength)
	}
	return taxonomy.New(taxonomy.CodePasswordPolicy, taxonomy.Params{
		"minLength":  strconv.Itoa(p.MinLength),
		"short":      when(e.TooShort, strconv.Itoa(p.MinLength)),
		"long":       when(e.TooLong, strconv.Itoa(p.MaxLength)),
		"classes":    when(e.Classes, strconv.Itoa(p.MinCharClasses)),
		"passphrase": passphrase,
		"unique":     when(e.Unique, strconv.Itoa(p.MinUniqueChars)),
		"name":       when(e.Name, e.Account),
		"forbidden":  when(e.Forbidden, p.ForbiddenSource),
	}).WithCause(e)
}

// PolicyProblem returns the TBY-AUTH-020 refusal err carries, if any.
func PolicyProblem(err error) (*taxonomy.Error, bool) {
	var pe *PasswordPolicyError
	if errors.As(err, &pe) {
		return pe.Taxonomy(), true
	}
	return nil, false
}
