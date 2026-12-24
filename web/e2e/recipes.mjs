// Browser checks for Recipes: a recipe is saved, opened and previewed at other servings, and
// the preview never changes the saved servings. The API is mocked in memory.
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
const page = await (await browser.newContext({ viewport: { width: 390, height: 1600 } })).newPage();
const recipes = [];
const timerCalls = [];
const lines = [];
page.on('console', (m) => lines.push(m.text()));
await page.addInitScript(() => localStorage.setItem('famlogic.session', JSON.stringify({ token: 't', deviceId: 'd', accountId: 'a' })));
await page.route('**/v1/**', (route) => {
  const req = route.request();
  const u = new URL(req.url());
  const json = (b, status = 200) => route.fulfill({ status, contentType: 'application/json', body: JSON.stringify(b) });
  if (u.pathname === '/v1/me') return json({ accountId: 'a', username: 'robin', deviceId: 'd' });
  if (u.pathname === '/v1/groups/g1/members/m1/permissions') return json({ summary: [], entries: ['maintenance', 'recipes', 'meals', 'pantry', 'tools', 'profiles'].map((area) => ({ area, action: 'view', allowed: true, source: 'preset' })) });
  if (u.pathname === '/v1/groups/g1/timers' && req.method() === 'POST') { timerCalls.push(`CREATE ${req.postDataJSON().durationSecs}`); return json({ id: 'tm1' }, 201); }
  if (u.pathname === '/v1/groups/g1/timers/tm1/actions/start') { timerCalls.push('START'); return json({ id: 'tm1' }); }
  if (u.pathname === '/v1/groups') return json({ groups: [{ groupId: 'g1', groupName: 'Cedar', membershipId: 'm1', displayName: 'Robin', isGroupAdmin: false, archived: false, suspended: false, deletionState: '' }] });
  if (u.pathname === '/v1/unread') return json({ counts: {} });
  if (u.pathname.endsWith('/open')) return route.fulfill({ status: 204 });
  if (u.pathname.endsWith('/changes')) return json({ changes: [], next: 0 });
  if (u.pathname === '/v1/groups/g1/recipes' && req.method() === 'GET') return json({ recipes });
  if (u.pathname === '/v1/groups/g1/recipes' && req.method() === 'POST') {
    const b = req.postDataJSON();
    recipes.push({ id: 'rc1', ownerId: 'm1', audience: b.shared ? 'group' : 'private', rev: 1, latestRev: 1, canEdit: true, title: b.title, servings: b.servings, ingredients: b.ingredients, steps: b.steps });
    return json(recipes[0], 201);
  }
  if (u.pathname === '/v1/groups/g1/recipes/rc1/scaled') {
    const n = Number(u.searchParams.get('servings'));
    return json({ servings: n, ingredients: recipes[0].ingredients.map((g) => (g.quantity && !g.toTaste ? { ...g, quantity: (g.quantity * n) / recipes[0].servings } : g)) });
  }
  return route.fulfill({ status: 404, contentType: 'application/json', body: '{"error":"no"}' });
});
await page.goto(base + '#/groups/recipes');
await page.waitForSelector('text=No recipes yet');
await page.click('button:has-text("New recipe")');
await page.fill('dialog input[maxlength="120"]', 'Pasta');
await page.fill('dialog input[type="number"]', '2');
await page.fill('dialog fieldset input[maxlength="160"]', 'Pasta');
await page.fill('dialog fieldset input[inputmode="decimal"]', '200');
await page.fill('dialog fieldset input[maxlength="24"]', 'g');
await page.fill('dialog textarea', 'Boil the water.\nCook the pasta for 10 minutes.');
await page.click('dialog button:has-text("Save recipe")');
await page.waitForSelector('.recipes .card >> text=Pasta');
await page.click('button[aria-label="Open Pasta"]');
await page.waitForSelector('text=200 g Pasta');
await page.fill('.recipes .body input[type="number"]', '6');
await page.dispatchEvent('.recipes .body input[type="number"]', 'change');
await page.waitForSelector('text=600 g Pasta');
check(await page.isVisible('text=The saved recipe still serves 2'), 'the preview says the saved recipe is unchanged');
// the printable page shows the scaled recipe and nothing of the screen around it
check(await page.isVisible('button:has-text("Print Pasta")'), 'a recipe can be printed');
const sheet = await page.$eval('[data-testid=recipe-sheet]', (el) => el.textContent ?? '');
check(sheet.includes('Pasta') && sheet.includes('Serves 6') && sheet.includes('600 g Pasta') && sheet.includes('Boil the water.'), `the paper page has the recipe: ${sheet}`);
check(!sheet.includes('Cook Pasta') && !sheet.includes('Print') && !sheet.includes('Retire') && !sheet.includes('Private') && !sheet.includes('Shown to the group'), 'the paper page has no buttons or sharing words');
await page.emulateMedia({ media: 'print' });
check(await page.isVisible('[data-testid=recipe-sheet]'), 'the paper page shows when printing');
check(!(await page.isVisible('.recipes .head')), 'the screen around it is hidden when printing');
await page.emulateMedia({ media: 'screen' });
check(!(await page.isVisible('[data-testid=recipe-sheet]')), 'the paper page is hidden on screen');
await page.click('button:has-text("Cook Pasta")');
await page.waitForSelector('dialog[open] >> text=Step 1 of 2');
check(await page.isVisible('dialog[open] >> text=Boil the water.'), 'the first step is shown');
await page.click('dialog[open] button:has-text("Next step")');
await page.waitForSelector('dialog[open] >> text=Step 2 of 2');
await page.click('dialog[open] button:has-text("Start a 10 minutes timer")');
await page.waitForSelector('dialog[open] [role=status] >> text=Started 10 minutes');
check(timerCalls.join(',') === 'CREATE 600,START', 'the timer was made and started: ' + timerCalls.join(','));
await page.click('dialog[open] .check input >> nth=0');
check(await page.isVisible('dialog[open] summary >> text=1 of 1 ready'), 'ticking an ingredient counts it');
await page.keyboard.press('Escape');
await page.click('button:has-text("Cook Pasta")');
await page.waitForSelector('dialog[open] >> text=Step 2 of 2');
check(await page.isVisible('dialog[open] summary >> text=1 of 1 ready'), 'where you were is kept');
await browser.close();
server.close();
if (failures.length) { console.error(failures.join('\n') + '\n' + lines.join('\n')); process.exit(1); }
console.log('recipes browser checks passed');
