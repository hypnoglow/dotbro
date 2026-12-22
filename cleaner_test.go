package main

import (
	"bytes"
	"log/slog"
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// cleanerFixture is a temporary home with a dotfiles repository and one
// directory where a profile puts links.
type cleanerFixture struct {
	home     string
	dotfiles string
	skills   string // the mapped directory
	logs     *bytes.Buffer
	cleaner  Cleaner
}

func newCleanerFixture(t *testing.T) cleanerFixture {
	t.Helper()
	home, err := filepath.EvalSymlinks(t.TempDir())
	require.NoError(t, err)

	f := cleanerFixture{
		home:     home,
		dotfiles: filepath.Join(home, "src", "dotfiles-shared"),
		skills:   filepath.Join(home, ".claude", "skills"),
		logs:     &bytes.Buffer{},
	}
	require.NoError(t, os.MkdirAll(filepath.Join(f.dotfiles, "skills", "live"), 0700))
	require.NoError(t, os.MkdirAll(f.skills, 0700))
	f.cleaner = NewCleaner(osfs, slog.New(slog.NewTextHandler(f.logs, nil)))
	return f
}

func (f cleanerFixture) clean(t *testing.T, dirs ...string) {
	t.Helper()
	require.NoError(t, f.cleaner.CleanDeadSymlinks(t.Context(), f.home, dirs, f.dotfiles))
}

func symlink(t *testing.T, target, link string) string {
	t.Helper()
	require.NoError(t, os.Symlink(target, link))
	return link
}

func assertKept(t *testing.T, path string) {
	t.Helper()
	_, err := os.Lstat(path)
	assert.NoError(t, err, "must be kept: %s", path)
}

func assertRemoved(t *testing.T, path string) {
	t.Helper()
	_, err := os.Lstat(path)
	assert.ErrorIs(t, err, os.ErrNotExist, "must be removed: %s", path)
}

func skipIfRoot(t *testing.T) {
	t.Helper()
	if os.Geteuid() == 0 {
		t.Skip("root ignores directory permissions")
	}
}

func TestCleaner_CleanDeadSymlinks_Links(t *testing.T) {
	// Relative targets are written from the mapped directory ~/.claude/skills.
	cases := []struct {
		name        string
		target      func(f cleanerFixture) string
		wantRemoved bool
	}{
		{
			name:        "dead link into dotfiles",
			target:      func(f cleanerFixture) string { return filepath.Join(f.dotfiles, "skills", "gone") },
			wantRemoved: true,
		},
		{
			name:        "dead relative link into dotfiles",
			target:      func(cleanerFixture) string { return "../../src/dotfiles-shared/skills/gone" },
			wantRemoved: true,
		},
		{
			name:        "dead link into dotfiles, name starts with dots",
			target:      func(f cleanerFixture) string { return filepath.Join(f.dotfiles, "..gone") },
			wantRemoved: true,
		},
		{
			name:   "live link into dotfiles",
			target: func(f cleanerFixture) string { return filepath.Join(f.dotfiles, "skills", "live") },
		},
		{
			name:   "live relative link into dotfiles",
			target: func(cleanerFixture) string { return "../../src/dotfiles-shared/skills/live" },
		},
		{
			name:   "dead link into another place",
			target: func(f cleanerFixture) string { return filepath.Join(f.home, "other-tool", "gone") },
		},
		{
			name:   "dead relative link into another place",
			target: func(cleanerFixture) string { return "../../other-tool/gone" },
		},
		{
			name:   "dead relative link inside the mapped directory",
			target: func(cleanerFixture) string { return "gone" },
		},
		{
			name:   "dead link into a sibling with a similar name",
			target: func(f cleanerFixture) string { return f.dotfiles + "-backup/skills/gone" },
		},
		{
			name:   "dead relative link into a sibling with a similar name",
			target: func(cleanerFixture) string { return "../../src/dotfiles-shared-backup/skills/gone" },
		},
		{
			name:   "dead link leaves dotfiles through dot-dot",
			target: func(f cleanerFixture) string { return f.dotfiles + "/../other-tool/gone" },
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			f := newCleanerFixture(t)
			link := symlink(t, tc.target(f), filepath.Join(f.skills, "link"))

			f.clean(t, f.skills)

			if tc.wantRemoved {
				assertRemoved(t, link)
			} else {
				assertKept(t, link)
			}
			assert.NotContains(t, f.logs.String(), "level=WARN")
		})
	}
}

