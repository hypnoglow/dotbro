package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestNewProfile_FromJSON(t *testing.T) {
	t.Parallel()

	p, err := NewProfile("testdata/profile_valid.json")

	require.NoError(t, err)
	assert.Equal(t, "/dotfiles/root", p.DotfilesDir())
}

func TestNewProfile_FromTOML(t *testing.T) {
	t.Parallel()

	p, err := NewProfile("testdata/profile_valid.toml")

	require.NoError(t, err)
	assert.Equal(t, "/dotfiles/root", p.DotfilesDir())
}

func TestNewProfile_InvalidJSON(t *testing.T) {
	t.Parallel()

	_, err := NewProfile("testdata/profile_invalid.json")

	assert.Error(t, err)
}

func TestNewProfile_InvalidTOML(t *testing.T) {
	t.Parallel()

	_, err := NewProfile("testdata/profile_invalid.toml")

	assert.Error(t, err)
}

func TestNewProfile_UnknownExtension(t *testing.T) {
	t.Parallel()

	_, err := NewProfile("testdata/somefile.badext")

	assert.Error(t, err)
}

func TestNewProfile_BadDotfilesDirectory(t *testing.T) {
	t.Parallel()

	_, err := NewProfile("testdata/profile_bad_dotfiles.json")

	assert.Error(t, err)
	assert.Contains(t, err.Error(), "must be an absolute path")
}

func TestNewProfile_BadSourcesDirectory(t *testing.T) {
	t.Parallel()

	_, err := NewProfile("testdata/profile_bad_sources.json")

	assert.Error(t, err)
	assert.Contains(t, err.Error(), "must be a relative path")
}

func TestNewProfile_BadDestinationDirectory(t *testing.T) {
	t.Parallel()

	_, err := NewProfile("testdata/profile_bad_destination.json")

	assert.Error(t, err)
	assert.Contains(t, err.Error(), "must be an absolute path")
}

func TestNewProfile_BadBackupDirectory(t *testing.T) {
	t.Parallel()

	_, err := NewProfile("testdata/profile_bad_backup.json")

	assert.Error(t, err)
	assert.Contains(t, err.Error(), "must be an absolute path")
}

func TestNewProfile_ExpandEnv(t *testing.T) {
	t.Setenv("TEST_DOTFILES_DIR", "/my/dotfiles")
	t.Setenv("TEST_DESTINATION_DIR", "/my/destination")
	t.Setenv("TEST_BACKUP_DIR", "/my/backup")

	p, err := NewProfile("testdata/profile_env_vars.json")

	require.NoError(t, err)
	assert.Equal(t, "/my/dotfiles", p.DotfilesDir())
	assert.Equal(t, "/my/destination", p.DestinationDir())
	assert.Equal(t, "/my/backup", p.BackupDir())
}

func TestNewProfile_Mapping_TOML(t *testing.T) {
	t.Parallel()

	p, err := NewProfile("testdata/profile_mapping.toml")

	require.NoError(t, err)
	assert.Equal(t, Destinations{{Path: "dst/single"}}, p.Data().Mapping["src/single"])
	assert.Equal(t, Destinations{{Path: "dst/one"}, {Path: "dst/two"}}, p.Data().Mapping["src/multi"])
	assert.Equal(t, Destinations{{Path: "/abs/sudo", Sudo: true}}, p.Data().Mapping["src/table"])
	assert.Equal(t, Destinations{{Path: "dst/plain"}, {Path: "/abs/mixed", Sudo: true}}, p.Data().Mapping["src/mixed"])
}

func TestNewProfile_Mapping_JSON(t *testing.T) {
	t.Parallel()

	p, err := NewProfile("testdata/profile_mapping.json")

	require.NoError(t, err)
	assert.Equal(t, Destinations{{Path: "dst/single"}}, p.Data().Mapping["src/single"])
	assert.Equal(t, Destinations{{Path: "dst/one"}, {Path: "dst/two"}}, p.Data().Mapping["src/multi"])
	assert.Equal(t, Destinations{{Path: "/abs/sudo", Sudo: true}}, p.Data().Mapping["src/table"])
	assert.Equal(t, Destinations{{Path: "dst/plain"}, {Path: "/abs/mixed", Sudo: true}}, p.Data().Mapping["src/mixed"])
}

