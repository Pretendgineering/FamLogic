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

async function start(hasTouch = false) {
  const ctx = await browser.newContext({ viewport: { width: 390, height: 1800 }, hasTouch, isMobile: hasTouch });
  const page = await ctx.newPage();
  const state = { layout: null, version: 0, puts: [] };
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
        if (body.baseVersion !== state.version) return json({ error: 'changed' }, 409);
        state.version += 1;
        state.layout = body;
        return json({ version: state.version, columns: body.columns, pageRows: body.pageRows, items: body.items });
      }
      if (!state.layout) return json({ error: 'no saved layout' }, 404);
      return json({ version: state.version, columns: state.layout.columns, pageRows: state.layout.pageRows, items: state.layout.items });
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
