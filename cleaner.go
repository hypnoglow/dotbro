package main

import (
	"context"
	"errors"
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

// CleanDeadSymlinks removes dead symlinks left by the profile whose dotfiles
// live in dotfilesDir. It looks at the top level of destinationDir and of each
// of mappedDirs. Links of other tools share these directories, so a link is
// removed only if it is dead and its target is inside dotfilesDir.
//
// A problem with destinationDir is returned as an error. The mapped directories
// are optional: a missing one is skipped, any other problem is logged and the
// rest is still processed.
func (c *Cleaner) CleanDeadSymlinks(ctx context.Context, destinationDir string, mappedDirs []string, dotfilesDir string) error {
	// If the dotfiles directory is not there (renamed, volume not mounted),
	// every link into it looks dead.
	dotfilesReal, err := filepath.EvalSymlinks(dotfilesDir)
	if err != nil {
		c.logger.WarnContext(ctx, "Skip cleaning dead symlinks: dotfiles directory is not available",
			slog.String("path", dotfilesDir), slog.Any("error", err))
		return nil
	}
	roots := []string{dotfilesDir, dotfilesReal}

	if err := c.cleanDir(ctx, destinationDir, roots); err != nil {
		return err
	}

	for _, dir := range mappedDirs {
		if _, err := c.os.Stat(dir); c.os.IsNotExist(err) {
			continue
		}
		if err := c.cleanDir(ctx, dir, roots); err != nil {
			c.logger.WarnContext(ctx, "Cannot clean dead symlinks in directory",
				slog.String("path", dir), slog.Any("error", err))
		}
	}

	return nil
}

// cleanDir cleans a single directory. The roots are the paths by which the
// dotfiles directory is known: as configured and with symlinks resolved. A link
// that cannot be cleaned does not stop the others.
func (c *Cleaner) cleanDir(ctx context.Context, dir string, roots []string) error {
	// The system resolves relative targets against the real directory.
	realDir, err := filepath.EvalSymlinks(dir)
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

	var errs []error
	for _, entry := range entries {
		if entry.Type()&os.ModeSymlink == 0 {
			continue
		}
		if err := c.cleanLink(ctx, filepath.Join(dir, entry.Name()), realDir, roots); err != nil {
			errs = append(errs, err)
		}
	}

	return errors.Join(errs...)
}

// cleanLink removes link if it is dead and points inside one of roots.
func (c *Cleaner) cleanLink(ctx context.Context, link, realDir string, roots []string) error {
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
