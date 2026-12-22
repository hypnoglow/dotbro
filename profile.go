package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path"
	"path/filepath"
	"slices"

	"github.com/BurntSushi/toml"
)

// Profile file extensions.
const (
	profileExtTOML = ".toml"
	profileExtJSON = ".json"
)

// Profile represents a loaded profile with its file path and data.
type Profile struct {
	// filepath is the path to the profile file itself.
	filepath string

	// data contains the parsed profile data.
	data ProfileData
}

// ProfileData represents the data structure of a profile file.
type ProfileData struct {
	// Directories contains paths configuration for dotfiles management.
	Directories Directories `toml:"directories" json:"directories"`

	// Mapping defines source-to-destination file mappings.
	// A single source may be linked to one or more destinations.
	Mapping map[string]Destinations `toml:"mapping" json:"mapping"`

	// Files contains file filtering options.
	Files Files `toml:"files" json:"files"`
}

// Destination is a single destination of a source file in
// [ProfileData.Mapping].
type Destination struct {
	// Path is where the symlink is created. A relative path is resolved
	// against [Directories.Destination]; an absolute path is used as is.
	Path string `json:"path"`

	// Sudo makes dotbro run the commands that change this destination
	// (mkdir, ln, rm, mv) through sudo. Checks never need sudo, so a correct
	// symlink is accepted without asking for a password.
	Sudo bool `json:"sudo,omitempty"`
}

// Destinations is a list of destinations for a single source file in
// [ProfileData.Mapping]. In TOML and JSON it may be written as a string,
// a table/object with "path" and "sudo" keys, or an array of those.
type Destinations []Destination

// UnmarshalTOML implements TOML decoding for Destinations.
func (d *Destinations) UnmarshalTOML(v any) error {
	switch val := v.(type) {
	case []any:
		if len(val) == 0 {
			return errors.New("mapping destination: empty array")
		}
		dst := make(Destinations, 0, len(val))
		for _, item := range val {
			one, err := destinationFromTOML(item)
			if err != nil {
				return err
			}
			dst = append(dst, one)
		}
		*d = dst
		return nil
	default:
		one, err := destinationFromTOML(v)
		if err != nil {
			return err
		}
		*d = Destinations{one}
		return nil
	}
}

func destinationFromTOML(v any) (Destination, error) {
	switch val := v.(type) {
	case string:
		if val == "" {
			return Destination{}, errors.New("mapping destination: path must not be empty")
		}
		return Destination{Path: val}, nil
	case map[string]any:
		var dst Destination
		for key, item := range val {
			switch key {
			case "path":
				s, ok := item.(string)
				if !ok {
					return Destination{}, fmt.Errorf("mapping destination: 'path' must be a string, got %T", item)
				}
				dst.Path = s
			case "sudo":
				b, ok := item.(bool)
				if !ok {
					return Destination{}, fmt.Errorf("mapping destination: 'sudo' must be a boolean, got %T", item)
				}
				dst.Sudo = b
			default:
				return Destination{}, fmt.Errorf("mapping destination: unknown key %q", key)
			}
		}
		if dst.Path == "" {
			return Destination{}, errors.New("mapping destination: 'path' is required")
		}
		return dst, nil
	default:
		return Destination{}, fmt.Errorf("mapping destination: expected string, table or array, got %T", v)
	}
}

// UnmarshalJSON implements JSON decoding for Destinations.
func (d *Destinations) UnmarshalJSON(data []byte) error {
	var arr []json.RawMessage
	if err := json.Unmarshal(data, &arr); err == nil {
		if len(arr) == 0 {
			return errors.New("mapping destination: empty array or null")
		}
		dst := make(Destinations, 0, len(arr))
		for _, item := range arr {
			one, err := destinationFromJSON(item)
			if err != nil {
				return err
			}
			dst = append(dst, one)
		}
		*d = dst
		return nil
	}

	one, err := destinationFromJSON(data)
	if err != nil {
		return err
	}
	*d = Destinations{one}
	return nil
}

func destinationFromJSON(data []byte) (Destination, error) {
	var s string
	if err := json.Unmarshal(data, &s); err == nil {
		if s == "" {
			return Destination{}, errors.New("mapping destination: path must not be empty")
		}
		return Destination{Path: s}, nil
	}

	var dst Destination
	dec := json.NewDecoder(bytes.NewReader(data))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&dst); err != nil {
		return Destination{}, fmt.Errorf("mapping destination: expected string, object or array: %w", err)
	}
	if dst.Path == "" {
		return Destination{}, errors.New("mapping destination: 'path' is required")
	}
	return dst, nil
}

// Directories represents [directories] section of a profile.
type Directories struct {
	// Dotfiles is the root directory containing dotfiles to manage.
	Dotfiles string `toml:"dotfiles" json:"dotfiles"`

	// Sources is a subdirectory within Dotfiles containing actual dotfiles.
	//
	// Deprecated: use Dotfiles directly.
	Sources string `toml:"sources" json:"sources"`

	// Destination is the target directory where symlinks will be created.
	Destination string `toml:"destination" json:"destination"`

	// Backup is the directory for storing original files before symlinking.
	Backup string `toml:"backup" json:"backup"`
}

// Files represents [files] section of a profile.
type Files struct {
	Excludes []string
}

