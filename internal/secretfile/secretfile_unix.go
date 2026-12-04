// SPDX-License-Identifier: GPL-3.0-only
// Copyright © 2026 infraBuilder SASU and contributors

//go:build !windows

package secretfile

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"log/slog"
	"os"
	"syscall"
)

// chmodDir and dirOwner are variables so the B-102 path has a test without
// root: a directory another account owns is the one thing an unprivileged
// test process cannot make.
var (
	chmodDir = os.Chmod
	dirOwner = func(info fs.FileInfo) (uid, gid int, ok bool) {
		st, ok := info.Sys().(*syscall.Stat_t)
		if !ok {
			return 0, 0, false
		}
		return int(st.Uid), int(st.Gid), true
	}
	processUID = os.Geteuid
)

// harden sets mode 0600: the owning account reads and writes, group and
// others get nothing (NFR-020).
func harden(path string) error {
	if err := os.Chmod(path, Mode); err != nil {
		return fmt.Errorf("secretfile: restricting %s: %w", path, err)
	}
	return nil
}

// hardenDir sets mode 0700 on a directory holding secret files: without
// the execute bit removed for group and others, the mode of the files
// inside is the only thing standing between them and a directory walk.
func hardenDir(path string) error {
	if err := chmodDir(path, DirMode); err != nil {
		return fmt.Errorf("secretfile: restricting %s: %w", path, err)
	}
	return nil
}

// tolerateForeignDir decides what a failed hardenDir on a directory that
// already existed means (B-102).
//
// Only the owner of a directory may chmod it. The root of a freshly
// formatted block volume (ext4, xfs: Ceph RBD, EBS, Longhorn...) belongs
// to root, and Kubernetes' fsGroup changes its group, not its owner — so
// an instance running as an unprivileged account could not start on it.
// Tobby therefore no longer demands to own a root it did not create: the
// files it writes there are still 0600 and the directories it creates
// there are still 0700, which is what NFR-020 rests on. What it refuses
// is a directory every account of the host may write into: there, a
// secret could be replaced or planted under it, and no mode on the file
// helps (the sticky bit does not change that verdict: the owner of the
// directory and root still can). Group write is the fsGroup case and is
// accepted, as statedir already accepts group access (TBY-STA-002).
//
// Any other failure — not EPERM, or EPERM on a directory this process
// owns — is returned as it came.
func tolerateForeignDir(path string, herr error) error {
	if !errors.Is(herr, syscall.EPERM) {
		return herr
	}
	info, err := os.Stat(path)
	if err != nil || !info.IsDir() {
		return herr
	}
	uid, gid, ok := dirOwner(info)
	if !ok || uid == processUID() {
		return herr
	}
	if info.Mode().Perm()&0o002 != 0 {
		return fmt.Errorf("%w: the directory belongs to uid %d and every account of the host may write into it (mode %s); "+
			"give it to uid %d (chown) or mount a dedicated volume with fsGroup", herr, uid, octalMode(info.Mode()), processUID())
	}
	warnForeignDir(&ForeignDir{Path: path, UID: uid, GID: gid, Mode: octalMode(info.Mode()), ProcessUID: processUID()})
	return nil
}

// ForeignDir describes a directory holding secret files that this process
// uses without owning it, and therefore could not narrow to DirMode.
type ForeignDir struct {
	Path       string
	UID, GID   int
	Mode       string // octal, setgid and sticky included ("2775")
	ProcessUID int
}

// warned holds the directories already reported, under warnMu.
var warned = map[string]bool{}

// warnForeignDir logs the warning once per directory and process: the
// state root goes through MkdirAll several times per start, and one line
// says it.
func warnForeignDir(fd *ForeignDir) {
	warnMu.Lock()
	if warned[fd.Path] {
		warnMu.Unlock()
		return
	}
	warned[fd.Path] = true
	l := warnLogger
	warnMu.Unlock()
	if l == nil {
		l = slog.Default()
	}
	l.LogAttrs(context.Background(), slog.LevelWarn, "secret directory not owned by this process, used as found",
		slog.String("path", fd.Path),
		slog.Int("owner_uid", fd.UID),
		slog.Int("owner_gid", fd.GID),
		slog.String("mode", fd.Mode),
		slog.Int("process_uid", fd.ProcessUID),
		slog.String("action", fmt.Sprintf("chown the directory to uid %d, or keep it on a dedicated volume mounted with fsGroup; "+
			"secret files are still written 0600 and the directories Tobby creates 0700", fd.ProcessUID)),
		slog.String("requirement", "NFR-020"))
}

// octalMode spells a directory mode the way chmod and ls -n readers
// expect, setgid and sticky included: "2775", not "dgrwxrwxr-x".
func octalMode(m fs.FileMode) string {
	v := uint32(m.Perm())
	if m&fs.ModeSetgid != 0 {
		v |= 0o2000
	}
	if m&fs.ModeSetuid != 0 {
		v |= 0o4000
	}
	if m&fs.ModeSticky != 0 {
		v |= 0o1000
	}
	return fmt.Sprintf("%04o", v)
}
