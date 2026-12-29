# Change log

All notable changes to this project will be documented in this file.
This project adheres to [Semantic Versioning](http://semver.org/).
Also, this CHANGELOG adheres to the idea of [Keep a CHANGELOG](http://keepachangelog.com/).

## Unreleased
### Added
- Absolute destination paths in `[mapping]`.
- `sudo = true` for a mapping destination: dotbro runs the commands that change
  it through `sudo`, and only when the symlink is missing or wrong.
- Automatic cleanup also removes dead symlinks from the parent directories of
  mapped destinations, but only those that point into the profile's `dotfiles`
  directory. Directories with a `sudo = true` destination are skipped.

### Changed
- An empty mapping destination (`"src" = ""`) is now an error. Before, it
  resolved to `directories.destination` itself. An empty array is an error too.
- A destination starting with `/` is now absolute. Before, `"/.vimrc"` meant
  `$HOME/.vimrc`.
- Automatic cleanup of `directories.destination` removes a dead symlink only if
  it points into the profile's `dotfiles` directory. Before, it removed every
  dead symlink there, including links of other tools.
- The "Installing dotfiles" line is printed only for a profile that has symlinks
  to set. `--verbose` still shows every profile.
- The terminal output shortens the home directory to `~`. The log file keeps full
  paths.

## 0.2.0 - 2016-09-23
### Added
- Implement "add file" feature. See `README.md` for details. It does a backup copy, moves the file and creates a symlink to your file.

## 0.1.1 - 2016-06-29
### Fixed
- Fix permission issue on backup and symlink install

## 0.1.0 - 2016-05-26
### Added
- Dotbro is born!
