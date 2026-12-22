package main

import (
	"context"
	"fmt"
	"log/slog"
	"os"
	"path/filepath"
)

type Cleaner struct {
	os     OS
	logger *slog.Logger
}

func NewCleaner(os OS, logger *slog.Logger) Cleaner {
	return Cleaner{
		os:     os,
		logger: logger,
	}
}

func (c *Cleaner) CleanDeadSymlinks(ctx context.Context, dirPath string) error {
	dir, err := c.os.Open(dirPath)
	if err != nil {
		return err
	}

	defer func() {
		dirCloseErr := dir.Close()
		if err == nil {
			err = dirCloseErr
		}
	}()

	dirInfo, err := dir.Stat()
	if err != nil {
		return err
	}

	if !dirInfo.IsDir() {
		return fmt.Errorf("Specified dirPath %s is not a directory", dirPath)
	}

	files, err := dir.Readdir(0)
	if err != nil {
		return err
	}

	return c.cleanFiles(ctx, dirPath, files)
}

// CleanMappedDirs removes dead symlinks left in dirs by the profile whose
// dotfiles live in dotfilesDir. Links of other tools share these directories,
// so a link is removed only if it is dead and its target is inside dotfilesDir.
//
// The cleanup is optional housekeeping: a problem with one directory or link
// is logged and the rest is still processed.
func (c *Cleaner) CleanMappedDirs(ctx context.Context, dirs []string, dotfilesDir string) {
	if len(dirs) == 0 {
		return
	}

	// If the dotfiles directory is not there (renamed, volume not mounted),
	// every link into it looks dead.
	dotfilesReal, err := filepath.EvalSymlinks(dotfilesDir)
	if err != nil {
		c.logger.WarnContext(ctx, "Skip cleaning mapped directories: dotfiles directory is not available",
			slog.String("path", dotfilesDir), slog.Any("error", err))
		return
	}
	roots := []string{dotfilesDir, dotfilesReal}

	for _, dir := range dirs {
		if err := c.cleanMappedDir(ctx, dir, roots); err != nil {
			c.logger.WarnContext(ctx, "Cannot clean dead symlinks in directory",
				slog.String("path", dir), slog.Any("error", err))
		}
	}
}

// Checks each file, if it is a bad symlink - removes it.
func (c *Cleaner) cleanFiles(ctx context.Context, dirPath string, files []os.FileInfo) error {
	removedAny := false
	for _, fileInfo := range files {
		if fileInfo.Mode()&os.ModeSymlink != os.ModeSymlink {
			continue
		}

		filepath := dirPath + "/" + fileInfo.Name()
		_, err := c.os.Stat(filepath)
		if err == nil {
			// symlink is correct
			continue
		}

		if !os.IsNotExist(err) {
			return err
		}

		// file not exists => bad symlink, remove it

		if err := c.os.Remove(filepath); err != nil {
			return err
		}

		if !removedAny {
			removedAny = true
			c.logger.InfoContext(ctx, "Cleaning dead symlinks...")
		}

		c.logger.InfoContext(ctx, "removed broken symlink",
			slog.String("status", "✓"),
			slog.String("path", filepath))
	}

	return nil
}

// cleanMappedDir cleans a single directory. The roots are the paths by which
// the dotfiles directory is known: as configured and with symlinks resolved.
func (c *Cleaner) cleanMappedDir(ctx context.Context, dir string, roots []string) error {
	// The system resolves relative targets against the real directory.
	realDir, err := filepath.EvalSymlinks(dir)
	if os.IsNotExist(err) {
		return nil
	}
	if err != nil {
		return err
	}

	// Inside the dotfiles directory the target does not tell whose link it
	// is, and the link may be a part of the repository.
	if isInsideAny(roots, realDir) {
		c.logger.DebugContext(ctx, "skip cleaning: directory is inside dotfiles", slog.String("path", dir))
		return nil
	}

	entries, err := os.ReadDir(realDir)
	if err != nil {
		return err
	}

	for _, entry := range entries {
		if entry.Type()&os.ModeSymlink == 0 {
			continue
		}
		link := filepath.Join(dir, entry.Name())
		if err := c.cleanMappedLink(ctx, link, realDir, roots); err != nil {
			c.logger.WarnContext(ctx, "Cannot clean symlink",
				slog.String("path", link), slog.Any("error", err))
		}
	}

	return nil
}

// cleanMappedLink removes link if it is dead and points inside one of roots.
func (c *Cleaner) cleanMappedLink(ctx context.Context, link, realDir string, roots []string) error {
	target, err := c.os.Readlink(link)
	if err != nil {
		return err
	}
	if !filepath.IsAbs(target) {
		target = filepath.Join(realDir, target)
	}
	if !isInsideAny(roots, target) {
		return nil
	}

	if _, err = c.os.Stat(link); err == nil {
		return nil
	}
	if !c.os.IsNotExist(err) {
		return err
	}

	if err = c.os.Remove(link); err != nil {
		return err
	}
	c.logger.InfoContext(ctx, "removed broken symlink",
		slog.String("status", "✓"),
		slog.String("path", link))
	return nil
}

// isInsideAny reports whether target is one of the roots or is below it. It
// compares whole path components: "/dotfiles-backup" is not in "/dotfiles".
func isInsideAny(roots []string, target string) bool {
	for _, root := range roots {
		rel, err := filepath.Rel(root, target)
		if err == nil && filepath.IsLocal(rel) {
			return true
		}
	}
	return false
}
