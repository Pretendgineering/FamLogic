// Walks the main web screens of a RUNNING demo server as Jules at a phone width and a desktop width and
// reports anything that runs out of the screen sideways (a long name or an unbroken string that does not
// wrap). Parts that scroll on purpose, such as the Tasks tab bar, are listed in `scrollsOnPurpose`.
//
//   node web/a11y/overflow-check.mjs [http://localhost:8095]      (needs Playwright; pass SHOTS=dir to keep pictures)
//
// Exit 1 when something overflows. Pair it with tools/ops/demo-stress.py, which fills the demo with long names.
import { chromium } from 'playwright-core';

const base = process.argv[2] ?? 'http://localhost:8095';
const routes = ['home', 'calendar', 'tasks', 'groups', 'groups/people', 'groups/meals', 'groups/recipes', 'groups/profiles', 'groups/contacts', 'groups/tools', 'groups/pantry', 'feed', 'board'];
const scrollsOnPurpose = ['tasks'];
const sizes = { phone: { width: 360, height: 780 }, desktop: { width: 1280, height: 860 } };

const browser = await chromium.launch(process.env.A11Y_CHROME ? { executablePath: process.env.A11Y_CHROME, args: ['--no-sandbox'] } : { channel: 'chrome' });
const bad = [];
for (const [kind, viewport] of Object.entries(sizes)) {
  const page = await (await browser.newContext({ viewport })).newPage();
  await page.goto(base + '/');
  await page.fill('input[type="text"]', 'Jules');
  await page.fill('input[type="password"]', 'demo-password-cedar');
  await page.keyboard.press('Enter');
  await page.waitForTimeout(1800);
  for (const route of routes) {
    await page.goto(`${base}/#/${route}`);
    await page.waitForTimeout(1100);
    const found = await page.evaluate(() => {
      const width = document.documentElement.clientWidth;
      const out = [];
      for (const el of document.querySelectorAll('main *, #app *')) {
        const r = el.getBoundingClientRect();
        if (r.width && r.right > width + 1 && getComputedStyle(el).position !== 'fixed') {
          out.push(`${el.tagName.toLowerCase()} "${(el.textContent || '').trim().slice(0, 40)}" ends at ${Math.round(r.right)} of ${width}`);
          if (out.length >= 3) break;
        }
      }
      return out;
    });
    if (found.length && !scrollsOnPurpose.includes(route)) bad.push(`${kind} #/${route}: ${found.join(' | ')}`);
    if (process.env.SHOTS) await page.screenshot({ path: `${process.env.SHOTS}/${kind}-${route.replace('/', '-')}.png`, fullPage: true });
  }
}
await browser.close();
console.log(bad.length ? bad.join('\n') : 'nothing runs out of the screen sideways');
process.exit(bad.length ? 1 : 0);
