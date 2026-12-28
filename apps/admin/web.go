package admin

import (
	"context"
	"encoding/json"
	"go.laravel.com/config"
	"go.laravel.com/db"
	"go.laravel.com/routing"
	"go.laravel.com/web"
	mcpapp "madong/apps/admin/mcp"
	"madong/apps/shared"
	"madong/apps/shared/models"
	appconfig "madong/config"
	"net/http"
	"path/filepath"
	"strings"
)

// Web registers non-API routes: the banner, the /admin SPA
// static servers (with .gz precompression), /upload file serving with access
// validation, /logo and favicon, and CORS preflight responses.
func Web(route *routing.Router, cfg *config.Config) {
	base := "."
	if cfg != nil && cfg.App.BasePath != "" {
		base = cfg.App.BasePath
	}
	publicDir := filepath.Join(base, "public")
	storageRoot := filepath.Join(base, "storage", "app", "public")

	route.Get("/", func(*web.Request) *web.Response {
		return web.JSON(map[string]string{"app": "madong-admin", "mode": "api"})
	})

	// Admin SPA: /admin, /admin/* (missing paths fall back to index.html).
	adminDir := filepath.Join(publicDir, "admin")
	adminSPA := shared.SPAHandler(adminDir, "/admin")
	route.Handle("GET /admin", adminSPA)
	route.Handle("GET /admin/{path...}", adminSPA)

	// The built admin bundle uses root-relative asset URLs (/js/*, /css/*,
	// /_app.config.js) even when mounted at /admin. Serve those files from
	// the admin build directory instead of falling into the OPTIONS wildcard.
	adminAssets := shared.AssetDirHandler(adminDir)
	route.Handle("GET /_app.config.js", adminAssets)
	route.Handle("GET /js/{path...}", adminAssets)
	route.Handle("GET /css/{path...}", adminAssets)

	// Uploaded files written by the local storage driver.
	route.Handle("GET /upload/{path...}", uploadHandler(base, storageRoot))

	// Root branding assets, with a fallback to the wizard's bundled copies.
	logo := shared.AssetHandler(
		filepath.Join(publicDir, "logo.png"),
		filepath.Join(publicDir, "install", "logo.png"),
	)
	route.Handle("GET /logo", logo)
	route.Handle("GET /logo.png", logo)
	route.Handle("GET /favicon.ico", shared.AssetHandler(
		filepath.Join(publicDir, "favicon.ico"),
		filepath.Join(publicDir, "install", "favicon.ico"),
	))

	// MCP Streamable HTTP endpoint (/mcp or configured mcp.endpoint).
	// Registered on the web router before the fallback, with no timeout so GET
	// SSE streams stay open. Tools and CLI commands register via init().
	endpoint := appconfig.Get().MCP.Endpoint
	if endpoint == "" {
		endpoint = "/mcp"
	}
	route.Match([]string{http.MethodGet, http.MethodPost, http.MethodDelete},
		endpoint, web.WrapHandler(mcpapp.Handler())).Timeout(0)

	// CORS preflight for paths outside the global HandleCORS list, so
	// OPTIONS never falls through to the 404 fallback.
	route.Options("{path...}", corsPreflight)

	route.Fallback(func(*web.Request) *web.Response {
		return web.Abort(http.StatusNotFound)
	})
}

func corsPreflight(*web.Request) *web.Response {
	return web.NoContent().
		WithHeader("Access-Control-Allow-Origin", "*").
		WithHeader("Access-Control-Allow-Methods", "GET, POST, PUT, PATCH, DELETE, OPTIONS").
		WithHeader("Access-Control-Allow-Headers", "Authorization, Content-Type, Accept-Language, X-Tenant-Id, X-Requested-With").
		WithHeader("Access-Control-Expose-Headers", "Authorization").
		WithHeader("Access-Control-Max-Age", "3600").
		WithHeader("Vary", "Origin")
}

// spaHandler serves built SPA assets from dir, serving <dir>/index.html for
// the root and for client-side routes that have no physical file. When the
// client accepts gzip and a sibling .gz precompressed file exists, that file

