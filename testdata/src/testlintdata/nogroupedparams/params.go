package nogroupedparams

func Open(editor, path string) {} // want "grouped parameters: declare a separate type for each parameter"

type Service struct{}

func (Service) Open(editor, path string) {} // want "grouped parameters: declare a separate type for each parameter"

var Closure = func(editor, path string) {} // want "grouped parameters: declare a separate type for each parameter"

type Opener interface {
	Open(editor, path string) // want "grouped parameters: declare a separate type for each parameter"
}

type Callback func(editor, path string) // want "grouped parameters: declare a separate type for each parameter"

type Callbacks struct {
	Open func(editor, path string) // want "grouped parameters: declare a separate type for each parameter"
}

func Nested(callback func(editor, path string)) {} // want "grouped parameters: declare a separate type for each parameter"

func Multiline(
	editor, // want "grouped parameters: declare a separate type for each parameter"
	path string,
) {
}

func Multiple(a, b int, c, d string) {} // want "grouped parameters: declare a separate type for each parameter" "grouped parameters: declare a separate type for each parameter"

func Blanks(_, _ string) {} // want "grouped parameters: declare a separate type for each parameter"

func Generic[T any](a, b T) {} // want "grouped parameters: declare a separate type for each parameter"

func Explicit(editor string, path string)     {}
func Empty()                                  {}
func Unnamed(string, string)                  {}
func Variadic(editor string, paths ...string) {}
func Results() (editor, path string)          { return "", "" }
func TypeParameters[A, B any](a A, b B)       {}

type UnnamedCallback func(string, string)

type Fields struct {
	Editor, Path string
}
