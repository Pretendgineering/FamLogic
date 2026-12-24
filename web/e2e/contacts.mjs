// Browser checks for Contacts (under Groups): list, a personal contact, the
// duplicate warning, notes shown only to their writer, and a vCard preview before
// anything is imported. The API is mocked in memory. Set SHOTS to save pictures.
import { createServer } from 'node:http';
import { readFileSync, existsSync, mkdirSync } from 'node:fs';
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
const shots = process.env.SHOTS;
if (shots) mkdirSync(shots, { recursive: true });
const launch = process.env.A11Y_CHROME ? { executablePath: process.env.A11Y_CHROME } : { channel: 'chrome' };
const browser = await chromium.launch({ ...launch, args: ['--no-sandbox'] });


let seq = 0;
const contact = (o) => ({ id: `c${++seq}`, revision: 1, name: '', nickname: '', organization: '', title: '', relationship: '', emergency: false, preferred: '', birthday: '', member: '', details: [], links: [], shared: true, audience: { kind: 'everyone' }, owner: 'm3', notes: '', hasNotes: false, ...o });
const ctx = await browser.newContext({ viewport: { width: 390, height: 1100 }, deviceScaleFactor: 2 });
const page = await ctx.newPage();
const db = [
  contact({ name: 'Dr Okafor', relationship: 'Vet', organization: 'Cedar Vets', emergency: true, details: [{ id: 'd1', kind: 'phone', label: 'Work', value: '+1 555 010 0100' }], links: ['p4'], owner: 'm3', hasNotes: true }),
  contact({ name: 'Sam the sitter', shared: false, audience: { kind: 'private' }, owner: 'm1', notes: 'Likes tea', hasNotes: true, details: [{ id: 'd2', kind: 'phone', label: '', value: '555 0111' }] }),
];
const calls = [];
await page.addInitScript(() => localStorage.setItem('famlogic.session', JSON.stringify({ token: 't', deviceId: 'd', accountId: 'a' })));
await page.route('**/v1/**', (route) => {
  const req = route.request();
  const u = new URL(req.url());
  const json = (b, status = 200) => route.fulfill({ status, contentType: 'application/json', body: JSON.stringify(b) });
  let body = {};
  try { body = req.method() === 'GET' || req.method() === 'DELETE' ? {} : req.postDataJSON?.() ?? {}; } catch { body = {}; } // an upload is not JSON
  const p = u.pathname;
  if (p === '/v1/me') return json({ accountId: 'a', username: 'robin', deviceId: 'd' });
  if (p === '/v1/groups') return json({ groups: [{ groupId: 'g1', groupName: 'Cedar', membershipId: 'm1', displayName: 'Robin', isGroupAdmin: true, archived: false, suspended: false, deletionState: '' }] });
  if (p === '/v1/unread') return json({ counts: {} });
  if (p.endsWith('/open')) return route.fulfill({ status: 204 });
  if (p.endsWith('/changes')) return json({ changes: [], next: 0 });
  if (p === '/v1/groups/g1/home') return json({ version: 1, columns: 4, pageRows: 6, managed: false, items: [] });
  if (p === '/v1/groups/g1/home/starters') return route.abort();
  if (p === '/v1/groups/g1/members') return json({ members: [{ membershipId: 'm1', displayName: 'Robin', isGroupAdmin: true, suspended: false, preset: 'adult' }] });
  if (p === '/v1/groups/g1/presets') return json({ presets: [] });
  if (p === '/v1/groups/g1/invitations') return json({ invitations: [] });
  if (p === '/v1/groups/g1/profiles') return json({ profiles: [{ id: 'p4', revision: 1, name: 'Rex', preferredName: '', pronouns: '', birthday: '', emoji: '', color: '', member: '', species: 'Dog', memorial: false, mine: false, createdAt: '2026-01-01T00:00:00Z', updatedAt: '2026-01-01T00:00:00Z' }] });
  if (p === '/v1/groups/g1/contacts' && req.method() === 'GET') return json({ contacts: db });
  if (p === '/v1/groups/g1/contacts' && req.method() === 'POST') {
    calls.push(`create ${body.name} confirm=${!!body.confirm} shared=${!!body.shared}`);
    calls.push(`emoji ${body.emoji ?? 'none'}`);
    const same = db.filter((c) => c.name.toLowerCase() === body.name.toLowerCase());
    if (same.length && !body.confirm) return json({ error: 'a contact like this is already visible', similar: same.map((c) => ({ ...c, notes: '' })) }, 409);
    const c = contact({ name: body.name, shared: !!body.shared, owner: 'm1', notes: body.notes ?? '', hasNotes: !!body.notes, details: (body.details ?? []).map((d, i) => ({ ...d, id: `x${i}` })) });
    db.push(c);
    return json(c, 201);
  }
  if (p === '/v1/groups/g1/contacts-import/preview') {
    return json({ items: [{ contact: { name: 'Pat Lee', changeId: '' }, similar: [] }, { contact: { name: 'Dr Okafor', changeId: '' }, similar: [{ ...db[0], notes: '' }] }] });
  }
  if (p === '/v1/groups/g1/contacts-import') {
    calls.push(`import ${body.picks.join(',')}`);
    for (const i of body.picks) db.push(contact({ name: ['Pat Lee', 'Dr Okafor'][i], owner: 'm1', shared: !!body.shared }));
    return json({ added: body.picks.map((i) => db[db.length - 1]), skipped: [] });
  }
  if (p === '/v1/groups/g1/blobs' && req.method() === 'POST') { calls.push('upload'); return json({ id: 'blob1', purpose: 'profile_photo', contentType: 'image/jpeg', name: 'photo.jpg', size: 100 }, 201); }
  const ph = p.match(/^\/v1\/groups\/g1\/contacts\/([^/]+)\/photo$/);
  if (ph && req.method() === 'PUT') {
    const c = db.find((x) => x.id === ph[1]);
    calls.push(`photo ${body.blobId}`);
    c.photo = body.blobId || undefined; c.photoRevision = (c.photoRevision ?? 0) + 1; c.revision++;
    return json(c);
  }
  const m = p.match(/^\/v1\/groups\/g1\/contacts\/([^/]+)(\/vcard)?$/);
  if (m && m[2]) return route.fulfill({ status: 200, contentType: 'text/vcard', body: 'BEGIN:VCARD\r\nFN:x\r\nEND:VCARD\r\n' });
  if (m && req.method() === 'DELETE') { db.splice(db.findIndex((c) => c.id === m[1]), 1); return route.fulfill({ status: 204 }); }
  return route.fulfill({ status: 404, contentType: 'application/json', body: '{"error":"not mocked"}' });
});
await page.goto(base + '#/groups/contacts');
const box = page.locator('section.card:has(h2:text("Contacts"))');
await box.waitFor();
const shot = async (name) => { if (shots) await box.screenshot({ path: path.join(shots, name + '.png') }); };

