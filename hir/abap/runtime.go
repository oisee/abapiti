package abap

import (
	"fmt"
	"strings"

	"github.com/oisee/abapiti/hir"
)

func (e *emitter) runtime(t hir.Type) {
	t = e.containerStorage(arrayStorage(unionStorage(t)))
	id := "runtime." + t.String()
	if e.types[id] {
		return
	}
	e.types[id] = true
	name := e.name(id)
	var def, impl strings.Builder
	line := func(s string) { def.WriteString(s + "\n") }
	method := func(n, s string) {
		if t.Kind == hir.Array {
			if (n == "indexOf" || n == "includes") && t.Args[0].Kind == hir.Optional && !t.Args[0].Args[0].IsRef() {
				s = "RAISE EXCEPTION TYPE cx_sy_range_out_of_bounds.\n"
			}
			s = sparseArrayMethod(n, s)
			if e.arrayViews {
				s = liveArrayMethod(n, s)
			}
		}
		s = e.setIterationMethod(t, n, s)
		s = e.referenceSetMethod(t, n, s)
		if t.Kind == hir.OrderedMap {
			s = e.mapViewMethod(t, n, s)
			s = e.typedMapMethod(t, n, s)
			s = e.referenceMapMethod(t, n, s)
		}
		s = e.sameValueZeroMethod(t, n, s)
		impl.WriteString("METHOD " + n + ".\n" + s + "ENDMETHOD.\n")
	}
	switch t.Kind {
	case hir.Promise:
		if t.Args[0].Kind != hir.Void {
			line("DATA value TYPE " + e.typ(t.Args[0]) + ".")
		}
		line("DATA rejection TYPE REF TO " + e.promiseExceptionBase() + ".")
	case hir.Optional:
		line("DATA value TYPE " + e.typ(t.Args[0]) + ".")
		line("DATA has TYPE abap_bool.")
		// Optionals of every numeric kind can share one ABAP class (same value
		// type), so the non-finite marker is declared for all of them.
		if k := t.Args[0].Kind; k == hir.Number || k == hir.I64 || k == hir.I32 {
			line("DATA number_special TYPE i.")
		}
	case hir.Array:
		e.chaiArrays = append(e.chaiArrays, t)
		line(e.sparseArrayDefinition(t, name))
		sparse := e.sparseArrayImplementation(t)
		if e.arrayViews {
			for _, m := range []string{"has", "delete", "put", "allocate", "dense"} {
				prefix := "load( ).\n"
				if m == "delete" || m == "put" || m == "allocate" {
					start := strings.Index(sparse, "METHOD "+m+".")
					end := strings.Index(sparse[start:], "ENDMETHOD.") + start
					body := sparse[start:end]
					body = strings.ReplaceAll(body, "RETURN.", "save( ).\nRETURN.")
					sparse = sparse[:start] + body + "save( ).\n" + sparse[end:]
				}
				sparse = strings.Replace(sparse, "METHOD "+m+".\n", "METHOD "+m+".\n"+prefix, 1)
			}
		}
		impl.WriteString(sparse)
		elem := e.typ(t.Args[0])
		opt := hir.T(hir.Optional, t.Args[0])
		if t.Args[0].Kind == hir.Optional {
			opt = t.Args[0]
		}
		line("TYPES items_type TYPE STANDARD TABLE OF " + elem + " WITH DEFAULT KEY.")
		line("DATA items TYPE items_type.")
		line("METHODS reverse RETURNING VALUE(result) TYPE REF TO " + name + ".")
		// In place, and nothing to do for 0 or 1 element (most calls in the
		// statement combinators): no second table per call.
		method("reverse", "DATA low TYPE "+elem+".\nDATA high TYPE "+elem+".\nDATA i TYPE i.\nDATA j TYPE i.\nresult = me.\ni = 1.\nj = lines( items ).\nWHILE i < j.\nREAD TABLE items INDEX i INTO low.\nREAD TABLE items INDEX j INTO high.\nMODIFY items FROM high INDEX i.\nMODIFY items FROM low INDEX j.\ni = i + 1.\nj = j - 1.\nENDWHILE.\n")
		line("METHODS push IMPORTING p0 TYPE " + elem + " RETURNING VALUE(result) TYPE i.")
		method("push", "APPEND p0 TO items.\nresult = lines( items ).\n")
		line("METHODS unshift IMPORTING p0 TYPE " + elem + " RETURNING VALUE(result) TYPE i.")
		method("unshift", "INSERT p0 INTO items INDEX 1.\nresult = lines( items ).\n")
		line("METHODS length RETURNING VALUE(result) TYPE i.")
		method("length", "result = lines( items ).\n")
		line("METHODS concat IMPORTING p0 TYPE REF TO " + name + " RETURNING VALUE(result) TYPE REF TO " + name + ".")
		method("concat", "CREATE OBJECT result.\nAPPEND LINES OF items TO result->items.\nAPPEND LINES OF p0->items TO result->items.\n")
		line("METHODS slice0 RETURNING VALUE(result) TYPE REF TO " + name + ".")
		method("slice0", "CREATE OBJECT result.\nAPPEND LINES OF items TO result->items.\n")
		line("METHODS slice1 IMPORTING p0 TYPE i RETURNING VALUE(result) TYPE REF TO " + name + ".")
		method("slice1", "DATA from TYPE i.\nfrom = p0.\nIF from < 0.\nfrom = lines( items ) + from.\nENDIF.\nIF from < 0.\nfrom = 0.\nENDIF.\nCREATE OBJECT result.\nIF from < lines( items ).\nAPPEND LINES OF items FROM from + 1 TO result->items.\nENDIF.\n")
		line("METHODS slice2 IMPORTING p0 TYPE i p1 TYPE i RETURNING VALUE(result) TYPE REF TO " + name + ".")
		method("slice2", "DATA from TYPE i.\nDATA upto TYPE i.\nfrom = p0.\nupto = p1.\nIF from < 0.\nfrom = lines( items ) + from.\nENDIF.\nIF upto < 0.\nupto = lines( items ) + upto.\nENDIF.\nIF from < 0.\nfrom = 0.\nENDIF.\nIF upto > lines( items ).\nupto = lines( items ).\nENDIF.\nCREATE OBJECT result.\nIF from < upto.\nAPPEND LINES OF items FROM from + 1 TO upto TO result->items.\nENDIF.\n")
		line("METHODS splice1 IMPORTING p0 TYPE i RETURNING VALUE(result) TYPE REF TO " + name + ".")
		// A short head moves the shared table to the result and copies only the
		// head back; copying the tail made repeated splice(1) quadratic on A4H.
		// The fresh result right before the move lets gogen move the table
		// instead of cloning it (open-steamgate move-then-clear).
		method("splice1", "DATA from TYPE i.\nDATA head TYPE items_type.\nfrom = p0.\nIF from < 0.\nfrom = lines( items ) + from.\nENDIF.\nIF from < 0.\nfrom = 0.\nENDIF.\nCREATE OBJECT result.\nIF from >= lines( items ).\nRETURN.\nENDIF.\n"+
			"IF from * 2 > lines( items ).\nAPPEND LINES OF items FROM from + 1 TO result->items.\nDELETE items FROM from + 1.\nRETURN.\nENDIF.\n"+
			"IF from > 0.\nAPPEND LINES OF items FROM 1 TO from TO head.\nENDIF.\nresult = NEW #( ).\nresult->items = items.\nCLEAR items.\nIF from > 0.\nDELETE result->items FROM 1 TO from.\nENDIF.\nitems = head.\n")
		line("METHODS splice1_view IMPORTING p0 TYPE i RETURNING VALUE(result) TYPE REF TO " + name + ".")
		method("splice1_view", "result = splice1( p0 ).\n")
		line("METHODS splice2 IMPORTING p0 TYPE i p1 TYPE i RETURNING VALUE(result) TYPE REF TO " + name + ".")
		method("splice2", "DATA from TYPE i.\nDATA cnt TYPE i.\nDATA last TYPE i.\nfrom = p0.\nIF from < 0.\nfrom = lines( items ) + from.\nENDIF.\nIF from < 0.\nfrom = 0.\nENDIF.\nIF from > lines( items ).\nfrom = lines( items ).\nENDIF.\nfrom = from + 1.\ncnt = p1.\nIF cnt < 0.\ncnt = 0.\nENDIF.\nIF from + cnt - 1 > lines( items ).\ncnt = lines( items ) - from + 1.\nENDIF.\nIF cnt < 0.\ncnt = 0.\nENDIF.\nCREATE OBJECT result.\nIF cnt > 0.\nlast = from + cnt - 1.\nAPPEND LINES OF items FROM from TO last TO result->items.\nDELETE items FROM from TO last.\nENDIF.\n")
		line("METHODS splice3 IMPORTING p0 TYPE i p1 TYPE i p2 TYPE " + elem + " RETURNING VALUE(result) TYPE REF TO " + name + ".")
		method("splice3", "DATA from TYPE i.\nDATA cnt TYPE i.\nfrom = p0.\nIF from < 0.\nfrom = lines( items ) + from.\nENDIF.\nIF from < 0.\nfrom = 0.\nENDIF.\nIF from > lines( items ).\nfrom = lines( items ).\nENDIF.\nfrom = from + 1.\ncnt = p1.\nIF cnt < 0.\ncnt = 0.\nENDIF.\nIF from + cnt - 1 > lines( items ).\ncnt = lines( items ) - from + 1.\nENDIF.\nIF cnt < 0.\ncnt = 0.\nENDIF.\nCREATE OBJECT result.\nIF cnt > 0.\nAPPEND LINES OF items FROM from TO from + cnt - 1 TO result->items.\nDELETE items FROM from TO from + cnt - 1.\nENDIF.\nINSERT p2 INTO items INDEX from.\n")
		// An optional element is itself the optional box pop/shift/get return.
		refElem := t.Args[0].IsRef() || t.Args[0].Kind == hir.Optional
		line("METHODS pop RETURNING VALUE(result) TYPE " + e.typ(opt) + ".")
		if refElem {
			method("pop", "IF lines( items ) > 0.\nREAD TABLE items INDEX lines( items ) INTO result.\nDELETE items INDEX lines( items ).\nENDIF.\n")
		} else {
			method("pop", "DATA v TYPE "+elem+".\nIF lines( items ) > 0.\nREAD TABLE items INDEX lines( items ) INTO v.\nCREATE OBJECT result.\nresult->has = abap_true.\nresult->value = v.\nDELETE items INDEX lines( items ).\nENDIF.\n")
		}
		line("METHODS shift RETURNING VALUE(result) TYPE " + e.typ(opt) + ".")
		if refElem {
			method("shift", "IF lines( items ) > 0.\nREAD TABLE items INDEX 1 INTO result.\nDELETE items INDEX 1.\nENDIF.\n")
		} else {
			method("shift", "DATA v TYPE "+elem+".\nIF lines( items ) > 0.\nREAD TABLE items INDEX 1 INTO v.\nCREATE OBJECT result.\nresult->has = abap_true.\nresult->value = v.\nDELETE items INDEX 1.\nENDIF.\n")
		}
		line("METHODS indexOf IMPORTING p0 TYPE " + elem + " RETURNING VALUE(result) TYPE i.")
		if t.Args[0].Kind == hir.String {
			method("indexOf", "DATA row TYPE "+elem+".\nresult = -1.\nLOOP AT items INTO row.\nIF row = p0.\nresult = sy-tabix - 1.\nEXIT.\nENDIF.\nENDLOOP.\n")
		} else {
			method("indexOf", "DATA row TYPE "+elem+".\nresult = -1.\nLOOP AT items INTO row.\nIF row = p0.\nresult = sy-tabix - 1.\nEXIT.\nENDIF.\nENDLOOP.\n")
		}
		line("METHODS includes IMPORTING p0 TYPE " + elem + " RETURNING VALUE(result) TYPE abap_bool.")
		method("includes", "READ TABLE items WITH KEY table_line = p0 TRANSPORTING NO FIELDS.\nIF sy-subrc = 0.\nresult = abap_true.\nENDIF.\n")
		if !t.Args[0].IsRef() && t.Args[0].Kind != hir.Optional {
			line("METHODS join IMPORTING p0 TYPE " + e.typ(hir.T(hir.Optional, hir.T(hir.String))) + " RETURNING VALUE(result) TYPE string.")
		}
		if t.Args[0].Kind == hir.String {
			method("join", "IF p0 IS BOUND AND p0->has = abap_true.\nCONCATENATE LINES OF items INTO result SEPARATED BY p0->value RESPECTING BLANKS.\nELSE.\nCONCATENATE LINES OF items INTO result SEPARATED BY `,` RESPECTING BLANKS.\nENDIF.\n")
		} else if !t.Args[0].IsRef() && t.Args[0].Kind != hir.Optional {
			part := "part = |{ row }|.\n"
			if t.Args[0].Kind == hir.Bool {
				part = "IF row = abap_true.\npart = `true`.\nELSE.\npart = `false`.\nENDIF.\n"
			}
			method("join", "DATA row TYPE "+elem+".\nDATA part TYPE string.\nLOOP AT items INTO row.\n"+part+"IF sy-tabix = 1.\nresult = part.\nELSEIF p0 IS BOUND AND p0->has = abap_true.\nCONCATENATE result p0->value part INTO result RESPECTING BLANKS.\nELSE.\nCONCATENATE result `,` part INTO result RESPECTING BLANKS.\nENDIF.\nENDLOOP.\n")
		}
		line("METHODS get IMPORTING p0 TYPE i RETURNING VALUE(result) TYPE " + e.typ(opt) + ".")
		code := "IF p0 < 0.\nRETURN.\nENDIF.\nDATA(idx) = p0 + 1.\nREAD TABLE items INDEX idx INTO DATA(val).\nIF sy-subrc = 0.\n"
		if refElem {
			code += "result = val.\n"
		} else {
			code += "result = NEW #( ).\nresult->has = abap_true.\nresult->value = val.\n"
		}
		method("get", code+"ENDIF.\n")
	case hir.OrderedMap, hir.OrderedSet:
		probeDef, probeImpl := e.collectionProbeDefinition(t)
		if probeDef != "" {
			line(probeDef)
			impl.WriteString(probeImpl)
		}
		iterationDef, iterationImpl := e.setIterationDefinition(t)
		if iterationDef != "" {
			line(iterationDef)
			impl.WriteString(iterationImpl)
		}
		line(e.mapViewDefinition(t))
		if definition := e.typedMapDefinition(t); definition != "" {
			line(definition)
		}
		if t.Kind == hir.OrderedMap {
			e.chaiMaps = append(e.chaiMaps, t)
		}
		key := e.typ(t.Args[0])
		value := hir.T(hir.Bool)
		if t.Kind == hir.OrderedMap {
			value = t.Args[1]
		}
		vt := e.typ(value)
		line("TYPES: BEGIN OF entry, k TYPE " + key + ", v TYPE " + vt + ", END OF entry.")
		// OSG #698 supports scalar secondary-key components, not references.
		// Keep reference identity lookups on the existing linear path.
		lookupKey := "k"
		secondary := ""
		switch t.Args[0].Kind {
		case hir.String, hir.Bool, hir.I32, hir.I64, hir.Number:
			lookupKey = "by_k COMPONENTS k"
			secondary = " WITH UNIQUE HASHED KEY by_k COMPONENTS k"
		}
		line("TYPES entries_type TYPE STANDARD TABLE OF entry WITH DEFAULT KEY" + secondary + ".")
		line("DATA entries TYPE entries_type.")
		if def, body := e.sameValueZeroDefinition(t, key); def != "" {
			line(strings.TrimSuffix(def, "\n"))
			impl.WriteString(body)
		}
		insertion := ""
		if t.Kind == hir.OrderedMap && e.usesReviewedOp("map.insertions") {
			line("DATA inserts TYPE i.")
			line("METHODS insertions RETURNING VALUE(result) TYPE i.")
			method("insertions", "result = inserts.\n")
			insertion = "inserts = inserts + 1.\n"
		}
		line("METHODS size RETURNING VALUE(result) TYPE i.")
		method("size", "result = lines( entries ).\n")
		line("METHODS has IMPORTING p0 TYPE " + key + " RETURNING VALUE(result) TYPE abap_bool.")
		method("has", "READ TABLE entries WITH KEY "+lookupKey+" = p0 TRANSPORTING NO FIELDS.\nIF sy-subrc = 0.\nresult = abap_true.\nENDIF.\n")
		op := "add"
		params := ""
		val := "abap_true"
		if t.Kind == hir.OrderedMap {
			op = "set"
			params = " p1 TYPE " + vt
			val = "p1"
		}
		line("METHODS " + op + " IMPORTING p0 TYPE " + key + params + " RETURNING VALUE(result) TYPE REF TO " + name + ".")
		method(op, "READ TABLE entries WITH KEY "+lookupKey+" = p0 ASSIGNING FIELD-SYMBOL(<row>).\nIF sy-subrc = 0.\n<row>-v = "+val+".\nELSE.\n"+insertion+"APPEND VALUE #( k = p0 v = "+val+" ) TO entries.\nENDIF.\nresult = me.\n")
		if t.Kind == hir.OrderedMap && (e.typedMapViews() || e.types["runtime.mapView"] && t.Args[0].Kind == hir.String) {
			line("METHODS delete IMPORTING p0 TYPE " + key + " RETURNING VALUE(result) TYPE abap_bool.")
			deleteCode := "DELETE TABLE entries WITH TABLE KEY by_k COMPONENTS k = p0.\nresult = xsdbool( sy-subrc = 0 ).\n"
			if e.typedMapViews() {
				deleteCode = "DELETE entries WHERE k = p0.\nresult = xsdbool( sy-subrc = 0 ).\n"
				if secondary == "" {
					// OSGo compiles no reference comparison in DELETE ... WHERE
					// (gogen converts the operand to a string); take the Set's path.
					deleteCode = "READ TABLE entries WITH KEY k = p0 TRANSPORTING NO FIELDS.\nIF sy-subrc = 0.\nDELETE entries INDEX sy-tabix.\nresult = abap_true.\nENDIF.\n"
				}
			}
			method("delete", deleteCode)
			line("METHODS clear.")
			method("clear", "CLEAR entries.\n")
		}
		if t.Kind == hir.OrderedMap {
			opt := e.typ(hir.T(hir.Optional, value))
			line("METHODS get IMPORTING p0 TYPE " + key + " RETURNING VALUE(result) TYPE " + opt + ".")
			code := "READ TABLE entries WITH KEY " + lookupKey + " = p0 INTO DATA(row).\nIF sy-subrc = 0.\n"
			if value.IsRef() {
				code += "result = row-v.\n"
			} else {
				code += "result = NEW #( ).\nresult->has = abap_true.\nresult->value = row-v.\n"
			}
			method("get", code+"ENDIF.\n")
		}
		if t.Kind == hir.OrderedSet {
			line("METHODS fromArray IMPORTING p0 TYPE " + e.typ(hir.T(hir.Array, t.Args[0])) + " RETURNING VALUE(result) TYPE REF TO " + name + ".")
			code := "p0->dense( ).\nDATA row TYPE " + key + ".\nDATA ignored TYPE REF TO " + name + ".\n"
			if t.Args[0].IsRef() {
				code += "DATA native TYPE REF TO object.\nLOOP AT p0->items INTO native.\nrow ?= native.\n"
			} else {
				code += "LOOP AT p0->items INTO row.\n"
			}
			code += "ignored = add( row ).\nENDLOOP.\nresult = me.\n"
			method("fromArray", code)
		}
		if t.Kind == hir.OrderedSet {
			line("METHODS copy IMPORTING p0 TYPE REF TO " + name + " RETURNING VALUE(result) TYPE REF TO " + name + ".")
			method("copy", "CREATE OBJECT result.\nAPPEND LINES OF p0->entries TO result->entries.\n")
			line("METHODS delete IMPORTING p0 TYPE " + key + " RETURNING VALUE(result) TYPE abap_bool.")
			if secondary != "" {
				method("delete", "DELETE TABLE entries WITH TABLE KEY by_k COMPONENTS k = p0.\nIF sy-subrc = 0.\nresult = abap_true.\nENDIF.\n")
			} else {
				method("delete", "READ TABLE entries WITH KEY k = p0 TRANSPORTING NO FIELDS.\nIF sy-subrc = 0.\nDELETE entries INDEX sy-tabix.\nresult = abap_true.\nENDIF.\n")
			}
		}
		if t.Kind == hir.OrderedMap {
			line("METHODS values RETURNING VALUE(result) TYPE " + e.typ(hir.T(hir.Array, value)) + ".")
			method("values", "result = NEW #( ).\nLOOP AT entries INTO DATA(vrow).\nAPPEND vrow-v TO result->items.\nENDLOOP.\n")
		}
		op = "values"
		if t.Kind == hir.OrderedMap {
			op = "keys"
		}
		line("METHODS " + op + " RETURNING VALUE(result) TYPE " + e.typ(hir.T(hir.Array, t.Args[0])) + ".")
		method(op, "result = NEW #( ).\nLOOP AT entries INTO DATA(row).\nAPPEND row-k TO result->items.\nENDLOOP.\n")
	}
	e.files[name+".clas.abap"] = "CLASS " + name + " DEFINITION PUBLIC CREATE PUBLIC.\nPUBLIC SECTION.\n" + def.String() + "PROTECTED SECTION.\nPRIVATE SECTION.\nENDCLASS.\nCLASS " + name + " IMPLEMENTATION.\n" + impl.String() + "ENDCLASS.\n"
	if extra := e.mapStorageImplementation(t) + e.typedMapImplementation(t); extra != "" {
		e.files[name+".clas.abap"] = strings.TrimSuffix(e.files[name+".clas.abap"], "ENDCLASS.\n") + extra + "ENDCLASS.\n"
	}
	e.liveRecordMapRuntime(t)
	if t.Kind == hir.Array && e.arrayViews {
		e.liveArrayRuntime(t)
	}
}
func (e *emitter) exception(t hir.Type) string {
	name := e.name("exception." + t.String())
	file := name + ".clas.abap"
	if _, ok := e.files[file]; ok {
		return name
	}
	base := "cx_no_check"
	if e.promiseUsed {
		base = e.promiseExceptionBase()
	}
	payload := "DATA payload TYPE " + e.typ(t) + ".\n"
	if t.Kind == hir.ClassRef {
		if c := e.classBy(t.Name); c != nil && c.Super != "" {
			base = e.exception(hir.Ref(c.Super))
			payload = ""
		}
	}
	e.files[file] = "CLASS " + name + " DEFINITION PUBLIC INHERITING FROM " + base + " CREATE PUBLIC.\nPUBLIC SECTION.\n" + payload + "PROTECTED SECTION.\nPRIVATE SECTION.\nENDCLASS.\nCLASS " + name + " IMPLEMENTATION.\nENDCLASS.\n"
	return name
}

