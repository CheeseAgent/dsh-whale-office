// Automated checks for the whale-office plugin logic and shipped assets.
// Run with: node --test tests/run.test.mjs  (or: npm test)
import test from 'node:test';
import assert from 'node:assert/strict';
import fs from 'node:fs';
import path from 'node:path';
import { fileURLToPath } from 'node:url';
import { sanitizeSessions } from '../index.js';

const ROOT = path.resolve(path.dirname(fileURLToPath(import.meta.url)), '..');

let clientInternals = null;
async function getClient() {
  if (clientInternals) return clientInternals;
  globalThis.window = {
    __ModuleLoader__: {
      load(def) {
        clientInternals = def.factory().__internals;
      },
    },
  };
  await import(new URL('../client.js', import.meta.url).href);
  assert.ok(clientInternals, 'client bundle did not call window.__ModuleLoader__.load');
  return clientInternals;
}

function snapshot(entries, archived = []) {
  return {
    ids: Object.keys(entries),
    byId: entries,
    archivedSessionIds: archived,
  };
}
function statuses(map) {
  return { get: (id) => map[id] };
}
function main(id, extra = {}) {
  return { id, title: `title-${id}`, running: false, updatedAt: 1, ...extra };
}
function child(id, parentId, extra = {}) {
  return { id, parentId, origin: 'subagent', running: false, updatedAt: 1, ...extra };
}

// ---------------------------------------------------------------------------
// client.js: sub-agent classification
// ---------------------------------------------------------------------------
test('client: running child -> typing', async () => {
  const { classifySubagent } = await getClient();
  assert.equal(classifySubagent(child('c', 'p', { running: true }), { running: true }), 'typing');
});

test('client: pending approval -> waiting_approval', async () => {
  const { classifySubagent } = await getClient();
  assert.equal(classifySubagent(child('c', 'p'), { pendingInteraction: { kind: 'approval' } }), 'waiting_approval');
});

test('client: pending question still maps to waiting_approval', async () => {
  const { classifySubagent } = await getClient();
  assert.equal(classifySubagent(child('c', 'p'), { pendingInteraction: { kind: 'question' } }), 'waiting_approval');
});

test('client: pending wins over running', async () => {
  const { classifySubagent } = await getClient();
  assert.equal(classifySubagent(child('c', 'p', { running: true }), { running: true, pendingInteraction: { kind: 'approval' } }), 'waiting_approval');
});

test('client: completed-unread child is NOT done and must leave (null)', async () => {
  const { classifySubagent } = await getClient();
  assert.equal(classifySubagent(child('c', 'p'), { running: false, completionUnread: true }), null);
});

test('client: finished child with completionFailed is also absent', async () => {
  const { classifySubagent } = await getClient();
  assert.equal(classifySubagent(child('c', 'p'), { running: false, completionUnread: true, completionFailed: true }), null);
});

test('client: idle child with no status is absent', async () => {
  const { classifySubagent } = await getClient();
  assert.equal(classifySubagent(child('c', 'p', { running: false }), undefined), null);
});

test('client: missing status falls back to entry.running', async () => {
  const { classifySubagent } = await getClient();
  assert.equal(classifySubagent(child('c', 'p', { running: true }), undefined), 'typing');
});

test('client: status.running=false beats a stale entry.running=true', async () => {
  const { classifySubagent } = await getClient();
  assert.equal(classifySubagent(child('c', 'p', { running: true }), { running: false }), null);
});

test('client: running child with no completionUnread still typing', async () => {
  const { classifySubagent } = await getClient();
  assert.equal(classifySubagent(child('c', 'p', { running: true }), {}), 'typing');
});

// ---------------------------------------------------------------------------
// client.js: aggregation into parent sessions
// ---------------------------------------------------------------------------
test('client: children attach to parent, active only, sorted stably by id', async () => {
  const { buildRankedSessions } = await getClient();
  const entries = {
    p1: main('p1', { running: true, updatedAt: 10 }),
    c3: child('c3', 'p1', { updatedAt: 99 }),
    c1: child('c1', 'p1', { updatedAt: 3 }),
    c2: child('c2', 'p1', { updatedAt: 50 }),
    c4: child('c4', 'p1', { running: false }),
  };
  const status = statuses({
    c1: { running: false, pendingInteraction: { kind: 'approval' } },
    c2: { running: true },
    c3: { completionUnread: true }, // finished -> must be absent
  });
  const out = buildRankedSessions(snapshot(entries), {}, status);
  assert.deepEqual(out.map(x => x.id), ['p1']);
  assert.deepEqual(out[0].subagents, [
    { id: 'c1', state: 'waiting_approval' },
    { id: 'c2', state: 'typing' },
  ]);
  assert.equal('c3' in Object.fromEntries(out.map(x => [x.id, x])), false);
});

