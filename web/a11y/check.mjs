// UI-01 and accessibility checks, run against the built web app in a real
// browser. Every screen is opened in Standard and Easy Viewing, in three themes,
// at a narrow and a wide width. The server is mocked so the screens are stable.
//
//   node a11y/check.mjs            all checks must pass
//   node a11y/check.mjs --selftest the checks must FAIL on a deliberately broken page
import { createServer } from 'node:http';
import { readFileSync, existsSync } from 'node:fs';
import path from 'node:path';
import { fileURLToPath } from 'node:url';
import { chromium } from 'playwright-core';

const here = path.dirname(fileURLToPath(import.meta.url));
const dist = path.join(here, '..', 'dist');
const axeSource = readFileSync(path.join(here, '..', 'node_modules', 'axe-core', 'axe.min.js'), 'utf8');
const selftest = process.argv.includes('--selftest');

const types = { '.html': 'text/html', '.js': 'text/javascript', '.css': 'text/css', '.svg': 'image/svg+xml' };
const server = createServer((req, res) => {
  let f = path.join(dist, decodeURIComponent(req.url.split('?')[0]));
  if (!existsSync(f) || f === dist + path.sep || !path.extname(f)) f = path.join(dist, 'index.html');
  res.writeHead(200, { 'content-type': types[path.extname(f)] ?? 'application/octet-stream' });
  res.end(readFileSync(f));
});
await new Promise((r) => server.listen(0, '127.0.0.1', r));
const base = `http://127.0.0.1:${server.address().port}/`;