// Class payload wrappers share their root slot, so ABAP CATCH of a base
// payload also takes wrappers of derived payloads without copying the object.
func (e *emitter) exceptionPayloadType(t hir.Type) hir.Type {
	for t.Kind == hir.ClassRef {
		c := e.classBy(t.Name)
		if c == nil || c.Super == "" {
			break
		}
		t = hir.Ref(c.Super)
	}
	return t
}

// support emits the phase-2 runtime and support classes, gated on use: the
// class-value descriptors (with the hidden classOf method's backing) and the
// factory, the builtin Error, the regex and dynamic boxes. Programs that do
// not use them keep their exact previous output.
func (e *emitter) support() {
	if e.descriptors {
		e.classvalueRuntime()
		if e.errorUsed {
			e.descriptorOf("builtin.Error")
		}
		e.descriptorShards()
	}
	if e.errorUsed {
		name := e.name("builtin.Error")
		opt := e.typ(hir.T(hir.Optional, hir.T(hir.String)))
		hidden, impl := "", ""
		// Error is emitted by this runtime, not class(). Its subclasses still
		// need the inherited presence mask used by ordinary field writes.
		if e.recordDelete {
			hidden = "DATA " + e.name("record.deleted") + " TYPE HASHED TABLE OF string WITH UNIQUE KEY table_line.\n"
		}
		if e.descriptors {
			hidden += "INTERFACES " + e.name("runtime.described") + ".\nMETHODS " + e.name("builtin.classOf") + " RETURNING VALUE(result) TYPE REF TO " + e.name("runtime.classvalue") + ".\nMETHODS " + e.name("builtin.nativeConstructor") + " RETURNING VALUE(result) TYPE REF TO " + e.name("runtime.classvalue") + ".\n"
			impl = "METHOD " + e.name("builtin.classOf") + ".\nresult = " + e.descriptorOf("builtin.Error") + ".\nENDMETHOD.\nMETHOD " + e.name("runtime.described") + "~" + e.name("builtin.classOf") + ".\nresult = me->" + e.name("builtin.classOf") + "( ).\nENDMETHOD.\n"
			impl += "METHOD " + e.name("builtin.nativeConstructor") + ".\nresult = " + e.descriptorOf("builtin.Error") + ".\nENDMETHOD.\nMETHOD " + e.name("runtime.described") + "~" + e.name("builtin.nativeConstructor") + ".\nresult = me->" + e.name("builtin.nativeConstructor") + "( ).\nENDMETHOD.\n"
		}
		if e.abapErrors {
			decl, methods := e.abapErrorDiagnostics()
			hidden += decl
			impl += methods
		}
		e.files[name+".clas.abap"] = "CLASS " + name + " DEFINITION PUBLIC CREATE PUBLIC.\nPUBLIC SECTION.\n" + hidden + "DATA " + e.member("message") + " TYPE string.\nMETHODS constructor IMPORTING " + e.param("message") + " TYPE " + opt + " OPTIONAL.\nPROTECTED SECTION.\nPRIVATE SECTION.\nENDCLASS.\nCLASS " + name + " IMPLEMENTATION.\nMETHOD constructor.\nIF " + e.param("message") + " IS BOUND.\n" + e.member("message") + " = " + e.param("message") + "->value.\nENDIF.\nENDMETHOD.\n" + impl + "ENDCLASS.\n"
	}
	if e.regexpUsed {
		e.regexpRuntime()
		e.regexpCloneRuntime()
	}
	if e.matchUsed || e.jsRegexpUsed {
		// Match metadata is absent from ordinary array runtimes.
		e.typ(hir.T(hir.Array, hir.T(hir.String)))
		file := e.name("runtime."+hir.T(hir.Array, hir.T(hir.String)).String()) + ".clas.abap"
		e.files[file] = strings.Replace(e.files[file], "PUBLIC SECTION.", "PUBLIC SECTION.\nDATA match_index TYPE i.\nDATA match_has_index TYPE abap_bool.", 1)
		if e.jsRegexpUsed {
			e.files[file] = strings.Replace(e.files[file], "PUBLIC SECTION.", "PUBLIC SECTION.\nDATA match_missing TYPE HASHED TABLE OF i WITH UNIQUE KEY table_line.", 1)
			if e.dynamicUsed {
				e.files[file] = strings.Replace(e.files[file], "PUBLIC SECTION.", "PUBLIC SECTION.\nDATA match_groups TYPE REF TO "+e.name("runtime.dynamic")+".", 1)
			}
			e.files[file] = strings.Replace(e.files[file], "METHOD get.\n", "METHOD get.\nREAD TABLE match_missing WITH TABLE KEY table_line = p0 TRANSPORTING NO FIELDS.\nIF sy-subrc = 0.\nRETURN.\nENDIF.\n", 1)
		}
	}
	if e.dynamicUsed {
		e.classvalueRuntime()
		e.dynamicRuntime()
	}
}

