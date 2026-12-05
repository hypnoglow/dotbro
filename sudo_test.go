package main

import (
	"context"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// recordingRunner records commands and runs them without sudo, so tests can
// check both the commands and their effect on a temp directory.
type recordingRunner struct {
	calls []string
	fail  error
}

func (r *recordingRunner) run(ctx context.Context, name string, args ...string) error {
	r.calls = append(r.calls, name+" "+strings.Join(args, " "))
	if r.fail != nil {
		return r.fail
	}
	return exec.CommandContext(ctx, name, args...).Run()
}

func newTestSudoLinker(t *testing.T) (Linker, *recordingRunner) {
	t.Helper()
	runner := &recordingRunner{}
	sudoOS := NewSudoFS(t.Context(), osfs, runner.run, newDiscardLogger())
	return NewSudoLinker(sudoOS, osfs, newDiscardLogger()), runner
}

// sudoTestPaths creates a source file and returns paths for a test case.
// The destination directory name has a space, like "Application Support".
func sudoTestPaths(t *testing.T) (src, dest, backup string) {
	t.Helper()
	dir := t.TempDir()
	src = filepath.Join(dir, "dotfiles", "example", "settings.json")
	require.NoError(t, os.MkdirAll(filepath.Dir(src), 0700))
	require.NoError(t, os.WriteFile(src, []byte("{}"), 0600))
	dest = filepath.Join(dir, "Application Support", "Example", "settings.json")
	backup = filepath.Join(dir, "backup", dest)
	return src, dest, backup
}

func assertSymlink(t *testing.T, dest, src string) {
	t.Helper()
	target, err := os.Readlink(dest)
	require.NoError(t, err)
	assert.Equal(t, src, target)
}

func TestSudoLinker_CorrectSymlink_NoSudo(t *testing.T) {
	src, dest, _ := sudoTestPaths(t)
	require.NoError(t, os.MkdirAll(filepath.Dir(dest), 0755))
	require.NoError(t, os.Symlink(src, dest))
	linker, runner := newTestSudoLinker(t)

	need, err := linker.NeedSymlink(t.Context(), src, dest)

	require.NoError(t, err)
	assert.False(t, need)
	assert.Empty(t, runner.calls, "a correct symlink must not run sudo")
}

func TestSudoLinker_WrongSymlink_CheckDoesNotChange(t *testing.T) {
	src, dest, _ := sudoTestPaths(t)
	require.NoError(t, os.MkdirAll(filepath.Dir(dest), 0755))
	require.NoError(t, os.Symlink("/wrong/target", dest))
	linker, runner := newTestSudoLinker(t)

	need, err := linker.NeedSymlink(t.Context(), src, dest)

	require.NoError(t, err)
	assert.True(t, need)
	assert.Empty(t, runner.calls)
	assertSymlink(t, dest, "/wrong/target")
}

func TestSudoLinker_Install(t *testing.T) {
	cases := []struct {
		name      string
		prepare   func(t *testing.T, dest string)
		wantCalls func(src, dest, backup string) []string
		wantFile  bool // whether the original file ends up in backup
	}{
		{
			name:    "missing destination and directory",
			prepare: func(*testing.T, string) {},
			wantCalls: func(src, dest, _ string) []string {
				return []string{
					"/bin/mkdir -m 0755 -- " + filepath.Dir(filepath.Dir(dest)) + " " + filepath.Dir(dest),
					"/bin/ln -s -- " + src + " " + dest,
				}
			},
		},
		{
			name: "missing destination, directory exists",
			prepare: func(t *testing.T, dest string) {
				require.NoError(t, os.MkdirAll(filepath.Dir(dest), 0755))
			},
			wantCalls: func(src, dest, _ string) []string {
				return []string{"/bin/ln -s -- " + src + " " + dest}
			},
		},
		{
			name: "wrong symlink",
			prepare: func(t *testing.T, dest string) {
				require.NoError(t, os.MkdirAll(filepath.Dir(dest), 0755))
				require.NoError(t, os.Symlink("/wrong/target", dest))
			},
			wantCalls: func(src, dest, _ string) []string {
				return []string{
					"/bin/rm -- " + dest,
					"/bin/ln -s -- " + src + " " + dest,
				}
			},
		},
		{
			name: "regular file is backed up",
			prepare: func(t *testing.T, dest string) {
				require.NoError(t, os.MkdirAll(filepath.Dir(dest), 0755))
				require.NoError(t, os.WriteFile(dest, []byte("original"), 0600))
			},
			wantCalls: func(src, dest, backup string) []string {
				return []string{
					"/bin/mv -- " + dest + " " + backup,
					"/bin/ln -s -- " + src + " " + dest,
				}
			},
			wantFile: true,
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			src, dest, backup := sudoTestPaths(t)
			tc.prepare(t, dest)
			linker, runner := newTestSudoLinker(t)

			err := linker.Install(t.Context(), src, dest, backup)

			require.NoError(t, err)
			assert.Equal(t, tc.wantCalls(src, dest, backup), runner.calls)
			assertSymlink(t, dest, src)
			if tc.wantFile {
				content, err := os.ReadFile(backup)
				require.NoError(t, err)
				assert.Equal(t, "original", string(content))
			}
		})
	}
}

func TestSudoLinker_Install_CorrectSymlink_NoSudo(t *testing.T) {
	src, dest, backup := sudoTestPaths(t)
	require.NoError(t, os.MkdirAll(filepath.Dir(dest), 0755))
	require.NoError(t, os.Symlink(src, dest))
	linker, runner := newTestSudoLinker(t)

	err := linker.Install(t.Context(), src, dest, backup)

	require.NoError(t, err)
	assert.Empty(t, runner.calls, "a duplicate destination must not run sudo again")
}

func TestSudoFS_MkdirAll_Modes(t *testing.T) {
	old := syscall.Umask(0o077)
	t.Cleanup(func() { syscall.Umask(old) })
	runner := &recordingRunner{}
	sudoOS := NewSudoFS(t.Context(), osfs, runner.run, newDiscardLogger())
	base := t.TempDir()
	dir := filepath.Join(base, "a", "b", "c")

	require.NoError(t, sudoOS.MkdirAll(dir, 0700))

	for _, d := range []string{filepath.Join(base, "a"), filepath.Join(base, "a", "b"), dir} {
		fi, err := os.Stat(d)
		require.NoError(t, err)
		assert.Equal(t, os.FileMode(0o755), fi.Mode().Perm(), d)
	}
	assert.Len(t, runner.calls, 1)
}

func TestSudoFS_RunnerError(t *testing.T) {
	runner := &recordingRunner{fail: errors.New("exit status 1")}
	sudoOS := NewSudoFS(t.Context(), osfs, runner.run, newDiscardLogger())

	err := sudoOS.Symlink("/src", "/dest")

	require.EqualError(t, err, "sudo ln: exit status 1")
}
