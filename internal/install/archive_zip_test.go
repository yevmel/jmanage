package install

import (
	"archive/zip"
	"bytes"
	"context"
	"os"
	"path/filepath"
	"testing"
)

type zipTestEntry struct {
	name string
	body string
	mode os.FileMode
}

func TestExtractZipInstallsWindowsJavaHome(t *testing.T) {
	archive := buildZip(t, []zipTestEntry{
		{name: "jdk-21/bin/java.exe", body: "java", mode: 0o755},
		{name: "jdk-21/release", body: "JAVA_VERSION=\"21\"", mode: 0o644},
	})
	archivePath := filepath.Join(t.TempDir(), "jdk.zip")
	if err := os.WriteFile(archivePath, archive, 0o644); err != nil {
		t.Fatal(err)
	}
	destination := t.TempDir()
	if err := extractZip(context.Background(), archivePath, destination, "jdk-21"); err != nil {
		t.Fatal(err)
	}
	if err := validateJavaHomeForOS(destination, "windows"); err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(filepath.Join(destination, "bin", "java.exe"))
	if err != nil || string(data) != "java" {
		t.Fatalf("java.exe = %q, %v", data, err)
	}
}

func TestExtractZipRejectsTraversalAndSpecialEntries(t *testing.T) {
	t.Run("traversal", func(t *testing.T) {
		archivePath := filepath.Join(t.TempDir(), "bad.zip")
		if err := os.WriteFile(archivePath, buildZip(t, []zipTestEntry{{name: "../escape", body: "bad", mode: 0o644}}), 0o644); err != nil {
			t.Fatal(err)
		}
		if err := extractZip(context.Background(), archivePath, t.TempDir(), "jdk"); err == nil {
			t.Fatal("expected traversal error")
		}
	})
	t.Run("volume path", func(t *testing.T) {
		archivePath := filepath.Join(t.TempDir(), "volume.zip")
		if err := os.WriteFile(archivePath, buildZip(t, []zipTestEntry{{name: "C:/escape", body: "bad", mode: 0o644}}), 0o644); err != nil {
			t.Fatal(err)
		}
		if err := extractZip(context.Background(), archivePath, t.TempDir(), ""); err == nil {
			t.Fatal("expected volume-path error")
		}
	})
	t.Run("symlink", func(t *testing.T) {
		archivePath := filepath.Join(t.TempDir(), "link.zip")
		if err := os.WriteFile(archivePath, buildZip(t, []zipTestEntry{{name: "jdk/link", body: "target", mode: os.ModeSymlink | 0o777}}), 0o644); err != nil {
			t.Fatal(err)
		}
		if err := extractZip(context.Background(), archivePath, t.TempDir(), "jdk"); err == nil {
			t.Fatal("expected special-entry error")
		}
	})
}

func buildZip(t *testing.T, entries []zipTestEntry) []byte {
	t.Helper()
	var buffer bytes.Buffer
	writer := zip.NewWriter(&buffer)
	for _, entry := range entries {
		header := &zip.FileHeader{Name: entry.name, Method: zip.Deflate}
		header.SetMode(entry.mode)
		file, err := writer.CreateHeader(header)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := file.Write([]byte(entry.body)); err != nil {
			t.Fatal(err)
		}
	}
	if err := writer.Close(); err != nil {
		t.Fatal(err)
	}
	return buffer.Bytes()
}
