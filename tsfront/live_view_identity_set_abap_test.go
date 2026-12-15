package tsfront

import (
	"strings"
	"testing"
)

// Step 4b (emit-go.mjs:1006-1012): sunk is a Set<Local> filled from the sink
// sites and m.locals.filter((l) => !sunk.has(l)) drops those locals. The
// locals are records read through live views; each read of an element made
// a new view object, so the Set lost JavaScript's object identity and the
// sunk locals were declared twice in gogen.go.
func TestLiveViewIdentityInSetAndMapABAPNodeOracle(t *testing.T) {
	source := `interface Local { name: string; type: {k: string} }
interface Method { name: string; locals: Local[] }
class Probe {
static run(): string {
  const m: Method = JSON.parse('{"name": "M", "locals": [{"name": "a", "type": {"k": "i"}}, {"name": "b", "type": {"k": "c"}}, {"name": "c", "type": {"k": "i"}}]}');
  const sites: {locals: Local[]}[] = [{locals: m.locals.filter((l) => l.type.k === "i")}];
  const sunk = new Set<Local>();
  for (const site of sites) for (const l of site.locals) sunk.add(l);
  const seen = new Map<Local, number>();
  m.locals.forEach((l, i) => seen.set(l, i));
  const kept = m.locals.filter((l) => !sunk.has(l)).map((l) => l.name).join(",");
  return kept + "|" + String(sunk.size) + "|" + String(seen.size) + "|" + String(seen.get(m.locals[2]));
}}`
	want := strings.TrimSuffix(conversionOracle(t, source), "\n")
	p := lowerStatementsProbe(t, map[string]string{"probe.ts": source}, []string{"probe.ts"})
	storageABAPProbe(t, p, "probe.ts.Probe", want, "")
}