await box.locator('.person').first().waitFor();
check((await box.locator('.person .name').allInnerTexts()).join() === 'Dr Okafor,Sam the sitter', 'the list was wrong');
check((await box.locator('.person', { hasText: 'Sam' }).innerText()).includes('Only you'), 'a personal contact was not marked');
check((await box.locator('.person', { hasText: 'Okafor' }).innerText()).includes('Emergency'), 'emergency was not marked');
await shot('contacts-list-phone');
// Reading someone else's contact shows no notes and a call link.
await box.locator('.person', { hasText: 'Okafor' }).click();
await box.locator('dl').waitFor();
check((await box.locator('dl').innerText()).includes('Rex'), 'the linked pet was not named');
check((await box.locator('dl').innerText()).includes('My notes') === false, 'notes of another person showed');
check((await box.locator('a[href^="tel:"]').getAttribute('href')) === 'tel:+15550100100', 'no call link');
await box.locator('button:has-text("All contacts")').click();
await box.locator('.person', { hasText: 'Sam' }).click();
check((await box.locator('dl').innerText()).includes('Likes tea'), 'my own notes were hidden');
await shot('contact-detail-phone');
// A photo: choose, crop, keep, take it off. It is kept at once, apart from Save.
await box.getByRole('button', { name: 'Change', exact: true }).click();
const pdlg = page.locator('dialog[open]');
await pdlg.locator('input[type=file]').setInputFiles({ name: 'sam.png', mimeType: 'image/png', buffer: Buffer.from('iVBORw0KGgoAAAANSUhEUgAAAEAAAAAwCAIAAAAuKetIAAAAZElEQVR4nO3PUQkAIBTAwJfTTAYzliH8OITBAtxm7fN1wwUNaEEDWtCAFjSgBQ1oQQNa0IAWNKAFDWhBA1rQgBY0oAUNaEEDWtCAFjSgBQ1oQQNa0IAWNKAFDWhBA1rQgBY8dgEbrCktpP2nuQAAAABJRU5ErkJggg==', 'base64') });
await pdlg.getByRole('button', { name: 'Use this photo' }).waitFor();
await pdlg.getByRole('button', { name: 'Use this photo' }).click();
await pdlg.getByRole('button', { name: 'Remove photo' }).waitFor();
check(calls.includes('upload') && calls.includes('photo blob1'), `calls: ${calls}`);
await shot('contact-photo-phone');
await pdlg.getByRole('button', { name: 'Remove photo' }).click();
await pdlg.getByRole('button', { name: 'Add a photo' }).waitFor();
check(calls.includes('photo '), `calls: ${calls}`);
await pdlg.getByRole('button', { name: 'Cancel' }).click();
await box.locator('button:has-text("All contacts")').click();
// A duplicate asks first.
await box.locator('button:has-text("New contact")').click();
await page.waitForSelector('dialog[open]');
await page.fill('dialog[open] input[maxlength="100"]', 'dr okafor');
await page.click('dialog[open] button:has-text("Save")');
await page.waitForSelector('dialog[open] >> text=Add anyway');
check((await page.locator('dialog[open]').innerText()).includes('Notes are never combined'), 'the duplicate warning was missing');
await shot('contact-duplicate-phone');
await page.click('dialog[open] button:has-text("Go back")');
await page.fill('dialog[open] input[maxlength="100"]', 'Mo the neighbour');
await page.fill('dialog[open] label:has-text("Icon") input', '🔧');
await page.click('dialog[open] button:has-text("Save")');
await page.waitForSelector('dialog[open]', { state: 'detached' });
check(calls.some((c) => c.startsWith('create Mo the neighbour confirm=false shared=false')), `calls: ${calls}`);
check(calls.includes('emoji 🔧'), `the picture was not sent: ${calls}`);
await box.locator('button:has-text("All contacts")').click();
// Import previews first and leaves duplicates unticked.
await box.locator('button:has-text("Import vCard")').click();
await page.setInputFiles('dialog[open] input[type=file]', { name: 'c.vcf', mimeType: 'text/vcard', buffer: Buffer.from('BEGIN:VCARD\r\nFN:Pat Lee\r\nEND:VCARD') });
await page.waitForSelector('dialog[open] ul[aria-label="Contacts in the file"]');
const ticks = await page.locator('dialog[open] ul input[type=checkbox]').evaluateAll((l) => l.map((x) => x.checked));
check(ticks.join() === 'true,false', `ticks were ${ticks}`);
check(calls.every((c) => !c.startsWith('import')), 'something was added before the choice');
await shot('contact-import-phone');
await page.click('dialog[open] button:has-text("Add 1")');
await page.waitForSelector('dialog[open] >> text=Added 1');
check(calls.includes('import 0'), `import calls: ${calls}`);

await browser.close();
server.close();
if (failures.length) {
  console.error(`${failures.length} Contacts problems:\n` + failures.join('\n'));
  process.exit(1);
}
console.log('Contacts checks passed: list, personal tag, notes only for the writer, call link, duplicate warning, import preview');
