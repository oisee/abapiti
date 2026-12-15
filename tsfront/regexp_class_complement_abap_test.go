package tsfront

import (
	"strings"
	"testing"
)

// Step 4b (sink-locals.ts:123, generatedBindings): the binding scanner
// pattern, [\s\S] inside a lazy global pattern. The lazy quantifier already routes it to the JavaScript
// engine path, where the complemented shorthand is expressible.
func TestRegexpClassComplementABAPNodeOracle(t *testing.T) {
	source := `class Probe {static run(): string {
const source = "a = 1; // note\nb = \"x//y\"; /* block\n*/ c = 'q'; d = ` + "`t`" + `;";
const code = source.replace(/\/\/[^\n]*|\/\*[\s\S]*?\*\/|"(?:\\[\s\S]|[^"\\])*"|'(?:\\[\s\S]|[^'\\])*'|` + "`[^`]*`" + `/g,
  (text) => text.replace(/[^\n]/g, " "));
return code.split("\n").map((l) => l.trimEnd()).join("|");
}}`
	want := strings.TrimSuffix(conversionOracle(t, source), "\n")
	p := lowerStatementsProbe(t, map[string]string{"probe.ts": source}, []string{"probe.ts"})
	storageABAPProbe(t, p, "probe.ts.Probe", want, "")
}