func TestNewProfile_DefaultValues(t *testing.T) {
	home := os.Getenv("HOME")
	profilePath, err := filepath.Abs("testdata/profile_defaults.json")
	require.NoError(t, err)
	profileDir := filepath.Dir(profilePath)

	p, err := NewProfile(profilePath)

	require.NoError(t, err)
	assert.Equal(t, profileDir, p.DotfilesDir())
	assert.Equal(t, "", p.SourcesDir())
	assert.Equal(t, home, p.DestinationDir())
	assert.Equal(t, home+"/.dotfiles~", p.BackupDir())
}

func TestNewProfile_Mapping_InvalidDestination(t *testing.T) {
	t.Parallel()

	cases := map[string]string{
		"toml unknown key":  "[mapping]\n\"src\" = { path = \"/x\", root = true }\n",
		"toml missing path": "[mapping]\n\"src\" = { sudo = true }\n",
		"toml bad sudo":     "[mapping]\n\"src\" = { path = \"/x\", sudo = \"yes\" }\n",
		"toml bad item":     "[mapping]\n\"src\" = [1]\n",
		"toml empty path":   "[mapping]\n\"src\" = \"\"\n",
		"json unknown key":  `{"mapping": {"src": {"path": "/x", "root": true}}}`,
		"json missing path": `{"mapping": {"src": {"sudo": true}}}`,
		"json bad item":     `{"mapping": {"src": [1]}}`,
		"json empty path":   `{"mapping": {"src": [""]}}`,
		"json empty array":  `{"mapping": {"src": []}}`,
		"json null":         `{"mapping": {"src": null}}`,
		"toml empty array":  "[mapping]\n\"src\" = []\n",
	}

	for name, content := range cases {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			ext := profileExtJSON
			if strings.HasPrefix(name, "toml") {
				ext = profileExtTOML
			}
			profilePath := filepath.Join(t.TempDir(), "dotbro"+ext)
			require.NoError(t, os.WriteFile(profilePath, []byte(content), 0600))

			_, err := NewProfile(profilePath)

			assert.ErrorContains(t, err, "mapping destination")
		})
	}
}

func TestProfile_DestinationPath(t *testing.T) {
	t.Parallel()

	p := Profile{data: ProfileData{Directories: Directories{
		Destination: "/home/user",
		Backup:      "/home/user/.dotfiles~",
	}}}

	assert.Equal(t, "/home/user/.bashrc", p.DestinationPath(".bashrc"))
	assert.Equal(t, "/Library/App Support/x.json", p.DestinationPath("/Library/App Support/x.json"))
	assert.Equal(t, "/etc/x", p.DestinationPath("/etc//y/../x"))

	assert.Equal(t, "/home/user/.dotfiles~/.bashrc", p.BackupPath(".bashrc"))
	assert.Equal(t, "/home/user/.dotfiles~/Library/App Support/x.json", p.BackupPath("/Library/App Support/x.json"))
}

func TestProfile_MappedDirs(t *testing.T) {
	t.Parallel()

	p := Profile{data: ProfileData{
		Directories: Directories{Destination: "/home/user/"},
		Mapping: map[string]Destinations{
			"bashrc": {{Path: ".bashrc"}},
			"a":      {{Path: ".claude/skills/a"}, {Path: ".agents/skills/a"}},
			"b":      {{Path: ".claude/skills/b"}, {Path: "/home/user/.agents//skills/b"}},
			"hosts":  {{Path: "/etc/hosts", Sudo: true}},
			"shells": {{Path: "/etc/shells"}},
			"x":      {{Path: "/opt/x/config"}},
		},
	}}

	// /etc is left out because one of its destinations needs sudo.
	assert.Equal(t, []string{"/home/user/.agents/skills", "/home/user/.claude/skills", "/opt/x"}, p.MappedDirs())
	assert.Empty(t, Profile{data: ProfileData{Directories: Directories{Destination: "/home/user"}}}.MappedDirs())
}
