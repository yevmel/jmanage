package install

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"context"
	"os"
	"path/filepath"
	"runtime"
	"testing"

	"jmanage/internal/versions"
)

type testTarEntry struct {
	name     string
	body     string
	linkname string
	typeflag byte
	mode     int64
}

func TestExtractTarGzPreservesExecutableAndSafeSymlink(t *testing.T) {
	requireArchiveSymlinks(t)
	archive := buildTarGz(t, []testTarEntry{
		{name: "jdk-21.jdk/Contents/Home/bin/java", body: "#!/bin/sh\n", typeflag: tar.TypeReg, mode: 0o755},
		{name: "jdk-21.jdk/Contents/Home/lib/libjli.dylib", body: "dylib", typeflag: tar.TypeReg, mode: 0o644},
		{name: "jdk-21.jdk/Contents/MacOS/libjli.dylib", linkname: "../Home/lib/libjli.dylib", typeflag: tar.TypeSymlink, mode: 0o777},
	})
	archivePath := filepath.Join(t.TempDir(), "jdk.tar.gz")
	if err := os.WriteFile(archivePath, archive, 0o644); err != nil {
		t.Fatal(err)
	}
	destination := filepath.Join(t.TempDir(), "staging")
	if err := os.Mkdir(destination, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := extractTarGz(context.Background(), archivePath, destination, "./jdk-21.jdk"); err != nil {
		t.Fatal(err)
	}
	java := filepath.Join(destination, "Contents", "Home", "bin", "java")
	info, err := os.Stat(java)
	if err != nil {
		t.Fatal(err)
	}
	if info.Mode().Perm()&0o111 == 0 {
		t.Fatalf("java mode = %o", info.Mode().Perm())
	}
	if err := validateJavaHome(filepath.Join(destination, "Contents", "Home")); err != nil {
		t.Fatal(err)
	}
	link := filepath.Join(destination, "Contents", "MacOS", "libjli.dylib")
	if _, err := os.Stat(link); err != nil {
		t.Fatalf("safe symlink was not preserved: %v", err)
	}
}

func TestExtractTarGzRejectsTraversal(t *testing.T) {
	archive := buildTarGz(t, []testTarEntry{{name: "../escape", body: "bad", typeflag: tar.TypeReg, mode: 0o644}})
	archivePath := filepath.Join(t.TempDir(), "jdk.tar.gz")
	if err := os.WriteFile(archivePath, archive, 0o644); err != nil {
		t.Fatal(err)
	}
	destination := t.TempDir()
	if err := extractTarGz(context.Background(), archivePath, destination, "jdk-21.jdk"); err == nil {
		t.Fatal("expected traversal error")
	}
}

func TestExtractTarGzRejectsEscapingSymlink(t *testing.T) {
	archive := buildTarGz(t, []testTarEntry{{name: "jdk-21.jdk/Contents/Home/link", linkname: "../../../../outside", typeflag: tar.TypeSymlink}})
	archivePath := filepath.Join(t.TempDir(), "jdk.tar.gz")
	if err := os.WriteFile(archivePath, archive, 0o644); err != nil {
		t.Fatal(err)
	}
	if err := extractTarGz(context.Background(), archivePath, t.TempDir(), "jdk-21.jdk"); err == nil {
		t.Fatal("expected escaping symlink error")
	}
}

func TestExtractTarGzVerifiesChainedSymlinks(t *testing.T) {
	requireArchiveSymlinks(t)
	directory := testTarEntry{name: "jdk/a/b", typeflag: tar.TypeDir, mode: 0o755}
	toRoot := testTarEntry{name: "jdk/a/b/up", linkname: "../..", typeflag: tar.TypeSymlink}
	inside := testTarEntry{name: "jdk/file", body: "inside", typeflag: tar.TypeReg, mode: 0o644}
	link := func(target string) testTarEntry {
		return testTarEntry{name: "jdk/link", linkname: target, typeflag: tar.TypeSymlink}
	}
	for _, test := range []struct {
		name    string
		entries []testTarEntry
		wantErr bool
	}{
		{"escape to existing file", []testTarEntry{directory, toRoot, link("a/b/up/../secret")}, true},
		{"escape to missing file", []testTarEntry{directory, toRoot, link("a/b/up/../missing")}, true},
		{"escaping link listed first", []testTarEntry{link("a/b/up/../secret"), directory, toRoot}, true},
		{"chain staying inside", []testTarEntry{directory, toRoot, inside, link("a/b/up/file")}, false},
		{"dangling inside", []testTarEntry{link("missing")}, false},
	} {
		t.Run(test.name, func(t *testing.T) {
			parent := t.TempDir()
			if err := os.WriteFile(filepath.Join(parent, "secret"), []byte("outside"), 0o600); err != nil {
				t.Fatal(err)
			}
			destination := filepath.Join(parent, "staging")
			if err := os.Mkdir(destination, 0o755); err != nil {
				t.Fatal(err)
			}
			archivePath := filepath.Join(parent, "jdk.tar.gz")
			if err := os.WriteFile(archivePath, buildTarGz(t, test.entries), 0o644); err != nil {
				t.Fatal(err)
			}
			err := extractTarGz(context.Background(), archivePath, destination, "jdk")
			if (err != nil) != test.wantErr {
				t.Fatalf("error = %v, want error: %v", err, test.wantErr)
			}
		})
	}
}

func TestExtractTarGzRejectsSymlinkParent(t *testing.T) {
	requireArchiveSymlinks(t)
	archive := buildTarGz(t, []testTarEntry{
		{name: "jdk-21.jdk/actual", body: "", typeflag: tar.TypeDir, mode: 0o755},
		{name: "jdk-21.jdk/link", linkname: "actual", typeflag: tar.TypeSymlink},
		{name: "jdk-21.jdk/link/escape", body: "bad", typeflag: tar.TypeReg, mode: 0o644},
	})
	archivePath := filepath.Join(t.TempDir(), "jdk.tar.gz")
	if err := os.WriteFile(archivePath, archive, 0o644); err != nil {
		t.Fatal(err)
	}
	if err := extractTarGz(context.Background(), archivePath, t.TempDir(), "jdk-21.jdk"); err == nil {
		t.Fatal("expected symlink-parent error")
	}
}

func buildTarGz(t *testing.T, entries []testTarEntry) []byte {
	t.Helper()
	var buffer bytes.Buffer
	gzipWriter := gzip.NewWriter(&buffer)
	tarWriter := tar.NewWriter(gzipWriter)
	for _, entry := range entries {
		mode := entry.mode
		if mode == 0 {
			mode = 0o644
		}
		header := &tar.Header{Name: entry.name, Typeflag: entry.typeflag, Mode: mode, Linkname: entry.linkname}
		if entry.typeflag == tar.TypeReg || entry.typeflag == tar.TypeRegA {
			header.Size = int64(len(entry.body))
		}
		if err := tarWriter.WriteHeader(header); err != nil {
			t.Fatal(err)
		}
		if header.Size > 0 {
			if _, err := tarWriter.Write([]byte(entry.body)); err != nil {
				t.Fatal(err)
			}
		}
	}
	if err := tarWriter.Close(); err != nil {
		t.Fatal(err)
	}
	if err := gzipWriter.Close(); err != nil {
		t.Fatal(err)
	}
	return buffer.Bytes()
}

func TestExtractTarGzFillsReadOnlyDirectories(t *testing.T) {
	archive := buildTarGz(t, []testTarEntry{
		{name: "jdk/legal", typeflag: tar.TypeDir, mode: 0o555},
		{name: "jdk/legal/java.base", typeflag: tar.TypeDir, mode: 0o555},
		{name: "jdk/legal/java.base/LICENSE", body: "text", typeflag: tar.TypeReg, mode: 0o444},
	})
	archivePath := filepath.Join(t.TempDir(), "jdk.tar.gz")
	if err := os.WriteFile(archivePath, archive, 0o644); err != nil {
		t.Fatal(err)
	}
	destination := filepath.Join(t.TempDir(), "staging")
	if err := os.Mkdir(destination, 0o755); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = versions.RemoveTree(destination) })
	if err := extractTarGz(context.Background(), archivePath, destination, "jdk"); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"legal", "legal/java.base"} {
		info, err := os.Stat(filepath.Join(destination, name))
		if err != nil {
			t.Fatal(err)
		}
		if info.Mode().Perm()&0o222 != 0 {
			t.Errorf("%s mode = %o, want read-only", name, info.Mode().Perm())
		}
	}
	if err := versions.RemoveTree(destination); err != nil {
		t.Fatalf("read-only tree cannot be removed: %v", err)
	}
	if _, err := os.Stat(destination); !os.IsNotExist(err) {
		t.Fatalf("tree remains: %v", err)
	}
}

func requireArchiveSymlinks(t *testing.T) {
	t.Helper()
	if runtime.GOOS == "windows" {
		t.Skip("symlink creation requires additional Windows privileges")
	}
}
