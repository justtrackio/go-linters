package linters

import (
	"fmt"
	"go/ast"
	"go/constant"
	"go/token"
	"go/types"
	"slices"
	"strconv"
	"strings"

	"github.com/golangci/plugin-module-register/register"
	"golang.org/x/tools/go/analysis"
)

func init() { register.Plugin("cfgstruct", NewCfgStruct) }

// CfgStructPlugin groups related Gosoline config options into config structs.
type CfgStructPlugin struct{}

func NewCfgStruct(_ any) (register.LinterPlugin, error) { return &CfgStructPlugin{}, nil }

func (*CfgStructPlugin) GetLoadMode() string { return register.LoadModeTypesInfo }

func (*CfgStructPlugin) BuildAnalyzers() ([]*analysis.Analyzer, error) {
	return []*analysis.Analyzer{{
		Name: "cfgstruct",
		Doc:  "reports related Gosoline config getters that should use a config struct and UnmarshalKey",
		Run:  runCfgStruct,
	}}, nil
}

type cfgStructReceiver struct {
	object types.Object
	fields string
}

type cfgStructGroupKey struct {
	receiver cfgStructReceiver
	root     string
}

type cfgStructGroup struct {
	keys   map[string]bool
	prefix string
	second token.Pos
}

func runCfgStruct(pass *analysis.Pass) (any, error) {
	var diagnostics []analysis.Diagnostic
	for _, file := range pass.Files {
		if ast.IsGenerated(file) {
			continue
		}

		ast.Inspect(file, func(node ast.Node) bool {
			switch fn := node.(type) {
			case *ast.FuncDecl:
				if fn.Body != nil {
					diagnostics = append(diagnostics, checkCfgStructFunction(pass, fn.Body)...)
				}
			case *ast.FuncLit:
				diagnostics = append(diagnostics, checkCfgStructFunction(pass, fn.Body)...)
			}

			return true
		})
	}

	slices.SortFunc(diagnostics, func(a, b analysis.Diagnostic) int {
		return int(a.Pos - b.Pos)
	})

	for _, diagnostic := range diagnostics {
		pass.Report(diagnostic)
	}

	return nil, nil
}

func checkCfgStructFunction(pass *analysis.Pass, body *ast.BlockStmt) []analysis.Diagnostic {
	groups := make(map[cfgStructGroupKey]*cfgStructGroup)
	ast.Inspect(body, func(node ast.Node) bool {
		var call *ast.CallExpr
		var receiver cfgStructReceiver
		var key string
		var ok bool

		if _, ok := node.(*ast.FuncLit); ok {
			return false
		}

		if call, ok = node.(*ast.CallExpr); !ok {
			return true
		}

		if receiver, key, ok = identifyCfgStructCall(pass, call); !ok {
			return true
		}

		lastDot := strings.LastIndexByte(key, '.')

		root, _, _ := strings.Cut(key, ".")
		if root == "" || lastDot < 1 || lastDot == len(key)-1 {
			return true
		}

		groupKey := cfgStructGroupKey{receiver: receiver, root: root}

		group := groups[groupKey]
		if group == nil {
			groups[groupKey] = &cfgStructGroup{
				keys: map[string]bool{key: true}, prefix: key[:lastDot],
			}

			return true
		}

		if group.keys[key] {
			return true
		}

		group.keys[key] = true
		group.prefix = cfgStructCommonPrefix(group.prefix, key[:lastDot])

		if group.second == token.NoPos {
			group.second = call.Pos()
		}

		return true
	})

	var diagnostics []analysis.Diagnostic
	for _, group := range groups {
		if group.second == token.NoPos {
			continue
		}

		diagnostics = append(diagnostics, analysis.Diagnostic{
			Pos: group.second,
			Message: fmt.Sprintf("multiple config getters under %q; use a config struct populated with config.UnmarshalKey(%q, &options)",
				group.prefix, group.prefix),
		})
	}

	return diagnostics
}