func TestCleaner_CleanDeadSymlinks_KeepsFilesAndDirectories(t *testing.T) {
	f := newCleanerFixture(t)
	file := filepath.Join(f.skills, "file")
	require.NoError(t, os.WriteFile(file, []byte("content"), 0600))
	emptyDir := filepath.Join(f.skills, "empty")
	require.NoError(t, os.Mkdir(emptyDir, 0700))
	subdir := filepath.Join(f.skills, "subdir")
	require.NoError(t, os.Mkdir(subdir, 0700))
	nested := symlink(t, filepath.Join(f.dotfiles, "gone"), filepath.Join(subdir, "nested"))

	f.clean(t, f.skills)

	assertKept(t, file)
	assertKept(t, emptyDir)
	assertKept(t, nested) // no recursive walk
}

func TestCleaner_CleanDeadSymlinks_MissingDirectory(t *testing.T) {
	f := newCleanerFixture(t)
	dead := symlink(t, filepath.Join(f.dotfiles, "gone"), filepath.Join(f.skills, "dead"))

	f.clean(t, filepath.Join(f.home, "missing"), f.skills)

	assertRemoved(t, dead)
	assert.NotContains(t, f.logs.String(), "level=WARN")
}

func TestCleaner_CleanDeadSymlinks_DotfilesNotAvailable(t *testing.T) {
	f := newCleanerFixture(t)
	link := symlink(t, filepath.Join(f.dotfiles, "skills", "live"), filepath.Join(f.skills, "live"))
	require.NoError(t, os.Rename(f.dotfiles, f.dotfiles+"-renamed"))

	f.clean(t, f.skills)

	assertKept(t, link)
	assert.Contains(t, f.logs.String(), "dotfiles directory is not available")
}

func TestCleaner_CleanDeadSymlinks_DirectoryInsideDotfiles(t *testing.T) {
	f := newCleanerFixture(t)
	repoDir := filepath.Join(f.dotfiles, "skills")
	repoLink := symlink(t, "gone", filepath.Join(repoDir, "committed"))
	mapped := symlink(t, repoDir, filepath.Join(f.home, ".agents"))

	f.clean(t, mapped)

	assertKept(t, repoLink)
}

func TestCleaner_CleanDeadSymlinks_DirectoryIsSymlink(t *testing.T) {
	f := newCleanerFixture(t)
	realDir := filepath.Join(f.home, "a", "b", "c", "real")
	require.NoError(t, os.MkdirAll(realDir, 0700))
	alias := symlink(t, realDir, filepath.Join(f.home, "alias"))
	dead := symlink(t, "../../../../src/dotfiles-shared/gone", filepath.Join(realDir, "dead"))

	f.clean(t, alias)

	assertRemoved(t, dead)
}

func TestCleaner_CleanDeadSymlinks_DotfilesIsSymlink(t *testing.T) {
	f := newCleanerFixture(t)
	alias := symlink(t, f.dotfiles, filepath.Join(f.home, "dotfiles"))
	byAlias := symlink(t, filepath.Join(alias, "gone"), filepath.Join(f.skills, "by-alias"))
	byRealPath := symlink(t, filepath.Join(f.dotfiles, "gone"), filepath.Join(f.skills, "by-real-path"))

	require.NoError(t, f.cleaner.CleanDeadSymlinks(t.Context(), f.home, []string{f.skills}, alias))

	assertRemoved(t, byAlias)
	assertRemoved(t, byRealPath)
}

func TestCleaner_CleanDeadSymlinks_CannotRemove(t *testing.T) {
	skipIfRoot(t)
	f := newCleanerFixture(t)
	target := filepath.Join(f.dotfiles, "gone")
	locked := symlink(t, target, filepath.Join(f.skills, "locked"))
	other := filepath.Join(f.home, "other")
	require.NoError(t, os.Mkdir(other, 0700))
	dead := symlink(t, target, filepath.Join(other, "dead"))
	require.NoError(t, os.Chmod(f.skills, 0500))
	t.Cleanup(func() { _ = os.Chmod(f.skills, 0700) })

	f.clean(t, f.skills, other)

	assertKept(t, locked)
	assertRemoved(t, dead) // the next directory is still cleaned
	assert.Contains(t, f.logs.String(), "permission denied")
}

func TestCleaner_CleanDeadSymlinks_CannotRead(t *testing.T) {
	skipIfRoot(t)
	f := newCleanerFixture(t)
	target := filepath.Join(f.dotfiles, "gone")
	hidden := symlink(t, target, filepath.Join(f.skills, "hidden"))
	other := filepath.Join(f.home, "other")
	require.NoError(t, os.Mkdir(other, 0700))
	dead := symlink(t, target, filepath.Join(other, "dead"))
	require.NoError(t, os.Chmod(f.skills, 0300))
	t.Cleanup(func() { _ = os.Chmod(f.skills, 0700) })

	f.clean(t, f.skills, other)

	assertKept(t, hidden)
	assertRemoved(t, dead)
	assert.Contains(t, f.logs.String(), "permission denied")
}

