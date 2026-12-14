package abap

import (
	"fmt"
	"os/exec"
	"strings"
	"testing"

	"github.com/oisee/abapiti/hir"
)

// A promise probe (`result?.then`) on a nominal instance without view
// storage: the key no class declares reads undefined, a declared slot keeps
// the refusal (step 4b, observeParse in OSG's frontend-inventory.mjs).
func TestDynamicGetAbsentKeyOnNominalReference(t *testing.T) {
	oracle, err := exec.Command("node", "-e", `class Registry{constructor(){this.files=1}parse(){return this}}const o=new Registry;if(o.then!==undefined||o.files!==1)process.exit(1);process.stdout.write("ok")`).Output()
	if err != nil || string(oracle) != "ok" {
		t.Fatalf("node oracle: %v %q", err, oracle)
	}
	dyn := hir.T(hir.Dynamic)
	obj := func() *hir.Expr { return rt("dynamic.of", newObj(hir.Ref("Registry")), dyn) }
	static := func(m *hir.Method) *hir.Method { m.Static = true; return m }
	registry := &hir.Class{Name: "Registry", Fields: []hir.Field{{Name: "files", Type: hir.T(hir.Number)}},
		Methods: []*hir.Method{method("parse", hir.Ref("Registry"), ret(&hir.Expr{Kind: hir.This, Type: hir.Ref("Registry")}))}}
	probe := &hir.Class{Name: "ThenProbe", Methods: []*hir.Method{
		static(method("thenAbsent", boolean, ret(rt("dynamic.isNullish", rt("dynamic.get", obj(), dyn, hir.L(str, "then")), boolean)))),
		static(method("filesRead", boolean, ret(rt("dynamic.isNullish", rt("dynamic.get", obj(), dyn, hir.L(str, "files")), boolean)))),
		// The constructor read puts its own prefix in front of dynamic.get, as in step 4b.
		static(method("ctorName", str, ret(rt("dynamic.recordString", rt("dynamic.get", rt("dynamic.get", obj(), dyn, hir.L(str, "constructor")), dyn, hir.L(str, "name")), str)))),
		// Activates the live view ABI and the descriptors, as in the step-4b program.
		static(method("remove", boolean, ret(rt("dynamic.delete", obj(), boolean, hir.L(str, "files"))))),
		static(method("isRegistry", boolean, ret(&hir.Expr{Kind: hir.InstanceOf, X: newObj(hir.Ref("Registry")), Y: &hir.Expr{Kind: hir.ClassOf, Owner: "Registry", Type: hir.T(hir.ClassValue)}, Type: boolean}))),
	}}
	// A structural shape with a `then` slot (sqlscript-types.ts has one) answers
	// through its own view storage and does not make the key present.
	caseNode := &hir.Class{Name: "CaseNode", Structural: true, Fields: []hir.Field{{Name: "then", Type: str}}}
	p := &hir.Program{Classes: []*hir.Class{registry, caseNode, probe}}
	files, names, err := emitABAPNamed(t, p)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(files[names.Get("CaseNode")+".clas.abap"], "INTERFACES "+names.Get("view.storage")+".") {
		t.Fatal("structural shape lacks view storage")
	}
	dynamic := files[names.Get("runtime.dynamic")+".clas.abap"]
	if !strings.Contains(dynamic, "WHEN `then`.") {
		t.Fatalf("dynamic.get has no absent-key answer for `then`:\n%s", dynamic)
	}
	for _, declared := range []string{"files", "parse", "constructor"} {
		if strings.Contains(dynamic, "WHEN `"+declared+"`.\nRETURN.") || strings.Contains(dynamic, "WHEN `"+declared+"`.\n    RETURN.") {
			t.Fatalf("declared key %q answered as absent", declared)
		}
	}
	owner := names.Get("ThenProbe")
	unit := "CLASS ltcl_then DEFINITION FOR TESTING DURATION SHORT RISK LEVEL HARMLESS.\nPRIVATE SECTION.\nMETHODS check FOR TESTING.\nENDCLASS.\nCLASS ltcl_then IMPLEMENTATION.\nMETHOD check.\nDATA flag TYPE abap_bool.\nDATA refused TYPE abap_bool.\n"
	unit += fmt.Sprintf("flag = %s=>%s( ).\ncl_abap_unit_assert=>assert_true( flag ).\n", owner, names.Get("member.thenAbsent"))
	unit += fmt.Sprintf("TRY.\nflag = %s=>%s( ).\nCATCH %s.\nrefused = abap_true.\nENDTRY.\ncl_abap_unit_assert=>assert_true( refused ).\n", owner, names.Get("member.filesRead"), names.Get("view.refusal"))
	unit += "ENDMETHOD.\nENDCLASS.\n"
	files[owner+".clas.testclasses.abap"] = unit
	storageHostFixture(t, files, owner)
}
