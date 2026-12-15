package abap

import (
	"strings"

	"github.com/oisee/abapiti/hir"
)

// boxedKey reports a Map key or Set element whose ABAP carrier is a box:
// a dynamic value or an optional scalar. Two boxes holding the same value
// must name one entry (SameValueZero), not two by reference identity.
func boxedKey(t hir.Type) bool {
	if t.Kind != hir.OrderedMap && t.Kind != hir.OrderedSet || len(t.Args) == 0 {
		return false
	}
	k := t.Args[0]
	return k.Kind == hir.Dynamic || k.Kind == hir.Optional && len(k.Args) == 1 && !k.Args[0].IsRef()
}

// sameValueZeroDefinition declares canon: the key of the entry that holds a
// SameValueZero-equal key, else the argument itself. Primitives compare by
// value (NaN equals NaN, -0 equals 0, undefined equals undefined), and
// references, object graphs and arrays by identity.
func (e *emitter) sameValueZeroDefinition(t hir.Type, key string) (string, string) {
	if !e.canonKey(t) {
		return "", ""
	}
	def := "METHODS canon IMPORTING p0 TYPE " + key + " RETURNING VALUE(result) TYPE " + key + ".\n"
	k := t.Args[0]
	var body strings.Builder
	body.WriteString("METHOD canon.\nDATA row TYPE entry.\nresult = p0.\nLOOP AT entries INTO row.\nIF row-k = p0.\nresult = row-k.\nRETURN.\nENDIF.\n")
	if e.liveKey(t) {
		// Two views of one record are one JavaScript object.
		source := e.name("view.source")
		// A view over a stored object of another class reads it through a
		// fresh reference box each time: the boxed object is the identity.
		d := e.name("runtime.dynamic")
		body.WriteString("IF row-k IS BOUND AND p0 IS BOUND AND row-k->" + source + " IS BOUND AND p0->" + source + " IS BOUND.\n")
		body.WriteString("IF row-k->" + source + " = p0->" + source + ".\nresult = row-k.\nRETURN.\nENDIF.\n")
		body.WriteString("IF row-k->" + source + "->tag = " + d + "=>tag_ref AND p0->" + source + "->tag = " + d + "=>tag_ref AND row-k->" + source + "->oval IS BOUND AND row-k->" + source + "->oval = p0->" + source + "->oval.\nresult = row-k.\nRETURN.\nENDIF.\nENDIF.\n")
	} else if k.Kind == hir.Dynamic {
		d := e.name("runtime.dynamic")
		body.WriteString("IF row-k IS BOUND AND p0 IS BOUND AND row-k->tag = p0->tag.\n")
		body.WriteString("IF p0->strict_equals( row-k ) = abap_true OR p0->tag = " + d + "=>tag_number AND p0->number_special = 1 AND row-k->number_special = 1.\n")
		body.WriteString("result = row-k.\nRETURN.\nENDIF.\nENDIF.\n")
	} else {
		body.WriteString("IF ( row-k IS NOT BOUND OR row-k->has = abap_false ) AND ( p0 IS NOT BOUND OR p0->has = abap_false ).\nresult = row-k.\nRETURN.\nENDIF.\n")
		same := "row-k->value = p0->value"
		if n := k.Args[0].Kind; n == hir.Number || n == hir.I64 || n == hir.I32 {
			same = "( row-k->number_special <> 0 OR p0->number_special <> 0 ) AND row-k->number_special = p0->number_special OR row-k->number_special = 0 AND p0->number_special = 0 AND row-k->value = p0->value"
		}
		body.WriteString("IF row-k IS BOUND AND row-k->has = abap_true AND p0 IS BOUND AND p0->has = abap_true.\nIF " + same + ".\nresult = row-k.\nRETURN.\nENDIF.\nENDIF.\n")
	}
	body.WriteString("ENDLOOP.\nENDMETHOD.\n")
	return def, body.String()
}

// sameValueZeroMethod looks the key up through canon in the methods that
// find an entry by key. A new entry keeps the caller's box.
func (e *emitter) sameValueZeroMethod(t hir.Type, n, s string) string {
	if !e.canonKey(t) {
		return s
	}
	switch n {
	case "has", "add", "set", "get", "delete":
	default:
		return s
	}
	if !strings.Contains(s, "WITH KEY k = p0") {
		return s
	}
	return "DATA svz_key TYPE " + e.typ(t.Args[0]) + ".\nsvz_key = canon( p0 ).\n" + strings.ReplaceAll(s, "WITH KEY k = p0", "WITH KEY k = svz_key")
}

// liveKey reports a Map key or Set element of a live view class: a record
// read through a view is a new ABAP object per read (emit-go.mjs:1006-1012,
// Set<Local> over m.locals), but one JavaScript object, so entries match by
// the view's source graph.
func (e *emitter) liveKey(t hir.Type) bool {
	if t.Kind != hir.OrderedMap && t.Kind != hir.OrderedSet || len(t.Args) == 0 || t.Args[0].Kind != hir.ClassRef || e.p == nil || len(e.liveClasses) == 0 {
		return false
	}
	for c := e.classBy(t.Args[0].Name); c != nil; c = e.classBy(c.Super) {
		if e.liveClasses[c.Name] {
			return true
		}
	}
	return false
}

func (e *emitter) canonKey(t hir.Type) bool { return boxedKey(t) || e.liveKey(t) }
