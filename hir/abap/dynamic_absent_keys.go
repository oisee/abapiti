package abap

import (
	"fmt"
	"sort"
	"strings"

	"github.com/oisee/abapiti/hir"
)

// Keys every JavaScript object or function answers through its prototype
// chain, and the instance slots of the builtin Error. A by-name read of one
// of them on a nominal instance is never proven absent here.
var prototypeKeys = []string{
	"constructor", "__proto__", "hasOwnProperty", "isPrototypeOf", "propertyIsEnumerable", "toLocaleString", "toString", "valueOf",
	"__defineGetter__", "__defineSetter__", "__lookupGetter__", "__lookupSetter__",
	"length", "name", "call", "apply", "bind", "prototype", "arguments", "caller",
	"message", "stack", "cause",
}

// collectDynamicGetKey records a literal key of a dynamic.get site.
func (e *emitter) collectDynamicGetKey(x *hir.Expr) {
	if x.Kind != hir.RuntimeOp || x.Op != "dynamic.get" || len(x.Args) != 1 || x.Args[0].Kind != hir.Lit {
		return
	}
	if key, ok := x.Args[0].Value.(string); ok {
		if e.dynamicGetKeys == nil {
			e.dynamicGetKeys = map[string]bool{}
		}
		e.dynamicGetKeys[key] = true
	}
}

// absentDynamicKeys returns the literal dynamic.get keys that no class or
// interface of the program declares and no prototype answers. On an
// instance of a program class such a key is absent, as `result?.then` is on
// a registry that is not a promise.
func (e *emitter) absentDynamicKeys() []string {
	present := map[string]bool{}
	for _, k := range prototypeKeys {
		present[k] = true
	}
	// Instances of a class with view storage never reach this answer (their
	// storage answers), so only the slots of the other classes count.
	storage := "INTERFACES " + e.name("view.storage") + "."
	stored := func(c *hir.Class) bool {
		for ; c != nil; c = e.classBy(c.Super) {
			if strings.Contains(e.files[e.name(c.Name)+".clas.abap"], storage) {
				return true
			}
		}
		return false
	}
	for _, c := range e.p.Classes {
		if stored(c) {
			continue
		}
		for _, f := range c.Fields {
			present[f.Name] = true
		}
		for _, m := range c.Methods {
			present[m.Name] = true
		}
	}
	for _, i := range e.p.Interfaces {
		for _, m := range i.Methods {
			present[m.Name] = true
		}
	}
	var out []string
	for k := range e.dynamicGetKeys {
		if !present[k] {
			out = append(out, k)
		}
	}
	sort.Strings(out)
	return out
}

// dynamicAbsentKeys lets dynamic.get answer undefined for a reference to a
// described program instance (no view storage) when the key is one that no
// program class declares. Classes whose fields were dropped by a lowering
// trap keep the refusal: their layout is not known to be complete.
func (e *emitter) dynamicAbsentKeys() {
	if !e.types["runtime.liveView"] || !e.descriptors {
		return
	}
	keys := e.absentDynamicKeys()
	if len(keys) == 0 {
		return
	}
	d := e.name("runtime.dynamic")
	storage := e.name("view.storage")
	// The get refusal, wherever other prefixes (constructor, name) put it.
	anchor := "IF oval IS BOUND AND oval IS NOT INSTANCE OF " + storage + ".\nRAISE EXCEPTION TYPE " + e.name("view.refusal") + " EXPORTING reason = `live_class_view.go: dynamic.get:"
	file := d + ".clas.abap"
	if n := strings.Count(e.files[file], anchor); n != 1 {
		panic(fmt.Sprintf("dynamic_absent_keys.go: dynamic.get refusal found %d times, want 1", n))
	}
	cond := "oval IS BOUND AND oval IS NOT INSTANCE OF " + storage + " AND oval IS INSTANCE OF " + e.name("runtime.described")
	for _, c := range e.p.Classes {
		if c.FieldsDropped {
			cond += " AND oval IS NOT INSTANCE OF " + e.name(c.Name)
		}
	}
	var b strings.Builder
	b.WriteString("IF " + cond + ".\nCASE p0.\n")
	for _, k := range keys {
		b.WriteString("WHEN `" + strings.ReplaceAll(k, "`", "``") + "`.\nRETURN.\n")
	}
	b.WriteString("ENDCASE.\nENDIF.\n" + anchor)
	e.files[file] = strings.Replace(e.files[file], anchor, b.String(), 1)
}
