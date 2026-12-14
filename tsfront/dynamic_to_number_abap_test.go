package tsfront

import (
	"strings"
	"testing"
)

// Step 4b (emit-go.mjs:896, constLiteral): Number(c.value) on an untyped
// value. Primitives convert as in JavaScript; NaN has no plain number carrier
// in ABAP and raises.
func TestDynamicToNumberABAPNodeOracle(t *testing.T) {
	source := `class Probe {static vals(): any[] { return ["12", " 3.5 ", true, null, 7, "", "0x10", false]; }
static run(): string { let sum = 0; for (const v of Probe.vals()) { sum += Number(v); } return String(sum); }
static nan(): number { const v: any[] = ["x"]; return Number(v[0]); }}`
	want := strings.TrimSuffix(conversionOracle(t, source), "\n")
	if want != "39.5" {
		t.Fatalf("node oracle %q", want)
	}
	p := lowerStatementsProbe(t, map[string]string{"probe.ts": source}, []string{"probe.ts"})
	storageABAPProbe(t, p, "probe.ts.Probe", want, "nan", "cx_sy_conversion_no_number")
}
