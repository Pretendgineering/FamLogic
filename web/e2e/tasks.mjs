// Browser checks for the Tasks screen: four tabs in order, title-only quick add,
// completing, a blocked task that cannot be completed, ticking checklist items,
// the convert preview that changes nothing until confirmed, and delete. The API
// is mocked in memory, so no server is needed.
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

const kindOf = (t) => (t.repeat && t.items.length ? 'routine' : t.repeat ? 'chore' : t.items.length ? 'checklist' : 'single');
let n = 0;
const mk = (o) => ({ id: `t${++n}`, revision: 1, title: '', notes: '', priority: 'normal', status: 'open', start: '', due: '', assignees: [], items: [], prerequisites: [], owner: 'm1', private: true,
  audience: { kind: 'private' }, completedAt: '', completedBy: '', history: [], waiting: { blocked: false, blockers: [], hidden: 0 }, ...o });

let storesOn = false;
let linked = '';
async function start() {
  const ctx = await browser.newContext({ viewport: { width: 390, height: 1600 } });
  const page = await ctx.newPage();
  const db = [mk({ title: 'Buy paint' }), mk({ title: 'Paint the fence', prerequisites: ['t1'], waiting: { blocked: true, blockers: [{ id: 't1', title: 'Buy paint' }], hidden: 0 } })];
  const calls = [];
  const templates = [];
  await page.addInitScript(() => localStorage.setItem('famlogic.session', JSON.stringify({ token: 't', deviceId: 'd', accountId: 'a' })));
  await page.route('**/v1/**', (route) => {
    const req = route.request();
    const u = new URL(req.url());
    const json = (b, status = 200) => route.fulfill({ status, contentType: 'application/json', body: JSON.stringify(b) });
    const body = req.method() === 'GET' || req.method() === 'DELETE' ? {} : req.postDataJSON?.() ?? {};
    if (u.pathname === '/v1/me') return json({ accountId: 'a', username: 'robin', deviceId: 'd' });
    if (u.pathname === '/v1/groups') return json({ groups: [{ groupId: 'g1', groupName: 'Cedar', membershipId: 'm1', displayName: 'Robin', isGroupAdmin: true, archived: false, suspended: false, deletionState: '' }] });
    if (u.pathname === '/v1/unread') return json({ counts: {} });
    if (u.pathname.endsWith('/open')) return route.fulfill({ status: 204 });
    if (u.pathname.endsWith('/changes')) return json({ changes: [], next: 0 });
    if (u.pathname === '/v1/groups/g1/home') return json({ version: 1, columns: 4, pageRows: 6, managed: false, items: [{ id: 'tm', tile: 'tasks.mine', w: 2, h: 2, col: 0, row: 0 }] });
    if (u.pathname === '/v1/groups/g1/home/starters') return route.abort();
    if (u.pathname === '/v1/groups/g1/stores') return storesOn ? json({ stores: [{ id: 's1', name: 'Corner Market', aisles: ['Dairy', 'Produce'], items: [] }] }) : json({ error: 'no' }, 404);
    const aisle = u.pathname.match(/^\/v1\/groups\/g1\/tasks\/([^/]+)\/(aisles|store)$/);
    if (aisle) {
      const t = db.find((x) => x.id === aisle[1]);
      if (aisle[2] === 'store') { calls.push(`STORE ${body.storeId}`); linked = body.storeId; }
      const on = linked === 's1';
      return json({ storeId: on ? 's1' : '', store: on ? 'Corner Market' : '', groups: on ? [{ aisle: 'Dairy', itemIds: t.items.slice(0, 1).map((i) => i.id) }] : [] });
    }
    if (u.pathname === '/v1/groups/g1/members') return json({ members: [{ membershipId: 'm1', displayName: 'Robin', isGroupAdmin: true, suspended: false }, { membershipId: 'm2', displayName: 'Casey', isGroupAdmin: false, suspended: false }] });
    const tm = u.pathname.match(/^\/v1\/groups\/g1\/checklist-templates(?:\/([^/]+))?(?:\/(accept))?$/);
    if (tm) {
      const [, tid, acc] = tm;
      calls.push(`${req.method()} templates${tid ? '/' + tid : ''}${acc ? '/accept' : ''}`);
      if (req.method() === 'GET') return json({ templates: templates.map((x) => ({ ...x })) });
      if (req.method() === 'POST' && !tid) { const x = { id: 'ct' + (templates.length + 1), name: body.name, items: body.items, links: body.links ?? [], createdBy: 'm1', createdAt: '2026-12-23T00:00:00Z', updatedAt: '2026-12-23T00:00:00Z' }; templates.push(x); return json(x, 201); }
      if (acc) { const x = templates.find((y) => y.id === tid); const t = mk({ title: x.name, items: x.items.map((text, i) => ({ id: 'i' + i, text, done: false })), assignees: body.for ? [body.for] : [] }); db.push(t); return json({ ...t, kind: 'checklist' }, 201); }
      return route.abort();
    }
    const m = u.pathname.match(/^\/v1\/groups\/g1\/tasks(?:\/([^/]+))?(?:\/([^/]+))?(?:\/([^/]+))?$/);
    if (!m) return route.abort();
    const [, id, sub, itemId] = m;
    const t = db.find((x) => x.id === id);
    calls.push(`${req.method()} ${u.pathname.replace('/v1/groups/g1/tasks', '')}`);
    if (!id && req.method() === 'GET') {
      const tab = u.searchParams.get('tab');
      const want = { tasks: 'single', checklists: 'checklist', chores: 'chore', routines: 'routine' }[tab];
      return json({ tasks: db.filter((x) => kindOf(x) === want).map((x) => ({ ...x, kind: kindOf(x) })) });
    }
    if (!id && req.method() === 'POST') {
      const x = mk({ title: body.title, items: (body.items ?? []).map((text, i) => ({ id: `i${n}-${i}`, text, done: false })) });
      db.unshift(x);
      return json({ ...x, kind: kindOf(x) }, 201);
    }
    if (!t) return json({ error: 'no such task' }, 404);
    const out = () => json({ ...t, kind: kindOf(t) });
    if (sub === 'complete') { t.status = 'done'; t.revision++; return out(); }
    if (sub === 'reopen') { t.status = 'open'; t.revision++; return out(); }
    if (sub === 'items') { const it = t.items.find((i) => i.id === itemId); it.done = body.done; if (body.done) it.by = 'm2'; t.revision++; return out(); }
    if (sub === 'convert') {
      const loses = t.items.length && body.to === 'single' ? ['2 items will be removed.'] : [];
      const plan = { from: kindOf(t), to: body.to, changes: ['Who it is for, who can see it, its notes, due date, history and links stay as they are.'], loses, needsConfirmation: loses.length > 0 };
      if (body.preview || (plan.needsConfirmation && !body.confirmed)) return json({ applied: false, plan });
      if (body.to === 'single') t.items = [];
      t.revision++;
      return json({ applied: true, plan, task: { ...t, kind: kindOf(t) } });
    }
    if (req.method() === 'DELETE') { db.splice(db.indexOf(t), 1); return route.fulfill({ status: 204 }); }
    if (req.method() === 'PATCH') { Object.assign(t, { title: body.title ?? t.title }); t.revision++; return out(); }
    return route.abort();
  });
  await page.goto(base + '#/tasks');
  await page.waitForSelector('section[aria-label=Tasks]');
  await page.waitForSelector('.card');
  return { ctx, page, db, calls };
}
const goTo = async (page, name) => {
  await page.locator('nav[aria-label=Main]').getByText(name, { exact: true }).click();
  await page.waitForSelector(name === 'Home' ? 'section[aria-label=Home]' : 'section[aria-label=Tasks]');
};
const tasksIn = (page) => page.locator('section[aria-label=Tasks]');
const card = (page, title) => tasksIn(page).locator('.card').filter({ has: page.locator('.title', { hasText: new RegExp(`^${title}$`) }) });

