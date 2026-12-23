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
  const state = { puts: [], version: 1, templates: [], offersIn: [{ id: 'ofr_1', name: 'School week', pages: 1, tiles: 2, from: 'm2', fromName: 'Jules', to: 'm1', state: 'pending', createdAt: '2026-12-23T10:00:00Z' }], offerOut: [], answers: [], sentTo: null, layout: { columns: 4, pageRows: 6, items, pageNames: ['Today', 'Evening'] } };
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
    if (u.pathname === '/v1/groups/g1/members') return json({ members: [{ membershipId: 'm1', displayName: 'Robin', isGroupAdmin: true, suspended: false }, { membershipId: 'm2', displayName: 'Jules', isGroupAdmin: false, suspended: false }] });
    const mm = route.request().method();
    if (u.pathname === '/v1/groups/g1/home/templates') {
      if (mm === 'POST') { const b = route.request().postDataJSON(); state.templates.push({ id: 'tpl_' + state.templates.length, name: b.name, pages: b.package.pages.length, tiles: b.package.pages.reduce((n, p) => n + p.items.length, 0), pkg: b.package, createdAt: '2026-12-23T10:00:00Z' }); return json({ id: 'tpl_x', name: b.name, pages: 1, tiles: 1, createdAt: '2026-12-23T10:00:00Z' }, 201); }
      return json({ items: state.templates.map(({ pkg, ...t }) => t) });
    }
    if (/\/home\/templates\/tpl_\d$/.test(u.pathname)) {
      const t = state.templates.find((x) => u.pathname.endsWith(x.id));
      if (mm === 'DELETE') { state.templates = state.templates.filter((x) => x !== t); return route.fulfill({ status: 204 }); }
      return json({ summary: { id: t.id, name: t.name, pages: t.pages, tiles: t.tiles, createdAt: t.createdAt }, package: t.pkg });
    }
    if (u.pathname === '/v1/groups/g1/home/offers') {
      if (mm === 'POST') { state.sentTo = route.request().postDataJSON(); state.offerOut.push({ id: 'ofr_9', name: state.sentTo.name, pages: 2, tiles: 3, from: 'm1', to: state.sentTo.to, state: 'pending', createdAt: '2026-12-23T10:00:00Z' }); return json(state.offerOut[0], 201); }
      return json({ items: u.searchParams.get('box') === 'out' ? state.offerOut : state.offersIn.filter((o) => o.state === 'pending') });
    }
    if (u.pathname === '/v1/groups/g1/home/offers/ofr_1') return json({ summary: state.offersIn[0], package: { format: 'famlogic-home-layout', version: 1, columns: 4, pageRows: 6, pages: [{ name: 'School', items: [{ tile: 'clock', w: 2, h: 1, col: 0, row: 0 }, { tile: 'group.summary', w: 2, h: 1, col: 0, row: 1 }] }] } });
    if (u.pathname === '/v1/groups/g1/home/offers/ofr_1/answer') { const b = route.request().postDataJSON(); state.answers.push(b.action); state.offersIn[0].state = b.action === 'accept' ? 'accepted' : 'declined'; return route.fulfill({ status: 204 }); }
    return json({ tasks: [], events: [], occurrences: [], items: [], calendars: [] });
  });
  await page.goto(base);
  await page.waitForSelector('section[aria-label=Home]');
  await page.getByRole('button', { name: 'Arrange' }).click();
  await page.getByRole('group', { name: 'Layout files and sharing' }).waitFor();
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
  await page.getByRole('group', { name: 'What this adds' }).waitFor();
  check(await page.getByText('This adds 2 pages with 3 tiles after your own.').count() === 1, `${label}: the preview does not say what it adds`);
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
  // A personal template: kept by name, previewed on use, deleted.
  await page.getByLabel('Template name').fill('Weekday');
  await page.getByRole('button', { name: 'Keep all pages as a template' }).click();
  await page.getByRole('button', { name: 'Use Weekday' }).waitFor();
  check(!JSON.stringify(state.templates[0].pkg).includes('private-list-id'), `${label}: a template kept a private target`);
  await page.getByRole('button', { name: 'Use Weekday' }).click();
  await page.getByRole('group', { name: 'What this adds' }).waitFor();
  await page.getByRole('button', { name: 'Cancel' }).click();
  await page.getByRole('button', { name: 'Delete Weekday' }).click();
  await page.getByRole('button', { name: 'Use Weekday' }).waitFor({ state: 'detached' });
  // Sending to someone: they are chosen, the layout is named, and it is offered for them to answer.
  await page.getByLabel('Send to').selectOption('m2');
  await page.getByLabel('Layout name').fill('Robin week');
  await page.getByRole('button', { name: 'Send', exact: true }).click();
  await page.getByRole('button', { name: 'Take back Robin week' }).waitFor();
  check(state.sentTo?.to === 'm2' && !JSON.stringify(state.sentTo.package).includes('private-list-id'), `${label}: the offer went wrong: ${JSON.stringify(state.sentTo)?.slice(0, 120)}`);
  // An offer sent to me: preview, add, and the answer is recorded.
  await page.getByRole('button', { name: 'Preview School week' }).click();
  await page.getByRole('group', { name: 'What this adds' }).waitFor();
  const before = state.puts.length;
  await page.getByRole('button', { name: 'Add these pages' }).click();
  await page.waitForTimeout(900);
  check(state.answers.includes('accept'), `${label}: accepting was not recorded`);
  check(state.puts.length > before, `${label}: the pages from an offer were not saved`);
  check(await page.getByRole('button', { name: 'Preview School week' }).count() === 0, `${label}: an answered offer is still waiting`);
  if (shots) await page.screenshot({ path: path.join(shots, `${label}-sharing.png`), fullPage: true });
  await ctx.close();
}
await browser.close();
server.close();
if (failures.length) { console.error(failures.join('\n')); process.exit(1); }
console.log('layout file checks passed');
