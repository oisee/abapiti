package tsfront

import (
	"strings"
	"testing"
)

// Step 4b (frontend-owned.ts:76, ownObject): `"type" in x` where x is an
// untyped IR value holding a typed array. The lookup reaches the array through
// its reference box; the array marker belongs to the boxed object, not to the
// box, so the array was refused as nominal storage.
func TestInOperatorOnBoxedTypedArrayABAPNodeOracle(t *testing.T) {
	source := `type T = {k: "int"} | {k: "ref"; name: string};
type E = {e: "var"; name: string; type?: T} | {e: "call"; args: E[]};
function own(x: any, name: string): boolean {
  return !!x && typeof x === "object" && (("type" in x && !!x.type && typeof x.type === "object" && x.type.k === "ref" && x.type.name === name) || (Array.isArray(x) ? x : Object.values(x)).some((v: any) => own(v, name)));
}
class Probe {
static run(): string {
  const args: E[] = [{e: "var", name: "a", type: {k: "int"}}, {e: "var", name: "b", type: {k: "ref", name: "C"}}];
  const call: E = {e: "call", args};
  const plain: E[] = [{e: "var", name: "c"}];
  return [own(args, "C"), own(call, "C"), own(plain, "C"), own(args, "D")].map((b) => String(b)).join(",");
}}`
	want := strings.TrimSuffix(conversionOracle(t, source), "\n")
	p := lowerStatementsProbe(t, map[string]string{"probe.ts": source}, []string{"probe.ts"})
	storageABAPProbe(t, p, "probe.ts.Probe", want, "")
}
