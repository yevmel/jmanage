package app

import (
	"bytes"
	"strings"
	"testing"

	"jmanage/internal/feed"
	"jmanage/internal/ui"
)

func TestMakeOfferListUsesFeedMajorAndPreservesPlainColumns(t *testing.T) {
	offers := []feed.Offer{
		{
			JDK:     feed.JDK{Vendor: "Eclipse", Product: "Temurin", VersionMajor: 27, Version: "not-a-version", SuggestedSDKName: ""},
			Package: feed.Package{Version: "27.0.1.1", InstallFolderName: "temurin-27-folder"},
		},
		{
			JDK:     feed.JDK{Vendor: "Amazon", Product: "Corretto", VersionMajor: 26, Version: "26.0.2.1", SuggestedSDKName: "corretto-26"},
			Package: feed.Package{Version: "26.0.2.1", InstallFolderName: "corretto-26-folder"},
		},
	}
	items, options := makeOfferList(offers)
	if !options.Grouped {
		t.Fatal("available list is not grouped")
	}
	if items[0].GroupLabel != "JDK 27" {
		t.Fatalf("group label = %q, want feed major JDK 27", items[0].GroupLabel)
	}
	wantGroupColumns := []string{"Eclipse Temurin", "27.0.1.1", "temurin-27-folder"}
	for index, want := range wantGroupColumns {
		if items[0].GroupColumns[index] != want {
			t.Errorf("group column %d = %q, want %q", index, items[0].GroupColumns[index], want)
		}
	}
	wantPlainColumns := []string{"27.0.1.1", "Eclipse", "Temurin", ""}
	for index, want := range wantPlainColumns {
		if items[0].Columns[index] != want {
			t.Errorf("plain column %d = %q, want %q", index, items[0].Columns[index], want)
		}
	}
	var output bytes.Buffer
	if err := ui.WriteList(&output, items, options); err != nil {
		t.Fatal(err)
	}
	plain := output.String()
	for _, expected := range []string{"VERSION", "VENDOR", "PRODUCT", "NAME", "Eclipse", "Temurin", "corretto-26"} {
		if !strings.Contains(plain, expected) {
			t.Errorf("plain output missing %q: %q", expected, plain)
		}
	}
	if strings.Contains(plain, "JDK 27") || strings.Contains(plain, "─") {
		t.Fatalf("plain output contains interactive grouping: %q", plain)
	}
}
