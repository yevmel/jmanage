package app

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"

	"jmanage/internal/config"
	"jmanage/internal/feed"
	"jmanage/internal/ui"
)

func TestAvailableCommandUsesCacheAndPlainOutput(t *testing.T) {
	platform, err := feed.CurrentPlatform()
	if err != nil {
		t.Fatal(err)
	}
	feedResponse := feed.Feed{JDKs: []feed.JDK{{
		Vendor: "Oracle", Product: "OpenJDK", VersionMajor: 21, Version: "21.0.2", SuggestedSDKName: "openjdk-21",
		Packages: []feed.Package{{OS: platform.OS, Arch: platform.Arch, Version: "21.0.2", URL: "https://example.test/jdk.tar.gz", InstallFolderName: "openjdk-21.0.2"}},
	}}}
	var requests atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		requests.Add(1)
		_ = json.NewEncoder(w).Encode(feedResponse)
	}))
	defer server.Close()
	stateDir := t.TempDir()
	t.Setenv(config.StateDirEnv, stateDir)
	t.Setenv(config.FeedURLEnv, server.URL)
	t.Setenv(config.InstallDirEnv, t.TempDir())

	for iteration := 0; iteration < 2; iteration++ {
		var stdout, stderr bytes.Buffer
		code := Run(context.Background(), []string{"available"}, strings.NewReader(""), &stdout, &stderr)
		if code != 0 {
			t.Fatalf("run %d exit = %d, stderr = %q", iteration, code, stderr.String())
		}
		if !strings.Contains(stdout.String(), "21.0.2") {
			t.Fatalf("stdout = %q", stdout.String())
		}
		if strings.Contains(stdout.String(), "\x1b") {
			t.Fatalf("stdout contains escapes: %q", stdout.String())
		}
	}
	if requests.Load() != 1 {
		t.Fatalf("feed requests = %d, want 1", requests.Load())
	}
	if _, err := os.Stat(filepath.Join(stateDir, "jdks.json")); err != nil {
		t.Fatalf("cache file: %v", err)
	}
}

func TestPresentOffersEnterInstallsSelectedOffer(t *testing.T) {
	fixture := newWorkflowFixture(t, "")
	items, options := makeOfferList([]feed.Offer{fixture.offer})
	var stdout, stderr bytes.Buffer
	a := App{Stdin: strings.NewReader(""), Stdout: &stdout, Stderr: &stderr}
	runner := func(ctx context.Context, input io.Reader, output io.Writer, gotItems []ui.ListItem, gotOptions ui.ListOptions) (ui.ListSelection, bool, error) {
		if !gotOptions.EnterEnabled {
			t.Error("Enter is not enabled")
		}
		return ui.ListSelection{Item: gotItems[0], Action: "enter"}, true, nil
	}
	if err := a.presentOffers(context.Background(), fixture.cfg, "", items, options, true, runner); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(stdout.String(), "Installed "+fixture.expectedName) {
		t.Fatalf("stdout = %q", stdout.String())
	}
	javaPath := filepath.Join(fixture.cfg.InstallDir, fixture.expectedName, "Contents", "Home", "bin", "java")
	if _, err := os.Stat(javaPath); err != nil {
		t.Fatalf("installed java: %v", err)
	}
	for _, tool := range []string{"java", "javac"} {
		info, err := os.Lstat(filepath.Join(fixture.cfg.ShimsDir, tool))
		if err != nil || info.Mode()&os.ModeSymlink == 0 {
			t.Fatalf("shim %s: info = %v, err = %v", tool, info, err)
		}
	}
}

func TestPresentOffersExitWithoutSelectionDoesNotInstall(t *testing.T) {
	fixture := newWorkflowFixture(t, "")
	items, options := makeOfferList([]feed.Offer{fixture.offer})
	var stdout, stderr bytes.Buffer
	a := App{Stdin: strings.NewReader(""), Stdout: &stdout, Stderr: &stderr}
	runner := func(context.Context, io.Reader, io.Writer, []ui.ListItem, ui.ListOptions) (ui.ListSelection, bool, error) {
		return ui.ListSelection{}, false, nil
	}
	if err := a.presentOffers(context.Background(), fixture.cfg, "", items, options, true, runner); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(fixture.cfg.InstallDir, fixture.expectedName)); !os.IsNotExist(err) {
		t.Fatalf("installation exists after cancelled selection: %v", err)
	}
}
