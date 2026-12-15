package abap

import (
	"strings"

	"github.com/oisee/abapiti/hir"
)

// planClosureWidenings admits a closure class into each function interface
// its own function interface widens to with the same ABAP signature
// (() => File as () => File | undefined). TypeScript assigns function types
// structurally; a closure stored through one record type and read through a
// view of another (frontend.mjs:479: LocalClass.getMainABAPFile read as
// ClassObject.getMainABAPFile) is cast to the other nominal interface, with
// no class-to-interface flow in the HIR to plan the admission from. Only
// widenings are admitted, and only between existing function interfaces.
func (e *emitter) planClosureWidenings() {
	callables := map[string]*hir.Method{}
	byABI := map[string][]*hir.Interface{}
	for _, i := range e.p.Interfaces {
		if !strings.HasPrefix(i.Name, "closure.function.") || len(i.Methods) != 1 || len(i.StructuralMembers) != 0 {
			continue
		}
		callables[i.Name] = i.Methods[0]
		key := e.closureABIKey(i.Methods[0])
		byABI[key] = append(byABI[key], i)
	}
	for _, c := range e.p.Classes {
		for _, name := range c.Implements {
			from := callables[name]
			if from == nil {
				continue
			}
			for _, to := range byABI[e.closureABIKey(from)] {
				if to.Name != name && closureWidens(from, to.Methods[0]) {
					e.planInterfaceAdmission(hir.Ref(c.Name), hir.Type{Kind: hir.InterfaceRef, Name: to.Name}, c.Node)
				}
			}
		}
	}
}

func (e *emitter) closureABIKey(m *hir.Method) string {
	var b strings.Builder
	b.WriteString(e.interfaceABI(m.Result).String())
	for _, p := range m.Params {
		b.WriteByte(';')
		if p.Variadic {
			b.WriteByte('*')
		}
		b.WriteString(e.interfaceABI(p.Type).String())
	}
	return b.String()
}

// closureWidens: the same parameters, and to's result is from's result or
// that reference made optional.
func closureWidens(from, to *hir.Method) bool {
	if len(from.Params) != len(to.Params) {
		return false
	}
	for j, p := range from.Params {
		if !p.Type.Equal(to.Params[j].Type) || p.Variadic != to.Params[j].Variadic {
			return false
		}
	}
	if from.Result.Equal(to.Result) {
		return true
	}
	return to.Result.Kind == hir.Optional && len(to.Result.Args) == 1 && from.Result.IsRef() && to.Result.Args[0].Equal(from.Result)
}
