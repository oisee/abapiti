package tsfront

import (
	"strings"
	"testing"
)

// emit-table-move.ts:73 (step 4b): [...text.matchAll(/re/g)] in ABAP, with
// an empty match that must advance lastIndex for the iteration to end.
func TestMatchAllABAPNodeOracle(t *testing.T) {
	source := `class Probe {static run():string {
const text = "CALL METHOD o->('A'). x=>( b ). ASSIGN (c) TO <f>.";
const names = [...text.matchAll(/(?:->|=>)\s*\(\s*([^)]*)\)/g)].map((m) => m[1].trim());
const empty = [..."ab".matchAll(/x*/g)].length;
return names.join("|") + "#" + empty;
}}`
	want := strings.TrimSuffix(conversionOracle(t, source), "\n")
	if want != "'A'|b#3" {
		t.Fatalf("node oracle %q", want)
	}
	p := lowerStatementsProbe(t, map[string]string{"probe.ts": source}, []string{"probe.ts"})
	storageABAPProbe(t, p, "probe.ts.Probe", want, "")
}
