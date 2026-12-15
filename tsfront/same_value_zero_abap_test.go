package tsfront

import (
	"strings"
	"testing"
)

// Step 4b (frontend.mjs:1132, classIr): a Set over string | undefined and a
// Map over untyped keys need SameValueZero, not box identity. (HIR admits no
// Set over untyped elements.)
func TestSameValueZeroBoxedKeysABAPNodeOracle(t *testing.T) {
	for _, tc := range []struct{ name, source string }{
		{"optional-set", `class Probe {static run():string {
const sig = {params: [{name: "A"}, {name: "B"}], returning: undefined as {name: string} | undefined};
const known = new Set([...sig.params.map((p) => p.name), sig.returning?.name].filter(Boolean));
const maybe: (string | undefined)[] = ["a", undefined, "b", "a", undefined];
const s = new Set(maybe);
const before = (String(s.size) + "," + String(s.has("a")) + "," + String(s.has(undefined)) + "," + String(s.has("c")));
s.delete("a");
return (String(known.has("A")) + "," + String(known.has("C")) + "," + String(known.size) + "|" + String(before) + "|" + String(s.size));
}}`},
		{"dynamic-map", `class Probe {static vals(): any[] { return [1, NaN, 0, "1", true, null, undefined]; }
static run():string {
const v = Probe.vals();
const m = new Map<any, number>();
v.forEach((x, i) => m.set(x, i));
m.set(NaN, 10);
m.set(-0, 11);
m.set("1", 12);
const sizes = (String(m.size) + "," + String(m.get(NaN)) + "," + String(m.get(0)) + "," + String(m.get(1)) + "," + String(m.get("1")) + "," + String(m.get(null)) + "," + String(m.has(undefined)) + "," + String(m.get(true)));
const gone = m.delete(NaN);
return (String(sizes) + "|" + String(gone) + "," + String(m.has(NaN)) + "," + String(m.size));
}}`},
		// Step 4b: the same native writes in a program that also views a
		// string-key Map as Map<any, V> (map.view) were refused.
		{"dynamic-map-beside-view", `class Probe {static vals(): any[] { return [1, NaN, 0, "1", null]; }
static count(m: Map<any, number>, k: any): number { return m.get(k) ?? -1; }
static run():string {
const named = new Map<string, number>([["a", 1], ["b", 2]]);
const m = new Map<any, number>();
Probe.vals().forEach((x, i) => m.set(x, i));
m.set(NaN, 10);
m.set(-0, 11);
return (String(Probe.count(named, "b")) + "," + String(Probe.count(named, "z")) + "|" + String(m.size) + "," + String(Probe.count(m, NaN)) + "," + String(Probe.count(m, 0)) + "," + String(Probe.count(m, null)) + "," + String(Probe.count(m, "1")));
}}`},
	} {
		t.Run(tc.name, func(t *testing.T) {
			want := strings.TrimSuffix(conversionOracle(t, tc.source), "\n")
			p := lowerStatementsProbe(t, map[string]string{"probe.ts": tc.source}, []string{"probe.ts"})
			storageABAPProbe(t, p, "probe.ts.Probe", want, "")
		})
	}
}
