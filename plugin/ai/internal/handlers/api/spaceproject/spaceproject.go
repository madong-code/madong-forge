// Package spaceprojecth implements the site-facing space and project endpoints,
// mirroring PHP plugin/ai/app/api/controller/SpaceProjectController.php.
package spaceprojecth

import (
	"archive/zip"
	"bytes"
	"context"
	"io"
	"net/url"
	"path"
	"strings"
	"unicode/utf8"

	"go.laravel.com/web"
	"madong/core/foundation/envelope"
	"madong/core/foundation/snowflake"
	"madong/plugin/ai/internal/models"
	"madong/plugin/ai/internal/service/common"
	aset "madong/plugin/ai/internal/service/setting"
	aistore "madong/plugin/ai/internal/store"
	"madong/plugin/ai/internal/support"
)

var projectCategories = []string{
	"project", "workspace", "shared", "app", "agent", "skill", "recording", "canvas", "research",
}

func webContext(r *web.Request) (support.AiRequestContext, bool) {
	info := support.NewContext(r, "web")
	if info.UserType == "member" && info.UserID > 0 {
		return info, true
	}
	if aset.Get(r.Context(), "guest_enabled", "0") != "1" || info.VisitorID == "" {
		return info, false
	}
	return info, true
}

func denyLogin(r *web.Request) *web.Response {
	return common.FailCode(r, "请先登录", 401)
}

func ownedQuery(q *aistore.Query, info support.AiRequestContext) *aistore.Query {
	return common.OwnerScope(q, info, false).WhereNull("deleted_at")
}

func findSpace(ctx context.Context, id int64, info support.AiRequestContext) (models.Space, error) {
	if id <= 0 {
		return models.Space{}, nil
	}
	return ownedQuery(aistore.Table("ai_space").WhereEq("id", id), info).First[models.Space](ctx)
}

func findProject(ctx context.Context, id int64, info support.AiRequestContext) (models.Project, error) {
	if id <= 0 {
		return models.Project{}, nil
	}
	return ownedQuery(aistore.Table("ai_project").WhereEq("id", id), info).First[models.Project](ctx)
}

func ts(v *int64) int64 {
	if v == nil {
		return 0
	}
	return *v
}

// deleteProjectFiles removes physical artifacts and version snapshots and
// soft-deletes the ai_file rows so project files do not leak into global lists.
func deleteProjectFiles(ctx context.Context, ids []int64) {
	valid := make([]int64, 0, len(ids))
	for _, id := range ids {
		if id > 0 {
			valid = append(valid, id)
		}
	}
	if len(valid) == 0 {
		return
	}
	files, err := aistore.Table("ai_file").WhereIn("project_id", valid).
		WhereNull("deleted_at").Get[models.File](ctx)
	if err != nil {
		return
	}
	storage := support.ArtifactStorage{}
	now := support.NowUnix()
	for _, f := range files {
		versions, err := aistore.Table("ai_artifact_version").WhereEq("file_id", f.ID).
			Get[models.ArtifactVersion](ctx)
		if err == nil {
			for _, v := range versions {
				storage.Delete(v.Path)
				_, _ = aistore.Table("ai_artifact_version").WhereEq("id", v.ID).Delete(ctx)
			}
		}
		storage.Delete(f.Path)
		_, _ = aistore.Table("ai_file").WhereEq("id", f.ID).Update(ctx, aistore.Values{
			"status": 0, "deleted_at": now, "updated_at": now,
		})
	}
}

func spaceItem(s models.Space) map[string]any {
	return map[string]any{
		"id":          support.StrOf(s.ID),
		"name":        s.Name,
		"description": s.Description,
		"icon":        s.Icon,
		"is_default":  s.IsDefault,
		"sort":        s.Sort,
		"created_at":  ts(s.CreatedAt),
	}
}

