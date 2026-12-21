// Package progress defines transport-independent progress reporting.
package progress

// Snapshot describes one unit of work. Total is zero when unknown.
type Snapshot struct {
	Phase   string
	Current int64
	Total   int64
}

// Reporter receives progress updates.
type Reporter interface {
	Report(Snapshot)
}

// ReporterFunc adapts a function to Reporter.
type ReporterFunc func(Snapshot)

// Report calls f with the latest snapshot.
func (f ReporterFunc) Report(snapshot Snapshot) {
	if f != nil {
		f(snapshot)
	}
}

// Send reports a snapshot when reporter is non-nil.
func Send(reporter Reporter, snapshot Snapshot) {
	if reporter != nil {
		reporter.Report(snapshot)
	}
}
