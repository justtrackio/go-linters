package structliteral

type Text struct {
    Value string
    Other int
}

var ShortTest = Pair{A: 1, B: 2}
var ShortPositionalTest = Pair{1, 2}
var EmptyTest = Pair{}
var CommentTest = Pair{A: 1, /* A long explanatory comment is not an initialized field and must not affect the expression limit. */ B: 2}
var AlreadyVertical = Text{
    Value: "xxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxx",
    Other: 1,
}

func NewTextFixture() Text {
    return Text{
        Value: "xxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxx",
        Other: 2,
    }
}

var RawText = Text{Value: `a multiline
raw value`}
var UnicodeText = Text{Value: "éééééééééééééééééééééééééééééééééééééééééééééééééééééééééééééééééééééééééééééééé"}
var CallbackTest = struct {
    F func() int
    N int
}{F: func() int { return 1 }, N: 2}
var CompositeValues = map[string][]Pair{"one": {{A: 1, B: 2}}}

var Boundary = Text{Value: "xxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxx"}
var OverBoundary = Text{Value: "xxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxx"} // want "long test struct literal: use a constructor"
var RawBoundary = Text{Value: `xxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxx`} // want "long test struct literal: use a constructor"

var TabBoundary = Text{Value: `	xxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxx`}
var TabOverBoundary = Text{Value: `	xxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxx`} // want "long test struct literal: use a constructor"
var PartiallyPacked = Text{ // want "long test struct literal: use a constructor"
    Value: "xxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxx", Other: 1,
}
