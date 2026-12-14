package tsfront

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// Step 4b (emit-table-move.ts:87): util.isDeepStrictEqual on IR records in
// ABAP. The A29 grid without signed zeros (ABAP does not tell -0 from +0;
// Node does) and without NaN (a plain ABAP number has no NaN carrier).
func TestDeepStrictEqualABAPNodeOracle(t *testing.T) {
	types := `export type T = {readonly k: 'int'} | {readonly k: 'table'; readonly row: T};
export type E = {readonly e: 'var'; readonly name: string; readonly type?: T}
  | {readonly e: 'field'; readonly base: E; readonly name: string}
  | {readonly e: 'call'; readonly args: readonly E[]; readonly sep: E | null}
  | {readonly e: 'int' | 'float'; readonly value: number; readonly type?: T};
`
	mjs := `import {isDeepStrictEqual} from "node:util";
/** @typedef {import("./types.ts").E} E */
/** @param {E} a @param {E} b @returns {string} */ function eq(a, b) { return isDeepStrictEqual(a, b) ? "1" : "0"; }
/** @param {string} n @returns {E} */ function v(n) { return {e: "var", name: n}; }
export class Probe {
  /** @returns {string} */ static run() {
    /** @type {E} */ const f1 = {e: "field", base: v("x"), name: "y"};
    /** @type {E} */ const f2 = {e: "field", base: {e: "var", name: "x"}, name: "y"};
    /** @type {E} */ const f3 = {e: "field", base: v("z"), name: "y"};
    /** @type {E} */ const u = {e: "var", name: "x", type: undefined};
    /** @type {E} */ const t1 = {e: "var", name: "x", type: {k: "table", row: {k: "int"}}};
    /** @type {E} */ const t2 = {name: "x", type: {k: "table", row: {k: "int"}}, e: "var"};
    /** @type {E} */ const n1 = {e: "float", value: 2.5};
    /** @type {E} */ const n2 = {e: "float", value: 2.5};
    /** @type {E} */ const i1 = {e: "int", value: 1};
    /** @type {E} */ const c1 = {e: "call", args: [v("a"), f1], sep: null};
    /** @type {E} */ const c2 = {e: "call", args: [v("a"), f2], sep: null};
    /** @type {E} */ const c3 = {e: "call", args: [v("a")], sep: null};
    /** @type {E} */ const c4 = {e: "call", args: [v("a"), f1], sep: v("s")};
    return [eq(f1, f2), eq(f1, f3), eq(f1, f1), eq(v("x"), u), eq(u, u), eq(t1, t2), eq(t1, v("x")), eq(n1, n2),
      eq(i1, {e: "float", value: 1}), eq(c1, c2), eq(c1, c3), eq(c1, c4), eq(c4, {e: "call", args: [v("a"), f2], sep: v("s")}), eq(f1, v("y"))].join("");
  }
}
`
	dir := t.TempDir()
	os.WriteFile(filepath.Join(dir, "types.ts"), []byte(types), 0600)
	os.WriteFile(filepath.Join(dir, "probe.mjs"), []byte(mjs), 0600)
	os.WriteFile(filepath.Join(dir, "tsconfig.json"), []byte(`{"compilerOptions":{"strict":true,"target":"ES2022","module":"nodenext","allowImportingTsExtensions":true,"noEmit":true,"allowJs":true},"include":["*.mjs","*.ts"]}`), 0600)
	out, err := exec.Command("node", "--input-type=module", "-e", `import {Probe} from `+fmt.Sprintf("%q", filepath.Join(dir, "probe.mjs"))+`;console.log(Probe.run())`).CombinedOutput()
	if err != nil {
		t.Fatal(err, string(out))
	}
	want := strings.TrimSuffix(string(out), "\n")
	p, err := Load(filepath.Join(dir, "tsconfig.json"))
	if err != nil {
		t.Fatal(err)
	}
	prog, diags, err := p.Lower([]string{"probe.mjs", "types.ts"})
	if err != nil {
		t.Fatal(err)
	}
	for _, d := range diags {
		if !strings.HasPrefix(d.Category, "note-") {
			t.Errorf("lower: %s", d)
		}
	}
	storageABAPProbe(t, prog, "probe.mjs.Probe", want, "")
}
