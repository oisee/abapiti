# Self-hosting step 4c: the fixed point of gogen

**Status (2026-12-15): S1 == S0 not reached.** S0 is pinned (the driver
path reproduces the 4b build's Go byte for byte), two stops are fixed (JSON
writer, coverage), and G1 on the full gogen.abap is blocked by 17 reached
TS-HA lowering traps and, before them, by its speed and memory on the
object-selection phase. S2 was not attempted.

Step 4b ended with gogen (OSG's ABAP-to-Go compiler), compiled by abapiti to
ABAP (`gogen.abap`, 5,694 objects) and built on OSGo by Node gogen, writing
the step-4 workload's `gogen.go` byte-identical to Node (r1215k,
`docs/selfhost-step4b.md`). Step 4c asks the compiler to compile itself:

1. **G1 := step4b-osg** (the 4b binary) compiles `gogen.abap` to Go: **S1**.
   The reference **S0'** is Node gogen running the same driver on the same
   inputs. `S1 == S0'` means gogen on OSGo compiles itself exactly like
   gogen on Node.
2. Build S1 into **G2**. G2 compiles `gogen.abap` to **S2**. `S2 == S1` is the
   fixed point.

## What it proves and what it does not

This is only a partial diverse double-compiling. The two compilers that are
compared share the abaplint frontend (as source), abapiti's TypeScript
frontend and its HIR: G1 is gogen's TypeScript taken through abapiti to ABAP
and then through Node gogen to Go, G2 the same ABAP taken through G1. A defect
in a shared frontend appears identically on both sides and cancels out.
What the comparison does catch: defects of abapiti's ABAP backend (TS-HA), of
gogen's Go backend and of the OSGo runtime, wherever they change what gogen
computes on this input. It also says nothing about inputs other than
`gogen.abap` itself (and the step-4 workload 4b checked).

## How it runs

Same driver, other inputs. The program 4b built runs the step-4 driver
(`.local/step4/step4-driver.mjs` of the gogen checkout: `compileProgram` over
`step4-inputs.json`, then `emitGo(program, 'main', null, true,
symbolCollector(...))`), reading the inputs file relative to
`OSD_DATASET_HOME` and the directory listings and environment from an
fs snapshot. So no new driver and no change to the binary:

- `tools/selfhost-step4c-inputs.mjs ABAP-SRC OSG OUT` writes the driver's
  inputs for `gogen.abap`: the folders and skip predicate
  `selfhost-step4b-osg.mjs` hands Node gogen (`osg-harness-input.mjs`,
  fixture = the ABAP), and its settled dependency closure as the object list.
  The skip predicate becomes the exact set of skipped files (compileProgram
  applies it to files only). `--gogen` takes the closure's frontend from the
  checkout the ABAP was emitted from. `--slice N` copies a breadth-first
  prefix of N objects from `ZCL_ABAPITI_MAIN` for a smaller run.
- A driver home: symlinks to every entry of the gogen checkout, with its own
  `.local/step4/` holding the driver and the new inputs.
- Node reference: the driver in that home under
  `tools/fs-snapshot-recorder.mjs`, with `GOGEN_NOLINE=1` as the 4b bridge
  sets it, gives S0' and the snapshot G1 replays.
- G1: the 4b binary, its build-time snapshot and stdout paths served from a
  bind mount over its own output directory.
- G2: `selfhost-step4b-osg.mjs --build --main --from-go S1` builds S1 through
  the same exception adapter and `main` as 4b, with its own snapshot and
  stdout paths.

Gate (i10, docker, one stage per container with a memory cap and a watchdog
that kills it below 10 GB available): `step4c-run.sh <abapiti-sha> <label>
[slice N]`, stages `inputs,ref,g1,build2,g2` (`STAGES=` to pick).

Step by step, with a 4b output `<out>` (gogen.abap in `<out>/abap/src`) and
its bridge output `<b>` (the G1 binary `step4b-osg`):

