// When a live part of the console is drawn again, kept apart from the page so it can be
// tested on its own (see webtest/). Drawing something again throws away its elements: an
// open shade closes and opens again, the page jumps, and anything typed is lost. So the
// periodic refresh draws again only what changed, and never what someone is using.
"use strict";
const Redraw = (() => {
  // A list the refresh may rebuild (Settings → Modules): when what it shows changed, a shade
  // was asked to open, or it was never drawn. Not while someone is ticking boxes in it.
  function list({ drawn, now, busy = false, opening = false, empty = false }) {
    if (busy) return false;
    return empty || opening || drawn !== now;
  }
  // A section inside it (the Calendar shade's feeds): the first draw, or a change nobody is
  // in the middle of (focus inside, or something typed).
  function section({ drawn, now, quiet = true, focused = false, typed = false }) {
    if (!quiet) return true;
    return drawn !== now && !focused && !typed;
  }
  return { list, section };
})();
if (typeof module !== "undefined") module.exports = Redraw;
