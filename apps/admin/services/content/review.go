package content

import (
	"context"
	"fmt"
	"go.laravel.com/db"
	"regexp"
)

const (
	TableReview        = "sys_review"
	TableReviewArchive = "sys_review_archive"
	TableReviewLog     = "sys_review_log"
)

var ReviewLogColumns = []string{
	"id", "review_id", "action", "operator_id", "reason", "created_by",
	"updated_by", "created_at", "updated_at", "deleted_at",
}

type ReviewRow struct {
	ID             int64   `db:"id" json:"id"`
	ReviewableType string  `db:"reviewable_type" json:"reviewable_type"`
	ReviewableID   int64   `db:"reviewable_id" json:"reviewable_id"`
	Status         int64   `db:"status" json:"status"`
	Reason         *string `db:"reason" json:"reason"`
	ReviewerID     *int64  `db:"reviewer_id" json:"reviewer_id"`
	ReviewedAt     *int64  `db:"reviewed_at" json:"reviewed_at"`
	FlowInstanceID *string `db:"flow_instance_id" json:"flow_instance_id"`
	ExtraData      *string `db:"extra_data" json:"extra_data"`
	FlowType       string  `db:"flow_type" json:"flow_type"`
	CancelReason   *string `db:"cancel_reason" json:"cancel_reason"`
	CreatedBy      int64   `db:"created_by" json:"created_by"`
	UpdatedBy      *int64  `db:"updated_by" json:"updated_by"`
	CreatedAt      int64   `db:"created_at" json:"created_at"`
	UpdatedAt      int64   `db:"updated_at" json:"updated_at"`
	DeletedAt      *int64  `db:"deleted_at" json:"deleted_at"`
}

type ArchiveRow struct {
	ID             int64   `db:"id" json:"id"`
	ReviewableType *string `db:"reviewable_type" json:"reviewable_type"`
	ReviewableID   *int64  `db:"reviewable_id" json:"reviewable_id"`
	Status         int64   `db:"status" json:"status"`
	Reason         *string `db:"reason" json:"reason"`
	ReviewerID     *int64  `db:"reviewer_id" json:"reviewer_id"`
	ReviewedAt     *int64  `db:"reviewed_at" json:"reviewed_at"`
	ExtraData      *string `db:"extra_data" json:"extra_data"`
	FlowType       string  `db:"flow_type" json:"flow_type"`
	FlowInstanceID *string `db:"flow_instance_id" json:"flow_instance_id"`
	CancelReason   *string `db:"cancel_reason" json:"cancel_reason"`
	CreatedBy      *int64  `db:"created_by" json:"created_by"`
	UpdatedBy      *int64  `db:"updated_by" json:"updated_by"`
	CreatedAt      *int64  `db:"created_at" json:"created_at"`
	UpdatedAt      *int64  `db:"updated_at" json:"updated_at"`
	DeletedAt      *int64  `db:"deleted_at" json:"deleted_at"`
	ArchivedAt     *int64  `db:"archived_at" json:"archived_at"`
}

type LogRow struct {
	ID         int64   `db:"id" json:"id"`
	ReviewID   *int64  `db:"review_id" json:"review_id"`
	Action     string  `db:"action" json:"action"`
	OperatorID *int64  `db:"operator_id" json:"operator_id"`
	Reason     *string `db:"reason" json:"reason"`
	CreatedBy  *int64  `db:"created_by" json:"created_by"`
	UpdatedBy  *int64  `db:"updated_by" json:"updated_by"`
	CreatedAt  *int64  `db:"created_at" json:"created_at"`
	UpdatedAt  *int64  `db:"updated_at" json:"updated_at"`
	DeletedAt  *int64  `db:"deleted_at" json:"deleted_at"`
}

type SnapshotRow struct {
	ID        int64   `db:"id"`
	ExtraData *string `db:"extra_data"`
}

type ReviewFilter struct {
	ReviewableType string
	StatusList     []int64
	HasStatus      bool
	FlowType       string
	Keyword        string
	DateFrom       int64
	DateTo         int64
	HasDate        bool
}