// classvalueRuntime emits the descriptor class: the TS class name (for
// constructor.name), the emitted ABAP class name (for the factory), the
// parent descriptor (for instanceof with a dynamic operand) and the names of
// the static members (for reflection-style presence tests).
func (e *emitter) classvalueRuntime() {
	id := "runtime.classvalue"
	if e.types[id] {
		return
	}
	e.types[id] = true
	name := e.name(id)
	arr := e.typ(hir.T(hir.Array, hir.T(hir.String)))
	e.files[name+".clas.abap"] = "CLASS " + name + " DEFINITION PUBLIC CREATE PUBLIC.\nPUBLIC SECTION.\nDATA name TYPE string.\nDATA emitted TYPE string.\nDATA lexical TYPE abap_bool.\nDATA parent TYPE REF TO " + name + ".\nDATA static_names TYPE " + arr + ".\nMETHODS constructor IMPORTING name TYPE string emitted TYPE string parent TYPE REF TO " + name + " static_names TYPE " + arr + ".\nMETHODS has IMPORTING p0 TYPE string RETURNING VALUE(result) TYPE abap_bool.\nPROTECTED SECTION.\nPRIVATE SECTION.\nENDCLASS.\nCLASS " + name + " IMPLEMENTATION.\nMETHOD constructor.\nme->name = name.\nme->emitted = emitted.\nme->parent = parent.\nme->static_names = static_names.\nENDMETHOD.\nMETHOD has.\nDATA s TYPE string.\nIF static_names IS NOT BOUND.\nRETURN.\nENDIF.\nLOOP AT static_names->items INTO s.\nIF s = p0.\nresult = abap_true.\nRETURN.\nENDIF.\nENDLOOP.\nENDMETHOD.\nENDCLASS.\n"
}

