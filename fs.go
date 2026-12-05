// This file provides an interface to os functions used in dotbro.

package main

import (
	"context"
	"fmt"
	"log/slog"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
)

// Interfaces

type OS interface {
	Open(name string) (File, error)
	Create(name string) (*os.File, error)

	MkdirAll(path string, perm os.FileMode) error

	Symlink(oldname, newname string) error
	Readlink(name string) (string, error)

	Stat(name string) (os.FileInfo, error)
	Lstat(name string) (os.FileInfo, error)
	IsNotExist(err error) bool

	Rename(oldpath, newpath string) error
	Remove(name string) error
}

type File interface {
	Close() error
	Stat() (os.FileInfo, error)
	Readdir(n int) ([]os.FileInfo, error)
	Read(p []byte) (n int, err error)
}

// Actual implementation of interface using os package.

type OSFS struct{}

func (f *OSFS) Open(name string) (File, error) {
	return os.Open(name)
}

func (f *OSFS) Create(name string) (*os.File, error) {
	return os.Create(name)
}

func (f *OSFS) MkdirAll(path string, perm os.FileMode) error {
	return os.MkdirAll(path, perm)
}

func (f *OSFS) Symlink(oldname, newname string) error {
	return os.Symlink(oldname, newname)
}

func (f *OSFS) Readlink(name string) (string, error) {
	return os.Readlink(name)
}

func (f *OSFS) Stat(name string) (os.FileInfo, error) {
	return os.Stat(name)
}

func (f *OSFS) Lstat(name string) (os.FileInfo, error) {
	return os.Lstat(name)
}

func (f *OSFS) IsNotExist(err error) bool {
	return os.IsNotExist(err)
}

func (f *OSFS) Rename(oldpath, newpath string) error {
	return os.Rename(oldpath, newpath)
}

func (f *OSFS) Remove(name string) error {
	return os.Remove(name)
}

// Commands run through sudo are given by absolute path, so neither sudo's
// secure_path nor the user's PATH decides which binary runs as root.
const (
	sudoMkdir = "/bin/mkdir"
	sudoLn    = "/bin/ln"
	sudoMv    = "/bin/mv"
	sudoRm    = "/bin/rm"
)

// CommandRunner runs an external command.
type CommandRunner func(ctx context.Context, name string, args ...string) error

// SudoFS is an [OS] that reads through the wrapped OS but runs every change
// (mkdir, ln, rm, mv) as a separate command through a [CommandRunner],
// normally [RunWithSudo]. Reads never escalate, so checking a correct symlink
// does not ask for a password.
type SudoFS struct {
	OS

	ctx    context.Context // OS methods take no context.
	run    CommandRunner
	logger *slog.Logger
}

// NewSudoFS returns a new SudoFS.
func NewSudoFS(ctx context.Context, base OS, run CommandRunner, logger *slog.Logger) *SudoFS {
	return &SudoFS{
		OS:     base,
		ctx:    ctx,
		run:    run,
		logger: logger,
	}
}

// MkdirAll creates every missing directory of path with mode 0755. The perm
// argument is ignored: directories created as root must stay readable for
// the user. Each missing directory is passed to mkdir explicitly, parents
// first, because "mkdir -p -m" sets the mode only on the last one.
func (f *SudoFS) MkdirAll(path string, _ os.FileMode) error {
	var missing []string
	for dir := filepath.Clean(path); ; dir = filepath.Dir(dir) {
		if _, err := f.Stat(dir); err == nil {
			break
		}
		missing = append([]string{dir}, missing...)
		if dir == filepath.Dir(dir) {
			break
		}
	}
	if len(missing) == 0 {
		return nil
	}
	return f.exec(sudoMkdir, append([]string{"-m", "0755", "--"}, missing...)...)
}

// Symlink creates newname as a symlink to oldname.
func (f *SudoFS) Symlink(oldname, newname string) error {
	return f.exec(sudoLn, "-s", "--", oldname, newname)
}

// Rename moves oldpath to newpath.
func (f *SudoFS) Rename(oldpath, newpath string) error {
	return f.exec(sudoMv, "--", oldpath, newpath)
}

// Remove removes the named file or symlink.
func (f *SudoFS) Remove(name string) error {
	return f.exec(sudoRm, "--", name)
}

func (f *SudoFS) exec(name string, args ...string) error {
	f.logger.InfoContext(f.ctx, "run with sudo",
		slog.String("status", "#"),
		slog.String("cmd", name+" "+strings.Join(args, " ")))
	if err := f.run(f.ctx, name, args...); err != nil {
		return fmt.Errorf("sudo %s: %w", filepath.Base(name), err)
	}
	return nil
}

// RunWithSudo runs the command through sudo, connected to the terminal so
// sudo can ask for a password.
func RunWithSudo(ctx context.Context, name string, args ...string) error {
	cmd := exec.CommandContext(ctx, "sudo", append([]string{name}, args...)...)
	cmd.Stdin = os.Stdin
	cmd.Stdout = os.Stdout
	cmd.Stderr = os.Stderr
	return cmd.Run()
}
