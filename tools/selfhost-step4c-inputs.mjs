#!/usr/bin/env node
// Step 4c (fixed point) inputs: the step-4 driver's inputs JSON for compiling
// gogen-as-ABAP itself, so the program step 4b built (step4b-osg, gogen on
// OSGo) runs the same driver path on other inputs. The selection is the one
// selfhost-step4b-osg.mjs hands Node gogen (osg-harness-input.mjs): unit
// folders over the OSG checkout with the ABAP source as fixture, its skip
// predicate, and the settled dependency closure. The driver compiles that
// closure in one compileProgram call, so the closure's object list is written
// in the order of its last round and the skip predicate as the exact set of
// skipped file paths (compileProgram applies skip to files only).
//
// --slice N first copies a prefix of N objects (breadth-first over class
// references from --root, default ZCL_ABAPITI_MAIN) with their sibling files
// into OUT-DIR/slice-src and uses that folder as the fixture: a smaller input
// for measuring Node against OSGo before the whole set.
//
// --gogen OSG2 takes gogen (the closure's frontend) from another checkout,
// the one the ABAP was emitted from; folders and skip still come from OSG.
//
// Usage: selfhost-step4c-inputs.mjs [--slice N [--root NAME]] [--gogen OSG2] ABAP-SRC OSG OUT-DIR
// Writes OUT-DIR/step4-inputs.json and prints the object and file counts.
import {copyFileSync, mkdirSync, readFileSync, readdirSync, writeFileSync} from 'node:fs';
import {join, resolve} from 'node:path';
import {pathToFileURL} from 'node:url';
import {parseArgs} from 'node:util';
import {osgNodeHeap, osgInputFolders, osgFixtureObjects, osgCompileClosure} from './osg-harness-input.mjs';

osgNodeHeap(40000);
const {values, positionals} = parseArgs({options: {
  slice: {type: 'string'}, root: {type: 'string'}, gogen: {type: 'string'},
}, allowPositionals: true});
if (positionals.length !== 3) throw new Error('usage: selfhost-step4c-inputs.mjs [--slice N [--root NAME]] [--gogen OSG2] ABAP-SRC OSG OUT-DIR');
const [source, osg, out] = positionals.map(p => resolve(p));
const gogen = resolve(values.gogen ?? osg);
mkdirSync(out, {recursive: true});

// Breadth-first prefix over the same text-level references the closure uses.
export function slicePrefix(dir, root, limit) {
  const files = readdirSync(dir).sort();
  const byObject = new Map();
  for (const f of files) {
    const name = f.split('.')[0].replaceAll('#', '/').toUpperCase();
    byObject.set(name, [...(byObject.get(name) ?? []), f]);
  }
  const main = name => (byObject.get(name) ?? []).find(f => /\.(clas|intf)\.abap$/.test(f));
  const seen = new Set([root]), queue = [root], order = [];
  while (queue.length && order.length < limit) {
    const name = queue.shift(), file = main(name);
    if (!file) continue;
    order.push(name);
    for (const match of readFileSync(join(dir, file), 'utf8').matchAll(/\b(?:Z?C[LX]|Z?IF)_[A-Z0-9_]+\b/gi)) {
      const ref = match[0].toUpperCase();
      if (!seen.has(ref) && main(ref)) { seen.add(ref); queue.push(ref); }
    }
  }
  return {order, files: order.flatMap(name => byObject.get(name))};
}

let fixture = source;
if (values.slice) {
  fixture = join(out, 'slice-src');
  mkdirSync(fixture, {recursive: true});
  const {order, files} = slicePrefix(source, (values.root ?? 'ZCL_ABAPITI_MAIN').toUpperCase(), Number(values.slice));
  for (const f of files) copyFileSync(join(source, f), join(fixture, f));
  console.log(`slice: ${order.length} objects, ${files.length} files from ${order[0]}`);
}
const tool = (name) => import(pathToFileURL(join(gogen, 'tools/gogen', name)));
const {folders, skip} = await osgInputFolders({tool, home: osg, fixture});
const {objects} = osgFixtureObjects(fixture);
const {wanted} = await osgCompileClosure({tool, folders, skip, objects});
const walk = dir => readdirSync(dir, {withFileTypes: true}).flatMap(e => e.isDirectory() ? walk(join(dir, e.name)) : [join(dir, e.name)]);
const skippedPaths = folders.flatMap(walk).filter(skip).sort();
const inputs = {
  schema: 1,
  purpose: 'step 4c: gogen compiles gogen-as-ABAP through the step-4 driver',
  fixture, folders, objects: [...wanted], tolerant: true, includeTests: [], skippedPaths,
  emitGo: {pkg: 'main', layers: null, unitBuild: true},
};
writeFileSync(join(out, 'step4-inputs.json'), JSON.stringify(inputs, null, 1) + '\n');
console.log(`step4c-inputs: ${objects.length} fixture objects, ${wanted.size} in closure, ${folders.length} folders, ${skippedPaths.length} skipped paths`);