test('client: completionUnread child vanishes while siblings remain', async () => {
  const { buildRankedSessions } = await getClient();
  const entries = { p: main('p', { running: true }), a: child('a', 'p', { running: true }), b: child('b', 'p', { running: true }) };
  const before = buildRankedSessions(snapshot(entries), {}, statuses({ a: { running: true }, b: { running: true } }));
  assert.deepEqual(before[0].subagents, [{ id: 'a', state: 'typing' }, { id: 'b', state: 'typing' }]);
  const after = buildRankedSessions(snapshot(entries), {}, statuses({ a: { running: true }, b: { running: false, completionUnread: true } }));
  assert.deepEqual(after[0].subagents, [{ id: 'a', state: 'typing' }]);
  const allDone = buildRankedSessions(snapshot(entries), {}, statuses({ a: { running: false }, b: { running: false } }));
  assert.equal(allDone[0].subagents, undefined);
});

test('client: at most four children per parent (first four by id)', async () => {
  const { buildRankedSessions } = await getClient();
  const entries = { p: main('p', { running: true }) };
  const status = {};
  for (const id of ['z', 'a', 'm', 'b', 'y', 'c']) {
    entries[id] = child(id, 'p', { running: true });
    status[id] = { running: true };
  }
  const out = buildRankedSessions(snapshot(entries), {}, statuses(status));
  assert.deepEqual(out[0].subagents.map(x => x.id), ['a', 'b', 'c', 'm']);
});

test('client: orphan children and children of archived parents are dropped', async () => {
  const { buildRankedSessions } = await getClient();
  const entries = {
    active: main('active', { running: true }),
    archived: main('archived', { running: true }),
    orphan: child('orphan', 'missing', { running: true }),
    kidOfArchived: child('kidOfArchived', 'archived', { running: true }),
  };
  const status = statuses({ orphan: { running: true }, kidOfArchived: { running: true } });
  const out = buildRankedSessions(snapshot(entries, ['archived']), { archivedSessionIds: ['archived'] }, status);
  assert.deepEqual(out.map(x => x.id), ['active']);
  assert.equal(out[0].subagents, undefined);
});

test('client: archived or blank child is ignored even if parent is active', async () => {
  const { buildRankedSessions } = await getClient();
  const entries = {
    p: main('p', { running: true }),
    ca: child('ca', 'p', { running: true }),
    cb: child('cb', 'p', { running: true, blank: true }),
  };
  const out = buildRankedSessions(snapshot(entries, ['ca']), { archivedSessionIds: ['ca'] }, statuses({ ca: { running: true }, cb: { running: true } }));
  assert.equal(out[0].subagents, undefined);
});

test('client: parentSessionId fallback works for older entries', async () => {
  const { buildRankedSessions } = await getClient();
  const entries = { p: main('p', { running: true }), c: { id: 'c', parentSessionId: 'p', origin: 'subagent', running: true } };
  const out = buildRankedSessions(snapshot(entries), {}, statuses({ c: { running: true } }));
  assert.deepEqual(out[0].subagents, [{ id: 'c', state: 'typing' }]);
});

test('client: waiting_approval/typing transition stays attached to the same id', async () => {
  const { buildRankedSessions } = await getClient();
  const entries = { p: main('p', { running: true }), a: child('a', 'p', { running: true }) };
  const pending = buildRankedSessions(snapshot(entries), {}, statuses({ a: { running: true, pendingInteraction: { kind: 'approval' } } }));
  assert.deepEqual(pending[0].subagents, [{ id: 'a', state: 'waiting_approval' }]);
  const resumed = buildRankedSessions(snapshot(entries), {}, statuses({ a: { running: true } }));
  assert.deepEqual(resumed[0].subagents, [{ id: 'a', state: 'typing' }]);
});

test('client: main-session classification is unchanged', async () => {
  const { classifySession } = await getClient();
  assert.equal(classifySession({}, { running: true }), 'running');
  assert.equal(classifySession({}, { pendingInteraction: { kind: 'approval' } }), 'approval');
  assert.equal(classifySession({}, { pendingInteraction: { kind: 'question' } }), 'question');
  assert.equal(classifySession({}, { pendingInteraction: { kind: 'other' } }), 'waiting');
  assert.equal(classifySession({}, { completionUnread: true }), 'done');
  assert.equal(classifySession({}, { completionUnread: true, completionFailed: true }), 'failed');
  assert.equal(classifySession({}, {}), 'idle');
});

// ---------------------------------------------------------------------------
// host index.js: sanitizeSessions
// ---------------------------------------------------------------------------
test('host: non-array input yields empty list', () => {
  assert.deepEqual(sanitizeSessions(null), []);
  assert.deepEqual(sanitizeSessions(undefined), []);
  assert.deepEqual(sanitizeSessions('nope'), []);
  assert.deepEqual(sanitizeSessions({}), []);
});

