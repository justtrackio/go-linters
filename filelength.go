package linters

import (
	"fmt"
	"go/ast"

	"github.com/golangci/plugin-module-register/register"
	"golang.org/x/tools/go/analysis"
)

func init() {
	register.Plugin("filelength", NewFileLength)
}

type fileLengthSettings struct {
	MaxLines *int `json:"max-lines"`
}

// FileLengthPlugin requires large files to be split by responsibility.
type FileLengthPlugin struct {
	maxLines int
}

func NewFileLength(rawSettings any) (register.LinterPlugin, error) {
	var err error
	var settings fileLengthSettings

	if settings, err = register.DecodeSettings[fileLengthSettings](rawSettings); err != nil {
		return nil, fmt.Errorf("filelength: %w", err)
	}

	maxLines := 1000
	if settings.MaxLines != nil {
		maxLines = *settings.MaxLines
	}

	if maxLines <= 0 {
		return nil, fmt.Errorf("filelength: max-lines must be greater than zero")
	}

	return &FileLengthPlugin{maxLines: maxLines}, nil
}

func (*FileLengthPlugin) GetLoadMode() string {
	return register.LoadModeSyntax
}

func (p *FileLengthPlugin) BuildAnalyzers() ([]*analysis.Analyzer, error) {
	return []*analysis.Analyzer{{
		Name: "filelength",
		Doc:  "reports files over the line limit with guidance to split by responsibility",
		Run:  p.runFileLength,
	}}, nil
}

func (p *FileLengthPlugin) runFileLength(pass *analysis.Pass) (any, error) {
	for _, file := range pass.Files {
		if ast.IsGenerated(file) {
			continue
		}

		lines := pass.Fset.File(file.Pos()).LineCount()
		if lines > p.maxLines {
			pass.Reportf(file.Package, "file has %d lines (limit %d); split by domain responsibility; "+
				"split large receivers into single-receiver files when their estimated merged size exceeds methodfilecheck max-merged-lines; "+
				"otherwise keep each type and its methods in one file; preserve behavior and update callers; "+
				"avoid arbitrary file chunks, forwarding-only wrappers, and lint suppressions", lines, p.maxLines)
		}
	}

	return nil, nil
}
