// Tests for web/chatsync.js. Run with `node --test webtest/*.test.js` (go test runs them too).
"use strict";
const test = require("node:test");
const assert = require("node:assert");
const path = require("node:path");
const ChatSync = require(path.join(__dirname, "..", "web", "chatsync.js"));

const ids = (ms) => ms.map((m) => m.id);
const later = () => new Promise((r) => setTimeout(r, 5));

test("merge keeps each message once, in id order", () => {
  const have = [{ id: 100 }, { id: 101 }];
  assert.deepStrictEqual(ids(ChatSync.merge(have, [{ id: 101 }, { id: 102 }])), [100, 101, 102]);
  // A message that arrived out of order (a send's answer before a poll's) still sorts.
  assert.deepStrictEqual(ids(ChatSync.merge([{ id: 100 }, { id: 102 }], [{ id: 101 }])), [100, 101, 102]);
});

test("merge keeps alike messages with different ids (saying something twice is allowed)", () => {
  const out = ChatSync.merge([{ id: 1, text: "ok" }], [{ id: 2, text: "ok" }]);
  assert.deepStrictEqual(out.map((m) => m.text), ["ok", "ok"]);
});

test("merge takes the fresher copy of a message", () => {
  const out = ChatSync.merge([{ id: 1, reactions: {} }], [{ id: 1, reactions: { heart: ["a"] } }]);
  assert.deepStrictEqual(out, [{ id: 1, reactions: { heart: ["a"] } }]);
});

// The reported web race: the timer's poll and a send's poll overlap, both ask for messages
// after 100, and both append 101. Wired as app.js wires pollThread, with a stand-in server.
function chat(server) {
  const state = { open: "a", msgs: [{ id: 100 }], fetches: 0 };
  state.poll = ChatSync.singleFlight(async () => {
    const id = state.open;
    const after = state.msgs.length ? state.msgs[state.msgs.length - 1].id : 0;
    state.fetches++;
    const got = await server(id, after);
    if (state.open !== id) return;
    state.msgs = ChatSync.merge(state.msgs, got);
  });
  return state;
}

test("overlapping polls don't show a message twice", async () => {
  const server = async (conv, after) => { await later(); return [{ id: 101 }].filter((m) => m.id > after); };
  const c = chat(server);
  await Promise.all([c.poll(), c.poll(), c.poll()]);
  assert.deepStrictEqual(ids(c.msgs), [100, 101]);
  // The calls that came while one was running were folded into one more poll, not three.
  assert.strictEqual(c.fetches, 2);
});

test("a send during a poll is picked up by the poll after it", async () => {
  const saved = [{ id: 101 }];
  const server = async (conv, after) => { const out = saved.filter((m) => m.id > after); await later(); return out; };
  const c = chat(server);
  const first = c.poll(); // on its way, knows only 101
  saved.push({ id: 102 }); // a send lands meanwhile
  await c.poll(); // the send's own poll
  await first;
  assert.deepStrictEqual(ids(c.msgs), [100, 101, 102]);
});

test("switching chats drops the answer meant for the old one", async () => {
  const byConv = { a: [{ id: 101 }], b: [{ id: 7 }] };
  const server = async (conv, after) => { await later(); return byConv[conv].filter((m) => m.id > after); };
  const c = chat(server);
  const first = c.poll(); // for chat a
  c.open = "b"; c.msgs = []; // the person opens chat b meanwhile
  await c.poll();
  await first;
  assert.deepStrictEqual(ids(c.msgs), [7]);
});

test("a failed poll doesn't stop later ones", async () => {
  let fail = true;
  const c = chat(async () => { if (fail) { fail = false; throw new Error("offline"); } return [{ id: 101 }]; });
  await assert.rejects(c.poll());
  await c.poll();
  assert.deepStrictEqual(ids(c.msgs), [100, 101]);
});

test("send keys differ", () => {
  assert.notStrictEqual(ChatSync.newKey(), ChatSync.newKey());
});