```sh
# 4b emission whose coverage includes the 4c workload
python3 tools/selfhost-step4.py --abap --cover-inputs <4c-inputs.json> \
  --expect-ref b9064878 <abapiti-bin> <osg-gogen> <abaplint> <transpiler> <out>
# inputs (closure of gogen.abap) and a driver home
node tools/selfhost-step4c-inputs.mjs --gogen <osg-gogen> <out>/abap/src <osg-0171e92b> <dir>
# home: symlink every entry of <osg-gogen>, own .local/step4/ with the
# driver and <dir>/step4-inputs.json
# S0' and the snapshot
(cd <home> && FS_SNAPSHOT_OUT=<dir>/fs-snapshot.json GOGEN_NOLINE=1 \
  node --max-old-space-size=45000 --import <abapiti>/tools/fs-snapshot-recorder.mjs \
  .local/step4/step4-driver.mjs > <dir>/s0.go)
# S1: G1 reads its snapshot and writes its stdout at the paths fixed at build
# time (<b>/fs-snapshot.json, <b>/gogen.go)
(cd <home> && OSD_DATASET_HOME=<home> OSD_DATASET_READ=<root> OSD_DATASET_WRITE=<b> <b>/step4b-osg)
# G2 and S2
node tools/selfhost-step4b-osg.mjs --build --main --from-go <b>/gogen.go \
  --snapshot <g2>/fs-snapshot.json --stdout <g2>/gogen.go <out>/abap/src <b2> <osg-0171e92b>
```

## Stops on the way

Classified as in 4b: A (abapiti), G (gogen), O (OSG runtime).

1. **Quadratic JSON writer** (A). On a 300-object slice G1 ran for 20
   minutes at a flat 230 MB; a goroutine dump showed it in the JSON
   writer's `quote` on a 6.4 MB string. gogen's input snapshot
   (`frontend-inventory.mjs`, `signature: JSON.stringify([config,
   signature])`) stringifies every source file. `quote` appended one
   character at a time and the array and object writers one element at a
   time, and OSGo's `CONCATENATE` copies (and canonicalises) the whole
   target each time. Runs of plain characters are now copied as substrings
   and all pieces joined once with `CONCATENATE LINES OF`
   (`config_json_runtime.abap.tmpl`, `config_json.go`; test
   `json_stringify_long_string_abap_test.go`, a 3.5 MB string and a
   30,000-row signature-shaped array against Node: passes on OSG in 15 s;
   the string-only first version of the test hit the runner's 120 s timeout
   without the fix). The step-4 workload also gets
   faster: the 4b run went from 110 s to 86 s (r1215m, gogen.go still
   `b9064878`).
2. **Unexecuted body** (A, harness). With the JSON fix the slice ran 25
   minutes and stopped with `exception.unexecuted` at
   `frontend-base.mjs:14` (`notInProgram`, called from `refAttribute`). The
   4b emission takes its reachability from V8 coverage of the step-4
   workload alone (`--reachability`), and bodies that workload never
   entered are emitted as traps. gogen compiling gogen.abap takes paths the
   step-4 workload does not. `selfhost-step4.py --cover-inputs` runs the
   driver again on the 4c inputs into the same coverage before the
   manifest is built; the step-4 reference, its snapshot and the trap
   replay are unchanged. This makes the fixed point conditional on the
   coverage: the emission is gogen as exercised by both workloads, and a
   gogen.abap that differs from the one measured can still reach a body
   neither run entered.

## Results (2026-12-15)

Gate runs on i10 (docker, `osg-builder:1`), gogen at OSG `81498dd1`, OSGo
pin `0171e92b`.