test('host: valid session normalised, unknown state falls back to idle', () => {
  const out = sanitizeSessions([{ id: 'a', title: 'Hello', state: 'running', updatedAt: 123 }]);
  assert.deepEqual(out, [{ id: 'a', title: 'Hello', state: 'running', updatedAt: 123 }]);
  assert.equal(sanitizeSessions([{ id: 'a', state: 'weird' }])[0].state, 'idle');
  assert.equal(sanitizeSessions([{ id: 'a', updatedAt: 'x' }])[0].updatedAt, 0);
});

test('host: invalid sessions, ids and title truncation', () => {
  const longTitle = 't'.repeat(500);
  const out = sanitizeSessions([
    null,
    'x',
    {},
    { id: '' },
    { id: 'x'.repeat(201) },
    { id: 'ok', title: longTitle, state: 'done', updatedAt: Infinity },
  ]);
  assert.equal(out.length, 1);
  assert.equal(out[0].id, 'ok');
  assert.equal(out[0].title.length, 240);
  assert.equal(out[0].updatedAt, 0);
});

test('host: caps at 100 sessions', () => {
  const input = Array.from({ length: 150 }, (_, i) => ({ id: `s${i}`, state: 'idle' }));
  assert.equal(sanitizeSessions(input).length, 100);
});

test('host: accepts only typing and waiting_approval sub-agents', () => {
  const out = sanitizeSessions([{
    id: 'p', state: 'running',
    subagents: [
      { id: 'c1', state: 'typing' },
      { id: 'c2', state: 'waiting_approval' },
      { id: 'c3', state: 'done' },
      { id: 'c4', state: 'idle' },
      { id: 'c5', state: 'approval' },
      { id: 'c6', state: 'weird' },
      { id: 'c7' },
    ],
  }]);
  assert.deepEqual(out[0].subagents, [
    { id: 'c1', state: 'typing' },
    { id: 'c2', state: 'waiting_approval' },
  ]);
});

test('host: caps sub-agents at four and skips malformed ids', () => {
  const out = sanitizeSessions([{
    id: 'p', state: 'running',
    subagents: [
      null, 'x', {}, { id: '' }, { id: 42 }, { id: 'x'.repeat(201) },
      { id: 'a', state: 'typing' }, { id: 'b', state: 'typing' },
      { id: 'c', state: 'typing' }, { id: 'd', state: 'typing' },
      { id: 'e', state: 'typing' }, { id: 'f', state: 'typing' },
    ],
  }]);
  assert.deepEqual(out[0].subagents, [
    { id: 'a', state: 'typing' }, { id: 'b', state: 'typing' },
    { id: 'c', state: 'typing' }, { id: 'd', state: 'typing' },
  ]);
});

test('host: finished sub-agent heartbeat removes previous subagents', () => {
  const before = sanitizeSessions([{ id: 'p', state: 'running', subagents: [{ id: 'a', state: 'typing' }, { id: 'b', state: 'typing' }] }]);
  const after = sanitizeSessions([{ id: 'p', state: 'running', subagents: [{ id: 'a', state: 'typing' }, { id: 'b', state: 'done' }] }]);
  assert.equal(before[0].subagents.length, 2);
  assert.deepEqual(after[0].subagents, [{ id: 'a', state: 'typing' }]);
  const none = sanitizeSessions([{ id: 'p', state: 'running', subagents: [{ id: 'a', state: 'done' }] }]);
  assert.equal('subagents' in none[0], false);
});

test('host: non-array subagents ignored without throwing', () => {
  for (const sub of [null, 'x', 42, {}, true]) {
    const out = sanitizeSessions([{ id: 'p', state: 'running', subagents: sub }]);
    assert.equal(out.length, 1);
    assert.equal('subagents' in out[0], false);
  }
});

// ---------------------------------------------------------------------------
// Shipped assets & pet-script invariants
// ---------------------------------------------------------------------------
function pngSize(relPath) {
  const b = fs.readFileSync(path.join(ROOT, relPath));
  assert.equal(b.subarray(0, 8).toString('hex'), '89504e470d0a1a0a', `${relPath} is not a PNG`);
  return { width: b.readUInt32BE(16), height: b.readUInt32BE(20) };
}

