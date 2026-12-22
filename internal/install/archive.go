package install

import (
	"archive/tar"
	"compress/gzip"
	"context"
	"fmt"
	"io"
	"os"
	"path"
	"path/filepath"
	"sort"
	"strings"

	"jmanage/internal/platform"
)

func extractTarGz(ctx context.Context, archivePath, destination, rootPrefix string) error {
	root, err := cleanArchivePath(rootPrefix)
	if err != nil {
		return err
	}
	file, err := os.Open(archivePath)
	if err != nil {
		return err
	}
	defer file.Close()
	gzipReader, err := gzip.NewReader(file)
	if err != nil {
		return err
	}
	defer gzipReader.Close()
	reader := tar.NewReader(gzipReader)
	directoryModes := make(map[string]os.FileMode)
	var symlinks []string
	for {
		if err := ctx.Err(); err != nil {
			return err
		}
		header, err := reader.Next()
		if err == io.EOF {
			if err := verifySymlinks(destination, symlinks); err != nil {
				return err
			}
			return applyDirectoryModes(directoryModes)
		}
		if err != nil {
			return fmt.Errorf("read tar archive: %w", err)
		}
		name, err := cleanArchivePath(header.Name)
		if err != nil {
			return err
		}
		if name == "." {
			continue
		}
		rel, err := relativeToRoot(name, root)
		if err != nil {
			return err
		}
		if rel == "." {
			continue
		}
		target, err := secureJoin(destination, rel)
		if err != nil {
			return err
		}
		if err := checkParents(destination, target); err != nil {
			return err
		}
		switch header.Typeflag {
		case tar.TypeDir:
			mode := os.FileMode(header.Mode).Perm()
			if mode == 0 {
				mode = 0o755
			}
			if err := makeDirectory(target, mode); err != nil {
				return err
			}
			directoryModes[target] = mode
		case tar.TypeReg, tar.TypeRegA:
			if err := writeRegularFile(reader, target, os.FileMode(header.Mode).Perm()); err != nil {
				return err
			}
		case tar.TypeSymlink:
			if err := validateSymlink(name, header.Linkname, root); err != nil {
				return err
			}
			if err := os.MkdirAll(filepath.Dir(target), 0o755); err != nil {
				return err
			}
			if err := os.Symlink(header.Linkname, target); err != nil {
				return fmt.Errorf("create symlink %s: %w", rel, err)
			}
			symlinks = append(symlinks, rel)
		case tar.TypeLink:
			if err := createHardlink(destination, name, header.Linkname, root, target); err != nil {
				return err
			}
		case tar.TypeXHeader, tar.TypeXGlobalHeader, tar.TypeGNULongName, tar.TypeGNULongLink:
			continue
		default:
			return fmt.Errorf("unsupported tar entry type %d for %s", header.Typeflag, header.Name)
		}
	}
}

func cleanArchivePath(value string) (string, error) {
	if value == "" {
		return ".", nil
	}
	if strings.ContainsRune(value, '\x00') || strings.Contains(value, "\\") {
		return "", fmt.Errorf("unsafe archive path %q", value)
	}
	clean := path.Clean(value)
	if path.IsAbs(clean) || clean == ".." || strings.HasPrefix(clean, "../") {
		return "", fmt.Errorf("archive path escapes extraction root: %q", value)
	}
	return clean, nil
}

func relativeToRoot(name, root string) (string, error) {
	if root == "" || root == "." {
		return name, nil
	}
	if name == root {
		return ".", nil
	}
	if strings.HasPrefix(name, root+"/") {
		return strings.TrimPrefix(name, root+"/"), nil
	}
	return "", fmt.Errorf("archive entry %q is outside package root %q", name, root)
}

func secureJoin(destination, rel string) (string, error) {
	nativeRel := filepath.FromSlash(rel)
	if filepath.IsAbs(nativeRel) || platform.HasVolumeName(nativeRel) {
		return "", fmt.Errorf("archive path escapes extraction root: %q", rel)
	}
	target := filepath.Join(destination, nativeRel)
	check, err := filepath.Rel(destination, target)
	if err != nil || check == ".." || strings.HasPrefix(check, ".."+string(filepath.Separator)) {
		return "", fmt.Errorf("archive path escapes extraction root: %q", rel)
	}
	return target, nil
}

