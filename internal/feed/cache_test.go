package feed

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

const oldFeedJSON = `{"jdks":[{"vendor":"Oracle","product":"OpenJDK","jdk_version_major":17,"jdk_version":"17.0.1","packages":[]}]}`
const newFeedJSON = `{"jdks":[{"vendor":"Oracle","product":"OpenJDK","jdk_version_major":21,"jdk_version":"21.0.2","packages":[]}]}`

func TestCacheUsesFreshFileWithoutRequest(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "jdks.json")
	writeTestCache(t, path, oldFeedJSON, time.Now())
	var requests atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		requests.Add(1)
		fmt.Fprint(w, newFeedJSON)
	}))
	defer server.Close()
	cache := Cache{URL: server.URL, Path: path, Client: server.Client()}
	result, err := cache.Get(context.Background(), nil)
	if err != nil {
		t.Fatal(err)
	}
	if !result.FromCache || result.Refreshed {
		t.Fatalf("unexpected result: %#v", result)
	}
	if requests.Load() != 0 {
		t.Fatalf("requests = %d, want 0", requests.Load())
	}
	if result.Feed.JDKs[0].Version != "17.0.1" {
		t.Fatalf("version = %q", result.Feed.JDKs[0].Version)
	}
}

func TestCacheRefreshesStaleFileAtomically(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "jdks.json")
	writeTestCache(t, path, oldFeedJSON, time.Now().Add(-25*time.Hour))
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		fmt.Fprint(w, newFeedJSON)
	}))
	defer server.Close()
	cache := Cache{URL: server.URL, Path: path, Client: server.Client()}
	result, err := cache.Get(context.Background(), nil)
	if err != nil {
		t.Fatal(err)
	}
	if !result.Refreshed || result.Feed.JDKs[0].Version != "21.0.2" {
		t.Fatalf("unexpected result: %#v", result)
	}
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if string(data) != newFeedJSON {
		t.Fatalf("cache was not replaced: %s", data)
	}
	matches, err := filepath.Glob(filepath.Join(dir, ".jmanage-feed-*"))
	if err != nil || len(matches) != 0 {
		t.Fatalf("temporary files remain: %v, %v", matches, err)
	}
}

func TestCacheFallsBackToStaleFileWithWarning(t *testing.T) {
	path := filepath.Join(t.TempDir(), "jdks.json")
	writeTestCache(t, path, oldFeedJSON, time.Now().Add(-25*time.Hour))
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Error(w, "unavailable", http.StatusServiceUnavailable)
	}))
	defer server.Close()
	cache := Cache{URL: server.URL, Path: path, Client: server.Client()}
	result, err := cache.Get(context.Background(), nil)
	if err != nil {
		t.Fatal(err)
	}
	if result.Feed.JDKs[0].Version != "17.0.1" || !strings.Contains(result.Warning, "using cached data") {
		t.Fatalf("unexpected fallback: %#v", result)
	}
}

func TestInvalidRefreshPreservesPreviousCache(t *testing.T) {
	path := filepath.Join(t.TempDir(), "jdks.json")
	writeTestCache(t, path, oldFeedJSON, time.Now().Add(-25*time.Hour))
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		fmt.Fprint(w, "not json")
	}))
	defer server.Close()
	cache := Cache{URL: server.URL, Path: path, Client: server.Client()}
	result, err := cache.Get(context.Background(), nil)
	if err != nil {
		t.Fatal(err)
	}
	if result.Warning == "" {
		t.Fatal("expected stale-cache warning")
	}
	data, readErr := os.ReadFile(path)
	if readErr != nil {
		t.Fatal(readErr)
	}
	if string(data) != oldFeedJSON {
		t.Fatalf("invalid response replaced cache: %q", data)
	}
}

func TestInterruptedRefreshPreservesPreviousCache(t *testing.T) {
	path := filepath.Join(t.TempDir(), "jdks.json")
	writeTestCache(t, path, oldFeedJSON, time.Now().Add(-25*time.Hour))
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Length", "1000")
		_, _ = w.Write([]byte("partial"))
	}))
	defer server.Close()
	cache := Cache{URL: server.URL, Path: path, Client: server.Client()}
	result, err := cache.Get(context.Background(), nil)
	if err != nil {
		t.Fatal(err)
	}
	if result.Warning == "" || result.Feed.JDKs[0].Version != "17.0.1" {
		t.Fatalf("unexpected fallback: %#v", result)
	}
	data, readErr := os.ReadFile(path)
	if readErr != nil {
		t.Fatal(readErr)
	}
	if string(data) != oldFeedJSON {
		t.Fatalf("interrupted response replaced cache: %q", data)
	}
}

func TestCacheReturnsErrorWhenNoUsableCacheExists(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		fmt.Fprint(w, "not json")
	}))
	defer server.Close()
	cache := Cache{URL: server.URL, Path: filepath.Join(t.TempDir(), "jdks.json"), Client: server.Client()}
	if _, err := cache.Get(context.Background(), nil); err == nil {
		t.Fatal("expected invalid feed error")
	}
}

func writeTestCache(t *testing.T, path, contents string, modTime time.Time) {
	t.Helper()
	if err := os.WriteFile(path, []byte(contents), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.Chtimes(path, modTime, modTime); err != nil {
		t.Fatal(err)
	}
}
