package abap

import (
	"fmt"
	"strings"
	"testing"

	"github.com/oisee/abapiti/hir"
)

// Step 4b (frontend-expressions-calls.mjs:113): after `if (isExpr(node,
// Source)) ...`, TypeScript narrows node to the union without ExpressionNode
// although an ExpressionNode of another kind still flows there, and widens it
// back at the call. The round trip must not check the unsound narrowing.
func TestNarrowThenWidenInterfaceCast(t *testing.T) {
	wide, narrow := hir.T(hir.InterfaceRef), hir.T(hir.InterfaceRef)
	wide.Name, narrow.Name = "Wide", "Narrow"
	name := &hir.Method{Name: "name", Result: str}
	expr := &hir.Class{Name: "Expr", Implements: []string{"Wide"}, Methods: []*hir.Method{method("name", str, ret(hir.L(str, "expr")))}}
	tok := &hir.Class{Name: "Tok", Implements: []string{"Wide", "Narrow"}, Methods: []*hir.Method{method("name", str, ret(hir.L(str, "tok")))}}
	pass := method("pass", wide, ret(&hir.Expr{Kind: hir.Cast, Type: wide, X: &hir.Expr{Kind: hir.Cast, Type: narrow, X: hir.V("n", wide)}}))
	pass.Static = true
	pass.Params = []hir.Param{{Name: "n", Type: wide}}
	run := method("run", str, ret(&hir.Expr{Kind: hir.VirtualCall, Type: str, Name: "name", X: &hir.Expr{Kind: hir.DirectCall, Owner: "Probe", Name: "pass", Type: wide, Args: []*hir.Expr{&hir.Expr{Kind: hir.Cast, Type: wide, X: newObj(hir.Ref("Expr"))}}}}))
	run.Static = true
	p := &hir.Program{
		Interfaces: []*hir.Interface{{Name: "Wide", Methods: []*hir.Method{name}}, {Name: "Narrow", Methods: []*hir.Method{name}}},
		Classes:    []*hir.Class{expr, tok, {Name: "Probe", Methods: []*hir.Method{pass, run}}},
	}
	files, names, err := emitABAPNamed(t, p)
	if err != nil {
		t.Fatal(err)
	}
	owner := names.Get("Probe")
	if strings.Contains(files[owner+".clas.abap"], "TYPE REF TO "+names.Get("Narrow")) {
		t.Fatalf("narrowing round trip still casts through %s:\n%s", names.Get("Narrow"), files[owner+".clas.abap"])
	}
	files[owner+".clas.testclasses.abap"] = fmt.Sprintf("CLASS ltcl_cast DEFINITION FOR TESTING DURATION SHORT RISK LEVEL HARMLESS.\nPRIVATE SECTION.\nMETHODS check FOR TESTING.\nENDCLASS.\nCLASS ltcl_cast IMPLEMENTATION.\nMETHOD check.\nDATA actual TYPE string.\nactual = %s=>%s( ).\ncl_abap_unit_assert=>assert_equals( act = actual exp = `expr` ).\nENDMETHOD.\nENDCLASS.\n", owner, names.Get("member.run"))
	storageHostFixture(t, files, owner)
}
