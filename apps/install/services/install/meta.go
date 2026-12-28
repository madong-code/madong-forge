package install

// ModeOptions describes the template layout options presented by the shared
// install frontend. The Go backend is single-tenant standard edition, so only
// admin and web apps are offered.
func ModeOptions() map[string]any {
	return map[string]any{
		"default_mode": "separated",
		"modes": map[string]any{
			"separated": map[string]any{
				"label":       "separated（多仓模式）",
				"description": "各端模板独立存放：管理端 template/admin、会员端 template/web",
				"templates":   []string{"template/admin", "template/web"},
				"apps":        []string{"admin", "web"},
			},
			"mono": map[string]any{
				"label":       "mono（大仓模式）",
				"description": "前后端模板来自同一个大仓仓库：管理端位于 template/mono/apps/admin，会员端位于 template/web",
				"templates":   []string{"template/mono", "template/web"},
				"apps":        []string{"admin", "web"},
			},
		},
	}
}

// EditionInfo reports the single-tenant standard edition.
func EditionInfo() map[string]any {
	return map[string]any{
		"edition":   "standard",
		"saas_mode": false,
	}
}

// FrameworkInfo reports runtime capabilities to the shared install frontend.
// supports_tenant remains false because this application does not implement
// multi-tenancy.
func FrameworkInfo() map[string]any {
	return map[string]any{
		"verified":  true,
		"edition":   "standard",
		"saas_mode": false,
		"framework": map[string]any{
			"name":            "madong-go",
			"version":         "1.0.0",
			"supports_tenant": false,
		},
	}
}
