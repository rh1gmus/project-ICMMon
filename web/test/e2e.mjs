// Browser test of web/icmmon.html, with Playwright driving Chrome or Edge.
//
//   npm i --no-save --prefix web playwright-core
//   CHROME=/path/to/chrome node web/test/e2e.mjs [screenshot-folder]
//   BROWSER_CHANNEL=msedge node web/test/e2e.mjs [screenshot-folder]    (installed Edge)
//
// Playwright can't click through the browser's folder picker, so the test copies
// examples/sample-workspace into the browser's private storage (OPFS). That gives
// the same kind of folder handle the picker gives; the page opens it through its
// test hook, and everything after that is the real page: reading, polling,
// follow, diffs, the edit list and the stage summary. The "agent" writes go
// through the same storage while the page watches.
import { createServer } from 'node:http';
import { readFileSync, readdirSync, statSync, mkdirSync, mkdtempSync } from 'node:fs';
import { tmpdir } from 'node:os';
import { join, resolve, dirname, relative, sep } from 'node:path';
import { fileURLToPath, pathToFileURL } from 'node:url';
import { createRequire } from 'node:module';
import assert from 'node:assert/strict';

const require = createRequire(import.meta.url);
const pw = (() => {
  for (const m of ['playwright-core', 'playwright']) {
    try { return require(m); } catch { /* next */ }
  }
  throw new Error('install playwright-core (npm i --no-save --prefix web playwright-core)');
})();

const here = dirname(fileURLToPath(import.meta.url));
const web = resolve(here, '..');
const repo = resolve(web, '..');
const page = join(web, 'icmmon.html');
const shots = resolve(process.argv[2] || mkdtempSync(join(tmpdir(), 'icmmon-shots-')));
mkdirSync(shots, { recursive: true });

const files = {};
(function walk(d) {
  for (const n of readdirSync(d)) {
    const p = join(d, n);
    if (statSync(p).isDirectory()) walk(p);
    else files[relative(join(repo, 'examples', 'sample-workspace'), p).split(sep).join('/')] = readFileSync(p, 'utf8');
  }
})(join(repo, 'examples', 'sample-workspace'));

// OPFS needs a secure page, and file:// pages can't share OPFS reliably, so the
// main run serves the page from 127.0.0.1. The first step also opens it from disk.
const server = createServer((req, res) => {
  if (new URL(req.url, 'http://x').pathname !== '/icmmon.html') { res.writeHead(404); res.end(); return; }
  res.writeHead(200, { 'content-type': 'text/html; charset=utf-8' });
  res.end(readFileSync(page));
});
await new Promise((r) => server.listen(0, '127.0.0.1', r));
const url = `http://127.0.0.1:${server.address().port}/icmmon.html`;

const browser = await pw.chromium.launch({
  executablePath: process.env.CHROME || undefined,
  channel: process.env.CHROME ? undefined : process.env.BROWSER_CHANNEL || 'chrome',
  args: process.env.CHROME_ARGS ? process.env.CHROME_ARGS.split(' ') : [],
});
const ctx = await browser.newContext({ viewport: { width: 1440, height: 860 }, deviceScaleFactor: 1 });
const results = [], errors = [];
function watch(p, label) {
  p.on('pageerror', (e) => errors.push(`${label}: ${e.message}`));
  p.on('console', (m) => { if (m.type() === 'error' || /Content Security Policy/i.test(m.text())) errors.push(`${label}: ${m.text()}`); });
}
async function step(name, fn) {
  const t = Date.now();
  try { await fn(); results.push(`ok   ${name} (${Date.now() - t} ms)`); }
  catch (e) { results.push(`FAIL ${name}: ${e.message.split('\n')[0]}`); throw e; }
}
const shot = async (p, name) => { await p.waitForTimeout(300); await p.screenshot({ path: join(shots, `${name}.png`) }); };
const rowText = (p) => p.$$eval('#tree .row', (rs) => rs.map((r) => r.textContent));
const selText = (p) => p.$eval('#tree .row.sel', (r) => r.textContent).catch(() => '');
// Write a file in the OPFS copy, as an agent would.
const write = (p, rel, text, append) => p.evaluate(async ([rel, text, append]) => {
  let d = await navigator.storage.getDirectory();
  d = await d.getDirectoryHandle('sample-workspace');
  const parts = rel.split('/');
  for (const s of parts.slice(0, -1)) d = await d.getDirectoryHandle(s, { create: true });
  const fh = await d.getFileHandle(parts[parts.length - 1], { create: true });
  const old = append ? await (await fh.getFile()).text() : '';
  const w = await fh.createWritable();
  await w.write(old + text); await w.close();
}, [rel, text, append]);

