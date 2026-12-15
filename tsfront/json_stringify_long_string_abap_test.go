package tsfront

import (
	"strings"
	"testing"
)

// Step 4c (gogen compiling gogen.abap): the member-input JSON of a large
// source string (6.4 MB) never finished on OSGo, because the JSON writer's
// quote appended one character at a time to its result, copying the whole
// result on each append. Quoting is now linear; escapes, surrogate pairs and
// a lone surrogate keep Node's bytes. The signature array around such strings
// (30,000 [key, dependency, [[file, source]]] rows here) joined its elements
// the same way and is linear too.
func TestJSONStringifyLongStringABAPNodeOracle(t *testing.T) {
	source := `class Probe {
static run(): string {
  const piece = "ab\"c\\d\n\t\u0001é😀x/<>";
  const parts: string[] = [];
  for (let i = 0; i < 150000; i++) parts.push(piece + i);
  const pair = "\ud83d\ude00", lone = pair.charAt(0);
  const s = parts.join("") + lone + pair.charAt(1) + "z" + lone;
  const j = JSON.stringify(s);
  const rows: [string, boolean, [string, string][]][] = [];
  for (let i = 0; i < 30000; i++) rows.push(["CLAS Z" + i, i % 3 === 0, [["z" + i + ".clas.abap", piece + i]]]);
  const k = JSON.stringify(["{}", rows]);
  let sum = 0, ksum = 0;
  for (let i = 0; i < j.length; i++) sum = (sum * 31 + j.charCodeAt(i)) % 1000000007;
  for (let i = 0; i < k.length; i++) ksum = (ksum * 31 + k.charCodeAt(i)) % 1000000007;
  return j.length + ":" + sum + ":" + k.length + ":" + ksum + ":" + k.slice(0, 80) + ":" + j.slice(0, 60) + ":" + j.slice(-40) + ":" + JSON.stringify(piece) + ":" + JSON.stringify(lone + "q") + JSON.stringify("");
}}`
	want := strings.TrimSuffix(conversionOracle(t, source), "\n")
	p := lowerStatementsProbe(t, map[string]string{"probe.ts": source}, []string{"probe.ts"})
	storageABAPProbe(t, p, "probe.ts.Probe", want, "")
}
