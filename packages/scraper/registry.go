package scraper

import (
	"fmt"
	"net/url"
	"slices"
	"strings"
	"sync"
)

var (
	registryMu sync.RWMutex
	registry   []Source
)

// Register adds a source. Call it from the source file's init function.
func Register(s Source) {
	registryMu.Lock()
	defer registryMu.Unlock()
	registry = append(registry, s)
	slices.SortFunc(registry, func(a, b Source) int {
		return strings.Compare(strings.ToLower(a.Info().Name), strings.ToLower(b.Info().Name))
	})
}

// All returns every registered source, sorted by name.
func All() []Source {
	registryMu.RLock()
	defer registryMu.RUnlock()
	return slices.Clone(registry)
}

// Find returns the source that handles rawURL, or nil.
func Find(rawURL string) Source {
	host := NormalizeHost(rawURL)
	if host == "" {
		return nil
	}
	for _, s := range All() {
		for _, base := range s.Info().BaseURLs {
			if NormalizeHost(base) == host {
				return s
			}
		}
	}
	return nil
}

// Get is like Find but returns ErrSourceNotFound instead of nil.
func Get(rawURL string) (Source, error) {
	if s := Find(rawURL); s != nil {
		return s, nil
	}
	return nil, fmt.Errorf("%w: %s", ErrSourceNotFound, rawURL)
}

// NormalizeHost lower-cases the host and strips a leading "www.".
func NormalizeHost(rawURL string) string {
	u, err := url.Parse(strings.TrimSpace(rawURL))
	if err != nil {
		return ""
	}
	return strings.TrimPrefix(strings.ToLower(u.Hostname()), "www.")
}

// Resolve turns href into an absolute URL relative to base. Empty in, empty out.
func Resolve(base, href string) string {
	href = strings.TrimSpace(href)
	if href == "" {
		return ""
	}
	b, err := url.Parse(base)
	if err != nil {
		return href
	}
	h, err := url.Parse(href)
	if err != nil {
		return href
	}
	return b.ResolveReference(h).String()
}
