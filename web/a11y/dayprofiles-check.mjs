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
await page.getByRole('button', { name: 'Save', exact: true }).first().click();
await page.getByText('School day: Monday, Tuesday').waitFor();
// A wake clock exists (made by the drill's caller): set its times for Sick day and see them saved.
await page.getByText('What a kind of day changes').waitFor();
const sickBox = page.locator('fieldset', { has: page.locator('legend', { hasText: 'Sick day' }) }).first();
await sickBox.getByLabel('Time to get up').fill('09:30');
await sickBox.getByRole('button', { name: 'Save' }).click();
await sickBox.getByText('Set for this kind of day.').waitFor();
// Away: add a day away for me and see it listed.
await page.getByLabel('First day', { exact: true }).last().fill('2099-01-05');
await page.getByLabel('Reason (optional, private)').fill('visiting family');
await page.getByRole('button', { name: 'Add', exact: true }).last().click();
await page.getByText('2099-01-05').waitFor();
await page.screenshot({ path: `${process.env.SHOTS ?? '/tmp'}/dayprofiles.png`, fullPage: true });
await browser.close();
console.log('DAY PROFILES SCREEN PASSED');
