package tsfront

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// Step 4b (emit-go.mjs:1006-1012), the shape gogen has: the frontend builds
// its method records with FrontendLocal objects, and the emitter reads them
// as Local through its Method view. Each element read wraps the stored object
// in a new reference box and a new Local view; Set<Local> and Map<Local, _>
// must still see one object.
func TestLiveViewIdentityOverFrontendRecordsABAPNodeOracle(t *testing.T) {
	types := `export type Kind = {k: "int"} | {k: "string"; len?: number};
export interface FrontendLocal { name: string; type: Kind; origin: string }
export interface FrontendMethod { name: string; locals: FrontendLocal[] }
export interface Local { readonly name: string; readonly type: Kind; readonly value?: string }
export interface Method { readonly name: string; readonly locals: readonly Local[] }
`
	mjs := `/** @param {import("./types.ts").Method} m @returns {string} */ function emit(m) {
  /** @type {{locals: import("./types.ts").Local[]}[]} */ const sites = [{locals: m.locals.filter((l) => l.type.k === "int")}];
  /** @type {Set<import("./types.ts").Local>} */ const sunk = new Set();
  for (const site of sites) for (const l of site.locals) sunk.add(l);
  /** @type {Map<import("./types.ts").Local, number>} */ const seen = new Map();
  m.locals.forEach((l, i) => seen.set(l, i));
  return m.locals.filter((l) => !sunk.has(l)).map((l) => l.name).join(",") + "|" + String(sunk.size) + "|" + String(seen.size) + "|" + String(seen.get(m.locals[2]));
}
/** @returns {import("./types.ts").FrontendMethod} */ function front() {
  /** @type {import("./types.ts").FrontendLocal[]} */ const locals = [];
  locals.push({name: "a", type: {k: "int"}, origin: "x"});
  locals.push({name: "b", type: {k: "string", len: 3}, origin: "y"});
  locals.push({name: "c", type: {k: "int"}, origin: "z"});
  return {name: "M", locals};
}
export class Probe {
  /** @returns {string} */ static run() {
    /** @type {import("./types.ts").Local} */ const parsed = JSON.parse('{"name": "p", "type": {"k": "int"}}');
    return emit(front()) + "|" + parsed.name;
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
