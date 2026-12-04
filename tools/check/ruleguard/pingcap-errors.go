//go:build ignore

package rules

import (
	"github.com/quasilyte/go-ruleguard/dsl"
	"github.com/quasilyte/go-ruleguard/dsl/types"
)

func isPingcapError(ctx *dsl.VarFilterContext) bool {
	want := ctx.GetType("github.com/pingcap/errors.Error")
	return types.Identical(ctx.Type, want) || types.Identical(ctx.Type, types.NewPointer(want))
}

func genWithStackByCauseArgs(m dsl.Matcher) {
	m.Match(
		`$recv.GenWithStackByCause($_, $*_)`,
		`$recv.GenWithStackByCause($_...)`,
	).
		Where(m["recv"].Filter(isPingcapError)).
		Report("Use GenWithStackByArgs for template arguments. Call GenWithStackByCause() with no arguments to render a wrapped cause.")
}

func fastGenWithCauseArgs(m dsl.Matcher) {
	m.Match(
		`$recv.FastGenWithCause($_, $*_)`,
		`$recv.FastGenWithCause($_...)`,
	).
		Where(m["recv"].Filter(isPingcapError)).
		Report("Use FastGenByArgs for template arguments. Call FastGenWithCause() with no arguments to render a wrapped cause.")
}