// uploadHandler serves locally stored uploads with traversal and extension
// validation, resolving the configured upload directory and sys_upload paths.
func uploadHandler(base, storageRoot string) http.HandlerFunc {
	absStorage, err := filepath.Abs(storageRoot)
	if err != nil {
		absStorage = storageRoot
	}
	absPublicUpload, err := filepath.Abs(filepath.Join(base, "public", "upload"))
	if err != nil {
		absPublicUpload = filepath.Join(base, "public", "upload")
	}

	return func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet && r.Method != http.MethodHead {
			http.Error(w, "Method Not Allowed", http.StatusMethodNotAllowed)
			return
		}

		rel := strings.TrimPrefix(r.URL.Path, "/upload/")
		if rel == "" || !shared.SafeRelative(rel) {
			http.Error(w, "<h1>400 Bad Request</h1>", http.StatusBadRequest)
			return
		}

		ctx := r.Context()
		dirname := uploadDirName(ctx)
		excluded := uploadExcludedExtensions(ctx)

		ext := strings.ToLower(strings.TrimPrefix(filepath.Ext(rel), "."))
		if excluded[ext] {
			http.Error(w, "<h1>403 Forbidden</h1>", http.StatusForbidden)
			return
		}

		candidates := []string{
			filepath.Join(absStorage, filepath.FromSlash(rel)),
			filepath.Join(absStorage, dirname, filepath.FromSlash(rel)),
			filepath.Join(absStorage, "upload", filepath.FromSlash(rel)),
			filepath.Join(absStorage, "uploads", filepath.FromSlash(rel)),
			filepath.Join(absPublicUpload, filepath.FromSlash(rel)),
		}

		// Fall back to the physical path recorded in sys_upload (only when it
		// stays inside the public storage root).
		if row, err := db.Table("sys_upload").
			WhereEq("base_path", "/upload/"+rel).
			First[models.Upload](ctx); err == nil {
			for _, key := range []*string{row.Path, row.BasePath} {
				if key == nil || strings.TrimSpace(*key) == "" {
					continue
				}
				resolved := resolveUploadKey(absStorage, *key)
				if resolved != "" {
					candidates = append(candidates, resolved)
				}
			}
		}

		for _, candidate := range candidates {
			abs, err := filepath.Abs(candidate)
			if err != nil || !shared.IsInside(abs, absStorage) && !shared.IsInside(abs, absPublicUpload) {
				continue
			}
			if !shared.IsRegularFile(abs) {
				continue
			}
			http.ServeFile(w, r, abs)
			return
		}

		http.NotFound(w, r)
	}
}

// resolveUploadKey maps sys_upload.path / base_path onto a file inside the
// public storage root; anything escaping it is rejected.
func resolveUploadKey(absStorage, key string) string {
	key = strings.TrimSpace(strings.ReplaceAll(key, "\\", "/"))
	if key == "" || !shared.SafeRelative(strings.TrimPrefix(key, "/")) {
		return ""
	}

	rootPrefix := filepath.ToSlash(filepath.Clean(absStorage)) + "/"
	candidates := []string{key}
	if strings.HasPrefix(key, "/") {
		candidates = append(candidates, rootPrefix+strings.TrimPrefix(key, "/"))
	} else if !strings.HasPrefix(key, "storage/app/public/") {
		candidates = append(candidates, rootPrefix+key)
	}

	for _, candidate := range candidates {
		abs, err := filepath.Abs(filepath.FromSlash(candidate))
		if err == nil && shared.IsInside(abs, absStorage) && shared.IsRegularFile(abs) {
			return abs
		}
	}

	return ""
}

// uploadDirName reads the local storage driver's configured directory name.
func uploadDirName(ctx context.Context) string {
	row, err := db.Table("sys_config").WhereNull("deleted_at").
		WhereEq("code", "local").WhereEq("enabled", 1).
		First[models.Config](ctx)
	if err != nil || row.Content == nil {
		return "upload"
	}

	var cfg map[string]any
	if err := json.Unmarshal([]byte(*row.Content), &cfg); err != nil {
		return "upload"
	}
	for _, key := range []string{"root_dir", "dirname"} {
		if value, ok := cfg[key].(string); ok && shared.SafeRelative(strings.Trim(value, "/\\")) {
			return strings.Trim(value, "/\\")
		}
	}

	return "upload"
}

// uploadExcludedExtensions reads sys_config's upload.exclude list, falling
// back to the PHP defaults.
func uploadExcludedExtensions(ctx context.Context) map[string]bool {
	defaults := []string{"php", "html", "htm", "jsp", "asp", "aspx", "exe", "bat", "sh", "cmd", "js"}
	out := map[string]bool{}
	for _, ext := range defaults {
		out[ext] = true
	}

	row, err := db.Table("sys_config").WhereNull("deleted_at").
		WhereEq("code", "upload").WhereEq("enabled", 1).
		First[models.Config](ctx)
	if err != nil || row.Content == nil {
		return out
	}

	var cfg struct {
		Exclude []string `json:"exclude"`
	}
	if err := json.Unmarshal([]byte(*row.Content), &cfg); err != nil || len(cfg.Exclude) == 0 {
		return out
	}

	out = map[string]bool{}
	for _, ext := range cfg.Exclude {
		out[strings.ToLower(strings.TrimPrefix(strings.TrimSpace(ext), "."))] = true
	}

	return out
}
