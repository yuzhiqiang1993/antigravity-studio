// Package nodecheck compares local proxy routes without accessing accounts or changing the active route.
package nodecheck

// Source is kept on the Go side. Only a label and an opaque handle cross IPC.
type Source struct {
	Path, Label, Client string
}

// Node contains credentials and must never be logged, persisted or returned over IPC.
type Node struct {
	Provider, Name, Protocol, Transport string
	Proxy                               map[string]any
	Endpoint                            string
	dial                                dialFunc
}

type Stats struct {
	Success                      int
	WorstMS, MeanMS, BytesPerSec int64
	Transfers                    int
}
