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
  assert.deepEqual(pngSize('pet/hats_spritesheet.png'), { width: 440, height: 40 });
  assert.deepEqual(pngSize('pet/whale_idle_spritesheet.png'), { width: 160, height: 120 });
  assert.deepEqual(pngSize('pet/sub_whale_spritesheet.png'), { width: 112, height: 96 });
  assert.deepEqual(pngSize('pet/whale_idle_extra_spritesheet.png'), { width: 160, height: 160 });
  assert.deepEqual(pngSize('pet/whale_seated_fidget_spritesheet.png'), { width: 160, height: 120 });
  assert.deepEqual(pngSize('pet/effects_extra_spritesheet.png'), { width: 128, height: 16 });
  assert.deepEqual(pngSize('pet/office_ambient_extras.png'), { width: 64, height: 16 });
  for (const name of ['office_bg_cutout.png', 'office_bg_christmas_cutout.png', 'office_bg_lunar_new_year_cutout.png', 'office_bg_halloween_cutout.png', 'office_bg_mid_autumn_cutout.png', 'office_bg_valentine_cutout.png', 'office_bg_sakura_spring_cutout.png']) {
    assert.deepEqual(pngSize(`pet/${name}`), { width: 940, height: 688 }, name);
  }
  const props = {
    'props/prop_water_cooler.png': { width: 36, height: 52 },
    'props/prop_coffee_machine.png': { width: 42, height: 52 },
    'props/prop_christmas_tree.png': { width: 38, height: 50 },
    'props/prop_kumquat_tree.png': { width: 34, height: 46 },
    'props/prop_jack_o_lantern.png': { width: 34, height: 34 },
    'props/prop_mooncakes_table.png': { width: 40, height: 38 },
    'props/prop_rose_bouquet.png': { width: 34, height: 42 },
    'props/prop_sakura_bonsai.png': { width: 38, height: 46 },
  };
  for (const [name, size] of Object.entries(props)) assert.deepEqual(pngSize(`pet/${name}`), size, name);
});

test('assets: lib/assets exposes all 27 shipped PNGs with unique hashed names (v3.1: 19 originals + 8 isometric props)', () => {
  const files = fs.readdirSync(path.join(ROOT, 'lib/assets')).filter(x => x.endsWith('.png'));
  assert.equal(files.length, 27);
  assert.equal(new Set(files.map(x => x.replace(/-[0-9a-f]{12}\.png$/, ''))).size, 27);
  assert.ok(files.some(x => x.startsWith('whale_idle_spritesheet-')));
  assert.ok(files.some(x => x.startsWith('sub_whale_spritesheet-a18b709cc047')));
  assert.ok(files.includes('whale_idle_extra_spritesheet-961aa1258c89.png'));
  assert.ok(files.includes('whale_seated_fidget_spritesheet-0a35acd6bb00.png'));
  assert.ok(files.includes('effects_extra_spritesheet-d72808b7391b.png'));
  assert.ok(files.includes('office_ambient_extras-33428bdec269.png'));
  for (const name of [
    'hats_spritesheet-6244e5419928.png',
    'office_bg-bdaeaad8d543.png', 'office_bg_christmas-8e651f64f634.png', 'office_bg_lunar_new_year-d7e839159e10.png', 'office_bg_halloween-1512fdf81d09.png',
    'office_bg_mid_autumn-2e6b219e2b13.png', 'office_bg_valentine-b204a02b2849.png', 'office_bg_sakura_spring-3e2fbe2370c9.png',
    'prop_water_cooler-05efc3f634c9.png', 'prop_coffee_machine-b46705e277f1.png', 'prop_christmas_tree-c7f9ff492fec.png', 'prop_kumquat_tree-686bed403edb.png',
    'prop_jack_o_lantern-f1daea87bafe.png', 'prop_mooncakes_table-df34f296ca86.png', 'prop_rose_bouquet-e1f68b42c6d0.png', 'prop_sakura_bonsai-84984a7eecd4.png',
  ]) assert.ok(files.includes(name), 'missing ' + name);
  // Old v2.4 hashed backgrounds and the 8-hat sheet were replaced by v3.0 revisions.
  assert.ok(!files.includes('office_bg_christmas-aa6d9432640b.png'));
  assert.ok(!files.includes('office_bg_lunar_new_year-09c1f9eac88f.png'));
  assert.ok(!files.includes('hats_spritesheet-f37e7c2d32a9.png'));
  // The flat v3.0 prop hashes were replaced by the isometric v3.1 redraw.
  assert.ok(!files.includes('prop_water_cooler-dffd3438fc0b.png'));
  assert.ok(!files.includes('prop_coffee_machine-168fdc5f12f3.png'));
});