func projectItem(p models.Project, fileCount, conversationCount int64) map[string]any {
	category := p.Category
	if category == "" {
		category = "project"
	}
	return map[string]any{
		"id":                 support.StrOf(p.ID),
		"space_id":           support.StrOf(p.SpaceID),
		"name":               p.Name,
		"category":           category,
		"description":        p.Description,
		"status":             p.Status,
		"sort":               p.Sort,
		"file_count":         fileCount,
		"conversation_count": conversationCount,
		"last_active_at":     p.LastActiveAt,
		"created_at":         ts(p.CreatedAt),
	}
}

// SpaceList answers GET /api/ai/space/list, creating the default space on
// first access when the owner has none.
func SpaceList(r *web.Request) *web.Response {
	info, ok := webContext(r)
	if !ok {
		return denyLogin(r)
	}
	ctx := r.Context()
	rows, err := ownedQuery(aistore.Table("ai_space"), info).
		OrderBy("sort").OrderBy("id").Get[models.Space](ctx)
	if err != nil {
		return common.Fail(r, err)
	}
	if len(rows) == 0 {
		now := support.NowUnix()
		id := snowflake.Next()
		err = aistore.Table("ai_space").Insert(ctx, aistore.Values{
			"id": id, "tenant_id": info.TenantID,
			"user_type": info.UserType, "user_id": info.UserID,
			"visitor_id": info.VisitorID,
			"name":       "我的空间", "is_default": 1, "sort": 0,
			"created_at": now, "updated_at": now,
			"created_by": info.UserID, "updated_by": info.UserID,
		})
		if err != nil {
			return common.Fail(r, err)
		}
		rows = []models.Space{{
			ID: id, TenantID: info.TenantID, UserType: info.UserType,
			UserID: info.UserID, VisitorID: info.VisitorID,
			Name: "我的空间", IsDefault: 1, Sort: 0,
			CreatedAt: &now, UpdatedAt: &now,
		}}
	}
	type countRow struct {
		SpaceID int64 `db:"space_id"`
		C       int64 `db:"c"`
	}
	counts := map[int64]int64{}
	grouped, err := ownedQuery(aistore.Table("ai_project"), info).
		SelectRaw("space_id, COUNT(*) AS c").GroupBy("space_id").Get[countRow](ctx)
	if err == nil {
		for _, g := range grouped {
			counts[g.SpaceID] = g.C
		}
	}
	items := make([]map[string]any, 0, len(rows))
	for _, s := range rows {
		item := spaceItem(s)
		item["project_count"] = counts[s.ID]
		items = append(items, item)
	}
	return envelope.SuccessMsg("ok", map[string]any{"items": items})
}

// SpaceCreate answers POST /api/ai/space/create.
func SpaceCreate(r *web.Request) *web.Response {
	info, ok := webContext(r)
	if !ok {
		return denyLogin(r)
	}
	ctx := r.Context()
	in := support.InputAll(r)
	name := runeCut(strings.TrimSpace(support.StrOf(in["name"])), 128)
	if name == "" {
		return common.FailCode(r, "空间名称不能为空", 0)
	}
	desc := runeCut(strings.TrimSpace(support.StrOf(in["description"])), 255)
	icon := runeCut(strings.TrimSpace(support.StrOf(in["icon"])), 32)
	sortVal := support.Int64Of(in["sort"])
	now := support.NowUnix()
	id := snowflake.Next()
	err := aistore.Table("ai_space").Insert(ctx, aistore.Values{
		"id": id, "tenant_id": info.TenantID,
		"user_type": info.UserType, "user_id": info.UserID,
		"visitor_id": info.VisitorID,
		"name":       name, "description": desc, "icon": icon,
		"is_default": 0, "sort": sortVal,
		"created_at": now, "updated_at": now,
		"created_by": info.UserID, "updated_by": info.UserID,
	})
	if err != nil {
		return common.Fail(r, err)
	}
	return envelope.SuccessMsg("ok", spaceItem(models.Space{
		ID: id, TenantID: info.TenantID, UserType: info.UserType,
		UserID: info.UserID, VisitorID: info.VisitorID,
		Name: name, Description: desc, Icon: icon, Sort: sortVal,
		CreatedAt: &now, UpdatedAt: &now,
	}))
}

