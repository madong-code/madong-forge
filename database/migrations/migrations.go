package migrations

import "go.laravel.com/db"

var All = []db.Migration{
	{Name: "0000_01_01_000000_create_users_table", Run: createUsersTable},
	{Name: "0000_01_01_000001_create_cache_table", Run: createCacheTable},
	{Name: "0000_01_01_000002_create_jobs_table", Run: createJobsTable},

	// Baseline migrations use year 0000 so future dated updates
	// (YYYY_MM_DD_XXXXXX_*) always sort after them. Each key has a matching file.
	// Keep the key names stable so existing installations do not re-run them.
	{Name: "0000_01_01_000003_create_system_tables", Run: createSystemTables},
	{Name: "0000_01_01_000004_create_member_tables", Run: createMemberTables},
	{Name: "0000_01_01_000005_create_generate_tables", Run: createGenerateTables},
	{Name: "0000_01_01_000006_create_web_tables", Run: createWebTables},
	{Name: "0000_01_01_000007_create_review_tables", Run: createReviewTables},
	{Name: "0000_01_01_000008_create_frontend_member_tables", Run: createFrontendMemberTables},
}
