# Self-hosting step 4b: gogen as ABAP on OSGo

**Status: paused on 2026-10-22.** Work moved to step 3 speed (the ADT checker on
OSGo uses TS-HG, abaplint compiled to Go, as a library). This branch keeps
everything 4b reached; nothing here is merged into `selfhost`.

Goal: OSG's gogen, compiled by abapiti to ABAP and run on OSGo (OSG pin
`.github/ci/osgo.ref` = `0171e92b`), prints the same Go as Node gogen on the
step-4 reference inputs (sha256 `b90648781967b2cf…`, `--expect-ref b9064878`).

## State at the pause

Branch head `b0d68287` (base `selfhost` `6236a982`), measured on i10 with gogen
G fixes at OSG `81498dd1` and OSGo pin `0171e92b`.

| Stage | Result |
| --- | --- |
| `tools/selfhost-step4.py --abap` | 297 s, 5,676 objects; `step4b-traps`: 11 reached (0/13 unknown), 326 unreached, unattributable 0; guards 648 reached-owner |
| Union ABI | representation C: one payload interface with `kind`/`sig`; `union.*` gaps 0 |
| Cast probes | `IS INSTANCE OF`; `CATCH cx_sy_move_cast_error` count 0 |
| OSG frontend over the ABAP | 5,583 classes, 0 diagnostics (25 missing, 17 stubs), 222 s |
| `go build` of the generated Go | passes, 228 s; whole build 489 s, peak 21.35 GB |
| Run (`ZCL_ABAPITI_MAIN=>RUN`) | rc 3 after 0.54 s, 89 MB, at the first open stop below |

Step 4 (Go) is unchanged by every commit here: `hir.go` of the step-4 emission
is byte-identical to `selfhost` (sha256 `cb5a3504…`).

## Stops fixed on the way (2026-10-21/22)

Each stop was classified A (abapiti), G (gogen) or O (OSG runtime).

1. `union.declarations` — union ABI C (A).
2. Go ICE in `NewBulk` on large initializers — native delete, initializer
   chunks, chunked `JSON_WRITE` (A).
3. `FrontendProgram` constructor with a wide shape (A).
4. `env` extern data reference (A).
5. Harness paths — shared `osg-harness-input.mjs` (A).
6. `Registry` structural cast — gogen typed as abaplint's `IRegistry` (G),
   plus structural interface admission `8f66e547` (A).
7. `localeCompare` — printable ASCII ordering in the ABAP runtime `a3292972`
   (A). The earlier "Object.keys holes" diagnosis was wrong.
8. Interface property lookup on class instances — `b0d68287` (A).
9. Incompatible types in structural interface adapters — `409233e9` (A).

## First open stop

`UNCAUGHT_EXCEPTION Z_VIEW_REFUSAL_…`: "ABAP view refused: live_class_view.go:
dynamic.get: reference does not implement view storage", raised in the dynamic
runtime class. Path: a closure's member call into the member cache of
`tools/gogen/frontend-cache-diagnostics.mjs` (LOAD / HAS / GET / PUT, then a GET
on a dynamic view whose reference has no view storage). Class A: the dynamic
view ABI must cover this carrier, or the emitter must keep the value typed.

The run passed `frontend-inventory.mjs:12` (interface property lookup) and
stopped before `frontend-inventory.mjs:63` (`result?.then`), the next known gap.

## Resumed 2026-12-14

Branch `fix/step4b-view-storage` (base `integ/step4b` `81436fe9`), gate on i10
with gogen at OSG `81498dd1` and OSGo pin `0171e92b`. Gate runs through stop 11: emit
about 309 s, `step4b-traps` 11 reached (0/13 unknown), 326 unreached,
unattributable 0; OSG frontend 0 diagnostics; `go build` passes in about 238 s.

Stops fixed:

10. `dynamic.get: reference does not implement view storage` (A). A Go stack
    of the run showed `result?.then` in `observeParse`
    (`frontend-inventory.mjs:63`) on the abaplint `Registry`, a nominal
    instance without view storage. The doc's earlier path through
    `frontend-cache-diagnostics.mjs` was a misreading: its `z_member_cache`
    is the `cacheDiagnostic` function, never called. Now a literal
    `dynamic.get` key that no storage-less class or interface declares and
    no prototype answers reads undefined on a described program instance;
    declared keys and classes with dropped fields still refuse
    (`dynamic_absent_keys.go`, `d643058f`, `c36ad21d`, `882c85c6`).
