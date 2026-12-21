package app

import (
	"bytes"
	"context"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"jmanage/internal/ui"
	"jmanage/internal/versions"
)

func TestInstalledListsInstallationsAndCurrentSelection(t *testing.T) {
	cfg := configureTestDirs(t)
	older := saveTestJDK(t, cfg, "openjdk-17.0.1.jdk", "17.0.1", 17)
	newer := saveTestJDK(t, cfg, "openjdk-21.0.2.jdk", "21.0.2", 21)
	store := &versions.Store{InstallDir: cfg.InstallDir, MetadataDir: cfg.MetadataDir(), CurrentPath: cfg.CurrentPath()}
	if err := store.SetCurrent(newer.Name); err != nil {
		t.Fatal(err)
	}
	var stdout, stderr bytes.Buffer
	code := Run(context.Background(), []string{"installed"}, strings.NewReader(""), &stdout, &stderr)
	if code != 0 {
		t.Fatalf("exit = %d, stderr = %q", code, stderr.String())
	}
	output := stdout.String()
	if !strings.Contains(output, "*") || !strings.Contains(output, newer.Name) || !strings.Contains(output, older.Name) {
		t.Fatalf("output = %q", output)
	}
	if strings.Index(output, newer.Name) > strings.Index(output, older.Name) {
		t.Fatalf("versions are not sorted newest first: %q", output)
	}
}

func TestInstalledEmptyAndMalformedState(t *testing.T) {
	cfg := configureTestDirs(t)
	var stdout, stderr bytes.Buffer
	if code := Run(context.Background(), []string{"installed"}, strings.NewReader(""), &stdout, &stderr); code != 0 {
		t.Fatalf("empty versions exit = %d, stderr = %q", code, stderr.String())
	}
	if !strings.Contains(stdout.String(), "No JDKs installed") {
		t.Fatalf("output = %q", stdout.String())
	}
	if err := os.MkdirAll(cfg.MetadataDir(), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(cfg.MetadataDir(), "broken.json"), []byte("bad"), 0o644); err != nil {
		t.Fatal(err)
	}
	stdout.Reset()
	stderr.Reset()
	if code := Run(context.Background(), []string{"installed"}, strings.NewReader(""), &stdout, &stderr); code != 1 {
		t.Fatalf("malformed versions exit = %d", code)
	}
	if !strings.Contains(stderr.String(), "broken") {
		t.Fatalf("stderr = %q", stderr.String())
	}
}

func TestMakeInstalledListHighlightsCurrentJDK(t *testing.T) {
	cfg := configureTestDirs(t)
	saveTestJDK(t, cfg, "openjdk-17.0.1.jdk", "17.0.1", 17)
	newer := saveTestJDK(t, cfg, "openjdk-21.0.2.jdk", "21.0.2", 21)
	store := &versions.Store{InstallDir: cfg.InstallDir, MetadataDir: cfg.MetadataDir(), CurrentPath: cfg.CurrentPath()}
	if err := store.SetCurrent(newer.Name); err != nil {
		t.Fatal(err)
	}
	installed, err := store.List()
	if err != nil {
		t.Fatal(err)
	}
	items, options, err := makeInstalledList(store, installed, newer.Name)
	if err != nil {
		t.Fatal(err)
	}
	if !items[0].Highlight || items[1].Highlight {
		t.Fatalf("highlight flags = %v, %v", items[0].Highlight, items[1].Highlight)
	}
	if items[0].Columns[0] != "*" || items[1].Columns[0] != "" {
		t.Fatalf("current columns = %q, %q", items[0].Columns[0], items[1].Columns[0])
	}
	if strings.HasPrefix(items[0].Label, "*") {
		t.Fatalf("label duplicates the renderer's current marker: %q", items[0].Label)
	}
	if !options.EnterEnabled || !options.DeleteEnabled {
		t.Fatalf("options = %#v", options)
	}
}