test('assets: sprite sheets and background cutouts have expected dimensions', () => {
  assert.deepEqual(pngSize('pet/whale_spritesheet.png'), { width: 240, height: 240 });
  assert.deepEqual(pngSize('pet/hats_spritesheet.png'), { width: 320, height: 40 });
  assert.deepEqual(pngSize('pet/whale_idle_spritesheet.png'), { width: 160, height: 120 });
  assert.deepEqual(pngSize('pet/sub_whale_spritesheet.png'), { width: 112, height: 96 });
  assert.deepEqual(pngSize('pet/whale_idle_extra_spritesheet.png'), { width: 160, height: 160 });
  assert.deepEqual(pngSize('pet/whale_seated_fidget_spritesheet.png'), { width: 160, height: 120 });
  assert.deepEqual(pngSize('pet/effects_extra_spritesheet.png'), { width: 128, height: 16 });
  assert.deepEqual(pngSize('pet/office_ambient_extras.png'), { width: 64, height: 16 });
  for (const name of ['office_bg_cutout.png', 'office_bg_christmas_cutout.png', 'office_bg_lunar_new_year_cutout.png', 'office_bg_halloween_cutout.png']) {
    assert.deepEqual(pngSize(`pet/${name}`), { width: 940, height: 688 }, name);
  }
});

test('assets: lib/assets exposes all 16 shipped PNGs with unique hashed names (v2.2 expansion + holiday bg v2.4)', () => {
  const files = fs.readdirSync(path.join(ROOT, 'lib/assets')).filter(x => x.endsWith('.png'));
  assert.equal(files.length, 16);
  assert.equal(new Set(files.map(x => x.replace(/-[0-9a-f]{12}\.png$/, ''))).size, 16);
  assert.ok(files.some(x => x.startsWith('whale_idle_spritesheet-')));
  assert.ok(files.some(x => x.startsWith('sub_whale_spritesheet-a18b709cc047')));
  assert.ok(files.includes('whale_idle_extra_spritesheet-961aa1258c89.png'));
  assert.ok(files.includes('whale_seated_fidget_spritesheet-0a35acd6bb00.png'));
  assert.ok(files.includes('effects_extra_spritesheet-d72808b7391b.png'));
  assert.ok(files.includes('office_ambient_extras-33428bdec269.png'));
  assert.ok(files.includes('office_bg_christmas-aa6d9432640b.png'));
  assert.ok(files.includes('office_bg_lunar_new_year-09c1f9eac88f.png'));
});

test('pet script: UTF-8 BOM preserved and v2.1 sub-whale lifecycle constants exist', () => {
  const b = fs.readFileSync(path.join(ROOT, 'pet/desktop-pet.ps1'));
  assert.deepEqual([...b.subarray(0, 3)], [0xef, 0xbb, 0xbf]);
  const text = b.toString('utf8');
  assert.match(text, /SubDoneMs\s*=\s*1500\.0/);
  assert.match(text, /SubEnterSpeed\s*=\s*280\.0/);
  assert.match(text, /SubExitSpeed\s*=\s*180\.0/);
  assert.match(text, /% 9/);
  assert.match(text, /exit_run\s+= @\{ row = 3; col_start = 0; frames = 4; fps = 8\.0 \}/);
});

test('v3.0 aux: pixel font (OFL) and floor-safe idle network with chat spots are shipped', () => {
  const ttf = path.join(ROOT, 'pet/fonts/fusion-pixel-12px-proportional-sc.ttf');
  assert.ok(fs.existsSync(ttf), 'pixel font missing');
  const fb = fs.readFileSync(ttf);
  assert.ok(fb.length > 1_000_000, 'pixel font too small');
  assert.equal(fb.subarray(0, 4).toString('hex'), '00010000');
  assert.ok(fs.existsSync(path.join(ROOT, 'pet/fonts/OFL-Fusion-Pixel.txt')));
  const routes = JSON.parse(fs.readFileSync(path.join(ROOT, 'pet/idle_routes.json'), 'utf8'));
  assert.equal(routes.version, '3.3');
  const nodeKeys = Object.keys(routes.nodes).sort();
  assert.equal(nodeKeys.length, 27);
  for (const k of ['water', 'door', 'visit0', 'visit1', 'visit2', 'visit3', 'visit4', 'visit5', 'loop0', 'loop9', 'nap2', 's5']) assert.ok(routes.nodes[k], 'missing ' + k);
  assert.deepEqual(routes.nodes.water, [1071, 511]);
  assert.deepEqual(routes.nodes.visit5, [587, 631]);
  assert.equal(routes.loopKeys.length, 10);
  assert.deepEqual(routes.napKeys, ['nap0', 'nap1', 'nap2']);
  for (const from of nodeKeys) {
    assert.deepEqual(Object.keys(routes.routes[from]).sort(), nodeKeys, 'route map incomplete for ' + from);
    for (const to of nodeKeys) {
      const p = routes.routes[from][to];
      assert.ok(Array.isArray(p) && p.length >= 1, `empty route ${from}->${to}`);
      assert.deepEqual(p[p.length - 1], routes.nodes[to], `route ${from}->${to} endpoint`);
    }
  }
});