// descriptorOf returns the static descriptor reference expression for a class.
func (e *emitter) descriptorOf(className string) string {
	shard, field := e.descriptorShard(className)
	return shard + "=>" + field
}

type descRef struct{ shard, field string }

// descriptorShard returns (creating once) the shard class and field name of
// the descriptor singleton for className. Shards are keyed by the first
// character of the inheritance root so ancestry stays within one module.
func (e *emitter) descriptorShard(className string) (string, string) {
	if e.descIndex == nil {
		e.descIndex = map[string]descRef{}
		e.descOrder = map[string][]string{}
	}
	if r, ok := e.descIndex[className]; ok {
		return r.shard, r.field
	}
	root := className
	for e.superOf(root) != "" {
		root = e.superOf(root)
	}
	// Keep ancestry in one shard: eager class constructors on OSG-JS
	// cannot read a singleton from a module that has not registered yet.
	key := "runtime.descriptors." + shardKey(root)
	if _, ok := e.descCount[key]; !ok {
		e.descCount[key] = 0
	}
	n := e.descCount[key]
	e.descCount[key] = n + 1
	r := descRef{shard: e.name(key), field: e.member(fmt.Sprintf("d%d", n))}
	e.descIndex[className] = r
	e.descOrder[key] = append(e.descOrder[key], className)
	return r.shard, r.field
}

