// Day profiles on the web, against a RUNNING demo server: make two kinds of day, see what a weekly setting would change, save it.
//   A11Y_CHROME=/path/to/chrome node web/a11y/dayprofiles-check.mjs [http://localhost:8095]
import { chromium } from 'playwright-core';
const base = process.argv[2] ?? 'http://localhost:8095';
const browser = await chromium.launch({ executablePath: process.env.A11Y_CHROME, args: ['--no-sandbox'] });
const page = await (await browser.newContext({ viewport: { width: 420, height: 1000 } })).newPage();
await page.goto(base + '/');
await page.fill('input[type="text"]', 'Jules');
await page.fill('input[type="password"]', 'demo-password-cedar');
await page.keyboard.press('Enter');
await page.waitForTimeout(1500);
await page.goto(`${base}/#/groups/dayprofiles`);
await page.getByLabel('New kind of day').fill('School day');
await page.getByRole('button', { name: 'Add' }).first().click();
await page.getByLabel('New kind of day').fill('Sick day');
await page.getByRole('button', { name: 'Add' }).first().click();
await page.getByLabel('Monday').check();
await page.getByLabel('Tuesday').check();
await page.getByLabel('Wednesday').check();
await page.getByLabel('Thursday').check();
await page.getByLabel('Friday').check();
await page.getByRole('button', { name: 'See what changes' }).click();
await page.getByText('What would change in the next 14 days').waitFor();
await page.getByRole('button', { name: 'Save' }).click();
await page.getByText('School day: Monday, Tuesday').waitFor();
await page.screenshot({ path: `${process.env.SHOTS ?? '/tmp'}/dayprofiles.png`, fullPage: true });
await browser.close();
console.log('DAY PROFILES SCREEN PASSED');
