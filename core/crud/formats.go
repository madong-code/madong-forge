// formats.go renders the three non-paginated list shapes the PHP Crud base
// class offers: select options, a slim {name,value,id,pid} tree, and the
// table tree that keeps every row column. The assembly matches the PHP
// madong\helper\Tree output: children always present (empty arrays for
// leaves) and rows whose parent never arrived surface as roots.
package crud

import (
	"bytes"
	"encoding/json"
	"strconv"
)

// formatSelect builds flat {label,value} options; label falls back through
// the row's display name and the id, like the PHP formatSelect chain.
func formatSelect[T any](rows []*T, opts Options[T]) []map[string]any {
	options := make([]map[string]any, 0, len(rows))
	for _, row := range rows {
		id := opts.ID(row)

		label := ""
		if opts.Name != nil {
			label = opts.Name(row)
		}

		if label == "" {
			label = strconv.FormatInt(id, 10)
		}

		options = append(options, map[string]any{
			"label": label,
			"value": strconv.FormatInt(id, 10),
		})
	}

	return options
}

// formatTree builds the slim tree nodes the PHP formatTree emits:
// {name, value, id, pid} with children nested underneath.
func formatTree[T any](rows []*T, opts Options[T]) []map[string]any {
	nodes := make([]map[string]any, 0, len(rows))
	ids := make([]string, len(rows))
	pids := make([]string, len(rows))

	for i, row := range rows {
		id := opts.ID(row)
		ids[i] = strconv.FormatInt(id, 10)

		pids[i] = "0"
		if opts.Pid != nil {
			pids[i] = strconv.FormatInt(opts.Pid(row), 10)
		}

		name := ""
		if opts.Name != nil {
			name = opts.Name(row)
		}

		if name == "" {
			name = ids[i]
		}

		nodes = append(nodes, map[string]any{
			"name":  name,
			"value": ids[i],
			"id":    ids[i],
			"pid":   pids[i],
		})
	}

	return assembleWithIDs(nodes, ids, pids)
}

// formatTableTree keeps every column of each row and attaches children,
// mirroring PHP's Tree($data)->getTree() output.
func formatTableTree[T any](rows []*T, opts Options[T]) []map[string]any {
	nodes := make([]map[string]any, 0, len(rows))
	ids := make([]string, len(rows))
	pids := make([]string, len(rows))

	for i, row := range rows {
		node := rowMap(*row)

		id := opts.ID(row)
		ids[i] = strconv.FormatInt(id, 10)
		node["id"] = ids[i]

		pids[i] = "0"
		if opts.Pid != nil {
			pids[i] = strconv.FormatInt(opts.Pid(row), 10)
		}

		node["pid"] = pids[i]
		nodes = append(nodes, node)
	}

	return assembleWithIDs(nodes, ids, pids)
}

// assembleWithIDs nests nodes by the precomputed id/pid strings (json
// round-trips would lose snowflake precision otherwise) and returns the
// roots; nodes never referenced as a parent surface as roots too.
func assembleWithIDs(nodes []map[string]any, ids, pids []string) []map[string]any {
	buckets := make(map[string][]map[string]any, len(nodes))
	seen := make(map[string]bool, len(nodes))

	for i, node := range nodes {
		seen[ids[i]] = true
		buckets[pids[i]] = append(buckets[pids[i]], node)
	}

	roots := make([]map[string]any, 0, len(nodes))
	for i, node := range nodes {
		children := buckets[ids[i]]
		if children == nil {
			children = []map[string]any{}
		}

		node["children"] = children

		if pids[i] == "0" || !seen[pids[i]] {
			roots = append(roots, node)
		}
	}

	return roots
}

// TreeRow is the minimal identity a generic tree node needs: the id, the
// parent id, and the display name. Standalone tree endpoints (role
// scope-dept, dept tree) collect these instead of full Options.
type TreeRow struct {
	ID   int64
	Pid  int64
	Name string
}

// FormatTreeRows renders TreeRows as the slim {name,value,id,pid} tree the
// PHP formatTree emits, nesting children under their parents.
func FormatTreeRows(rows []TreeRow) []map[string]any {
	nodes := make([]map[string]any, 0, len(rows))
	ids := make([]string, len(rows))
	pids := make([]string, len(rows))

	for i, row := range rows {
		ids[i] = strconv.FormatInt(row.ID, 10)
		pids[i] = strconv.FormatInt(row.Pid, 10)

		name := row.Name
		if name == "" {
			name = ids[i]
		}

		nodes = append(nodes, map[string]any{
			"name":  name,
			"value": ids[i],
			"id":    ids[i],
			"pid":   pids[i],
		})
	}

	return assembleWithIDs(nodes, ids, pids)
}

// rowMap converts one struct row into a JSON-shaped map, preserving big
// numbers as json.Number so snowflake ids survive the round trip.
func rowMap(row any) map[string]any {
	raw, err := json.Marshal(row)
	if err != nil {
		return map[string]any{}
	}

	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.UseNumber()

	var mapped map[string]any
	if dec.Decode(&mapped) != nil {
		return map[string]any{}
	}

	return mapped
}
