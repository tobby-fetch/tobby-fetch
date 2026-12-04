// SPDX-License-Identifier: GPL-3.0-only
// Copyright © 2026 infraBuilder SASU and contributors

//go:build !windows

package secretfile

import (
	"bytes"
	"encoding/json"
	"errors"
	"io/fs"
	"log/slog"
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"testing"
)

// makeUnwritable removes the right to create files inside dir, and
// reports whether the environment actually enforces it.
//
// The refusal path it feeds is the one that matters most in this package
// — a secret that could not be written must SAY so — and the two
// operating systems in the validated scope (NFR-018) deny a write in
// completely different ways. Unix clears the write bit; Windows ignores
// it entirely, which is why this has a platform-specific twin rather than
// a chmod inline in the test.
func makeUnwritable(t *testing.T, dir string) bool {
	t.Helper()
	if os.Getuid() == 0 {
		return false // root ignores permission bits
	}
	if err := os.Chmod(dir, 0o500); err != nil { //nolint:gosec // G302: removing the write bit is precisely what this helper exists to do
		t.Fatal(err)
	}
	return true
}

// foreignRoot simulates B-102 without root: a directory another account
// owns, which this process may write into (fsGroup) but not chmod. Only
// the chmod of root itself fails, with EPERM as the kernel answers it;
// anything created below it is this process's own and narrows normally.
func foreignRoot(t *testing.T, mode os.FileMode) (root string, log *bytes.Buffer) {
	t.Helper()
	root = filepath.Join(t.TempDir(), "state")
	if err := os.Mkdir(root, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(root, mode); err != nil {
		t.Fatal(err)
	}
	prevChmod, prevOwner := chmodDir, dirOwner
	chmodDir = func(name string, m os.FileMode) error {
		if name == root {
			return &os.PathError{Op: "chmod", Path: name, Err: syscall.EPERM}
		}
		return os.Chmod(name, m)
	}
	dirOwner = func(info fs.FileInfo) (int, int, bool) {
		if info.Name() == filepath.Base(root) {
			return 0, 65532, true
		}
		return prevOwner(info)
	}
	log = &bytes.Buffer{}
	SetLogger(slog.New(slog.NewJSONHandler(log, nil)))
	warnMu.Lock()
	warned = map[string]bool{}
	warnMu.Unlock()
	t.Cleanup(func() {
		chmodDir, dirOwner = prevChmod, prevOwner
		SetLogger(nil)
		_ = os.Chmod(root, 0o700) //nolint:gosec // G302: restoring the fixture so TempDir can remove it
	})
	return root, log
}

// TestMkdirAllUsesAGroupWritableRootItDoesNotOwn is B-102: the root of a
// block volume, owned by root, group set by fsGroup, setgid, group
// writable (0:65532 drwxrwsr-x). The start must go on, say so in one structured warning, and
// leave the directory as found.
func TestMkdirAllUsesAGroupWritableRootItDoesNotOwn(t *testing.T) {
	root, log := foreignRoot(t, 0o775|os.ModeSetgid)
	want := "2775"
	if info, err := os.Stat(root); err != nil {
		t.Fatal(err)
	} else if info.Mode()&os.ModeSetgid == 0 {
		want = "0775" // some hosts drop setgid set by an account outside the directory's group
	}
	if err := MkdirAll(root); err != nil {
		t.Fatalf("MkdirAll on a foreign group-writable root: %v", err)
	}
	if err := MkdirAll(root); err != nil { // the state root goes through it several times per start
		t.Fatal(err)
	}
	if got := permOf(t, root); got != 0o775 {
		t.Errorf("root mode = %04o, want it left as found (0775)", got)
	}
	lines := strings.Split(strings.TrimSpace(log.String()), "\n")
	if len(lines) != 1 {
		t.Fatalf("want exactly one warning, got %d:\n%s", len(lines), log)
	}
	var rec map[string]any
	if err := json.Unmarshal([]byte(lines[0]), &rec); err != nil {
		t.Fatal(err)
	}
	if rec["level"] != "WARN" || rec["path"] != root || rec["owner_uid"] != float64(0) ||
		rec["mode"] != want || rec["process_uid"] != float64(os.Geteuid()) {
		t.Errorf("warning = %v", rec)
	}
	if a, _ := rec["action"].(string); !strings.Contains(a, "chown") || !strings.Contains(a, "fsGroup") {
		t.Errorf("warning names no remediation: %q", a)
	}
}

// TestSecretsUnderAForeignRootStayOwnerOnly is what makes the tolerance
// safe: the root is left as found, but nothing Tobby puts inside it is
// any wider than before — a secret file is 0600, a directory it creates
// is 0700.
func TestSecretsUnderAForeignRootStayOwnerOnly(t *testing.T) {
	root, _ := foreignRoot(t, 0o775)
	if err := MkdirAll(root); err != nil {
		t.Fatal(err)
	}
	accounts := filepath.Join(root, "accounts.yaml")
	if err := Write(accounts, []byte("hashes")); err != nil {
		t.Fatal(err)
	}
	if got := permOf(t, accounts); got != Mode {
		t.Errorf("secret file mode = %04o, want %04o", got, Mode)
	}
	tlsDir := filepath.Join(root, "tls")
	if err := MkdirAll(tlsDir); err != nil {
		t.Fatal(err)
	}
	if got := permOf(t, tlsDir); got != DirMode {
		t.Errorf("created directory mode = %04o, want %04o", got, DirMode)
	}
	key := filepath.Join(root, "nested", "key.pem")
	if err := Write(key, []byte("key")); err != nil {
		t.Fatal(err)
	}
	if got := permOf(t, filepath.Dir(key)); got != DirMode {
		t.Errorf("directory created by Write = %04o, want %04o", got, DirMode)
	}
}

// TestMkdirAllRefusesAForeignRootEveryoneMayWrite: a directory any
// account of the host may write into is refused as before, sticky bit or
// not — the owner and root still rename under it, and a secret planted or
// replaced there is beyond what any file mode protects.
func TestMkdirAllRefusesAForeignRootEveryoneMayWrite(t *testing.T) {
	for _, mode := range []os.FileMode{0o777, 0o777 | os.ModeSticky, 0o703} {
		t.Run(mode.String(), func(t *testing.T) {
			root, log := foreignRoot(t, mode)
			err := MkdirAll(root)
			if err == nil {
				t.Fatal("MkdirAll accepted a foreign directory every account may write into")
			}
			if !errors.Is(err, syscall.EPERM) || !strings.Contains(err.Error(), root) {
				t.Errorf("error = %v, want the EPERM naming %s", err, root)
			}
			if log.Len() != 0 {
				t.Errorf("a refusal must not also warn: %s", log)
			}
		})
	}
}

// TestMkdirAllKeepsOtherFailuresFatal: the tolerance is for EPERM on a
// directory another account owns, nothing wider.
func TestMkdirAllKeepsOtherFailuresFatal(t *testing.T) {
	t.Run("EPERM on a directory this process owns", func(t *testing.T) {
		root, _ := foreignRoot(t, 0o775)
		dirOwner = func(fs.FileInfo) (int, int, bool) { return os.Geteuid(), os.Getegid(), true }
		if err := MkdirAll(root); !errors.Is(err, syscall.EPERM) {
			t.Errorf("error = %v, want EPERM", err)
		}
	})
	t.Run("another errno", func(t *testing.T) {
		root, _ := foreignRoot(t, 0o775)
		chmodDir = func(name string, _ os.FileMode) error {
			return &os.PathError{Op: "chmod", Path: name, Err: syscall.EROFS}
		}
		if err := MkdirAll(root); !errors.Is(err, syscall.EROFS) {
			t.Errorf("error = %v, want EROFS", err)
		}
	})
	t.Run("a directory this call creates", func(t *testing.T) {
		_, _ = foreignRoot(t, 0o775)
		fresh := filepath.Join(t.TempDir(), "fresh")
		chmodDir = func(name string, _ os.FileMode) error {
			return &os.PathError{Op: "chmod", Path: name, Err: syscall.EPERM}
		}
		dirOwner = func(fs.FileInfo) (int, int, bool) { return 0, 0, true }
		if err := MkdirAll(fresh); !errors.Is(err, syscall.EPERM) {
			t.Errorf("error = %v, want EPERM: a directory Tobby creates is always narrowed", err)
		}
	})
}