{
  const { ctx, page, db, calls } = await start();
  const tabs = await tasksIn(page).locator('[role=tab]').allInnerTexts();
  check(tabs.map((t) => t.trim()).join() === 'Tasks,Checklists,Chores,Routines', `tabs were ${tabs}`);
  check(await tasksIn(page).locator('[role=tab][aria-selected=true]').innerText().then((s) => s.trim()) === 'Tasks', 'did not start on Tasks');

  // The My tasks tile on Home lists my open, ready tasks and leaves out a blocked one.
  await goTo(page, 'Home');
  await page.waitForSelector('.tile-tasks li');
  const tile = await page.locator('.tile-tasks').innerText();
  check(tile.includes('Buy paint') && !tile.includes('Paint the fence'), `the tile showed: ${tile}`);
  await goTo(page, 'Tasks');

  // Title-only quick add with Enter.
  await tasksIn(page).locator('input').first().fill('Buy batteries');
  await page.keyboard.press('Enter');
  await page.waitForSelector('text=Buy batteries');
  check(db[0].title === 'Buy batteries' && db[0].items.length === 0, 'quick add did not create a plain task');

  // A blocked task cannot be completed and says why.
  const blocked = card(page, 'Paint the fence');
  check(await blocked.locator('.box').isDisabled(), 'a blocked task could be completed');
  check((await blocked.innerText()).includes('Waiting on Buy paint'), 'a blocked task did not say what it waits on');

  // Complete a task.
  await card(page, 'Buy paint').locator('.box').click();
  await page.waitForSelector('.card.done');
  await goTo(page, 'Home');
  await page.waitForFunction(() => !document.querySelector('.tile-tasks')?.innerText.includes('Buy paint'));
  await goTo(page, 'Tasks');
  check(db.find((t) => t.title === 'Buy paint').status === 'done', 'completing did not reach the server');

  // Checklists: quick add needs a first item; ticking shows who.
  await tasksIn(page).locator('[role=tab]', { hasText: 'Checklists' }).click();
  await tasksIn(page).locator('input').nth(0).fill('Groceries');
  check(await tasksIn(page).locator('button[type=submit]').isDisabled(), 'a checklist could be added with no item');
  await tasksIn(page).locator('input').nth(1).fill('Milk');
  await tasksIn(page).locator('button[type=submit]').click();
  await page.waitForSelector('text=Groceries');
  await tasksIn(page).locator('.items input[type=checkbox]').first().check();
  await page.waitForSelector('.by');
  check((await tasksIn(page).locator('.by').first().innerText()).includes('Casey'), 'a tick did not say who made it');

  // Store aisle order: with no stores the list is plain; with one, a list can name it and is shown by aisle.
  check((await tasksIn(page).locator('.shopat').count()) === 0, 'a group with no stores shows no store control');
  storesOn = true;
  await goTo(page, 'Home');
  await goTo(page, 'Tasks');
  await tasksIn(page).locator('[role=tab]', { hasText: 'Checklists' }).click();
  await page.waitForSelector('.shopat');
  check((await tasksIn(page).locator('h4.aisle').count()) === 0, 'a list with no store looks as it always did');
  await tasksIn(page).locator('.shopat select').first().selectOption('s1');
  await page.waitForSelector('h4.aisle:has-text("Dairy")');
  check(calls.includes('STORE s1'), 'naming a store was sent');
  check(await tasksIn(page).locator('ul[aria-label="Dairy in Corner Market"] input[type=checkbox]').count() === 1, 'the item sits under its aisle');
  await tasksIn(page).locator('.shopat select').first().selectOption('');
  await page.waitForFunction(() => document.querySelectorAll('h4.aisle').length === 0);
  check(calls.includes('STORE '), 'unlinking was sent');

  // Convert: the preview changes nothing; confirming applies it.
  await card(page, 'Groceries').locator('.more').click();
  await page.click('button:has-text("Convert to")');
  await page.selectOption('dialog select', 'single');
  await page.click('button:has-text("Show what would change")');
  await page.waitForSelector('text=What would be removed');
  const convertBtn = page.getByRole('button', { name: 'Convert', exact: true });
  check(await convertBtn.isDisabled(), 'convert was possible before confirming what is removed');
  check(db.find((t) => t.title === 'Groceries').items.length === 1, 'the preview changed the task');
  await page.check('dialog input[type=checkbox]');
  await convertBtn.click();
  await page.waitForSelector('dialog', { state: 'detached' });
  check(db.find((t) => t.title === 'Groceries').items.length === 0, 'a confirmed conversion did not apply');

  // Chores has its own screen (a chore is made with New chore, not the task quick add);
  // Routines has its own screen too.
  await tasksIn(page).locator('[role=tab]', { hasText: 'Chores' }).click();
  await page.waitForSelector('.chores');
  check(await tasksIn(page).locator('.quick').count() === 0, 'the task quick add showed on Chores');
  check(await page.locator('.chores button:has-text("New chore")').count() === 1, 'Chores did not offer New chore');
  await tasksIn(page).locator('[role=tab]', { hasText: 'Routines' }).click();
  await page.waitForSelector('.routines');
  check(await tasksIn(page).locator('.quick').count() === 0, 'the task quick add showed on Routines');

  // Templates: keep one, start a copy for Casey, and see the copy unticked.
  await tasksIn(page).locator('[role=tab]', { hasText: 'Checklists' }).click();
  await page.waitForSelector('section[aria-label="Checklist templates"]');
  await page.click('section[aria-label="Checklist templates"] button:has-text("New template")');
  await page.fill('dialog input[maxlength="100"]', 'Swim kit');
  await page.fill('dialog textarea', 'Towel\nGoggles');
  await page.click('dialog button:has-text("Save")');
  await page.waitForSelector('section[aria-label="Checklist templates"] li:has-text("Swim kit")');
  check(/2 items/.test(await page.locator('section[aria-label="Checklist templates"] li').innerText()), 'the template did not show its items');
  await page.click('section[aria-label="Checklist templates"] button:has-text("Start a copy")');
  await page.selectOption('dialog select', 'm2');
  await page.click('dialog button:has-text("Start")');
  await page.waitForFunction(() => !document.querySelector('dialog[open]'));
  check(calls.includes('POST templates/ct1/accept'), 'starting a copy did not reach the server');
  check(db.some((t) => t.title === 'Swim kit' && t.items.every((i) => !i.done) && t.assignees[0] === 'm2'), 'the copy was not unticked and for Casey');
  await tasksIn(page).locator('[role=tab]', { hasText: 'Tasks' }).click();

  // Delete from the editor.
  await tasksIn(page).locator('[role=tab]', { hasText: 'Tasks' }).click();
  await card(page, 'Buy batteries').locator('.more').click();
  await page.click('dialog button:has-text("Delete")');
  await page.waitForFunction(() => !document.body.innerText.includes('Buy batteries'));
  check(!db.some((t) => t.title === 'Buy batteries'), 'delete did not reach the server');
  await ctx.close();
}

await browser.close();
server.close();
if (failures.length) {
  console.error(`${failures.length} Tasks problems:\n` + failures.join('\n'));
  process.exit(1);
}
console.log('Tasks checks passed: tabs in order, quick add, complete, blocked reason, tick attribution, convert preview and confirm, chores and routines tabs, templates kept and started, delete');