test('pet script: UTF-8 BOM preserved and v2.1 sub-whale lifecycle constants exist', () => {
  const b = fs.readFileSync(path.join(ROOT, 'pet/desktop-pet.ps1'));
  assert.deepEqual([...b.subarray(0, 3)], [0xef, 0xbb, 0xbf]);
  const text = b.toString('utf8');
  assert.match(text, /SubDoneMs\s*=\s*1500\.0/);
  assert.match(text, /SubEnterSpeed\s*=\s*280\.0/);
  assert.match(text, /SubExitSpeed\s*=\s*180\.0/);
  assert.match(text, /% 12/);
  assert.match(text, /for \(\$f = 0; \$f -lt 11; \$f\+\+\)/);
  assert.match(text, /'rabbit_ears', 'heart_band', 'sakura_pin'/);
  assert.match(text, /exit_run\s+= @\{ row = 3; col_start = 0; frames = 4; fps = 8\.0 \}/);
});

test('v3.1 deco props & themes: seven themes, 14 user-picked floor slots, 8 deco props, mirror flip and dynamic stand points', () => {
  const text = fs.readFileSync(path.join(ROOT, 'pet/desktop-pet.ps1'), 'utf8');
  for (const theme of ['mid_autumn', 'valentine', 'sakura_spring']) {
    assert.ok(text.includes(`${theme}     = 'office_bg_${theme}_cutout.png'`) || text.includes(`office_bg_${theme}_cutout.png`), 'missing theme file ' + theme);
  }
  for (const prop of ['water_cooler', 'coffee_machine', 'christmas_tree', 'kumquat_tree', 'jack_o_lantern', 'mooncakes_table', 'rose_bouquet', 'sakura_bonsai']) {
    assert.ok(text.includes(`${prop} = @{`), 'missing prop def ' + prop);
  }
  assert.match(text, /width = 36\.0; height = 52\.0; pivotX = 18\.0; pivotY = 45\.0; scale = 2\.9; defaultSlot = 5/);
  assert.match(text, /width = 42\.0; height = 52\.0; pivotX = 21\.0; pivotY = 45\.0; scale = 3\.0; defaultSlot = 2/);
  assert.match(text, /interactX = -48\.0; interactY = 16\.0/);
  assert.match(text, /interactX = -52\.0; interactY = 16\.0/);
  // Authored by 起司 from the numbered 81-tile floor map (red-marked tiles).
  for (const slot of [[660, 271], [607, 297], [342, 427], [289, 453], [236, 479], [1084, 479], [289, 505], [342, 531], [395, 557], [448, 583], [501, 609], [554, 635], [607, 661], [660, 687]]) {
    assert.ok(text.includes(`x = ${slot[0]}.0; y = ${slot[1]}.0`), 'missing placement slot ' + slot.join(','));
  }
  // Tiles she did not mark stay out (no heuristic re-adding).
  for (const bad of [[554, 323], [819, 505], [607, 401], [872, 531], [713, 453], [978, 531]]) {
    assert.ok(!text.includes(`x = ${bad[0]}.0; y = ${bad[1]}.0`), 'unselected tile should not be a placement slot: ' + bad.join(','));
  }
  // #4 (554,323) sits on the wall/door-frame skirting, not visible floor:
  // the coffee machine there floated, so it was dropped from the list too.
  assert.ok(!text.includes('x = 554.0; y = 323.0'), 'map #4 (wall/door-frame edge) must not be a placement slot');
  // #53 (1031,505), the cell in front of the water cooler, was removed on
  // 起司's request: coffee machine there made the two facilities fight.
  assert.ok(!text.includes('x = 1031.0; y = 505.0'), 'map #53 in front of water cooler must not be a placement slot');
  for (const hidden of ['x = 289.0; y = 453.0', 'x = 1084.0; y = 479.0']) {
    assert.ok(text.includes(hidden), 'water/holiday default tile must remain a placement slot: ' + hidden);
  }
  // WPF Polygon points must sit in the 0..26.5 x 0..13 local box. Points
  // centred on (0,0) made Canvas subtract the half-size twice, shifting every
  // rendered tile by one isometric step (-53,-26 native px) up-left.
  const polyBlock = text.slice(text.indexOf('$poly = New-Object System.Windows.Shapes.Polygon'), text.indexOf('$script:SlotShapes += $poly'));
  assert.ok(polyBlock.includes('Point(13.25, 0.0)'), 'slot polygon top vertex must be local (13.25, 0)');
  assert.ok(polyBlock.includes('Point(26.5, 6.5)'), 'slot polygon right vertex must be local (26.5, 6.5)');
  assert.ok(polyBlock.includes('Point(13.25, 13.0)'), 'slot polygon bottom vertex must be local (13.25, 13)');
  assert.ok(polyBlock.includes('Point(0.0, 6.5)'), 'slot polygon left vertex must be local (0, 6.5)');
  assert.ok(!polyBlock.includes('Point(-13.25') && !polyBlock.includes('Point(0.0, -6.5)'), 'slot polygon points must not be centred on the origin');
  assert.ok(polyBlock.includes('SetLeft($poly, $cx - 13.25)') && polyBlock.includes('SetTop($poly, $cy - 6.5)'), 'slot polygon Canvas offset must be centre minus half size');
  assert.match(text, /function Find-NearestSlot/);
  assert.match(text, /function Find-NearestFreeSlot/);
  assert.match(text, /function Update-SlotVisuals/);
  assert.match(text, /function Set-DecorMode/);
  assert.match(text, /function Resolve-PropCollisions/);
  assert.match(text, /装修模式/);
  assert.match(text, /DebugDecorMode/);
  assert.match(text, /PropFlipX/);
  assert.match(text, /\$propSlot\.flip = -not \[bool\]\$propSlot\.flip/);
  assert.ok(!text.includes('function Clamp-PropPosition'), 'old free-floating clamp should be gone');
  assert.match(text, /function Get-IdleDrinkRoute/);
  assert.match(text, /function Sync-IdleDrinkTrips/);
  assert.match(text, /function Get-PropAtPoint/);
  assert.match(text, /function Reset-PropPositions/);
  assert.match(text, /摆件归位/);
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

test('go pet is staged out of the Low-labeled workspace so the tray icon can register', () => {
  const host = fs.readFileSync(path.join(ROOT, 'index.js'), 'utf8');
  assert.match(host, /const RUNTIME_DIR = path\.join\(DATA_DIR, 'runtime'\)/);
  assert.match(host, /const STAGED_PET_BIN = path\.join\(RUNTIME_DIR, 'dsh-whale-pet\.exe'\)/);
  assert.match(host, /function stagePetBinary\(\)/);
  assert.match(host, /const petBin = useGo \? stagePetBinary\(\) : PET_BIN/);
  assert.match(host, /spawn\(petBin, commonArgs/);
  assert.match(host, /'-AssetsDir', PET_DIR/);
});
