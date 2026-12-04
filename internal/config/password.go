// SPDX-License-Identifier: GPL-3.0-only
// Copyright © 2026 infraBuilder SASU and contributors

package config

import (
	"fmt"
	"path/filepath"

	"github.com/tobby-fetch/tobby-fetch/internal/auth"
)

// AuthPassword is the password policy of local accounts (FR-075). Every
// key has a secure default (auth.DefaultPasswordPolicy); the policy
// applies whenever a password is set — account creation on every surface,
// self-service change, `tobby user passwd`, quickstart. Existing hashes
// are untouched. File only: a policy is an instance-wide decision, not a
// per-invocation override.
type AuthPassword struct {
	// MinLength is the minimum length in characters. Default 15; never
	// below 8.
	MinLength int `yaml:"minLength"`
	// MaxLength is the maximum length in characters. Default 128; between
	// 64 and 1024.
	MaxLength int `yaml:"maxLength"`
	// MinCharClasses is how many of lower case, upper case, digits and
	// symbols the password mixes. Default 3; 0 disables the rule.
	MinCharClasses int `yaml:"minCharClasses"`
	// PassphraseLength exempts a password at least this long from
	// minCharClasses. Default 24; 0 disables the exemption.
	PassphraseLength int `yaml:"passphraseLength"`
	// MinUniqueChars is the minimum count of distinct characters. Default
	// 6; 0 disables the rule.
	MinUniqueChars int `yaml:"minUniqueChars"`
	// RejectAccountName refuses a password containing the account name.
	// Default true.
	RejectAccountName bool `yaml:"rejectAccountName"`
	// ForbiddenFile lists refused passwords, one per line ("#" comments),
	// compared case-insensitively — typically a breached-password corpus
	// carried into the zone like any other file. Empty: no list.
	ForbiddenFile string `yaml:"forbiddenFile,omitempty"`
}

// defaultAuthPassword is the secure default policy, in configuration form.
func defaultAuthPassword() AuthPassword {
	d := auth.DefaultPasswordPolicy()
	return AuthPassword{
		MinLength:         d.MinLength,
		MaxLength:         d.MaxLength,
		MinCharClasses:    d.MinCharClasses,
		PassphraseLength:  d.PassphraseLength,
		MinUniqueChars:    d.MinUniqueChars,
		RejectAccountName: d.RejectAccountName,
	}
}

// validate checks auth.password against the hard bounds: below them the
// setting no longer describes a password policy.
func (p *AuthPassword) validate() []error {
	var errs []error
	if p.MinLength < auth.PasswordMinLengthFloor {
		errs = append(errs, fmt.Errorf("auth.password.minLength must be at least %d (NIST SP 800-63B floor); the secure default is %d",
			auth.PasswordMinLengthFloor, auth.DefaultPasswordMinLength))
	}
	if p.MaxLength < auth.PasswordMaxLengthFloor || p.MaxLength > auth.PasswordMaxLengthCeiling {
		errs = append(errs, fmt.Errorf("auth.password.maxLength must lie between %d and %d: passwords of at least %d characters are always accepted",
			auth.PasswordMaxLengthFloor, auth.PasswordMaxLengthCeiling, auth.PasswordMaxLengthFloor))
	}
	if p.MaxLength < p.MinLength {
		errs = append(errs, fmt.Errorf("auth.password.maxLength (%d) is below auth.password.minLength (%d): no password could be set",
			p.MaxLength, p.MinLength))
	}
	if p.MinCharClasses < 0 || p.MinCharClasses > 4 {
		errs = append(errs, fmt.Errorf("auth.password.minCharClasses must lie between 0 and 4 (lower case, upper case, digits, symbols)"))
	}
	if p.PassphraseLength != 0 && p.PassphraseLength < p.MinLength {
		errs = append(errs, fmt.Errorf("auth.password.passphraseLength (%d) must be 0 or at least auth.password.minLength (%d)",
			p.PassphraseLength, p.MinLength))
	}
	if p.PassphraseLength < 0 {
		errs = append(errs, fmt.Errorf("auth.password.passphraseLength must not be negative: use 0 to disable the passphrase exemption"))
	}
	if p.MinUniqueChars < 0 || p.MinUniqueChars > p.MinLength {
		errs = append(errs, fmt.Errorf("auth.password.minUniqueChars must lie between 0 and auth.password.minLength (%d)", p.MinLength))
	}
	return errs
}

// PasswordPolicy builds the policy the account store enforces, reading
// auth.password.forbiddenFile when one is set.
func (p *AuthPassword) PasswordPolicy() (auth.PasswordPolicy, error) {
	pol := auth.PasswordPolicy{
		MinLength:         p.MinLength,
		MaxLength:         p.MaxLength,
		MinCharClasses:    p.MinCharClasses,
		PassphraseLength:  p.PassphraseLength,
		MinUniqueChars:    p.MinUniqueChars,
		RejectAccountName: p.RejectAccountName,
	}
	if p.ForbiddenFile != "" {
		set, err := auth.ReadForbiddenPasswords(p.ForbiddenFile)
		if err != nil {
			return auth.PasswordPolicy{}, err
		}
		pol.Forbidden = set
		pol.ForbiddenSource = filepath.Base(p.ForbiddenFile)
	}
	return pol, nil
}
