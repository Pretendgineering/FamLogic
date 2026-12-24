// Browser checks for arranging Home: mouse, touch (a short hold starts a drag, a
// quick swipe scrolls), keyboard (Alt plus arrows), remove, undo, compact, and
// that what is saved passes the same rules the server enforces. The API is
// mocked in memory, so no server is needed.
import { createServer } from 'node:http';
import { readFileSync, existsSync } from 'node:fs';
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

const failures = [];
const check = (ok, msg) => { if (!ok) failures.push(msg); };
const launch = process.env.A11Y_CHROME ? { executablePath: process.env.A11Y_CHROME } : { channel: 'chrome' };
const browser = await chromium.launch({ ...launch, args: ['--no-sandbox'] });

// The same grid rules the server enforces, to check what the page saves.
function problem(l) {
  for (const i of l.items) {
    if (i.col < 0 || i.col + i.w > l.columns || i.row < 0) return `${i.id} is outside the grid`;
    if (Math.floor(i.row / l.pageRows) !== Math.floor((i.row + i.h - 1) / l.pageRows)) return `${i.id} crosses a page`;
  }
  for (let a = 0; a < l.items.length; a++) for (let b = a + 1; b < l.items.length; b++) {
    const x = l.items[a], y = l.items[b];
    if (x.col < y.col + y.w && y.col < x.col + x.w && x.row < y.row + y.h && y.row < x.row + x.h) return `${x.id} overlaps ${y.id}`;
  }
  return null;
}

async function start(hasTouch = false, seeded = true) {
  const ctx = await browser.newContext({ viewport: { width: 390, height: 1800 }, hasTouch, isMobile: hasTouch });
  const page = await ctx.newPage();
  const state = { layout: null, version: 0, puts: [], memberPuts: [], managed: false };
  if (seeded) { state.layout = { columns: 4, pageRows: 6, items: [{ id: 'clock-1', tile: 'clock', w: 2, h: 1, col: 0, row: 0 }, { id: 'group-1', tile: 'group.summary', w: 2, h: 1, col: 2, row: 0 }] }; state.version = 1; }
  await page.addInitScript(() => localStorage.setItem('famlogic.session', JSON.stringify({ token: 't', deviceId: 'd', accountId: 'a' })));
  await page.route('**/v1/**', (route) => {
    const u = new URL(route.request().url());
    const json = (b, status = 200) => route.fulfill({ status, contentType: 'application/json', body: JSON.stringify(b) });
    if (u.pathname === '/v1/me') return json({ accountId: 'a', username: 'robin', deviceId: 'd' });
    if (u.pathname === '/v1/groups') return json({ groups: [{ groupId: 'g1', groupName: 'Cedar', membershipId: 'm1', displayName: 'Robin', isGroupAdmin: true, archived: false, suspended: false, deletionState: '' }] });
    if (u.pathname === '/v1/unread') return json({ counts: {} });
    if (u.pathname.endsWith('/open')) return route.fulfill({ status: 204 });
    if (u.pathname.endsWith('/changes')) return json({ changes: [], next: 0 });
    if (u.pathname === '/v1/groups/g1/home/starters') return json({ suggested: 'family-overview', templates: [
      { id: 'family-overview', label: 'Family overview', tiles: [{ tile: 'group.summary', size: '2x1' }, { tile: 'clock', size: '2x1' }] },
      { id: 'minimal', label: 'Minimal', tiles: [{ tile: 'clock', size: '2x1' }] },
      { id: 'blank', label: 'Blank', tiles: [] }] });
    if (u.pathname === '/v1/groups/g1/members') return json({ members: [{ membershipId: 'm1', displayName: 'Robin', isGroupAdmin: true, suspended: false }, { membershipId: 'm2', displayName: 'Casey', isGroupAdmin: false, suspended: false }] });
    if (u.pathname === '/v1/groups/g1/members/m2/home') {
      if (route.request().method() === 'PUT') {
        const body = route.request().postDataJSON();
        state.memberPuts.push({ surface: u.searchParams.get('surface'), mode: u.searchParams.get('mode'), body });
        return json({ version: 1, columns: body.columns, pageRows: body.pageRows, items: body.items, managed: body.locked });
      }
      return json({ error: 'no saved layout' }, 404);
    }
    if (u.pathname === '/v1/groups/g1/home') {
      if (route.request().method() === 'PUT') {
        const body = route.request().postDataJSON();
        state.puts.push(body);
        if (body.baseVersion !== state.version) return json({ error: 'changed' }, 409);
        state.version += 1;
        state.layout = body;
        return json({ version: state.version, columns: body.columns, pageRows: body.pageRows, items: body.items, managed: false });
      }
      if (!state.layout) return json({ error: 'no saved layout' }, 404);
      return json({ version: state.version, columns: state.layout.columns, pageRows: state.layout.pageRows, items: state.layout.items, managed: state.managed });
    }
    return route.abort();
  });
  await page.goto(base);
  await page.waitForSelector('section[aria-label=Home]');
  return { ctx, page, state };
}
const rect = async (page, text) => page.locator('.tile', { hasText: text }).first().boundingBox();
const settle = (page) => page.waitForTimeout(700);
const placed = (state, tile) => state.layout?.items.find((i) => i.tile === tile);

