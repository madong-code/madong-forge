// Dept helpers shared by the system-domain handlers (the PHP
// DeptDao::getChildIdsIncludingSelf recursion).
package admin

import (
	"context"
	"go.laravel.com/db"
)

// DeptChildIDs walks the sys_dept tree downward from deptID, returning the
// id itself plus every descendant id (deduplicated), skipping soft-deleted
// rows the way the Eloquent SoftDeletes trait does.
func DeptChildIDs(ctx context.Context, deptID int64) ([]int64, error) {
	out := []int64{}
	if deptID <= 0 {
		return out, nil
	}

	seen := map[int64]bool{deptID: true}
	out = append(out, deptID)

	frontier := []int64{deptID}
	for len(frontier) > 0 {
		children, err := db.Table("sys_dept").
			WhereIn("pid", frontier).
			WhereNull("deleted_at").
			Pluck[int64](ctx, "id")
		if err != nil {
			return out, err
		}

		next := make([]int64, 0, len(children))
		for _, id := range children {
			if seen[id] {
				continue
			}

			seen[id] = true
			out = append(out, id)
			next = append(next, id)
		}

		frontier = next
	}

	return out, nil
}
