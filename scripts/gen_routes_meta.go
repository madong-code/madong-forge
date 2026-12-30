package main

import (
	"encoding/json"
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
)

type entry struct {
	Method string `json:"method"`
	Path   string `json:"path"`
	Code   string `json:"code"`
}

func strLit(e ast.Expr) string {
	lit, ok := e.(*ast.BasicLit)
	if !ok || lit.Kind != token.STRING {
		return ""
	}
	v, err := strconv.Unquote(lit.Value)
	if err != nil {
		return ""
	}
	return v
}

func permCodes(call *ast.CallExpr) []string {
	sel, ok := call.Fun.(*ast.SelectorExpr)
	if !ok || sel.Sel.Name != "Middleware" || len(call.Args) != 1 {
		return nil
	}
	comp, ok := call.Args[0].(*ast.CompositeLit)
	if !ok {
		return nil
	}
	tsel, ok := comp.Type.(*ast.SelectorExpr)
	if !ok || tsel.Sel.Name != "Permission" {
		return nil
	}
	for _, elt := range comp.Elts {
		kv, ok := elt.(*ast.KeyValueExpr)
		if !ok {
			continue
		}
		key, ok := kv.Key.(*ast.Ident)
		if !ok || key.Name != "Codes" {
			continue
		}
		slice, ok := kv.Value.(*ast.CompositeLit)
		if !ok {
			continue
		}
		var codes []string
		for _, item := range slice.Elts {
			if c := strLit(item); c != "" {
				codes = append(codes, c)
			}
		}
		return codes
	}
	return nil
}

func routeCall(expr ast.Expr) (string, string, bool) {
	for depth := 0; depth < 6 && expr != nil; depth++ {
		call, ok := expr.(*ast.CallExpr)
		if !ok {
			return "", "", false
		}
		sel, ok := call.Fun.(*ast.SelectorExpr)
		if !ok {
			return "", "", false
		}
		method := strings.ToUpper(sel.Sel.Name)
		switch method {
		case "GET", "POST", "PUT", "PATCH", "DELETE":
			if len(call.Args) >= 2 {
				if path := strLit(call.Args[0]); path != "" {
					return method, path, true
				}
			}
		}
		expr = sel.X
	}
	return "", "", false
}

func main() {
	// Run from the backend root; scans every domain route file under
	// apps/admin/routes and writes the embedded catalog JSON beside them.
	srcDir := filepath.Join("apps", "admin", "routes")
	files, err := filepath.Glob(filepath.Join(srcDir, "*.go"))
	if err != nil {
		panic(err)
	}
	sort.Strings(files)

	fset := token.NewFileSet()
	var out []entry
	for _, src := range files {
		if strings.HasSuffix(src, "_test.go") {
			continue
		}
		file, err := parser.ParseFile(fset, src, nil, 0)
		if err != nil {
			panic(err)
		}
		ast.Inspect(file, func(n ast.Node) bool {
			call, ok := n.(*ast.CallExpr)
			if !ok {
				return true
			}
			codes := permCodes(call)
			if len(codes) == 0 {
				return true
			}
			sel := call.Fun.(*ast.SelectorExpr)
			method, path, ok := routeCall(sel.X)
			if !ok {
				return true
			}
			for _, code := range codes {
				out = append(out, entry{Method: method, Path: "/adminapi" + path, Code: code})
			}
			return true
		})
	}
	if out == nil {
		out = []entry{}
	}
	data, err := json.MarshalIndent(out, "", "  ")
	if err != nil {
		panic(err)
	}
	dst := filepath.Join(srcDir, "routes_meta.json")
	if err := os.WriteFile(dst, append(data, '\n'), 0o644); err != nil {
		panic(err)
	}
	fmt.Println("generated", len(out), "entries")
}
