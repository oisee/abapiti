package abap

import "strings"

// recordStringRuntime adds record_string to the dynamic class: JavaScript's
// ToString for the default sort key of an array or a plain record (Array.sort
// without a comparator, emit-go.mjs:563 sorts [name, components[]] pairs). An
// array joins its elements with "," (null, undefined and holes give ""), a
// plain record gives [object Object]. Callers pass only values the frontend
// certified as arrays or data records (default_sort.go), so a reference
// without view storage is a record; an own toString, valueOf or __proto__
// hook in structural storage, or other nominal storage, is refused.
func (e *emitter) recordStringRuntime() {
	if e.recordStringDone {
		return
	}
	e.recordStringDone = true
	e.liveRuntime()
	e.isArrayUsed = true
	d, storage, trap, mark := e.name("runtime.dynamic"), e.name("view.storage"), e.name("view.refusal"), e.name("runtime.arraymark")
	file := d + ".clas.abap"
	text := e.files[file]
	text = strings.Replace(text, "METHODS to_string", "METHODS record_string RETURNING VALUE(result) TYPE string.\nMETHODS to_string", 1)
	code := `METHOD record_string.
DATA item TYPE REF TO $D.
DATA adapter TYPE REF TO $S.
DATA length TYPE REF TO $D.
DATA count TYPE i.
DATA index TYPE i.
IF tag = tag_array.
LOOP AT items INTO item.
index = sy-tabix - 1.
IF index > 0.
result = result && ` + "`,`" + `.
ENDIF.
READ TABLE missing WITH TABLE KEY table_line = sy-tabix TRANSPORTING NO FIELDS.
IF sy-subrc <> 0 AND item IS BOUND AND item->tag <> tag_null.
result = result && item->record_string( ).
ENDIF.
ENDLOOP.
ELSEIF tag = tag_object.
READ TABLE entries WITH KEY k = ` + "`toString`" + ` TRANSPORTING NO FIELDS.
IF sy-subrc <> 0.
READ TABLE entries WITH KEY k = ` + "`valueOf`" + ` TRANSPORTING NO FIELDS.
ENDIF.
IF sy-subrc <> 0.
READ TABLE entries WITH KEY k = ` + "`__proto__`" + ` TRANSPORTING NO FIELDS.
ENDIF.
IF sy-subrc = 0.
RAISE EXCEPTION TYPE $E EXPORTING reason = ` + "`record string conversion requires the original default Object coercion hooks`" + `.
ENDIF.
result = ` + "`[object Object]`" + `.
ELSEIF tag = tag_ref.
IF oval IS NOT INSTANCE OF $S.
result = ` + "`[object Object]`" + `.
RETURN.
ENDIF.
adapter ?= oval.
IF oval IS INSTANCE OF $M.
length = adapter->get( ` + "`length`" + ` ).
count = length->nval.
DO count TIMES.
index = sy-index - 1.
IF index > 0.
result = result && ` + "`,`" + `.
ENDIF.
item = adapter->get( |{ index }| ).
IF item IS BOUND AND item->tag <> tag_null.
result = result && item->record_string( ).
ENDIF.
ENDDO.
ELSEIF adapter->structural( ) = abap_true.
IF adapter->has( ` + "`toString`" + ` ) = abap_true OR adapter->has( ` + "`valueOf`" + ` ) = abap_true.
RAISE EXCEPTION TYPE $E EXPORTING reason = ` + "`record string conversion requires the original default Object coercion hooks`" + `.
ENDIF.
result = ` + "`[object Object]`" + `.
ELSE.
RAISE EXCEPTION TYPE $E EXPORTING reason = ` + "`record string conversion refuses nominal storage`" + `.
ENDIF.
ELSE.
result = to_string( ).
ENDIF.
ENDMETHOD.
`
	text = strings.TrimSuffix(text, "ENDCLASS.\n") + strings.NewReplacer("$D", d, "$S", storage, "$E", trap, "$M", mark).Replace(code) + "ENDCLASS.\n"
	e.files[file] = text
}