func applyReviewFilter(q *db.Query, f ReviewFilter, prefix string) *db.Query {
	col := func(name string) string {
		if prefix == "" {
			return name
		}
		return prefix + "." + name
	}
	if f.ReviewableType != "" {
		q = q.WhereEq(col("reviewable_type"), f.ReviewableType)
	}
	if f.HasStatus {
		q = q.WhereIn(col("status"), f.StatusList)
	}
	if f.FlowType != "" {
		q = q.WhereEq(col("flow_type"), f.FlowType)
	}
	if f.HasDate {
		q = q.WhereGt(col("created_at"), f.DateFrom).WhereLt(col("created_at"), f.DateTo)
	}
	if f.Keyword != "" {
		pattern := "%" + f.Keyword + "%"
		q = q.WhereGroup(func(sub *db.Query) *db.Query {
			return sub.
				WhereRaw("JSON_EXTRACT(extra_data, ?) LIKE ?", "$.title", pattern).
				OrWhereRaw("JSON_EXTRACT(extra_data, ?) LIKE ?", "$.applicant", pattern).
				OrWhereRaw("JSON_EXTRACT(extra_data, ?) LIKE ?", "$.content", pattern)
		})
	}
	return q
}

func activeReviewQuery(f ReviewFilter) *db.Query {
	return applyReviewFilter(db.Table(TableReview).WhereNull("deleted_at"), f, "")
}

func archiveReviewQuery(f ReviewFilter) *db.Query {
	return applyReviewFilter(
		db.Table(TableReviewArchive).WhereNull("deleted_at").WhereNotNull("archived_at"), f, "",
	)
}

func ListDistinctReviewableTypes(ctx context.Context) []string {
	if !hasDatabaseContext(ctx) {
		return nil
	}
	seen := map[string]bool{}
	types := make([]string, 0)
	for _, table := range []string{TableReview, TableReviewArchive} {
		rows, err := db.Table(table).Select("reviewable_type").GroupBy("reviewable_type").Get[struct {
			ReviewableType *string `db:"reviewable_type"`
		}](ctx)
		if err != nil {
			continue
		}
		for _, row := range rows {
			key := ""
			if row.ReviewableType != nil {
				key = *row.ReviewableType
			}
			if key == "" || seen[key] {
				continue
			}
			seen[key] = true
			types = append(types, key)
		}
	}
	return types
}

func PageActiveReviews(ctx context.Context, f ReviewFilter, page, limit int) ([]ReviewRow, int, error) {
	q := activeReviewQuery(f)
	total, err := q.Count(ctx)
	if err != nil {
		return nil, 0, err
	}
	rows, err := q.OrderByDesc("id").ForPage(page, limit).Get[ReviewRow](ctx)
	return rows, total, err
}

func ListActiveReviews(ctx context.Context, f ReviewFilter) ([]ReviewRow, error) {
	return activeReviewQuery(f).OrderByDesc("id").Get[ReviewRow](ctx)
}

func PageArchiveReviews(ctx context.Context, f ReviewFilter, page, limit int) ([]ArchiveRow, int, error) {
	q := archiveReviewQuery(f)
	total, err := q.Count(ctx)
	if err != nil {
		return nil, 0, err
	}
	rows, err := q.OrderByDesc("id").ForPage(page, limit).Get[ArchiveRow](ctx)
	return rows, total, err
}

func ListArchiveReviews(ctx context.Context, f ReviewFilter) ([]ArchiveRow, error) {
	return archiveReviewQuery(f).OrderByDesc("id").Get[ArchiveRow](ctx)
}

func FindActiveReview(ctx context.Context, id int64) (*ReviewRow, error) {
	row, err := db.Table(TableReview).WhereNull("deleted_at").WhereEq("id", id).First[ReviewRow](ctx)
	if err != nil {
		return nil, err
	}
	return &row, nil
}

func FindArchiveReview(ctx context.Context, id int64) (*ArchiveRow, error) {
	row, err := db.Table(TableReviewArchive).WhereNull("deleted_at").WhereEq("id", id).First[ArchiveRow](ctx)
	if err != nil {
		return nil, err
	}
	return &row, nil
}

func CountActiveReviewsByStatus(ctx context.Context, status int64) (int, error) {
	return db.Table(TableReview).WhereNull("deleted_at").WhereEq("status", status).Count(ctx)
}

func CountArchivedReviews(ctx context.Context) (int, error) {
	return db.Table(TableReviewArchive).WhereNull("deleted_at").WhereNotNull("archived_at").Count(ctx)
}

func UpdateReview(ctx context.Context, id int64, values db.Values) (int64, error) {
	return db.Table(TableReview).WhereEq("id", id).Update(ctx, values)
}

func InsertReviewLog(ctx context.Context, values db.Values) error {
	return db.Table(TableReviewLog).Insert(ctx, values)
}

func ExistsArchiveReview(ctx context.Context, id int64) (bool, error) {
	return db.Table(TableReviewArchive).WhereEq("id", id).Exists(ctx)
}

