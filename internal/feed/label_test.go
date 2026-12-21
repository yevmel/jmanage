package feed

import "testing"

func TestOfferLabelIsVendorFirstAndFallsBackToInstallFolder(t *testing.T) {
	offer := Offer{
		JDK:     JDK{Vendor: "Eclipse", Product: "Temurin", Version: "27.0.1.1"},
		Package: Package{Version: "27.0.1.1", InstallFolderName: "temurin-27-folder"},
	}
	want := "Eclipse Temurin  27.0.1.1  temurin-27-folder"
	if got := offer.Label(); got != want {
		t.Fatalf("Label() = %q, want %q", got, want)
	}
}
