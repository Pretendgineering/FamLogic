// Browser checks for Home layout files: a page or the whole layout is saved as a file with no private targets,
// and a file adds pages after the existing ones with a preview, changing nothing that is there. Phone and desktop
// width; the API is mocked in memory.
import { createServer } from 'node:http';
import { readFileSync, existsSync, mkdirSync, writeFileSync, mkdtempSync } from 'node:fs';
import { tmpdir } from 'node:os';
import path from 'node:path';
import { fileURLToPath } from 'node:url';
import { chromium } from 'playwright-core';

const here = path.dirname(fileURLToPath(import.meta.url));
const dist = path.join(here, '..', 'dist');
const types = { '.html': 'text/html', '.js': 'text/javascript', '.css': 'text/css' };
const server = createServer((req, res) => {
  let f = path.join(dist, decodeURIComponent(req.url.split('?')[0]));
  if (!existsSync(f) || !path.extname(f)) f = path.join(dist, 'index.html');
  res.writeHead(200, { 'content-type': types[path.extname(f)] ?? 'application/octet-stream' });
  res.end(readFileSync(f));
});
await new Promise((r) => server.listen(0, '127.0.0.1', r));
const base = `http://127.0.0.1:${server.address().port}/`;

const shots = process.env.HOME_SHOTS;
if (shots) mkdirSync(shots, { recursive: true });
const failures = [];
const check = (ok, msg) => { if (!ok) failures.push(msg); };
const launch = process.env.A11Y_CHROME ? { executablePath: process.env.A11Y_CHROME } : { channel: 'chrome' };
const browser = await chromium.launch({ ...launch, args: ['--no-sandbox'] });


const items = [
  { id: 'clock-1', tile: 'clock', w: 2, h: 1, col: 0, row: 0 },
  { id: 'cl-1', tile: 'checklists', w: 2, h: 2, col: 2, row: 0, settings: { list: 'private-list-id' } },
  { id: 'group-1', tile: 'group.summary', w: 2, h: 1, col: 0, row: 6 },
];

for (const [label, viewport] of [['phone', { width: 390, height: 800 }], ['desktop', { width: 1280, height: 900 }]]) {
  const ctx = await browser.newContext({ viewport, acceptDownloads: true });
  const page = await ctx.newPage();
  const state = { puts: [], version: 1, layout: { columns: 4, pageRows: 6, items, pageNames: ['Today', 'Evening'] } };
  await page.addInitScript(() => localStorage.setItem('famlogic.session', JSON.stringify({ token: 't', deviceId: 'd', accountId: 'a' })));
  await page.route('**/v1/**', (route) => {
    const u = new URL(route.request().url());
    const json = (b, status = 200) => route.fulfill({ status, contentType: 'application/json', body: JSON.stringify(b) });
    if (u.pathname === '/v1/me') return json({ accountId: 'a', username: 'robin', deviceId: 'd' });
    if (u.pathname === '/v1/groups') return json({ groups: [{ groupId: 'g1', groupName: 'Cedar', membershipId: 'm1', displayName: 'Robin', isGroupAdmin: true, archived: false, suspended: false, deletionState: '' }] });
    if (u.pathname === '/v1/unread') return json({ counts: {} });
    if (u.pathname.endsWith('/open')) return route.fulfill({ status: 204 });
    if (u.pathname.endsWith('/changes')) return json({ changes: [], next: 0 });
    if (u.pathname === '/v1/groups/g1/home') {
      if (route.request().method() === 'PUT') {
        const body = route.request().postDataJSON();
        state.puts.push(body);
        state.version += 1;
        state.layout = { ...body };
        return json({ version: state.version, columns: body.columns, pageRows: body.pageRows, items: body.items, managed: false });
      }
      return json({ version: state.version, ...state.layout, managed: false });
    }
    return json({ tasks: [], events: [], occurrences: [], items: [], calendars: [] });
  });
  await page.goto(base);
  await page.waitForSelector('section[aria-label=Home]');
  await page.getByRole('button', { name: 'Arrange' }).click();
  await page.getByRole('group', { name: 'Layout files' }).waitFor();
  // Save all pages: private list id never in the file.
  const [dl] = await Promise.all([page.waitForEvent('download'), page.getByRole('button', { name: 'Save all pages as a file' }).click()]);
  const saved = readFileSync(await dl.path(), 'utf8');
  check(dl.suggestedFilename() === 'home-layout.json', `${label}: file name ${dl.suggestedFilename()}`);
  check(!saved.includes('private-list-id'), `${label}: the file carries a private target`);
  check(JSON.parse(saved).pages.length === 2, `${label}: the file does not hold both pages`);
  if (shots) await page.screenshot({ path: path.join(shots, `${label}-files.png`), fullPage: true });
  // Not a layout file.
  const dir = mkdtempSync(path.join(tmpdir(), 'lf-'));
  writeFileSync(path.join(dir, 'bad.json'), '{"hello":1}');
  await page.getByLabel('Layout file', { exact: true }).setInputFiles(path.join(dir, 'bad.json'));
  await page.getByRole('alert').filter({ hasText: 'This is not a FamLogic layout file.' }).waitFor();
  // A good file: preview, cancel changes nothing, add appends.
  writeFileSync(path.join(dir, 'good.json'), saved);
  await page.getByLabel('Layout file', { exact: true }).setInputFiles(path.join(dir, 'good.json'));
  await page.getByRole('group', { name: 'What this file adds' }).waitFor();
  check(await page.getByText('This file adds 2 pages with 3 tiles after your own.').count() === 1, `${label}: the preview does not say what it adds`);
  check(await page.getByText('1 tile needs you to choose what it shows.').count() === 1, `${label}: the preview does not say a tile needs choosing`);
  if (shots) await page.screenshot({ path: path.join(shots, `${label}-preview.png`), fullPage: true });
  const putsBefore = state.puts.length;
  await page.getByRole('button', { name: 'Cancel' }).click();
  await page.waitForTimeout(700);
  check(state.puts.length === putsBefore, `${label}: Cancel saved something`);
  await page.getByLabel('Layout file', { exact: true }).setInputFiles(path.join(dir, 'good.json'));
  await page.getByRole('button', { name: 'Add these pages' }).click();
  await page.waitForFunction(() => true);
  await page.waitForTimeout(900);
  const put = state.puts.at(-1);
  check(put && put.items.length === 6, `${label}: expected 6 tiles saved, got ${put?.items.length}`);
  check(put && JSON.stringify(put.items.slice(0, 3)) === JSON.stringify(items), `${label}: existing tiles changed`);
  check(put && put.items[3].row === 12 && put.items[5].row === 18, `${label}: new pages are not after the old ones`);
  check(put && !JSON.stringify(put).includes('private-list-id') || put.items.filter((i) => i.settings?.list === 'private-list-id').length === 1, `${label}: the private target was copied`);
  check(put && put.pageNames.join(',') === 'Today,Evening,Today,Evening', `${label}: page names ${put?.pageNames}`);
  check(!(await page.evaluate(() => document.documentElement.scrollWidth > window.innerWidth + 1)), `${label}: sideways scroll`);
  await ctx.close();
}
await browser.close();
server.close();
if (failures.length) { console.error(failures.join('\n')); process.exit(1); }
console.log('layout file checks passed');