let exit = 0;
try {
  await step('page opens from a file:// address, read-only and offline', async () => {
    const p = await ctx.newPage(); watch(p, 'file');
    await p.goto(pathToFileURL(page).href);
    await p.waitForSelector('#welcome.on');
    assert.equal(await p.evaluate(() => isSecureContext), true);
    assert.equal(await p.evaluate(() => typeof showDirectoryPicker), 'function');
    assert.match(await p.$eval('meta[http-equiv="Content-Security-Policy"]', (m) => m.content), /default-src 'none'/);
    assert.equal(await p.isVisible('#w-pick'), true);
    await shot(p, '01-welcome');
    await p.close();
  });

  const p = await ctx.newPage(); watch(p, 'http');
  await p.goto(url);
  await step('opens examples/sample-workspace and shows the ICM markers', async () => {
    await p.evaluate(async (files) => {
      const root = await navigator.storage.getDirectory();
      try { await root.removeEntry('sample-workspace', { recursive: true }); } catch { /* first run */ }
      const ws = await root.getDirectoryHandle('sample-workspace', { create: true });
      for (const [rel, text] of Object.entries(files)) {
        let d = ws; const parts = rel.split('/');
        for (const s of parts.slice(0, -1)) d = await d.getDirectoryHandle(s, { create: true });
        const w = await (await d.getFileHandle(parts[parts.length - 1], { create: true })).createWritable();
        await w.write(text); await w.close();
      }
      window.__icmmon.open(ws);
    }, files);
    await p.waitForFunction(() => window.__icmmon.state.session && window.__icmmon.state.session.ready);
    const bar = await p.textContent('#bar');
    assert.match(bar, /ICM workspace · 3 stages · checks 1✓ 1✗/);
    const rows = await rowText(p);
    assert.ok(rows.some((r) => /^▼ 01_research\/ ◆ ✓/.test(r)), rows.join('\n'));
    assert.ok(rows.some((r) => /^▼ 02_draft\/ ◆ ✗/.test(r)), 'draft fails');
    assert.ok(rows.some((r) => /^▼ 03_review\/ ◇/.test(r)), 'review has no contract');
    assert.ok(rows[0].startsWith('▶ _shared/'), 'underscore folders first: ' + rows[0]);
    assert.match(await selText(p), /AGENTS\.md/);
    assert.equal(await p.textContent('#view h1'), 'Sample workspace - a three-stage writing pipeline');
    assert.ok(await p.$('#view table'), 'Markdown table rendered');
    await shot(p, '02-tree-and-file');
  });

  await step('renders a Markdown file with tasks, tables and code', async () => {
    await p.click('#tree .row:has-text("output/") >> nth=0');
    await p.click('#tree .row:has-text("output/") >> nth=1');
    await p.click('#tree .row:has-text("research.md")');
    await p.waitForSelector('#view .md li.task');
    assert.equal(await p.$$eval('#view .md li.task', (l) => l.length), 3);
    await p.click('#tree .row:has-text("draft.md")');
    await p.waitForSelector('#view .md pre code');
    assert.match(await p.textContent('#view pre code'), /def stage\(n\)/);
    await p.keyboard.press('r');
    await p.waitForSelector('#view .code');
    await p.keyboard.press('r');
  });

  await step('follow mode jumps to a new file an agent writes, and it glows', async () => {
    await p.keyboard.press('f');
    await write(p, '03_review/output/review.md', '# Review\n\n- [x] Read the draft\n');
    await p.waitForFunction(() => document.querySelector('#tree .row.sel')?.textContent.includes('review.md'), null, { timeout: 15000 });
    assert.match(await p.textContent('#view h1'), /Review/);
    assert.match(await selText(p), /\[!\] review\.md/);
    assert.match(await p.textContent('#bar'), /FOLLOW/);
    await shot(p, '03-follow');
  });

  await step('follow stays on a growing file, and the diff shows the new lines', async () => {
    await write(p, '03_review/output/review.md', '- [ ] Agree the title\n', true);
    await p.waitForFunction(() => document.querySelector('#view')?.textContent.includes('Agree the title'), null, { timeout: 15000 });
    await p.keyboard.press('d');
    await p.waitForSelector('#view .diff .add');
    const diff = await p.textContent('#view .diff');
    assert.match(diff, /\+- \[ \] Agree the title/);
    assert.match(await p.textContent('#view .notice'), /New file/);
    await shot(p, '04-diff');
    await p.keyboard.press('d');
  });

  await step('the diff of a changed file shows added and removed lines', async () => {
    await write(p, '02_draft/output/draft.md', files['02_draft/output/draft.md'].replace('Folder structure can replace', 'Folders can replace') + '\nNew closing line.\n');
    await p.waitForFunction(() => document.querySelector('#tree .row.sel')?.textContent.includes('draft.md'), null, { timeout: 15000 });
    await p.keyboard.press('d');
    await p.waitForSelector('#view .diff .del');
    const diff = await p.textContent('#view .diff');
    assert.match(diff, /-Folder structure can replace/);
    assert.match(diff, /\+Folders can replace/);
    await p.keyboard.press('d');
  });

  await step('edit list shows what was written this session', async () => {
    await p.keyboard.press('e');
    await p.waitForFunction(() => document.querySelectorAll('#tree .row').length === 2 && /\+\d/.test(document.querySelector('#tree').textContent), null, { timeout: 10000 });
    const rows = await rowText(p);
    assert.match(rows[0], /02_draft\/output\/draft\.md .*\+3 −1/);
    assert.match(rows[1], /03_review\/output\/review\.md \(new\) \+4 −0 ×2/);
    await shot(p, '05-edits');
    await p.keyboard.press('e');
  });

  await step('stage summary names the next stage', async () => {
    await p.keyboard.press('o');
    await p.waitForSelector('#view .sum');
    assert.match(await p.textContent('#view'), /Next stage: 02_draft \(its check says fail: second paragraph is passive voice\)/);
    await shot(p, '06-stages');
    await write(p, '02_draft/output/check.md', 'pass\n');
    await p.waitForFunction(() => /Next stage: 03_review \(no check\.md yet\)/.test(document.querySelector('#view').textContent), null, { timeout: 15000 });
    await p.keyboard.press('o');
  });

  await step('filter, flat list, sort and dot files', async () => {
    await p.keyboard.press('f'); // follow off
    await p.keyboard.press('/');
    await p.keyboard.type('check');
    await p.keyboard.press('Enter');
    let rows = await rowText(p);
    assert.ok(rows.every((r) => /check\.md|\//.test(r)), rows.join('\n'));
    await p.keyboard.press('Escape');
    assert.equal(await p.isVisible('#filterbox'), false, 'Esc clears the kept filter');
    await p.keyboard.press('t');
    rows = await rowText(p);
    assert.match(rows[0], /^\[!\] 02_draft\/output\/check\.md/);
    await p.keyboard.press('t');
    await p.keyboard.press('s');
    assert.match(await p.textContent('#sorttag'), /Most recent/);
    for (let i = 0; i < 3; i++) await p.keyboard.press('s');
    assert.match(await p.textContent('#sorttag'), /Name/);
  });

  await step('a relative link in Markdown opens that file', async () => {
    await write(p, 'links.md', '# Links\n\nSee [the draft](02_draft/output/draft.md) and [the site](https://example.com).\n');
    await p.waitForSelector('#tree .row:has-text("links.md")', { timeout: 15000 });
    await p.click('#tree .row:has-text("links.md")');
    await p.waitForSelector('#view .link.file');
    await p.click('#view .link.file');
    assert.equal(await p.evaluate(() => window.__icmmon.state.sel), '02_draft/output/draft.md');
    assert.equal(await p.$$eval('#view a', (a) => a.length), 0, 'no real links: the page never navigates away');
  });

  await step('every theme draws, and the choice is kept', async () => {
    const names = ['default', 'neon', 'matrix', 'techno', 'acid', 'ultraviolet', 'redline', 'cream'];
    await p.click('#tree .row:has-text("research.md")');
    for (const name of names.slice(1)) {
      await p.keyboard.press('T');
      assert.equal(await p.evaluate(() => document.body.dataset.theme), name);
      await shot(p, `theme-${name}`);
    }
    await p.reload();
    assert.equal(await p.evaluate(() => document.body.dataset.theme), 'cream');
    await p.keyboard.press('T');
    assert.equal(await p.evaluate(() => document.body.dataset.theme), 'default');
  });

  await step('recognises a team bench folder and its open sign-offs', async () => {
    await p.evaluate(async () => {
      const root = await navigator.storage.getDirectory();
      try { await root.removeEntry('bench', { recursive: true }); } catch { /* first run */ }
      const b = await root.getDirectoryHandle('bench', { create: true });
      const put = async (rel, text) => {
        let d = b; const parts = rel.split('/');
        for (const s of parts.slice(0, -1)) d = await d.getDirectoryHandle(s, { create: true });
        const w = await (await d.getFileHandle(parts[parts.length - 1], { create: true })).createWritable();
        await w.write(text); await w.close();
      };
      await put('_team/standards.md', '# Standards\n');
      await put('customers/example-co/2026-01-move/PROJECT.md', 'title: Example move\n');
      await put('customers/example-co/2026-01-move/stages/01_plan/CONTEXT.md', '# Plan\n');
      await put('customers/example-co/2026-01-move/stages/01_plan/output/check.md', 'pass\n');
      await put('customers/example-co/2026-01-move/stages/02_build/CONTEXT.md', '# Build\n');
      await put('customers/example-co/2026-01-move/stages/02_build/output/check.md', 'open: waiting on reviewer\n');
      window.__icmmon.open(b);
    });
    await p.waitForFunction(() => window.__icmmon.state.session && window.__icmmon.state.session.ready);
    assert.match(await p.textContent('#bar'), /team bench · 2 stages/);
    await p.keyboard.press('o');
    await p.waitForSelector('#view .sum');
    const v = await p.textContent('#view');
    assert.match(v, /customers\/example-co\/2026-01-move/);
    assert.match(v, /◌ open/);
    assert.match(v, /Next stage: 02_build \(its check is open: waiting on reviewer\)/);
    await shot(p, '07-bench');
  });

  await step('sample data mode runs its scripted agent', async () => {
    const q = await ctx.newPage(); watch(q, 'sample');
    await q.goto(url);
    await q.click('#w-sample');
    await q.waitForSelector('#tree .row');
    await q.keyboard.press('f');
    await q.waitForFunction(() => document.querySelector('#tree .row.sel')?.textContent.includes('draft.md'), null, { timeout: 15000 });
    await shot(q, '08-sample');
    await q.close();
  });

  assert.deepEqual(errors, [], 'no page errors and no blocked requests');
} catch (e) {
  exit = 1;
  console.error(e);
} finally {
  await browser.close();
  server.close();
}
console.log(results.join('\n'));
if (errors.length) console.log('page errors:\n' + errors.join('\n'));
console.log('screenshots: ' + shots);
process.exit(exit);