func identifyCfgStructCall(pass *analysis.Pass, call *ast.CallExpr) (cfgStructReceiver, string, bool) {
	var selector *ast.SelectorExpr
	var receiver cfgStructReceiver
	var ok bool

	if selector, ok = ast.Unparen(call.Fun).(*ast.SelectorExpr); !ok {
		return cfgStructReceiver{}, "", false
	}

	selection := pass.TypesInfo.Selections[selector]
	if selection == nil || selection.Kind() == types.FieldVal || selection.Obj().Pkg() == nil || selection.Obj().Pkg().Path() != "github.com/justtrackio/gosoline/pkg/cfg" {
		return cfgStructReceiver{}, "", false
	}

	switch selection.Obj().Name() {
	case "Get", "GetBool", "GetDuration", "GetInt", "GetIntSlice", "GetFloat64", "GetMsiSlice", "GetString", "GetStringMap", "GetStringMapString", "GetStringSlice", "GetTime":
	default:
		return cfgStructReceiver{}, "", false
	}

	receiverExpr := selector.X
	keyIndex := 0

	if selection.Kind() == types.MethodExpr {
		receiverExpr = call.Args[0]
		keyIndex = 1
	}

	// Tuple-valued arguments do not expose a constant key as a separate AST argument.
	if len(call.Args) <= keyIndex {
		return cfgStructReceiver{}, "", false
	}

	value := pass.TypesInfo.Types[call.Args[keyIndex]].Value
	if value == nil || value.Kind() != constant.String {
		return cfgStructReceiver{}, "", false
	}

	if receiver, ok = cfgStructReceiverKey(pass, receiverExpr); !ok {
		return cfgStructReceiver{}, "", false
	}

	// Promoted methods and explicit field paths identify the same config value.
	indices := selection.Index()

	if selection.Kind() == types.MethodExpr && types.IsInterface(selection.Recv()) {
		// Interface method expressions can implicitly promote the actual receiver's embedded config.
		_, indices, _ = types.LookupFieldOrMethod(pass.TypesInfo.TypeOf(receiverExpr), true, selection.Obj().Pkg(), selection.Obj().Name())
	}

	for _, index := range indices[:len(indices)-1] {
		receiver.fields += "." + strconv.Itoa(index)
	}

	return receiver, constant.StringVal(value), true
}

func cfgStructReceiverKey(pass *analysis.Pass, expr ast.Expr) (cfgStructReceiver, bool) {
	switch expr := ast.Unparen(expr).(type) {
	case *ast.Ident:
		object := pass.TypesInfo.ObjectOf(expr)
		_, ok := object.(*types.Var)

		return cfgStructReceiver{object: object}, ok
	case *ast.StarExpr:
		return cfgStructReceiverKey(pass, expr.X)
	case *ast.SelectorExpr:
		selection := pass.TypesInfo.Selections[expr]
		if selection == nil {
			object := pass.TypesInfo.ObjectOf(expr.Sel)
			_, ok := object.(*types.Var)

			return cfgStructReceiver{object: object}, ok
		}

		if selection.Kind() != types.FieldVal {
			return cfgStructReceiver{}, false
		}

		receiver, ok := cfgStructReceiverKey(pass, expr.X)
		if !ok {
			return cfgStructReceiver{}, false
		}

		for _, index := range selection.Index() {
			receiver.fields += "." + strconv.Itoa(index)
		}

		return receiver, true
	default:
		// shortcut: only stable variable/field paths are grouped; no alias or dataflow analysis.
		return cfgStructReceiver{}, false
	}
}

func cfgStructCommonPrefix(prefix, parent string) string {
	for prefix != parent && !strings.HasPrefix(parent, prefix+".") {
		dot := strings.LastIndexByte(prefix, '.')
		if dot < 0 {
			return ""
		}

		prefix = prefix[:dot]
	}

	return prefix
}
