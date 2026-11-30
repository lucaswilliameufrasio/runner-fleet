import { readFileSync } from 'node:fs';
import { compile } from 'svelte/compiler';

const source = readFileSync(new URL('../src/routes/+layout.svelte', import.meta.url), 'utf8');
const compiled = compile(source, {
  filename: 'src/routes/+layout.svelte',
  generate: 'client',
  dev: false,
});
const code = compiled.js.code;
const eachAt = code.indexOf('$.each(');
if (eachAt < 0) {
  throw new Error('compiled layout has no each blocks');
}
const machineEach = code.indexOf('() => $.get(viewMachine)');
if (machineEach < 0) {
  throw new Error('machine cards do not iterate viewMachine');
}
const viewUpdate = code.indexOf('$.set(viewMachine,');
if (viewUpdate < 0) {
  throw new Error('viewMachine is never assigned from fleet state');
}
const dependencyStart = code.lastIndexOf('legacy_pre_effect(', viewUpdate);
const dependency = code.slice(dependencyStart, viewUpdate);
if (!dependency.includes('$.get(state)') || !dependency.includes('$.get(search)')) {
  throw new Error('machine list does not refresh when state or search changes: ' + dependency);
}
if (!code.includes('takeLoad(data())') && !code.includes('takeLoad($.get(data)') && !code.includes('takeLoad(data)')) {
  throw new Error('page load is not applied when layout data arrives');
}
console.log('layout list reactivity ok');
