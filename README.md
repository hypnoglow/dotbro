# dotbro - simple yet effective dotfiles manager.

[![CI](https://github.com/hypnoglow/dotbro/actions/workflows/ci.yaml/badge.svg)](https://github.com/hypnoglow/dotbro/actions/workflows/ci.yaml)
[![Go Report Card](https://goreportcard.com/badge/github.com/hypnoglow/dotbro)](https://goreportcard.com/report/github.com/hypnoglow/dotbro)

*Dotbro* is a tool which helps you install and keep your dotfiles up to date.

## tl;dr

1. Create simple [profile](#profiles).

2. Run dotbro first time:
    
        dotbro --config path/to/your/dotbro.toml
    
3. Next time just execute:

        dotbro

## Dotfiles? What?

Read about dotfiles on [GitHub page](https://dotfiles.github.io/).
I think [this article](https://webpro.nl/articles/getting-started-with-dotfiles) by *Lars Kappert* will give you enough understanding.
So, if you don't have your dotfiles repository yet, it's time to create it. Next, read further to explore an easy way to manage your dotfiles. 

## Motivation

Dotfiles are generally stored in VCS and symlinked from repo directory to your `$HOME` - this is one of the best patterns because you can track changes easily and commit them to your dotfiles repo. However, this pattern does not offer you any way to install your dotfiles, so often people end up writing their own script e.g. in bash, which is not good for long-term purposes (I know that because I had one).

This tool was made to deal with dotfiles installation, so you don't waste your time writing your install scripts and focus only on your dotfiles themselves.

*Dotbro* takes on the routine. The main task - installing your dotfiles in one command on any of your machines.

## Features

### Simple Configuration

All you need is simple [profile](#profiles) in JSON or TOML format.

The extra benefit is that you do not need any special tooling if you use multiple different operation systems, e.g Linux and macOS.
You can use one single dotfiles repository with multiple dotbro profiles inside - one for each OS.
What can be easier?

### Explicit Mapping

You may want to (or you do already) store your dotfiles in a neat way using named directories like `bash/bashrc`.
Obviously, you want to symlink it to proper place `$HOME/.bashrc`.
This is easily done by writing such string in `[mapping]` section:

```toml
"bash/bashrc" = ".bashrc"
```

### Smart Profiles

First time you run dotbro, specify the profile (`dotbro.toml` file you created).
Dotbro remembers path to this file and use it in further runs.

### Automatic Cleanup

Dotbro cleans broken symlinks on every install and on `dotbro clean`. It looks at
the top level of these directories and never walks subdirectories:

- Your destination path (`$HOME` by default).
- The parent directory of every destination in `[mapping]`. For example, the
  mapping `"skills/foo" = ".claude/skills/foo"` makes dotbro clean
  `~/.claude/skills`.

Other tools may keep links there too, so a symlink is removed only if it is
broken **and** points into the `dotfiles` directory of the profile. If you move
your dotfiles to another path, broken links to the old path stay, except those
in `[mapping]`: install replaces them.

So when you delete a file from your dotfiles together with its mapping entry,
its old link goes away as long as another mapping entry still uses the same
directory.

Dotbro never runs `sudo` for the cleanup: a mapped directory that has a
destination with `sudo = true` is skipped. Mapped directories that do not exist
and any directory inside `dotfiles` are skipped too. If a mapped directory or a
link in it cannot be cleaned, dotbro prints a warning and goes on. If the
`dotfiles` directory is not available, nothing is cleaned.

### `add` command

Dotbro can automate the routine of adding an existing file to your dotfiles repo.
The command infers where the file should live in the repository, shows an
interactive plan, lets you correct the repository path, then backs up the
original file, moves it into the repo, creates a symlink back to the original
location, and updates `[mapping]` in `dotbro.toml`.

The first implementation is intentionally conservative: it supports regular
files, TOML profiles with an existing `[mapping]` section, and interactive
terminal usage.

## Installation

### [Go](https://go.dev/doc/install) toolchain

    go install github.com/hypnoglow/dotbro@latest

This downloads the source code, builds and installs the latest version of dotbro.
Then you can use `dotbro` command right away.

### Arch Linux

`dotbro` package is available in AUR:

https://aur.archlinux.org/packages/dotbro/

### Precompiled binary

Coming soon ...

## Configuration

### Profiles

*Profile* is a typical [dotbro.toml](dotbro.toml) (or `dotbro.json`) file. It defines directories and mappings.

You can have multiple profiles for different purposes. For example, you can have a profile for your work environment and another for your personal environment.

Profile can be either TOML or JSON file.
TOML is peferred, because it's a bit clearer and allows comments.
However, JSON is good option for profiles without explicit mapping, it's short and simple.

Example of a simple profile in TOML format:

https://github.com/hypnoglow/dotbro/blob/2493e151a4ed08b60ab7d1266a36dde23349b258/profile.toml#L1-L75

See more examples in [config_examples](https://github.com/hypnoglow/dotbro/tree/master/config_examples) directory of this repo.

#### Options

Profile has 3 sections:
- directories
- mapping
- files

#### Directories

Option | Description | Example | Default
--- | --- | --- | ---
dotfiles | Directory of your dotfiles repository. | `$HOME/dotfiles` | Directory of your profile file.
sources | **DEPRECATED** Directory relative to `dotfiles` where dotfiles are stored. You want to set this option if you keep your dotfiles in a subdirectory of your repo. By default this is empty, assuming your dotfiles are on the first level of `dotfiles` directory. | `src` | none
destination | Your dotfiles will be linked there. | `$HOME` | `$HOME`
backup | Your original files will be backuped there. | `$HOME/backups/dotfiles` | `$HOME/.dotfiles~`

#### Mapping

Each option here represents source file and destination file.  
Example: your dotfiles directory is `$HOME/dotfiles`. In that directory, you have folder `vim` and file `vimrc` in that folder, so path is `$HOME/dotfiles/vim/vimrc`.
In `directories` section you have already specified `dotfiles = "$HOME/dotfiles"`. So to install your `vimrc` properly you need to specify such line in mapping section:
```
"vim/vimrc" = ".vimrc"
```

A single source file can also be linked to multiple destinations by providing an array:
```
"editorconfig" = [".editorconfig", "projects/.editorconfig"]
```

A destination may be an absolute path. It is used as is instead of being
resolved against `destination`:
```
"ssh/config" = "/Users/me/.ssh/config"
```

If a destination is owned by root, write it as a table and set `sudo = true`.
dotbro checks the existing file without privileges and runs `sudo` only when
something has to change (create the directory, create or replace the symlink,
back up a regular file). A correct symlink is accepted without asking for a
password. For example, on the first run the stock `/etc/hosts` is moved to
`backup` and replaced with a symlink; later runs find the symlink and need no
`sudo`:
```
"hosts/hosts" = { path = "/etc/hosts", sudo = true }
```

Tables and strings can be mixed in an array. Directories created with `sudo`
get mode `0755`; commands run as root are called by absolute path
(`/bin/mkdir`, `/bin/ln`, `/bin/mv`, `/bin/rm`).

A regular file at an absolute destination is backed up under `backup` with the
full path mirrored, e.g. `$HOME/.dotfiles~/etc/hosts`; if it was moved with
`sudo`, the backup copy stays owned by root.

Checks run without `sudo`, so the parent directory of a `sudo` destination
must be readable by you (as `/etc` is).

Dead symlink cleanup also looks in the directories of absolute destinations, but
skips a directory that has a `sudo` destination. See
[Automatic Cleanup](#automatic-cleanup).

Also, mapping is optional. If you do not specify any mapping, `dotbro` will symlink all files from your dotfiles directory to your destination directory respectively. If you do want this approach, but want some files to be excluded, see [Files](#files) section.

#### Files

As said above, this section is for symlinking all dotfiles without mapping specification.

Option | Description | Example | Default
--- | --- | --- | ---
excludes | Files to exclude from being installed | `excludes = ["README.md", "dotbro.toml"]` | none

Summing up, your profile without mapping will look like this:

```toml
[directories]

dotfiles = "$HOME/dotfiles"

[mapping]

excludes = [
    "README.md",
    "dotbro.toml"
]
```

## Usage

Take a look at usage info running:

    dotbro --help

If you haven't prepared your `dotbro.toml` yet, it's time to do it.
When your profile is ready, run:

    dotbro -c <path/to/dotbro.toml>

This installs your dotfiles.

Further runs you can omit profile - dotbro have remembered it for you.
So just run:

    dotbro

### Adding a file

To move an existing file into your dotfiles repository, run:

    dotbro add ~/.config/foo/config.toml

`dotbro add` is interactive. If several configured dotfiles repositories have a
profile for the current host, dotbro first asks which repository to use. Before
changing anything it prints a plan with the input path, destination-relative
path, inferred app, final repository path, backup path, symlink destination,
mapping entry, and target config file(s).

You can accept the inferred repository path or type a corrected one. For common
files, dotbro asks whether to update only the current profile or all profiles in
this dotfiles repo. If the final repository path contains `@profiles/<profile>`,
dotbro updates only the current profile. New mapping entries are inserted into
`[mapping]` without reformatting the file: after existing entries for the same
app, or alphabetically by app name with blank lines between app groups.

Current limitations:

- only regular files are supported;
- directories and symlinks are rejected;
- automatic config editing supports TOML profiles only;
- the target profile must already contain a `[mapping]` section;
- non-interactive usage is rejected.

## Issues

If you experience any problems, please submit an issue and attach dotbro log file,
which can be found at `$HOME/.dotbro/dotbro.log`.

## License

[MIT](https://github.com/hypnoglow/dotbro/blob/master/LICENSE.md)
