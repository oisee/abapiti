package tsfront

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// Step 4b (frontend.mjs:479, localClasses): a LocalClass record holds the
// closure `getMainABAPFile: () => file`, typed () => ABAPFile, and is read
// later through the ClassObject view, whose getMainABAPFile(): ABAPFile |
// undefined is another nominal function interface. TypeScript assigns one to
// the other; the closure must pass the checked cast of the view read.
func TestClosureResultWideningThroughViewABAPNodeOracle(t *testing.T) {
	types := `export class File {
  readonly n: string;
  constructor(n: string) { this.n = n; }
}
export interface Local { name: string; owner: string; file: File; getName(): string; getMainFile(): File; }
export interface ClassObj { getName(): string; getMainFile(): File | undefined; obj?: string }
`
	mjs := `import {File} from "./types.ts";
/** @param {string} name @returns {import("./types.ts").Local[]} */ function locals(name) {
  const f = new File(name.toLowerCase());
  /** @type {import("./types.ts").Local[]} */ const out = [];
  out.push({name, owner: "O", file: f, getName: () => name, getMainFile: () => f});
  return out;
}
/** @param {import("./types.ts").ClassObj} c @returns {string} */ function main(c) { return c.getName() + ":" + (c.getMainFile()?.n ?? "-"); }
export class Probe {
  /** @returns {string} */ static run() {
    return [...locals("A"), ...locals("B")].map((l) => main(l)).join("|");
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