11. `NOT_COMPILED` in the Map runtime's `delete`: `DELETE entries WHERE k = p0`
    with a reference key; gogen lowers the WHERE operand through a string
    conversion (G gap in OSG's `whereOf`). Worked around in abapiti (A):
    reference-keyed typed Map views delete by index after a key read, like
    the Set runtime (`f8882eae`).

The run now lasts 64 s (1.07 GB) instead of 0.55 s.

12. Reached lowering trap `method filter/some on dynamic is not lowered`
    (`frontend-provenance.mjs:94/111`) (A): the higher-order array methods
    (filter, some, every, map, forEach, find, findIndex, flatMap) and
    findLast on a receiver the checker types any go through the checked
    `dynamic.arrayView`; a non-array raises at the call site. Names String
    shares (slice, concat, includes, indexOf) keep the checked string path;
    join over dynamic elements and reduce stay refused (`01e0db23`,
    `48de7d6f`).
13. `NOT_COMPILED`: `instanceof` against a class value called classOf on the
    dynamic box (`token.getStart() instanceof abaplint.VirtualPosition`) (A).
    A boxed value walks the chain only for a reference to a described
    instance (`ad6e56b5`).
14. Reached trap in the synthesized `regexp.stringIterator`:
    `regexp.matchAllNext` had no ABAP emitter (`emit-table-move.ts:73`) (A).
    Exec, then step past an empty match (`cd4fb4fc`).

Reachability: `frontend-provenance.mjs:90` was in `reached-traps.tsv` (40
hits), so the earlier note that `step4b-traps` counted it unreached was wrong.
The `matchAllNext` site was one of the "unknown" sites (no V8 coverage for a
synthesized class); those are now listed in `unknown-traps.tsv` (`e4ef0d44`).

The run now lasts 69 s (1.05 GB); traps 10 reached (0/12 unknown), 324
unreached.

Round 3 (2026-12-14/15), five gate runs:

15. Reached traps, in the order the run met them (all A):
    - boxed Set/Map keys (`frontend.mjs:884/1759/3554`): Maps over dynamic
      keys and Sets over optional scalars look keys up through `canon`, which
      finds a SameValueZero-equal key: primitives by value (NaN = NaN,
      -0 = 0, undefined = undefined), references and graphs by identity
      (`20de9489`, `same_value_zero.go`);
    - `dynamic.toNumber` (`emit-go.mjs:896`): null, booleans, numbers and
      strings convert; NaN, non-finite numbers and objects raise;
    - union keys (`sink-locals.ts`, `emit-go.mjs:1343`): only a key that is
      itself a union reference refuses; arrays of union records key by
      identity;
    - `[\s\S]` (`sink-locals.ts:123`): refused only on the legacy POSIX
      path; in a class that also holds `\s` the JavaScript class emits the
      engine's `\S` (`9190ef2a`); the per-program literal table also admits
      what Go's iterator/extended grammars certify (`0941bc0f`);
    - `util.isDeepStrictEqual` (`emit-table-move.ts:87`): records by own
      keys, arrays by own indices and length, primitives by SameValue except
      that -0 equals +0 (`297c5a27`, `deep_strict_equal.go`).
    After these, `step4b-traps` is 0 reached (0/12 unknown), 323 unreached.
16. `new RegExp("<" + t + ">([^<]*)</" + t + ">")` (`frontend.mjs:872`):
    runtime patterns of plain characters, classes, groups and single
    quantifiers are admitted (`297c5a27`, `0941bc0f`).
17. matchAll with the u flag steps over a surrogate pair (`9190ef2a`).

The run still lasts 69 s (1.05 GB); every trap reached before is gone.

## First open stop (2026-12-15)

`CX_SY_MOVE_CAST_ERROR in ?=` (no ABAP position). A Go stack of a debug build
places it in `frontend-expressions-calls.mjs` (`leafTypes` -> `walk` ->
`sourceOperand(item.node, ctx)`): after `isExpr(item.node, Expressions.Source)`
is false, TypeScript narrows `item.node` from `SyntaxNode` (union interface
with ExpressionNode, TokenNode, StructureNode, StatementNode) to the union
without ExpressionNode, which the type predicate does not justify: an
ExpressionNode of another kind takes that branch. ABAP emits the narrowing as
a checked `?=` to that union interface, which ExpressionNode does not
implement, then widens it back for the call. `05b52662` folds a nested
narrow-then-widen `Cast`, but this site widens through the call argument, not
a second `Cast`, so it still fails. Class A; next step: make a class
implement each nominal union interface whose methods it already provides
(the union interfaces are structural method sets), or emit interface
narrowing between nominal union interfaces unchecked.

## Not done

- TS-HA output changes on purpose in this branch (initializer chunks, native
  dispatch and delete, cast probes, union C). The TS-HA and TS-HG finals
  (11,060 each), M1 and M2 were **not run** on this branch head; they must pass
  before any part is merged into `selfhost`.
- Size: generated Go is about 167–200 MB; levers F3–F5 (method-level
  reachability, initializers as data, descriptor tables) are in the backlog.

## Resume

On i10 with the Go-side owner's runner (kit v2: the closure is packed with
`tar -h`, because `closure/node_modules` is a symlink):

```sh
G_OSG=<gogen/OSG commit with the G fixes> \
  ~/dev/dell-work/step4b-run.sh <abapiti-sha> <label>
```

Locally, step by step:

```sh
# emit, list traps (reached / guards / unattributable)
python3 tools/selfhost-step4.py --abap --expect-ref b9064878 \
  <abapiti-bin> <osg-with-step4-driver> <abaplint> <transpiler> <out>
# OSGo frontend + Go build + run (clean OSG checkout at 0171e92b)
OSD_DATASET_READ=<osg>:<lib folders>:<out> OSD_DATASET_WRITE=<out2> \
  node tools/selfhost-step4b-osg.mjs --build --main <out>/abap/src <out2> <osg-0171e92b>
```

`--main` configures `ZCL_ABAPITI_HOSTIO` with absolute paths for the
`fs-snapshot.json` that the reference run records and for the output file. The
run prints the full exception chain (class, text, position, previous) when it
stops. Needs at least 40 GiB free on the output file system.
