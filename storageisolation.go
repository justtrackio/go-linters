package linters

import (
	"go/ast"
	"go/types"
	"strings"

	"github.com/golangci/plugin-module-register/register"
	"golang.org/x/tools/go/analysis"
)

const (
	sqlcPackage = "github.com/gosoline-project/sqlc"
	sqlrPackage = "github.com/gosoline-project/sqlr"
)

func init() {
	register.Plugin("storageisolation", NewStorageIsolation)
}

// StorageIsolationPlugin keeps database operations in repositories.
type StorageIsolationPlugin struct{}

func NewStorageIsolation(_ any) (register.LinterPlugin, error) {
	return &StorageIsolationPlugin{}, nil
}

func (*StorageIsolationPlugin) GetLoadMode() string {
	return register.LoadModeTypesInfo
}

func (p *StorageIsolationPlugin) BuildAnalyzers() ([]*analysis.Analyzer, error) {
	return []*analysis.Analyzer{{
		Name: "storageisolation",
		Doc:  "reports database operations and query construction outside repositories",
		Run:  p.run,
	}}, nil
}

func (p *StorageIsolationPlugin) run(pass *analysis.Pass) (any, error) {
	_, path := internalPackage(pass)
	layer, _, _ := strings.Cut(path, "/")

	if layer == "repositories" || layerImports[layer] == nil {
		return nil, nil
	}

	for _, file := range pass.Files {
		if !productionFile(pass, file) {
			continue
		}

		ast.Inspect(file, func(node ast.Node) bool {
			switch expr := node.(type) {
			case *ast.CallExpr:
				if !p.operation(calledFunc(pass, expr.Fun)) {
					return true
				}
			case *ast.CompositeLit:
				if !p.query(pass.TypesInfo.TypeOf(expr)) {
					return true
				}
			default:
				return true
			}

			pass.Reportf(node.Pos(), "%s must not perform database operations; move the query or transaction into a repository", layer)

			return false // Report a fluent query once, not once per chained call.
		})
	}

	return nil, nil
}

func (p *StorageIsolationPlugin) operation(fn *types.Func) bool {
	if fn == nil || fn.Pkg() == nil {
		return false
	}

	sig := fn.Signature()

	pkg := fn.Pkg().Path()
	if (pkg == sqlcPackage || pkg == sqlrPackage) && sig.Results().Len() > 0 && p.query(sig.Results().At(0).Type()) {
		return true
	}

	if sig.Recv() == nil {
		return false
	}

	recv := namedTypeObject(sig.Recv().Type())
	if recv == nil || fn.Name() == "Close" || !storageType(recv.Type()) {
		return false
	}

	if pkg == "database/sql/driver" {
		return true
	}

	switch recv.Name() {
	case "DB":
		return !strings.HasPrefix(fn.Name(), "Set") && fn.Name() != "Driver" && fn.Name() != "Stats" && fn.Name() != "SQLDB"
	case "Conn", "Tx", "Stmt", "Row", "Rows", "Result", "Client", "Querier", "client", "baseQuerier", "Repository", "RepositoryTx":
		return true
	default:
		return p.query(recv.Type())
	}
}

func (*StorageIsolationPlugin) query(t types.Type) bool {
	obj := namedTypeObject(t)
	if obj == nil || obj.Pkg() == nil {
		return false
	}

	name := obj.Name()
	switch obj.Pkg().Path() {
	case sqlcPackage:
		switch name {
		case "Expression", "Eq", "Assignment", "JoinClause", "JoinBuilder", "JoinBuilderG":
			return true
		}

		return strings.HasSuffix(strings.TrimSuffix(name, "G"), "QueryBuilder") || strings.HasPrefix(name, "Prepared") || strings.HasPrefix(name, "Sqler")
	case sqlrPackage:
		return strings.HasPrefix(name, "QueryBuilder")
	default:
		return false
	}
}

// storageType checks a direct contract type. The caller walks pointers and containers.
func storageType(t types.Type) bool {
	named, _ := types.Unalias(t).(*types.Named)
	if named == nil || named.Obj().Pkg() == nil {
		return false
	}

	name := named.Obj().Name()
	switch named.Obj().Pkg().Path() {
	case "database/sql":
		return true
	case "database/sql/driver":
		switch name {
		case "Tx", "TxOptions", "Conn", "ConnBeginTx", "ConnPrepareContext", "Stmt", "StmtExecContext", "StmtQueryContext", "Execer", "ExecerContext", "Queryer", "QueryerContext", "Rows", "Result":
			return true
		}

		return false
	case sqlcPackage:
		return name != "JSON" && name != "Nullable" && name != "NonNullable" && name != "Metadata"
	case sqlrPackage:
		return strings.HasPrefix(name, "QueryBuilder") || name == "Repository" || name == "RepositoryTx" || name == "TTx" || name == "Settings"
	default:
		return false
	}
}
