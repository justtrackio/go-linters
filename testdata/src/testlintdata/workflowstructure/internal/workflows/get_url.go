package workflows

import ctx "context"

type Source interface{ URL() string }
type FetchURL = GetURL
type options struct{}

type GetURL struct{ source Source }

func NewGetURL(source Source) (*GetURL, error)         { return &GetURL{source}, nil }
func NewGetURLWithSource(source Source) GetURL         { return GetURL{source} }
func (w *GetURL) Execute(c ctx.Context, id int) string { return w.url() }
func (w *GetURL) url() string                          { return w.source.URL() }
func (w *GetURL) Preview() string                      { return w.url() } // want "only Execute"
func Lookup() string                                   { return "" }      // want "exported function"
