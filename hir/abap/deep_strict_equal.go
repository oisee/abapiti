package abap

import "strings"

// util.isDeepStrictEqual over boxed graphs (emit-table-move.ts compares IR
// records). Primitives compare by SameValue except that -0 and +0 are not
// told apart (ABAP floating point has no observable sign of zero here);
// records compare their own key sets and values, arrays their own indices
// and length. Class instances, functions and graphs deeper than a bound
// (cycles) raise instead of approximating Node.
func (e *emitter) deepStrictRuntime() string {
	name := e.name("runtime.deepStrict")
	if e.types["runtime.deepStrict"] {
		return name
	}
	e.types["runtime.deepStrict"] = true
	e.ownKeysRuntime()
	r := strings.NewReplacer("$C", name, "$D", e.name("runtime.dynamic"), "$S", e.name("view.storage"), "$M", e.name("runtime.arraymark"),
		"$K", e.name("runtime.ownKeys"), "$T", e.name("view.refusal"))
	e.files[name+".clas.abap"] = r.Replace(`CLASS $C DEFINITION PUBLIC CREATE PUBLIC.
PUBLIC SECTION.
CLASS-METHODS equal IMPORTING a TYPE REF TO $D b TYPE REF TO $D RETURNING VALUE(result) TYPE abap_bool.
CLASS-METHODS compare IMPORTING a TYPE REF TO $D b TYPE REF TO $D depth TYPE i RETURNING VALUE(result) TYPE abap_bool.
CLASS-METHODS kind IMPORTING p0 TYPE REF TO $D RETURNING VALUE(result) TYPE i.
PROTECTED SECTION.
PRIVATE SECTION.
ENDCLASS.
CLASS $C IMPLEMENTATION.
METHOD equal.
result = compare( a = a b = b depth = 0 ).
ENDMETHOD.
METHOD kind.
DATA storage TYPE REF TO $S.
CASE p0->tag.
WHEN $D=>tag_object.
result = 2.
WHEN $D=>tag_array.
result = 1.
WHEN $D=>tag_ref.
IF p0->oval IS INSTANCE OF $M.
result = 1.
RETURN.
ENDIF.
IF p0->oval IS INSTANCE OF $S.
storage ?= p0->oval.
IF storage->structural( ) = abap_true.
result = 2.
RETURN.
ENDIF.
ENDIF.
RAISE EXCEPTION TYPE $T EXPORTING reason = 'deep_strict_equal.go: isDeepStrictEqual supports primitives, arrays and plain records only'.
WHEN $D=>tag_class.
RAISE EXCEPTION TYPE $T EXPORTING reason = 'deep_strict_equal.go: isDeepStrictEqual on functions is not lowered'.
WHEN OTHERS.
result = 0.
ENDCASE.
ENDMETHOD.
METHOD compare.
DATA ka TYPE i.
DATA kb TYPE i.
DATA key TYPE string.
DATA x TYPE REF TO $D.
DATA y TYPE REF TO $D.
IF a IS NOT BOUND OR b IS NOT BOUND.
result = xsdbool( a IS NOT BOUND AND b IS NOT BOUND ).
RETURN.
ENDIF.
IF depth > 2000.
RAISE EXCEPTION TYPE $T EXPORTING reason = 'deep_strict_equal.go: isDeepStrictEqual on cyclic or very deep graphs is not lowered'.
ENDIF.
IF a->tag = $D=>tag_number OR b->tag = $D=>tag_number.
IF a->tag <> b->tag.
RETURN.
ENDIF.
IF a->number_special <> 0 OR b->number_special <> 0.
result = xsdbool( a->number_special = b->number_special ).
ELSE.
result = xsdbool( a->nval = b->nval ).
ENDIF.
RETURN.
ENDIF.
ka = kind( a ).
kb = kind( b ).
IF ka = 0 OR kb = 0.
IF ka <> kb.
RETURN.
ENDIF.
result = a->strict_equals( b ).
RETURN.
ENDIF.
IF ka <> kb.
RETURN.
ENDIF.
IF a = b OR a->tag = $D=>tag_ref AND b->tag = $D=>tag_ref AND a->oval = b->oval.
result = abap_true.
RETURN.
ENDIF.
DATA list_a TYPE STANDARD TABLE OF string WITH DEFAULT KEY.
DATA list_b TYPE STANDARD TABLE OF string WITH DEFAULT KEY.
list_a = $K=>keys( a )->items.
list_b = $K=>keys( b )->items.
IF lines( list_a ) <> lines( list_b ).
RETURN.
ENDIF.
IF ka = 1.
IF compare( a = a->get( 'length' ) b = b->get( 'length' ) depth = depth + 1 ) = abap_false.
RETURN.
ENDIF.
ENDIF.
LOOP AT list_a INTO key.
READ TABLE list_b WITH KEY table_line = key TRANSPORTING NO FIELDS.
IF sy-subrc <> 0.
RETURN.
ENDIF.
ENDLOOP.
LOOP AT list_a INTO key.
x = a->get( key ).
y = b->get( key ).
IF compare( a = x b = y depth = depth + 1 ) = abap_false.
RETURN.
ENDIF.
ENDLOOP.
result = abap_true.
ENDMETHOD.
ENDCLASS.
`)
	return name
}
