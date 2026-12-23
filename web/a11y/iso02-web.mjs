// ISO-02, web client half, against a RUNNING demo server (FAMLOGIC_DEMO=1): the Progress Tracker is open in one
// browser tab, a Group Admin switches the tool off from another client (the API), then the open tab tries to
// save. The save must be refused in plain words and nothing may be written.
//   A11Y_CHROME=/path/to/chrome node web/a11y/iso02-web.mjs [http://localhost:8095]
import { chromium } from 'playwright-core';

const base = process.argv[2] ?? 'http://localhost:8095';
const launch = process.env.A11Y_CHROME ? { executablePath: process.env.A11Y_CHROME, args: ['--no-sandbox'] } : { channel: 'chrome' };
const j = { 'content-type': 'application/json' };
const session = await (await fetch(`${base}/v1/session`, { method: 'POST', headers: j, body: JSON.stringify({ username: 'Jules', password: 'demo-password-cedar', deviceName: 'iso02', deviceKind: 'web' }) })).json();
const auth = { ...j, authorization: `Bearer ${session.token}` };
const g = (await (await fetch(`${base}/v1/groups`, { headers: auth })).json()).groups[0].groupId;
const put = (on) => fetch(`${base}/v1/groups/${g}/tools/progress`, { method: 'PUT', headers: auth, body: JSON.stringify({ enabled: on }) });
await put(true);
const name = `Iso02 ${Date.now()}`;
await fetch(`${base}/v1/groups/${g}/progress`, { method: 'POST', headers: auth, body: JSON.stringify({ name, unit: 'min', kind: 'count', target: 100, changeId: `iso02-${Date.now()}` }) });

const browser = await chromium.launch(launch);
const page = await (await browser.newContext({ viewport: { width: 900, height: 1000 } })).newPage();
await page.goto(base + '/');
await page.fill('input[type="text"]', 'Jules');
await page.fill('input[type="password"]', 'demo-password-cedar');
await page.keyboard.press('Enter');
await page.waitForTimeout(1500);
await page.goto(`${base}/#/groups/tools`);
await page.getByRole('button', { name: /^Open Progress/ }).click();
await page.getByRole('button', { name: `Add to ${name}` }).click();
await page.getByLabel('How much').fill('5');
await put(false); // switched off elsewhere while this editor is open
await page.getByRole('button', { name: 'Add', exact: true }).click();
await page.waitForTimeout(1200);
const text = await page.locator('main, #app').first().innerText();
const refused = await page.getByRole('alert').allInnerTexts();
await put(true);
const entries = (await (await fetch(`${base}/v1/groups/${g}/progress`, { headers: auth })).json()).trackers.find((t) => t.name === name)?.entries?.length;
await browser.close();
console.log('message shown:', JSON.stringify(refused));
if (entries !== 0) { console.error('FAILED: an entry was written while the tool was off', entries); process.exit(1); }
if (!refused.length) { console.error('FAILED: the open editor showed no refusal. Page text:', text.slice(0, 300)); process.exit(1); }
console.log('ISO-02 (web client) PASSED');