| Run | What | Result |
| --- | --- | --- |
| s300b | 300-object slice (414 in closure), r1215k G1 | Node 37 s; G1 stalled in `quote` (stop 1) |
| r1215m | 4b gate with the JSON fix | step-4 gogen.go `b9064878` equal, run 86 s, 1.0 GB |
| m300 | slice on r1215m | Node 37 s, 3.2 GB; G1 1,511 s, 12.0 GB, `exception.unexecuted` (stop 2) |
| r1215o | 4b gate with `--cover-inputs` (4c inputs on r1215m's gogen.abap) | gogen.abap 5,731 objects (5,694 before); emit 793 s; step-4 gogen.go `b9064878` equal; traps **17 reached** (0/15 unknown), 279 unreached |
| fullo | full 4c on r1215o | see below |

**S0 is well defined.** The step-4 driver path, Node gogen at `81498dd1`
compiling r1215o's gogen.abap (5,882 objects in the closure) in one
`compileProgram` call, writes S0' (211,550,855 bytes, sha256 `6d2f1bdf…`,
233 s including the snapshot recorder). Through the bridge's exception
adapter it is byte-identical to the `zz_generated.go` that built G1 (Node
gogen at `0171e92b` through the bridge's twelve-round closure): sha256
`17b5ebf2…`, 211,551,877 bytes, `cmp` equal. So the gogen difference between
the two OSG commits, the single-call closure and the driver's symbol
collector do not change the Go on this input, and S1 can be compared with
S0' directly.

**S1 == S0 is not reached: G1 cannot compile gogen.abap yet.** With the 4c
workload in the coverage, 17 TS-HA lowering traps sit in bodies Node
executes when gogen compiles gogen.abap. Each is an abapiti gap (A); the
step-4 workload (40 objects) never entered them, so 4b never met them:

| Trap (gogen source) | Body | Node hits | Lowering refusal |
| --- | --- | ---: | --- |
| `frontend-builtins.mjs:3` | `builtin` | 1,431 | element access on void; `findDirectExpressions` on dynamic |
| `frontend.mjs:2576` | `fn_matches` | 1,002 | `array.join` on `array<dynamic>` |
| `frontend-local-constants.mjs:4` | `fold` | 711 | identifier `abap` not a lowered module value |
| `frontend-bytes.mjs:56` | `lowerByteFind` | 488 | `findDirectExpression(s)` on dynamic |
| `frontend.mjs:3186` | `ownIntfAttribute` | 119 | recursive union literal without admitted tag |
| `frontend.mjs:2827` | `fn_chars` | 71 | string <- dynamic in a runtime call |
| `frontend.mjs:2821` | `stringFn` | 57 | `keys` on map; recursive union literal |
| `frontend.mjs:2832` | `fn_int` | 56 | string <- dynamic in a runtime call |
| `frontend.mjs:3529` | `fn_resolve` | 40 | `getObject` on dynamic |
| `emit-go.mjs:882` | `hexBytes` | 33 | `parseInt` without radix 10 |
| `frontend.mjs:3528` | `localInterfaceConstant` | 26 | identifier `Object` |
| `frontend.mjs:4831` | `eventInfo` | 17 | `getObject` on dynamic |
| `frontend.mjs:4954` | `raiseEvent` | 17 | `keys` on map |
| `frontend-find-results.ts:31` | `lowerFindResults` | 13 | union payload argument mismatch |
| `frontend.mjs:2870` | `findResults` | 13 | closure value vs function interface |
| `frontend.mjs:3223` | `classRefIntfAttribute` | 3 | recursive union literal |
| `emit-go.mjs:925` | `amcGlue` | 1 | union argument mismatch (`Signature`) |

Hits are V8 block-coverage counts of the Node 4c run. The list is
`out-<label>/reached-traps.tsv` of the gate; it is the work list for the
next round, in the 4b manner (each fix with an OSG-against-Node test).

**The full G1 run did not reach them either.** G1 on r1215o's gogen.abap
ran 6,188 s at one core, its heap climbing to 38.2 GB (host maxrss; the
container at 37 GB, i10 down to 14 GB available), and was then stopped with
SIGQUIT for a goroutine dump. It was still in `compileProgram`'s object
selection (`frontend-selection.mjs` `prepareSelection` ->
`frontend-provenance.mjs` `expandProgramSelection`), before lowering any
class, i.e. before the first of the 17 traps. Node finishes the whole
compile in 230 s at 12.6 GB. The innermost frames were a typed view's
`has` over `array<object>` storage calling the dynamic runtime's
`ARRAY_INDEX`, which builds a character set (`charsearch.OnlyWithPos`) per
call. Where the selection phase spends its time is the next measurement:
the gate now writes `g1-cpu.pprof` (`STEP4B_CPUPROFILE`), but a profile is
only flushed when the run ends by itself, not after SIGQUIT.

**S2 == S1** was not attempted: it needs S1.

## Scale

| | Node (S0') | G1 on OSGo |
| --- | --- | --- |
| 18-object closure (first slice) | 3 s, 0.35 GB | 82 s |
| 414-object closure | 37 s, 3.2 GB | > 1,500 s, 12 GB (stopped at stop 2) |
| 5,882-object closure | 231 s, 12.6 GB (with recorder) | > 6,188 s, 38.2 GB (stopped in object selection) |

Roughly 40x Node's time and 4x its memory on the slice. The full G1 run
shares i10 with other tenants (about 80 GB in use by them); the gate caps
the container at 60 GB, sets `GOMEMLIMIT=40GiB` and kills the run when the
host has less than 10 GB available.

## Not done

- The 17 traps above; the selection-phase speed and memory (profile with
  `STEP4B_CPUPROFILE` on a slice that ends on its own); then the full G1
  run again, and S2. A full G1 run needs more memory than i10 offers next to
  its other tenants unless the selection phase gets leaner.
- The test runner's existing failures in `tools/selfhost-step4-test.py`
  (11 on the base `89c7df3c` already) are untouched.
- TS-HA/TS-HG finals, M1/M2: not run on this branch (as in 4b).

