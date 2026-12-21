package feed

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"time"

	"jmanage/internal/progress"
)

const (
	defaultMaxAge = 24 * time.Hour
	maxFeedSize   = 32 << 20
)

// Cache stores and refreshes a local JetBrains feed copy.
type Cache struct {
	URL    string
	Path   string
	Client *http.Client
	MaxAge time.Duration
	Now    func() time.Time
}

// Result describes the feed source and any non-fatal warning.
type Result struct {
	Feed      *Feed
	FromCache bool
	Refreshed bool
	Warning   string
}

// Get returns a fresh cached feed or refreshes it. A usable stale cache is
// returned with a warning when refreshing fails.
func (c *Cache) Get(ctx context.Context, reporter progress.Reporter) (Result, error) {
	if c.Path == "" {
		return Result{}, fmt.Errorf("feed cache path must not be empty")
	}
	maxAge := c.MaxAge
	if maxAge == 0 {
		maxAge = defaultMaxAge
	}
	now := time.Now
	if c.Now != nil {
		now = c.Now
	}

	cached, cacheErr := readCachedFeed(c.Path)
	if cacheErr == nil && now().Sub(cached.modTime) < maxAge {
		return Result{Feed: cached.feed, FromCache: true}, nil
	}

	fresh, err := c.download(ctx, reporter)
	if err == nil {
		return Result{Feed: fresh, Refreshed: true}, nil
	}
	if cacheErr == nil {
		warning := fmt.Sprintf("could not refresh JDK feed: %v; using cached data from %s", err, cached.modTime.Format(time.RFC3339))
		return Result{Feed: cached.feed, FromCache: true, Warning: warning}, nil
	}
	if cacheErr != nil && !os.IsNotExist(cacheErr) {
		return Result{}, fmt.Errorf("refresh JDK feed: %v (cached data is unusable: %v)", err, cacheErr)
	}
	return Result{}, fmt.Errorf("refresh JDK feed: %w", err)
}

type cachedFeed struct {
	feed    *Feed
	modTime time.Time
}

func readCachedFeed(path string) (cachedFeed, error) {
	info, err := os.Stat(path)
	if err != nil {
		return cachedFeed{}, err
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return cachedFeed{}, err
	}
	feed, err := parseFeed(data)
	if err != nil {
		return cachedFeed{}, fmt.Errorf("parse %s: %w", path, err)
	}
	return cachedFeed{feed: feed, modTime: info.ModTime()}, nil
}

func (c *Cache) download(ctx context.Context, reporter progress.Reporter) (*Feed, error) {
	url := c.URL
	if url == "" {
		url = DefaultURL
	}
	client := c.Client
	if client == nil {
		client = &http.Client{Timeout: 30 * time.Second}
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Accept", "application/json")
	resp, err := client.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("GET %s: %s", url, resp.Status)
	}
	if resp.ContentLength > maxFeedSize {
		return nil, fmt.Errorf("feed exceeds %d bytes", maxFeedSize)
	}

	progress.Send(reporter, progress.Snapshot{Phase: "Downloading feed", Total: resp.ContentLength})
	reader := &reportingReader{
		reader:   io.LimitReader(resp.Body, maxFeedSize+1),
		reporter: reporter,
		total:    resp.ContentLength,
		phase:    "Downloading feed",
	}
	data, err := io.ReadAll(reader)
	if err != nil {
		return nil, err
	}
	if len(data) > maxFeedSize {
		return nil, fmt.Errorf("feed exceeds %d bytes", maxFeedSize)
	}
	feed, err := parseFeed(data)
	if err != nil {
		return nil, err
	}
	if err := atomicWrite(c.Path, data, 0o644); err != nil {
		return nil, err
	}
	return feed, nil
}

func parseFeed(data []byte) (*Feed, error) {
	var feed Feed
	if err := json.Unmarshal(data, &feed); err != nil {
		return nil, fmt.Errorf("invalid JetBrains feed JSON: %w", err)
	}
	if feed.JDKs == nil {
		return nil, fmt.Errorf("invalid JetBrains feed: missing jdks array")
	}
	return &feed, nil
}

func atomicWrite(path string, data []byte, mode os.FileMode) error {
	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	tmp, err := os.CreateTemp(dir, ".jmanage-feed-*")
	if err != nil {
		return err
	}
	tmpName := tmp.Name()
	defer os.Remove(tmpName)
	if _, err := tmp.Write(data); err != nil {
		tmp.Close()
		return err
	}
	if err := tmp.Sync(); err != nil {
		tmp.Close()
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	if err := os.Chmod(tmpName, mode); err != nil {
		return err
	}
	return os.Rename(tmpName, path)
}

type reportingReader struct {
	reader   io.Reader
	reporter progress.Reporter
	current  int64
	total    int64
	phase    string
}

func (r *reportingReader) Read(buffer []byte) (int, error) {
	n, err := r.reader.Read(buffer)
	r.current += int64(n)
	progress.Send(r.reporter, progress.Snapshot{Phase: r.phase, Current: r.current, Total: r.total})
	return n, err
}
