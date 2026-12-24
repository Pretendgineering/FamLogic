// Browser checks for Chat: the channel and a direct conversation, sending, the plain sealed-not-end-to-end statement,
// and supervision shown to everyone with a guardian read-only. The API is mocked in memory.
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
const ctx = await browser.newContext({ viewport: { width: 390, height: 1600 } });
const page = await ctx.newPage();
const calls = [];
let supervised = false;
const convs = () => [
  { id: 'c1', kind: 'channel', title: 'Everyone', participants: [{ membershipId: 'm1', name: 'Robin' }, { membershipId: 'm2', name: 'Casey' }], mine: true, viaSupervision: false, supervised, supervisedBy: supervised ? ['Robin'] : [], createdAt: '', lastAt: '', unread: 2 },
  { id: 'c2', kind: 'direct', title: '', participants: [{ membershipId: 'm2', name: 'Casey' }, { membershipId: 'm3', name: 'Sam' }], mine: false, viaSupervision: true, supervised: true, supervisedBy: ['Robin'], createdAt: '', lastAt: '' },
];
let blockedNow = false;
let schedNow = null;
let pinNow = false;
let log = [{ id: 'x1', senderId: 'm2', sender: 'Casey', kind: 'message', text: 'Pizza tonight?', sentAt: '2026-12-23T10:00:00.000Z', mine: false }];
await page.addInitScript(() => {
  // A recorder that stops with a few bytes, so the recording flow can be checked without a microphone.
  navigator.mediaDevices.getUserMedia = async () => ({ getTracks: () => [{ stop() {} }] });
  window.MediaRecorder = class {
    constructor() { this.mimeType = 'audio/webm'; this.state = 'inactive'; }
    start() { this.state = 'recording'; }
    stop() { this.state = 'inactive'; this.ondataavailable?.({ data: new Blob([new Uint8Array([0x1a, 0x45, 0xdf, 0xa3, 1, 2, 3])], { type: 'audio/webm' }) }); this.onstop?.(); }
  };
});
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
  if (u.pathname === '/v1/groups/g1/members') return json({ members: ['Robin', 'Casey', 'Sam'].map((n, i) => ({ membershipId: 'm' + (i + 1), displayName: n, isGroupAdmin: i === 0, suspended: false, preset: n === 'Casey' ? 'younger_child' : 'adult' })) });
  if (u.pathname === '/v1/groups/g1/members/m1/permissions') return json({ summary: [], entries: [{ area: 'chat', action: 'view', allowed: true, source: 'preset' }, { area: 'chat', action: 'moderate', allowed: true, source: 'preset' }] });
  if (u.pathname === '/v1/groups/g1/chat/conversations' && req.method() === 'GET') return json({ conversations: convs() });
  if (u.pathname === '/v1/groups/g1/chat/conversations') { const b = req.postDataJSON(); calls.push(`START ${b.with.join(',')}`); return json({ ...convs()[0], id: 'c3', kind: 'direct' }, 201); }
  if (u.pathname === '/v1/groups/g1/chat/conversations/c1/messages' && req.method() === 'GET') return json({ messages: [...log].reverse() });
  if (u.pathname === '/v1/groups/g1/chat/conversations/c2/messages') return json({ messages: [{ id: 'y1', senderId: 'm3', sender: 'Sam', kind: 'message', text: 'Seen only by supervision', sentAt: '2026-12-23T10:05:00.000Z', mine: false }] });
  if (u.pathname === '/v1/groups/g1/blobs') { calls.push(`UPLOAD ${u.searchParams.get('purpose')} ${u.searchParams.get('name')}`); return json({ id: 'blob_a1', purpose: 'chat', contentType: 'image/png', name: 'lake.png', size: 4, sha256: 'x', state: 'pending', createdAt: new Date().toISOString() }, 201); }
  if (u.pathname === '/v1/groups/g1/chat/conversations/c1/messages') { const b = req.postDataJSON(); calls.push(`SEND ${b.text}${(b.attachmentIds ?? []).map((i) => ' +' + i).join('')}`); log.push({ id: log.length === 1 ? 'x2' : 'y' + log.length, senderId: 'm1', sender: 'Robin', kind: 'message', text: b.text, sentAt: new Date().toISOString(), mine: true, ...(b.text === '' && (b.attachmentIds ?? []).length > 0 ? { attachments: [{ id: 'au1', name: 'Voice message.webm', contentType: 'audio/webm', size: 7 }] } : {}) }); return json(log[log.length - 1], 201); }
  if (u.pathname === '/v1/groups/g1/chat/conversations/c1/polls' && req.method() === 'POST') { const b = req.postDataJSON(); calls.push(`ASKPOLL ${b.question} ${b.options.length}${b.anonymous ? ' anonymous' : ''}`); const m = { id: 'pl1', senderId: 'm1', sender: 'Robin', kind: 'poll', text: b.question, sentAt: new Date().toISOString(), mine: true }; log.push(m); return json({ message: m, poll: { id: 'p1', question: b.question, options: [] } }, 201); }
  if (u.pathname === '/v1/groups/g1/polls') { return json({ polls: log.some((x) => x.id === 'pl1') ? [{ id: 'p1', revision: 1, hostKind: 'chat', hostId: 'pl1', owner: 'm1', question: 'Lunch?', multiple: false, anonymous: true, results: 'after_vote', allowAdd: false, closed: false, created: new Date().toISOString(), voted: false, myChoices: [], resultsVisible: false, canVote: true, canClose: true, sentTo: [], options: [{ id: 'o1', text: 'Pizza' }, { id: 'o2', text: 'Tacos' }] }] : [], canMake: true }); }
  if (u.pathname.endsWith('/attachments/au1')) { calls.push('PLAY'); return route.fulfill({ status: 200, contentType: 'audio/webm', body: Buffer.from([0x1a, 0x45, 0xdf, 0xa3, 1, 2, 3]) }); }
  if (u.pathname === '/v1/groups/g1/chat/messages/x2' && req.method() === 'PATCH') { const b = req.postDataJSON(); calls.push(`EDIT ${b.text}`); const m = log.find((x) => x.id === 'x2'); m.text = b.text; m.edited = true; return json(m); }
  if (u.pathname === '/v1/groups/g1/chat/messages/x2' && req.method() === 'DELETE') { calls.push(`DELETE ${u.searchParams.get('scope')}`); const m = log.find((x) => x.id === 'x2'); if (u.searchParams.get('scope') === 'everyone') { m.deleted = true; m.text = ''; } else log = log.filter((x) => x.id !== 'x2'); return route.fulfill({ status: 204 }); }
  if (u.pathname === '/v1/groups/g1/chat/messages/x2/versions') return json({ versions: [{ text: 'Yes please', replacedAt: new Date().toISOString() }] });
  if (u.pathname === '/v1/groups/g1/chat/messages/x2/reactions') { const b = req.postDataJSON(); calls.push(`REACT ${b.emoji} ${b.active}`); const m = log.find((x) => x.id === 'x2'); m.reactions = b.active ? [{ emoji: b.emoji, count: 1, mine: true }] : []; return json(m); }
  if (u.pathname.endsWith('/read')) { calls.push('READ'); return route.fulfill({ status: 204 }); }
  if (u.pathname === '/v1/groups/g1/chat/messages/x1/report') { const b = req.postDataJSON(); calls.push(`REPORT ${b.reason}`); return json({ id: 'r9', messageId: 'x1', conversation: 'channel', reporter: 'Robin', reason: b.reason, createdAt: new Date().toISOString(), state: 'open', resolvedBy: '', resolvedAt: '' }, 201); }
  if (u.pathname === '/v1/groups/g1/chat/reports') return json({ reports: [{ id: 'r1', messageId: 'x9', conversation: 'channel', reporter: 'Sam', reason: 'It was rude', createdAt: new Date().toISOString(), state: 'open', resolvedBy: '', resolvedAt: '' }] });
  if (u.pathname === '/v1/groups/g1/chat/reports/r1') return json({ report: { id: 'r1', messageId: 'x9', conversation: 'channel', reporter: 'Sam', reason: 'It was rude', createdAt: '', state: 'open', resolvedBy: '', resolvedAt: '' }, sender: 'Casey', sentAt: new Date().toISOString(), text: 'the reported words', deleted: false, held: true, versions: [{ text: 'older words', replacedAt: new Date().toISOString() }], reads: [{ reviewer: 'Robin', at: new Date().toISOString() }] });
  if (u.pathname === '/v1/groups/g1/chat/reports/r1/resolve') { const b = req.postDataJSON(); calls.push(`RESOLVE ${b.remove}`); return json({ id: 'r1', messageId: 'x9', conversation: 'channel', reporter: 'Sam', reason: 'It was rude', createdAt: '', state: b.remove ? 'removed' : 'dismissed', resolvedBy: 'Robin', resolvedAt: '' }); }
  if (u.pathname === '/v1/groups/g1/chat/conversations/c1/pins') return json({ pins: pinNow ? [{ id: 'pin1', message: log[0], shared: true, pinnedBy: 'Robin', createdAt: new Date().toISOString() }] : [] });
  if (u.pathname === '/v1/groups/g1/chat/pins') { const b = req.postDataJSON(); pinNow = true; calls.push(`PIN ${b.messageId} ${b.shared}${b.expiresAt ? ' expires' : ''}`); return json({ id: 'pin1' }, 201); }
  if (u.pathname === '/v1/groups/g1/chat/pins/pin1') { pinNow = false; calls.push('UNPIN'); return route.fulfill({ status: 204 }); }
  if (u.pathname === '/v1/groups/g1/chat/scheduled') { if (req.method() === 'POST') { const b = req.postDataJSON(); schedNow = { id: 'sch1', conversationId: b.conversationId, text: b.text, sendAt: b.sendAt, state: 'pending', ...(b.repeat ? { repeat: b.repeat } : {}) }; calls.push(`SCHEDULE ${b.text}${b.repeat ? ' REPEAT ' + b.repeat : ''}`); return json(schedNow, 201); } return json({ scheduled: schedNow ? [schedNow] : [] }); }
  if (u.pathname === '/v1/groups/g1/chat/scheduled/sch1') { calls.push(req.method() === 'DELETE' ? 'SCHEDCANCEL' : 'SCHEDEDIT'); if (req.method() === 'DELETE') schedNow = null; return route.fulfill({ status: 204 }); }
  if (u.pathname === '/v1/groups/g1/chat/settings') { if (req.method() === 'PUT') { const b = req.postDataJSON(); calls.push(`WINDOWS ${b.editMinutes} ${b.deleteMinutes}`); return json(b); } return json({ editMinutes: 30, deleteMinutes: 1440 }); }
  if (u.pathname === '/v1/groups/g1/chat/file-kinds') return json({ members: [{ membershipId: 'm2', name: 'Casey', images: true, pdfs: true }] });
  if (u.pathname.startsWith('/v1/groups/g1/chat/file-kinds/')) { const b = req.postDataJSON(); calls.push(`KINDS ${u.pathname.split('/').pop()} ${b.images} ${b.pdfs}`); return route.fulfill({ status: 204 }); }
  if (u.pathname === '/v1/groups/g1/chat/blocks') return json({ blocked: blockedNow ? [{ membershipId: 'm2', name: 'Casey' }] : [] });
  if (u.pathname === '/v1/groups/g1/chat/blocks/m2') { const b = req.postDataJSON(); blockedNow = b.blocked; calls.push(`BLOCK ${b.blocked}`); return route.fulfill({ status: 204 }); }
  if (u.pathname === '/v1/groups/g1/chat/moderators') return json({ moderators: [{ membershipId: 'm1', name: 'Robin' }] });
  if (u.pathname.startsWith('/v1/groups/g1/chat/moderators/')) { const b = req.postDataJSON(); calls.push(`MODERATOR ${u.pathname.split('/').pop()} ${b.reviewer}`); return route.fulfill({ status: 204 }); }
  if (u.pathname === '/v1/groups/g1/chat/supervision' && req.method() === 'GET') return json({ mine: supervised ? [{ id: 's1', supervised: { membershipId: 'm2', name: 'Casey' }, guardian: { membershipId: 'm1', name: 'Robin' }, startAt: '', endAt: '' }] : [], of: [] });
  if (u.pathname === '/v1/groups/g1/chat/supervision/m2') { const b = req.postDataJSON(); calls.push(`SUPERVISE ${b.supervised}`); supervised = b.supervised; return json({ id: 's1', supervised: { membershipId: 'm2', name: 'Casey' }, guardian: { membershipId: 'm1', name: 'Robin' }, startAt: '', endAt: '' }); }
  return route.fulfill({ status: 404, contentType: 'application/json', body: '{"error":"not found"}' });
});
await page.goto(base + '#/groups/chat');
await page.waitForSelector('text=Pizza tonight?');
check(calls.includes('READ'), 'opening a conversation marks it read');
const text = async () => page.locator('body').innerText();
check((await text()).includes('not end-to-end encrypted') && (await text()).includes('can read private conversations'), 'the screen says plainly that messages are sealed but not end-to-end encrypted');
await page.getByRole('textbox', { name: 'Message' }).fill('Yes please');
await page.getByRole('button', { name: 'Send' }).click();
await page.waitForSelector('text=Yes please');
check(calls.includes('SEND Yes please'), 'a message was sent');
check((await text()).includes('cleaned of their location, time and camera details'), 'the form says pictures are cleaned');
await page.setInputFiles('input[type=file]', { name: 'lake.png', mimeType: 'image/png', buffer: Buffer.from([1, 2, 3, 4]) });
await page.getByRole('button', { name: 'Remove lake.png' }).waitFor();
await page.getByRole('textbox', { name: 'Message' }).fill('Look');
await page.getByRole('button', { name: 'Send' }).click();
await page.waitForSelector('text=Look');
check(calls.includes('UPLOAD chat lake.png') && calls.includes('SEND Look +blob_a1'), 'the file is uploaded for chat and sent with the message: ' + calls.join('|'));
check((await text()).includes('FamLogic does not turn it into text'), 'the form explains voice messages');
await page.getByRole('button', { name: 'Record a voice message' }).click();
await page.getByRole('button', { name: 'Stop' }).click();
await page.getByRole('button', { name: 'Remove Voice message.webm' }).waitFor();
check(await page.locator('audio[aria-label^="Your recording"]').count() === 1, 'a recording can be listened to before it is sent');
await page.getByRole('textbox', { name: 'Message' }).fill('');
await page.getByRole('button', { name: 'Send' }).click();
await page.waitForFunction(() => !document.body.innerText.includes('Remove Voice message.webm'));
check(calls.includes('UPLOAD chat Voice message.webm') && calls.some((c) => c === 'SEND  +blob_a1'), 'the recording is uploaded for chat and sent alone: ' + calls.join('|'));
await page.getByRole('button', { name: /^Play voice message from you/ }).click();
await page.locator('audio[aria-label^="Voice message from"]').waitFor();
check(calls.includes('PLAY'), 'a voice message is fetched and played in the page');
await page.getByRole('button', { name: 'Ask a poll' }).click();
await page.getByRole('textbox', { name: 'Question' }).fill('Lunch?');
await page.getByRole('textbox', { name: 'Option 1' }).fill('Pizza');
await page.getByRole('textbox', { name: 'Option 2' }).fill('Tacos');
await page.getByLabel('Nobody sees who voted for what').check();
check((await text()).includes('Someone who joins later does not see it'), 'the poll form says who can see it');
await page.getByRole('button', { name: 'Ask the poll' }).click();
await page.waitForSelector('text=Poll asked.');
check(calls.includes('ASKPOLL Lunch? 2 anonymous'), 'a poll was asked in the conversation: ' + calls.join('|'));
await page.getByRole('radio', { name: /Pizza/ }).first().waitFor();
check(await page.getByRole('article', { name: 'Poll: Lunch?' }).count() === 1, 'the poll appears under its message and is voted on there');
check(await page.getByRole('button', { name: 'Make a poll' }).count() === 0, 'the poll list inside a conversation does not offer a second way to make a poll');
const yes = page.getByRole('listitem').filter({ hasText: 'Yes please' });
await yes.getByRole('button', { name: 'React with Thumbs up' }).click();
await page.waitForSelector('button[aria-pressed="true"]');
check(calls.includes('REACT \u{1F44D} true'), 'a reaction was sent: ' + calls.join('|'));
await yes.getByRole('button', { name: 'Edit', exact: true }).click();
await page.getByRole('textbox', { name: 'Edit message' }).fill('Yes, at seven');
await page.getByRole('button', { name: 'Save', exact: true }).click();
await page.waitForSelector('text=Yes, at seven');
check(calls.includes('EDIT Yes, at seven'), 'an edit was sent');
check((await text()).includes('(Edited)'), 'an edited message is labelled Edited');
await page.getByRole('button', { name: 'Show earlier versions' }).click();
await page.waitForSelector('text=replaced');
await page.getByRole('listitem').filter({ hasText: 'Yes, at seven' }).getByRole('button', { name: 'Delete', exact: true }).click();
check((await text()).includes('kept for 30 days in case it is reported') && (await text()).includes('Nobody can read it in that time'), 'the delete dialog says how long the text is kept and who can read it');
check((await text()).includes('hides the message from your own view only'), 'and what deleting for me does');
await page.getByRole('button', { name: 'Delete for everyone' }).click();
await page.waitForSelector('text=This message was deleted.');
check(calls.includes('DELETE everyone'), 'deleted for everyone leaves a placeholder');
const casey = page.getByRole('listitem').filter({ hasText: 'Pizza tonight?' });
await casey.getByRole('button', { name: 'Report', exact: true }).click();
check((await text()).includes('Robin is chosen to review reports and will see your reason and this one message'), 'the report form names who will see it');
await page.getByRole('textbox', { name: 'Why are you reporting it' }).fill('Not kind');
await page.getByRole('button', { name: 'Send report' }).click();
await page.waitForSelector('text=Reported. Only the people chosen to review reports will see it.');
check(calls.includes('REPORT Not kind'), 'a report was sent');
await page.getByRole('textbox', { name: 'Message' }).fill('Happy birthday');
await page.getByLabel('Send later (optional)').fill('2027-01-05T08:00');
check((await text()).includes('if the people who would receive it have changed'), 'scheduling explains the check at delivery');
await page.getByRole('combobox', { name: /^Repeat/ }).selectOption('weekly');
check((await text()).includes('A repeating message cannot carry files'), 'a repeat explains it cannot carry files');
await page.getByRole('button', { name: 'Schedule', exact: true }).click();
await page.waitForSelector('text=Scheduled messages');
check(calls.includes('SCHEDULE Happy birthday REPEAT weekly') && (await text()).includes('Waiting for its time') && (await text()).includes('Every week'), 'a repeating message was scheduled and listed with its repeat');
await page.getByRole('button', { name: 'Cancel this message' }).click();
await page.waitForFunction(() => !document.body.innerText.includes('Waiting for its time'));
check(calls.includes('SCHEDCANCEL'), 'cancelling was sent');
const pizza = page.getByRole('listitem').filter({ hasText: 'Pizza tonight?' });
await pizza.getByRole('button', { name: 'Make a task or event' }).click();
await page.getByRole('heading', { name: 'Make a task or event' }).waitFor();
check((await page.getByLabel('Say it in your own words').inputValue()) === 'Pizza tonight?', 'the message text is the starting line of the quick add dialog');
await page.keyboard.press('Escape');
await pizza.getByRole('button', { name: 'Pin', exact: true }).click();
await page.getByRole('spinbutton', { name: 'Keep it pinned' }).fill('3');
await page.getByRole('button', { name: 'Pin for everyone' }).click();
await page.waitForSelector('section[aria-label="Pinned messages"]');
check(calls.includes('PIN x1 true expires'), 'a pin for everyone with an end was sent: ' + calls.join('|'));
check((await text()).includes('For everyone'), 'the pinned list says who sees it');
await page.getByRole('button', { name: 'Unpin' }).click();
await page.waitForFunction(() => !document.querySelector('section[aria-label="Pinned messages"]'));
check(calls.includes('UNPIN'), 'unpinning was sent');
await page.getByRole('button', { name: 'Block Casey' }).click();
await page.waitForSelector('text=People you blocked');
check(calls.includes('BLOCK true') && (await text()).includes('they are not told'), 'blocking is sent and says the person is not told');
await page.getByRole('button', { name: 'Unblock' }).click();
await page.waitForSelector('button:has-text("Block Casey")');
check(calls.includes('BLOCK false'), 'unblocking is sent');
await page.getByRole('button', { name: 'Review', exact: true }).click();
await page.waitForSelector('text=the reported words');
check((await text()).includes('older words') && (await text()).includes('Opened by: Robin'), 'a review shows the message, its earlier text and who has looked');
await page.getByRole('button', { name: 'Remove for everyone' }).click();
await page.waitForSelector('text=Removed for everyone.');
check(calls.includes('RESOLVE true'), 'a reviewer removed the message');
await page.locator('section.card').filter({ has: page.getByRole('heading', { name: 'Who reviews reports' }) }).getByLabel('Casey').check();
check(calls.includes('MODERATOR m2 true'), 'a Group Admin chose a reviewer: ' + calls.join('|'));
await page.getByRole('button', { name: /Casey, Sam/ }).click();
await page.waitForSelector('text=Seen only by supervision');
check((await text()).includes('You can read this only through Chat Supervision. You cannot write in it.'), 'a guardian reading through supervision is told it is read only');
check((await page.getByRole('textbox', { name: 'Message' }).count()) === 0, 'there is no box to write in a conversation read only through supervision');
check((await text()).includes('Casey (Younger Child, not supervised)'), 'a Younger Child who is not supervised is flagged next to Turn on');
await page.getByLabel('Minutes to edit a message').fill('10');
await page.getByRole('button', { name: 'Save windows' }).click();
await page.waitForSelector('text=Saved.');
check(calls.includes('WINDOWS 10 1440'), 'the edit window was saved: ' + calls.join('|'));
await page.getByRole('checkbox', { name: 'PDFs' }).uncheck();
await page.waitForFunction(() => document.body.innerText.includes('Saved.'));
check(calls.includes('KINDS m2 true false'), 'a member was limited to pictures');
await page.getByRole('button', { name: 'Turn on for Casey' }).click();
await page.waitForSelector('text=Supervision is on.');
check(calls.includes('SUPERVISE true'), 'supervision was turned on');
await page.getByRole('button', { name: /Everyone/ }).click();
await page.waitForSelector('text=Chat Supervision is on here. Robin can read messages and polls sent while it is on.');
await ctx.close();
await browser.close();
server.close();
if (failures.length) { console.error('Chat checks failed:\n' + failures.join('\n')); process.exit(1); }
console.log('Chat checks passed: sealed statement, send, read-only supervision, supervision shown to everyone');
