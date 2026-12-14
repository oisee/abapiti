package tsfront

import "testing"

func TestStep4EmitNullableStringMapViewNodeOracle(t *testing.T) {
	gogenTSImplementedABAPOracle(t, `interface Item {readonly name:string;readonly parent?:string}
 class Probe {
 static view(m:ReadonlyMap<string,Item>):ReadonlyMap<string|null|undefined,Item>{return m;}
 static chain(n:Item|undefined,m:ReadonlyMap<string|null|undefined,Item>):string {let out="";for(let c=n;c;c=m.get(c.parent))out+=c.name;return out;}
 static run():string{const root:Item={name:"r"},a:Item={name:"a",parent:"r"};const m=new Map<string,Item>([["r",root],["a",a]]);const view=Probe.view(m);const before=Probe.chain(a,view);const replacement:Item={name:"new"};m.set("a",replacement);return before+":"+view.get("a")!.name+":"+(view.get(null)===undefined)+":"+(view.get(undefined)===undefined)+":"+view.has(null)+":"+(view===m)+":"+(view.get("a")===replacement);}}
`)
}

func TestStep4EmitBoxedMapABAPRefusal(t *testing.T) {
	p := lowerStatementsProbe(t, map[string]string{"probe.ts": `class Probe {static run():number{const m=new Map<string|null|undefined,number>();m.set(null,7);return m.get(null)??0;}}`}, []string{"probe.ts"})
	// Emitted with SameValueZero lookups since step 4b round 3.
	if _, err := emitABAP(t, p); err != nil {
		t.Fatalf("boxed Map emission: %v", err)
	}
}
