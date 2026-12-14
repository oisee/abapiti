package abap

import (
	"fmt"
	"os/exec"
	"strings"
	"testing"

	"github.com/oisee/abapiti/hir"
)

// `token.getStart() instanceof abaplint.VirtualPosition` (step 4b,
// frontend-provenance.mjs:95): an untyped left operand against a class value.
// Only a boxed reference to a described instance walks the class chain.
func TestDynamicInstanceOfClassValue(t *testing.T) {
	oracle, err := exec.Command("node", "-e", `class Base{}class Child extends Base{}class Other{}const C=Base;process.stdout.write([new Child instanceof C,new Other instanceof C,"x" instanceof C,{} instanceof C].join(","))`).Output()
	if err != nil || string(oracle) != "true,false,false,false" {
		t.Fatalf("node oracle: %v %q", err, oracle)
	}
	dyn, cv := hir.T(hir.Dynamic), hir.T(hir.ClassValue)
	is := func(x *hir.Expr) *hir.Expr {
		return &hir.Expr{Kind: hir.InstanceOf, X: rt("dynamic.of", x, dyn), Y: &hir.Expr{Kind: hir.ClassOf, Owner: "Base", Type: cv}, Type: boolean}
	}
	static := func(m *hir.Method) *hir.Method { m.Static = true; return m }
	probe := &hir.Class{Name: "IsProbe", Methods: []*hir.Method{
		static(method("child", boolean, ret(is(newObj(hir.Ref("Child")))))),
		static(method("other", boolean, ret(is(newObj(hir.Ref("Other")))))),
		static(method("text", boolean, ret(is(hir.L(str, "x"))))),
	}}
	p := &hir.Program{Classes: []*hir.Class{{Name: "Base"}, {Name: "Child", Super: "Base"}, {Name: "Other"}, probe}}
	files, names, err := emitABAPNamed(t, p)
	if err != nil {
		t.Fatal(err)
	}
	owner := names.Get("IsProbe")
	if src := files[owner+".clas.abap"]; strings.Contains(src, "TYPE REF TO "+names.Get("runtime.dynamic")) && !strings.Contains(src, "=>tag_ref AND") {
		t.Fatalf("instanceof calls classOf on the dynamic box:\n%s", src)
	}
	unit := "CLASS ltcl_is DEFINITION FOR TESTING DURATION SHORT RISK LEVEL HARMLESS.\nPRIVATE SECTION.\nMETHODS check FOR TESTING.\nENDCLASS.\nCLASS ltcl_is IMPLEMENTATION.\nMETHOD check.\nDATA flag TYPE abap_bool.\n"
	for _, c := range []struct {
		m    string
		want bool
	}{{"child", true}, {"other", false}, {"text", false}} {
		assert := "assert_false"
		if c.want {
			assert = "assert_true"
		}
		unit += fmt.Sprintf("flag = %s=>%s( ).\ncl_abap_unit_assert=>%s( flag ).\n", owner, names.Get("member."+c.m), assert)
	}
	unit += "ENDMETHOD.\nENDCLASS.\n"
	files[owner+".clas.testclasses.abap"] = unit
	storageHostFixture(t, files, owner)
}