// SpaceUpdate answers POST /api/ai/space/update.
func SpaceUpdate(r *web.Request) *web.Response {
	info, ok := webContext(r)
	if !ok {
		return denyLogin(r)
	}
	ctx := r.Context()
	in := support.InputAll(r)
	space, err := findSpace(ctx, support.Int64Of(in["id"]), info)
	if err != nil || space.ID == 0 {
		return common.FailCode(r, "空间不存在", 404)
	}
	values := aistore.Values{"updated_at": support.NowUnix(), "updated_by": info.UserID}
	if name := strings.TrimSpace(support.StrOf(in["name"])); name != "" {
		space.Name = runeCut(name, 128)
		values["name"] = space.Name
	}
	if v, ok := in["description"]; ok {
		space.Description = runeCut(strings.TrimSpace(support.StrOf(v)), 255)
		values["description"] = space.Description
	}
	if v, ok := in["icon"]; ok {
		space.Icon = runeCut(strings.TrimSpace(support.StrOf(v)), 32)
		values["icon"] = space.Icon
	}
	if v, ok := in["sort"]; ok {
		space.Sort = support.Int64Of(v)
		values["sort"] = space.Sort
	}
	if _, err := aistore.Table("ai_space").WhereEq("id", space.ID).Update(ctx, values); err != nil {
		return common.Fail(r, err)
	}
	return envelope.SuccessMsg("ok", spaceItem(space))
}

// SpaceDelete answers POST /api/ai/space/delete.
func SpaceDelete(r *web.Request) *web.Response {
	info, ok := webContext(r)
	if !ok {
		return denyLogin(r)
	}
	ctx := r.Context()
	in := support.InputAll(r)
	space, err := findSpace(ctx, support.Int64Of(in["id"]), info)
	if err != nil || space.ID == 0 {
		return common.FailCode(r, "空间不存在", 404)
	}
	if space.IsDefault == 1 {
		return common.FailCode(r, "默认空间不可删除", 0)
	}
	projects, err := aistore.Table("ai_project").WhereEq("space_id", space.ID).
		WhereNull("deleted_at").Get[models.Project](ctx)
	ids := make([]int64, 0, len(projects))
	for _, p := range projects {
		ids = append(ids, p.ID)
	}
	now := support.NowUnix()
	if len(ids) > 0 {
		_, _ = aistore.Table("ai_conversation").WhereIn("project_id", ids).
			Update(ctx, aistore.Values{"project_id": 0, "space_id": 0, "updated_at": now})
		deleteProjectFiles(ctx, ids)
		_, _ = aistore.Table("ai_project").WhereIn("id", ids).Update(ctx, aistore.Values{
			"deleted_at": now, "updated_at": now,
		})
	}
	_, _ = aistore.Table("ai_conversation").WhereEq("space_id", space.ID).
		Update(ctx, aistore.Values{"space_id": 0, "updated_at": now})
	_, _ = aistore.Table("ai_file").WhereEq("space_id", space.ID).WhereEq("project_id", 0).
		WhereNull("deleted_at").Update(ctx, aistore.Values{"space_id": 0, "updated_at": now})
	if _, err := aistore.Table("ai_space").WhereEq("id", space.ID).Update(ctx, aistore.Values{
		"deleted_at": now, "updated_at": now,
	}); err != nil {
		return common.Fail(r, err)
	}
	return envelope.SuccessMsg("ok", map[string]any{})
}