func UpdateArchiveReview(ctx context.Context, id int64, values db.Values) (int64, error) {
	return db.Table(TableReviewArchive).WhereEq("id", id).Update(ctx, values)
}

func InsertArchiveReview(ctx context.Context, values db.Values) error {
	return db.Table(TableReviewArchive).Insert(ctx, values)
}

func LookupReviewerName(ctx context.Context, id int64) string {
	admin, err := db.Table("sys_admin").WhereEq("id", id).First[struct {
		RealName *string `db:"real_name"`
	}](ctx)
	if err != nil {
		return ""
	}
	if admin.RealName == nil {
		return ""
	}
	return *admin.RealName
}

func ListReviewEvents(ctx context.Context, reviewID int64) ([]LogRow, error) {
	return db.Table(TableReviewLog).WhereNull("deleted_at").
		WhereEq("review_id", reviewID).
		OrderBy("created_at").OrderBy("id").
		Get[LogRow](ctx)
}

func PageReviewLogs(ctx context.Context, reviewID, operatorID int64, action string, page, limit int) ([]LogRow, int, error) {
	q := db.Table(TableReviewLog).WhereNull("deleted_at")
	if reviewID > 0 {
		q = q.WhereEq("review_id", reviewID)
	}
	if action != "" {
		q = q.WhereEq("action", action)
	}
	if operatorID > 0 {
		q = q.WhereEq("operator_id", operatorID)
	}
	total, err := q.Count(ctx)
	if err != nil {
		return nil, 0, err
	}
	rows, err := q.OrderByDesc("id").ForPage(page, limit).Get[LogRow](ctx)
	return rows, total, err
}

func FindReviewSnapshots(ctx context.Context, table string, ids []int64) ([]SnapshotRow, error) {
	return db.Table(table).WhereIn("id", ids).Select("id", "extra_data").Get[SnapshotRow](ctx)
}

func ExistsLiveReviewLog(ctx context.Context, id int64) (bool, error) {
	return db.Table(TableReviewLog).WhereNull("deleted_at").WhereEq("id", id).Exists(ctx)
}

func UpdateReviewLogDeletedAt(ctx context.Context, id, now int64) (int64, error) {
	return db.Table(TableReviewLog).WhereEq("id", id).Update(ctx, db.Values{"deleted_at": now})
}

func DeleteOldReviewLogs(ctx context.Context, before int64) (int64, error) {
	return db.Table(TableReviewLog).
		WhereGt("created_at", 0).WhereLt("created_at", before).
		Delete(ctx)
}

var morphTablePattern = regexp.MustCompile(`^[A-Za-z_][A-Za-z0-9_]*$`)

// LoadMorphTarget reads one polymorphic target row by id using a dynamic
// column scan, so plugins can bind any table without host-side struct changes.
// It returns (nil, nil) when the context carries no database connection (e.g.
// pure unit tests) or the target row does not exist.
func LoadMorphTarget(ctx context.Context, table string, id int64) (map[string]any, error) {
	if !morphTablePattern.MatchString(table) || id <= 0 || !hasDatabaseContext(ctx) {
		return nil, nil
	}
	dialect := db.From(ctx).Dialect()
	placeholder := "?"
	if dialect == db.Postgres {
		placeholder = "$1"
	}
	sqlRows, err := db.From(ctx).QueryContext(ctx,
		fmt.Sprintf("SELECT * FROM %s WHERE %s = %s LIMIT 1",
			dialect.Quote(table), dialect.Quote("id"), placeholder), id)
	if err != nil {
		return nil, err
	}
	defer sqlRows.Close()
	columns, err := sqlRows.Columns()
	if err != nil {
		return nil, err
	}
	if !sqlRows.Next() {
		return nil, sqlRows.Err()
	}
	values := make([]any, len(columns))
	dest := make([]any, len(columns))
	for i := range values {
		dest[i] = &values[i]
	}
	if err := sqlRows.Scan(dest...); err != nil {
		return nil, err
	}
	row := make(map[string]any, len(columns))
	for i, col := range columns {
		if raw, ok := values[i].([]byte); ok {
			row[col] = string(raw)
		} else {
			row[col] = values[i]
		}
	}
	return row, nil
}

// hasDatabaseContext guards db.From, which panics without a framework
// application or explicit DB connection in ctx.
func hasDatabaseContext(ctx context.Context) (ok bool) {
	if ctx == nil {
		return false
	}
	defer func() {
		if recover() != nil {
			ok = false
		}
	}()
	_ = db.From(ctx)
	return true
}
