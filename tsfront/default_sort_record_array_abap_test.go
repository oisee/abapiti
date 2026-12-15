package tsfront

import (
	"strings"
	"testing"
)

// Step 4b (emit-go.mjs:563, rttiStructs): [...program.rtti.structs].sort()
// sorts [name, components[]] pairs by their default ToString, which joins the
// components array: each record gives [object Object], an empty array "".
func TestDefaultSortOfRecordArrayPairsABAPNodeOracle(t *testing.T) {
	source := `type Comp = {name: string; kind: string};
class Probe {
static run(): string {
  const structs = new Map<string, Comp[]>();
  structs.set("ZB", [{name: "A", kind: "C"}]);
  structs.set("ZA", [{name: "X", kind: "I"}, {name: "Y", kind: "C"}]);
  structs.set("Z", []);
  structs.set("ZA,", [{name: "Q", kind: "D"}]);
  const out: string[] = [];
  for (const [n, cs] of [...structs].sort()) out.push(n + ":" + cs.map((c) => c.name + "/" + c.kind).join(";"));
  return out.join("|");
}}`
	want := strings.TrimSuffix(conversionOracle(t, source), "\n")
	p := lowerStatementsProbe(t, map[string]string{"probe.ts": source}, []string{"probe.ts"})
	storageABAPProbe(t, p, "probe.ts.Probe", want, "")
}
