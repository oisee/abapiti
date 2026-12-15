package tsfront

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// Step 4b (emit-go.mjs:346, emitGo): the frontend's program record holds
// consts: Map<string, FrontendConstant>, and emitGo reads it through its
// Program view as Map<string, Constant>. The view read cast the stored Map to
// the other Map class; it must view it instead.
func TestMapFieldReadThroughViewABAPNodeOracle(t *testing.T) {
	types := `export type Kind = {k: "int"} | {k: "string"; len?: number};
export interface FrontendConstant { go: string; type: Kind; value?: string | Record<string, string | undefined> }
export interface FrontendProgram { name: string; consts: Map<string, FrontendConstant>; extra: string }
export type Literal = string | number | {readonly [name: string]: Literal | undefined};
export interface Constant { readonly type: Kind; readonly value?: Literal; readonly go?: string }
export interface Program { readonly name: string; readonly consts?: Map<string, Constant> }
`
	mjs := `/** @param {Map<any, import("./types.ts").FrontendConstant>} m @returns {number} */ function count(m) { return m.size; }
/** @param {import("./types.ts").Program} p @returns {string} */ function emit(p) {
  /** @type {Map<string, import("./types.ts").Constant>} */ const consts = p.consts ?? new Map();
  /** @type {string[]} */ const parts = [];
  for (const [k, c] of consts) parts.push(k + "=" + (c.go ?? "-") + "/" + c.type.k + "/" + String(c.value));
  return p.name + ":" + parts.join(",");
}
/** @param {string} name @returns {import("./types.ts").FrontendProgram} */ function front(name) {
  /** @type {Map<string, import("./types.ts").FrontendConstant>} */ const consts = new Map();
  consts.set("A", {go: "a", type: {k: "int"}, value: "1"});
  consts.set("B", {go: "b", type: {k: "string", len: 3}});
  return {name, consts, extra: "x"};
}
export class Probe {
  /** @returns {string} */ static run() {
    const p = front("P");
    /** @type {import("./types.ts").Constant} */ const parsed = JSON.parse('{"type": {"k": "int"}, "go": "z"}');
    return emit(p) + "|" + String(count(p.consts)) + "|" + (parsed.go ?? "-");
  }
}
`
	dir := t.TempDir()
	os.WriteFile(filepath.Join(dir, "types.ts"), []byte(types), 0600)
	os.WriteFile(filepath.Join(dir, "probe.mjs"), []byte(mjs), 0600)
	os.WriteFile(filepath.Join(dir, "tsconfig.json"), []byte(`{"compilerOptions":{"strict":true,"target":"ES2022","module":"nodenext","allowImportingTsExtensions":true,"noEmit":true,"allowJs":true,"checkJs":false},"include":["*.mjs","*.ts"]}`), 0600)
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
