package app

import (
	"go/ast"
	"go/parser"
	"go/token"
	"io/fs"
	"maps"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"testing"
	"text/template"
	"text/template/parse"

	"github.com/dinhson22121/qworkflows/internal/platform/i18n"
	"github.com/dinhson22121/qworkflows/internal/platform/web"
)

const repoRoot = "../.."

var verbPattern = regexp.MustCompile(`%[-+# 0]*\d*(\.\d+)?[a-zA-Z]`)

type callSite struct {
	where string
	key   string
	args  int
}

func verbsOf(pattern string) []string {
	return verbPattern.FindAllString(strings.ReplaceAll(pattern, "%%", ""), -1)
}

func loadBundle(t *testing.T) *i18n.Bundle {
	t.Helper()
	bundle, err := i18n.Load()
	if err != nil {
		t.Fatal(err)
	}
	return bundle
}

func TestLocalesHaveTheSameKeysAndPlaceholders(t *testing.T) {
	bundle := loadBundle(t)
	vi, en := bundle.Keys(i18n.VI), bundle.Keys(i18n.EN)
	if !slices.Equal(vi, en) {
		t.Fatalf("vi and en keys differ: only vi %v, only en %v", difference(vi, en), difference(en, vi))
	}
	for _, key := range en {
		viPattern, enPattern := bundle.T(i18n.VI, key), bundle.T(i18n.EN, key)
		if strings.Contains(enPattern, "%[") || strings.Contains(viPattern, "%[") {
			t.Errorf("%s uses indexed verbs; the contract test counts plain verbs only", key)
		}
		if !slices.Equal(verbsOf(viPattern), verbsOf(enPattern)) {
			t.Errorf("%s: vi verbs %v, en verbs %v", key, verbsOf(viPattern), verbsOf(enPattern))
		}
	}
}

func difference(a, b []string) []string {
	var out []string
	for _, item := range a {
		if !slices.Contains(b, item) {
			out = append(out, item)
		}
	}
	return out
}

var clientFormatted = map[string]int{
	"terminal.lines":         1,
	"duration.hours_minutes": 2,
	"duration.minutes":       1,
	"duration.seconds":       1,
	"nav.reading_progress":   1,
}

var reviewedDynamicCalls = map[string]int{
	"internal/agents/api/agent_page.go":             1,
	"internal/app/companion.go":                     1,
	"internal/dashboard/api/format.go":              2,
	"internal/dashboard/api/history_inspector.go":   1,
	"internal/dashboard/api/overview_hub_view.go":   2,
	"internal/dashboard/api/view.go":                1,
	"internal/dashboard/api/workspace_agents.go":    1,
	"internal/dashboard/api/workspace_companion.go": 7,
	"internal/dashboard/api/workspace_console.go":   1,
	"internal/dashboard/api/workspace_graph.go":     1,
	"internal/dashboard/api/workspace_message.go":   1,
	"internal/dashboard/api/workspace_view.go":      3,
	"internal/leadchat/api/page_labels.go":          1,
	"internal/leadchat/api/page_view.go":            2,
	"internal/platform/i18n/format.go":              5,
	"internal/platform/web/page.go":                 3,
}

func TestEveryCallPassesOneValuePerPlaceholder(t *testing.T) {
	bundle := loadBundle(t)
	sites, dynamic := collectGoCalls(t)
	sites = append(sites, collectTemplateCalls(t)...)
	if len(sites) < 100 {
		t.Fatalf("only %d translation calls found; the scanner is not seeing the code", len(sites))
	}
	for _, site := range sites {
		pattern := bundle.T(i18n.EN, site.key)
		if pattern == site.key {
			t.Errorf("%s: key %q is not in the locales", site.where, site.key)
			continue
		}
		want := len(verbsOf(pattern))
		if formatted, ok := clientFormatted[site.key]; ok {
			want, site.args = formatted, formatted
		}
		if want != site.args {
			t.Errorf("%s: %q has %d placeholders, call passes %d values", site.where, site.key, want, site.args)
		}
	}
	if got := dynamicPerFile(dynamic); !maps.Equal(got, reviewedDynamicCalls) {
		t.Errorf("calls with a computed key changed; review them and update reviewedDynamicCalls: got %v", got)
	}
}

func dynamicPerFile(dynamic []string) map[string]int {
	counts := map[string]int{}
	for _, where := range dynamic {
		file := strings.TrimPrefix(where[:strings.Index(where, ":")], repoRoot+"/")
		counts[filepath.ToSlash(file)]++
	}
	return counts
}

func collectGoCalls(t *testing.T) ([]callSite, []string) {
	t.Helper()
	fset := token.NewFileSet()
	files := parseGoFiles(t, fset)
	consts := map[string]string{}
	for _, file := range files {
		for _, decl := range file.Decls {
			gen, ok := decl.(*ast.GenDecl)
			if !ok || gen.Tok != token.CONST {
				continue
			}
			for _, spec := range gen.Specs {
				collectStringConsts(spec.(*ast.ValueSpec), consts)
			}
		}
	}
	var sites []callSite
	var dynamic []string
	for _, file := range files {
		ast.Inspect(file, func(n ast.Node) bool {
			call, ok := n.(*ast.CallExpr)
			if !ok || !isTranslateCall(call.Fun) {
				return true
			}
			where := fset.Position(call.Pos()).String()
			key, ok := keyOf(call.Args[0], consts)
			if !ok || call.Ellipsis.IsValid() {
				dynamic = append(dynamic, where)
				return true
			}
			sites = append(sites, callSite{where: where, key: key, args: len(call.Args) - 1})
			return true
		})
	}
	return sites, dynamic
}