func shardKey(className string) string {
	for _, c := range className {
		if c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' {
			return strings.ToLower(string(c))
		}
	}
	return "0"
}

// descriptorShards writes the shard classes, each with its descriptors'
// CLASS-DATA and a class_constructor that creates them with name, emitted
// name, parent descriptor and static member names.
func (e *emitter) descriptorShards() {
	arr := e.typ(hir.T(hir.Array, hir.T(hir.String)))
	for key, classes := range e.descOrder {
		shard := e.name(key)
		var def, init strings.Builder
		fmt.Fprintf(&def, "CLASS %s DEFINITION PUBLIC CREATE PUBLIC.\nPUBLIC SECTION.\n", shard)
		for i := range classes {
			fmt.Fprintf(&def, "CLASS-DATA %s TYPE REF TO %s.\n", e.member(fmt.Sprintf("d%d", i)), e.name("runtime.classvalue"))
		}
		def.WriteString("CLASS-METHODS class_constructor.\nPROTECTED SECTION.\nPRIVATE SECTION.\nENDCLASS.\nCLASS " + shard + " IMPLEMENTATION.\nMETHOD class_constructor.\n")
		empty := "t_empty"
		fmt.Fprintf(&init, "DATA %s TYPE %s.\nCREATE OBJECT %s.\n", empty, arr, empty)
		for i, c := range classes {
			f := e.member(fmt.Sprintf("d%d", i))
			statics := ""
			var names []string
			for _, m := range e.staticsOf(c) {
				names = append(names, m)
			}
			if len(names) > 0 {
				tmp := fmt.Sprintf("t_s%d", i)
				fmt.Fprintf(&init, "DATA %s TYPE %s.\nCREATE OBJECT %s.\n", tmp, arr, tmp)
				for _, n := range names {
					fmt.Fprintf(&init, "APPEND `%s` TO %s->items.\n", strings.ReplaceAll(n, "`", "``"), tmp)
				}
				statics = tmp
			} else {
				statics = empty
			}
			parent := fmt.Sprintf("init_parent%d", i)
			fmt.Fprintf(&init, "DATA %s TYPE REF TO %s.\n", parent, e.name("runtime.classvalue"))
			fmt.Fprintf(&init, "CREATE OBJECT %s EXPORTING name = `%s` emitted = `%s` parent = %s static_names = %s.\n",
				f, strings.ReplaceAll(tsName(c), "`", "``"), strings.ReplaceAll(e.name(c), "`", "``"), parent, statics)
		}
		// Publish all singletons before linking ancestry within the shard.
		for i, c := range classes {
			if super := e.superOf(c); super != "" {
				fmt.Fprintf(&init, "%s->parent = %s.\n", e.member(fmt.Sprintf("d%d", i)), e.descriptorOf(super))
			}
		}
		def.WriteString(init.String() + "ENDMETHOD.\nENDCLASS.\n")
		e.files[shard+".clas.abap"] = def.String()
	}
	e.classFactoryRuntime(false)
	if e.testPackages {
		e.classFactoryRuntime(true)
		e.testPackageExtension()
	}
}

func (e *emitter) classFactoryRuntime(testPart bool) {
	e.factoryTestPart = testPart
	defer func() { e.factoryTestPart = false }()
	// The factory exposes known zero-argument constructors as explicit type
	// references so runtime closure discovery includes descriptor-only classes.
	// Constructors with required arguments retain the checked dynamic fallback.
	factory := e.name("runtime.classvalue.factory")
	if testPart {
		factory = "zcl_lnt_test_factory"
	}
	var cases []factoryCase
	for i, c := range e.p.Classes {
		if e.testPackages && testDeclaration(c) != testPart {
			continue
		}
		if c.Abstract {
			continue
		}
		ctor := e.p.Constructor(c.Name)
		callable := true
		if ctor != nil {
			for _, p := range ctor.Params {
				if p.Type.Kind != hir.Optional {
					callable = false
				}
			}
		}
		if !callable {
			continue
		}
		entry := factoryCase{name: strings.ToUpper(e.name(c.Name)), code: "CREATE OBJECT result TYPE " + e.name(c.Name) + ".\n"}
		if c.Scoped {
			scoped := fmt.Sprintf("scoped%d", i)
			entry.code += "IF p0->lexical = abap_true.\nDATA " + scoped + " TYPE REF TO " + e.name(c.Name) + ".\n" + scoped + " ?= result.\n" + scoped + "->" + e.name("class.lexicalDescriptor") + " = p0.\nENDIF.\n"
		}
		cases = append(cases, entry)
	}
	params := "p0 TYPE REF TO " + e.name("runtime.classvalue")
	fallback := "CREATE OBJECT result TYPE (class_name).\n"
	if testPart {
		fallback = "RETURN.\n"
	}
	privateDefs, helpers, dispatch := e.splitFactory("new_part", params, "p0 = p0", fallback, cases)
	extraSignature, extraImpl := "", ""
	if e.constructorArgs || e.testPackages {
		extraSignature = "CLASS-METHODS new_args IMPORTING p0 TYPE REF TO " + e.name("runtime.classvalue") + " p1 TYPE " + e.typ(hir.T(hir.Array, hir.T(hir.Dynamic))) + " RETURNING VALUE(result) TYPE REF TO object.\n"
		entries, wideDefs, wideImpl := e.argumentFactoryABAP()
		fallback := "RAISE EXCEPTION TYPE " + e.classRefusal() + ".\n"
		if testPart {
			fallback = "RETURN.\n"
		}
		defs, impl, call := e.splitFactory("args_part", params+" p1 TYPE "+e.typ(hir.T(hir.Array, hir.T(hir.Dynamic))), "p0 = p0 p1 = p1", fallback, entries)
		privateDefs += wideDefs + defs
		extraImpl = impl + wideImpl
		if e.arrayViews {
			call = "IF p1 IS BOUND.\np1->load( ).\nENDIF.\n" + call
		}
		extension := ""
		if e.testPackages && !testPart {
			extension = "IF extension IS BOUND.\nresult = extension->new_args( p0 = p0 p1 = p1 ).\nIF result IS BOUND.\nRETURN.\nENDIF.\nENDIF.\n"
		}
		extraImpl = "METHOD new_args.\n" + extension + "IF p0 IS NOT BOUND.\nRAISE EXCEPTION TYPE " + e.classRefusal() + ".\nENDIF.\nDATA class_name TYPE string.\nclass_name = p0->emitted.\nTRANSLATE class_name TO UPPER CASE.\n" + call + "ENDMETHOD.\n" + extraImpl
	}
	extensionDef, extensionCall := "", ""
	if e.testPackages && !testPart {
		extensionDef = "CLASS-DATA extension TYPE REF TO zif_lnt_runtime_extension.\n"
		extensionCall = "IF extension IS BOUND.\nresult = extension->new( p0 ).\nIF result IS BOUND.\nRETURN.\nENDIF.\nENDIF.\n"
	}
	e.files[factory+".clas.abap"] = "CLASS " + factory + " DEFINITION PUBLIC CREATE PUBLIC.\nPUBLIC SECTION.\n" + extensionDef + "CLASS-METHODS new IMPORTING p0 TYPE REF TO " + e.name("runtime.classvalue") + " RETURNING VALUE(result) TYPE REF TO object.\n" + extraSignature + "PROTECTED SECTION.\nPRIVATE SECTION.\n" + privateDefs + "ENDCLASS.\nCLASS " + factory + " IMPLEMENTATION.\nMETHOD new.\n" + extensionCall + "DATA class_name TYPE string.\nclass_name = p0->emitted.\nTRANSLATE class_name TO UPPER CASE.\n" + dispatch + "ENDMETHOD.\n" + helpers + extraImpl + "ENDCLASS.\n"
}

