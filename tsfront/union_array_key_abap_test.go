package tsfront

import (
	"strings"
	"testing"
)

// Step 4b (sink-locals.ts:50): Maps keyed by arrays of union records. The
// key is the array object, compared by identity; its elements stay unions.
func TestUnionArrayMapKeyABAPNodeOracle(t *testing.T) {
	source := `type Stmt = {s: "a"; x: number} | {s: "b"; body: Stmt[]};

class Probe {static run(): string {
const one: Stmt[] = [{s: "a", x: 1}], two: Stmt[] = [{s: "b", body: []}], same: Stmt[] = [{s: "a", x: 1}];
const top = new Map<Stmt[], Stmt | undefined>();
top.set(one, one[0]);
top.set(two, undefined);
const seen = new Set<Stmt[]>([one]);
const kind = top.get(one) === one[0] ? "a" : "other";
return String(top.size) + "," + String(top.has(same)) + "," + kind + "," + String(seen.has(one)) + "," + String(seen.has(two));
}}`
	want := strings.TrimSuffix(conversionOracle(t, source), "\n")
	if want != "2,false,a,true,false" {
		t.Fatalf("node oracle %q", want)
	}
	p := lowerStatementsProbe(t, map[string]string{"probe.ts": source}, []string{"probe.ts"})
	storageABAPProbe(t, p, "probe.ts.Probe", want, "")
}
