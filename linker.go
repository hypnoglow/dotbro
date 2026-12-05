package main

import (
	"context"
	"fmt"
	"log/slog"
	"os"
	"path"
)

type Linker struct {
	os OS

	// backupOS creates backup directories. It is the plain OS even when os
	// escalates privileges, so the user's backup directory stays theirs.
	backupOS OS

	logger *slog.Logger
}

func NewLinker(os OS, logger *slog.Logger) Linker {
	return Linker{
		os:       os,
		backupOS: os,
		logger:   logger,
	}
}

// NewSudoLinker returns a Linker that makes changes through sudoOS and
// creates backup directories through base.
func NewSudoLinker(sudoOS, base OS, logger *slog.Logger) Linker {
	return Linker{
		os:       sudoOS,
		backupOS: base,
		logger:   logger,
	}
}

// Move moves oldpath to newpath, creating target directories if need.
func (l *Linker) Move(ctx context.Context, oldpath, newpath string) error {
	// check if oldpath file exists
	_, err := l.os.Stat(oldpath)
	if l.os.IsNotExist(err) {
		return fmt.Errorf("File %s not exists", oldpath)
	}
	if err != nil {
		return err
	}

	err = l.backupOS.MkdirAll(path.Dir(newpath), 0700)
	if err != nil {
		return err
	}

	l.logger.DebugContext(ctx, "backup",
		slog.String("status", "→"),
		slog.String("src", oldpath),
		slog.String("dst", newpath))
	err = l.os.Rename(oldpath, newpath)
	return err
}

// SetSymlink symlinks scrAbs to destAbs.
func (l *Linker) SetSymlink(srcAbs string, destAbs string) error {
	dir := path.Dir(destAbs)
	if err := l.os.MkdirAll(dir, 0700); err != nil {
		return err
	}

	return l.os.Symlink(srcAbs, destAbs)
}

// NeedSymlink reports whether source file needs to be symlinked to destination path.
// It only reads the file system; [Linker.Install] makes the changes.
func (l *Linker) NeedSymlink(ctx context.Context, src, dest string) (bool, error) {
	fi, err := l.os.Lstat(dest)
	if l.os.IsNotExist(err) {
		return true, nil
	}
	if err != nil {
		return false, err
	}

	if fi.Mode()&os.ModeSymlink != os.ModeSymlink {
		return true, nil
	}

	target, err := l.os.Readlink(dest)
	if err != nil {
		return false, err
	}

	if target == src {
		l.logger.DebugContext(ctx, "correct symlink",
			slog.String("status", "✓"),
			slog.String("path", dest))
		return false, nil
	}

	// here dest is a wrong symlink
	return true, nil
}

// Install makes dest a symlink to src. A regular file or directory at dest is
// moved to backup first, a wrong symlink at dest is removed. A correct
// symlink is left alone, so listing a destination twice changes nothing.
func (l *Linker) Install(ctx context.Context, src, dest, backup string) error {
	need, err := l.NeedSymlink(ctx, src, dest)
	if err != nil || !need {
		return err
	}

	needBackup, err := l.NeedBackup(dest)
	if err != nil {
		return err
	}

	if needBackup {
		if err = l.Move(ctx, dest, backup); err != nil {
			return err
		}
	} else if err = l.removeSymlink(ctx, dest); err != nil {
		return err
	}

	return l.SetSymlink(src, dest)
}

// NeedBackup reports whether destination path needs to be backed up.
func (l *Linker) NeedBackup(dest string) (bool, error) {
	fi, err := l.os.Lstat(dest)
	if l.os.IsNotExist(err) {
		return false, nil
	}
	if err != nil {
		return false, err
	}

	if fi.Mode()&os.ModeSymlink != os.ModeSymlink {
		return true, nil
	}

	return false, nil
}

// removeSymlink removes dest if it is a symlink.
func (l *Linker) removeSymlink(ctx context.Context, dest string) error {
	fi, err := l.os.Lstat(dest)
	if l.os.IsNotExist(err) {
		return nil
	}
	if err != nil {
		return err
	}
	if fi.Mode()&os.ModeSymlink != os.ModeSymlink {
		return nil
	}

	if err = l.os.Remove(dest); err != nil {
		return err
	}
	l.logger.InfoContext(ctx, "delete wrong symlink",
		slog.String("status", "✓"),
		slog.String("path", dest))
	return nil
}
