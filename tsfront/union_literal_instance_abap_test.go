package tsfront

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// Step 4b (emit-local-constants.ts:27, localConstantDeclarations): helpers is
// ConstantDeclarationHelpers | JsDeclarations, a union discriminated by an
// optional `js`. emit-go.mjs passes {type, literal} (no js) and emit-js.mjs
// passes {js: true, zero, literal}; reading helpers.js must work on both
// object-literal instances behind the union reference.
func TestUnionOfLiteralInstancesABAPNodeOracle(t *testing.T) {
	types := `export interface Constant { readonly go: string; readonly value?: string }
export interface GoHelpers { readonly js?: false; readonly type: (c: Constant) => string; readonly literal: (c: Constant) => string }
interface JsHelpers { readonly js: true; readonly literal: (c: Constant) => string }
export function declarations(consts: readonly Constant[], helpers: GoHelpers | JsHelpers): string[] {
  return consts.map((c): string => helpers.js ? "const " + c.go + " = " + helpers.literal(c) + ";" : "var " + c.go + " " + helpers.type(c) + " = " + helpers.literal(c));
}
`
	mjs := `import {declarations} from "./types.ts";
/** @param {import("./types.ts").Constant} c @returns {string} */ function goType(c) { return c.value === undefined ? "int32" : "string"; }
/** @param {import("./types.ts").Constant} c @returns {string} */ function lit(c) { return c.value === undefined ? "0" : JSON.stringify(c.value); }
export class Probe {
  /** @returns {string} */ static run() {
    /** @type {import("./types.ts").Constant[]} */ const consts = [{go: "a", value: "x"}, {go: "b"}];
    const goOut = declarations(consts, {type: goType, literal: lit});
    const jsOut = declarations(consts, {js: true, literal: lit});
    return [...goOut, ...jsOut].join("|");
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