const groups = {
  groups: [
    { groupId: 'g1', groupName: 'Cedar', membershipId: 'm1', displayName: 'Robin', isGroupAdmin: true, archived: false, suspended: false, deletionState: '' },
    { groupId: 'g2', groupName: 'Lake cabin', membershipId: 'm2', displayName: 'Robin', isGroupAdmin: false, archived: false, suspended: true, deletionState: '' },
  ],
};
const screens = {
  setup: { status: { needsSetup: true, setupEnabled: true }, wait: 'text=Set up this server' },
  login: { status: { needsSetup: false, setupEnabled: true }, wait: 'text=Sign in' },
  'setup-off': { status: { needsSetup: true, setupEnabled: false }, wait: 'text=Setup is turned off' },
  groups: { signedIn: true, hash: '#/groups', wait: 'text=Your groups' },
  'groups-appearance': { signedIn: true, hash: '#/groups/appearance', wait: 'nav[aria-label=Main]', after: '.appearance' },
  'home-arrange': { signedIn: true, hash: '#/home', wait: 'nav[aria-label=Main]', click: 'button:has-text("Arrange")' },
  tasks: { signedIn: true, hash: '#/tasks', wait: 'nav[aria-label=Main]', after: '.tasks .card' },
  'task-editor': { signedIn: true, hash: '#/tasks', wait: 'nav[aria-label=Main]', click: '.tasks button:has-text("More options")', after: 'dialog[open]' },
  chores: { signedIn: true, hash: '#/tasks', wait: 'nav[aria-label=Main]', click: '[role=tab]:has-text("Chores")', after: '.chores .card' },
  stars: { signedIn: true, hash: '#/tasks', wait: 'nav[aria-label=Main]', click: '[role=tab]:has-text("Chores")', after: '.chores .card', then: 'button:has-text("Stars")', afterThen: '.stars .balance' },
  fairness: { signedIn: true, hash: '#/tasks', wait: 'nav[aria-label=Main]', click: '[role=tab]:has-text("Chores")', after: '.chores .card', then: 'button:has-text("Fairness")', afterThen: '.fair .card' },
  'habit-record': { signedIn: true, hash: '#/tasks', wait: 'nav[aria-label=Main]', click: '[role=tab]:has-text("Chores")', after: '.chores .card', then: 'button:has-text("Stars")', afterThen: '.stars .balance', then2: 'button:has-text("Record") >> nth=1', afterThen2: 'dialog[open]' },
  routines: { signedIn: true, hash: '#/tasks', wait: 'nav[aria-label=Main]', click: '[role=tab]:has-text("Routines")', after: '.routines .run' },
  'routine-guided': { signedIn: true, hash: '#/tasks', wait: 'nav[aria-label=Main]', click: '[role=tab]:has-text("Routines")', after: '.routines .run', then: 'button:has-text("One step at a time")', afterThen: 'dialog[open] .text' },
  'routine-setup': { signedIn: true, hash: '#/tasks', wait: 'nav[aria-label=Main]', click: '[role=tab]:has-text("Routines")', after: '.routines .run', then: 'button:has-text("New routine")', afterThen: 'dialog[open]' },
  timelines: { signedIn: true, hash: '#/groups/tools', wait: 'nav[aria-label=Main]', click: 'button:has-text("Open Timelines")', after: '.timelines .card' },
  cooking: { signedIn: true, hash: '#/groups/recipes', wait: 'nav[aria-label=Main]', click: 'button[aria-label="Open Pasta"]', after: '.recipes .body', then: 'button:has-text("Cook Pasta")', afterThen: 'dialog[open]' },
  recipes: { signedIn: true, hash: '#/groups/recipes', wait: 'nav[aria-label=Main]', click: 'button[aria-label="Open Pasta"]', after: '.recipes .body' },
  map: { signedIn: true, hash: '#/groups/map', wait: 'nav[aria-label=Main]', after: '.map strong' },
  'map-add-place': { signedIn: true, hash: '#/groups/map', wait: 'nav[aria-label=Main]', after: '.map strong', then: '.map button:has-text("Add a place")', afterThen: 'dialog[open]' },
  pantry: { signedIn: true, hash: '#/groups/pantry', wait: 'nav[aria-label=Main]', after: '.pantry .row' },
  'pantry-can-make': { signedIn: true, hash: '#/groups/pantry', wait: 'nav[aria-label=Main]', click: '.pantry button:has-text("What can I make")', after: 'dialog[open] strong' },
  'pantry-item': { signedIn: true, hash: '#/groups/pantry', wait: 'nav[aria-label=Main]', click: '.pantry .row', after: 'dialog[open]' },
  'meal-detail': { signedIn: true, hash: '#/groups/meals', wait: 'nav[aria-label=Main]', click: '.meals .chip', after: 'dialog[open]' },
  meals: { signedIn: true, hash: '#/groups/meals', wait: 'nav[aria-label=Main]', after: '.meals .cell' },
  budget: { signedIn: true, hash: '#/groups/ledger', wait: 'nav[aria-label=Main]', after: '.ledger .card' },
  'budget-import': { signedIn: true, hash: '#/groups/ledger', wait: 'nav[aria-label=Main]', after: '.ledger button:has-text("Import a statement")', then: '.ledger button:has-text("Import a statement")', afterThen: 'dialog[open]' },
  'budget-plans': { signedIn: true, hash: '#/groups/ledger', wait: 'nav[aria-label=Main]', click: '[role=tab]:has-text("Budgets")', after: '.budgets .card' },
  'budget-plan-form': { signedIn: true, hash: '#/groups/ledger', wait: 'nav[aria-label=Main]', click: '[role=tab]:has-text("Budgets")', after: '.budgets .card', then: '.budgets button:has-text("Make a budget")', afterThen: 'dialog[open]' },
  'budget-bills': { signedIn: true, hash: '#/groups/ledger', wait: 'nav[aria-label=Main]', click: '[role=tab]:has-text("Bills")', after: '.bills .card' },
  'budget-bill-form': { signedIn: true, hash: '#/groups/ledger', wait: 'nav[aria-label=Main]', click: '[role=tab]:has-text("Bills")', after: '.bills button:has-text("Add a bill")', then: '.bills button:has-text("Add a bill")', afterThen: 'dialog[open]' },
  'budget-bill-pay': { signedIn: true, hash: '#/groups/ledger', wait: 'nav[aria-label=Main]', click: '[role=tab]:has-text("Bills")', after: '.bills button:has-text("Pay Electric")', then: '.bills button:has-text("Pay Electric")', afterThen: 'dialog[open]' },
  'budget-family-bills': { signedIn: true, hash: '#/groups/ledger', wait: 'nav[aria-label=Main]', click: '[role=tab]:has-text("Bills")', after: '[role=tab]:has-text("The family")', then: '[role=tab]:has-text("The family")', afterThen: '.bills .card' },
  'budget-forecast': { signedIn: true, hash: '#/groups/ledger', wait: 'nav[aria-label=Main]', click: '[role=tab]:has-text("Forecast")', after: '.forecast .card' },
  'budget-pay-form': { signedIn: true, hash: '#/groups/ledger', wait: 'nav[aria-label=Main]', click: '[role=tab]:has-text("Forecast")', after: '.forecast button:has-text("Add pay you expect")', then: '.forecast button:has-text("Add pay you expect")', afterThen: 'dialog[open]' },
  'budget-subscriptions': { signedIn: true, hash: '#/groups/ledger', wait: 'nav[aria-label=Main]', click: '[role=tab]:has-text("Subscriptions")', after: '.subs .card' },
  'budget-subscription-form': { signedIn: true, hash: '#/groups/ledger', wait: 'nav[aria-label=Main]', click: '[role=tab]:has-text("Subscriptions")', after: '.subs button:has-text("Add a subscription")', then: '.subs button:has-text("Add a subscription")', afterThen: 'dialog[open]' },
  'budget-goals': { signedIn: true, hash: '#/groups/ledger', wait: 'nav[aria-label=Main]', click: '[role=tab]:has-text("Goals")', after: '.goals .card' },
  'budget-transaction': { signedIn: true, hash: '#/groups/ledger', wait: 'nav[aria-label=Main]', click: '.ledger button:has-text("Add a transaction")', after: 'dialog[open]' },
  progress: { signedIn: true, hash: '#/groups/tools', wait: 'nav[aria-label=Main]', click: 'button:has-text("Open Progress tracker")', after: '.progress .card' },
  'progress-add': { signedIn: true, hash: '#/groups/tools', wait: 'nav[aria-label=Main]', click: 'button:has-text("Open Progress tracker")', after: '.progress .card', then: 'button:has-text("Add to Reading")', afterThen: 'dialog[open]' },
  timers: { signedIn: true, hash: '#/groups/tools', wait: 'nav[aria-label=Main]', click: 'button:has-text("Open Timers")', after: '.timers .card' },
  'reward-add': { signedIn: true, hash: '#/tasks', wait: 'nav[aria-label=Main]', click: '[role=tab]:has-text("Chores")', after: '.chores .card', then: 'button:has-text("Stars")', afterThen: '.stars .balance', then2: 'button:has-text("Add a reward")', afterThen2: 'dialog[open]' },
  'chore-setup': { signedIn: true, hash: '#/tasks', wait: 'nav[aria-label=Main]', click: '[role=tab]:has-text("Chores")', after: '.chores .card', then: 'button:has-text("New chore")', afterThen: 'dialog[open]' },
  'home-manage': { signedIn: true, hash: '#/home', wait: 'nav[aria-label=Main]', click: 'button:has-text("Manage member Homes")', after: '.sim .frame' },
};
const json = (route, body) => route.fulfill({ status: 200, contentType: 'application/json', body: JSON.stringify(body) });

