package tsfront

import (
	"strings"
	"testing"
)

// Step 4b (frontend.mjs:872, ddicOutputLength): new RegExp built from a
// string at run time, exec'd on abapGit XML.
func TestRegexpDynamicPatternExecABAPNodeOracle(t *testing.T) {
	source := `class Probe {
static tag(xml: string, t: string): string | undefined { return new RegExp("<" + t + ">([^<]*)</" + t + ">").exec(xml)?.[1]; }
static run(): string {
const xml = "<DD04V><DOMNAME>ZDOM</DOMNAME><REFKIND>D</REFKIND><OUTPUTLEN>000010</OUTPUTLEN></DD04V>";
return (Probe.tag(xml, "DOMNAME") ?? "-") + "|" + (Probe.tag(xml, "REFKIND") ?? "-") + "|" + (Probe.tag(xml, "OUTPUTLEN") ?? "-") + "|" + (Probe.tag(xml, "NONE") ?? "-");
}}`
	want := strings.TrimSuffix(conversionOracle(t, source), "\n")
	p := lowerStatementsProbe(t, map[string]string{"probe.ts": source}, []string{"probe.ts"})
	storageABAPProbe(t, p, "probe.ts.Probe", want, "")
}
