//go:build ignore

package rules

import (
	"strings"

	"github.com/quasilyte/go-ruleguard/dsl"
	"github.com/quasilyte/go-ruleguard/dsl/types"
)

// A leading * after parentheses and trivia is either a pointer type or a dereference.
// A dereference is addressable, so the receiver filter can distinguish the two.
const leadingStar = `(?s)^(?:\s|\(|/\*.*?\*/|//[^\n]*\n)*\*`

func isPingcapError(ctx *dsl.VarFilterContext) bool {
	want := ctx.GetType("github.com/pingcap/errors.Error")
	return types.Identical(ctx.Type, want) || types.Identical(ctx.Type, types.NewPointer(want))
}

// A single argument expression can return both the receiver and template arguments.
func isMultiValue(ctx *dsl.VarFilterContext) bool {
	return strings.HasPrefix(ctx.Type.String(), "(")
}

func genWithStackByCauseArgs(m dsl.Matcher) {
	const message = "Use GenWithStackByArgs for template arguments. Call GenWithStackByCause() with no arguments to render a wrapped cause."
	m.Match(
		`$recv.GenWithStackByCause($_, $_, $*_)`,
		`$recv.GenWithStackByCause($_, $_...)`,
		`$recv.GenWithStackByCause($_...)`,
	).
		Where(m["recv"].Filter(isPingcapError)).
		Report(message)
	m.Match(`$recv.GenWithStackByCause($arg)`).
		Where(m["recv"].Filter(isPingcapError) &&
			(m["arg"].Filter(isMultiValue) ||
				!m["recv"].Object.Is("TypeName") && (m["recv"].Addressable || !m["recv"].Text.Matches(leadingStar)))).
		Report(message)
}

func fastGenWithCauseArgs(m dsl.Matcher) {
	const message = "Use FastGenByArgs for template arguments. Call FastGenWithCause() with no arguments to render a wrapped cause."
	m.Match(
		`$recv.FastGenWithCause($_, $_, $*_)`,
		`$recv.FastGenWithCause($_, $_...)`,
		`$recv.FastGenWithCause($_...)`,
	).
		Where(m["recv"].Filter(isPingcapError)).
		Report(message)
	m.Match(`$recv.FastGenWithCause($arg)`).
		Where(m["recv"].Filter(isPingcapError) &&
			(m["arg"].Filter(isMultiValue) ||
				!m["recv"].Object.Is("TypeName") && (m["recv"].Addressable || !m["recv"].Text.Matches(leadingStar)))).
		Report(message)
}