const launch = process.env.A11Y_CHROME ? { executablePath: process.env.A11Y_CHROME } : { channel: 'chrome' };
const browser = await chromium.launch({ ...launch, args: ['--no-sandbox'] });
const failures = [];
const fail = (where, msg) => failures.push(`${where}: ${msg}`);

async function open(name, theme, scheme, mode, width, extra = {}) {
  const ctx = await browser.newContext({ viewport: { width, height: 800 }, ...extra });
  const page = await ctx.newPage();
  const s = screens[name];
  await page.addInitScript(([t, sc, m, signedIn]) => {
    localStorage.setItem('famlogic.ui', JSON.stringify({ theme: t, scheme: sc, mode: m }));
    if (signedIn) localStorage.setItem('famlogic.session', JSON.stringify({ token: 't', deviceId: 'd', accountId: 'a' }));
  }, [theme, scheme, mode, !!s.signedIn]);
  await page.route('**/v1/**', (route) => {
    const u = new URL(route.request().url()).pathname;
    if (u === '/v1/setup') return json(route, s.status ?? { needsSetup: false, setupEnabled: true });
    if (u === '/v1/me') return json(route, { accountId: 'a', username: 'robin', deviceId: 'd' });
    if (u === '/v1/groups') return json(route, groups);
    if (u === '/v1/unread') return json(route, { counts: { g1: 3 } });
    if (u.endsWith('/open')) return route.fulfill({ status: 204 });
    if (u.endsWith('/changes')) return json(route, { changes: [], next: 0 });
    if (u === '/v1/groups/g1/tasks' && route.request().method() === 'GET') {
      const t = (id, title, o = {}) => ({ id, revision: 1, kind: 'single', title, notes: '', priority: 'normal', status: 'open', start: '', due: '', assignees: [], items: [], prerequisites: [], waiting: { blocked: false, blockers: [], hidden: 0 }, owner: 'm1', private: true, audience: { kind: 'private' }, completedAt: '', completedBy: '', history: [], ...o });
      const tab = new URL(route.request().url()).searchParams.get('tab');
      return json(route, { tasks: tab === 'tasks' ? [
        t('t1', 'Buy batteries', { due: '2026-12-25T09:00:00Z', priority: 'high', assignees: ['m1'] }),
        t('t2', 'Paint the fence', { waiting: { blocked: true, blockers: [{ id: 't1', title: 'Buy batteries' }], hidden: 1 } }),
        t('t3', 'Water the plants', { status: 'done' }),
      ] : tab === 'checklists' ? [t('t4', 'Groceries', { kind: 'checklist', items: [{ id: 'i1', text: 'Milk', done: true, by: 'm1', at: '2026-12-21T10:00:00Z' }, { id: 'i2', text: 'Eggs', done: false }] })] : [] });
    }
    if (u === '/v1/groups/g1/chores/occurrences') {
      const o = (id, title, x = {}) => ({ id, choreId: 'c' + id, title, key: 'k' + id, mode: 'shared', status: 'open', startsAt: '2026-12-22T09:00:00Z', dueAt: '2026-12-23T09:00:00Z', opensAt: '2026-12-22T09:00:00Z', ...x });
      return json(route, { occurrences: new URL(route.request().url()).searchParams.get('tab') === 'done'
        ? [o('3', 'Feed the cat', { status: 'completed', completion: { id: 'cc', performers: ['m3'], recordedBy: 'm3', onBehalf: false, at: '2026-12-22T10:00:00Z', stars: 3, starsState: 'pending' } })]
        : [o('1', 'Take out the bins', { mode: 'open', stars: 2, bonus: 1 }), o('2', 'Do the dishes', { mode: 'fixed', assignee: 'm1', stars: 1 })] });
    }
    if (u.startsWith('/v1/groups/g1/routines/runs')) return json(route, { runs: [{ id: 'rr2', routineId: 'rt2', memberId: 'm1', source: 'manual', title: 'Morning', startedAt: '2026-12-22T07:00:00Z', complete: false, steps: [{ position: 0, text: 'Get dressed', picture: '👕', durationKind: 'suggested', durationSecs: 300, extraSecs: 0, carried: false, missedBefore: false }] }, { id: 'rr1', routineId: 'rt1', memberId: 'm3', source: 'scheduled', title: 'Bedtime', emoji: '🌙', startedAt: '2026-12-22T19:00:00Z', endsAt: '2026-12-22T21:00:00Z', complete: false, steps: [{ position: 0, text: 'Brush teeth', picture: '🪥', durationKind: 'suggested', durationSecs: 120, extraSecs: 0, carried: false, missedBefore: false, doneAt: '2026-12-22T19:05:00Z', doneBy: 'm3' }, { position: 1, text: 'Pajamas on', picture: '👕', durationKind: 'none', durationSecs: 0, extraSecs: 0, carried: false, missedBefore: true }, { position: 2, text: 'Read a book', picture: '📖', durationKind: 'minimum', durationSecs: 600, extraSecs: 0, carried: false, missedBefore: false }], help: [{ id: 'h1', runId: 'rr1', position: 1, memberId: 'm3', kind: 'more_time', createdAt: '2026-12-22T19:10:00Z' }] }] });
    if (u === '/v1/groups/g1/routines/help') return json(route, { help: [{ id: 'h1', runId: 'rr1', position: 1, memberId: 'm3', kind: 'more_time', createdAt: '2026-12-22T19:10:00Z' }] });
    if (u === '/v1/groups/g1/routines') return json(route, { routines: [{ id: 'rt1', title: 'Bedtime', emoji: '🌙', kind: 'routine', members: ['m3'], start: '2026-12-20T19:00:00', zone: 'UTC', rule: 'FREQ=DAILY', endsAfterMin: 120, endWhenDone: true, carryover: false, guided: true, retired: false, steps: [{ id: 's1', text: 'Brush teeth', picture: '🪥', durationKind: 'suggested', durationSecs: 120 }, { id: 's2', text: 'Pajamas on', picture: '👕' }] }] });
    if (u === '/v1/groups/g1/timers') return json(route, { timers: [{ id: 'tm1', ownerId: 'm1', name: 'Pasta', kind: 'timer', audience: 'group', durationSecs: 600, state: 'running', startedAt: '2026-12-22T10:00:00Z', endsAt: '2099-12-22T10:10:00Z', remainingSecs: 600, elapsedMs: 0, targets: [], can: ['view', 'manage', 'share'] }, { id: 'tm2', ownerId: 'm3', name: 'Garden lap', kind: 'stopwatch', audience: 'private', durationSecs: 0, state: 'paused', remainingSecs: 0, elapsedMs: 75430, targets: [], laps: [{ n: 1, atMs: 30000, splitMs: 30000 }], can: ['view'] }] });
    if (u === '/v1/groups/g1/timelines') return json(route, { timelines: [{ id: 'tl1', ownerId: 'm1', name: 'School day', zone: 'UTC', audience: 'group', rev: 1, canEdit: true, blocks: [{ start: 420, end: 480, label: 'Breakfast' }, { start: 1320, end: 360, label: 'Sleep' }] }] });
    if (u === '/v1/groups/g1/timelines/now') return json(route, { minute: 450, zone: 'UTC', timelineId: 'tl1', name: 'School day', current: { start: 420, end: 480, label: 'Breakfast' } });
    if (u === '/v1/groups/g1/recipes') return json(route, { recipes: [{ id: 'rc1', ownerId: 'm1', audience: 'group', rev: 1, latestRev: 1, title: 'Pasta', servings: 2, canEdit: true, ingredients: [{ name: 'Pasta', quantity: 200, unit: 'g' }, { name: 'Salt', toTaste: true }], steps: ['Boil the water.', 'Cook the pasta for 10 minutes.'] }] });
    if (u === '/v1/groups/g1/meals') return json(route, { meals: [{ id: 'ml1', day: new Date().toISOString().slice(0, 10), slot: 'Dinner', title: 'Pasta', servings: 4, recipeId: 'rc1', recipeRev: 1 }] });
    if (u === '/v1/groups/g1/meals/what-can-i-make') return json(route, { recipes: [{ recipeId: 'rc1', title: 'Bread', servings: 2, total: 2, missing: [{ name: 'Yeast', quantity: 7, unit: 'g', have: 0 }], unsure: 0 }] });
    if (u === '/v1/groups/g1/places') return json(route, { places: [{ id: 'p1', ownerId: 'm1', shared: true, name: 'School', icon: '', color: 'blue', shape: 'circle', centre: { lat: 51.5, lng: -0.12 }, radiusM: 300, corners: [], address: '', canEdit: true, updatedAt: '' }] });
    if (u === '/v1/groups/g1/location/settings') return json(route, { enabled: true, audience: 'selected', viewers: ['m3'], precision: 'approximate', mode: 'indefinite', until: '', history: false, pausedUntil: '', sharing: true });
    if (u === '/v1/groups/g1/location/people') return json(route, { people: [{ membershipId: 'm3', state: 'recent', at: '2026-12-22T11:30:00Z', position: { lat: 51.5005, lng: -0.1201, accuracyM: 1000, precision: 'approximate' } }] });
    if (u === '/v1/groups/g1/location/viewers') return json(route, { viewers: [{ membershipId: 'm3', precision: 'approximate' }] });
    if (u === '/v1/groups/g1/pantry') return json(route, { items: [{ id: 'pi1', name: 'Flour', unit: 'g', location: 'Cupboard', quantity: 500 }] });
    if (u === '/v1/groups/g1/pantry/pi1/adjustments') return json(route, { adjustments: [{ id: 'pa1', itemId: 'pi1', delta: 500, reason: 'purchase', by: 'm1', at: '2026-12-20T10:00:00Z' }] });
    if (u.startsWith('/v1/groups/g1/polls')) return json(route, { polls: [{ id: 'po1', revision: 1, hostKind: 'meal', hostId: 'ml1', owner: 'm1', question: "Who's home for dinner?", options: [{ id: 'o1', text: 'I am home', votes: 2 }, { id: 'o2', text: 'Out tonight', votes: 1 }], multiple: false, anonymous: false, results: 'always', allowAdd: false, closed: false, created: '2026-12-22T09:00:00Z', voted: false, myChoices: [], resultsVisible: true, voterCount: 3, canVote: true, canClose: true }], canMake: true });
    if (u === '/v1/groups/g1/meals/slots') return json(route, { slots: ['Breakfast', 'Lunch', 'Dinner'] });
    if (u === '/v1/groups/g1/meals/shopping-preview') return json(route, { lines: [{ name: 'Pasta', quantity: 400, unit: 'g', meals: ['Pasta'] }, { name: 'Salt', toTaste: true, meals: ['Pasta'] }] });
    if (u === '/v1/groups/g1/ledger/accounts') return json(route, { accounts: [{ id: 'la1', name: 'Wallet', kind: 'cash', currency: 'USD', opening: 5000, archived: false, balance: 3001, cleared: 3001, count: 2 }, { id: 'la2', name: 'Savings', kind: 'savings', currency: 'USD', opening: 0, archived: false, balance: 20000, cleared: 20000, count: 0 }, { id: 'la3', name: 'Trip euros', kind: 'cash', currency: 'EUR', opening: 15000, archived: false, balance: 15000, cleared: 15000, count: 0 }], totals: [{ currency: 'EUR', balance: 15000, cleared: 15000 }, { currency: 'USD', balance: 23001, cleared: 23001 }], currencies: [{ code: 'EUR', digits: 2 }, { code: 'USD', digits: 2 }] });
    if (u === '/v1/groups/g1/ledger/budgets') return json(route, { budgets: [{ id: 'lb1', name: 'December', currency: 'USD', period: 'month', rollover: true, since: '2026-11-01', lines: [{ categoryId: 'lc1', limit: 30000 }, { categoryId: 'lc2', limit: 10000 }], archived: false }] });
    if (u === '/v1/groups/g1/ledger/budgets/lb1/report') return json(route, { budgetId: 'lb1', currency: 'USD', start: '2026-12-01', end: '2026-12-31', planned: { expense: 75000, income: 0 }, actual: { expense: 12000, income: 0 }, unassigned: { expense: 500, income: 0 }, lines: [{ categoryId: 'lc1', flow: 'expense', limit: 30000, carry: 45000, available: 75000, actual: 2500, left: 72500 }, { categoryId: 'lc2', flow: 'expense', limit: 10000, carry: 0, available: 10000, actual: 12000, left: -2000 }] });
    if (u === '/v1/groups/g1/household-bills') return json(route, { bills: [{ id: 'hb1', name: 'Rent', payee: 'Landlord', currency: 'USD', autopay: false, graceDays: 0, dueSoonDays: 3, archived: false, terms: [{ from: '2026-01-01', start: '2026-12-28', rule: 'FREQ=MONTHLY', amount: 120000, variable: false }] }] });
    if (u.startsWith('/v1/groups/g1/household-bills/occurrences')) return json(route, { occurrences: [{ billId: 'hb1', name: 'Rent', payee: 'Landlord', currency: 'USD', date: '2026-12-28', expected: 120000, variable: false, paid: 0, outstanding: 120000, status: 'upcoming', overdue: false, autopay: false, payments: [] }] });
    if (u === '/v1/groups/g1/ledger/bills') return json(route, { bills: [{ id: 'lbl1', name: 'Electric', payee: 'City Power', currency: 'USD', autopay: false, graceDays: 0, dueSoonDays: 3, archived: false, terms: [{ from: '2026-01-01', start: '2026-12-20', rule: 'FREQ=MONTHLY', amount: 8000, variable: false }] }] });
    if (u.startsWith('/v1/groups/g1/ledger/bills/occurrences')) return json(route, { occurrences: [{ billId: 'lbl1', name: 'Electric', payee: 'City Power', currency: 'USD', date: '2026-12-20', expected: 8000, variable: false, paid: 3000, outstanding: 5000, status: 'overdue', overdue: true, autopay: false, payments: [{ id: 'lp1', billId: 'lbl1', occurrence: '2026-12-20', date: '2026-12-21', amount: 3000, linked: false }] }, { billId: 'lbl1', name: 'Electric', payee: 'City Power', currency: 'USD', date: '2026-11-20', expected: 8000, variable: false, paid: 8000, outstanding: 0, status: 'paid', overdue: false, autopay: false, payments: [] }] });
    if (u === '/v1/groups/g1/ledger/pays') return json(route, { pays: [{ id: 'lp1', name: 'Job', currency: 'USD', amount: 250000, start: '2027-01-05', rule: 'FREQ=MONTHLY', accountId: 'la1' }] });
    if (u.startsWith('/v1/groups/g1/ledger/bills/forecast')) return json(route, { from: '2026-12-20', to: '2027-02-18', period: 'month', items: [{ date: '2026-12-20', kind: 'bill', name: 'Rent', currency: 'USD', amount: 90000, estimated: false, overdue: true, accountId: 'la1', billId: 'lb1' }, { date: '2027-01-05', kind: 'subscription', name: 'Tune', currency: 'USD', amount: 1000, estimated: false, overdue: false, subscriptionId: 'ls1' }], currencies: [{ currency: 'USD', obligations: 91000, estimated: 0, known: true, available: 50000, left: -41000, short: true }], accounts: [{ id: 'la1', name: 'Bank', currency: 'USD', balance: 50000, lowest: -40000, lowestOn: '2026-12-20', ending: -41000, short: true }], periods: [{ currency: 'USD', start: '2026-12-01', end: '2026-12-31', obligations: 90000, count: 1 }, { currency: 'USD', start: '2027-01-01', end: '2027-01-31', obligations: 1000, count: 1 }] });
    if (u === '/v1/groups/g1/ledger/subscriptions') return json(route, { subscriptions: [{ id: 'ls1', name: 'Tune', provider: 'TuneCo', kind: 'Music', currency: 'USD', cycle: 'monthly', amount: 1000, renews: '2027-01-05', trialEnds: '2026-12-26', cancelUrl: 'https://example.org/cancel', cancelNotes: 'Settings, then Plan.', state: 'keep', review: 'monthly', prices: [{ from: '2026-01-01', amount: 900 }, { from: '2026-10-01', amount: 1000 }], nextRenewal: '2027-01-05', annual: 12000, monthly: 1000, flags: ['trial_ending', 'possible_overlap'] }, { id: 'ls2', name: 'Songs', kind: 'Music', currency: 'USD', cycle: 'yearly', amount: 6000, renews: '2027-03-01', state: 'plan_to_cancel', review: 'none', prices: [{ from: '2026-03-01', amount: 6000 }], nextRenewal: '2027-03-01', annual: 6000, monthly: 500, flags: ['possible_overlap'] }], totals: [{ currency: 'USD', count: 2, annual: 18000, monthly: 1500, savings: 6000 }] });
    if (u === '/v1/groups/g1/ledger/goals') return json(route, { goals: [{ id: 'lg1', name: 'Bike', currency: 'USD', target: 10001, deadline: '2027-02-28', archived: false, saved: 2501, remaining: 7500, permille: 250, reached: false, plan: [2500, 2500, 2500] }] });
    if (u === '/v1/groups/g1/ledger/imports/preview') return json(route, { format: 'csv', currency: 'USD', headers: ['Date', 'Description', 'Amount'], mapping: { hasHeader: true, date: 0, amount: 2, debit: -1, credit: -1, payee: 1, note: -1, delimiter: ',', dateOrder: 'iso' }, warnings: ['Line 4 was left out: the date could not be read.'], rows: [{ index: 0, status: 'new', date: '2026-12-03', amount: -450, payee: 'Cafe' }, { index: 1, status: 'duplicate', date: '2026-12-04', amount: -1999, payee: 'Market', matchId: 'lt1' }, { index: 2, status: 'possible', date: '2026-12-05', amount: -600, payee: 'Bakery', matchId: 'lt2' }] });
    if (u === '/v1/groups/g1/ledger/categories') return json(route, { categories: [{ id: 'lc1', name: 'Food', flow: 'expense', archived: false }, { id: 'lc2', name: 'Fun', flow: 'expense', archived: false }] });
    if (u === '/v1/groups/g1/ledger/transactions') return json(route, { transactions: [{ id: 'lt1', accountId: 'la1', currency: 'USD', date: '2026-12-10', amount: -1999, payee: 'Cafe', categoryId: 'lc1', status: 'cleared' }, { id: 'lt2', accountId: 'la1', currency: 'USD', date: '2026-12-08', amount: -1000, payee: 'Market', splits: [{ categoryId: 'lc1', amount: -600 }, { categoryId: 'lc2', amount: -400 }], status: 'pending' }] });
    if (u === '/v1/groups/g1/progress') return json(route, { trackers: [{ id: 'pt1', ownerId: 'm1', name: 'Reading', unit: 'min', kind: 'count', target: 100, direction: 'up', audience: 'private', canAdd: true, canEdit: true, current: 75, fraction: 0.75, reached: false, streak: 3, entries: [{ id: 'e1', day: '2026-12-20', value: 30, by: 'm1' }, { id: 'e2', day: '2026-12-21', value: 45, by: 'm1' }] }] });
    if (u === '/v1/groups/g1/timers/presets') return json(route, { presets: [{ id: 'p1', name: 'Teeth', durationSecs: 120 }] });
    if (u === '/v1/groups/g1/tools') return json(route, { tools: [{ id: 'timers', label: 'Timers and stopwatches', description: 'Named timers and stopwatches.', available: true, enabled: true, hidden: false }, { id: 'timelines', label: 'Timelines', description: 'The day in blocks.', available: true, enabled: true, hidden: false }, { id: 'progress', label: 'Progress tracker', description: 'Gentle goals.', available: true, enabled: true, hidden: false }] });
    if (u === '/v1/groups/g1/rewards/ledger') return json(route, { memberId: 'm1', balance: 6, entries: [{ id: 'e1', memberId: 'm1', amount: 3, kind: 'earn', reason: 'Do the dishes', actor: 'm1', at: '2026-12-22T09:00:00Z' }, { id: 'e2', memberId: 'm1', amount: -2, kind: 'adjust', habitTitle: 'Toys left out', reason: 'on the stairs', actor: 'm2', at: '2026-12-22T10:00:00Z' }] });
    if (u === '/v1/groups/g1/rewards/habits/settings') return json(route, { enabled: true, deductions: true });
    if (u === '/v1/groups/g1/rewards/habits') return json(route, { habits: [{ id: 'h1', title: 'Made the bed', kind: 'build', points: 1, retired: false }, { id: 'h2', title: 'Toys left out', kind: 'deduct', points: 2, retired: false }] });
    if (u.startsWith('/v1/groups/g1/chores/fairness')) return json(route, { from: '2026-12-21', to: '2026-12-28', measure: 'count', members: [{ memberId: 'm1', assigned: 5, completed: 4, missed: 1, value: 4, excusedDays: 0, availableDays: 7 }, { memberId: 'm3', assigned: 3, completed: 3, missed: 0, value: 3, excusedDays: 2, availableDays: 5 }] });
    if (u === '/v1/groups/g1/rewards/catalog') return json(route, { items: [{ id: 'r1', title: 'Movie night pick', cost: 5, approval: 'required', retired: false }, { id: 'r2', title: 'Extra screen time', cost: 12, approval: 'none', retired: false }] });
    if (u === '/v1/groups/g1/rewards/requests') return json(route, { requests: [{ id: 'q1', memberId: 'm3', itemId: 'r1', title: 'Movie night pick', cost: 5, status: 'pending', at: '2026-12-22T09:00:00Z' }] });
    if (u === '/v1/groups/g1/members/m1/permissions') return json(route, { summary: [], entries: [...['approve', 'adjust', 'manage_catalog', 'request'].map((action) => ({ area: 'rewards', action, allowed: true, source: 'preset' })), { area: 'tasks', action: 'assign', allowed: true, source: 'preset' }, { area: 'householdbills', action: 'view', allowed: true, source: 'preset' }, { area: 'householdbills', action: 'create_shared', allowed: true, source: 'preset' }] });
    if (u === '/v1/groups/g1/chores/trades') return json(route, { trades: [{ id: 't1', occurrenceId: '2', choreId: 'c2', title: 'Do the dishes', offerer: 'm3', recipient: 'm1', amount: 1, status: 'offered', needsGuardian: true, createdAt: '2026-12-22T09:00:00Z', expiresAt: '2026-12-24T09:00:00Z', responsible: 'm3' }] });
    if (u === '/v1/groups/g1/chores/pending') return json(route, { credits: [{ occurrenceId: '3', choreId: 'c3', title: 'Feed the cat', completionId: 'cc', performers: ['m3'], stars: 3, starsPending: true, bonusPending: false, at: '2026-12-22T10:00:00Z' }] });
    if (u === '/v1/groups/g1/members') return json(route, { members: [{ membershipId: 'm1', displayName: 'Robin', isGroupAdmin: true, suspended: false }, { membershipId: 'm3', displayName: 'Casey', isGroupAdmin: false, suspended: false }] });
    if (u.startsWith('/v1/groups/g1/members/') && u.endsWith('/home')) return route.fulfill({ status: 404, contentType: 'application/json', body: '{"error":"no saved layout"}' });
    if (u === '/v1/groups/g1/home') return route.request().method() === 'GET' ? route.fulfill({ status: 404, contentType: 'application/json', body: '{"error":"no saved layout"}' }) : json(route, { version: 1, columns: 4, pageRows: 6, items: [] });
    return route.abort();
  });
  await page.goto(base + (s.hash ?? ''));
  await page.waitForSelector(s.wait);
  if (s.after && !s.click) await page.waitForSelector(s.after);
  if (s.click) { await page.click(s.click); await page.waitForSelector(s.after ?? 'text=Compact'); }
  if (s.then) { await page.click(s.then); await page.waitForSelector(s.afterThen); }
  if (s.then2) { await page.click(s.then2); await page.waitForSelector(s.afterThen2); }
  if (selftest) await page.addStyleTag({ content: 'button,select,input{min-height:30px!important} main{min-width:700px}' });
  return { ctx, page };
}