// staticsOf lists the raw member names of the static members of a class.
func (e *emitter) staticsOf(className string) []string {
	c := e.classBy(className)
	if c == nil {
		return nil
	}
	var out []string
	for _, f := range c.Fields {
		if f.Static {
			out = append(out, f.Name)
		}
	}
	for _, m := range c.Methods {
		if m.Static && m.Name != "class_constructor" {
			out = append(out, m.Name)
		}
	}
	return out
}

func (e *emitter) superOf(className string) string {
	if c := e.classBy(className); c != nil {
		return c.Super
	}
	return ""
}

// tsName recovers the TypeScript class name from the qualified HIR name
// (the part after the last dot of the file path prefix).
func tsName(className string) string {
	if i := strings.LastIndex(className, "."); i >= 0 {
		return className[i+1:]
	}
	return className
}

// regexpRuntime emits the regex class: the pattern is stored as written (for
// source) and translated to POSIX classes at construction (see the stage-0
// probe: \w and \d differ between JavaScript and ABAP regexes).
func (e *emitter) regexpRuntime() {
	e.buildRegexpRuntime("runtime.regexp", false)
	if e.jsRegexpUsed {
		e.buildRegexpRuntime("runtime.regexp_js", true)
		e.regexpJSSubclass()
	}
}

