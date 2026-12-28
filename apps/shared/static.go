// Package static helpers serve the built admin and install SPA bundles with
// precompressed .gz support and traversal protection.
package shared

import (
	"mime"
	"net/http"
	"os"
	"path"
	"path/filepath"
	"strings"
)

// SPAHandler serves files under dir with an index.html fallback for client-side
// routes beneath urlPrefix.
func SPAHandler(dir, urlPrefix string) http.HandlerFunc {
	absDir, err := filepath.Abs(dir)
	if err != nil {
		absDir = dir
	}

	return func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet && r.Method != http.MethodHead {
			http.Error(w, "Method Not Allowed", http.StatusMethodNotAllowed)
			return
		}

		rel := strings.Trim(strings.TrimPrefix(r.URL.Path, urlPrefix), "/")
		if rel != "" && !SafeRelative(rel) {
			http.Error(w, "Bad Request", http.StatusBadRequest)
			return
		}
		if rel == "" {
			rel = "index.html"
		}

		file := filepath.Join(absDir, filepath.FromSlash(rel))
		if !IsInside(file, absDir) || !IsRegularFile(file) {
			file = filepath.Join(absDir, "index.html")
			if !IsInside(file, absDir) || !IsRegularFile(file) {
				http.NotFound(w, r)
				return
			}
			// SPA index is HTML even when the requested path had an extension.
			ServeWithGzip(w, r, file, "text/html; charset=utf-8")
			return
		}

		ServeWithGzip(w, r, file, ContentTypeOf(file, "text/html; charset=utf-8"))
	}
}

// ServeWithGzip answers with <file>.gz when available and requested, using
// contentType (derived from the uncompressed file) and Vary: Accept-Encoding.
func ServeWithGzip(w http.ResponseWriter, r *http.Request, file, contentType string) {
	if strings.Contains(strings.ToLower(r.Header.Get("Accept-Encoding")), "gzip") {
		gz := file + ".gz"
		if IsRegularFile(gz) {
			w.Header().Set("Content-Type", contentType)
			w.Header().Set("Content-Encoding", "gzip")
			w.Header().Add("Vary", "Accept-Encoding")
			http.ServeFile(w, r, gz)
			return
		}
	}

	w.Header().Set("Content-Type", contentType)
	http.ServeFile(w, r, file)
}

// ContentTypeOf resolves a MIME type by extension or returns fallback.
func ContentTypeOf(file, fallback string) string {
	ct := mime.TypeByExtension(filepath.Ext(file))
	if ct == "" {
		return fallback
	}
	return ct
}

// AssetDirHandler serves root-relative built assets from dir without the
// index.html fallback used by SPAHandler.
func AssetDirHandler(dir string) http.HandlerFunc {
	absDir, err := filepath.Abs(dir)
	if err != nil {
		absDir = dir
	}

	return func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet && r.Method != http.MethodHead {
			http.Error(w, "Method Not Allowed", http.StatusMethodNotAllowed)
			return
		}

		rel := strings.TrimPrefix(r.URL.Path, "/")
		if !SafeRelative(rel) {
			http.Error(w, "Bad Request", http.StatusBadRequest)
			return
		}
		file := filepath.Join(absDir, filepath.FromSlash(rel))
		if !IsInside(file, absDir) || !IsRegularFile(file) {
			http.NotFound(w, r)
			return
		}
		ServeWithGzip(w, r, file, ContentTypeOf(file, "application/octet-stream"))
	}
}

// AssetHandler serves the first existing candidate file.
func AssetHandler(candidates ...string) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet && r.Method != http.MethodHead {
			http.Error(w, "Method Not Allowed", http.StatusMethodNotAllowed)
			return
		}
		for _, candidate := range candidates {
			if IsRegularFile(candidate) {
				http.ServeFile(w, r, candidate)
				return
			}
		}
		http.NotFound(w, r)
	}
}

// SafeRelative rejects traversal segments, backslashes, drive letters, and
// NUL bytes before any filesystem lookup.
func SafeRelative(rel string) bool {
	if rel == "" || strings.ContainsAny(rel, "\\\x00") || strings.Contains(rel, "://") {
		return false
	}
	clean := path.Clean(strings.ReplaceAll(rel, "\\", "/"))
	if clean == "." || clean == "/" || strings.HasPrefix(clean, "../") || clean == ".." {
		return false
	}
	for _, segment := range strings.Split(clean, "/") {
		if segment == ".." || strings.Contains(segment, "..") {
			return false
		}
	}
	return true
}

// IsInside reports whether file stays within dir.
func IsInside(file, dir string) bool {
	absFile, err := filepath.Abs(file)
	if err != nil {
		return false
	}
	absDir, err := filepath.Abs(dir)
	if err != nil {
		return false
	}
	rel, err := filepath.Rel(absDir, absFile)
	if err != nil {
		return false
	}
	return rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator)) && !filepath.IsAbs(rel)
}

// IsRegularFile reports whether file exists and is a regular file.
func IsRegularFile(file string) bool {
	info, err := os.Stat(file)
	return err == nil && info.Mode().IsRegular()
}
