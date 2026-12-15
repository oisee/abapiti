package tsfront

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// Step 4b (frontend-expressions-calls.mjs:112, leafTypes): after
// `if (isExpr(item.node, Expressions.Source)) return ...` is false, TypeScript
// narrows the optional SyntaxNode slot to the members without ExpressionNode,
// although an ExpressionNode of another kind still takes that branch. The
// narrowed union is a nominal interface in ABAP; the ExpressionNode class
// provides its members, so it must implement it for the checked cast to
// succeed. Unchecked JavaScript (checkJs false) like gogen's frontend.
func TestNarrowedUnionAdmitsMemberClassABAPNodeOracle(t *testing.T) {
	types := `export class Ex {
  readonly kind: string;
  constructor(kind: string) { this.kind = kind; }
  name(): string { return "ex:" + this.kind; }
  first(): Tok { return new Tok("t" + this.kind); }
  extra(): string { return "e"; }
}
export class Tok {
  readonly text: string;
  constructor(text: string) { this.text = text; }
  name(): string { return "tok:" + this.text; }
  first(): Tok { return this; }
  extra(): string { return "t"; }
}
export class Stmt {
  name(): string { return "stmt"; }
  first(): Tok { return new Tok("s"); }
  extra(): string { return "s"; }
}
export class Other {
  name(): string { return "other"; }
  first(): Tok { return new Tok("o"); }
}
export type SyntaxNode = Ex | Tok | Stmt | Other;
export interface Item { node?: SyntaxNode; hint?: string }
`
	mjs := `import {Ex, Tok, Stmt, Other} from "./types.ts";
/** @param {unknown} n @param {string} kind @returns {n is Ex} */ const isEx = (n, kind) => n instanceof Ex && n.kind === kind;
/** @param {import("./types.ts").SyntaxNode} n @returns {string} */ function operand(n) { return n.name() + "/" + n.first().name(); }
/** @param {Tok | Stmt} n @returns {string} */ function extra(n) { return n.extra(); }
export class Probe {
  /** @param {import("./types.ts").Item} item @returns {string} */ static leaf(item) {
    if (isEx(item.node, "source")) return "S";
    if (item.node instanceof Other) return "O";
    return operand(item.node) + "/" + extra(item.node);
  }
  /** @returns {string} */ static run() {
    /** @type {import("./types.ts").Item[]} */ const items = [{node: new Ex("field")}, {node: new Tok("x")}, {node: new Stmt()}, {node: new Ex("source")}, {node: new Other()}];
    return items.map((item) => Probe.leaf(item)).join("|");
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
	// Ex implements the wide view and the narrowed Tok|Stmt view.
	for _, c := range prog.Classes {
		if c.Name != "types.ts.Ex" {
			continue
		}
		views := 0
		for _, i := range c.Implements {
			if strings.HasPrefix(i, "union.") {
				views++
			}
		}
		if views != 2 {
			t.Fatalf("Ex implements %v, want the wide and the narrowed union view", c.Implements)
		}
	}
	storageABAPProbe(t, prog, "probe.mjs.Probe", want, "")
}
