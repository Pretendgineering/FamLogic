// Browser checks for the pantry: stock is listed, a purchase is confirmed, an item is used up,
// and the week's shopping goes to a checklist once. The API is mocked in memory.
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
const calls = [];
const lines = [];
page.on('console', (m) => lines.push(m.text()));
const monday = (() => { const d = new Date(); d.setDate(d.getDate() - ((d.getDay() + 6) % 7)); return d; })();
const dayOf = (n) => { const d = new Date(monday); d.setDate(d.getDate() + n); return `${d.getFullYear()}-${String(d.getMonth() + 1).padStart(2, '0')}-${String(d.getDate()).padStart(2, '0')}`; };
let lots = [{ id: 'pl1', itemId: 'pi1', name: 'Flour', unit: 'g', quantity: 200, bestBefore: '2026-12-01', due: '2026-12-01', dueKind: 'best_before', days: -20 }];
let stores = [];
let items = [{ id: 'pi1', name: 'Flour', unit: 'g', location: 'Cupboard', quantity: 500 }];
const sends = [];
let remindDays = 0;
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
  if (u.pathname === '/v1/groups/g1/recipes') return json({ recipes: [] });
  if (u.pathname === '/v1/groups/g1/meals/slots') return json({ slots: ['Breakfast', 'Lunch', 'Dinner'] });
  if (u.pathname === '/v1/groups/g1/meals') return json({ meals: [] });
  if (u.pathname === '/v1/groups/g1/meals/shopping-preview') return json({ lines: [{ name: 'Flour', quantity: 200, unit: 'g', meals: ['Bread'] }] });
  if (u.pathname === '/v1/groups/g1/tasks') return json({ tasks: [{ id: 'tk1', title: 'Weekly shop' }] });
  if (u.pathname === '/v1/groups/g1/meals/send-to-checklist') {
    sends.push(req.postDataJSON());
    return json({ added: sends.length === 1 ? 1 : 0, skipped: sends.length === 1 ? 0 : 1 });
  }
  if (u.pathname === '/v1/groups/g1/pantry' && req.method() === 'GET') return json({ items });
  if (u.pathname === '/v1/groups/g1/pantry/reminder') {
    if (req.method() === 'PUT') remindDays = req.postDataJSON().days;
    return json({ days: remindDays });
  }
  if (u.pathname === '/v1/groups/g1/pantry/lots') return json({ lots });
  if (u.pathname === '/v1/groups/g1/pantry/pi1/lots') {
    const b = req.postDataJSON();
    calls.push(`LOT ${b.quantity} ${b.useBy ?? ''} ${b.bestBefore ?? ''}`);
    const l = { id: 'pl2', itemId: 'pi1', name: 'Flour', unit: 'g', quantity: b.quantity, useBy: b.useBy, bestBefore: b.bestBefore, due: b.useBy ?? b.bestBefore, dueKind: b.useBy ? 'use_by' : 'best_before', days: 30 };
    lots.push(l);
    return json(l, 201);
  }
  const close = u.pathname.match(/^\/v1\/groups\/g1\/pantry\/lots\/([^/]+)\/close$/);
  if (close) {
    const b = req.postDataJSON();
    calls.push(`CLOSE ${close[1]} ${b.how}`);
    const i = lots.findIndex((x) => x.id === close[1]);
    const [l] = lots.splice(i, 1);
    items[0].quantity -= l.quantity;
    return json({ lot: l, item: items[0] });
  }
  if (u.pathname === '/v1/groups/g1/stores' && req.method() === 'GET') return json({ stores });
  if (u.pathname === '/v1/groups/g1/stores' && req.method() === 'POST') { const b = req.postDataJSON(); calls.push(`STORE ${b.name}`); stores.push({ id: 'st1', name: b.name, aisles: [], items: [] }); return json(stores[0], 201); }
  const sto = u.pathname.match(/^\/v1\/groups\/g1\/stores\/(st\d)(\/items)?$/);
  if (sto && req.method() === 'PUT') {
    const b = req.postDataJSON();
    const x = stores.find((y) => y.id === sto[1]);
    if (sto[2]) { calls.push(`ITEM ${b.name}>${b.aisle}`); x.items = b.aisle ? [...x.items.filter((k) => k.name !== b.name), { name: b.name, aisle: b.aisle }] : x.items.filter((k) => k.name !== b.name); }
    else { calls.push(`AISLES ${b.aisles.join('|')}`); x.aisles = b.aisles; }
    return json(x);
  }
  if (u.pathname === '/v1/groups/g1/meals/what-can-i-make') {
    return json({ recipes: [
      { recipeId: 'rc1', title: 'Pancakes', servings: 4, total: 2, missing: [], unsure: 0 },
      { recipeId: 'rc2', title: 'Bread', servings: 2, total: 2, missing: [{ name: 'Yeast', quantity: 7, unit: 'g', have: 0 }], unsure: 0 },
    ] });
  }
  if (u.pathname === '/v1/groups/g1/pantry/purchases') {
    const b = req.postDataJSON();
    calls.push(`BUY ${b.lines[0].name} ${b.lines[0].quantity}`);
    const i = items.find((x) => x.name === b.lines[0].name);
    if (i) i.quantity += b.lines[0].quantity; else items.push({ id: 'pi2', name: b.lines[0].name, unit: b.lines[0].unit, quantity: b.lines[0].quantity });
    return json({ items });
  }
  if (u.pathname === '/v1/groups/g1/pantry/pi1/adjustments' && req.method() === 'GET') return json({ adjustments: [] });
  if (u.pathname === '/v1/groups/g1/pantry/pi1/adjustments') {
    const b = req.postDataJSON();
    calls.push(`ADJ ${b.reason} ${b.delta}`);
    items[0].quantity += b.delta;
    return json(items[0]);
  }
  return route.fulfill({ status: 404, contentType: 'application/json', body: '{"error":"no"}' });
});
await page.goto(base + '#/groups/pantry');
await page.waitForSelector('.pantry .row >> text=Flour');
check((await page.locator('.pantry .row').first().textContent()).includes('500 g'), 'the stock list shows 500 g');
// The reminder is off until chosen, and the choice is saved.
check((await page.locator('.pantry .remind select').inputValue()) === '0', 'the reminder starts off');
await page.locator('.pantry .remind select').selectOption('3');
await page.waitForFunction(() => true);
check(remindDays === 3, 'the reminder is saved');
// Use soon: a batch past its date is listed with the date kind named, and nothing is taken off by itself.
await page.waitForSelector('.pantry h3:has-text("Use soon")');
const soonText = await page.locator('.pantry .row-card').first().textContent();
check(soonText.includes('Best before') && soonText.includes('days ago') && soonText.includes('check it yourself'), 'a past batch says so and asks to check it: ' + soonText);
check((await page.locator('.pantry .row').first().textContent()).includes('500 g'), 'a date passing took nothing off the stock');
await page.click('.pantry .row-card button:has-text("Thrown away")');
await page.waitForSelector('.pantry .row >> text=300 g');
check(calls.includes('CLOSE pl1 discarded'), 'closing a batch sends what happened to it');
check((await page.locator('.pantry h3:has-text("Use soon")').count()) === 0, 'the use-soon list empties');
await page.click('.pantry .row');
await page.fill('dialog[open] label:has-text("How much is in the batch") input', '100');
await page.fill('dialog[open] label:has-text("Use by") input', '2027-01-15');
await page.click('dialog[open] button:has-text("Add the batch")');
await page.waitForSelector('dialog[open] .row-card >> text=Use by');
check(calls.includes('LOT 100 2027-01-15 '), 'a batch with its use-by day was sent: ' + calls.join('|'));
await page.click('dialog[open] button:has-text("Close")').catch(() => {});
await page.keyboard.press('Escape');
// Stores and aisles: add a store, its aisles, move one with the keyboard, remember where an item is.
await page.click('.pantry button:has-text("Stores and aisles")');
await page.fill('dialog[open] label:has-text("New store") input', 'Corner Market');
await page.click('dialog[open] button:has-text("Add the store")');
await page.waitForSelector('dialog[open] h4:has-text("Aisles in walking order")');
for (const a of ['Dairy', 'Produce', 'Bakery']) {
  await page.fill('dialog[open] label:has-text("New aisle") input', a);
  await page.click('dialog[open] button:has-text("Add the aisle")');
  await page.waitForSelector(`dialog[open] [data-testid=aisles] li:has-text("${a}")`);
}
check(calls.includes('AISLES Dairy|Produce|Bakery'), 'aisles were saved in order: ' + calls.join('|'));
await page.locator('dialog[open] [data-testid=aisles] li', { hasText: 'Dairy' }).focus();
await page.keyboard.press('Alt+ArrowDown');
await page.waitForFunction(() => document.querySelector('dialog[open] [data-testid=aisles] li')?.textContent.includes('Produce'));
check(calls.includes('AISLES Produce|Dairy|Bakery'), 'Alt and an arrow moves an aisle: ' + calls.join('|'));
await page.fill('dialog[open] label:has-text("Item") input', 'milk');
await page.selectOption('dialog[open] label:has-text("Aisle") select', 'Dairy');
await page.click('dialog[open] button:has-text("Remember it")');
await page.waitForSelector('dialog[open] >> text=milk: Dairy');
check(calls.includes('ITEM milk>Dairy'), 'an item was remembered in an aisle');
await page.click('dialog[open] button:has-text("Close")');
await page.click('.pantry button:has-text("Record a purchase")');
await page.fill('dialog[open] label:has-text("What") input', 'Flour');
await page.fill('dialog[open] label:has-text("How much") input', '250');
await page.fill('dialog[open] label:has-text("Unit") input', 'g');
await page.click('dialog[open] button:has-text("Add to the pantry")');
await page.waitForSelector('.pantry .row >> text=550 g');
check(calls.includes('BUY Flour 250'), 'a confirmed purchase was sent');
await page.click('.pantry .row');
await page.fill('dialog[open] label:has-text("How much") input', '100');
await page.click('dialog[open] button:has-text("Save")');
await page.waitForSelector('.pantry .row >> text=450 g');
check(calls.includes('ADJ used -100'), 'using stock sends a negative change with its reason');
await page.click('.pantry button:has-text("What can I make")');
await page.waitForSelector('dialog[open] >> text=You have everything.');
check(await page.isVisible('dialog[open] >> text=Missing 1 of 2: 7 g Yeast.'), 'what is missing is named with its amount');
await page.click('dialog[open] button:has-text("Close")');
await page.goto(base + '#/groups/meals');
await page.waitForSelector('.meals .send select');
await page.selectOption('.meals .send select', 'tk1');
await page.click('.meals button:has-text("Send the week to the checklist")');
await page.waitForSelector('.meals [role=status] >> text=Added 1');
await page.click('.meals button:has-text("Send the week to the checklist")');
await page.waitForSelector('.meals [role=status] >> text=already');
check(sends.length === 2 && sends[0].onlyShort === true && sends[0].taskId === 'tk1', 'the handoff asks for what is short');
check(lines.every((l) => !/error/i.test(l)), 'no console errors: ' + lines.join('|'));
await browser.close();
server.close();
if (failures.length) { console.error('FAIL:\n' + failures.join('\n')); process.exit(1); }
console.log('pantry e2e ok');
