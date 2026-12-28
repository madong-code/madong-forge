package tree_test

import (
	"madong/core/foundation/tree"
	"reflect"
	"testing"
)

type node struct {
	ID       string
	Parent   string
	Children []*node
}

func ids(nodes []*node) []string {
	out := make([]string, 0, len(nodes))
	for _, item := range nodes {
		out = append(out, item.ID)
	}

	return out
}

func buildTree(items []*node) []*node {
	return tree.Build(items,
		func(n *node) string { return n.ID },
		func(n *node) string { return n.Parent },
		func(n *node, children []*node) { n.Children = children },
	)
}

func TestBuildNestsRowsKeepingInputOrder(t *testing.T) {
	items := []*node{
		{ID: "1"},
		{ID: "1-2", Parent: "1"},
		{ID: "1-1", Parent: "1"},
		{ID: "1-1-a", Parent: "1-1"},
		{ID: "2"},
	}

	roots := buildTree(items)

	if got := ids(roots); !reflect.DeepEqual(got, []string{"1", "2"}) {
		t.Fatalf("roots = %v, want [1 2]", got)
	}

	first := roots[0]
	if got := ids(first.Children); !reflect.DeepEqual(got, []string{"1-2", "1-1"}) {
		t.Fatalf("children of 1 = %v, want input order [1-2 1-1]", got)
	}

	if got := ids(first.Children[1].Children); !reflect.DeepEqual(got, []string{"1-1-a"}) {
		t.Fatalf("children of 1-1 = %v, want [1-1-a]", got)
	}

	if roots[1].Children != nil {
		t.Fatalf("childless rows must keep nil children, got %v", roots[1].Children)
	}
}

func TestBuildPromotesOrphansToRoots(t *testing.T) {
	items := []*node{
		{ID: "child", Parent: "missing-parent"},
		{ID: "root"},
	}

	roots := buildTree(items)

	if got := ids(roots); !reflect.DeepEqual(got, []string{"child", "root"}) {
		t.Fatalf("roots = %v, orphans must surface as roots", got)
	}
}

func TestBuildSkipsNilRows(t *testing.T) {
	items := []*node{nil, {ID: "root"}, nil}

	roots := buildTree(items)

	if got := ids(roots); !reflect.DeepEqual(got, []string{"root"}) {
		t.Fatalf("roots = %v, nil rows must be skipped", got)
	}
}
