package tsfront

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/oisee/abapiti/hir"
)

// frontend-provenance.mjs:94/111: file.getStatements().filter(...) and
// getStatic().some(...) on receivers the checker types any. The calls go
// through the checked array view; a non-array receiver raises. slice,
// concat, includes and indexOf are String methods too and keep the checked
// string path; join over dynamic elements and reduce stay refused.
func TestStep4DynamicArrayMethodsNodeOracle(t *testing.T) {
	runMjsOracleTypes(t, `export class Tok { readonly v: number; constructor(v: number) { this.v = v; } getV(): number { return this.v; } }
export class Stmt { readonly toks: Tok[]; constructor(toks: Tok[]) { this.toks = toks; } getTokens(): Tok[] { return this.toks; } }
`, `import {Stmt, Tok} from "./types.ts";
/** @param {any} xs @param {any} ys @returns {string} */
function shapes(xs, ys) {
  /** @type {string[]} */ const out = [];
  const kept = xs.filter((s) => !s.getTokens().some((t) => t.getV() === -1));
  out.push(String(kept.length));
  out.push(String(xs.every((s) => s.getTokens().length !== 0) ? "all" : "notall"));
  out.push(String(xs.map((s) => s.getTokens()).length));
  let n = 0;
  xs.forEach((s) => { if (s.getTokens().length !== 0) n += 1; });
  out.push(String(n));
  out.push(String(xs.find((s) => s.getTokens().length === 2) === undefined ? "none" : "found"));
  out.push(String(xs.findIndex((s) => s.getTokens().length === 1)));
  out.push(String(ys.flatMap((y) => [y, y]).length));
  return out.join(",");
}
export class Probe {
  /** @returns {string} */ static run() {
    const xs = [new Stmt([new Tok(1), new Tok(2)]), new Stmt([new Tok(-1)]), new Stmt([new Tok(3)])];
    return shapes(xs, ["a", "b", "c"]);
  }
}
`, true, true)
}

// A receiver that is not an array raises in the view, naming the site,
// instead of answering an empty result.
func TestStep4DynamicArrayMethodRefusesNonArray(t *testing.T) {
	dir := t.TempDir()
	os.WriteFile(filepath.Join(dir, "probe.mjs"), []byte(`/** @param {any} x @returns {number} */
function kept(x) { return x.filter((y) => y).length + (x.some((y) => y) ? 1 : 0); }
export class Probe {
  /** @returns {number} */ static run() { return kept({filter: 1}); }
}
`), 0600)
	os.WriteFile(filepath.Join(dir, "tsconfig.json"), []byte(`{"compilerOptions":{"strict":true,"target":"ES2022","module":"nodenext","noEmit":true,"allowJs":true},"include":["*.mjs"]}`), 0600)
	p, err := Load(filepath.Join(dir, "tsconfig.json"))
	if err != nil {
		t.Fatal(err)
	}
	prog, diags, err := p.Lower([]string{"probe.mjs"})
	if err != nil {
		t.Fatal(err)
	}
	for _, d := range diags {
		if !strings.HasPrefix(d.Category, "note-") {
			t.Fatalf("lower: %s", d)
		}
	}
	if errs := hir.Verify(prog); len(errs) != 0 {
		t.Fatal(errs[0])
	}
	got := runGoHIR(t, prog, fmt.Sprintf(`defer func(){ fmt.Println("refused:", recover()) }(); fmt.Println(%s())`, goEntry("probe.mjs.Probe", "run")))
	if !strings.Contains(got, "refused: probe.mjs:2:") || !strings.Contains(got, "requires array storage") {
		t.Fatalf("non-array receiver did not refuse at the call site: %q", got)
	}
}