// ProjectList answers GET /api/ai/project/list.
func ProjectList(r *web.Request) *web.Response {
	info, ok := webContext(r)
	if !ok {
		return denyLogin(r)
	}
	ctx := r.Context()
	q := ownedQuery(aistore.Table("ai_project"), info)
	if spaceID := strings.TrimSpace(r.URL.Query().Get("space_id")); spaceID != "" {
		q = q.WhereEq("space_id", support.Int64Of(spaceID))
	}
	if category := strings.TrimSpace(r.URL.Query().Get("category")); category != "" && category != "all" {
		q = q.WhereEq("category", category)
	}
	if keyword := runeCut(strings.TrimSpace(r.URL.Query().Get("keyword")), 128); keyword != "" {
		pattern := "%" + keyword + "%"
		q = q.WhereGroup(func(sub *aistore.Query) *aistore.Query {
			return sub.WhereLike("name", pattern, false).OrWhereLike("description", pattern, false)
		})
	}
	if r.URL.Query().Get("sort") == "name" {
		q = q.OrderBy("name").OrderByDesc("last_active_at")
	} else {
		q = q.OrderByDesc("last_active_at").OrderBy("sort").OrderBy("id")
	}
	rows, err := q.Get[models.Project](ctx)
	if err != nil {
		return common.Fail(r, err)
	}
	ids := make([]int64, 0, len(rows))
	for _, p := range rows {
		ids = append(ids, p.ID)
	}
	type countRow struct {
		ProjectID int64 `db:"project_id"`
		C         int64 `db:"c"`
	}
	fileCounts := map[int64]int64{}
	convCounts := map[int64]int64{}
	if len(ids) > 0 {
		if grouped, err := aistore.Table("ai_file").WhereIn("project_id", ids).
			WhereEq("kind", "artifact").WhereEq("status", 1).WhereNull("deleted_at").
			SelectRaw("project_id, COUNT(*) AS c").GroupBy("project_id").Get[countRow](ctx); err == nil {
			for _, g := range grouped {
				fileCounts[g.ProjectID] = g.C
			}
		}
		if grouped, err := aistore.Table("ai_conversation").WhereIn("project_id", ids).
			WhereNull("deleted_at").
			SelectRaw("project_id, COUNT(*) AS c").GroupBy("project_id").Get[countRow](ctx); err == nil {
			for _, g := range grouped {
				convCounts[g.ProjectID] = g.C
			}
		}
	}
	items := make([]map[string]any, 0, len(rows))
	for _, p := range rows {
		items = append(items, projectItem(p, fileCounts[p.ID], convCounts[p.ID]))
	}
	return envelope.SuccessMsg("ok", map[string]any{"items": items})
}

// ProjectCreate answers POST /api/ai/project/create.
func ProjectCreate(r *web.Request) *web.Response {
	info, ok := webContext(r)
	if !ok {
		return denyLogin(r)
	}
	ctx := r.Context()
	in := support.InputAll(r)
	name := runeCut(strings.TrimSpace(support.StrOf(in["name"])), 128)
	if name == "" {
		return common.FailCode(r, "项目名称不能为空", 0)
	}
	spaceID := support.Int64Of(in["space_id"])
	if spaceID > 0 {
		space, err := findSpace(ctx, spaceID, info)
		if err != nil || space.ID == 0 {
			return common.FailCode(r, "空间不存在", 404)
		}
	} else {
		spaceID = 0
	}
	category := support.StrOf(in["category"])
	if !inStrings(category, projectCategories) {
		category = "project"
	}
	desc := runeCut(strings.TrimSpace(support.StrOf(in["description"])), 500)
	now := support.NowUnix()
	id := snowflake.Next()
	err := aistore.Table("ai_project").Insert(ctx, aistore.Values{
		"id": id, "tenant_id": info.TenantID, "space_id": spaceID,
		"user_type": info.UserType, "user_id": info.UserID,
		"visitor_id": info.VisitorID,
		"name":       name, "category": category, "description": desc,
		"status": 1, "sort": support.Int64Of(in["sort"]),
		"last_active_at": now, "created_at": now, "updated_at": now,
		"created_by": info.UserID, "updated_by": info.UserID,
	})
	if err != nil {
		return common.Fail(r, err)
	}
	return envelope.SuccessMsg("ok", projectItem(models.Project{
		ID: id, TenantID: info.TenantID, SpaceID: spaceID,
		UserType: info.UserType, UserID: info.UserID, VisitorID: info.VisitorID,
		Name: name, Category: category, Description: desc,
		Status: 1, Sort: support.Int64Of(in["sort"]),
		LastActiveAt: now, CreatedAt: &now, UpdatedAt: &now,
	}, 0, 0))
}