func checkParents(destination, target string) error {
	rel, err := filepath.Rel(destination, filepath.Dir(target))
	if err != nil {
		return err
	}
	if rel == "." {
		return nil
	}
	current := destination
	for _, component := range strings.Split(rel, string(filepath.Separator)) {
		current = filepath.Join(current, component)
		info, err := os.Lstat(current)
		if os.IsNotExist(err) {
			return nil
		}
		if err != nil {
			return err
		}
		if info.Mode()&os.ModeSymlink != 0 || !info.IsDir() {
			return fmt.Errorf("archive parent %s is not a real directory", current)
		}
	}
	return nil
}

func makeDirectory(target string, mode os.FileMode) error {
	info, err := os.Lstat(target)
	if os.IsNotExist(err) {
		return os.MkdirAll(target, mode|0o700)
	}
	if err != nil {
		return err
	}
	if !info.IsDir() || info.Mode()&os.ModeSymlink != 0 {
		return fmt.Errorf("archive directory %s conflicts with an existing non-directory", target)
	}
	return nil
}

// applyDirectoryModes runs after all entries are written, so that read-only
// directories can still be filled.
func applyDirectoryModes(modes map[string]os.FileMode) error {
	targets := make([]string, 0, len(modes))
	for target := range modes {
		targets = append(targets, target)
	}
	// Children first: a restricted parent would make them unreachable.
	sort.Sort(sort.Reverse(sort.StringSlice(targets)))
	for _, target := range targets {
		info, err := os.Lstat(target)
		if err != nil {
			return err
		}
		// Only remove bits, so the user's umask stays in effect.
		if err := os.Chmod(target, info.Mode().Perm()&modes[target]); err != nil {
			return err
		}
	}
	return nil
}

func writeRegularFile(reader io.Reader, target string, mode os.FileMode) error {
	if mode == 0 {
		mode = 0o644
	}
	if err := os.MkdirAll(filepath.Dir(target), 0o755); err != nil {
		return err
	}
	file, err := os.OpenFile(target, os.O_WRONLY|os.O_CREATE|os.O_EXCL, mode)
	if err != nil {
		return fmt.Errorf("create archive file %s: %w", target, err)
	}
	_, copyErr := io.Copy(file, reader)
	closeErr := file.Close()
	if copyErr != nil {
		return copyErr
	}
	return closeErr
}

func validateSymlink(name, linkname, root string) error {
	if linkname == "" || strings.Contains(linkname, "\\") {
		return fmt.Errorf("unsafe symlink target %q", linkname)
	}
	if path.IsAbs(linkname) {
		return fmt.Errorf("absolute symlink target %q is not allowed", linkname)
	}
	resolved := path.Clean(path.Join(path.Dir(name), linkname))
	if resolved == ".." || strings.HasPrefix(resolved, "../") {
		return fmt.Errorf("symlink %q escapes extraction root", name)
	}
	if root != "" && root != "." {
		if _, err := relativeToRoot(resolved, root); err != nil {
			return fmt.Errorf("symlink %q escapes package root", name)
		}
	}
	return nil
}

// verifySymlinks follows every link on disk. validateSymlink only compares path
// text, so it misses links that escape by passing through other links.
func verifySymlinks(destination string, symlinks []string) error {
	root, err := os.OpenRoot(destination)
	if err != nil {
		return err
	}
	defer root.Close()
	for _, name := range symlinks {
		// Root refuses to leave destination. Dangling links that stay inside are harmless.
		if _, err := root.Stat(filepath.FromSlash(name)); err != nil && !os.IsNotExist(err) {
			return fmt.Errorf("unsafe symlink %q: %w", name, err)
		}
	}
	return nil
}

func createHardlink(destination, name, linkname, root string, target string) error {
	sourceName, err := cleanArchivePath(linkname)
	if err != nil {
		return err
	}
	sourceRel, err := relativeToRoot(sourceName, root)
	if err != nil {
		return err
	}
	source, err := secureJoin(destination, sourceRel)
	if err != nil {
		return err
	}
	info, err := os.Lstat(source)
	if err != nil {
		return fmt.Errorf("hardlink source for %s: %w", name, err)
	}
	if !info.Mode().IsRegular() {
		return fmt.Errorf("hardlink source %s is not a regular file", source)
	}
	if err := checkParents(destination, target); err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(target), 0o755); err != nil {
		return err
	}
	return os.Link(source, target)
}
