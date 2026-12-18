// Command identity supplies structural context for quality scanner findings.
package main

import (
	"bytes"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"go/ast"
	"go/format"
	"go/parser"
	"go/token"
	"os"
	"strconv"
	"strings"
)

type request struct {
	Path                string
	Line, Column        int
	Tool, Rule, Message string
}
type identity struct {
	Scope, Source, Context, FunctionHash string
	Ambiguous                            bool
}

func render(fset *token.FileSet, node any) string {
	var b bytes.Buffer
	if err := format.Node(&b, fset, node); err != nil {
		panic(err)
	}
	return b.String()
}
func identify(r request) (identity, error) {
	fset := token.NewFileSet()
	f, err := parser.ParseFile(fset, r.Path, nil, parser.ParseComments)
	if err != nil {
		return identity{}, err
	}
	file := fset.File(f.Pos())
	if r.Line < 1 || r.Line > file.LineCount() || r.Column < 1 {
		return identity{}, fmt.Errorf("invalid location %s:%d:%d", r.Path, r.Line, r.Column)
	}
	start := file.LineStart(r.Line)
	// nestif emits column 1 even for indented if statements. Resolve the
	// actual AST node on the reported line before examining its ancestry.
	if r.Rule == "nestif" && r.Column == 1 {
		var matches []*ast.IfStmt
		ast.Inspect(f, func(n ast.Node) bool {
			if v, ok := n.(*ast.IfStmt); ok && fset.Position(v.Pos()).Line == r.Line {
				matches = append(matches, v)
			}
			return true
		})
		if len(matches) > 1 {
			// Match the diagnostic's displayed condition when multiple ifs
			// share a line. Ambiguity fails closed rather than suppressing a
			// finding under a different block's identity.
			var selected []*ast.IfStmt
			for _, v := range matches {
				header := "if "
				if v.Init != nil {
					header += render(fset, v.Init) + "; "
				}
				header += render(fset, v.Cond)
				if strings.HasPrefix(r.Message, "`"+header+"`") {
					selected = append(selected, v)
				}
			}
			matches = selected
		}
		if len(matches) != 1 {
			return identity{}, fmt.Errorf("cannot uniquely resolve nestif at %s:%d", r.Path, r.Line)
		}
		r.Column = fset.Position(matches[0].Pos()).Column
	}
	// Columns are byte-based, as are Go token positions.
	pos := start + token.Pos(r.Column-1)
	if pos > f.End() {
		return identity{}, fmt.Errorf("invalid column in %s:%d", r.Path, r.Line)
	}
	out := identity{Scope: "package"}
	var call *ast.CallExpr
	var ifstmt *ast.IfStmt
	var stmt ast.Stmt
	var fnDecl *ast.FuncDecl
	var stack []ast.Node
	var ancestors []ast.Node
	ast.Inspect(f, func(n ast.Node) bool {
		if n == nil {
			stack = stack[:len(stack)-1]
			return false
		}
		if pos < n.Pos() || pos > n.End() {
			return false
		}
		stack = append(stack, n)
		ancestors = append([]ast.Node(nil), stack...)
		if fn, ok := n.(*ast.FuncDecl); ok {
			fnDecl = fn
			out.Scope = fn.Name.Name
			if fn.Recv != nil {
				out.Scope = render(fset, fn.Recv.List[0].Type) + "." + out.Scope
			}
		}
		if condition, ok := n.(*ast.IfStmt); ok {
			ifstmt = condition
		}
		if s, ok := n.(ast.Stmt); ok {
			stmt = s
		}
		if c, ok := n.(*ast.CallExpr); ok {
			call = c
		}
		return true
	})
	if r.Rule == "G115" && call == nil {
		return identity{}, fmt.Errorf("no conversion expression at %s:%d:%d", r.Path, r.Line, r.Column)
	}
	// Security scanners report expression positions, including the opening
	// parenthesis of a call. Capture the complete expression, including lines.
	if r.Rule == "nestif" && ifstmt != nil {
		out.Source = render(fset, ifstmt.Cond)
	} else if r.Tool == "gosec" && call != nil {
		out.Source = render(fset, call)
	} else if stmt != nil {
		out.Source = render(fset, stmt)
	} else {
		// Function-level diagnostics should survive edits to their bodies.
		source, err := os.ReadFile(r.Path)
		if err != nil {
			return out, err
		}
		lines := bytes.Split(source, []byte("\n"))
		out.Source = string(bytes.TrimSpace(lines[r.Line-1]))
	}

	// Include the containing statement and the semantic control-flow path.
	// This distinguishes identical conversions in different branches without
	// depending on source line numbers or unrelated adjacent statements.
	var context []string
	for _, n := range ancestors {
		switch v := n.(type) {
		case *ast.IfStmt:
			branch := "then"
			if v.Else != nil && pos >= v.Else.Pos() && pos <= v.Else.End() {
				branch = "else"
			}
			context = append(context, "if "+render(fset, v.Cond)+"/"+branch)
		case *ast.RangeStmt:
			context = append(context, "range "+render(fset, v.X))
		case *ast.ForStmt:
			if v.Cond != nil {
				context = append(context, "for "+render(fset, v.Cond))
			} else {
				context = append(context, "for")
			}
		case *ast.CaseClause:
			labels := []string{}
			for _, e := range v.List {
				labels = append(labels, render(fset, e))
			}
			context = append(context, "case "+strings.Join(labels, ","))
		}
	}
	// nestif's own condition is already its source identity; only ancestors
	// matter. Complexity identities are handled independently by the caller.
	if r.Rule == "nestif" && ifstmt != nil && len(context) > 0 {
		context = context[:len(context)-1]
	}
	if stmt != nil && r.Rule != "nestif" && r.Rule != "gocyclo" {
		rendered := render(fset, stmt)
		context = append(context, "stmt "+rendered)
		// Identical statements within one function have no stable local
		// identity. Conservatively pin the function if any are duplicated.
		if fnDecl != nil && fnDecl.Body != nil {
			matches := 0
			ast.Inspect(fnDecl.Body, func(n ast.Node) bool {
				if candidate, ok := n.(ast.Stmt); ok && render(fset, candidate) == rendered {
					matches++
				}
				return true
			})
			if matches > 1 {
				out.Ambiguous = true
			}
		}
	}
	if r.Tool == "gosec" {
		// Earlier sibling statements may change a finding's safety (for
		// example, moving a conversion before an early-return range check).
		// Bind to the ordered prefix at every enclosing block/case. This is
		// intentionally conservative: edits to earlier code require review.
		var preceding []string
		addPrefix := func(body []ast.Stmt) {
			for _, before := range body {
				if before.End() > pos {
					break
				}
				preceding = append(preceding, render(fset, before))
			}
		}
		for _, n := range ancestors {
			switch v := n.(type) {
			case *ast.BlockStmt:
				addPrefix(v.List)
			case *ast.CaseClause:
				addPrefix(v.Body)
			case *ast.CommClause:
				addPrefix(v.Body)
			}
		}
		sum := sha256.Sum256([]byte(strings.Join(preceding, "\x00")))
		context = append(context, fmt.Sprintf("preceding %x", sum))
	}
	out.Context = strings.Join(context, " | ")
	if fnDecl != nil && fnDecl.Body != nil {
		sum := sha256.Sum256([]byte(render(fset, fnDecl.Body)))
		out.FunctionHash = fmt.Sprintf("%x", sum)
	}
	return out, nil
}
func main() {
	var req []request
	if err := json.NewDecoder(os.Stdin).Decode(&req); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	results := make([]identity, 0, len(req))
	for _, r := range req {
		v, err := identify(r)
		if err != nil {
			fmt.Fprintln(os.Stderr, strconv.Quote(r.Path), err)
			os.Exit(1)
		}
		results = append(results, v)
	}
	if err := json.NewEncoder(os.Stdout).Encode(results); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}