// --- mouse -----------------------------------------------------------------
{
  const { ctx, page, state } = await start();
  await page.click('text=Arrange');
  const r = await rect(page, 'Clock');
  const cell = r.height;
  const gy = r.y + 20; // the label; the Remove button below it is not a drag handle
  await page.mouse.move(r.x + r.width / 2, gy);
  await page.mouse.down();
  await page.mouse.move(r.x + r.width / 2, gy + cell * 0.6, { steps: 4 });
  await page.mouse.move(r.x + r.width / 2, gy + cell * 2, { steps: 6 });
  await page.mouse.up();
  await settle(page);
  check(state.puts.length === 1, `mouse drag saved ${state.puts.length} times, expected once`);
  check(placed(state, 'clock')?.row === 2, `mouse drag put the clock on row ${placed(state, 'clock')?.row}, expected 2`);
  check(!problem(state.layout), `mouse drag saved an invalid layout: ${problem(state.layout)}`);
  // Undo and Compact
  await page.click('button:has-text("Undo")');
  await settle(page);
  check(placed(state, 'clock')?.row === 0, 'undo did not put the clock back');
  await ctx.close();
}

// --- keyboard ---------------------------------------------------------------
{
  const { ctx, page, state } = await start();
  await page.click('text=Arrange');
  await page.locator('.tile', { hasText: 'Clock' }).first().focus();
  await page.keyboard.press('Alt+ArrowDown');
  await page.keyboard.press('Alt+ArrowDown');
  await settle(page);
  check(placed(state, 'clock')?.row === 2, `Alt+Down twice left the clock on row ${placed(state, 'clock')?.row}`);
  const said = await page.locator('p[aria-live=polite]').last().textContent();
  check(/moved to column 1, row 3/.test(said ?? ''), `screen reader text was "${said}"`);
  const focused = await page.evaluate(() => document.activeElement?.getAttribute('aria-label')?.startsWith('Clock'));
  check(focused, 'focus left the tile after a keyboard move');
  // Plain arrows must not move anything.
  const before = JSON.stringify(state.layout);
  await page.keyboard.press('ArrowRight');
  await settle(page);
  check(JSON.stringify(state.layout) === before, 'a plain arrow key moved a tile');
  // Compact brings it back up
  await page.click('button:has-text("Compact")');
  await settle(page);
  check(placed(state, 'clock')?.row === 0, 'compact did not pack the clock upward');
  // Remove
  await page.getByRole('button', { name: 'Remove Clock' }).click();
  await settle(page);
  check(!placed(state, 'clock'), 'remove left the clock in the layout');
  await ctx.close();
}

// --- touch: hold then drag moves; a quick swipe does not --------------------
{
  const { ctx, page, state } = await start(true);
  await page.click('text=Arrange');
  const cdp = await ctx.newCDPSession(page);
  const touch = (type, x, y) => cdp.send('Input.dispatchTouchEvent', { type, touchPoints: type === 'touchEnd' ? [] : [{ x, y, id: 1 }] });
  const r = await rect(page, 'Clock');
  const cx = r.x + r.width / 2, cy = r.y + 20;
  // quick swipe: moves right away, so it is a scroll
  await touch('touchStart', cx, cy);
  for (let i = 1; i <= 5; i++) await touch('touchMove', cx, cy + i * 40);
  await touch('touchEnd');
  await settle(page);
  check(state.puts.length === 0, 'a quick swipe moved a tile');
  // hold, then drag
  await touch('touchStart', cx, cy);
  await page.waitForTimeout(500);
  for (let i = 1; i <= 8; i++) await touch('touchMove', cx, cy + i * (r.height * 2 / 8));
  await touch('touchEnd');
  await settle(page);
  check(placed(state, 'clock')?.row === 2, `touch hold-drag put the clock on row ${placed(state, 'clock')?.row}, expected 2`);
  check(!problem(state.layout), `touch drag saved an invalid layout: ${problem(state.layout)}`);
  await ctx.close();
}

