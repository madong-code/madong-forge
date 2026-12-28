// Package tree assembles flat rows into a parent-child tree, keeping the
// input order at every level. Used for menus, departments, folders, and
// plugin menu injection.
package tree

// Build nests items under their parents and returns the roots. idOf and
// pidOf extract the row's identity and its parent's; attach stores the
// children slice on a row (rows without children get nil).
func Build[T any](items []*T, idOf func(*T) string, pidOf func(*T) string, attach func(*T, []*T)) []*T {
	buckets := make(map[string][]*T, len(items))
	for _, item := range items {
		if item == nil {
			continue
		}

		buckets[pidOf(item)] = append(buckets[pidOf(item)], item)
	}

	// Roots are rows without a parent, or with a parent that never
	// arrived (orphans); both keep their input order.
	seen := make(map[string]bool, len(items))
	for _, item := range items {
		if item != nil {
			seen[idOf(item)] = true
		}
	}

	roots := make([]*T, 0)
	for _, item := range items {
		if item == nil {
			continue
		}

		if parent := pidOf(item); parent == "" || !seen[parent] {
			roots = append(roots, item)
		}

		attach(item, buckets[idOf(item)])
	}

	return roots
}