func TestCleaner_CleanDeadSymlinks_Destination(t *testing.T) {
	f := newCleanerFixture(t)
	gone := filepath.Join(f.dotfiles, "gone")
	dead := symlink(t, gone, filepath.Join(f.home, ".dead"))
	deadRelative := symlink(t, "src/dotfiles-shared/gone", filepath.Join(f.home, ".dead-relative"))
	live := symlink(t, f.dotfiles, filepath.Join(f.home, ".live"))
	foreign := symlink(t, "/nonexistent/other-tool", filepath.Join(f.home, ".foreign"))
	similar := symlink(t, f.dotfiles+"-backup/gone", filepath.Join(f.home, ".similar"))
	loop := symlink(t, ".loop", filepath.Join(f.home, ".loop"))
	notMapped := symlink(t, gone, filepath.Join(f.skills, "not-mapped"))

	f.clean(t)

	assertRemoved(t, dead)
	assertRemoved(t, deadRelative)
	assertKept(t, live)
	assertKept(t, foreign)
	assertKept(t, similar)
	assertKept(t, loop) // used to stop the whole run
	assertKept(t, notMapped)
}

func TestCleaner_CleanDeadSymlinks_DestinationErrors(t *testing.T) {
	f := newCleanerFixture(t)
	file := filepath.Join(f.home, "file")
	require.NoError(t, os.WriteFile(file, nil, 0600))

	err := f.cleaner.CleanDeadSymlinks(t.Context(), filepath.Join(f.home, "missing"), nil, f.dotfiles)
	require.ErrorIs(t, err, os.ErrNotExist)

	err = f.cleaner.CleanDeadSymlinks(t.Context(), file, nil, f.dotfiles)
	require.ErrorContains(t, err, "not a directory")
}

func TestCleaner_CleanDeadSymlinks_DestinationCannotRemove(t *testing.T) {
	skipIfRoot(t)
	f := newCleanerFixture(t)
	locked := symlink(t, filepath.Join(f.dotfiles, "gone"), filepath.Join(f.skills, "locked"))
	require.NoError(t, os.Chmod(f.skills, 0500))
	t.Cleanup(func() { _ = os.Chmod(f.skills, 0700) })

	err := f.cleaner.CleanDeadSymlinks(t.Context(), f.skills, nil, f.dotfiles)

	require.ErrorIs(t, err, os.ErrPermission)
	assertKept(t, locked)
}

func TestApp_CleansDeadSymlinks(t *testing.T) {
	actions := map[string]func(app *App) error{
		"clean":   func(app *App) error { return app.cleanAction(t.Context()) },
		"install": func(app *App) error { return app.installAction(t.Context()) },
	}

	for name, action := range actions {
		t.Run(name, func(t *testing.T) {
			f := newCleanerFixture(t)
			agents := filepath.Join(f.home, ".agents", "skills")
			protected := filepath.Join(f.home, "protected")
			require.NoError(t, os.MkdirAll(agents, 0700))
			require.NoError(t, os.MkdirAll(protected, 0700))

			live := filepath.Join(f.dotfiles, "skills", "live")
			gone := filepath.Join(f.dotfiles, "skills", "gone")
			symlink(t, live, filepath.Join(f.skills, "live"))
			symlink(t, live, filepath.Join(agents, "live"))
			symlink(t, live, filepath.Join(protected, "live"))
			deadClaude := symlink(t, gone, filepath.Join(f.skills, "gone"))
			deadAgents := symlink(t, gone, filepath.Join(agents, "gone"))
			deadProtected := symlink(t, gone, filepath.Join(protected, "gone"))
			foreign := symlink(t, "/nonexistent/other-tool", filepath.Join(f.skills, "foreign"))
			deadInRoot := symlink(t, gone, filepath.Join(f.home, "gone"))
			foreignInRoot := symlink(t, "/nonexistent/other-tool", filepath.Join(f.home, "foreign"))

			app := &App{
				logger: newDiscardLogger(),
				profile: &Profile{data: ProfileData{
					Directories: Directories{
						Dotfiles:    f.dotfiles,
						Destination: f.home,
						Backup:      filepath.Join(f.home, "backup"),
					},
					Mapping: map[string]Destinations{
						"skills/live": {
							{Path: ".claude/skills/live"},
							{Path: ".agents/skills/live"},
							{Path: filepath.Join(protected, "live"), Sudo: true},
						},
					},
				}},
			}

			require.NoError(t, action(app))

			assertRemoved(t, deadClaude)
			assertRemoved(t, deadAgents)
			assertRemoved(t, deadInRoot)
			assertKept(t, foreignInRoot)
			assertKept(t, deadProtected)
			assertKept(t, foreign)
			assertSymlink(t, filepath.Join(f.skills, "live"), live)
			assertSymlink(t, filepath.Join(agents, "live"), live)
		})
	}
}
