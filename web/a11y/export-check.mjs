// Export my data on the web, against a RUNNING demo server: open the screen, look at what it holds, download,
// and check the zip has the files and the manifest. Needs Playwright's Chromium (A11Y_CHROME) and `unzip`.
//   A11Y_CHROME=/path/to/chrome node web/a11y/export-check.mjs [http://localhost:8095]
import { chromium } from 'playwright-core';
import { execFileSync } from 'node:child_process';
import { mkdtempSync, readFileSync } from 'node:fs';
import { tmpdir } from 'node:os';
import path from 'node:path';

const base = process.argv[2] ?? 'http://localhost:8095';
const launch = process.env.A11Y_CHROME ? { executablePath: process.env.A11Y_CHROME, args: ['--no-sandbox'] } : { channel: 'chrome' };
const browser = await chromium.launch(launch);
const page = await (await browser.newContext({ viewport: { width: 420, height: 900 }, acceptDownloads: true })).newPage();
await page.goto(base + '/');
await page.fill('input[type="text"]', 'Jules');
await page.fill('input[type="password"]', 'demo-password-cedar');
await page.keyboard.press('Enter');
await page.waitForTimeout(1500);
await page.goto(`${base}/#/groups/export`);
await page.getByRole('button', { name: 'See what it holds' }).click();
await page.getByText('What it leaves out').waitFor();
if (process.env.SHOTS) await page.screenshot({ path: `${process.env.SHOTS}/export.png`, fullPage: true });
const [download] = await Promise.all([page.waitForEvent('download'), page.getByRole('button', { name: 'Download' }).click()]);
const dir = mkdtempSync(path.join(tmpdir(), 'export-'));
const zip = path.join(dir, 'e.zip');
await download.saveAs(zip);
await page.getByText('The export was saved to your downloads.').waitFor();
await browser.close();
const names = execFileSync('unzip', ['-Z1', zip]).toString().split('\n').filter(Boolean);
for (const want of ['manifest.json', 'index.html', 'README.txt', 'tasks/tasks.csv', 'contacts/contacts.vcf']) {
  if (!names.includes(want)) { console.error(`FAILED: ${want} is not in the zip`, names); process.exit(1); }
}
if (!names.some((n) => n.startsWith('calendars/') && n.endsWith('.ics'))) { console.error('FAILED: no calendar file', names); process.exit(1); }
const manifest = JSON.parse(execFileSync('unzip', ['-p', zip, 'manifest.json']).toString());
console.log('zip files:', names.length, '| manifest lists', manifest.files.length, '| tasks', manifest.counts.tasks, '| calendars', manifest.counts.calendars, '| contacts', manifest.counts.contacts);
console.log('EXPORT SCREEN PASSED');