// NewProfile returns a new Profile.
func NewProfile(filename string) (*Profile, error) {
	var data ProfileData
	var err error

	switch filepath.Ext(filename) {
	case profileExtTOML:
		data, err = profileDataFromTOML(filename)
	case profileExtJSON:
		data, err = profileDataFromJSON(filename)
	default:
		err = fmt.Errorf("unknown profile file extension %s: supported extensions are .toml and .json", filename)
	}

	if err != nil {
		return nil, err
	}

	data, err = processProfileData(data, filename)
	if err != nil {
		return nil, err
	}

	return &Profile{
		filepath: filename,
		data:     data,
	}, nil
}

// Filepath returns the path to the profile file.
func (p Profile) Filepath() string {
	return p.filepath
}

// Data returns the profile data.
func (p Profile) Data() ProfileData {
	return p.data
}

// DotfilesDir returns the dotfiles directory path.
func (p Profile) DotfilesDir() string {
	return p.data.Directories.Dotfiles
}

// SourcesDir returns the sources subdirectory path.
//
// Deprecated: use DotfilesDir directly.
func (p Profile) SourcesDir() string {
	return p.data.Directories.Sources
}

// DestinationDir returns the destination directory path.
func (p Profile) DestinationDir() string {
	return p.data.Directories.Destination
}

// BackupDir returns the backup directory path.
func (p Profile) BackupDir() string {
	return p.data.Directories.Backup
}

// DestinationPath returns the absolute path of a mapping destination: an
// absolute dst is returned as is, a relative one is resolved against
// [Profile.DestinationDir].
func (p Profile) DestinationPath(dst string) string {
	if path.IsAbs(dst) {
		return path.Clean(dst)
	}
	return path.Join(p.DestinationDir(), dst)
}

// MappedDirs returns the parent directories of all mapping destinations, each
// one once, in sorted order. It leaves out [Profile.DestinationDir], and any
// directory that has a sudo destination.
func (p Profile) MappedDirs() []string {
	sudoDirs := make(map[string]bool)
	for _, dsts := range p.data.Mapping {
		for _, dst := range dsts {
			dir := path.Dir(p.DestinationPath(dst.Path))
			sudoDirs[dir] = sudoDirs[dir] || dst.Sudo
		}
	}
	delete(sudoDirs, path.Clean(p.DestinationDir()))

	dirs := make([]string, 0, len(sudoDirs))
	for dir, sudo := range sudoDirs {
		if !sudo {
			dirs = append(dirs, dir)
		}
	}
	slices.Sort(dirs)
	return dirs
}

// BackupPath returns where the original file at a mapping destination is
// moved before the symlink is installed. Absolute destinations are mirrored
// under [Profile.BackupDir].
func (p Profile) BackupPath(dst string) string {
	return path.Join(p.BackupDir(), dst)
}

func profileDataFromTOML(filename string) (ProfileData, error) {
	var data ProfileData
	if _, err := toml.DecodeFile(filename, &data); err != nil {
		return ProfileData{}, err
	}
	return data, nil
}

func profileDataFromJSON(filename string) (ProfileData, error) {
	file, err := os.ReadFile(filename)
	if err != nil {
		return ProfileData{}, err
	}

	var data ProfileData
	if err = json.Unmarshal(file, &data); err != nil {
		return ProfileData{}, err
	}
	return data, nil
}

func processProfileData(data ProfileData, profilePath string) (ProfileData, error) {
	home := os.Getenv("HOME")
	profileDir := path.Dir(profilePath)

	dirs := [4]directory{
		{
			name:         "dotfiles",
			value:        data.Directories.Dotfiles,
			defaultValue: profileDir,
			relative:     false,
		},
		{
			name:         "sources",
			value:        data.Directories.Sources,
			defaultValue: "",
			relative:     true,
		},
		{
			name:         "destination",
			value:        data.Directories.Destination,
			defaultValue: home,
			relative:     false,
		},
		{
			name:         "backup",
			value:        data.Directories.Backup,
			defaultValue: home + "/.dotfiles~",
			relative:     false,
		},
	}

	for i := range dirs {
		dirs[i].value = os.ExpandEnv(dirs[i].value)
		if dirs[i].value == "" {
			dirs[i].value = dirs[i].defaultValue
		}

		if dirs[i].relative {
			if err := checkDirectoryRelative(dirs[i].name, dirs[i].value); err != nil {
				return ProfileData{}, err
			}
		} else {
			if err := checkDirectoryAbsolute(dirs[i].name, dirs[i].value); err != nil {
				return ProfileData{}, err
			}
		}
	}

	data.Directories.Dotfiles = dirs[0].value
	data.Directories.Sources = dirs[1].value
	data.Directories.Destination = dirs[2].value
	data.Directories.Backup = dirs[3].value

	return data, nil
}

type directory struct {
	name         string
	value        string
	defaultValue string
	relative     bool
}

func checkDirectoryAbsolute(name, dir string) error {
	if !path.IsAbs(dir) {
		return fmt.Errorf(
			"'directories.%s' must be an absolute path",
			name,
		)
	}
	return nil
}

func checkDirectoryRelative(name, dir string) error {
	if path.IsAbs(dir) {
		return fmt.Errorf(
			"'directories.%s' must be a relative path",
			name,
		)
	}
	return nil
}
