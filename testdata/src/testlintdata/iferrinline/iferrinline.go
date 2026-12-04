package iferrinline

import (
	"errors"

	"testlintdata/iferrinline/widget"
)

func boom() error { return errors.New("x") }

func AlreadyInline() error {
	if err := boom(); err != nil {
		return err
	}
	return nil
}

func ShouldInline() error {
	err := boom() // want "if err can be inlined into the assignment"
	if err != nil {
		return err
	}
	return nil
}

func ErrUsedAfter() error {
	err := boom()
	if err != nil {
		return err
	}
	_ = err
	return nil
}

func NotErrName() error {
	e := boom() // want "if e can be inlined into the assignment"
	if e != nil {
		return e
	}
	return nil
}

func IfHasInitAlready() error {
	if err := boom(); err != nil {
		return err
	}
	return nil
}

func bar() (int, error) { return 0, nil }

func use(int) {}

func wrap(e error) error { return e }

func MultiBlank() error {
	_, err := bar() // want "if err can be inlined into the assignment"
	if err != nil {
		return err
	}
	return nil
}

func MultiCompanionUnusedAfter() error {
	x, err := bar() // want "if err can be inlined into the assignment"
	if err != nil {
		_ = x
		return err
	}
	return nil
}

func MultiCompanionUsedAfter() error {
	x, err := bar() // want "if err can be inlined while keeping x available after the if by changing := to ="
	if err != nil {
		return err
	}
	use(x)
	return nil
}

func RhsUsesOuterBinding() error {
	x := 5
	{
		x, err := barWith(x) // want "if err can be inlined while keeping x available after the if by changing := to =; manual fix required \\(rename x so the right-hand side keeps using its outer binding\\)"
		if err != nil {
			return err
		}
		use(x)
	}
	use(x)
	return nil
}

type fieldHolder struct {
	x int
}

func RhsSelectorField(s fieldHolder) error {
	x, err := barWith(s.x) // want "if err can be inlined while keeping x available after the if by changing := to ="
	if err != nil {
		return err
	}
	use(x)
	return nil
}

func barWith(x int) (int, error) { return x, nil }

func MultiLineCallNotFlagged() error {
	x, err := withCallback(func() int {
		return 42
	})
	if err != nil {
		return err
	}
	use(x)
	return nil
}

func withCallback(fn func() int) (int, error) { return fn(), nil }

func ThreeReturns() error {
	s, ok, err := three() // want "if err can be inlined while keeping s, ok available after the if by changing := to ="
	if err != nil {
		return err
	}
	use2(s, ok)
	return nil
}

func use2(string, bool) {}

func three() (string, bool, error) { return "", false, nil }

func MultiErrReused() error {
	x, err := bar() // want "if err can be inlined while keeping x available after the if by changing := to ="
	if err != nil {
		return err
	}
	err = wrap(err)
	_ = err
	use(x)
	return nil
}

func ConsecutiveErrSites() error {
	a, err := bar() // want "if err can be inlined while keeping a available after the if by changing := to ="
	if err != nil {
		return err
	}
	b, err := bar() // want "if err can be inlined while keeping b available after the if by changing := to ="
	if err != nil {
		return err
	}
	use(a)
	use(b)
	return nil
}

func ExistingVarBlock() error {
	var err error
	var existing int

	a, err := bar() // want "if err can be inlined while keeping a available after the if by changing := to ="
	if err != nil {
		return err
	}
	use(a)
	_ = existing
	return nil
}

type holder struct {
	widget *widget.Service
}

func PackageShadow() (*holder, error) {
	widget, err := widget.New() // want "if err can be inlined while keeping widget available after the if by changing := to =; manual fix required \\(rename widget so the right-hand side can still refer to the widget package\\)"
	if err != nil {
		return nil, err
	}
	return &holder{widget: widget}, nil
}

func ParamShadow(svc *widget.Service) error {
	useService(svc)
	svc, err := widget.With(svc) // want "if err can be inlined while keeping svc available after the if by changing := to ="
	if err != nil {
		return err
	}
	useService(svc)
	return nil
}

func useService(*widget.Service) {}

func ExistingVarBlockReorder() error {
	var x int
	var err error

	a, err := bar() // want "if err can be inlined while keeping a available after the if by changing := to ="
	if err != nil {
		return err
	}
	use(a)
	use(x)
	_ = err
	return nil
}

func NamedReturnErrNestedBlock(items []int) (err error) {
	for _, item := range items {
		a, err := bar() // want "if err can be inlined while keeping a available after the if by changing := to ="
		if err != nil {
			return err
		}
		use(a)
		use(item)
	}
	return
}

func ParamErrNestedBlock(err error) error {
	for i := 0; i < 3; i++ {
		a, err := bar() // want "if err can be inlined while keeping a available after the if by changing := to ="
		if err != nil {
			return err
		}
		use(a)
		use(i)
	}
	return err
}

func AssignErrUsedAfter() error {
	var err error
	err = boom() // want "if err can be inlined into the assignment"
	if err != nil {
		return err
	}
	return err
}

func AssignMultiBlankUsedAfter() error {
	var status int
	var err error
	status, _, _, err = four() // want "if err can be inlined into the assignment"
	if err != nil {
		return wrap(err)
	}
	use(status)
	return err
}

func four() (int, bool, string, error) { return 0, false, "", nil }

func AssignNamedReturn() (status int, err error) {
	status, err = bar() // want "if err can be inlined into the assignment"
	if err != nil {
		return
	}
	return
}

type clientHolder struct{ client widget.Querier }

func PrivateClient() (*clientHolder, error) {
	client, err := widget.ProvideClient() // want "if err can be inlined while keeping client available after the if by changing := to ="
	if err != nil {
		return nil, err
	}
	defer client.Close()
	if err := client.Exec(); err != nil {
		return nil, err
	}
	return &clientHolder{client: client}, nil
}

func PrivateWithoutInterface() error {
	value, err := widget.NewPrivate() // want "if err can be inlined while keeping value available after the if by changing := to ="
	if err != nil {
		return err
	}
	_ = value
	return nil
}
