package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// emit-abap needs nothing outside this binary: with an empty PATH there is no
// node to start, and the project still becomes ABAP.
func TestEmitABAPWithoutNode(t *testing.T) {
	dir := t.TempDir()
	for name, text := range map[string]string{
		"tsconfig.json": `{"compilerOptions":{"strict":true,"target":"es2022"},"files":["fib.ts","bad.ts"]}`,
		"fib.ts":        `export class Fib { static of(n: number): number { let a = 0, b = 1; for (let i = 0; i < n; i++) { const t = a + b; a = b; b = t; } return a; } }`,
		"bad.ts":        `export class Bad { static run(): void { eval("unreviewed"); } }`,
	} {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(text), 0600); err != nil {
			t.Fatal(err)
		}
	}
	t.Setenv("PATH", t.TempDir())
	config := filepath.Join(dir, "tsconfig.json")

	strict := newEmitABAPCmd()
	strict.SilenceErrors, strict.SilenceUsage = true, true
	strict.SetArgs([]string{"--tsconfig", config, "-o", filepath.Join(dir, "refused"), "fib.ts", "bad.ts"})
	if err := strict.Execute(); err == nil {
		t.Fatal("default emission accepted unsupported eval")
	}

	out := filepath.Join(dir, "abap")
	emit := newEmitABAPCmd()
	emit.SetArgs([]string{"--tsconfig", config, "-o", out, "fib.ts"})
	if err := emit.Execute(); err != nil {
		t.Fatal(err)
	}
	entries, err := os.ReadDir(out)
	if err != nil {
		t.Fatal(err)
	}
	var classes []string
	fib := false
	for _, e := range entries {
		if !strings.HasSuffix(e.Name(), ".clas.abap") {
			continue
		}
		classes = append(classes, e.Name())
		src, err := os.ReadFile(filepath.Join(out, e.Name()))
		if err != nil {
			t.Fatal(err)
		}
		if strings.Contains(string(src), "CLASS ") && strings.Contains(string(src), "METHOD ") && strings.Contains(strings.ToLower(string(src)), "of") {
			fib = true
		}
	}
	if len(classes) == 0 || !fib {
		t.Fatalf("no ABAP class with a method was emitted: %v", classes)
	}
	names, err := os.ReadFile(filepath.Join(out, "names.json"))
	if err != nil || !strings.Contains(string(names), "fib.ts") {
		t.Fatalf("names.json does not map back to fib.ts: %v\n%.400s", err, names)
	}
}
