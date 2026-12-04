// Settings jumped while the Calendar section was open: every refresh rebuilt the module list
// (and so the open shade). These are the rules that stop it.
const test = require("node:test");
const assert = require("node:assert");
const Redraw = require("../web/redraw.js");

test("the module list isn't rebuilt when nothing changed", () => {
  const sig = JSON.stringify([{ id: "calendar", enabled: true }]);
  assert.equal(Redraw.list({ drawn: sig, now: sig }), false);
  // Thirty refreshes in a row with the Calendar shade open: not one rebuild.
  let rebuilds = 0;
  for (let i = 0; i < 30; i++) if (Redraw.list({ drawn: sig, now: sig })) rebuilds++;
  assert.equal(rebuilds, 0);
});

test("it is rebuilt when the modules change, a shade is asked for, or it's empty", () => {
  assert.equal(Redraw.list({ drawn: "a", now: "b" }), true);
  assert.equal(Redraw.list({ drawn: "a", now: "a", opening: true }), true);
  assert.equal(Redraw.list({ drawn: "", now: "", empty: true }), true);
});

test("never while someone is ticking boxes in it", () => {
  assert.equal(Redraw.list({ drawn: "a", now: "b", busy: true }), false);
  assert.equal(Redraw.list({ drawn: "", now: "", empty: true, busy: true }), false);
});

test("the calendar feeds redraw only for a change nobody is in the middle of", () => {
  assert.equal(Redraw.section({ drawn: "x", now: "x" }), false);
  assert.equal(Redraw.section({ drawn: "x", now: "y" }), true);
  assert.equal(Redraw.section({ drawn: "x", now: "y", focused: true }), false);
  assert.equal(Redraw.section({ drawn: "x", now: "y", typed: true }), false);
  // The first draw, and one after the person changed something, always happen.
  assert.equal(Redraw.section({ drawn: "x", now: "x", quiet: false }), true);
});
