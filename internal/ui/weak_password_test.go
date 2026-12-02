// SPDX-License-Identifier: GPL-3.0-only
// Copyright © 2026 infraBuilder SASU and contributors

package ui

import (
	"net/http"
	"net/url"
	"strings"
	"testing"

	"github.com/tobby-fetch/tobby-fetch/internal/auth"
)

// TestWeakPasswordIsBanneredAndFlagged: an account whose password predates
// the policy still signs in, but is told so on every page until it changes
// it, and the administrator sees it flagged on the accounts screen.
func TestWeakPasswordIsBanneredAndFlagged(t *testing.T) {
	u := newTestUI(t, false)
	mux := mount(u)
	st := u.authn.Store
	st.SetPasswordPolicy(auth.PasswordPolicy{MinLength: 8, MaxLength: 64}) // before the policy
	if err := st.AddAccount("ancien", auth.RoleViewer, "abcdefgh", t0); err != nil {
		t.Fatal(err)
	}
	st.SetPasswordPolicy(auth.DefaultPasswordPolicy())

	weak := login(t, mux, "ancien", "abcdefgh")
	if w := adminGet(t, mux, weak, "/account"); !strings.Contains(w.Body.String(), "does not meet this instance&#39;s password policy") ||
		!strings.Contains(w.Body.String(), "TBY-AUTH-020") {
		t.Errorf("no weak-password banner on the account page:\n%s", w.Body.String())
	}

	admin := login(t, mux, "alexis", "Tb.2026_pw-4dm1n-ok")
	body := adminGet(t, mux, admin, "/admin/accounts").Body.String()
	if !strings.Contains(body, ">weak password<") {
		t.Error("the weak account is not flagged on the accounts screen")
	}
	if strings.Contains(body, "does not meet this instance") {
		t.Error("the banner shows to an account whose own password is fine")
	}

	// Changing the password clears both, at once.
	w := adminPost(t, u, mux, weak, "/account/password", url.Values{
		"current": {"abcdefgh"}, "new": {"Tb.2026_n3w-pw-ok"}, "confirm": {"Tb.2026_n3w-pw-ok"},
	})
	if w.Code != http.StatusOK || strings.Contains(w.Body.String(), "does not meet this instance") {
		t.Errorf("password change = %d, banner still shown", w.Code)
	}
	if strings.Contains(adminGet(t, mux, admin, "/admin/accounts").Body.String(), ">weak password<") {
		t.Error("the flag survived the password change")
	}
}
