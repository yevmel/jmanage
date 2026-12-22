package install

import (
	"archive/zip"
	"context"
	"fmt"
	"os"
)

// extractZip extracts regular files and directories from a ZIP archive. ZIP
// symlinks and other special entries are rejected rather than being followed or
// created with platform-dependent privilege requirements.
func extractZip(ctx context.Context, archivePath, destination, rootPrefix string) error {
	root, err := cleanArchivePath(rootPrefix)
	if err != nil {
		return err
	}
	reader, err := zip.OpenReader(archivePath)
	if err != nil {
		return fmt.Errorf("open zip archive: %w", err)
	}
	defer reader.Close()

	directoryModes := make(map[string]os.FileMode)
	for _, entry := range reader.File {
		if err := ctx.Err(); err != nil {
			return err
		}
		name, err := cleanArchivePath(entry.Name)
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

		mode := entry.Mode().Perm()
		if entry.FileInfo().IsDir() {
			if mode == 0 {
				mode = 0o755
			}
			if err := makeDirectory(target, mode); err != nil {
				return err
			}
			directoryModes[target] = mode
			continue
		}
		if !entry.Mode().IsRegular() {
			return fmt.Errorf("unsupported zip entry type for %s", entry.Name)
		}
		if mode == 0 {
			mode = 0o644
		}
		source, err := entry.Open()
		if err != nil {
			return fmt.Errorf("open zip entry %s: %w", entry.Name, err)
		}
		writeErr := writeRegularFile(source, target, mode)
		closeErr := source.Close()
		if writeErr != nil {
			return writeErr
		}
		if closeErr != nil {
			return closeErr
		}
	}
	return applyDirectoryModes(directoryModes)
}
