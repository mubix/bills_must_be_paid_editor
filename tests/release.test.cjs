const {test} = require('node:test');
const assert = require('node:assert/strict');
const fs = require('node:fs');
const os = require('node:os');
const path = require('node:path');
const crypto = require('node:crypto');
const publish = require('../scripts/release.cjs');
const missing = () => Object.assign(new Error('not found'), {status: 404});
function harness(t, options = {}) {
  const directory = fs.mkdtempSync(path.join(os.tmpdir(), 'bills-release-test-'));
  t.after(() => fs.rmSync(directory, {recursive: true, force: true}));
  const names = ['bills-editor-windows-amd64.zip', 'bills-editor-windows-arm64.zip', 'SHA256SUMS.txt'];
  let sums = '';
  for (const name of names.slice(0, 2)) { const data = Buffer.from(name); fs.writeFileSync(path.join(directory, name), data); sums += crypto.createHash('sha256').update(data).digest('hex') + '  ' + name + '\n'; }
  fs.writeFileSync(path.join(directory, names[2]), sums);
  const state = {assets: names.map((name, i) => ({name, id: i + 1})), tag: options.fresh ? null : 'old', calls: [], release: options.fresh ? null : {id: 42, body: '<!-- bills-run:1 -->'}};
  if (options.fresh) state.assets = [];
  let next = 10, branchReads = 0, promotions = 0;
  const repos = {
    getBranch: async () => ({data: {commit: {sha: options.stale || (options.advance && branchReads++ > 0) ? 'newer' : 'current'}}}),
    getReleaseByTag: async () => { if (!state.release) throw missing(); return {data: structuredClone(state.release)}; },
    createRelease: async arg => { state.calls.push('create'); state.release = {id: 42, ...arg}; return {data: structuredClone(state.release)}; },
    uploadReleaseAsset: async arg => {
      state.calls.push('upload'); if (options.uploadFail && next === 11) throw new Error('upload failed');
      const asset = {id: next++, name: arg.name, size: arg.data.length, state: 'uploaded', digest: 'sha256:' + crypto.createHash('sha256').update(arg.data).digest('hex')};
      state.assets.push(asset); return {data: structuredClone(asset)};
    },
    listReleaseAssets: async () => ({data: structuredClone(state.assets)}),
    updateReleaseAsset: async arg => {
      state.calls.push('rename'); if (options.promoteFail && names.includes(arg.name) && promotions++ === 1) throw new Error('promotion failed');
      assert.ok(!state.assets.some(a => a.id !== arg.asset_id && a.name === arg.name));
      state.assets.find(a => a.id === arg.asset_id).name = arg.name;
    },
    updateRelease: async arg => { state.calls.push('publish'); if (options.releaseFail) throw new Error('release failed'); Object.assign(state.release, arg); },
    deleteReleaseAsset: async arg => { state.calls.push('delete'); if (options.cleanupFail && arg.asset_id === 1) throw new Error('cleanup failed'); state.assets = state.assets.filter(a => a.id !== arg.asset_id); }
  };
  const git = {
    getRef: async () => { if (!state.tag) throw missing(); return {data: {object: {sha: state.tag}}}; },
    updateRef: async arg => { assert.equal(arg.ref, 'tags/latest'); if (!state.tag) throw missing(); state.tag = arg.sha; },
    createRef: async arg => { assert.equal(arg.ref, 'refs/tags/latest'); state.tag = arg.sha; },
    deleteRef: async arg => { assert.equal(arg.ref, 'tags/latest'); state.tag = null; }
  };
  const args = {directory, github: {rest: {repos, git}, paginate: async (fn, arg) => (await fn(arg)).data}, context: {repo: {owner: 'fiction', repo: 'editor'}, ref: 'refs/heads/main', eventName: 'push', sha: 'current', runNumber: 2, runId: 200, runAttempt: 1}, core: {info() {}, warning() {}}};
  return {state, args, names};
}
test('uploads and verifies all assets before deleting old ones; changes only latest', async t => {
  const h = harness(t); await publish(h.args);
  assert.equal(h.state.tag, 'current'); assert.deepEqual(h.state.assets.map(a => a.name).sort(), h.names.sort());
  assert.ok(h.state.calls.indexOf('delete') > h.state.calls.lastIndexOf('upload')); assert.ok(h.state.assets.every(a => a.id >= 10));
});
test('creates a first release as a draft until assets are ready', async t => { const h = harness(t, {fresh: true}); await publish(h.args); assert.equal(h.state.release.draft, false); assert.equal(h.state.tag, 'current'); });
test('superseded runs and PRs cannot publish', async t => {
  const h = harness(t, {stale: true}); await publish(h.args); assert.deepEqual(h.state.calls, []);
  h.args.context.eventName = 'pull_request'; await assert.rejects(publish(h.args), /restricted/);
});
test('main advancing during uploads retains existing assets and tag', async t => {
  const h = harness(t, {advance: true}); await publish(h.args); assert.equal(h.state.tag, 'old'); assert.ok(h.state.assets.every(a => a.id < 10));
});
for (const failure of ['uploadFail', 'promoteFail', 'releaseFail']) test(`${failure} retains original downloads and tag`, async t => {
  const h = harness(t, {[failure]: true}); await assert.rejects(publish(h.args)); assert.equal(h.state.tag, 'old');
  assert.deepEqual(h.state.assets.map(a => a.name).sort(), h.names.sort()); assert.ok(h.state.assets.every(a => a.id < 10));
});
test('cleanup failure cannot remove the successfully published downloads', async t => {
  const h = harness(t, {cleanupFail: true}); await assert.rejects(publish(h.args)); assert.equal(h.state.tag, 'current');
  for (const name of h.names) assert.ok(h.state.assets.find(a => a.name === name && a.id >= 10));
});
