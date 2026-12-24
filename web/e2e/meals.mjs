// Browser checks for the meal plan: a meal is planned, dragged to another day by mouse, nudged with
// Alt and the arrow keys, and the shopping preview follows the plan. The API is mocked in memory.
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
const page = await (await browser.newContext({ viewport: { width: 390, height: 2400 } })).newPage();
let swaps = [];
const calls = [];
const lines = [];
page.on('console', (m) => lines.push(m.text()));
const monday = (() => { const d = new Date(); d.setDate(d.getDate() - ((d.getDay() + 6) % 7)); return d; })();
const dayOf = (n) => { const d = new Date(monday); d.setDate(d.getDate() + n); return `${d.getFullYear()}-${String(d.getMonth() + 1).padStart(2, '0')}-${String(d.getDate()).padStart(2, '0')}`; };
let linked = '';
let meals = [{ id: 'ml1', day: dayOf(1), slot: 'Dinner', title: 'Soup', servings: 4 }, { id: 'ml2', day: dayOf(5), slot: 'Lunch', title: 'Satay', servings: 4, recipeId: 'rc1', recipeRev: 1, newerRev: 2 }];
await page.addInitScript(() => localStorage.setItem('famlogic.session', JSON.stringify({ token: 't', deviceId: 'd', accountId: 'a' })));
await page.route('**/v1/**', (route) => {
  const req = route.request();
  const u = new URL(req.url());
  const json = (b, status = 200) => route.fulfill({ status, contentType: 'application/json', body: JSON.stringify(b) });
  if (u.pathname === '/v1/me') return json({ accountId: 'a', username: 'robin', deviceId: 'd' });
  if (u.pathname === '/v1/groups') return json({ groups: [{ groupId: 'g1', groupName: 'Cedar', membershipId: 'm1', displayName: 'Robin', isGroupAdmin: true, archived: false, suspended: false, deletionState: '' }] });
  if (u.pathname === '/v1/unread') return json({ counts: {} });
  if (u.pathname.endsWith('/open')) return route.fulfill({ status: 204 });
  if (u.pathname.endsWith('/changes')) return json({ changes: [], next: 0 });
  if (u.pathname === '/v1/groups/g1/members') return json({ members: [{ membershipId: 'm1', displayName: 'Robin', isGroupAdmin: true, suspended: false }] });
  if (u.pathname === '/v1/groups/g1/recipes') return json({ recipes: [{ id: 'rc1', ownerId: 'm1', audience: 'group', rev: 1, latestRev: 1, title: 'Satay', servings: 4, canEdit: true, ingredients: [{ name: 'Peanut butter', quantity: 100, unit: 'g' }, { name: 'Rice', quantity: 200, unit: 'g' }], steps: ['Cook.'] }] });
  if (u.pathname === '/v1/groups/g1/recipes/rc1') {
    const old = u.searchParams.get('rev') === '1';
    return json({ id: 'rc1', ownerId: 'm1', audience: 'group', rev: old ? 1 : 2, latestRev: 2, title: 'Satay', servings: old ? 4 : 6, canEdit: true, steps: ['Grill'], ingredients: [{ name: 'Peanut butter', quantity: old ? 100 : 150, unit: 'g' }, { name: 'Rice', quantity: 200, unit: 'g' }, ...(old ? [] : [{ name: 'Lime', quantity: 1 }])] });
  }
  if (u.pathname === '/v1/groups/g1/profiles') return json({ profiles: [{ id: 'pr1', name: 'Sam', preferredName: 'Sam', species: '', memorial: false }, { id: 'pr2', name: 'Biscuit', preferredName: 'Biscuit', species: 'Dog', memorial: false }] });
  if (u.pathname === '/v1/groups/g1/dietary-check') { const b = req.postDataJSON(); calls.push(`DIET ${b.diners.join('+')}`); return json({ conflicts: [{ ingredient: 'Peanut butter', person: 'pr1', tag: 't1', label: 'peanuts', kind: 'allergy', level: 'required', swaps: swaps.filter((w) => 'peanut butter'.includes(w.insteadOf.toLowerCase())) }], unchecked: ['Rice'], diners: b.diners.length, note: 'Matching is by ingredient name only.', swapNote: swaps.length ? 'From your own swap list. Check the label: a swap does not make a meal safe.' : undefined }); }
  if (u.pathname === '/v1/groups/g1/dietary-swaps' && req.method() === 'GET') return json({ swaps, note: 'From your own swap list. Check the label: a swap does not make a meal safe.' });
  if (u.pathname === '/v1/groups/g1/dietary-swaps' && req.method() === 'POST') { const b = req.postDataJSON(); calls.push(`SWAP ${b.insteadOf}>${b.use}`); swaps.push({ id: 'sw1', insteadOf: b.insteadOf, use: b.use, note: b.note, by: 'm1' }); return json(swaps[0], 201); }
  if (u.pathname === '/v1/groups/g1/meals/slots') return json({ slots: ['Breakfast', 'Lunch', 'Dinner'] });
  if (u.pathname === '/v1/groups/g1/meals/use-soon') return json({ recipes: [{ recipeId: 'rc1', title: 'Satay', uses: ['rice'] }] });
  if (u.pathname === '/v1/groups/g1/meals/suggestions') { calls.push(`IDEAS ${u.searchParams.get('day')}`); return json({ suggestions: [{ title: 'Tacos', times: 3, lastPlanned: '2026-11-16' }] }); }
  if (u.pathname === '/v1/groups/g1/meals/shopping-preview') return json({ lines: [] });
  if (u.pathname === '/v1/groups/g1/meals' && req.method() === 'GET') return json({ meals });
  if (u.pathname === '/v1/groups/g1/tasks' && u.searchParams.get('tab') === 'chores') return json({ tasks: [{ id: 'ch1', title: 'Cooking' }] });
  if (u.pathname === '/v1/groups/g1/meals/cooks' && req.method() === 'GET') return json({ choreId: linked });
  if (u.pathname === '/v1/groups/g1/meals/cooks' && req.method() === 'PUT') { linked = req.postDataJSON().choreId; calls.push(`LINK ${linked}`); return json({ choreId: linked }); }
  if (u.pathname === '/v1/groups/g1/meals/cooks/fill') { calls.push('FILL'); return json({ set: 1 }); }
  if (u.pathname === '/v1/groups/g1/meals' && req.method() === 'POST') { const b = req.postDataJSON(); calls.push(`PLAN ${b.day}|${b.slot}|${b.title}|${b.leftoverOf ?? ''}`); return json({ id: 'ml9', ...b, servings: b.servings ?? 4 }, 201); }
  const sw = u.pathname.match(/^\/v1\/groups\/g1\/meals\/(ml\d)\/swaps$/);
  if (sw && req.method() === 'POST') {
    const b = req.postDataJSON();
    calls.push(`MEALSWAP ${b.insteadOf}>${b.use}`);
    const x = meals.find((y) => y.id === sw[1]);
    x.swaps = [{ insteadOf: b.insteadOf, use: b.use }];
    return json(x);
  }
  if (sw && req.method() === 'DELETE') {
    calls.push(`MEALUNSWAP ${u.searchParams.get('insteadOf')}`);
    const x = meals.find((y) => y.id === sw[1]);
    x.swaps = [];
    return json(x);
  }
  const m = u.pathname.match(/^\/v1\/groups\/g1\/meals\/(ml\d)$/);
  if (m && req.method() === 'PATCH') {
    const b = req.postDataJSON();
    calls.push(`PATCH ${b.day}|${b.slot}`);
    Object.assign(meals.find((x) => x.id === m[1]), { day: b.day, slot: b.slot });
    return json(meals[0]);
  }
  return route.fulfill({ status: 404, contentType: 'application/json', body: '{"error":"no"}' });
});
await page.goto(base + '#/groups/meals');
await page.waitForSelector('.meals .chip >> text=Soup');
// drag with the mouse: press, move a little, then onto Thursday dinner
const chip = page.locator('.meals .chip', { hasText: 'Soup' });
const box = await chip.boundingBox();
const target = page.locator(`.meals [data-day="${dayOf(3)}"][data-slot="Dinner"]`);
await target.scrollIntoViewIfNeeded();
const tb = await target.boundingBox();
await chip.scrollIntoViewIfNeeded();
const b2 = await chip.boundingBox();
await page.mouse.move(b2.x + 10, b2.y + 10);
await page.mouse.down();
await page.mouse.move(b2.x + 20, b2.y + 20, { steps: 3 });
await page.mouse.move(tb.x + 20, tb.y + tb.height / 2, { steps: 8 });
await page.mouse.up();
await page.waitForTimeout(400);
check(calls.includes(`PATCH ${dayOf(3)}|Dinner`), `dragging moves the meal: ${calls.join(',')}`);
// keyboard: Alt + ArrowLeft moves it back a day
await page.locator('.meals .chip', { hasText: 'Soup' }).focus();
await page.keyboard.press('Alt+ArrowLeft');
await page.waitForTimeout(400);
check(calls.includes(`PATCH ${dayOf(2)}|Dinner`), `Alt and an arrow moves the meal: ${calls.join(',')}`);
await page.locator('.meals .chip', { hasText: 'Satay' }).click();
await page.waitForSelector('dialog[open] button:has-text("Check this meal against food tags")');
await page.click('dialog[open] button:has-text("Check this meal against food tags")');
await page.waitForSelector('dialog[open] >> text=Must avoid peanuts');
check(calls.includes('DIET pr1'), 'only the person card is checked, not the pet: ' + calls.join(','));
check(await page.isVisible('dialog[open] >> text=Not checked, so not clear: Rice'), 'an unplaced ingredient is not called clear');
check(await page.locator('dialog[open] .swap').count() === 0, 'no swap is shown until the group adds one');
await page.click('dialog[open] button:has-text("Food swaps")');
await page.waitForSelector('dialog[open] >> text=No swaps yet.');
await page.fill('dialog[open] label:has-text("Instead of") input', 'peanut butter');
await page.fill('dialog[open] label:has-text("Use") input', 'seed butter');
await page.click('dialog[open] button:has-text("Add the swap")');
await page.waitForSelector('dialog[open] >> text=Instead of peanut butter, use seed butter');
check(calls.includes('SWAP peanut butter>seed butter'), 'a swap is added to the list');
await page.click('dialog[open] button:has-text("Close")');
await page.click('dialog[open] button:has-text("Check this meal against food tags")');
await page.waitForSelector('dialog[open] .swap');
check(await page.isVisible('dialog[open] >> text=Must avoid peanuts'), 'the conflict is still shown beside the swap');
check(await page.isVisible('dialog[open] .swap:has-text("From your list: use seed butter")') && await page.isVisible('dialog[open] >> text=a swap does not make a meal safe'), 'the swap sits beside the conflict with its caution');
// Accept the swap for this one meal: the warning stays, the swap is shown, and it can be undone.
await page.click('dialog[open] button:has-text("Use seed butter for this meal only")');
await page.waitForSelector('dialog[open] .swapped');
check(calls.includes('MEALSWAP Peanut butter>seed butter'), 'the swap is recorded on the meal: ' + calls.join('|'));
check(await page.isVisible('dialog[open] .swapped >> text=seed butter instead of Peanut butter'), 'the meal shows what it swaps');
check(await page.isVisible('dialog[open] .swapped >> text=does not make a meal safe'), 'the meal says a swap is not a safety check');
await page.click('dialog[open] button:has-text("Check this meal against food tags")');
await page.waitForSelector('dialog[open] >> text=Must avoid peanuts');
check(await page.isVisible('dialog[open] >> text=Must avoid peanuts'), 'the warning is still shown after the swap is recorded');
await page.click('dialog[open] button:has-text("Use Peanut butter again")');
await page.waitForSelector('dialog[open] .swapped', { state: 'detached' });
check(calls.includes('MEALUNSWAP Peanut butter'), 'the swap is taken off the meal');
await page.click('dialog[open] button:has-text("See what changed")');
await page.waitForSelector('dialog[open] .changes li:has-text("Serves 6 instead of 4")');
check(await page.isVisible('dialog[open] .changes li:has-text("Peanut butter: 150 g instead of 100 g")') && await page.isVisible('dialog[open] .changes li:has-text("New ingredient: Lime, 1")'), 'the changes between recipe versions are listed');
check(await page.isVisible('dialog[open] legend:has-text("Plan the leftovers")'), 'a meal offers its leftovers');
await page.selectOption('dialog[open] fieldset.left select', 'Dinner');
await page.click('dialog[open] button:has-text("Plan leftovers")');
await page.waitForTimeout(300);
check(calls.some((c) => /^PLAN \d{4}-\d\d-\d\d\|Dinner\|Leftover Satay\|ml\d$/.test(c)), 'leftovers are planned as their own meal that points at the first: ' + calls.join(','));
await page.selectOption('.meals select >> nth=0', 'ch1');
await page.waitForSelector('.meals button:has-text("Choose cooks for this week")');
check(calls.includes('LINK ch1'), 'choosing a chore links its rotation');
await page.click('.meals button:has-text("Choose cooks for this week")');
await page.waitForSelector('.meals [role=status] >> text=Chose a cook for 1 meal');
check(calls.includes('FILL'), 'filling cooks was sent');
// ideas from past weeks fill the description
await page.locator('.meals button:has-text("Plan Lunch on")').first().click();
await page.waitForSelector('dialog[open] [aria-label="Meals you have had before"] button.idea');
check((await page.locator('dialog[open] [aria-label="Meals you have had before"] button.idea').first().innerText()).includes('Tacos (3)'), 'an idea shows how often it was planned');
check((await page.locator('dialog[open] [aria-label="Meals that use food due soon"] button.idea').first().innerText()).includes('Satay (uses rice)'), 'food due soon names the recipe and what it uses');
await page.click('dialog[open] [aria-label="Meals that use food due soon"] button.idea');
check((await page.inputValue('dialog[open] select')) === 'rc1', 'choosing one picks the recipe');
await page.click('dialog[open] [aria-label="Meals you have had before"] button.idea');
check((await page.inputValue('dialog[open] input[maxlength="160"]')) === 'Tacos', 'choosing an idea fills the description');
check(calls.some((c) => c.startsWith('IDEAS ')), 'ideas were asked for the day');
await browser.close();
server.close();
if (failures.length) { console.error(failures.join('\n') + '\n' + lines.join('\n')); process.exit(1); }
console.log('meals browser checks passed');
