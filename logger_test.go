package main

import (
	"bytes"
	"fmt"
	"log/slog"
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestShortenHome(t *testing.T) {
	cases := map[string]struct {
		path, homeDir, want string
	}{
		"inside home":        {"/home/me/.vimrc", "/home/me", "~/.vimrc"},
		"home itself":        {"/home/me", "/home/me", "~"},
		"same name prefix":   {"/home/me2/.vimrc", "/home/me", "/home/me2/.vimrc"},
		"outside home":       {"/etc/hosts", "/home/me", "/etc/hosts"},
		"home in the middle": {"/mnt/home/me/a", "/home/me", "/mnt/home/me/a"},
		"home not known":     {"/home/me/.vimrc", "", "/home/me/.vimrc"},
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			assert.Equal(t, tc.want, shortenHome(tc.path, tc.homeDir))
		})
	}
}

func TestConsoleHandler_ShortensHomeInAttrsOnly(t *testing.T) {
	var out bytes.Buffer
	logger := slog.New(newConsoleHandler(&out, slog.LevelInfo, "/home/me"))

	logger.Info("/home/me is home", slog.String("profile", "/home/me/dotbro.toml"), slog.String("path", "/home/me/.vimrc"))

	assert.Contains(t, out.String(), "/home/me is home")
	assert.Contains(t, out.String(), "~/dotbro.toml")
	assert.Contains(t, out.String(), "~/.vimrc")
	assert.NotContains(t, out.String(), "/home/me/")
}

func TestApp_InstallAction_NamesProfileOnlyOnChanges(t *testing.T) {
	dir := t.TempDir()
	dotfiles := filepath.Join(dir, "dotfiles")
	home := filepath.Join(dir, "home")
	require.NoError(t, os.MkdirAll(dotfiles, 0700))
	require.NoError(t, os.MkdirAll(home, 0700))
	require.NoError(t, os.WriteFile(filepath.Join(dotfiles, "vimrc"), nil, 0600))

	profilePath := filepath.Join(dir, "dotbro.toml")
	require.NoError(t, os.WriteFile(profilePath, fmt.Appendf(nil, `
[directories]
dotfiles = %q
destination = %q
backup = %q

[mapping]
"vimrc" = ".vimrc"
`, dotfiles, home, filepath.Join(dir, "backup")), 0600))

	install := func(level slog.Level) string {
		profile, err := NewProfile(profilePath)
		require.NoError(t, err)
		var out bytes.Buffer
		app := &App{logger: slog.New(newConsoleHandler(&out, level, "")), profile: profile}
		require.NoError(t, app.installAction(t.Context()))
		return out.String()
	}

	first := install(slog.LevelInfo)
	assert.Contains(t, first, "Installing dotfiles")
	assert.Contains(t, first, profilePath)
	assertSymlink(t, filepath.Join(home, ".vimrc"), filepath.Join(dotfiles, "vimrc"))

	assert.Empty(t, install(slog.LevelInfo), "nothing to install")
	assert.Contains(t, install(slog.LevelDebug), profilePath, "verbose names every profile")
}