// ProjectUpdate answers POST /api/ai/project/update.
func ProjectUpdate(r *web.Request) *web.Response {
	info, ok := webContext(r)
	if !ok {
		return denyLogin(r)
	}
	ctx := r.Context()
	in := support.InputAll(r)
	project, err := findProject(ctx, support.Int64Of(in["id"]), info)
	if err != nil || project.ID == 0 {
		return common.FailCode(r, "项目不存在", 404)
	}
	values := aistore.Values{"updated_at": support.NowUnix(), "updated_by": info.UserID}
	if name := strings.TrimSpace(support.StrOf(in["name"])); name != "" {
		project.Name = runeCut(name, 128)
		values["name"] = project.Name
	}
	if v, ok := in["description"]; ok {
		project.Description = runeCut(strings.TrimSpace(support.StrOf(v)), 500)
		values["description"] = project.Description
	}
	if v, ok := in["category"]; ok {
		category := support.StrOf(v)
		if inStrings(category, projectCategories) {
			project.Category = category
			values["category"] = category
		}
	}
	if v, ok := in["sort"]; ok {
		project.Sort = support.Int64Of(v)
		values["sort"] = project.Sort
	}
	if v, ok := in["space_id"]; ok {
		target := support.Int64Of(v)
		if target > 0 {
			space, err := findSpace(ctx, target, info)
			if err != nil || space.ID == 0 {
				return common.FailCode(r, "目标空间不存在", 404)
			}
			project.SpaceID = target
		} else {
			project.SpaceID = 0
		}
		values["space_id"] = project.SpaceID
	}
	if _, err := aistore.Table("ai_project").WhereEq("id", project.ID).Update(ctx, values); err != nil {
		return common.Fail(r, err)
	}
	return envelope.SuccessMsg("ok", projectItem(project, 0, 0))
}

// ProjectDelete answers POST /api/ai/project/delete.
func ProjectDelete(r *web.Request) *web.Response {
	info, ok := webContext(r)
	if !ok {
		return denyLogin(r)
	}
	ctx := r.Context()
	in := support.InputAll(r)
	project, err := findProject(ctx, support.Int64Of(in["id"]), info)
	if err != nil || project.ID == 0 {
		return common.FailCode(r, "项目不存在", 404)
	}
	now := support.NowUnix()
	_, _ = aistore.Table("ai_conversation").WhereEq("project_id", project.ID).
		Update(ctx, aistore.Values{"project_id": 0, "updated_at": now})
	deleteProjectFiles(ctx, []int64{project.ID})
	_, err = aistore.Table("ai_project").WhereEq("id", project.ID).Update(ctx, aistore.Values{
		"deleted_at": now, "updated_at": now,
	})
	if err != nil {
		return common.Fail(r, err)
	}
	return envelope.SuccessMsg("ok", map[string]any{})
}

// ProjectMove answers POST /api/ai/project/move.
func ProjectMove(r *web.Request) *web.Response {
	info, ok := webContext(r)
	if !ok {
		return denyLogin(r)
	}
	ctx := r.Context()
	in := support.InputAll(r)
	project, err := findProject(ctx, support.Int64Of(in["id"]), info)
	if err != nil || project.ID == 0 {
		return common.FailCode(r, "项目不存在", 404)
	}
	target := support.Int64Of(in["space_id"])
	if target > 0 {
		space, err := findSpace(ctx, target, info)
		if err != nil || space.ID == 0 {
			return common.FailCode(r, "目标空间不存在", 404)
		}
		project.SpaceID = target
	} else {
		project.SpaceID = 0
	}
	if _, err := aistore.Table("ai_project").WhereEq("id", project.ID).Update(ctx, aistore.Values{
		"space_id": project.SpaceID, "updated_at": support.NowUnix(),
	}); err != nil {
		return common.Fail(r, err)
	}
	return envelope.SuccessMsg("ok", projectItem(project, 0, 0))
}

