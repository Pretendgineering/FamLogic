// Chat bookkeeping, kept apart from the page so it can be tested on its own (see webtest/).
"use strict";
const ChatSync = (() => {
  // The messages of a chat in id order, each once: `add` joined to `have`. A fresher copy of a
  // message (new reactions, say) replaces the older one. Messages that are alike but have
  // different ids are different messages, and both stay.
  function merge(have, add) {
    const byId = new Map(have.map((m) => [m.id, m]));
    for (const m of add) byId.set(m.id, m);
    return [...byId.values()].sort((a, b) => a.id - b.id);
  }
  // One run of `fn` at a time. A call while it runs doesn't start a second, overlapping run
  // (both would ask for the same new messages); it gets one more run once this one ends.
  function singleFlight(fn) {
    let running = null;
    let again = false;
    return function run() {
      if (running) { again = true; return running; }
      running = (async () => {
        try { do { again = false; await fn(); } while (again); } finally { running = null; }
      })();
      return running;
    };
  }
  // A send's own key, so a retry of it isn't saved twice.
  function newKey() {
    const c = globalThis.crypto;
    return c && c.randomUUID ? c.randomUUID() : Date.now().toString(36) + Math.random().toString(36).slice(2);
  }
  return { merge, singleFlight, newKey };
})();
if (typeof module !== "undefined") module.exports = ChatSync;