const interactive = 'button, select, input, [role=tab], a[href]';

// The twelve themes, read from the generated labels so the list cannot drift.
const themeList = [...readFileSync(path.join(here, '..', 'src', 'ui', 'themes.gen.ts'), 'utf8')
  .split('export const childThemeLabels')[0].matchAll(/^  (\w+): "/gm)].map((m) => m[1]);
if (themeList.length !== 12) fail('themes', `expected 12 themes, found ${themeList.length}`);

// Every screen, view and width for the default theme; every theme and scheme on the
// two screens that carry the most colour, in both views, at the narrow width.
const jobs = [];
for (const scheme of ['light', 'dark'])
  for (const name of Object.keys(screens))
    for (const mode of ['standard', 'easy'])
      for (const width of [390, 1100]) jobs.push([name, themeList[0], scheme, mode, width]);
for (const theme of themeList.slice(1))
  for (const scheme of ['light', 'dark'])
    for (const name of ['login', 'groups', 'home-arrange', 'home-manage'])
      for (const mode of ['standard', 'easy']) jobs.push([name, theme, scheme, mode, 390]);

for (const [name, theme, scheme, mode, width] of jobs) {
  const where = `${name}/${theme}/${scheme}/${mode}/${width}`;
  const { ctx, page } = await open(name, theme, scheme, mode, width);
  const min = mode === 'easy' ? 56 : 48;

  const overflow = await page.evaluate(() => document.documentElement.scrollWidth - window.innerWidth);
  if (overflow > 0) fail(where, `page is ${overflow}px wider than the screen`);

  const small = await page.$$eval(interactive, (els, min) =>
    els.filter((e) => e.getBoundingClientRect().width > 0 && !e.disabled || (e.getBoundingClientRect().width > 0 && e.disabled))
      .filter((e) => e.getBoundingClientRect().height < min - 0.5)
      .map((e) => `${e.tagName.toLowerCase()} "${(e.textContent || e.getAttribute('aria-label') || '').trim().slice(0, 20)}" is ${Math.round(e.getBoundingClientRect().height)}px high`), min);
  for (const m of small) fail(where, `${m}, below ${min}`);

  await page.evaluate(axeSource.replace(/^\/\*[\s\S]*?\*\//, ''));
  const axe = await page.evaluate(() => axe.run({ runOnly: ['wcag2a', 'wcag2aa', 'best-practice'] }));
  for (const v of axe.violations) fail(where, `${v.id}: ${v.help} (${v.nodes.length} element${v.nodes.length === 1 ? "" : "s"}, first: ${v.nodes[0].target.join(" ")}; ${v.nodes[0].any[0]?.message ?? ""})`);

  // An open sheet traps focus, so only its controls count while it is open.
  // Tabs share one Tab stop and move with the arrow keys, so only the selected tab counts here.
  const enabled = await page.$$eval(interactive, (els) => { const open = document.querySelector('dialog[open]'); return els.filter((e) => (!open || open.contains(e)) && !e.disabled && e.getAttribute('tabindex') !== '-1' && e.getBoundingClientRect().width > 0).length; });
  const reached = new Set();
  // A date-and-time field takes several Tab presses (one per part), so allow for them.
  for (let i = 0; i < enabled * 7 + 1; i++) {
    await page.keyboard.press('Tab');
    reached.add(await page.evaluate(() => { const a = document.activeElement; return a && a !== document.body ? Array.from(document.querySelectorAll('*')).indexOf(a) : -1; }));
  }
  reached.delete(-1);
  if (reached.size < enabled) fail(where, `keyboard reaches ${reached.size} of ${enabled} controls`);
  await ctx.close();
}

// Large text: the page must still fit and no control may be cut off.
for (const name of ['setup', 'groups']) {
  const { ctx, page } = await open(name, 'dracula', 'light', 'standard', 390);
  await page.addStyleTag({ content: 'html{font-size:32px!important}' });
  const overflow = await page.evaluate(() => document.documentElement.scrollWidth - window.innerWidth);
  if (overflow > 0) fail(`${name}/large-text`, `page is ${overflow}px wider than the screen`);
  await ctx.close();
}

// Reduced motion: no transitions on controls.
{
  const { ctx, page } = await open('login', 'dracula', 'light', 'standard', 390, { reducedMotion: 'reduce' });
  const d = await page.$eval('button', (b) => getComputedStyle(b).transitionDuration);
  if (!/^0(\.0+)?m?s(, ?0(\.0+)?m?s)*$/.test(d)) fail('login/reduced-motion', `button transition is ${d}`);
  await ctx.close();
}

await browser.close();
server.close();

if (selftest) {
  if (failures.length === 0) {
    console.error('selftest: the broken page passed, so the checks cannot catch real problems');
    process.exit(1);
  }
  console.log(`selftest ok: the broken page failed ${failures.length} checks, e.g. ${failures[0]}`);
} else if (failures.length) {
  console.error(`${failures.length} accessibility problems:\n` + failures.join('\n'));
  process.exit(1);
} else {
  console.log(`accessibility checks passed: ${jobs.length} screen views across 12 themes, light and dark, plus large text and reduced motion`);
}
