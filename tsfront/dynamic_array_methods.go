package tsfront

import (
	"github.com/oisee/abapiti/internal/tsgo/ast"

	"github.com/oisee/abapiti/hir"
)

// Array.prototype methods an untyped JS receiver (the checker says any) is
// called with in OSG's gogen, plus their obvious siblings. The callback
// methods inline in the higher-order path; these reach the fallback. Names
// String.prototype shares (slice, concat, includes, indexOf, at) keep the
// checked string path, which raises on an array; join over dynamic
// elements stays refused, since it needs JavaScript ToString, and so does
// reduce, whose accumulator would mix a typed seed with dynamic elements.
var dynamicArrayMethods = map[string]bool{
	"filter": true, "some": true, "every": true, "map": true, "forEach": true, "find": true, "findIndex": true,
	"findLast": true, "flatMap": true,
}

// dynamicArrayMethodCall lowers an array method on a dynamic receiver through
// the checked array view: the elements stay dynamic, and a receiver that is
// not an array at run time raises in the view instead of answering empty.
// It runs only after every typed path declined the call.
func (l *lowerer) dynamicArrayMethodCall(n *ast.Node, name string, recv *hir.Expr) (*hir.Expr, bool) {
	before := len(l.diags)
	view := l.dynamicArrayView(n, recv)
	if x, handled := l.arrayIterationCall(n, name, view); handled {
		return x, x != nil
	}
	x, handled := l.libraryCall(n, name, view)
	if x == nil {
		if !handled {
			l.diags = l.diags[:before]
		}
		return nil, handled
	}
	l.diagf(n, "note-dynamic-array-method", "%s on an untyped receiver uses the checked array view", name)
	return x, true
}

func (l *lowerer) dynamicArrayView(n *ast.Node, recv *hir.Expr) *hir.Expr {
	view := l.rtOp("dynamic.arrayView", recv, hir.T(hir.Array, hir.T(hir.Dynamic)))
	view.Node = l.node(n)
	return view
}
