'use strict';
const fs = require('node:fs');
const crypto = require('node:crypto');
const names = ['bills-editor-windows-amd64.zip', 'bills-editor-windows-arm64.zip', 'SHA256SUMS.txt'];

// Only the latest tag/release is changed. All uploads precede old-asset deletion.
module.exports = async function publish({github, context, core, directory = 'dist'}) {
  if (context.ref !== 'refs/heads/main' || !['push', 'workflow_dispatch'].includes(context.eventName)) {
    throw new Error('Publishing is restricted to main push/dispatch runs.');
  }
  const repo = context.repo, api = github.rest, run = context.runNumber;
  const current = async () => (await api.repos.getBranch({...repo, branch: 'main'})).data.commit.sha === context.sha;
  if (!await current()) { core.info('Superseded commit; release unchanged.'); return; }
  const files = new Map(names.map(name => [name, fs.readFileSync(`${directory}/${name}`)]));
  const sums = files.get('SHA256SUMS.txt').toString('utf8');
  for (const name of names.slice(0, 2)) {
    const digest = crypto.createHash('sha256').update(files.get(name)).digest('hex');
    if (!sums.split('\n').includes(`${digest}  ${name}`)) throw new Error(`Checksum mismatch: ${name}`);
  }
  let release;
  try { release = (await api.repos.getReleaseByTag({...repo, tag: 'latest'})).data; }
  catch (e) { if (e.status !== 404) throw e; }
  const previousRun = Number(release?.body?.match(/<!-- bills-run:(\d+) -->/)?.[1] || 0);
  if (previousRun > run) { core.info('A newer passing run already published; release unchanged.'); return; }
  let oldRef;
  try { oldRef = (await api.git.getRef({...repo, ref: 'tags/latest'})).data.object.sha; }
  catch (e) { if (e.status !== 404) throw e; }
  if (!release) release = (await api.repos.createRelease({...repo, tag_name: 'latest', target_commitish: context.sha, name: 'Latest', draft: true})).data;
  const staged = [], renamedOld = [], promoted = [];
  const marker = `${context.runId}-${context.runAttempt || 1}`;
  let tagMoved = false, published = false;
  try {
    for (const name of names) {
      const data = files.get(name);
      const asset = (await api.repos.uploadReleaseAsset({...repo, release_id: release.id, name: `${name}.incoming-${marker}`, data, headers: {'content-type': 'application/octet-stream', 'content-length': data.length}})).data;
      staged.push({asset, name});
      const expected = 'sha256:' + crypto.createHash('sha256').update(data).digest('hex');
      if (asset.state !== 'uploaded' || asset.size !== data.length || asset.digest !== expected) throw new Error(`Uploaded asset verification failed: ${name}`);
    }
    if (!await current()) { core.info('Main advanced during upload; current release preserved.'); return; }
    const old = await github.paginate(api.repos.listReleaseAssets, {...repo, release_id: release.id, per_page: 100});
    for (const {asset, name} of staged) {
      const existing = old.find(a => a.name === name);
      if (existing) {
        await api.repos.updateReleaseAsset({...repo, asset_id: existing.id, name: `${name}.previous-${marker}`});
        renamedOld.push(existing);
      }
      await api.repos.updateReleaseAsset({...repo, asset_id: asset.id, name});
      promoted.push({asset, name});
    }
    try { await api.git.updateRef({...repo, ref: 'tags/latest', sha: context.sha, force: true}); }
    catch (e) { if (e.status !== 404 && e.status !== 422) throw e; await api.git.createRef({...repo, ref: 'refs/tags/latest', sha: context.sha}); }
    tagMoved = true;
    await api.repos.updateRelease({...repo, release_id: release.id, tag_name: 'latest', target_commitish: context.sha, name: 'Latest', draft: false, prerelease: false, make_latest: 'true', body: `Windows save editor preview. Download the ZIP for your processor and verify SHA256SUMS.txt.\n\nBuild: ${context.sha}. Linux, native Windows and browser CI passed. In-game acceptance is not established by these tests.\n\n<!-- bills-run:${run} -->`});
    published = true;
    // No unrelated releases or tags are enumerated or deleted.
    const keep = new Set(staged.map(s => s.asset.id));
    const assets = await github.paginate(api.repos.listReleaseAssets, {...repo, release_id: release.id, per_page: 100});
    for (const asset of assets) if (!keep.has(asset.id)) await api.repos.deleteReleaseAsset({...repo, asset_id: asset.id});
    staged.length = 0;
  } catch (error) {
    if (published) { core.warning('The new release is valid; obsolete asset cleanup needs a retry.'); throw error; }
    if (tagMoved) {
      try {
        if (oldRef) await api.git.updateRef({...repo, ref: 'tags/latest', sha: oldRef, force: true});
        else await api.git.deleteRef({...repo, ref: 'tags/latest'});
      } catch (e) { core.warning(`Could not restore the previous latest tag: ${e.message}`); }
    }
    // Keep old downloads available if asset promotion fails. Never delete originals on upload failure.
    for (const {asset, name} of promoted.reverse()) {
      try { await api.repos.updateReleaseAsset({...repo, asset_id: asset.id, name: `${name}.incoming-${marker}`}); } catch (e) { core.warning(`Could not undo asset promotion: ${e.message}`); }
    }
    for (const asset of renamedOld.reverse()) {
      try { await api.repos.updateReleaseAsset({...repo, asset_id: asset.id, name: asset.name}); } catch (e) { core.warning(`Could not restore an old asset name: ${e.message}`); }
    }
    throw error;
  } finally {
    for (const {asset} of published ? [] : staged) {
      try { await api.repos.deleteReleaseAsset({...repo, asset_id: asset.id}); } catch (e) { core.warning(`Temporary release asset remains: ${e.message}`); }
    }
  }
};
