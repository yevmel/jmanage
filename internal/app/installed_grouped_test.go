package app

import (
	"bytes"
	"strings"
	"testing"

	"jmanage/internal/ui"
	"jmanage/internal/versions"
)

func TestMakeInstalledListGroupsByMajorAndPreservesPlainOutput(t *testing.T) {
	cfg := configureTestDirs(t)
	newer := saveTestJDK(t, cfg, "openjdk-21.0.2.jdk", "21.0.2", 21)
	older := saveTestJDK(t, cfg, "custom-17.jdk", "17.0.1", 17)
	older.Vendor = "Eclipse"
	older.Product = "Temurin"
	older.SuggestedName = ""
	store := &versions.Store{InstallDir: cfg.InstallDir, MetadataDir: cfg.MetadataDir(), CurrentPath: cfg.CurrentPath()}
	if err := store.Save(older); err != nil {
		t.Fatal(err)
	}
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
	if !options.Grouped {
		t.Fatal("installed list is not grouped")
	}
	if items[0].GroupLabel != "JDK 21" || items[1].GroupLabel != "JDK 17" {
		t.Fatalf("group labels = %q, %q", items[0].GroupLabel, items[1].GroupLabel)
	}
	wantGroupColumns := []string{"Eclipse Temurin", "17.0.1", "custom-17.jdk"}
	for index, want := range wantGroupColumns {
		if items[1].GroupColumns[index] != want {
			t.Errorf("group column %d = %q, want %q", index, items[1].GroupColumns[index], want)
		}
	}
	if items[1].Columns[0] != "" || items[1].Columns[1] != "custom-17.jdk" || items[1].Columns[2] != "17.0.1" || items[1].Columns[3] != "Eclipse" || items[1].Columns[4] != "Temurin" {
		t.Fatalf("plain columns changed: %#v", items[1].Columns)
	}
	if !items[0].Highlight || items[1].Highlight {
		t.Fatalf("highlight flags = %v, %v", items[0].Highlight, items[1].Highlight)
	}
	var output bytes.Buffer
	if err := ui.WriteList(&output, items, options); err != nil {
		t.Fatal(err)
	}
	plain := output.String()
	for _, expected := range []string{"CURRENT", "NAME", "VERSION", "VENDOR", "PRODUCT", "JAVA_HOME", "custom-17.jdk", "openjdk-21.0.2.jdk"} {
		if !strings.Contains(plain, expected) {
			t.Errorf("plain output missing %q: %q", expected, plain)
		}
	}
	if strings.Contains(plain, "JDK 21") || strings.Contains(plain, "─") {
		t.Fatalf("plain output contains interactive grouping: %q", plain)
	}
}