func (e *emitter) buildRegexpRuntime(id string, js bool) {
	if e.types[id] {
		return
	}
	e.types[id] = true
	name := e.name(id)
	e.files[name+".clas.abap"] = "CLASS " + name + ` DEFINITION PUBLIC CREATE PUBLIC.
PUBLIC SECTION.
DATA source TYPE string.
DATA flags TYPE string.
DATA posix TYPE string.
DATA excluded TYPE string.
DATA ignore_case TYPE abap_bool.
DATA global TYPE abap_bool.
TYPES: BEGIN OF group_name_type, index TYPE i, name TYPE string, END OF group_name_type.
TYPES group_names_type TYPE STANDARD TABLE OF group_name_type WITH DEFAULT KEY.
DATA group_names TYPE group_names_type.
METHODS constructor IMPORTING pattern TYPE string flags TYPE string excluded_pattern TYPE string OPTIONAL.
METHODS test IMPORTING p0 TYPE string RETURNING VALUE(result) TYPE abap_bool.
METHODS match_test IMPORTING p0 TYPE string RETURNING VALUE(result) TYPE abap_bool.
METHODS replace IMPORTING p0 TYPE string p1 TYPE string RETURNING VALUE(result) TYPE string.
PROTECTED SECTION.
PRIVATE SECTION.
METHODS class_hyphens IMPORTING pattern TYPE string RETURNING VALUE(result) TYPE string.
ENDCLASS.
CLASS ` + name + ` IMPLEMENTATION.
METHOD constructor.
DATA i TYPE i.
DATA n TYPE i.
DATA c TYPE string.
DATA in_class TYPE abap_bool.
DATA class_text TYPE string.
DATA class_end TYPE i.
DATA escaped TYPE abap_bool.
DATA whitespace TYPE string.
DATA dot_class TYPE string.
DATA normalized TYPE string.
DATA j TYPE i.
DATA group_count TYPE i.
DATA named_row TYPE group_name_type.
whitespace = ` + regexABAPString(jsWhitespaceMembers) + `.
dot_class = ` + regexABAPString(jsDotClass) + `.
me->flags = flags.
n = strlen( pattern ).
WHILE i < n.
  c = pattern+i(1).
  IF escaped = abap_true.
    escaped = abap_false.
    source = source && c.
  ELSEIF c = '\'.
    escaped = abap_true.
    source = source && c.
  ELSEIF c = '/' AND in_class = abap_false.
    source = source && '\/'.
  ELSEIF c = cl_abap_char_utilities=>newline.
    source = source && '\n'.
  ELSE.
    IF c = '['.
      in_class = abap_true.
    ELSEIF c = ']'.
      in_class = abap_false.
    ENDIF.
    source = source && c.
  ENDIF.
  i = i + 1.
ENDWHILE.
IF source IS INITIAL.
  source = '(?:)'.
ENDIF.
i = 0.
in_class = abap_false.
excluded = excluded_pattern.
normalized = class_hyphens( pattern ).
n = strlen( normalized ).
WHILE i < n.
  c = normalized+i(1).
  IF c = '\'.
    i = i + 1.
    IF i >= n.
      EXIT.
    ENDIF.
    c = normalized+i(1).
    CASE c.
      WHEN 'w'.
        IF in_class = abap_true.
          CONCATENATE posix 'A-Za-z0-9_' INTO posix RESPECTING BLANKS.
        ELSE.
          CONCATENATE posix '[A-Za-z0-9_]' INTO posix RESPECTING BLANKS.
        ENDIF.
      WHEN 'W'.
        IF in_class = abap_true.
          CONCATENATE posix '\W' INTO posix RESPECTING BLANKS.
        ELSE.
          CONCATENATE posix '[^A-Za-z0-9_]' INTO posix RESPECTING BLANKS.
        ENDIF.
      WHEN 'd'.
        IF in_class = abap_true.
          CONCATENATE posix '0-9' INTO posix RESPECTING BLANKS.
        ELSE.
          CONCATENATE posix '[0-9]' INTO posix RESPECTING BLANKS.
        ENDIF.
      WHEN 'D'.
        IF in_class = abap_true.
          CONCATENATE posix '\D' INTO posix RESPECTING BLANKS.
        ELSE.
          CONCATENATE posix '[^0-9]' INTO posix RESPECTING BLANKS.
        ENDIF.
      WHEN 's'.
        IF in_class = abap_true.
          CONCATENATE posix whitespace INTO posix RESPECTING BLANKS.
        ELSE.
          CONCATENATE posix '[' whitespace ']' INTO posix RESPECTING BLANKS.
        ENDIF.
      WHEN 'S'.
        IF in_class = abap_true.
          " A class that also holds \s ([\s\S]) matches every character:
          " the engine's \S with the JavaScript whitespace is the whole set.
          " \S alone would differ on non-ASCII spaces and refuses.
          IF class_text NS '\s'.
            RAISE EXCEPTION TYPE cx_sy_range_out_of_bounds.
          ENDIF.
          CONCATENATE posix '\S' INTO posix RESPECTING BLANKS.
        ELSE.
          CONCATENATE posix '[^' whitespace ']' INTO posix RESPECTING BLANKS.
        ENDIF.
      WHEN OTHERS.
        CONCATENATE posix '\' c INTO posix RESPECTING BLANKS.
    ENDCASE.
  ELSEIF in_class = abap_false AND c = '.' AND flags NA 's'.
    CONCATENATE posix dot_class INTO posix RESPECTING BLANKS.
  ELSEIF in_class = abap_false AND c = '^' AND flags NA 'm'.
    CONCATENATE posix '\A' INTO posix RESPECTING BLANKS.
  ELSEIF in_class = abap_false AND c = '$' AND flags NA 'm'.
    CONCATENATE posix '\z' INTO posix RESPECTING BLANKS.
  ELSEIF in_class = abap_false AND c = '('.
    CLEAR named_row.
    IF i + 3 < n.
      IF normalized+i(3) = '(?<' AND normalized+i(4) <> '(?<=' AND normalized+i(4) <> '(?<!'.
        j = i + 3.
        WHILE j < n.
          IF normalized+j(1) = '>'.
            EXIT.
          ENDIF.
          j = j + 1.
        ENDWHILE.
        named_row-name = substring( val = normalized off = i + 3 len = j - i - 3 ).
      ENDIF.
    ENDIF.
    IF named_row-name IS NOT INITIAL.
      group_count = group_count + 1.
      named_row-index = group_count.
      APPEND named_row TO group_names.
      CONCATENATE posix '(?P<' INTO posix RESPECTING BLANKS.
      i = i + 2.
    ELSE.
      IF i + 1 >= n.
        group_count = group_count + 1.
      ELSEIF normalized+i(2) <> '(?'.
        group_count = group_count + 1.
      ENDIF.
      CONCATENATE posix c INTO posix RESPECTING BLANKS.
    ENDIF.
  ELSE.
    IF c = '['.
      in_class = abap_true.
      class_end = i + 1.
      WHILE class_end < n.
        IF normalized+class_end(1) = '\'.
          class_end = class_end + 1.
        ELSEIF normalized+class_end(1) = ']'.
          EXIT.
        ENDIF.
        class_end = class_end + 1.
      ENDWHILE.
      class_text = substring( val = normalized off = i len = class_end - i ).
    ELSEIF c = ']'.
      in_class = abap_false.
    ENDIF.
    CONCATENATE posix c INTO posix RESPECTING BLANKS.
  ENDIF.
  i = i + 1.
ENDWHILE.
n = strlen( flags ).
i = 0.
WHILE i < n.
  c = flags+i(1).
  IF c = 'i'.
    ignore_case = abap_true.
  ELSEIF c = 'g'.
    global = abap_true.
  ENDIF.
  i = i + 1.
ENDWHILE.
ENDMETHOD.
METHOD test.
IF excluded IS NOT INITIAL.
  IF ignore_case = abap_true.
    FIND REGEX excluded IN p0 IGNORING CASE.
  ELSE.
    FIND REGEX excluded IN p0.
  ENDIF.
  IF sy-subrc = 0.
    RETURN.
  ENDIF.
ENDIF.
IF ignore_case = abap_true.
  FIND REGEX posix IN p0 IGNORING CASE.
ELSE.
  FIND REGEX posix IN p0.
ENDIF.
IF sy-subrc = 0.
  result = abap_true.
ENDIF.
ENDMETHOD.
METHOD match_test.
IF excluded IS NOT INITIAL.
  IF ignore_case = abap_true.
    FIND REGEX excluded IN p0 IGNORING CASE.
  ELSE.
    FIND REGEX excluded IN p0.
  ENDIF.
  IF sy-subrc = 0.
    RETURN.
  ENDIF.
ENDIF.
IF ignore_case = abap_true.
  FIND REGEX posix IN p0 IGNORING CASE.
ELSE.
  FIND REGEX posix IN p0.
ENDIF.
IF sy-subrc = 0.
  result = abap_true.
ENDIF.
ENDMETHOD.
METHOD replace.
IF p1 CS '$'.
  RAISE EXCEPTION TYPE cx_sy_range_out_of_bounds.
ENDIF.
result = p0.
IF excluded IS NOT INITIAL.
  IF ignore_case = abap_true.
    FIND REGEX excluded IN p0 IGNORING CASE.
  ELSE.
    FIND REGEX excluded IN p0.
  ENDIF.
  IF sy-subrc = 0.
    RETURN.
  ENDIF.
ENDIF.

IF global = abap_true.
  IF ignore_case = abap_true.
    REPLACE ALL OCCURRENCES OF REGEX posix IN result WITH p1 IGNORING CASE.
  ELSE.
    REPLACE ALL OCCURRENCES OF REGEX posix IN result WITH p1.
  ENDIF.
ELSE.
  IF ignore_case = abap_true.
    REPLACE REGEX posix IN result WITH p1 IGNORING CASE.
  ELSE.
    REPLACE REGEX posix IN result WITH p1.
  ENDIF.
ENDIF.
ENDMETHOD.
ENDCLASS.
`
	if e.matchUsed || e.jsRegexpUsed {
		arr := e.typ(hir.T(hir.Array, hir.T(hir.String)))
		file := name + ".clas.abap"
		e.files[file] = strings.Replace(e.files[file], "METHODS test IMPORTING", "METHODS match IMPORTING p0 TYPE string RETURNING VALUE(result) TYPE "+arr+".\nMETHODS test IMPORTING", 1)
		e.files[file] = strings.TrimSuffix(e.files[file], "ENDCLASS.\n") + `METHOD match.
DATA matches TYPE match_result_tab.
DATA hit TYPE match_result.
DATA group TYPE submatch_result.
DATA groups TYPE submatch_result_tab.
DATA part TYPE string.
IF excluded IS NOT INITIAL.
  IF ignore_case = abap_true.
    FIND REGEX excluded IN p0 IGNORING CASE.
  ELSE.
    FIND REGEX excluded IN p0.
  ENDIF.
  IF sy-subrc = 0.
    RETURN.
  ENDIF.
ENDIF.
IF global = abap_true.
  IF ignore_case = abap_true.
    FIND ALL OCCURRENCES OF REGEX posix IN p0 IGNORING CASE RESULTS matches.
  ELSE.
    FIND ALL OCCURRENCES OF REGEX posix IN p0 RESULTS matches.
  ENDIF.
ELSE.
  IF ignore_case = abap_true.
    FIND FIRST OCCURRENCE OF REGEX posix IN p0 IGNORING CASE RESULTS hit.
    IF sy-subrc = 0.
      APPEND hit TO matches.
    ENDIF.
  ELSE.
    FIND FIRST OCCURRENCE OF REGEX posix IN p0 RESULTS hit.
    IF sy-subrc = 0.
      APPEND hit TO matches.
    ENDIF.
  ENDIF.
ENDIF.
IF matches IS INITIAL.
  RETURN.
ENDIF.
CREATE OBJECT result.
LOOP AT matches INTO hit.
  IF global = abap_false.
    result->match_index = hit-offset.
    result->match_has_index = abap_true.
  ENDIF.
  part = p0+hit-offset(hit-length).
  APPEND part TO result->items.
  IF global = abap_false.
    groups = hit-submatches.
    LOOP AT groups INTO group.
      IF group-offset < 0.
        RAISE EXCEPTION TYPE cx_sy_range_out_of_bounds.
      ENDIF.
      part = p0+group-offset(group-length).
      APPEND part TO result->items.
    ENDLOOP.
  ENDIF.
ENDLOOP.
ENDMETHOD.
ENDCLASS.
`
	}
	e.files[name+".clas.abap"] = strings.TrimSuffix(e.files[name+".clas.abap"], "ENDCLASS.\n") + regexHyphensRuntime + "ENDCLASS.\n"
	if js {
		// This runtime always implements full JS state, even if only a lazy
		// literal's match/replace was the reason it was reached.
		old := e.execUsed
		e.execUsed = true
		e.regexpExecRuntime(name)
		e.regexpDynamicRuntime(name)
		e.regexpPCRERuntime(name)
		e.execUsed = old
	} else {
		e.regexpLegacyRuntime(name)
	}
	// A real kernel refuses an empty POSIX pattern (CX_SY_INVALID_REGEX);
	// JavaScript's new RegExp("") matches everywhere, as does (?:).
	e.files[name+".clas.abap"] = strings.Replace(e.files[name+".clas.abap"], "ENDMETHOD.\nMETHOD test.", "IF posix IS INITIAL.\n  posix = '(?:)'.\nENDIF.\nENDMETHOD.\nMETHOD test.", 1)
}