func parseGoFiles(t *testing.T, fset *token.FileSet) []*ast.File {
	t.Helper()
	var files []*ast.File
	for _, dir := range []string{"internal", "cmd"} {
		err := filepath.WalkDir(filepath.Join(repoRoot, dir), func(path string, entry fs.DirEntry, err error) error {
			if err != nil || entry.IsDir() || !strings.HasSuffix(path, ".go") || strings.HasSuffix(path, "_test.go") {
				return err
			}
			file, err := parser.ParseFile(fset, path, nil, 0)
			if err != nil {
				return err
			}
			files = append(files, file)
			return nil
		})
		if err != nil {
			t.Fatal(err)
		}
	}
	return files
}

func collectStringConsts(spec *ast.ValueSpec, consts map[string]string) {
	for i, name := range spec.Names {
		if i >= len(spec.Values) {
			continue
		}
		lit, ok := spec.Values[i].(*ast.BasicLit)
		if !ok || lit.Kind != token.STRING {
			continue
		}
		if value, err := strconv.Unquote(lit.Value); err == nil {
			consts[name.Name] = value
		}
	}
}

func isTranslateCall(fun ast.Expr) bool {
	switch f := fun.(type) {
	case *ast.SelectorExpr:
		return f.Sel.Name == "T"
	case *ast.Ident:
		return f.Name == "translate"
	}
	return false
}

func keyOf(arg ast.Expr, consts map[string]string) (string, bool) {
	switch a := arg.(type) {
	case *ast.BasicLit:
		value, err := strconv.Unquote(a.Value)
		return value, err == nil
	case *ast.Ident:
		value, ok := consts[a.Name]
		return value, ok
	case *ast.SelectorExpr:
		value, ok := consts[a.Sel.Name]
		return value, ok
	}
	return "", false
}

func collectTemplateCalls(t *testing.T) []callSite {
	t.Helper()
	var sites []callSite
	err := fs.WalkDir(web.TemplateFS(), ".", func(name string, entry fs.DirEntry, err error) error {
		if err != nil || entry.IsDir() || !strings.HasSuffix(name, ".html") {
			return err
		}
		raw, err := fs.ReadFile(web.TemplateFS(), name)
		if err != nil {
			return err
		}
		tmpl, err := template.New(name).Parse(string(raw))
		if err != nil {
			return err
		}
		for _, tree := range tmpl.Templates() {
			if tree.Tree != nil {
				sites = append(sites, templateTreeCalls(name, tree.Tree.Root)...)
			}
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	return sites
}

func templateTreeCalls(name string, node parse.Node) []callSite {
	var sites []callSite
	switch n := node.(type) {
	case *parse.ListNode:
		if n == nil {
			return nil
		}
		for _, child := range n.Nodes {
			sites = append(sites, templateTreeCalls(name, child)...)
		}
	case *parse.ActionNode:
		sites = append(sites, pipeCalls(name, n.Pipe)...)
	case *parse.IfNode:
		sites = append(sites, branchCalls(name, n.BranchNode)...)
	case *parse.RangeNode:
		sites = append(sites, branchCalls(name, n.BranchNode)...)
	case *parse.WithNode:
		sites = append(sites, branchCalls(name, n.BranchNode)...)
	}
	return sites
}

func branchCalls(name string, branch parse.BranchNode) []callSite {
	sites := pipeCalls(name, branch.Pipe)
	sites = append(sites, templateTreeCalls(name, branch.List)...)
	if branch.ElseList != nil {
		sites = append(sites, templateTreeCalls(name, branch.ElseList)...)
	}
	return sites
}

func pipeCalls(name string, pipe *parse.PipeNode) []callSite {
	if pipe == nil {
		return nil
	}
	var sites []callSite
	for _, cmd := range pipe.Cmds {
		args := cmd.Args
		if len(args) > 1 && isIdentNamed(args[0], "call") {
			args = args[1:]
		}
		if len(args) < 2 || !isFieldT(args[0]) {
			continue
		}
		key, ok := args[1].(*parse.StringNode)
		if !ok {
			continue
		}
		sites = append(sites, callSite{where: name, key: key.Text, args: len(args) - 2})
	}
	return sites
}

func isIdentNamed(node parse.Node, name string) bool {
	ident, ok := node.(*parse.IdentifierNode)
	return ok && ident.Ident == name
}

func isFieldT(node parse.Node) bool {
	field, ok := node.(*parse.FieldNode)
	return ok && slices.Equal(field.Ident, []string{"T"})
}

func TestTheContractScannerFindsKnownCalls(t *testing.T) {
	sites, _ := collectGoCalls(t)
	found := false
	for _, site := range sites {
		if site.key == "usage.day.model" && site.args == 2 {
			found = true
		}
	}
	if !found {
		t.Fatal("the Go scanner did not find the usage row call with two values")
	}
	if got := len(templateTreeCalls("", nil)); got != 0 {
		t.Fatalf("empty tree produced %d calls", got)
	}
}