// --- starter picker, Blank kept empty, managed Home -----------------------------
{
  const { ctx, page, state } = await start(false, false);
  // The Home section is drawn before the starters arrive, so wait for the picker instead of counting at once.
  await page.waitForSelector('text=Start from', { timeout: 10000 }).catch(() => {});
  check(await page.locator('text=Start from').count() === 1, 'first run did not offer a starter');
  check(await page.locator('.starter select').inputValue() === 'family-overview', 'the suggested starter was not preselected');
  check(await page.locator('button:has-text("Arrange")').count() === 0, 'Arrange was offered while choosing a starter');
  await page.locator('.starter select').selectOption('blank');
  check(await page.locator('.tile').count() === 0, 'the Blank preview still showed tiles');
  check(state.puts.length === 0, 'previewing a starter saved something');
  await page.click('button:has-text("Use this layout")');
  await settle(page);
  check(state.puts.length === 1 && state.layout?.items.length === 0, 'Blank was not saved as an empty layout');
  // Reload: an intentionally empty Home is kept, not replaced by the default or the picker.
  await page.reload();
  await page.waitForSelector('section[aria-label=Home]');
  await page.waitForSelector('text=empty on purpose');
  check(await page.locator('text=Start from').count() === 0, 'the picker came back after Blank was saved');
  await ctx.close();
}
{
  const { ctx, page, state } = await start();
  state.layout = { columns: 4, pageRows: 6, items: [{ id: 'clock-1', tile: 'clock', w: 2, h: 1, col: 0, row: 0 }] };
  state.version = 3;
  state.managed = true;
  await page.reload();
  await page.waitForSelector('text=Managed by a group admin');
  check(await page.locator('button:has-text("Arrange")').count() === 0, 'a managed Home offered Arrange');
  check(await page.locator('text=Start from').count() === 0, 'a managed Home offered a starter');
  await ctx.close();
}

// --- Group Admin simulator -----------------------------------------------------
{
  const { ctx, page, state } = await start();
  await page.click('button:has-text("Manage member Homes")');
  await page.waitForSelector('section[aria-label="Manage a member\'s Home"] .frame');
  await page.locator('section[aria-label="Manage a member\'s Home"] select').first().selectOption('m2');
  await page.locator('section[aria-label="Manage a member\'s Home"] select').nth(1).selectOption('tablet');
  await page.waitForSelector('.frame[data-surface=tablet]');
  check(await page.locator('text=has not arranged this Home yet').count() === 1, 'the simulator did not say the member had no saved Home');
  // The drawn grid lines are the saved coordinates.
  const drawn = await page.$$eval('.sim .tile', (els) => els.map((e) => ({ col: +e.dataset.col, w: +e.dataset.w, line: e.style.gridColumn })));
  check(drawn.length > 0 && drawn.every((d) => d.line === `${d.col + 1} / span ${d.w}`), 'the simulator drew tiles away from their saved columns');
  await page.click('.sim button:has-text("Add tile")');
  await page.check('.sim .lock input');
  await page.click('button:has-text("Save this Home")');
  await settle(page);
  const put = state.memberPuts[0];
  check(state.memberPuts.length === 1 && put.surface === 'tablet' && put.mode === 'standard', 'the simulator saved for the wrong screen');
  check(put.body.columns === 4 && put.body.locked === true, 'the simulator did not save four tablet columns with the lock');
  check(await page.locator('text=Saved and locked').count() === 1, 'the simulator did not confirm the lock');
  check(state.puts.length === 0, 'managing a member changed the admin own Home');
  await ctx.close();
}

// --- a stale save reloads instead of overwriting ----------------------------
{
  const { ctx, page, state } = await start();
  state.version = 5; // someone else saved meanwhile
  await page.click('text=Arrange');
  await page.locator('.tile', { hasText: 'Clock' }).first().focus();
  await page.keyboard.press('Alt+ArrowDown');
  await settle(page);
  check(await page.locator('text=changed somewhere else').count() > 0, 'a conflict did not tell the person');
  await ctx.close();
}

await browser.close();
server.close();
if (failures.length) {
  console.error(`${failures.length} Home problems:\n` + failures.join('\n'));
  process.exit(1);
}
console.log('Home arranging checks passed: mouse, touch hold and swipe, keyboard, undo, compact, remove, conflict');