// dynamicRuntime emits the tagged union box for Dynamic values.
func (e *emitter) dynamicRuntime() {
	id := "runtime.dynamic"
	if e.types[id] {
		return
	}
	e.types[id] = true
	name := e.name(id)
	e.files[name+".clas.abap"] = "CLASS " + name + ` DEFINITION PUBLIC CREATE PUBLIC.
PUBLIC SECTION.
CONSTANTS: tag_string TYPE i VALUE 1, tag_class TYPE i VALUE 2, tag_ref TYPE i VALUE 3, tag_number TYPE i VALUE 4, tag_bigint TYPE i VALUE 11.
DATA tag TYPE i.
DATA sval TYPE string.
DATA nval TYPE f.
DATA number_special TYPE i.
DATA cval TYPE REF TO ` + e.name("runtime.classvalue") + `.
DATA oval TYPE REF TO object.
` + dynamicGraphDefinition(name) + `
METHODS is_number RETURNING VALUE(result) TYPE abap_bool.
METHODS as_number RETURNING VALUE(result) TYPE f.
METHODS type_of RETURNING VALUE(result) TYPE string.
METHODS to_string RETURNING VALUE(result) TYPE string.
METHODS is_string RETURNING VALUE(result) TYPE abap_bool.
METHODS is_function RETURNING VALUE(result) TYPE abap_bool.
METHODS as_string RETURNING VALUE(result) TYPE string.
METHODS as_classvalue RETURNING VALUE(result) TYPE REF TO ` + e.name("runtime.classvalue") + `.
METHODS as_ref RETURNING VALUE(result) TYPE REF TO object.
PROTECTED SECTION.
PRIVATE SECTION.
ENDCLASS.
CLASS ` + name + ` IMPLEMENTATION.
METHOD is_number.
result = xsdbool( tag = tag_number ).
ENDMETHOD.
METHOD as_number.
IF tag <> tag_number.
RAISE EXCEPTION TYPE cx_sy_move_cast_error.
ENDIF.
IF number_special <> 0.
RAISE EXCEPTION TYPE cx_sy_range_out_of_bounds.
ENDIF.
result = nval.
ENDMETHOD.
METHOD type_of.
CASE tag.
WHEN tag_bigint.
result = 'bigint'.
WHEN tag_string.
result = ` + "`string`" + `.
WHEN tag_number.
result = ` + "`number`" + `.
WHEN tag_class.
result = ` + "`function`" + `.
WHEN tag_boolean.
result = ` + "`boolean`" + `.
WHEN tag_ref OR tag_object OR tag_array OR tag_null.
result = ` + "`object`" + `.
WHEN OTHERS.
result = ` + "`undefined`" + `.
ENDCASE.
ENDMETHOD.
METHOD to_string.
DATA integer TYPE int8.
IF tag = tag_string OR tag = tag_bigint.
result = sval.
ELSEIF tag = tag_boolean.
IF bval = abap_true.
result = ` + "`true`" + `.
ELSE.
result = ` + "`false`" + `.
ENDIF.
ELSEIF tag = tag_null.
result = ` + "`null`" + `.
ELSEIF tag = tag_number.
CASE number_special.
WHEN 1.
result = 'NaN'.
RETURN.
WHEN 2.
result = 'Infinity'.
RETURN.
WHEN 3.
result = '-Infinity'.
RETURN.
ENDCASE.
IF nval <> trunc( nval ) OR nval > '9007199254740991' OR nval < '-9007199254740991'.
RAISE EXCEPTION TYPE cx_sy_range_out_of_bounds.
ENDIF.
integer = nval.
result = |{ integer }|.
ELSE.
RAISE EXCEPTION TYPE cx_sy_move_cast_error.
ENDIF.
ENDMETHOD.
METHOD is_string.
IF tag = tag_string.
  result = abap_true.
ENDIF.
ENDMETHOD.
METHOD is_function.
IF tag = tag_class.
  result = abap_true.
ENDIF.
ENDMETHOD.
METHOD as_string.
IF tag <> tag_string.
RAISE EXCEPTION TYPE cx_sy_move_cast_error.
ENDIF.
result = sval.
ENDMETHOD.
METHOD as_classvalue.
IF tag <> tag_class.
RAISE EXCEPTION TYPE cx_sy_move_cast_error.
ENDIF.
result = cval.
ENDMETHOD.
METHOD as_ref.
IF tag <> tag_ref.
RAISE EXCEPTION TYPE cx_sy_move_cast_error.
ENDIF.
result = oval.
ENDMETHOD.
` + dynamicGraphImplementation(name) + `
ENDCLASS.
`
}

// telemetryRuntime accumulates microsecond readings through rollover. The
// kernel counter wraps modulo 2^31 and stays non-negative (measured on A4H,
// open-steamgate inbox 045), so a backward step adds 2^31. Float arithmetic
// avoids overflowing i. It is telemetry only; no issue or deterministic
// observation depends on it.
func (e *emitter) telemetryRuntime() {
	id := "runtime.telemetry"
	if e.types[id] {
		return
	}
	e.types[id] = true
	name := e.name(id)
	e.files[name+".clas.abap"] = "CLASS " + name + ` DEFINITION PUBLIC CREATE PRIVATE.
PUBLIC SECTION.
CLASS-METHODS now RETURNING VALUE(result) TYPE f.
PROTECTED SECTION.
PRIVATE SECTION.
CLASS-DATA initialized TYPE abap_bool.
CLASS-DATA previous TYPE i.
CLASS-DATA elapsed TYPE f.
ENDCLASS.
CLASS ` + name + ` IMPLEMENTATION.
METHOD now.
DATA reading TYPE i.
DATA delta TYPE f.
GET RUN TIME FIELD reading.
IF initialized = abap_false.
initialized = abap_true.
previous = reading.
ELSE.
delta = CONV f( reading ) - CONV f( previous ).
IF delta < 0.
delta = delta + 2147483648.
ENDIF.
elapsed = elapsed + delta.
previous = reading.
ENDIF.
result = trunc( elapsed / 1000 ).
ENDMETHOD.
ENDCLASS.
`
}

// markArrays gives every emitted array class an empty marker interface when
// Array.isArray on a dynamic value needs to recognise a boxed array. Programs
// that do not ask keep their exact previous output.
func (e *emitter) markArrays() {
	if !e.isArrayUsed {
		return
	}
	mark := e.name("runtime.arraymark")
	e.files[mark+".intf.abap"] = "INTERFACE " + mark + " PUBLIC.\nENDINTERFACE.\n"
	for id := range e.types {
		if !strings.HasPrefix(id, "runtime."+string(hir.Array)+"<") {
			continue
		}
		file := e.name(id) + ".clas.abap"
		src, ok := e.files[file]
		if !ok {
			continue
		}
		e.files[file] = strings.Replace(src, "PUBLIC SECTION.\n", "PUBLIC SECTION.\nINTERFACES "+mark+".\n", 1)
	}
	for _, c := range e.p.Classes {
		if strings.HasPrefix(c.Name, "tuple.") {
			file := e.name(c.Name) + ".clas.abap"
			e.files[file] = strings.Replace(e.files[file], "PUBLIC SECTION.\n", "PUBLIC SECTION.\nINTERFACES "+mark+".\n", 1)
		}
	}
}