// ProjectDownload answers GET /api/ai/project/download/{id}: packages active
// artifact files into a ZIP archive matching the PHP controller's headers.
func ProjectDownload(r *web.Request) *web.Response {
	info, ok := webContext(r)
	if !ok {
		return denyLogin(r)
	}
	ctx := r.Context()
	idText := strings.TrimSpace(r.PathValue("id"))
	if idText == "" {
		idText = strings.TrimSpace(r.RouteField("id"))
	}
	if idText == "" {
		idText = strings.TrimSpace(r.URL.Query().Get("id"))
	}
	project, err := findProject(ctx, support.Int64Of(idText), info)
	if err != nil || project.ID == 0 {
		return common.FailCode(r, "项目不存在", 404)
	}
	files, err := aistore.Table("ai_file").WhereEq("kind", "artifact").
		WhereEq("project_id", project.ID).WhereEq("status", 1).WhereNull("deleted_at").
		OrderBy("name").Get[models.File](ctx)
	if err != nil {
		return common.Fail(r, err)
	}
	if len(files) == 0 {
		return common.FailCode(r, "项目内暂无文件", 0)
	}
	storage := support.ArtifactStorage{}
	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	seen := map[string]int{}
	added := 0
	for _, f := range files {
		raw, err := storage.Read(f.Path)
		if err != nil {
			continue
		}
		name := strings.ReplaceAll(f.Name, "\\", "/")
		if count, exists := seen[name]; exists {
			seen[name] = count + 1
			dir := path.Dir(name)
			if dir == "." {
				dir = ""
			}
			base := path.Base(name)
			ext := path.Ext(base)
			stem := strings.TrimSuffix(base, ext)
			name = stem + "_" + support.StrOf(seen[name]) + ext
			if dir != "" {
				name = dir + "/" + name
			}
		} else {
			seen[name] = 1
		}
		entry, err := zw.Create(name)
		if err != nil {
			continue
		}
		if _, err := entry.Write(raw); err != nil {
			continue
		}
		added++
	}
	if added == 0 {
		_ = zw.Close()
		return common.FailCode(r, "项目文件已清理，无法打包", 0)
	}
	_ = zw.SetComment("ai project: " + project.Name + " (" + support.StrOf(added) + " files)")
	if err := zw.Close(); err != nil {
		return common.FailCode(r, "ZIP 包读取失败", 0)
	}
	cleanName := strings.NewReplacer("\"", "", "\r", "", "\n", "").Replace(project.Name)
	if cleanName == "" {
		cleanName = "project"
	}
	zipName := cleanName + ".zip"
	encoded := rawURLencode(zipName)
	disposition := `attachment; filename="` + encoded + `"; filename*=UTF-8''` + encoded
	return web.StreamDownload(zipName, func(w io.Writer) error {
		_, err := w.Write(buf.Bytes())
		return err
	}).WithHeader("Content-Type", "application/zip").
		WithHeader("Content-Disposition", disposition).
		WithHeader("X-File-Count", support.StrOf(added))
}

func rawURLencode(s string) string {
	return strings.ReplaceAll(url.QueryEscape(s), "+", "%20")
}

func runeCut(s string, max int) string {
	if max <= 0 || utf8.RuneCountInString(s) <= max {
		return s
	}
	return string([]rune(s)[:max])
}

func inStrings(v string, list []string) bool {
	for _, item := range list {
		if v == item {
			return true
		}
	}
	return false
}
