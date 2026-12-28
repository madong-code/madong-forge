package files

import (
	"context"
	"net/url"
	"strings"
	"time"
)

// AccessURLsMaxBatch matches the front-end StorageUrl::MAX_BATCH limit.
const AccessURLsMaxBatch = 200

// AccessURL is one resolved address for POST /system/files/access-urls. The
// key echoes the caller's original (trimmed) string so the front end can
// index its signedUrls cache by the same value it sent.
type AccessURL struct {
	Key string `json:"key"`
	URL string `json:"url"`
}

// ResolveAccessUrls turns storage keys into canonical public addresses (or
// temporary signed URLs for private cloud spaces). Keys outside the active
// storage prefix / CDN host are omitted, mirroring StorageUrl::resolveMany.
func ResolveAccessUrls(ctx context.Context, keys []string, host string) []AccessURL {
	out := make([]AccessURL, 0, min(len(keys), AccessURLsMaxBatch))
	if len(keys) == 0 {
		return out
	}

	driver, err := newStorageDriver(ctx, "", host)
	if err != nil || driver.Mode() == "local" {
		// PHP StorageUrl::resolveMany returns nothing for local storage:
		// the site origin already serves /upload/*, so the front end keeps
		// relative paths unchanged.
		return out
	}

	seen := make(map[string]struct{}, len(keys))
	for _, raw := range keys {
		if len(out) >= AccessURLsMaxBatch {
			break
		}
		key := strings.TrimSpace(raw)
		if key == "" {
			continue
		}
		if _, duplicate := seen[key]; duplicate {
			continue
		}
		seen[key] = struct{}{}

		resolved, ok := resolveWithDriver(driver, key, 15*time.Minute)
		if !ok {
			continue
		}
		out = append(out, AccessURL{Key: key, URL: resolved})
	}

	return out
}

// ResolveObjectURL resolves one object using an explicit platform (useful
// when serving a stored cloud row after the active upload mode has changed).
func ResolveObjectURL(ctx context.Context, mode, key, host string, ttl time.Duration) (string, bool) {
	driver, err := newStorageDriver(ctx, mode, host)
	if err != nil {
		return "", false
	}
	return resolveWithDriver(driver, key, ttl)
}

func resolveWithDriver(driver StorageDriver, raw string, ttl time.Duration) (string, bool) {
	prefix := strings.Trim(driver.Dirname(), "/")
	_, cdnHost := splitEndpoint(driver.PublicURL(""))
	object, ok := normalizeStorageKey(raw, prefix, cdnHost)
	if !ok {
		return "", false
	}
	resolved, err := driver.SignedURL(object, ttl)
	return resolved, err == nil && resolved != ""
}

// normalizeStorageKey accepts either a relative storage path ("/upload/...",
// "upload/...") or an absolute address on the configured CDN host, and strips
// the URL form down to the object key. Anything outside this storage space
// or containing traversal segments is rejected.
func normalizeStorageKey(raw, prefix, cdnHost string) (string, bool) {
	key := raw
	if strings.HasPrefix(raw, "//") || strings.Contains(raw, "://") {
		parsed, err := url.Parse(raw)
		if err != nil {
			return "", false
		}
		if cdnHost == "" || !strings.EqualFold(parsed.Host, cdnHost) {
			return "", false
		}
		if parsed.RawQuery != "" || parsed.Fragment != "" {
			return "", false
		}
		key = strings.TrimPrefix(parsed.Path, "/")
	} else {
		if strings.ContainsAny(key, "?#") {
			return "", false
		}
		key = strings.TrimPrefix(key, "/")
	}

	key = strings.ReplaceAll(key, "\\", "/")
	if key == "" || strings.Contains(key, "//") || hasTraversalSegment(key) {
		return "", false
	}
	if prefix != "" && !strings.HasPrefix(key, prefix+"/") {
		return "", false
	}

	return key, true
}
