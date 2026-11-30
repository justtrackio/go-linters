package linters

import (
	"fmt"

	"github.com/golangci/plugin-module-register/register"
	"golang.org/x/tools/go/analysis"
)

func init() {
	register.Plugin("justtrack", NewJustTrack)
}

type justTrackSettings struct {
	MultilineLiteral  multilineLiteralSettings  `json:"multilineliteral"`
	MultilineCallArgs multilineCallArgsSettings `json:"multilinecallargs"`
	FileLength        fileLengthSettings        `json:"filelength"`
	MethodFileCheck   methodFileSettings        `json:"methodfilecheck"`
}

type JustTrackPlugin struct {
	multilineLiteralSettings  multilineLiteralSettings
	multilineCallArgsSettings multilineCallArgsSettings
	fileLengthSettings        fileLengthSettings
	methodFileSettings        methodFileSettings
}

func NewJustTrack(rawSettings any) (register.LinterPlugin, error) {
	var err error
	var settings justTrackSettings

	if settings, err = register.DecodeSettings[justTrackSettings](rawSettings); err != nil {
		return nil, fmt.Errorf("justtrack: %w", err)
	}

	if _, err = NewFileLength(settings.FileLength); err != nil {
		return nil, err
	}

	if _, err = NewMethodFileCheck(settings.MethodFileCheck); err != nil {
		return nil, err
	}

	if _, err = NewMultilineLiteral(settings.MultilineLiteral); err != nil {
		return nil, err
	}

	if _, err = NewMultilineCallArgs(settings.MultilineCallArgs); err != nil {
		return nil, err
	}

	return &JustTrackPlugin{
		fileLengthSettings:        settings.FileLength,
		methodFileSettings:        settings.MethodFileCheck,
		multilineLiteralSettings:  settings.MultilineLiteral,
		multilineCallArgsSettings: settings.MultilineCallArgs,
	}, nil
}

func (*JustTrackPlugin) GetLoadMode() string {
	return register.LoadModeTypesInfo
}

func (p *JustTrackPlugin) BuildAnalyzers() ([]*analysis.Analyzer, error) {
	var err error
	var plugin register.LinterPlugin
	var pluginAnalyzers []*analysis.Analyzer

	constructors := []func(any) (register.LinterPlugin, error){
		NewConstLocal,
		func(_ any) (register.LinterPlugin, error) {
			return NewFileLength(p.fileLengthSettings)
		},
		NewNoAnonStruct,
		NewNoGroupedParams,
		NewFuncMethod,
		NewInTest,
		func(_ any) (register.LinterPlugin, error) {
			return NewMethodFileCheck(p.methodFileSettings)
		},
		NewDeclFileCheck,
		NewMultilineBlock,
		func(_ any) (register.LinterPlugin, error) {
			return NewMultilineCallArgs(p.multilineCallArgsSettings)
		},
		NewMultilineIfInit,
		func(_ any) (register.LinterPlugin, error) {
			return NewMultilineLiteral(p.multilineLiteralSettings)
		},
		NewMultilineStringArg,
		NewMethodOrder,
		NewGosoLogger,
		NewVarOrder,
	}
	analyzers := make([]*analysis.Analyzer, 0, len(constructors)+2)

	for _, constructor := range constructors {
		if plugin, err = constructor(nil); err != nil {
			return nil, err
		}

		if pluginAnalyzers, err = plugin.BuildAnalyzers(); err != nil {
			return nil, err
		}

		analyzers = append(analyzers, pluginAnalyzers...)
	}

	plan := newInlineCompilePlanAnalyzer(inlineRule{"iferrinline", checkedError}, inlineRule{"okinline", checkedOk})
	analyzers = append(analyzers, newIfErrInlineAnalyzer(plan), newOkInlineAnalyzer(plan), plan)

	return analyzers, nil
}