func TestPresentInstalledEnterSetsCurrentJDK(t *testing.T) {
	cfg := configureTestDirs(t)
	older := saveTestJDK(t, cfg, "openjdk-17.0.1.jdk", "17.0.1", 17)
	newer := saveTestJDK(t, cfg, "openjdk-21.0.2.jdk", "21.0.2", 21)
	store := &versions.Store{InstallDir: cfg.InstallDir, MetadataDir: cfg.MetadataDir(), CurrentPath: cfg.CurrentPath()}
	if err := store.SetCurrent(newer.Name); err != nil {
		t.Fatal(err)
	}
	installed, err := store.List()
	if err != nil {
		t.Fatal(err)
	}
	items, options, err := makeInstalledList(store, installed, newer.Name)
	if err != nil {
		t.Fatal(err)
	}
	var stdout, stderr bytes.Buffer
	a := App{Stdin: strings.NewReader(""), Stdout: &stdout, Stderr: &stderr}
	runner := func(ctx context.Context, input io.Reader, output io.Writer, gotItems []ui.ListItem, gotOptions ui.ListOptions) (ui.ListSelection, bool, error) {
		if !gotOptions.EnterEnabled {
			t.Error("Enter is not enabled")
		}
		return ui.ListSelection{Item: gotItems[1], Action: "enter"}, true, nil
	}
	if err := a.presentInstalled(context.Background(), cfg, store, items, options, true, runner); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(stdout.String(), "Current JDK set to "+older.Name) {
		t.Fatalf("stdout = %q", stdout.String())
	}
	current, err := store.Current()
	if err != nil || current.Name != older.Name {
		t.Fatalf("current = %#v, %v", current, err)
	}
	for _, tool := range []string{"java", "javac"} {
		if _, err := os.Lstat(filepath.Join(cfg.ShimsDir, tool)); err != nil {
			t.Fatalf("shim %s was not refreshed: %v", tool, err)
		}
	}
}

func TestPresentInstalledDeleteUninstallsSelectedJDK(t *testing.T) {
	cfg := configureTestDirs(t)
	metadata := saveTestJDK(t, cfg, "openjdk-21.0.2.jdk", "21.0.2", 21)
	store := &versions.Store{InstallDir: cfg.InstallDir, MetadataDir: cfg.MetadataDir(), CurrentPath: cfg.CurrentPath()}
	if err := store.SetCurrent(metadata.Name); err != nil {
		t.Fatal(err)
	}
	installed, err := store.List()
	if err != nil {
		t.Fatal(err)
	}
	items, options, err := makeInstalledList(store, installed, metadata.Name)
	if err != nil {
		t.Fatal(err)
	}
	var stdout, stderr bytes.Buffer
	a := App{Stdin: strings.NewReader(""), Stdout: &stdout, Stderr: &stderr}
	runner := func(ctx context.Context, input io.Reader, output io.Writer, gotItems []ui.ListItem, gotOptions ui.ListOptions) (ui.ListSelection, bool, error) {
		if !gotOptions.DeleteEnabled {
			t.Error("Del is not enabled")
		}
		return ui.ListSelection{Item: gotItems[0], Action: "delete"}, true, nil
	}
	if err := a.presentInstalled(context.Background(), cfg, store, items, options, true, runner); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(stdout.String(), "Uninstalled "+metadata.Name) {
		t.Fatalf("stdout = %q", stdout.String())
	}
	if _, err := os.Stat(filepath.Join(cfg.InstallDir, metadata.Name)); !os.IsNotExist(err) {
		t.Fatalf("installation remains: %v", err)
	}
	if _, err := os.Stat(cfg.CurrentPath()); !os.IsNotExist(err) {
		t.Fatalf("current file remains: %v", err)
	}
}

func TestPresentInstalledExitWithoutSelectionKeepsJDK(t *testing.T) {
	cfg := configureTestDirs(t)
	metadata := saveTestJDK(t, cfg, "openjdk-21.0.2.jdk", "21.0.2", 21)
	store := &versions.Store{InstallDir: cfg.InstallDir, MetadataDir: cfg.MetadataDir(), CurrentPath: cfg.CurrentPath()}
	installed, err := store.List()
	if err != nil {
		t.Fatal(err)
	}
	items, options, err := makeInstalledList(store, installed, "")
	if err != nil {
		t.Fatal(err)
	}
	var stdout, stderr bytes.Buffer
	a := App{Stdin: strings.NewReader(""), Stdout: &stdout, Stderr: &stderr}
	runner := func(context.Context, io.Reader, io.Writer, []ui.ListItem, ui.ListOptions) (ui.ListSelection, bool, error) {
		return ui.ListSelection{}, false, nil
	}
	if err := a.presentInstalled(context.Background(), cfg, store, items, options, true, runner); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(cfg.InstallDir, metadata.Name)); err != nil {
		t.Fatalf("installation was removed: %v", err)
	}
}
