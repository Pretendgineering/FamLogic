// FamLogic web dashboard. Plain JS, no build step.
"use strict";

const $ = (sel) => document.querySelector(sel);

// ---- appearance: this browser's palette and light/dark (the same palettes as the app) ----
const THEMES = [["dracula", "Default"], ["forest", "Hobbit Door"], ["ocean", "Boring Blue"], ["paper", "Lofi Cabin"], ["noir", "Logic Noir"], ["orange", "Suspicious Orange"], ["chill", "And Chill"], ["nightshift", "Night Shift"], ["gamer", "Gamer Mode"], ["couch", "Grandma's Couch"], ["contrast", "High contrast"], ["hannah", "Hannah's Theme"]];
// Each theme's little story and its look in three colors (dark background, main, second), for the picker.
const THEME_INFO = {"dracula": {"d": "Soft dusky purples with gentle pink, cyan and green.", "c": ["#302d3c", "#b8a3e3", "#e3a3c8"]}, "hannah": {"d": "Sea glass, somewhere between blue and green, with tasteful gold.", "c": ["#182b2e", "#6cc5c9", "#d9b45a"]}, "forest": {"d": "Deep round-door green with a brass knob.", "c": ["#16271a", "#4f9a5e", "#d4a64a"]}, "ocean": {"d": "Cool, calm, perfectly sensible blues.", "c": ["#202c37", "#7fb8e0", "#8fd3c0"]}, "paper": {"d": "Cream, wood and a deep red: beats to relax to.", "c": ["#30251f", "#d98c7a", "#c9b27c"]}, "noir": {"d": "Black, white and grays. Only what needs color keeps it.", "c": ["#121212", "#e0e0e0", "#bdbdbd"]}, "orange": {"d": "Dark gray and a very familiar orange. You know the one.", "c": ["#271d10", "#ff9000", "#ffb347"]}, "chill": {"d": "Near-black and a streaming-service red.", "c": ["#271314", "#e50914", "#b3b3b3"]}, "nightshift": {"d": "Warm amber on deep brown, easy on the eyes at 2 am.", "c": ["#2f2215", "#ffb347", "#e08a5a"]}, "gamer": {"d": "Black with magenta and cyan: RGB keyboard energy.", "c": ["#200d24", "#ff2bd6", "#00e5ff"]}, "couch": {"d": "Dusty rose and olive on cream, like a floral sofa.", "c": ["#342829", "#e0a3b2", "#b8c27a"]}, "contrast": {"d": "Black and white with strong accents, for bright rooms and easier reading.", "c": ["#000000", "#ffd400", "#7fe0ff"]}};
const darkQuery = matchMedia("(prefers-color-scheme: dark)");
let themeId = "dracula", themeMode = "system";
try { themeId = localStorage.getItem("theme") || "dracula"; themeMode = localStorage.getItem("themeMode") || "system"; } catch (_) {}
const isDark = () => themeMode === "dark" || (themeMode === "system" && darkQuery.matches);
function applyAppearance(early = false) {
  document.documentElement.dataset.theme = THEMES.some(([id]) => id === themeId) ? themeId : "dracula";
  document.documentElement.dataset.dark = isDark() ? "1" : "0";
  if (!early) { applyTiles(); if (map) renderPlaces(); } // the map's dimming and fence colors follow
}
applyAppearance(true); // before anything shows, so the login page is already in the right colors
darkQuery.addEventListener("change", () => applyAppearance());
const REFRESH_MS = 10000;
const STALE_MS = 15 * 60 * 1000; // a location older than this is shown gray (they may have moved)

let map, refreshTimer, fittedOnce = false;
let circles = [];       // all circles on the server
let lastMembers = [];   // everyone, from the last refresh
let places = [];        // all places
const placeLayers = new Map(); // place id -> Leaflet layer group
let trailLayer = null;  // the clicked person's trail, if they keep one
let serverFeatures = []; // what the server can do, e.g. "geocode"
// Who's using the console: the main admin (admin password), or a person (admin or parent).
let me = { owner: false, admin: true, member: null };
const isAdmin = () => !!me.admin;
const memberBase = () => isAdmin() ? "/api/admin/members" : "/api/members";
// The theme's accent color (fences on the map use it).
const accentColor = () => getComputedStyle(document.documentElement).getPropertyValue("--accent").trim() || "#8b5cf6";
let circleFilter = "";  // "" = everyone, else a circle id
try { circleFilter = localStorage.getItem("circleFilter") || ""; } catch (_) {}

const circleName = (id) => (circles.find((c) => c.id === id) || {}).name || "?";
const markers = new Map(); // member id -> { marker, circle }

// Admin Mode (an admin who is also a family member): their admin authority, used only when they
// turn it on. With it on, To-Do shows children's own checklists too (labelled by whose), and they can
// delete what others added to the family's and children's things; another grown-up's own things
// stay theirs. With it off they're like any grown-up. Off unless turned on with their password, for
// this tab only, and it ends by itself; sent with every request, and the server checks it every time.
let adminMode = false;
try { adminMode = sessionStorage.getItem("adminMode") === "1"; } catch (_) {}
const canAdminMode = () => !!(me.member && me.admin);
function showAdminMode(on, redraw) {
  adminMode = !!on && canAdminMode();
  try { sessionStorage.setItem("adminMode", adminMode ? "1" : ""); } catch (_) {}
  drawAdminMode();
  if (redraw) showView(viewFromHash());
}
// On: asks for the password, which the server checks. Off: at once, and the server is told.
function setAdminMode(on, redraw) {
  if (on) return askAdminMode(redraw);
  if (adminMode) api("DELETE", "/api/me/admin-mode").catch(() => {});
  showAdminMode(false, redraw);
}
let adminModeRedraw = false;
function askAdminMode(redraw) {
  adminModeRedraw = redraw;
  drawAdminMode(); // a switch tapped stays off until the password is right
  $("#admin-mode-password").value = ""; $("#admin-mode-error").textContent = "";
  $("#admin-mode-dialog").showModal();
}
$("#admin-mode-dialog [data-close]").addEventListener("click", () => $("#admin-mode-dialog").close());
$("#admin-mode-form").addEventListener("submit", async (e) => {
  e.preventDefault();
  try {
    await api("POST", "/api/me/admin-mode", { password: $("#admin-mode-password").value });
    $("#admin-mode-password").value = "";
    $("#admin-mode-dialog").close();
    showAdminMode(true, adminModeRedraw);
  } catch (err) { $("#admin-mode-error").textContent = err.message; $("#admin-mode-password").select(); }
});
// The banner across every page while it's on, and the switch on Home.
function drawAdminMode() {
  const bar = document.getElementById("admin-banner");
  if (bar) {
    bar.hidden = !adminMode;
    bar.replaceChildren(el("strong", {}, "Admin Mode is on. "), "You manage children's things (not teens' own checklists) and can remove what others added. Other grown-ups' own things stay private. ",
      el("button", { type: "button", class: "link", onclick: () => setAdminMode(false, true) }, "Turn it off"));
  }
  const sw = document.getElementById("admin-switch");
  if (sw) {
    sw.hidden = !canAdminMode();
    sw.replaceChildren(" · ", el("button", { type: "button", class: "link", onclick: () => setAdminMode(!adminMode, true) }, adminMode ? "Leave Admin Mode" : "Admin Mode"));
  }
  // The switch in the top-right corner of every page (admins only).
  const tog = document.getElementById("admin-toggle");
  if (tog) {
    tog.hidden = !canAdminMode();
    document.body.classList.toggle("has-admin-toggle", !tog.hidden);
    tog.classList.toggle("on", adminMode);
    tog.setAttribute("aria-pressed", adminMode ? "true" : "false");
    tog.title = adminMode ? "Admin Mode is on: tap to turn it off" : "Turn on Admin Mode";
    tog.replaceChildren(el("span", { class: "dot", "aria-hidden": "true" }), adminMode ? "Admin Mode on" : "Admin Mode");
    tog.onclick = () => setAdminMode(!adminMode, true);
  }
  // And in Settings → Look, the same switch.
  const set = document.getElementById("admin-mode-set"), check = document.getElementById("admin-mode-check");
  if (set && check) {
    set.hidden = !canAdminMode();
    check.checked = adminMode;
    check.onchange = () => setAdminMode(check.checked, false);
  }
}

async function api(method, path, body) {
  const headers = body ? { "Content-Type": "application/json" } : {};
  if (adminMode && path.startsWith("/api/")) headers["X-Admin-Mode"] = "1";
  const res = await fetch(path, {
    method,
    headers,
    body: body ? JSON.stringify(body) : undefined,
    credentials: "same-origin",
  });
  if (adminMode && res.headers.get("X-Admin-Mode") === "ended") showAdminMode(false);
  if (res.status === 401 && !path.endsWith("/login")) {
    showLogin();
    throw new Error("unauthorized");
  }
  if (!res.ok) {
    let msg = res.statusText;
    try { msg = (await res.json()).error || msg; } catch (_) {}
    throw new Error(msg);
  }
  if (res.headers.get("X-Undo")) undoBar(res.headers.get("X-Undo"), decodeURIComponent(res.headers.get("X-Undo-Said") || ""));
  return res.status === 204 ? null : res.json();
}

// What you just did, with an Undo button, for a few seconds. The server says in its answer to a
// change that it can be undone (undo.go), so no screen has to ask. It stays while it's pointed at
// or focused.
let undoTimer = 0;
function undoBar(token, said) {
  clearTimeout(undoTimer);
  document.querySelector(".undo-bar")?.remove();
  const close = () => { clearTimeout(undoTimer); bar.remove(); };
  const wait = () => { clearTimeout(undoTimer); undoTimer = setTimeout(close, 8000); };
  const btn = el("button", { type: "button", onclick: async () => {
    close();
    try { await api("POST", "/api/undo/" + encodeURIComponent(token)); toast("Undone"); } catch (err) { toast("Couldn't undo: " + err.message); }
    redrawAll();
  } }, "Undo");
  const bar = el("div", { class: "toast undo-bar", role: "status", onpointerenter: () => clearTimeout(undoTimer), onpointerleave: wait, onfocusin: () => clearTimeout(undoTimer), onfocusout: wait },
    el("span", {}, said), btn);
  document.body.append(bar);
  wait();
}

function el(tag, attrs = {}, ...children) {
  const e = document.createElement(tag);
  for (const [k, v] of Object.entries(attrs)) {
    // No attribute at all for null, undefined or false (so { disabled: null } doesn't disable).
    if (v == null || v === false) continue;
    if (k === "class") e.className = v;
    else if (k === "style") e.style.cssText = v;
    else if (k.startsWith("on")) e.addEventListener(k.slice(2), v);
    else e.setAttribute(k, v);
  }
  for (const c of children) if (c != null) e.append(c);
  return e;
}


// ---- live reordering: drag an item and the others slide out of the way ----
//
// liveReorder(box, { items, handle, axis, onDone }): items are the children to reorder (a
// CSS selector), handle the part to grab (defaults to the whole item), axis "x" or "y".
// Nothing moves until the pointer has travelled a few pixels, so a plain click still
// clicks. While dragging, the item follows the pointer and the others glide to where they
// will be, so the new order is always in view; on release it settles into its place and
// onDone(ids) is called with the new order (the items' data-id).
function liveReorder(box, { items, handle, axis = "y", onDone }) {
  if (box._liveReorder) return;
  box._liveReorder = true;
  const horizontal = axis === "x";
  box.addEventListener("pointerdown", (down) => {
    if (down.button) return;
    const grab = down.target.closest(handle || items);
    const item = grab && grab.closest(items);
    if (!item || !box.contains(item) || down.target.closest("input, select, textarea, .icon-btn")) return;
    const list = [...box.querySelectorAll(items)].filter((x) => x.closest("[hidden]") == null && x.offsetParent !== null);
    const from = list.indexOf(item);
    if (list.length < 2 || from < 0) return;
    const start = horizontal ? down.clientX : down.clientY;
    const startOther = horizontal ? down.clientY : down.clientX;
    let live = false, to = from, shift = 0;
    const base = list.map((x) => x.getBoundingClientRect());
    const pos = (r) => (horizontal ? r.left : r.top);
    const len = (r) => (horizontal ? r.width : r.height);
    const gap = list.length > 1 ? Math.abs(pos(base[1]) - pos(base[0])) - len(base[0]) : 0;
    const move = (e) => {
      const d = (horizontal ? e.clientX : e.clientY) - start;
      if (!live) {
        if (Math.hypot(e.clientX - down.clientX, e.clientY - down.clientY) < 6) return;
        live = true;
        shift = len(base[from]) + Math.max(0, gap);
        item.classList.add("reorder-lifted");
        list.forEach((x) => { if (x !== item) x.classList.add("reorder-slide"); });
        try { item.setPointerCapture(down.pointerId); } catch (_) {}
      }
      const along = horizontal ? [d, (e.clientY - startOther) * 0.25] : [(e.clientX - startOther) * 0.25, d];
      item.style.transform = `translate(${along[0]}px, ${along[1]}px) scale(1.03)`;
      // Where the lifted item's middle is now decides the slot it would drop into.
      const mid = pos(base[from]) + len(base[from]) / 2 + d;
      to = 0;
      list.forEach((x, i) => { if (i !== from && pos(base[i]) + len(base[i]) / 2 < mid) to = i + (i < from ? 1 : 0); });
      if (mid < pos(base[0]) + len(base[0]) / 2) to = 0;
      list.forEach((x, i) => {
        if (i === from) return;
        let off = 0;
        if (from < to && i > from && i <= to) off = -shift;
        else if (from > to && i >= to && i < from) off = shift;
        x.style.transform = off ? (horizontal ? `translateX(${off}px)` : `translateY(${off}px)`) : "";
      });
      e.preventDefault();
    };
    const end = () => {
      removeEventListener("pointermove", move); removeEventListener("pointerup", end); removeEventListener("pointercancel", end);
      if (!live) return;
      // Settle: put it in its slot (without the others jumping), then clear the helpers.
      const ids = list.map((x) => x.dataset.id);
      const moved = ids.splice(from, 1)[0]; ids.splice(to, 0, moved);
      list.forEach((x) => { x.classList.remove("reorder-slide", "reorder-lifted"); x.style.transform = ""; });
      // The click that ends a drag isn't a real click.
      const stop = (c) => { c.stopPropagation(); c.preventDefault(); };
      box.addEventListener("click", stop, true);
      setTimeout(() => box.removeEventListener("click", stop, true), 0);
      if (to !== from) { const ref = list[to > from ? to + 1 : to]; ref ? box.insertBefore(item, ref) : list[list.length - 1].after(item); onDone?.(ids); }
    };
    addEventListener("pointermove", move, { passive: false });
    addEventListener("pointerup", end);
    addEventListener("pointercancel", end);
  });
}

// ---- the ⋯ menu on each row ----

const menu = $("#menu");
let menuAnchor = null;
function closeMenu() {
  menu.hidden = true;
  menuAnchor?.setAttribute("aria-expanded", "false");
  menuAnchor = null;
}
// A ⋯ button that opens a small menu. items: [label, onClick, "danger"?] or "-" for a divider.
function moreButton(label, items) {
  const b = el("button", { class: "more", title: label, "aria-label": label, "aria-haspopup": "menu", "aria-expanded": "false" }, "⋯");
  b.addEventListener("click", (e) => {
    e.stopPropagation();
    if (menuAnchor === b) return closeMenu();
    closeMenu();
    menu.replaceChildren(...items.map((it) => it === "-" ? el("hr") :
      el("button", { role: "menuitem", class: it[2] || "", onclick: () => { closeMenu(); it[1](); } }, it[0])));
    menu.hidden = false;
    const r = b.getBoundingClientRect();
    const w = menu.offsetWidth, h = menu.offsetHeight;
    menu.style.left = Math.max(8, Math.min(r.right - w, innerWidth - w - 8)) + "px";
    menu.style.top = (r.bottom + h + 8 > innerHeight ? Math.max(8, r.top - h - 4) : r.bottom + 4) + "px";
    menuAnchor = b;
    b.setAttribute("aria-expanded", "true");
  });
  return b;
}
document.addEventListener("click", (e) => { if (!menu.hidden && !menu.contains(e.target)) closeMenu(); });
document.addEventListener("keydown", (e) => { if (e.key === "Escape") closeMenu(); });
window.addEventListener("resize", closeMenu);
document.querySelector("aside").addEventListener("scroll", closeMenu);

// ---- tabs: People, Fences, Groups ----

let tab = "people";
try { tab = localStorage.getItem("tab") || "people"; } catch (_) {}
function showTab(name) {
  if (!document.querySelector(`[data-panel="${name}"]`)) name = "people";
  tab = name;
  try { localStorage.setItem("tab", name); } catch (_) {}
  document.querySelectorAll(".tabs [data-tab]").forEach((b) => b.setAttribute("aria-selected", String(b.dataset.tab === name)));
  document.querySelectorAll("[data-panel]").forEach((p) => { p.hidden = p.dataset.panel !== name; });
  closeMenu();
}
document.querySelectorAll(".tabs [data-tab]").forEach((b) => b.addEventListener("click", () => showTab(b.dataset.tab)));
showTab(tab);

function setCount(id, n, alert = false) {
  const c = $(id);
  c.textContent = n ? String(n) : "";
  c.classList.toggle("alert", alert);
}

function initial(name) {
  return (name || "?").trim().charAt(0).toUpperCase();
}

function ago(ms) {
  const s = Math.max(0, Math.round((Date.now() - ms) / 1000));
  if (s < 60) return "just now";
  const m = Math.round(s / 60);
  if (m < 60) return `${m} min ago`;
  const h = Math.round(m / 60);
  if (h < 24) return `${h} h ago`;
  return `${Math.round(h / 24)} d ago`;
}

const ISSUES = {
  location: "No location permission",
  background: "Location not 'Allow all the time'",
  battery: "Battery restrictions on",
  notifications: "Notifications off",
  location_off: "Location off on the phone",
};

// "App 0.9.0 · in touch 2 min ago", plus warnings about anything that could stop sharing.
// Only the checks that matter for the kind of device: a TV or display tablet is plugged in
// and never leaves, so no location or battery warnings; a tablet stays about the house
// (battery, but no location); a phone travels (everything). [withApp] false: the version is shown elsewhere.
function health(m, withApp = true) {
  const line = [withApp && m.app ? `App ${m.app}` : null, m.lastContact ? `in touch ${ago(m.lastContact)}` : null].filter(Boolean).join(" · ");
  const kind = m.access === "display" ? "display" : ((m.devices || [])[0] || {}).kind || "phone";
  const skip = kind === "display" ? ["location", "background", "location_off", "battery", "notifications"]
    : kind === "tablet" || kind === "tv" ? ["location", "background", "location_off"] : [];
  const warns = (m.issues || []).filter((i) => !skip.includes(i)).map((i) => ISSUES[i] || i);
  if (m.silent) warns.unshift(`Quiet since ${ago(m.lastContact)}`);
  return el("div", {},
    line ? el("div", { class: "sub" }, line) : null,
    warns.length ? el("div", { class: "health" }, ...warns.map((w) => el("span", { class: "warn" }, w))) : null);
}

// "@taylor · signed in 2 h ago", or a hint when they haven't set a password yet.
// An admin's sign-in is their own and a main admin's to look after (the server checks).
const mayManageSignIn = (m) => me.owner || m.access !== "admin" || !!(me.member && me.member.id === m.id);
async function setMainAdmin(m) {
  const on = !m.mainAdmin;
  if (!confirm(on ? `Make ${m.name} a main admin? They can choose who is an admin, and make new sign-in links for admins, you included.` : `${m.name} stays an admin, but won't choose who else is one. Go on?`)) return;
  try { await api("PUT", `/api/admin/members/${m.id}/main`, { on }); refresh(); } catch (err) { alert(err.message); }
}
function account(m) {
  if (m.access === "younger_child" || m.access === "older_child") return ""; // children aren't asked about passwords
  if (!m.hasPassword) return "No password yet (they can set one in the app)";
  return (m.mainAdmin ? "Main admin · " : "") + `@${m.username}` + (m.lastSignIn ? ` · signed in ${ago(m.lastSignIn)}` : "");
}

// A red card at the top of the sidebar while anyone has an SOS active. Click to zoom to them.
function renderSOS(list) {
  const banner = $("#sos-banner");
  banner.hidden = list.length === 0;
  banner.replaceChildren(...list.map((m) =>
    el("button", { class: "sos-item", onclick: () => m.loc && map.setView([m.loc.lat, m.loc.lon], 17) },
      sosMark(), `SOS from ${m.name} since ${new Date(m.sosSince).toLocaleTimeString([], clockOpts())}` +
      (m.sosSeenBy && m.sosSeenBy.length ? ` · seen by ${m.sosSeenBy.join(", ")}` : "") +
      (m.loc ? ` · last seen ${ago(m.loc.time)}, click to show` : " · no location yet"))));
}

// Driving, as of a recent fix (an old "driving" fix means the phone went quiet mid-drive).
const isDriving = (m) => !!(m.loc && m.loc.driving && !m.paused && Date.now() - m.loc.time < 10 * 60 * 1000);

function describe(m) {
  if (isDriving(m) && !m.sosSince) {
    return `Driving · ${ago(m.loc.time)}` + (m.loc.battery >= 0 ? ` · ${m.loc.battery}%${m.loc.charging ? ", charging" : ""}` : "");
  }
  if (m.place && !m.sosSince && !m.paused && m.loc) {
    return `At ${m.place} · ${ago(m.loc.time)}` + (m.loc.battery >= 0 ? ` · ${m.loc.battery}%${m.loc.charging ? ", charging" : ""}` : "");
  }
  if (m.sosSince) return `SOS since ${new Date(m.sosSince).toLocaleTimeString([], clockOpts())}` + (m.loc ? ` · ${ago(m.loc.time)}` : "");
  if (m.paused) return "Sharing paused";
  if (!m.loc) return "No location yet";
  const parts = [ago(m.loc.time)];
  if (m.loc.battery >= 0) parts.push(`${m.loc.battery}%${m.loc.charging ? ", charging" : m.loc.saving ? " (saving battery)" : ""}`);
  if (m.loc.watch > 0) parts.push(`watch ${m.loc.watch}%`);
  return parts.join(" · ");
}

// ---- login ----

function showLogin() {
  clearInterval(refreshTimer);
  $("#app").hidden = true;
  $("#login").hidden = false;
  $("#password").focus();
}

$("#login-form").addEventListener("submit", async (e) => {
  e.preventDefault();
  $("#login-error").textContent = "";
  try {
    await api("POST", "/api/admin/login", { username: $("#username").value.trim(), password: $("#password").value });
    $("#password").value = "";
    start();
  } catch (err) {
    $("#login-error").textContent = err.message;
  }
});

async function logOut() {
  await api("POST", "/api/admin/logout").catch(() => {});
  showAdminMode(false);
  showLogin();
}

// ---- map ----

// Map styles anyone can pick (remembered in this browser). "Server default" is the admin's choice.
// All free, keyless tiles from OpenStreetMap data. In dark mode a light map is dimmed a little.
const MAP_STYLES = [
  { id: "server", title: "Server default" },
  { id: "osm", title: "OpenStreetMap", light: "https://tile.openstreetmap.org/{z}/{x}/{y}.png", attribution: "&copy; OpenStreetMap contributors" },
  { id: "hot", title: "Humanitarian", light: "https://{s}.tile.openstreetmap.fr/hot/{z}/{x}/{y}.png",
    attribution: "&copy; OpenStreetMap contributors &middot; tiles by HOT, hosted by OSM France" },
  { id: "topo", title: "Topographic", light: "https://{s}.tile.opentopomap.org/{z}/{x}/{y}.png", maxZoom: 17,
    attribution: "&copy; OpenStreetMap contributors, SRTM &middot; &copy; OpenTopoMap (CC-BY-SA)" },
];
let mapStyle = "server";
let dimMap = true;
try { dimMap = localStorage.getItem("dimMap") !== "0"; } catch (_) {}
try { mapStyle = localStorage.getItem("mapStyle") || "server"; } catch (_) {}
let serverTiles = null, tileLayer = null, appliedTiles = "";
function applyTiles() {
  if (!map || !serverTiles) return;
  const st = MAP_STYLES.find((s) => s.id === mapStyle) || MAP_STYLES[0];
  const dark = isDark();
  const serverDark = serverTiles.tileUrlDark && serverTiles.tileUrlDark !== serverTiles.tileUrl ? serverTiles.tileUrlDark : "";
  const t = st.id === "server"
    ? { url: dark && serverDark ? serverDark : serverTiles.tileUrl, attribution: serverTiles.tileAttribution, maxZoom: 19, dim: dark && !serverDark }
    : { url: st.light, attribution: st.attribution, maxZoom: st.maxZoom || 19, dim: dark };
  document.body.classList.toggle("dim-map", t.dim && dimMap);
  if (t.url === appliedTiles) return;
  appliedTiles = t.url;
  tileLayer?.remove();
  // Tile servers (OpenStreetMap's in particular) require a Referer; send only our origin.
  tileLayer = L.tileLayer(t.url, { maxZoom: t.maxZoom, attribution: t.attribution, referrerPolicy: "strict-origin-when-cross-origin" }).addTo(map);
  map.setMaxZoom(t.maxZoom);
}
$("#map-style").replaceChildren(...MAP_STYLES.map((s) => el("option", { value: s.id }, s.title)));
$("#map-style").value = MAP_STYLES.some((s) => s.id === mapStyle) ? mapStyle : "server";
$("#dim-map").checked = dimMap;
$("#dim-map").addEventListener("change", (e) => {
  dimMap = e.target.checked;
  try { localStorage.setItem("dimMap", dimMap ? "1" : "0"); } catch (_) {}
  appliedTiles = "";
  applyTiles();
});
$("#map-style").addEventListener("change", (e) => {
  mapStyle = e.target.value;
  try { localStorage.setItem("mapStyle", mapStyle); } catch (_) {}
  applyTiles();
});

function ensureMap(server) {
  serverTiles = server;
  if (map) { applyTiles(); return; }
  map = L.map("map", { zoomControl: true }).setView([20, 0], 2);
  // Fence names only when zoomed in enough to read them without piling up.
  const labelsByZoom = (z) => document.body.classList.toggle("zoomed-out", (typeof z === "number" ? z : map.getZoom()) < 14);
  // zoomanim says where an animated zoom is heading, so the switch happens as it starts, not after.
  map.on("zoomanim", (e) => labelsByZoom(e.zoom));
  map.on("zoom zoomend", () => labelsByZoom());
  labelsByZoom();
  // "Show everyone": fit the map to every person sharing (and the fences, if nobody is).
  const Everyone = L.Control.extend({ options: { position: "topright" }, onAdd() {
    const b = L.DomUtil.create("button", "map-everyone");
    b.type = "button"; b.innerHTML = icon("people") + "<span>Show everyone</span>"; b.title = "Fit the map to everyone";
    L.DomEvent.disableClickPropagation(b);
    b.addEventListener("click", () => {
      const pts = everyoneBounds.length ? everyoneBounds : places.map((p) => [p.lat, p.lon]);
      if (pts.length) map.fitBounds(pts, { padding: [50, 50], maxZoom: 15 });
    });
    return b;
  } });
  new Everyone().addTo(map);
  // Once someone pans or zooms the map themselves, it isn't refitted for them again.
  map.on("dragstart", () => { mapMovedByHand = true; });
  const c = map.getContainer();
  for (const ev of ["wheel", "dblclick"]) c.addEventListener(ev, () => { mapMovedByHand = true; }, { passive: true });
  map.zoomControl.getContainer().addEventListener("click", () => { mapMovedByHand = true; });
  applyTiles();
}
let everyoneBounds = [], mapMovedByHand = false;
// The first view of the map, as "Show everyone" would show it: everyone sharing, with room
// around them. Only once the map is on screen at its real size (it's made while hidden when
// the console opens on another page), and never over the person's own panning and zooming.
function fitEveryone() {
  if (!map || mapMovedByHand || !everyoneBounds.length) return;
  const c = map.getContainer();
  if (!c.offsetParent || c.clientWidth < 50 || c.clientHeight < 50) return;
  map.invalidateSize();
  map.fitBounds(everyoneBounds, { padding: [50, 50], maxZoom: 15 });
  fittedOnce = true;
}

function renderMembers(members) {
  const list = $("#members");
  list.replaceChildren();
  const none = $("#no-members");
  none.hidden = members.length > 0;
  if (circleFilter) none.textContent = `Nobody is in ${circleName(circleFilter)} yet. Use Groups… on a person to add them, or invite someone into it.`;
  else none.innerHTML = "Nobody has joined yet. Use <strong>Invite someone</strong> to add the first phone.";
  const seen = new Set();
  const bounds = [];

  for (const m of members) {
    const stale = !m.loc || Date.now() - m.loc.time > STALE_MS;
    const avatar = el("div", { class: "avatar" + (stale ? " stale" : "") + (m.sosSince ? " sos" : "") + (m.emoji ? " emoji" : "") + (m.photo ? " has-photo" : "") + (isDriving(m) ? " driving" : ""), style: faceStyle(m) }, m.photo ? "" : m.emoji || initial(m.name));
    const li = el("li", { class: m.loc ? "clickable" : "" },
      avatar,
      el("div", { class: "grow" },
        el("div", { class: "title" }, m.name),
        el("div", { class: "sub" }, describe(m)),
        isAdmin() ? el("div", { class: "sub" }, account(m)) : null,
        isAdmin() ? health(m) : null,
        circles.length > 1 ? el("div", { class: "chips" }, ...(m.circles || []).map((id) =>
          el("span", {
            class: "chip" + ((m.hiddenFrom || []).includes(id) ? " hidden-from" : ""),
            title: (m.hiddenFrom || []).includes(id) ? `Not sharing their location with ${circleName(id)}` : "",
          }, circleName(id)))) : null,
      ),
      moreButton(`Options for ${m.name}`, !isAdmin() ? [
        ...(m.loc ? [["Show on map", () => { map.setView([m.loc.lat, m.loc.lon], Math.max(map.getZoom(), 15)); showTrail(m); followMember(m); }]] : []),
        ...(m.trips ? [["Trips…", () => openTrips(m)]] : []),
      ] : [
        ...(m.loc ? [["Show on map", () => { map.setView([m.loc.lat, m.loc.lon], Math.max(map.getZoom(), 15)); showTrail(m); followMember(m); }], "-"] : []),
        ["Groups…", () => openCircles(m)],
        ["Rename…", () => rename(m)],
        ["Icon and color…", () => openIconPicker(m)],
        ...(m.trips ? [["Trips…", () => openTrips(m)]] : []),
        ...(mayManageSignIn(m) ? [["Reset sign-in…", () => resetSignIn(m)], "-", ["Remove from server…", () => removeMember(m), "danger"]] : []),
      ]),
    );
    if (m.loc) li.addEventListener("click", () => {
      map.setView([m.loc.lat, m.loc.lon], Math.max(map.getZoom(), 15));
      showTrail(m);
      followMember(m);
    });
    list.append(li);

    if (!m.loc) continue;
    seen.add(m.id);
    const pos = [m.loc.lat, m.loc.lon];
    bounds.push(pos);
    const icon = L.divIcon({
      className: "pin",
      html: `<div class="avatar${stale ? " stale" : ""}${m.sosSince ? " sos" : ""}${m.emoji ? " emoji" : ""}${isDriving(m) ? " driving" : ""}" style="background:${m.color}"></div>`,
      iconSize: [38, 38],
      iconAnchor: [19, 19],
    });
    let entry = markers.get(m.id);
    if (!entry) {
      entry = {
        marker: L.marker(pos, { icon }).addTo(map),
        circle: L.circle(pos, { radius: m.loc.acc || 0, color: m.color, weight: 1, fillOpacity: 0.12 }).addTo(map),
      };
      markers.set(m.id, entry);
    }
    entry.id = m.id;
    glideTo(entry, pos, m.loc.time);
    entry.marker.setIcon(icon);
    // Set the letter with textContent so names can never inject HTML.
    entry.marker.getElement()?.querySelector(".avatar")?.replaceChildren(m.emoji || initial(m.name));
    entry.marker.bindTooltip(`${m.name} · ${describe(m)}`);
    entry.circle.setRadius(m.loc.acc || 0).setStyle({ color: m.color });
  }

  for (const [id, entry] of markers) {
    if (!seen.has(id)) {
      entry.marker.remove();
      entry.circle.remove();
      markers.delete(id);
      if (id === followId) followMember(null);
    }
  }

  everyoneBounds = bounds;
  if (!fittedOnce) fitEveryone();
}

// Following one person: the map keeps them in the middle as they move, until the map is dragged
// or Stop is pressed. Picking someone on the list (or "Show on map") follows them.
let followId = "", followBar = null;
function followMember(m) {
  followId = m ? m.id : "";
  if (!map) return;
  if (!followBar) {
    followBar = el("div", { class: "follow-bar", role: "status", hidden: "" });
    map.getContainer().append(followBar);
    map.on("dragstart", () => followMember(null));
  }
  followBar.hidden = !m;
  if (m) followBar.replaceChildren(`Following ${m.name}`, el("button", { type: "button", class: "link", onclick: (ev) => { ev.stopPropagation(); followMember(null); } }, "Stop"));
}
function keepFollowing(entry, latlng) {
  if (followId && entry.id === followId && map) map.panTo(latlng, { animate: false });
}

// A pin glides from one fix to the next over the time between them (so a car looks like it's
// driving instead of hopping), a fix behind where the person is.
function glideTo(entry, pos, fixTime) {
  const here = entry.marker.getLatLng();
  const target = L.latLng(pos[0], pos[1]);
  const same = entry.glide ? entry.glide.to.distanceTo(target) < 0.5 : here.distanceTo(target) < 0.5;
  if (same) { entry.lastFix = fixTime; return; }
  const far = here.distanceTo(target) > 3000;
  if (entry.lastFix === undefined || far) { entry.glide = null; entry.marker.setLatLng(target); entry.circle.setLatLng(target); entry.lastFix = fixTime; keepFollowing(entry, target); return; }
  // Over a little longer than the time between fixes, so the next fix usually comes in while it's
  // still moving and it carries on from where it is, instead of stopping and jumping off again.
  const ms = Math.min(45000, Math.max(1500, 1.15 * (fixTime - entry.lastFix) || 4000));
  entry.lastFix = fixTime;
  entry.glide = { from: here, to: target, start: performance.now(), ms };
  if (!entry.gliding) {
    entry.gliding = true;
    const step = (now) => {
      const g = entry.glide;
      if (!g) { entry.gliding = false; return; }
      const f = Math.min(1, (now - g.start) / g.ms);
      const p = L.latLng(g.from.lat + (g.to.lat - g.from.lat) * f, g.from.lng + (g.to.lng - g.from.lng) * f);
      entry.marker.setLatLng(p); entry.circle.setLatLng(p);
      keepFollowing(entry, p);
      if (f >= 1) { entry.glide = null; entry.gliding = false; } else requestAnimationFrame(step);
    };
    requestAnimationFrame(step);
  }
}

function renderInvites(invites) {
  const list = $("#invites");
  list.replaceChildren();
  $("#invites-block").hidden = invites.length === 0;
  for (const inv of invites) {
    list.append(el("li", {},
      el("div", { class: "grow" },
        el("div", { class: "title" }, inv.memberId ? `Reset sign-in for ${inv.name}` : (inv.name || "Anyone")),
        el("div", { class: "sub" }, `${inv.code} · ` + (!inv.memberId && circles.length > 1 ? `joins ${circleName(inv.circleId)} · ` : "") +
          `expires ${new Date(inv.expiresAt).toLocaleDateString()}`)),
      moreButton("Invite options", [
        ["Show link and QR code", () => showLink(inv, inv.memberId ? `Sign-in reset for ${inv.name}` : "Invite",
          "Send this link to their phone. It works once and expires in a few days.")],
        ["Copy link", () => copy(inv.link)],
        "-",
        ["Cancel invite", () => cancelInvite(inv), "danger"],
      ]),
    ));
  }
}

async function refresh(periodic = false) {
  try {
    const [data, invites] = isAdmin()
      ? await Promise.all([api("GET", "/api/admin/members"), api("GET", "/api/admin/invites")])
      : [await api("GET", "/api/members?since=9007199254740991"), []];
    $("#family-name").textContent = data.server.name;
    $("#server-version").textContent = `server ${data.server.version}`;
    serverFeatures = data.server.features || [];
    if (!periodic && !readingAloudDrawn) { readingAloudDrawn = true; drawReadingAloud(); drawMorning(); }
    const sos = data.members.filter((m) => m.sosSince);
    document.title = (sos.length ? "SOS · " : "") + `${data.server.name} · FamLogic`;
    renderSOS(sos);
    ensureMap(data.server);
    circles = data.circles || [];
    lastMembers = data.members;
    accessSummaries = data.summaries || {};
    familyPresets = data.presets || [];
    places = data.places || [];
    renderCircles();
    renderPlaces();
    renderMembers(visibleMembers());
    renderInvites(invites);
    setCount("#count-people", visibleMembers().length, sos.length > 0);
    setCount("#count-fences", places.length);
    if ((moduleInfo("chat") || {}).enabled && (moduleInfo("chat") || {}).available && view !== "chat") await loadChats();
    // The 10-second refresh redraws a page only if something on it changed: pages
    // you fill in (Access & Control, Family) were being rebuilt under your hands.
    if (view && view !== "thereabouts") {
      const formPage = view === "family";
      const typing = document.activeElement && document.activeElement.closest(".page") && document.activeElement.matches("input, select, textarea");
      if (!(periodic && formPage && (drawnSig[view] === peopleSig() || typing))) renderView();
    }
  } catch (err) {
    if (err.message !== "unauthorized") console.error(err);
  }
}

// ---- circles ----

// Someone "everyone" means: who uses the app and isn't a friend or a family display.
const inFamily = (m) => m.role !== "dependent" && m.role !== "friend" && m.access !== "display";

function visibleMembers() {
  if (!circles.some((c) => c.id === circleFilter)) circleFilter = "";
  // Non-users and family displays aren't on the map (and never warn about location or battery).
  const users = lastMembers.filter((m) => m.role !== "dependent" && m.access !== "display");
  return circleFilter ? users.filter((m) => (m.circles || []).includes(circleFilter)) : users;
}

function renderCircles() {
  // The "Show" filter above the people list (only useful with 2+ circles).
  const sel = $("#circle-filter");
  sel.replaceChildren(el("option", { value: "" }, "Everyone"), ...circles.map((c) => el("option", { value: c.id }, c.name)));
  sel.value = circles.some((c) => c.id === circleFilter) ? circleFilter : "";
  $("#filter-label").hidden = circles.length < 2;

  const list = $("#circles");
  list.replaceChildren(...circles.map((c) => {
    const count = lastMembers.filter((m) => (m.circles || []).includes(c.id)).length;
    return el("li", {},
      el("div", { class: "grow" },
        el("div", { class: "title" }, c.name),
        el("div", { class: "sub" }, count === 1 ? "1 person" : `${count} people`)),
      !isAdmin() ? null : moreButton(`Options for ${c.name}`, [
        ["Show only this group on the map", () => setFilter(c.id)],
        ["Rename…", () => renameCircle(c)],
        ...(circles.length > 1 ? ["-", ["Delete group…", () => deleteCircle(c), "danger"]] : []),
      ]));
  }));
}

$("#circle-filter").addEventListener("change", (e) => setFilter(e.target.value));
function setFilter(id) {
  circleFilter = id;
  $("#circle-filter").value = id;
  try { localStorage.setItem("circleFilter", circleFilter); } catch (_) {}
  fittedOnce = false; mapMovedByHand = false; // zoom to the people in this circle
  renderMembers(visibleMembers());
  renderPlaces();
}

$("#new-circle-btn").addEventListener("click", async () => {
  const name = prompt("Name of the new group (e.g. Grandparents, Friends):");
  if (!name) return;
  try { await api("POST", "/api/admin/circles", { name }); refresh(); }
  catch (err) { alert(err.message); }
});

async function renameCircle(c) {
  const name = prompt("New name for this group:", c.name);
  if (!name || name === c.name) return;
  try { await api("PATCH", `/api/admin/circles/${encodeURIComponent(c.id)}`, { name }); refresh(); }
  catch (err) { alert(err.message); }
}

async function deleteCircle(c) {
  if (!confirm(`Delete the group "${c.name}"? Its members stay on the server (and in their other groups), but no longer see each other through this group. Its invites and fences go too.`)) return;
  try { await api("DELETE", `/api/admin/circles/${encodeURIComponent(c.id)}`); refresh(); }
  catch (err) { alert(err.message); }
}

// The "Groups…" dialog: tick the circles a person is in.
const circlesDialog = $("#circles-dialog");
circlesDialog.querySelectorAll("[data-close]").forEach((b) => b.addEventListener("click", () => circlesDialog.close()));
function openCircles(m) {
  $("#circles-dialog-title").textContent = `Groups for ${m.name}`;
  $("#circles-checks").replaceChildren(...circles.map((c) => {
    const box = el("input", { type: "checkbox" });
    box.checked = (m.circles || []).includes(c.id);
    box.addEventListener("change", async () => {
      try {
        await api(box.checked ? "PUT" : "DELETE", `/api/admin/circles/${encodeURIComponent(c.id)}/members/${encodeURIComponent(m.id)}`);
        refresh();
      } catch (err) {
        box.checked = !box.checked;
        alert(err.message);
      }
    });
    return el("label", {}, box, c.name);
  }));
  circlesDialog.showModal();
}


// ---- trails ----

// Draws the person's trail (if they keep one) as a line in their color.
async function showTrail(m) {
  trailLayer?.remove();
  trailLayer = null;
  if (!m.trail) return;
  try {
    const { points } = await api("GET", `${memberBase()}/${encodeURIComponent(m.id)}/trail`);
    if (points.length < 2) return;
    trailLayer = L.polyline(points.map((p) => [p.lat, p.lon]), { color: m.color, weight: 4, opacity: 0.8 }).addTo(map);
    trailLayer.bindTooltip(`${m.name}'s trail since ${new Date(points[0].time).toLocaleTimeString([], clockOpts())}`);
  } catch (err) {
    console.error(err);
  }
}

// ---- places ----

let fencesAll = false;
function renderPlaces() {
  const shown = circleFilter ? places.filter((p) => p.circleId === circleFilter) : places;
  // Grouped (Shops, Fuel, Schools...) when any fence has a group; ungrouped ones first.
  const ordered = [...shown].sort((a, b) => (a.category || "").localeCompare(b.category || "") || a.name.localeCompare(b.name));
  const grouped = ordered.some((p) => p.category);
  const rows = [];
  let lastCat = null;
  // A few at a time, so the reminders below stay in view; the rest behind "Show all".
  const few = 5, cut = !fencesAll && ordered.length > few + 1;
  for (const p of cut ? ordered.slice(0, few) : ordered) {
    if (grouped && (p.category || "") !== lastCat) { lastCat = p.category || ""; rows.push(el("li", { class: "group-head" }, lastCat || "Other places")); }
    rows.push(p);
  }
  if (ordered.length > few + 1) rows.push(el("li", { class: "more-row" }, el("button", { type: "button", class: "link", onclick: () => { fencesAll = !fencesAll; renderPlaces(); } },
    fencesAll ? "Show fewer" : `Show all ${ordered.length} fences`)));
  $("#places").replaceChildren(...rows.map((p) => p instanceof Node ? p : el("li", { class: "clickable", onclick: () => map.setView([p.lat, p.lon], 16) },
    el("div", { class: "grow" },
      el("div", { class: "title" }, p.name),
      el("div", { class: "sub" }, `${Math.round(p.radius)} m` + (circles.length > 1 ? ` · ${circleName(p.circleId)}` : "") +
        (p.schedule ? ` · ${scheduleSummary(p.schedule)}` : ""))),
    !isAdmin() ? null : moreButton(`Options for ${p.name}`, [
      ["Show on map", () => map.setView([p.lat, p.lon], 16)],
      ["Edit…", () => editPlace(p)],
      "-",
      ["Delete fence…", () => deletePlace(p), "danger"],
    ]))));
  $("#no-places").hidden = shown.length > 0;
  renderFenceReminders();

  // On the map: a shaded circle with the name.
  if (!map) return;
  const ids = new Set(shown.map((p) => p.id));
  for (const [id, layer] of placeLayers) {
    if (!ids.has(id)) { layer.remove(); placeLayers.delete(id); }
  }
  for (const p of shown) {
    placeLayers.get(p.id)?.remove();
    const layer = L.layerGroup([
      L.circle([p.lat, p.lon], { radius: p.radius, color: accentColor(), weight: 2, fillOpacity: 0.1, interactive: false }),
      L.marker([p.lat, p.lon], {
        interactive: false,
        icon: L.divIcon({ className: "place-label", html: "<span></span>", iconSize: [0, 0] }),
      }),
    ]).addTo(map);
    // Set the name as text so it can never inject HTML.
    layer.eachLayer((l) => { if (l instanceof L.Marker) l.getElement()?.querySelector("span")?.replaceChildren(p.name); });
    placeLayers.set(p.id, layer);
  }
}

const DAY_NAMES = ["Sun", "Mon", "Tue", "Wed", "Thu", "Fri", "Sat"];
function scheduleSummary(sc) {
  const d = [...sc.days].sort().join(",");
  const days = d === "1,2,3,4,5" ? "Mon–Fri" : d === "0,6" ? "Weekends" : d === "0,1,2,3,4,5,6" ? "Every day"
    : [1, 2, 3, 4, 5, 6, 0].filter((x) => sc.days.includes(x)).map((x) => DAY_NAMES[x]).join(" ");
  return sc.from === sc.to ? `${days}, all day` : `${days} ${sc.from}–${sc.to}`;
}
// Day toggles in the fence dialog, Monday first.
$("#place-days").replaceChildren(...[1, 2, 3, 4, 5, 6, 0].map((d) => {
  const box = el("input", { type: "checkbox", value: String(d) });
  return el("label", {}, box, el("span", {}, DAY_NAMES[d]));
}));
$("#place-sched-on").addEventListener("change", (e) => { $("#place-sched").hidden = !e.target.checked; });
function setScheduleFields(sc) {
  $("#place-sched-on").checked = !!sc;
  $("#place-sched").hidden = !sc;
  const days = sc ? sc.days : [1, 2, 3, 4, 5];
  $("#place-days").querySelectorAll("input").forEach((b) => { b.checked = days.includes(Number(b.value)); });
  $("#place-from").value = sc ? sc.from : "07:00";
  $("#place-to").value = sc ? sc.to : "17:00";
}
function scheduleFromFields() {
  if (!$("#place-sched-on").checked) return null;
  const days = [...$("#place-days").querySelectorAll("input:checked")].map((b) => Number(b.value));
  return { days, from: $("#place-from").value, to: $("#place-to").value, tz: Intl.DateTimeFormat().resolvedOptions().timeZone || "UTC" };
}

const placeDialog = $("#place-dialog");
placeDialog.querySelectorAll("[data-close]").forEach((b) => b.addEventListener("click", () => placeDialog.close()));
// The fence being added or edited: { id?, name, radius, circleId, lat?, lon?, where? }
let placeDraft = null;

function setWhere(text) {
  $("#place-where").textContent = text;
}

function openPlaceDialog(draft) {
  placeDraft = draft;
  const editing = !!draft.id;
  $("#place-dialog-title").textContent = editing ? `Edit ${draft.name}` : "Add a fence";
  $("#place-name").value = draft.name || "";
  $("#place-radius").value = Math.round(draft.radius || (/^(US|GB|LR|MM)$/.test((navigator.language || "").split("-")[1] || "") ? 46 : 50)); // 50 m, or about 150 ft
  const sel = $("#place-circle");
  sel.replaceChildren(...circles.map((c) => el("option", { value: c.id }, c.name)));
  sel.value = draft.circleId || circleFilter || (circles[0] && circles[0].id) || "";
  sel.disabled = editing; // a fence stays in its group
  $("#place-kind").value = draft.kind || "";
  $("#place-category").value = draft.category || "";
  $("#place-categories").replaceChildren(...[...new Set(["Shops", "Fuel", "Schools", "Family", "Friends", "Work", ...places.map((p) => p.category).filter(Boolean)])].map((c) => el("option", { value: c })));
  $("#place-circle-label").hidden = circles.length < 2;
  setWhere(draft.where || (draft.lat != null ? (editing ? "Where it is now (search or pick to move it)" : "The spot you picked") : "Not chosen yet"));
  $("#place-search").value = "";
  $("#place-results").replaceChildren();
  $("#place-search-row").hidden = !serverFeatures.includes("geocode");
  $("#place-schedule-box").hidden = !serverFeatures.includes("schedules");
  if (!draft.keepSchedule) setScheduleFields(draft.schedule || null);
  if (!placeDialog.open) placeDialog.showModal();
  if (draft.lat == null && serverFeatures.includes("geocode")) $("#place-search").focus();
}

async function searchAddress() {
  const q = $("#place-search").value.trim();
  if (q.length < 3) return;
  const list = $("#place-results");
  list.replaceChildren(el("li", { class: "muted" }, "Searching…"));
  try {
    const results = await api("GET", `/api/admin/geocode?q=${encodeURIComponent(q)}`);
    if (!results.length) {
      list.replaceChildren(el("li", { class: "muted" }, "Nothing found. Try adding the town, or pick the spot on the map."));
      return;
    }
    list.replaceChildren(...results.map((r) => {
      const li = el("li", {}, r.name);
      li.addEventListener("click", () => {
        placeDraft.lat = r.lat;
        placeDraft.lon = r.lon;
        placeDraft.where = r.name;
        setWhere(r.name);
        list.querySelectorAll("li").forEach((x) => x.classList.remove("chosen"));
        li.classList.add("chosen");
        // Suggest a name from the first part of the address if none yet.
        if (!$("#place-name").value) $("#place-name").value = r.name.split(",")[0].slice(0, 40);
        map.setView([r.lat, r.lon], 16);
      });
      return li;
    }));
  } catch (err) {
    list.replaceChildren(el("li", { class: "muted" }, err.message));
  }
}
$("#place-search-btn").addEventListener("click", searchAddress);
$("#place-search").addEventListener("keydown", (e) => { if (e.key === "Enter") { e.preventDefault(); searchAddress(); } });

$("#place-form").addEventListener("submit", async (e) => {
  e.preventDefault();
  if (placeDraft.lat == null) {
    alert("Choose where the fence goes: search for an address or pick a spot on the map.");
    return;
  }
  const body = { name: $("#place-name").value, radius: Number($("#place-radius").value), lat: placeDraft.lat, lon: placeDraft.lon, kind: $("#place-kind").value, category: $("#place-category").value.trim() };
  if (serverFeatures.includes("schedules")) {
    body.schedule = scheduleFromFields();
    if (body.schedule && !body.schedule.days.length) {
      alert("Choose at least one day for the alert hours, or untick \"Only alert at certain times\".");
      return;
    }
  }
  try {
    if (placeDraft.id) {
      await api("PATCH", `/api/admin/places/${encodeURIComponent(placeDraft.id)}`, body);
    } else {
      await api("POST", "/api/admin/places", { ...body, circleId: $("#place-circle").value });
    }
    placeDialog.close();
    refresh();
  } catch (err) {
    alert(err.message);
  }
});

// "Pick a spot on the map": hide the dialog, click the map, come back with the spot.
function pickOnMap(then) {
  if (!map) return;
  document.body.classList.add("picking");
  const hint = el("div", { class: "pick-hint" }, "Click the map where the fence goes (Esc to cancel)");
  $("#map").append(hint);
  const done = () => {
    document.body.classList.remove("picking");
    hint.remove();
    map.off("click", onClick);
    document.removeEventListener("keydown", onKey);
  };
  const onClick = (ev) => { done(); then(ev.latlng.lat, ev.latlng.lng); };
  const onKey = (ev) => { if (ev.key === "Escape") { done(); then(null, null); } };
  map.once("click", onClick);
  document.addEventListener("keydown", onKey);
}

$("#place-pick").addEventListener("click", () => {
  // Keep what was typed so far.
  placeDraft.name = $("#place-name").value;
  placeDraft.radius = Number($("#place-radius").value);
  placeDraft.circleId = $("#place-circle").value;
  placeDraft.keepSchedule = true; // the schedule fields keep what was chosen
  placeDialog.close();
  pickOnMap((lat, lon) => {
    if (lat != null) {
      placeDraft.lat = lat;
      placeDraft.lon = lon;
      placeDraft.where = "The spot you picked";
    }
    openPlaceDialog(placeDraft);
  });
});

$("#new-place-btn").addEventListener("click", () => openPlaceDialog({}));

function editPlace(p) { openPlaceDialog({ ...p }); }

async function deletePlace(p) {
  if (!confirm(`Delete the fence "${p.name}"? Nobody will be told about arriving or leaving it any more.`)) return;
  try { await api("DELETE", `/api/admin/places/${encodeURIComponent(p.id)}`); refresh(); }
  catch (err) { alert(err.message); }
}


// ---- actions ----

async function rename(m) {
  const name = prompt(`New name for ${m.name}:`, m.name);
  if (!name || name === m.name) return;
  try { await api("PATCH", `/api/admin/members/${encodeURIComponent(m.id)}`, { name }); refresh(); }
  catch (err) { alert(err.message); }
}

// ---- trips ----

const IMPERIAL = /-(US|GB|LR|MM)$/i.test(navigator.language || "");
function fmtDistance(m) {
  if (IMPERIAL) { const mi = m / 1609.344; return mi < 0.1 ? `${Math.round(m * 3.28084 / 10) * 10} ft` : mi < 10 ? `${mi.toFixed(1)} mi` : `${Math.round(mi)} mi`; }
  return m < 1000 ? `${Math.round(m / 10) * 10} m` : m < 10000 ? `${(m / 1000).toFixed(1)} km` : `${Math.round(m / 1000)} km`;
}
const fmtSpeed = (mps) => IMPERIAL ? `${Math.round(mps * 2.23694)} mph` : `${Math.round(mps * 3.6)} km/h`;
function fmtDuration(ms) { const min = Math.max(1, Math.round(ms / 60000)); return min < 60 ? `${min} min` : `${Math.floor(min / 60)} h${min % 60 ? ` ${min % 60} min` : ""}`; }
function tripTitle(t) {
  const a = t.from || (t.fromNear ? `near ${t.fromNear}` : "Start");
  const b = t.ongoing ? "on the way" : t.to || (t.toNear ? `near ${t.toNear}` : "a stop");
  return `${a} → ${b}`;
}
// The family's clock: "12", "24" or "" (this browser's region).
let familyClock = "";
// clockText: "20:00" in the family's clock style ("8:00 PM").
function clockText(hhmm) { const [h, m] = String(hhmm).split(":").map(Number); return new Date(2000, 0, 1, h, m).toLocaleTimeString([], clockOpts()); }
function clockOpts() { return { hour: "numeric", minute: "2-digit", ...(familyClock ? { hour12: familyClock === "12" } : {}) }; }
const hm = (ms) => new Date(ms).toLocaleTimeString([], clockOpts());
function dayOf(ms) {
  const d = new Date(ms), today = new Date();
  const y = new Date(); y.setDate(today.getDate() - 1);
  if (d.toDateString() === today.toDateString()) return "Today";
  if (d.toDateString() === y.toDateString()) return "Yesterday";
  return d.toLocaleDateString([], { weekday: "short", day: "numeric", month: "short" });
}

const tripsDialog = $("#trips-dialog");
tripsDialog.querySelectorAll("[data-close]").forEach((b) => b.addEventListener("click", () => tripsDialog.close()));
let tripLayer = null, tripPill = null;
function clearTrip() { tripLayer?.remove(); tripLayer = null; tripPill?.remove(); tripPill = null; }

async function openTrips(m, again = false) {
  $("#trips-title").textContent = `${m.name}'s trips`;
  const list = $("#trips-list");
  if (!again) {
    list.replaceChildren(el("li", { class: "muted" }, "Loading…"));
    tripsDialog.showModal();
  }
  try {
    const { trips } = await api("GET", `${memberBase()}/${encodeURIComponent(m.id)}/trips`);
    if (!trips.length) { list.replaceChildren(el("li", { class: "muted" }, "No trips yet.")); return; }
    list.replaceChildren(...trips.map((t) => el("li", { class: "clickable", onclick: () => { tripsDialog.close(); showTrip(m, t); } },
      el("div", { class: "grow" },
        el("div", { class: "title" }, tripTitle(t), t.ongoing ? el("span", { class: "chip" }, "Under way") : null),
        el("div", { class: "sub" }, `${dayOf(t.start)} ${hm(t.start)}${t.ongoing ? "" : "–" + hm(t.end)} · ${fmtDuration(t.end - t.start)} · ${fmtDistance(t.distance)}`),
        el("div", { class: "sub" }, `Average ${fmtSpeed(t.avgSpeed)} · top ${fmtSpeed(t.topSpeed)}`)))));
    // Street names are looked up on the server in the background: ask once more shortly.
    const unnamed = trips.some((t) => (!t.from && !t.fromNear) || (!t.ongoing && !t.to && !t.toNear));
    if (unnamed && !again) setTimeout(() => { if (tripsDialog.open) openTrips(m, true); }, 4000);
  } catch (err) {
    list.replaceChildren(el("li", { class: "muted" }, err.message));
  }
}

function showTrip(m, t) {
  clearTrip();
  trailLayer?.remove();
  const pts = t.points.map((p) => [p.lat, p.lon]);
  tripLayer = L.layerGroup([
    L.polyline(pts, { color: m.color, weight: 5, opacity: 0.85 }),
    L.circleMarker(pts[0], { radius: 6, color: m.color, fillColor: "#fff", fillOpacity: 1, weight: 3 }),
    L.circleMarker(pts[pts.length - 1], { radius: 6, color: "#fff", fillColor: m.color, fillOpacity: 1, weight: 3 }),
  ]).addTo(map);
  map.fitBounds(L.latLngBounds(pts), { padding: [50, 50], maxZoom: 17 });
  tripPill = el("div", { class: "pick-hint trip-pill" },
    `${m.name}: ${tripTitle(t)} · ${fmtDuration(t.end - t.start)} · ${fmtDistance(t.distance)}`,
    el("button", { type: "button", class: "link", onclick: clearTrip }, "Close"));
  $("#map").append(tripPill);
}

// ---- icon picker: an emoji (or the initial) on a color ----

const ICON_COLORS = ["#e6194b", "#c2185b", "#ff6f61", "#f58231", "#ff9000", "#e0a100", "#c0ca33", "#3cb44b", "#1e5631", "#00a88c", "#00e3bd", "#469990",
  "#0fa3c2", "#4363d8", "#1a237e", "#6e48d6", "#911eb4", "#f032e6", "#ff8fab", "#a85c6f", "#9a6324", "#5d4037", "#607d8b", "#2b2b2b"];
const ICON_EMOJI = [
  ["Faces", "😀 😎 🤓 🥳 😇 🤠 🙂 😺 👻 🤖 👽 🎃"],
  ["People", "👩 👨 🧑 👧 👦 👶 👵 👴 🧔 👸 🤴 🦸"],
  ["Animals", "🐶 🐱 🦊 🐻 🐼 🐨 🐯 🦁 🐮 🐷 🐸 🐵 🐔 🐧 🦉 🦄 🐝 🦋 🐢 🐙 🐬 🐳 🦈 🦖"],
  ["Nature", "🌸 🌻 🌵 🌲 🍀 🍁 🌈 ⭐ 🌙 ☀️ ⚡ ❄️ 🔥 🌊"],
  ["Food", "🍎 🍓 🍉 🍕 🍔 🌮 🍩 🍪 🧁 ☕ 🍦 🥑"],
  ["Activities", "⚽ 🏀 🏈 ⚾ 🎾 🏐 🎮 🎸 🎨 📚 🎣 🏄 🚴 🧗 🏕️ 🎯"],
  ["Travel", "🚗 🚙 🏍️ 🚲 🛴 🚌 🚂 ✈️ 🚀 ⛵ 🏠 🏫"],
  ["Symbols", "❤️ 🧡 💛 💚 💙 💜 🖤 💎 👑 🎵 🍄 🌟"],
];
const iconDialog = $("#icon-dialog");
iconDialog.querySelectorAll("[data-close]").forEach((b) => b.addEventListener("click", () => iconDialog.close()));
let iconTarget = null, pickedEmoji = "", pickedColor = "";
function renderIconPreview() {
  const p = $("#icon-preview");
  p.style.background = pickedColor;
  p.className = "avatar big" + (pickedEmoji ? " emoji" : "");
  p.textContent = pickedEmoji || initial(iconTarget.name);
  document.querySelectorAll("#icon-colors button").forEach((b) => b.classList.toggle("chosen", b.dataset.color === pickedColor));
  document.querySelectorAll("#icon-emoji button").forEach((b) => b.classList.toggle("chosen", b.dataset.emoji === pickedEmoji));
}
function openIconPicker(m) {
  iconTarget = m;
  pickedEmoji = m.emoji || "";
  pickedColor = (m.color || "").toLowerCase();
  $("#icon-title").textContent = `Icon for ${m.name}`;
  $("#icon-colors").replaceChildren(...ICON_COLORS.map((c) =>
    el("button", { type: "button", class: "swatch", "data-color": c, style: `background:${c}`, "aria-label": `Color ${c}`,
      onclick: () => { pickedColor = c; renderIconPreview(); } })));
  const cell = (e, label) => el("button", { type: "button", class: "emoji-cell", "data-emoji": e, onclick: () => { pickedEmoji = e; renderIconPreview(); } }, label);
  $("#icon-emoji").replaceChildren(
    el("div", { class: "emoji-group" }, el("h3", {}, "Icon"), el("div", { class: "emoji-grid" }, cell("", initial(m.name)))),
    ...ICON_EMOJI.map(([title, list]) => el("div", { class: "emoji-group" }, el("h3", {}, title),
      el("div", { class: "emoji-grid" }, ...list.split(" ").map((e) => cell(e, e))))));
  renderIconPreview();
  iconDialog.showModal();
}
$("#icon-save").addEventListener("click", async () => {
  try {
    await api("PATCH", `/api/admin/members/${encodeURIComponent(iconTarget.id)}`, { emoji: pickedEmoji, color: pickedColor });
    iconDialog.close();
    refresh();
  } catch (err) { alert(err.message); }
});

// A member code signs an existing person in on a new device as themselves (their lists, points and
// settings come with them); it isn't an invite for someone new. One use, a few days, and making a new
// one stops the old one working.
async function resetSignIn(m) {
  const kid = m.access === "younger_child";
  if (!confirm(kid ? `Make a new member code for ${m.name}? Any older code for them stops working.`
    : `Make a member code that lets ${m.name} choose a new password and sign in on a device? Any older code for them stops working.`)) return;
  try {
    const inv = await api("POST", `/api/admin/members/${encodeURIComponent(m.id)}/reset`);
    showLink(inv, `Member code for ${m.name}`,
      kid ? `On ${m.name}'s new device, open FamLogic, enter this server and the member code. It signs in as ${m.name}, with everything they had, not as someone new. It works once and expires in a few days.`
        : `On ${m.name}'s device, open FamLogic, enter this server and the member code (or open the link). They choose a new password and keep their place in the family. It works once and expires in a few days.`,
      true);
    refresh();
  } catch (err) { alert(err.message); }
}

async function removeMember(m) {
  if (!confirm(`Remove ${m.name}? Their phone will stop sharing and need a new invite to rejoin.`)) return;
  try { await api("DELETE", `/api/admin/members/${encodeURIComponent(m.id)}`); refresh(); }
  catch (err) { alert(err.message); }
}

async function cancelInvite(inv) {
  try { await api("DELETE", `/api/admin/invites/${encodeURIComponent(inv.code)}`); refresh(); }
  catch (err) { alert(err.message); }
}

async function copy(text) {
  try { await navigator.clipboard.writeText(text); }
  catch (_) { prompt("Copy this link:", text); }
}

const dialog = $("#invite-dialog");
$("#invite-btn").addEventListener("click", () => {
  $("#invite-form").hidden = false;
  $("#invite-result").hidden = true;
  $("#invite-name").value = "";
  $("#invite-access").value = "parent"; $("#invite-friend-note").hidden = true;
  const sel = $("#invite-circle");
  sel.replaceChildren(...circles.map((c) => el("option", { value: c.id }, c.name)));
  if (circleFilter) sel.value = circleFilter;
  $("#invite-circle-label").hidden = circles.length < 2;
  dialog.showModal();
});
dialog.querySelectorAll("[data-close]").forEach((b) => b.addEventListener("click", () => dialog.close()));
$("#invite-form").addEventListener("submit", async (e) => {
  e.preventDefault();
  try {
    const access = $("#invite-access").value;
    const inv = await api("POST", "/api/admin/invites", { name: $("#invite-name").value, circleId: $("#invite-circle").value, access });
    showLink(inv, "Invite ready", access === "younger_child"
      ? "Open this link on their phone or tablet (or scan the code). No password needed: it signs that device in as them. It works once and expires in a few days."
      : "Send this link to their phone. It works once and expires in a few days.");
    refresh();
  } catch (err) {
    alert(err.message);
  }
});
// Shows a freshly made invite or reset link in the dialog.
function showLink(inv, title, text, member) {
  $("#result-title").textContent = title;
  $("#result-text").textContent = text;
  $("#code-label").textContent = member ? "Member code" : "Invite code";
  $("#copy-code").textContent = "Copy";
  $("#invite-link").value = inv.link;
  $("#invite-code").textContent = inv.code;
  $("#invite-server").textContent = new URL(inv.link).origin;
  // QR code of the link, so a phone can scan it from the screen.
  try {
    const qr = qrcode(0, "M");
    qr.addData(inv.link);
    qr.make();
    $("#invite-qr").src = qr.createDataURL(6, 2);
    $("#invite-qr").parentElement.hidden = false;
  } catch (_) {
    $("#invite-qr").parentElement.hidden = true;
  }
  $("#invite-form").hidden = true;
  $("#invite-result").hidden = false;
  if (!dialog.open) dialog.showModal();
}

$("#copy-code").addEventListener("click", async () => {
  await copy($("#invite-code").textContent);
  $("#copy-code").textContent = "Copied";
  setTimeout(() => ($("#copy-code").textContent = "Copy"), 1500);
});

$("#copy-link").addEventListener("click", async () => {
  await copy($("#invite-link").value);
  $("#copy-link").textContent = "Copied";
  setTimeout(() => ($("#copy-link").textContent = "Copy"), 1500);
});

// ---- sections: the rail, and the pages besides Map ----

// Simple line icons (inherit the text color).
const ICONS = {
  filter: '<path d="M4 6h16M7 12h10M10 18h4"/>',
  home: '<path d="M3 11 12 4l9 7"/><path d="M5.5 9.5V20h4.5v-6h4v6h4.5V9.5"/>',
  pin: '<path d="M12 21s-7-6.3-7-11.3a7 7 0 0 1 14 0C19 14.7 12 21 12 21z"/><circle cx="12" cy="9.7" r="2.6"/>',
  chat: '<path d="M4 5.5h16v10.5H10l-6 4.5z"/>',
  calendar: '<rect x="3.5" y="5.5" width="17" height="15" rx="2.5"/><path d="M3.5 10h17M8 3.5v4M16 3.5v4"/>',
  check: '<rect x="4" y="4" width="16" height="16" rx="3.5"/><path d="m8 12.3 2.8 2.8L16.2 9"/>',
  chores: '<path d="M18.5 3.5 13.2 11"/><path d="M10.2 11.4l5.2 3.4c-1.4 2.6-4.6 5.4-10.9 5.7.6-5.1 3.3-7.9 5.7-9.1z"/><path d="M8.6 15.2c0 1.6-.5 2.8-1.5 4M11.4 15.6c-.3 1.5-.9 2.6-1.9 3.6"/>',
  todo: '<path d="M5 12.5l4.5 4.5L19.5 7"/>',
  checklist: '<rect x="3.5" y="3.5" width="5" height="4" rx="1"/><path d="M4.7 5.6l1 1 1.6-2"/><rect x="3.5" y="10" width="5" height="4" rx="1"/><rect x="3.5" y="16.5" width="5" height="4" rx="1"/><path d="M11.5 5.5h9M11.5 12h9M11.5 18.5h9"/>',
  chore: '<path d="M15.5 5.94A7 7 0 1 1 5.94 8.5"/><path d="M5.94 11.7V8.5l-2.77 1.6"/>',
  routine: '<path d="M5.42 9.61A7 7 0 0 1 18.58 9.61"/><path d="M16.13 7.55l2.45 2.06.55-3.16"/><path d="M18.58 14.39A7 7 0 0 1 5.42 14.39"/><path d="M7.87 16.45l-2.45-2.06-.55 3.16"/>',
  cycle: '<path d="M3 12a9 9 0 0 1 9-9 9.75 9.75 0 0 1 6.74 2.74L21 8"/><path d="M21 3v5h-5"/><path d="M21 12a9 9 0 0 1-9 9 9.75 9.75 0 0 1-6.74-2.74L3 16"/><path d="M8 16H3v5"/>',
  tv: '<rect x="3" y="5" width="18" height="12" rx="2.5"/><path d="M8.5 20.5h7M12 17v3.5"/>',
  walk: '<circle cx="13" cy="4.5" r="1.8"/><path d="m9.5 21 2.5-6.5 2.5 2.5V21M8 11l3-3.5h3l2.5 3.5 2.5 1M11 7.5 9.5 13l-2 2"/>',
  car: '<path d="M4 16.5v-4l2-5.2A2 2 0 0 1 7.9 6h8.2a2 2 0 0 1 1.9 1.3l2 5.2v4H4z"/><path d="M4 12.5h16"/><circle cx="7.5" cy="16.5" r="1.8"/><circle cx="16.5" cy="16.5" r="1.8"/>',
  wallet: '<rect x="3.5" y="6" width="17" height="13" rx="2.5"/><path d="M3.5 9.5h17M15.5 14h2"/><path d="M6 6l9-2.5 1 2.5"/>',
  paw: '<circle cx="7" cy="10" r="1.7"/><circle cx="10.3" cy="6.5" r="1.7"/><circle cx="13.7" cy="6.5" r="1.7"/><circle cx="17" cy="10" r="1.7"/><path d="M12 11.5c-2.6 0-5 3.4-5 5.7 0 1.6 1.4 2.3 2.7 2.3.9 0 1.5-.5 2.3-.5s1.4.5 2.3.5c1.3 0 2.7-.7 2.7-2.3 0-2.3-2.4-5.7-5-5.7z"/>',
  idcard: '<rect x="3.5" y="5.5" width="17" height="13" rx="2.5"/><circle cx="9" cy="11" r="2"/><path d="M5.8 16c.6-1.6 1.8-2.4 3.2-2.4s2.6.8 3.2 2.4M14.5 10h3M14.5 13.5h3"/>',
  house: '<path d="M3.5 11 12 4l8.5 7"/><path d="M5.5 9.5V20h13V9.5"/><path d="M10 20v-5h4v5"/>',
  book: '<path d="M6.5 3.5h11a1 1 0 0 1 1 1v15a1 1 0 0 1-1 1h-11a2 2 0 0 1-2-2v-13a2 2 0 0 1 2-2z"/><circle cx="12" cy="10" r="2.2"/><path d="M8.5 16c.7-1.7 2-2.5 3.5-2.5s2.8.8 3.5 2.5M4.5 7.5h-1M4.5 12h-1M4.5 16.5h-1"/>',
  volume: '<path d="M4 9.5h3.5L12 5.5v13l-4.5-4H4z"/><path d="M15.5 9a4 4 0 0 1 0 6M18 6.5a7.5 7.5 0 0 1 0 11"/>',
  mic: '<rect x="9" y="3.5" width="6" height="11" rx="3"/><path d="M5.5 11.5a6.5 6.5 0 0 0 13 0M12 18v2.5"/>',
  "mic-off": '<rect x="9" y="3.5" width="6" height="11" rx="3"/><path d="M5.5 11.5a6.5 6.5 0 0 0 13 0M12 18v2.5M4 4l16 16"/>',
  bell: '<path d="M6 16.5V11a6 6 0 0 1 12 0v5.5l1.5 1.5h-15z"/><path d="M10 20.5a2 2 0 0 0 4 0"/>',
  deskbell: '<path d="M12 5.2v2.3M10.2 4.6h3.6M4.5 16.5a7.5 7.5 0 0 1 15 0z"/><path d="M3 19.5h18"/>',
  hangup: '<path d="M3.5 14.5c4.8-4.4 12.2-4.4 17 0l-2 2.5-3.2-1.3v-2.4a10 10 0 0 0-6.6 0v2.4L5.5 17z"/>',
  spark: '<g fill="currentColor" stroke="none"><circle cx="12" cy="5.3" r="2.9"/><path d="M12 10 9 8.5v3zM12 10l3-1.5v3z"/><path d="M7.2 12.7Q12 11.5 16.8 12.7L17.6 21.5h-4.4L12 16.2l-1.2 5.3H6.4z"/></g>',
  sos: '<path fill="currentColor" stroke="none" fill-rule="evenodd" d="M12 6.2a5.8 5.8 0 1 1 0 11.6a5.8 5.8 0 1 1 0-11.6ZM11.05 9.1a.95 .95 0 0 1 1.9 0L12.75 12.6a.75 .75 0 0 1-1.5 0ZM12 13.9a1.05 1.05 0 1 1 0 2.1a1.05 1.05 0 1 1 0-2.1Z"/><path d="M18.9 8.2A8 8 0 0 1 18.9 15.8M5.1 15.8A8 8 0 0 1 5.1 8.2M21.4 6.4A11 11 0 0 1 21.4 17.6M2.6 17.6A11 11 0 0 1 2.6 6.4"/>',
  star: '<path d="m12 3.5 2.6 5.6 6 .6-4.5 4.1 1.3 6-5.4-3.1-5.4 3.1 1.3-6L3.4 9.7l6-.6z"/>',
  meal: '<path d="M7 3.5v17M4.5 3.5v5a2.5 2.5 0 0 0 5 0v-5M17 20.5V3.5c-2.5 1.5-3.5 5-3.5 8.5h3.5"/>',
  people: '<circle cx="9" cy="8.5" r="3.2"/><path d="M3 20c0-3.6 2.7-6.2 6-6.2s6 2.6 6 6.2"/><circle cx="17" cy="9.5" r="2.5"/><path d="M15.8 14.3c2.9.1 5.2 2.3 5.2 5.7"/>',
  device: '<rect x="7" y="2.5" width="10" height="19" rx="2.5"/><path d="M11 18.5h2"/>',
  camera: '<path d="M4 8.5h3l1.6-2.5h6.8L17 8.5h3v11H4z"/><circle cx="12" cy="13.5" r="3.3"/>',
  storm: '<path d="M7 16.5H6a4 4 0 1 1 .7-7.9A5.5 5.5 0 0 1 17.4 8 4 4 0 0 1 18 16h-1"/><path d="m12.5 12-2.5 4.5h3.5L11 21"/>',
  sun: '<circle cx="12" cy="12" r="4"/><path d="M12 2.5v2M12 19.5v2M2.5 12h2M19.5 12h2M5.3 5.3l1.4 1.4M17.3 17.3l1.4 1.4M5.3 18.7l1.4-1.4M17.3 6.7l1.4-1.4"/>',
  note: '<path d="M5 4h14v11l-5 5H5z"/><path d="M14 20v-5h5"/>',
  close: '<path d="M6.5 6.5l11 11M17.5 6.5l-11 11"/>',
  link: '<path d="M10 14a4 4 0 0 0 5.7 0l3-3a4 4 0 0 0-5.7-5.7l-1 1"/><path d="M14 10a4 4 0 0 0-5.7 0l-3 3a4 4 0 0 0 5.7 5.7l1-1"/>',
  smile: '<circle cx="12" cy="12" r="8.5"/><path d="M8.5 14c.8 1.4 2 2.1 3.5 2.1s2.7-.7 3.5-2.1"/><path d="M9.2 9.6v.6M14.8 9.6v.6"/>',
  chevron: '<path d="M7 10l5 5 5-5"/>',
  trash: '<path d="M4.5 7h15M9.5 7V4.5h5V7M6.5 7l1 13h9l1-13M10.5 11v5.5M13.5 11v5.5"/>',
  print: '<path d="M7 9V3.5h10V9"/><rect x="3.5" y="9" width="17" height="7.5" rx="2"/><path d="M7 14h10v6.5H7z"/>',
  key: '<circle cx="8" cy="15" r="4"/><path d="m10.8 12.2 8.7-8.7M16.5 6.5l2.5 2.5M14 9l2 2"/>',
  grid: '<rect x="4" y="4" width="6.5" height="6.5" rx="1.5"/><rect x="13.5" y="4" width="6.5" height="6.5" rx="1.5"/><rect x="4" y="13.5" width="6.5" height="6.5" rx="1.5"/><rect x="13.5" y="13.5" width="6.5" height="6.5" rx="1.5"/>',
  wrench: '<path d="M14.7 6.3a4 4 0 0 0-5.4 5.2L3.5 17.3a1.8 1.8 0 0 0 2.6 2.6l5.8-5.8a4 4 0 0 0 5.2-5.4l-2.5 2.5-2.3-.6-.6-2.3z"/>',
  gear: '<path d="M19.21 10.34 L21.70 10.64 L21.70 13.36 L19.21 13.66 L18.28 15.92 L19.83 17.90 L17.90 19.83 L15.92 18.28 L13.66 19.21 L13.36 21.70 L10.64 21.70 L10.34 19.21 L8.08 18.28 L6.10 19.83 L4.17 17.90 L5.72 15.92 L4.79 13.66 L2.30 13.36 L2.30 10.64 L4.79 10.34 L5.72 8.08 L4.17 6.10 L6.10 4.17 L8.08 5.72 L10.34 4.79 L10.64 2.30 L13.36 2.30 L13.66 4.79 L15.92 5.72 L17.90 4.17 L19.83 6.10 L18.28 8.08Z" stroke-linejoin="round"/><circle cx="12" cy="12" r="3"/>',
};
const icon = (name) => `<svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.8" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true">${ICONS[name] || ""}</svg>`;
// The same icon as an element, for el() children (icon() is markup, for innerHTML).
const iconNode = (name) => { const t = document.createElement("template"); t.innerHTML = icon(name); return t.content.firstChild; };
document.querySelectorAll("[data-icon]").forEach((s) => { s.innerHTML = icon(s.dataset.icon); });

let modules = [];      // from /api/admin/modules: id, name, description, available, enabled
let modulesLoaded = false;
const MODULE_ICONS = { thereabouts: "pin", chat: "chat", calendar: "calendar", tasks: "todo", todos: "checklist", chores: "chore", meals: "meal", display: "tv", agents: "spark", routines: "routine", outings: "walk", garage: "car", ledger: "wallet", pets: "paw", profiles: "idcard", homestead: "house", meetings: "people", contacts: "book", maintenance: "wrench", fuel: "car", progress: "star" };
const moduleInfo = (id) => modules.find((m) => m.id === id);
const moduleOn = (id) => !modulesLoaded || !!(moduleInfo(id) || {}).enabled;

// What's coming in each module, for its placeholder page.
const MODULE_PLANS = {
  outings: ["Family walks, and each person's runs and bike rides: route, distance, time and pace.", "Steps from the phone or Pebble, for anyone who wants them shown (on Home, tiles, the watch).", "Meals and macros: log what you ate by voice or from Meals' recipes; ties into groceries and the meal plan.", "Health data from the phone (Health Connect) and Pebble: sleep, heart rate, weight, and whatever else you choose to track.", "Each part switches on or off, per person."],
  garage: ["Each car as a note: fuel, mileage and service, with graphs and averages over time.", "Tell Steward \"I just filled up the Sienna, 15 gallons, $56\" and it's logged.", "Oil changes and maintenance as reminders on the calendar. Later: OBD-II."],
  ledger: ["Bills (here now, in the console): what goes out each month, ticked when paid.", "Flexible spending and paying off debt (snowball, avalanche), with interest.", "Bills on the calendar and as reminders, and in the app.", "Grocery receipts by photo or by voice; SimpleFIN or bank statements to import."],
  pets: ["Feeding and walks as routines or chores, medicines, vet visits and shots as reminders.", "One printable page for a pet sitter."],
  profiles: ["Allergies, medicines, sleep and naps, likes and dislikes, birthday, sizes.", "Parents' names, phone numbers and emergency contacts.", "One printable page for babysitters and grandparents."],
  homestead: ["Trash and recycling day on the calendar, and as a chore if you like.", "Air filters, smoke alarms, gutters and the other upkeep a home needs, owned or rented, as reminders."],
  contacts: ["The family's address book as notes, synced with phones over CardDAV.", "Linked to people, pets, cars and the home (the vet, the mechanic, the plumber)."],
};

const accessOpen = new Set();   // whose Family panels are open
let view = "";
// Tasks: everything to do in one place. To-Do (to-dos and lists), Chores and Routines are its
// parts, each on its own tab, with "Mine" first: what's yours to do now, from all three.
const TASK_PARTS = ["todos", "chores", "routines"];
let tasksTab = (() => { try { return localStorage.getItem("tasksTab") || ""; } catch (_) { return ""; } })();
function setTasksTab(t) { tasksTab = t; try { localStorage.setItem("tasksTab", t); } catch (_) {} }
let myTasksDrawn = "";
let myTasksFilter = "all";

async function renderTasks(box, force = false) {
  const tabs = [["mine", "Tasks"], ["todos", "Checklists"], ["chores", "Chores"], ["routines", "Routines"]]
    .filter(([k]) => (k === "mine" ? !!me.member : moduleOn(k)));
  if (!tabs.length) { box.replaceChildren(el("p", { class: "muted" }, "Nothing here for you.")); return; }
  if (!tabs.some(([k]) => k === tasksTab)) setTasksTab(tabs[0][0]);
  let bar = box.querySelector(":scope > .tasks-head"), body = box.querySelector(":scope > .tasks-body");
  if (!bar || !body) {
    bar = el("div", { class: "tasks-head" });
    body = el("div", { class: "tasks-body" });
    box.replaceChildren(bar, body);
  }
  // Four tabs along the top (Tasks · Checklists · Chores · Routines), Tasks first; on Tasks, a filter
  // button at the top right narrows it to one kind.
  const names = Object.fromEntries(tabs);
  const kindNames = { todos: "Checklist items", chores: "Chores", routines: "Routine steps" };
  const kinds = [["all", "Everything"], ...TASK_PARTS.filter((k) => moduleOn(k)).map((k) => [k, kindNames[k] || names[k] || k])];
  const narrowed = tasksTab === "mine" && myTasksFilter !== "all";
  const groups = tasksTab === "mine" && kinds.length > 2 ? [{ title: "On Tasks", items: kinds.map(([k, t]) => [k, k === "all" ? t : t + " only"]), on: myTasksFilter,
    pick: (k) => { myTasksFilter = k; renderTasks(box, true); } }] : [];
  const pick = (k) => { if (k !== tasksTab) { setTasksTab(k); renderTasks(box, true); } };
  const tabBar = el("div", { class: "tasks-tabs", role: "tablist", "aria-label": "Tasks" }, ...tabs.map(([k, t]) => el("button", {
    type: "button", role: "tab", class: "tasks-tab", "aria-selected": String(k === tasksTab), tabindex: k === tasksTab ? "0" : "-1", onclick: () => pick(k),
    onkeydown: (ev) => {
      const i = tabs.findIndex(([x]) => x === k), j = ev.key === "ArrowRight" ? i + 1 : ev.key === "ArrowLeft" ? i - 1 : -9;
      if (j === -9 || !tabs[(j + tabs.length) % tabs.length]) return;
      ev.preventDefault(); pick(tabs[(j + tabs.length) % tabs.length][0]);
      requestAnimationFrame(() => box.querySelector('.tasks-tab[aria-selected="true"]')?.focus());
    } }, t)));
  bar.replaceChildren(tabs.length > 1 ? tabBar : el("h2", { class: "tasks-showing" }, names[tasksTab]), groups.length ? filterMenu(groups, narrowed) : "");
  // A new tab starts from an empty page, so one part never lingers on another's.
  if (body.dataset.module !== tasksTab) {
    body.dataset.module = tasksTab;
    body.replaceChildren();
    choreBoardDrawn = listsDrawn = myTasksDrawn = "";
  }
  if (tasksTab === "mine") return renderMyTasks(body, force);
  if (tasksTab === "todos") return renderLists(body, force);
  if (tasksTab === "chores") return renderChoreBoard(body, force);
  if (tasksTab === "routines") return renderRoutines(body, force);
}

function filterIcon() { const i = el("span", { class: "filter-icon", "aria-hidden": "true" }); i.innerHTML = icon("filter"); return i; }

// A filter button and its menu: groups of choices (one picked in each), shown on demand. Keyboard:
// Enter or Space opens it, arrows move, Escape closes; each choice says whether it's the one on.
function filterMenu(groups, active) {
  const btn = el("button", { type: "button", class: "filter-btn" + (active ? " on" : ""), "aria-haspopup": "menu", "aria-expanded": "false",
    "aria-label": "Filter" + (active ? " (narrowed)" : "") }, filterIcon(), "Filter");
  const menu = el("div", { class: "filter-menu", role: "menu", hidden: "" });
  for (const g of groups) {
    menu.append(el("div", { class: "filter-group", role: "presentation" }, g.title));
    for (const [k, t] of g.items) menu.append(el("button", { type: "button", role: "menuitemradio", "aria-checked": String(k === g.on), class: "filter-item",
      onclick: () => { close(); g.pick(k); } }, el("span", { class: "check", "aria-hidden": "true" }, k === g.on ? "✓" : ""), t));
  }
  const items = () => [...menu.querySelectorAll(".filter-item")];
  const outside = (ev) => { if (!wrap.contains(ev.target)) close(); };
  function close() { menu.hidden = true; btn.setAttribute("aria-expanded", "false"); document.removeEventListener("pointerdown", outside); }
  function open() { menu.hidden = false; btn.setAttribute("aria-expanded", "true"); document.addEventListener("pointerdown", outside); (items().find((b) => b.getAttribute("aria-checked") === "true") || items()[0]).focus(); }
  btn.addEventListener("click", () => (menu.hidden ? open() : close()));
  menu.addEventListener("keydown", (ev) => {
    const list = items(), i = list.indexOf(document.activeElement);
    if (ev.key === "Escape") { ev.preventDefault(); close(); btn.focus(); }
    else if (ev.key === "ArrowDown") { ev.preventDefault(); list[(i + 1) % list.length].focus(); }
    else if (ev.key === "ArrowUp") { ev.preventDefault(); list[(i - 1 + list.length) % list.length].focus(); }
  });
  const wrap = el("div", { class: "filter-wrap" }, btn, menu);
  return wrap;
}

// Mine: my to-dos (on my own list, or tagged to me), my chores that are due, and the steps of
// the routine I'm on now, each ticked right here; a new to-do goes on my own list.
async function renderMyTasks(box, force = false) {
  if (!force && box.contains(document.activeElement) && document.activeElement.matches("input, select, textarea")) return;
  const meId = me.member && me.member.id;
  const get = (on, path) => (on ? api("GET", path).catch(() => null) : Promise.resolve(null));
  const [lists, chores, routines] = await Promise.all([get(moduleOn("todos"), "/api/lists"), get(moduleOn("chores"), "/api/chores"), get(moduleOn("routines"), "/api/routines")]);
  if (box.dataset.module !== "mine") return; // the tab changed while loading
  const sig = JSON.stringify([lists, chores, routines, myTasksFilter]);
  if (!force && sig === myTasksDrawn && box.childElementCount) return;
  myTasksDrawn = sig;
  const redraw = () => renderMyTasks(box, true);
  const act = async (method, path, body) => { try { await api(method, path, body); redraw(); } catch (err) { alert(err.message); } };
  const rows = [];
  // To-dos: open items on my own list, or tagged to me on any list I see.
  const own = lists && (lists.lists || []).find((l) => l.personal && (l.who || []).includes(meId));
  if (lists && ["all", "todos"].includes(myTasksFilter)) {
    for (const l of lists.lists || []) {
      for (const it of l.items || []) {
        if (it.done || it.notYet || !(l === own || it.who === meId || (l.each && !it.who && (l.who || []).includes(meId)))) continue;
        rows.push({ kind: "todos", sort: it.due || "9999", title: it.text, sub: [l === own ? "My tasks" : l.title, it.due ? "due " + it.due : ""].filter(Boolean).join(" · "),
          tick: () => act("POST", `/api/lists/${l.id}/items/${encodeURIComponent(it.id)}`, { done: true }) });
      }
    }
  }
  // Chores: mine (or anyone's), due today or before, not finished.
  if (chores && ["all", "chores"].includes(myTasksFilter)) {
    for (const c of chores.chores || []) {
      if (c.finished || c.notYet || !c.due || c.due > chores.today || ((c.who || []).length && !c.who.includes(meId))) continue;
      rows.push({ kind: "chores", sort: c.due, title: c.title, sub: ["Chore", c.due < chores.today ? "overdue since " + c.due : "due today", c.stars ? "⭐ " + c.stars : ""].filter(Boolean).join(" · "),
        tick: () => act("POST", `/api/chores/${c.id}/done`, {}) });
    }
  }
  // Routines: the steps left of the ones on for me now.
  if (routines && ["all", "routines"].includes(myTasksFilter)) {
    const on = ((routines.active || {})[meId] || []).concat(routines.now && routines.now[meId] ? [routines.now[meId]] : []);
    for (const r of (routines.routines || []).filter((x) => on.includes(x.id))) {
      for (const st of r.items || []) {
        if (st.done) continue;
        rows.push({ kind: "routines", sort: "0000", title: (st.emoji ? st.emoji + " " : "") + st.text, sub: "Routine · " + r.title + (st.missed ? " · ⚑ missed last time" : ""),
          tick: () => act("POST", `/api/routines/${r.id}/items/${encodeURIComponent(st.id)}`, { done: true }) });
      }
    }
  }
  rows.sort((a, b) => a.sort.localeCompare(b.sort));
  // New To-Do (on my own list) and New List.
  // A quick task: just for me (on my own list, nobody tagged), no due date, until I tick it.
  const text = el("input", { placeholder: "A new task, e.g. Call the dentist", maxlength: "200", "aria-label": "New task" });
  const add = el("form", { class: "row my-add" }, text, el("button", { type: "submit" }, "Add"));
  add.addEventListener("submit", async (ev) => {
    ev.preventDefault();
    if (!text.value.trim() || !own) return;
    try { await api("POST", `/api/lists/${own.id}/items`, { text: text.value.trim() }); text.value = ""; redraw(); } catch (err) { alert(err.message); }
  });
  const newList = el("button", { type: "button", class: "link", onclick: async () => {
    const title = (prompt("What's the new checklist called? (e.g. Packing, Hardware store)") || "").trim();
    if (!title) return;
    try { await api("POST", "/api/lists", { title, kind: "list" }); setTasksTab("todos"); renderTasks(box.parentElement, true); } catch (err) { alert(err.message); }
  } }, "+ New checklist");
  if (own) if (moduleOn("todos")) add.append(newList);
  box.replaceChildren(
    own ? add : (moduleOn("todos") ? newList : null),
    rows.length ? el("ul", { class: "list" }, ...rows.map((r) => {
      const box = el("input", { type: "checkbox", class: "tick", "aria-label": "Done: " + r.title });
      box.addEventListener("change", r.tick);
      return el("li", {}, box, el("div", { class: "grow" }, el("div", { class: "title" }, r.title), el("div", { class: "sub" }, r.sub)));
    })) : el("p", { class: "muted" }, "Nothing to do right now."));
  box.querySelector(":scope > ul.list")?.classList.add("task-cards");
}

// Addresses use the modules' current names; the internal ids (and old bookmarks) stay as they were.
const ROUTE_NAMES = { thereabouts: "map", ledger: "budget", outings: "health" };
const ROUTE_IDS = Object.fromEntries(Object.entries(ROUTE_NAMES).map(([id, r]) => [r, id]));
const routeOf = (id) => ROUTE_NAMES[id] || id;
function viewFromHash() { const r = location.hash.replace(/^#\/?/, "").split("/")[0]; return ROUTE_IDS[r] || r; }

function showView(name) {
  if (!name) { try { name = localStorage.getItem("view") || ""; } catch (_) {} }
  if (!name) name = "home";
  // Access & Control is part of Family now (old links still open the person).
  if (name === "access") { const id = location.hash.split("/")[2]; if (id) accessOpen.add(id); name = "family"; }
  // To-Do, Chores and Routines are in Tasks now: old links open Tasks on that part.
  if (TASK_PARTS.includes(name) || name === "mine") { setTasksTab(name); name = "tasks"; }
  // Home care and Vehicles are areas of Maintenance now: old links open it on that area.
  if (["homestead", "garage"].includes(name) && moduleOn("maintenance")) { setMaintTab(name); name = "maintenance"; }
  if (!isAdmin() && name === "devices") name = "home";
  const known = ["home", "family", "devices", "settings"].includes(name) || !!moduleInfo(name) || name === "thereabouts" || (name === "tools" && toolsOn());
  if (!known || ((moduleInfo(name) || name === "thereabouts") && !moduleOn(name))) name = "home";
  view = name;
  try { localStorage.setItem("view", name); } catch (_) {}
  const route = routeOf(name);
  if (location.hash.replace(/^#\/?/, "").split("/")[0] !== route) history.replaceState(null, "", "#/" + route);
  const built = (moduleInfo(name) || {}).available;
  const pageName = name === "chat" && built ? "chat" : ((moduleInfo(name) && name !== "thereabouts") || name === "tools" ? "module" : name);
  document.querySelectorAll("[data-page]").forEach((p) => { p.hidden = p.dataset.page !== pageName; });
  // A tool without its own place in the bar is shown under Tools.
  const railName = TOOL_IDS.includes(name) && !document.querySelector(`.rail a[data-view="${name}"]:not([hidden])`) ? "tools" : name;
  document.querySelectorAll(".rail a[data-view]").forEach((a) => {
    if (a.dataset.view === railName) a.setAttribute("aria-current", "page");
    else a.removeAttribute("aria-current");
  });
  closeMenu();
  if (name === "thereabouts" && map) setTimeout(() => { map.invalidateSize(); if (!fittedOnce) fitEveryone(); }, 0);
  renderView();
  assistantFab();
}
window.addEventListener("hashchange", () => showView(viewFromHash()));

// The rail's module sections in this browser's order (Settings → Look), Home first.
// The usual order: the day-to-day things first (what's on, talk, where), then the household, then the rest.
const DEFAULT_NAV = ["calendar", "chat", "thereabouts", "tasks", "meals", "profiles", "maintenance", "homestead", "garage", "tools", "meetings", "ledger", "outings", "display"]
  .filter((v) => document.querySelector(`.rail a[data-view="${v}"]`))
  .concat([...document.querySelectorAll(".rail a[data-module]")].map((a) => a.dataset.view).filter((v) => !["calendar", "chat", "thereabouts", "tasks", "meals", "profiles", "maintenance", "homestead", "garage", "tools", "meetings", "ledger", "outings", "display"].includes(v)));
function navOrder() {
  let saved = [];
  try { saved = JSON.parse(localStorage.getItem("navOrder") || "[]"); } catch (_) {}
  // Before Tasks: To-Do, Chores and Routines each had a place; Tasks takes the first of them.
  saved = saved.map((v) => (TASK_PARTS.includes(v) ? "tasks" : v)).filter((v, i, a) => a.indexOf(v) === i);
  return saved.filter((v) => DEFAULT_NAV.includes(v)).concat(DEFAULT_NAV.filter((v) => !saved.includes(v)));
}
function applyNavOrder() {
  const rail = $("#rail"), sep = rail.querySelector(".rail-sep");
  for (const v of navOrder()) { const a = rail.querySelector(`a[data-view="${v}"]`); if (a) sep.parentNode.insertBefore(a, sep); }
}
function saveNavOrder(order) {
  try { order ? localStorage.setItem("navOrder", JSON.stringify(order)) : localStorage.removeItem("navOrder"); } catch (_) {}
  applyNavOrder(); drawNavOrder();
}
function drawNavOrder() {
  const list = $("#nav-order");
  list.replaceChildren(...navOrder().filter((v) => { const m = moduleInfo(v); return !m || m.enabled; }).map((v) => {
    const a = $("#rail").querySelector(`a[data-view="${v}"]`);
    const name = a.querySelector("span:last-child").textContent;
    // Dragged into place; from the keyboard (or a screen reader), Alt+Up and Alt+Down move it.
    return el("li", { class: "nav-row", "data-id": v, "data-view": v, tabindex: "0", "aria-label": `${name}. Alt+Up or Alt+Down to move it`,
      onkeydown: (ev) => { if (ev.altKey && (ev.key === "ArrowUp" || ev.key === "ArrowDown")) { ev.preventDefault(); move(v, ev.key === "ArrowUp" ? -1 : 1); } } },
      el("span", { class: "handle", "aria-hidden": "true" }, "☰"),
      el("span", { class: "ri", "data-icon": a.querySelector(".ri").dataset.icon }),
      el("span", { class: "grow title" }, name));
  }));
  list.querySelectorAll("[data-icon]").forEach((x) => { x.innerHTML = icon(x.dataset.icon); });
  // Drag a section and the others slide out of the way; the order saves when you let go.
  liveReorder(list, {
    items: ".nav-row", axis: "y",
    onDone: (ids) => {
      const shown = new Set(ids); let k = 0;
      saveNavOrder(navOrder().map((v) => (shown.has(v) ? ids[k++] : v)));
    },
  });
  function move(v, d) {
    const order = navOrder(), i = order.indexOf(v);
    // Step over sections that are switched off, so a press always visibly moves it.
    let j = i + d;
    while (j >= 0 && j < order.length && moduleInfo(order[j]) && !moduleInfo(order[j]).enabled) j += d;
    if (j < 0 || j >= order.length) return;
    order.splice(i, 1); order.splice(j, 0, v);
    saveNavOrder(order);
    const again = $("#nav-order").querySelector(`[data-id="${v}"]`); if (again) again.focus();
  }
}
$("#nav-order-reset").addEventListener("click", () => saveNavOrder(null));
applyNavOrder();

function renderRail() {
  document.querySelectorAll(".rail a[data-module]").forEach((a) => {
    const m = moduleInfo(a.dataset.module);
    // Home care and Vehicles open from Maintenance, the tools from Tools (their pages stay).
    a.hidden = (!!m && !m.enabled) || (!!m && !!m.group && !!moduleInfo(m.group === "tools" ? "progress" : "maintenance"));
    if (m) a.querySelector("span:last-child").textContent = displayName(m);
    const soon = !!m && m.enabled && !m.available;
    a.classList.toggle("soon", soon);
    a.title = soon ? `${m.name}: coming soon` : "";
  });
  const tools = document.querySelector('.rail a[data-view="tools"]');
  if (tools) tools.hidden = !toolsOn();
}

function renderView() {
  if (view === "home") renderHome();
  else if (view === "family") renderFamily();
  else if (view === "devices") renderDevices();
  else if (view === "settings") renderSettings();
  else if (view === "chat" && (moduleInfo("chat") || {}).available) renderChat();
  else if (view === "tools") renderToolsPage();
  else if (moduleInfo(view) && view !== "thereabouts") renderModulePage(view);
}

// Home: a dashboard of everything at once (locations, today, what's coming,
// chores, lists, meals, routines, chats, devices); each panel opens its page.
let homeDrawn = "";
// The tiles as last drawn, so a change to the layout redraws at once, without fetching everything again.
let homeContent = null, homeSigData = "", homeExtra = null;
async function renderHome() {
  if (!homeLayout) await loadHomeLayout();
  $("#home-title").textContent = $("#family-name").textContent || "FamLogic";
  const people = lastMembers.filter((m) => m.role !== "dependent" && m.access !== "display");
  $("#home-sub").textContent = lastMembers.length ? `${people.length} ${people.length === 1 ? "person" : "people"}` : "Nobody has joined yet: invite your family from the Family page.";
  const on = (id) => moduleOn(id) && (moduleInfo(id) || {}).available !== false;
  const midnight = new Date(); midnight.setHours(0, 0, 0, 0);
  const get = (cond, path) => cond ? api("GET", path).catch(() => null) : Promise.resolve(null);
  const [feed, events, chores, lists, meals, routines, profiles, home, maint, progress, wx, screen] = await Promise.all([
    get(true, `/api/feed?from=${midnight.getTime()}&to=${Date.now() + 60000}`),
    get(on("calendar"), `/api/events?from=${midnight.getTime()}&to=${midnight.getTime() + 8 * 86400000}`),
    get(on("chores"), "/api/chores"), get(on("todos"), "/api/lists"), get(on("meals"), "/api/meals"), get(on("routines"), "/api/routines"),
    get(on("profiles"), "/api/profiles"), get(on("homestead"), "/api/home"),
    get(on("maintenance"), "/api/maintenance"), get(on("progress"), "/api/progress"),
    get(on("weatheralerts") && !!me.member, "/api/weather/alerts"),
    get(on("screentime") && isParentHere(), "/api/launcher/screen-report"),
  ]);
  if (view !== "home") return;
  let sig = JSON.stringify([lastMembers.map((m) => [m.id, describe(m), m.sosSince]), feed, events, chores, lists, meals, routines, profiles, home, maint, progress, wx && [wx.watch.on, wx.alerts], screen, chatConvs.map((c) => [c.id, c.unread, c.last && c.last.id]), places.length]);
  const extra = await homeGlance();
  if (view !== "home") return;
  homeSigData = sig; homeExtra = extra;
  sig += JSON.stringify([extra, homeLayout, homeEditing]);
  if (sig === homeDrawn && $("#home-grid").childElementCount) return;
  homeDrawn = sig;
  const name = (id) => (personById(id) || {}).name || "?";
  const time = (ms) => new Date(ms).toLocaleTimeString([], clockOpts());
  const panel = (href, ic, title, body, cls = "") => {
    const a = el("a", { class: "dash-panel " + cls, href });
    const h = el("div", { class: "dash-head" }); h.innerHTML = `<span class="ri">${ic ? icon(ic) : ""}</span>`;
    h.append(el("span", { class: "dash-title" }, title));
    a.append(h, body);
    return a;
  };
  const rows = (items, empty) => items.length ? el("ul", { class: "dash-list" }, ...items) : el("p", { class: "muted small" }, empty);
  const li = (main, sub, extra) => el("li", {}, el("div", { class: "grow" }, el("div", { class: "dash-main" }, main), sub ? el("div", { class: "dash-sub" }, sub) : null), extra || null);
  // Each tile's content, by tile id; the grid puts them in this person's order.
  const out = {};
  if (moduleOn("thereabouts")) {
    const mapTile = el("div", { class: "dash-panel dash-map" }, homeMapBox, el("a", { class: "dash-map-open", href: "#/map" }, "Open the map"));
    out.map = mapTile;
    const sos = people.filter((m) => m.sosSince);
    out.people = (panel("#/map", sos.length ? "sos" : "pin", sos.length ? "SOS" : "Locations",
      rows(people.map((m) => el("li", {}, avatarOf(m), el("div", { class: "grow" }, el("div", { class: "dash-main" }, m.name), el("div", { class: "dash-sub" }, describe(m))))), "Nobody's sharing yet."),
      sos.length ? "sos" : "dash-people"));
  }
  if (feed) {
    const at = (e) => e.place || (places.find((p) => p.id === e.placeId) || {}).name || "a place";
    const label = { arrived: (e) => `got to ${at(e)}`, left: (e) => `left ${at(e)}`, checkin: (e) => "checked in" + (e.note ? `: ${e.note}` : ""),
      sos: () => "sent an SOS", sos_end: () => "is OK", drive_start: () => "started driving", trip: () => "finished a trip",
      chore_done: (e) => `did "${e.title}"`, reward_spent: (e) => `got "${e.title}"`,
      stars: (e) => (e.level < 0 ? `had ${-e.level} ★ taken back` : e.kind === "changed" ? `got ${e.level} more ★` : `got ${e.level} ★`) + ` for "${e.title}"` + (e.note ? ` (${e.note})` : ""),
      routine_end: (e) => (e.note === "all done" ? `finished "${e.title}"` : `'s "${e.title}" ended (${e.note})` + (e.level ? `, ${e.level} not done` : "")),
      barter: (e) => ({ offered: `offered "${e.title}" to ${e.note} for ${e.level} points`, accepted: `'s trade with ${e.note} is on: "${e.title}"`, done: `paid ${e.note} ${e.level} points for "${e.title}"`, undone: `'s trade with ${e.note} was undone` }[e.kind] || "traded a chore") };
    out.today = (panel("#/map", "people", "Today", rows(feed.items.slice(0, 14).map((e) => li(`${e.name} ${(label[e.type] || (() => e.type))(e)}`, time(e.time))), "Nothing yet today.")));
  }
  if (events) out.calendar = (panel("#/calendar", "calendar", displayName(moduleInfo("calendar")),
    rows(events.events.slice(0, 8).map((e) => li(e.title, (new Date(e.start) < new Date(midnight.getTime() + 86400000) ? "Today" : new Date(e.start).toLocaleDateString([], { weekday: "short", day: "numeric" })) + " · " + (e.allDay ? "all day" : time(e.start)) + (e.where ? " · " + e.where : ""))), "Nothing in the next week.")));
  if (chores) {
    const due = chores.chores.filter((c) => !c.finished && (!c.due || c.due <= chores.today));
    out.chores = (panel("#/chores", "chores", displayName(moduleInfo("chores")),
      el("div", {}, rows(due.slice(0, 8).map((c) => li(c.title, c.who.length ? c.who.map(name).join(", ") : "Anyone", c.stars ? el("span", { class: "badge" }, c.stars + " pts") : null)), "Nothing due."),
        Object.keys(chores.stars || {}).length ? el("p", { class: "dash-sub" }, "Points: " + Object.entries(chores.stars).map(([id, n]) => `${name(id)} ${n}`).join(" · ")) : null)));
  }
  if (lists) out.todos = (panel("#/todos", "check", displayName(moduleInfo("todos")),
    rows(lists.lists.slice(0, 6).map((l) => { const open = l.items.filter((i) => !i.done); return li(l.title, open.length ? open.slice(0, 4).map((i) => i.text).join(", ") + (open.length > 4 ? ` +${open.length - 4}` : "") : "all done", el("span", { class: "badge" }, String(open.length))); }), "No checklists yet.")));
  if (routines) {
    const nowRows = Object.entries(routines.now || {}).map(([who, id]) => { const r = routines.routines.find((x) => x.id === id); return r ? li(`${name(who)}: ${r.title}`, `${r.items.filter((i) => i.done).length} of ${r.items.length} done`) : null; }).filter(Boolean);
    out.routines = (panel("#/routines", "cycle", displayName(moduleInfo("routines")), rows(nowRows, "No routine on right now.")));
  }
  if (meals) {
    const n = new Date(), today = `${n.getFullYear()}-${String(n.getMonth() + 1).padStart(2, "0")}-${String(n.getDate()).padStart(2, "0")}`;
    out.meals = (panel("#/meals", "meal", displayName(moduleInfo("meals")),
      rows(meals.days.filter((d) => d.date >= today).map((d) => el("li", {}, el("span", { class: "dash-day" }, new Date(d.date + "T12:00").toLocaleDateString([], { weekday: "short" })),
        el("div", { class: "grow dash-main" + (Object.keys(d.meals).length ? "" : " muted") }, Object.entries(d.meals).map(([k, v]) => `${mealName(k)}: ${v}`).join(" · ") || "Not planned"))), "This week's done.")));
  }
  // Home care: the home's upkeep coming up.
  if (home) {
    const soon = home.jobs.slice().sort((a, b) => (a.due || "").localeCompare(b.due || "")).slice(0, 6);
    out.homestead = (panel("#/homestead", "house", displayName(moduleInfo("homestead")),
      rows(soon.map((c) => li(c.title, (c.due && c.due <= new Date().toISOString().slice(0, 10) ? "Due now" : "Next " + c.due) + " · " + EVERY_TEXT(c.every))), "Set up your home to see its upkeep here.")));
  }
  // Maintenance: what's coming up across homes, vehicles and everything else.
  if (maint) out.maintenance = (panel("#/maintenance", "wrench", displayName(moduleInfo("maintenance")),
    rows(maint.upcoming.slice(0, 6).map((j) => li(j.title, (j.overdue ? "Overdue since " : "") + j.due + " · " + (ASSET_KIND_NAMES[j.assetKind] || j.assetKind))), "Nothing coming up.")));
  // Progress: each tracker toward its goal.
  if (progress) out.progress = (panel("#/progress", "star", displayName(moduleInfo("progress")),
    rows(progress.trackers.slice(0, 5).map((t) => li(t.title, `${Math.round(t.current * 100) / 100}${t.unit ? " " + t.unit : ""}` + (t.goal ? ` of ${t.goal} (${t.percent}%)` : ""))), "Nothing tracked yet.")));
  // Weather Alerts: the alerts now for what I watch.
  if (wx) out.weatheralerts = panel("#/" + routeOf("weatheralerts"), "storm", modName("weatheralerts"),
    !wx.watch.on ? el("p", { class: "muted small" }, "Off for you. Open to turn on.")
      : rows((wx.alerts || []).slice(0, 4).map((a) => li(a.event, (a.for || []).join(", "))), "No alerts for the places you watch."));
  // Screen Time: each kids' tablet today, and whether it's asking for more.
  if (screen) out.screentime = panel("#/" + routeOf("screentime"), "device", modName("screentime"),
    rows(screen.tablets.map((t) => {
      const today = t.days.find((d) => d.day === new Date().toISOString().slice(0, 10));
      const asking = t.screen.asks.some((a) => !a.answer);
      return li(t.name, (today ? fmtMinutes(today.total) : "Nothing yet") + " today" + (asking ? " · asking for more" : ""));
    }), "No kids' tablets yet."));
  // Tools: the ones on, each a link; Meetings and Fuel & Mileage open their own pages.
  const TOOL_SUBS = { meetings: "Agenda, notes and votes", fuel: "Fill-ups and mileage", progress: "Numbers toward a goal", weatheralerts: "Official weather warnings", screentime: "Kids' tablets' time" };
  if (toolsOn()) out.tools = panel("#/tools", "grid", "Tools",
    rows(TOOL_IDS.filter((id) => moduleOn(id)).map((id) => { const r = li(modName(id), TOOL_SUBS[id]); r.classList.add("clickable"); r.addEventListener("click", (ev) => { ev.preventDefault(); ev.stopPropagation(); location.hash = "#/" + routeOf(id); }); return r; }), "No tools on."));
  if (moduleOn("meetings")) out.meetings = panel("#/meetings", "people", modName("meetings"), el("p", { class: "muted small" }, "Family meetings: agenda, notes and votes."));
  if (moduleOn("fuel")) out.fuel = panel("#/fuel", "car", modName("fuel"), el("p", { class: "muted small" }, "Fill-ups, mileage and spend."));
  // Tasks, just mine: my open to-dos and my chores due (Tasks opens on Mine).
  if (me.member && (lists || chores)) {
    const meId = me.member.id, mine = [];
    for (const l of (lists && lists.lists) || []) for (const it of l.items || []) if (!it.done && !it.notYet && (it.who === meId || (l.personal && (l.who || []).includes(meId)))) mine.push(li(it.text, l.personal ? "My to-dos" : l.title));
    for (const c of (chores && chores.chores) || []) if (!c.finished && !c.notYet && c.due && c.due <= chores.today && (c.who || []).includes(meId)) mine.push(li(c.title, "Chore"));
    out.mine = (panel("#/mine", "check", "My tasks", rows(mine.slice(0, 8), "Nothing for you right now.")));
  }
  // Profiles: allergies at a glance, and whose birthday is next.
  if (profiles) {
    const today = new Date(); today.setHours(0, 0, 0, 0);
    const nextBday = (v) => { const d = new Date(v + "T12:00"); if (isNaN(d)) return null; const n = new Date(today.getFullYear(), d.getMonth(), d.getDate()); if (n < today) n.setFullYear(n.getFullYear() + 1); return n; };
    const rowsP = profiles.people.filter((p) => p.profile.Allergies || p.profile.Birthday).map((p) => {
      const b = p.profile.Birthday ? nextBday(p.profile.Birthday) : null;
      const allergy = (p.profile.Allergies || "").split("\n").map((l) => l.replace(/^[-*]\s*/, "").trim()).filter((l) => l && l.toUpperCase() !== "N/A").join(", ");
      return li(p.name, [allergy && "Allergies: " + allergy, b && "Birthday " + b.toLocaleDateString([], { day: "numeric", month: "short" })].filter(Boolean).join(" · "));
    });
    out.profiles = (panel("#/profiles", "idcard", displayName(moduleInfo("profiles")), rows(rowsP, "No profiles filled in yet.")));
  }
  if (moduleOn("chat")) out.chat = (panel("#/chat", "chat", displayName(moduleInfo("chat")),
    rows(chatConvs.filter((c) => c.last).slice(0, 8).map((c) => li(c.title + (c.unread ? ` (${c.unread} new)` : ""), (c.last.text || "Photo").slice(0, 80))), "No messages yet.")));
  if (isAdmin()) {
    const quiet = lastMembers.filter((m) => m.silent || (m.issues || []).length);
    out.devices = (panel("#/devices", "device", "Devices", rows(quiet.map((m) => li(m.name, m.silent ? "Not heard from in a while" : (m.issues || []).join(", "))), "All phones look fine.")));
  }
  Object.assign(out, glanceTiles(extra));
  homeContent = out;
  drawHomeGrid(out);
  homeMapDraw();
}


// ---- the web home: tiles each person places where they like, like the app's home screen.
// A tile stays exactly where it's put (nothing packs up to fill a gap). Dropping or
// stretching one over others pushes them out of the way, away from the side it came
// in from. Each tile is "id:WxH@X,Y" on a 6-column grid; narrower screens (4 or 2
// columns) start from that layout and keep their own once arranged ("4/id:...").
const homeMapBox = el("div", { id: "home-map" });
const HOME_TILES = {
  map: { name: () => "Map", size: "2x2", icon: "pin", ok: () => moduleOn("thereabouts") },
  people: { name: () => "Locations", size: "2x2", icon: "people", ok: () => moduleOn("thereabouts") },
  today: { name: () => "Today", size: "2x2", icon: "spark", ok: () => true },
  calendar: { name: () => modName("calendar"), size: "2x2", icon: "calendar", ok: () => moduleOn("calendar") },
  chores: { name: () => modName("chores"), size: "2x2", icon: "chore", ok: () => moduleOn("chores") },
  todos: { name: () => modName("todos"), size: "2x2", icon: "checklist", ok: () => moduleOn("todos") },
  chat: { name: () => modName("chat"), size: "2x2", icon: "chat", ok: () => moduleOn("chat") },
  meals: { name: () => modName("meals"), size: "2x2", icon: "meal", ok: () => moduleOn("meals") },
  routines: { name: () => modName("routines"), size: "2x2", icon: "routine", ok: () => moduleOn("routines") },
  homestead: { name: () => modName("homestead"), size: "2x2", icon: "house", ok: () => moduleOn("homestead") },
  maintenance: { name: () => modName("maintenance"), size: "2x2", icon: "wrench", ok: () => moduleOn("maintenance") },
  progress: { name: () => modName("progress"), size: "2x2", icon: "star", ok: () => moduleOn("progress") },
  tools: { name: () => "Tools", size: "2x1", icon: "grid", ok: () => toolsOn() },
  meetings: { name: () => modName("meetings"), size: "2x2", icon: "people", ok: () => moduleOn("meetings") },
  fuel: { name: () => modName("fuel"), size: "2x2", icon: "car", ok: () => moduleOn("fuel") },
  weatheralerts: { name: () => modName("weatheralerts"), size: "2x2", icon: "storm", ok: () => moduleOn("weatheralerts") && !!me.member },
  screentime: { name: () => modName("screentime"), size: "2x2", icon: "device", ok: () => moduleOn("screentime") && isParentHere() },
  mine: { name: () => "Tasks", size: "2x2", icon: "todo", ok: () => !!me.member && (moduleOn("todos") || moduleOn("chores")) },
  profiles: { name: () => modName("profiles"), size: "2x2", icon: "idcard", ok: () => moduleOn("profiles") },
  devices: { name: () => "Devices", size: "2x2", icon: "device", ok: () => isAdmin() },
  weather: { name: () => "Weather", size: "2x2", icon: "sun", ok: () => !!me.member },
  note: { name: () => "Bulletin Board", size: "2x2", icon: "note", ok: () => !!me.member },
  clock: { name: () => "Clock", size: "2x1", icon: "home", ok: () => true },
};
// Each tile starts at Taylor's size (never more than two columns wide; 2 x 1 for buttons and
// shortcuts, 2 x 2 for modules and glances, as in the app); it can be resized after.
// The usual home, in order of importance: laid out fresh for whatever this person
// can see (so a child, a parent and the admin each get a tidy one with no holes).
const HOME_DEFAULT = ["map", "people", "today", "calendar", "chores", "todos", "chat", "meals", "routines", "homestead", "profiles", "devices", "weather", "note", "clock"];
function modName(id) { const m = moduleInfo(id); return m ? displayName(m) : id; }
const HOME_MAX_H = 5;
let homeLayout = null;    // {6: [tiles], 4: [tiles] or null, 2: ...}; a tile is {id, w, h, x, y}
let homeEditing = false;
const homeOverlap = (a, b) => a.x < b.x + b.w && b.x < a.x + a.w && a.y < b.y + b.h && b.y < a.y + a.h;
const homeShown = (t) => HOME_TILES[t.id] && HOME_TILES[t.id].ok();
// Puts tiles without a place in the first free spot each fits, reading row by row.
function homePack(tiles, cols, placed = []) {
  const out = placed.slice();
  for (const t of tiles) {
    const w = Math.min(t.w, cols);
    for (let y = 0, found = false; !found; y++) {
      for (let x = 0; x + w <= cols; x++) {
        const c = { ...t, w, x, y };
        if (!out.some((o) => homeOverlap(o, c))) { out.push(c); found = true; break; }
      }
    }
  }
  return out;
}
function homeDefault(cols = 6) {
  return homePack(HOME_DEFAULT.filter((id) => HOME_TILES[id].ok()).map((id) => ({ id, w: +HOME_TILES[id].size[0], h: +HOME_TILES[id].size[2] })), cols);
}
// Nothing may sit on anything else: later tiles move down just enough (only ever
// needed when a module comes back on and its tile's old spot has been used).
function homeSettle(tiles, fixed = null) {
  const order = tiles.slice().sort((a, b) => (b === fixed) - (a === fixed) || a.y - b.y || a.x - b.x);
  const done = [];
  for (const t of order) {
    for (let hit = done.find((o) => homeOverlap(o, t)); hit; hit = done.find((o) => homeOverlap(o, t))) t.y = hit.y + hit.h;
    done.push(t);
  }
  return tiles;
}
function homeCols() { return Math.max(1, parseInt(getComputedStyle($("#home-grid")).getPropertyValue("--cols")) || 6); }
// This screen's tiles: its own arrangement, or the wide one squeezed to fit.
function homeTilesFor(cols) {
  if (!homeLayout) homeLayout = { 6: homeDefault(6) };
  if (homeLayout[cols]) return homeLayout[cols];
  const wide = homeLayout[6].slice().sort((a, b) => a.y - b.y || a.x - b.x);
  if (cols >= 6) return homeLayout[6];
  return homePack(wide.map((t) => ({ ...t, w: Math.min(t.w, cols) })), cols);
}
// Saved tiles ("id:WxH@X,Y", "4/…" and "2/…" for narrower screens) as a layout by columns;
// null for the usual home, { 6: [] } for one emptied on purpose.
function homeDecode(tiles, set = true) {
  const by = { 6: [], 4: [], 2: [] }, loose = { 6: [], 4: [], 2: [] };
  for (const s of tiles) {
    const m = /^(?:([24])\/)?([a-z][a-z0-9_.-]*):(\d)x(\d)(?:@(\d),(\d+))?$/.exec(s);
    if (!m || !HOME_TILES[m[2]]) continue;
    const cols = +(m[1] || 6);
    const t = { id: m[2], w: Math.min(+m[3], cols), h: Math.min(+m[4], HOME_MAX_H) };
    if (m[5] !== undefined) by[cols].push({ ...t, x: Math.min(+m[5], cols - t.w), y: +m[6] });
    else loose[cols].push(t); // saved before tiles had places: laid out in order
  }
  if (by[6].length || loose[6].length) {
    const out = {};
    for (const c of [6, 4, 2]) if (by[c].length || loose[c].length) out[c] = homeSettle(homePack(loose[c], c, by[c]));
    return out;
  }
  return set && !tiles.length ? { 6: [] } : null; // emptied on purpose: stays empty
}
const homeEncode = () => [6, 4, 2].flatMap((c) => (homeLayout[c] || []).map((t) => `${c === 6 ? "" : c + "/"}${t.id}:${t.w}x${t.h}@${t.x},${t.y}`));
let homePresets = []; // this person's saved web home layouts: [{ name, tiles }]
async function loadHomeLayout() {
  homeLayout = null;
  await loadHomeMode();
  try {
    const { tiles, set, presets } = await api("GET", "/api/console/home");
    homePresets = presets || [];
    homeLayout = homeDecode(tiles, set);
  } catch (_) { /* the usual home */ }
  if (!homeLayout) homeLayout = { 6: homeDefault(6) };
}
async function saveHomeLayout(reset = false) {
  if (reset) homeLayout = null;
  // A moved or stretched tile settles straight away; the server catches up behind it.
  const drawable = homeContent && homeTilesFor(homeCols()).every((t) => !homeShown(t) || !HOME_TILES[t.id] || !HOME_TILES[t.id].ok() || homeContent[t.id]);
  if (!reset && drawable && view === "home") {
    drawHomeGrid(homeContent);
    homeDrawn = homeSigData + JSON.stringify([homeExtra, homeLayout, homeEditing]);
    api("PUT", "/api/console/home", { tiles: homeEncode() }).catch((err) => toast(err.message));
    return;
  }
  const tiles = reset ? null : homeEncode();
  try { await api("PUT", "/api/console/home", { tiles }); }
  catch (err) { toast(err.message); }
  if (reset) homeLayout = { 6: homeDefault(6) };
  homeDrawn = ""; renderHome();
}
// Weather, the sticky note and the clock: small tiles that need a little data of their own.
async function homeGlance() {
  const want = (id) => homeLayout && homeTilesFor(homeCols()).some((t) => t.id === id) && HOME_TILES[id].ok();
  const [weather, note] = await Promise.all([
    want("weather") ? api("GET", "/api/weather?unit=" + (navigator.language === "en-US" ? "f" : "c")).catch((e) => ({ error: e.message })) : null,
    want("note") ? api("GET", "/api/board?board=" + encodeURIComponent(localStorage.getItem("famlogic.board") || "family"))
      .catch(() => api("GET", "/api/board?board=family").catch(() => null)) : null,
  ]);
  return { weather, note, minute: Math.floor(Date.now() / 60000) };
}
function glanceTiles(x) {
  const t = {};
  const head = (ic, title) => { const h = el("div", { class: "dash-head" }); h.innerHTML = `<span class="ri">${icon(ic)}</span>`; h.append(el("span", { class: "dash-title" }, title)); return h; };
  if (x.weather) t.weather = el("div", { class: "dash-panel glance" }, head("sun", "Weather"), x.weather.error
    ? el("p", { class: "muted small" }, x.weather.error)
    : el("div", { class: "glance-big" }, `${Math.round(x.weather.temp)}${x.weather.unit}`, el("span", { class: "dash-sub" }, ` ${x.weather.text} · ${Math.round(x.weather.high)}° / ${Math.round(x.weather.low)}°` + (x.weather.rain ? ` · rain ${x.weather.rain}%` : ""))));
  if (x.note) {
    // Bulletin Board: the newest few posts; tapping opens the board.
    const posts = (x.note.posts || []).slice(0, 3);
    t.note = el("div", { class: "dash-panel glance note-tile", role: "button", tabindex: "0", "aria-label": "Open Bulletin Board",
      onclick: () => { if (!homeEditing) boardDialog(); }, onkeydown: (ev) => { if ((ev.key === "Enter" || ev.key === " ") && !homeEditing) { ev.preventDefault(); boardDialog(); } } },
      head("note", x.note.board && x.note.board.id !== "family" ? "Bulletin Board · " + x.note.board.name : "Bulletin Board"),
      posts.length ? el("div", { class: "board-glance" }, ...posts.map((p) => el("div", { class: "board-glance-post" },
        el("div", { class: "glance-note" }, p.text), el("div", { class: "dash-sub" }, "— " + p.byName))))
        : el("div", { class: "glance-note" }, x.note.canPost ? "Nothing posted. Tap to post." : "Nothing posted right now."));
  }
  const now = new Date();
  t.clock = el("div", { class: "dash-panel glance clock-tile" }, el("div", { class: "glance-big" }, now.toLocaleTimeString([], clockOpts())),
    el("div", { class: "dash-sub" }, now.toLocaleDateString([], { weekday: "long", day: "numeric", month: "long" })));
  return t;
}
// Bulletin Board: the family's announcements. Grown-ups post (to the family or a group, with a
// notification unless they say not to); everyone reads; posts come down and can go back up.
// Each group has its own board (a group may be another family, friends or work): the switch
// at the top picks one, and a post goes to the board you're looking at. Kept for next time.
async function boardDialog() {
  const dlg = el("dialog", { class: "board-dialog", "aria-label": "Bulletin Board" });
  const close = () => dlg.close();
  let board = localStorage.getItem("famlogic.board") || "family";
  const draw = async () => {
    let d;
    try { d = await api("GET", "/api/board?board=" + encodeURIComponent(board)); }
    catch (err) {
      if (board !== "family") { board = "family"; localStorage.removeItem("famlogic.board"); return draw(); } // a group they've left
      dlg.replaceChildren(el("p", {}, err.message), el("button", { type: "button", onclick: close }, "Close")); return;
    }
    const which = el("select", { "aria-label": "Which board" }, el("option", { value: "family" }, "Everyone"),
      ...(d.boards || []).map((g) => el("option", { value: g.id }, g.name)));
    which.value = board;
    which.addEventListener("change", () => { board = which.value; localStorage.setItem("famlogic.board", board); draw(); });
    const act = async (method, path) => { try { await api(method, path); homeDrawn = ""; draw(); } catch (err) { alert(err.message); } };
    const mine = (p) => me.member && p.by === me.member.id;
    const when = (ms) => new Date(ms).toLocaleString([], { weekday: "short", hour: "numeric", minute: "2-digit", day: "numeric", month: "short" });
    const parts = [el("div", { class: "board-top" }, el("h2", {}, "Bulletin Board"), (d.boards || []).length ? which : null, el("button", { type: "button", class: "secondary", onclick: close }, "Close"))];
    if (d.canPost) {
      const text = el("textarea", { rows: "3", maxlength: "500", placeholder: "e.g. Dentist moved to Friday at 4", "aria-label": "Announcement" });
      const notify = el("input", { type: "checkbox", class: "switch", role: "switch", checked: "" });
      const f = el("form", { class: "board-new" }, text, el("div", { class: "row" }, el("label", { class: "switch-label" }, notify, "Send a notification"), el("span", { class: "grow" }), el("button", { type: "submit" }, "Post")));
      f.addEventListener("submit", async (ev) => {
        ev.preventDefault();
        if (!text.value.trim()) return;
        try { await api("POST", "/api/board", { text: text.value.trim(), circle: board === "family" ? "" : board, notify: notify.checked }); toast("Posted"); homeDrawn = ""; draw(); } catch (err) { alert(err.message); }
      });
      parts.push(f);
    }
    parts.push(d.posts.length ? el("ul", { class: "list board-posts" }, ...d.posts.map((p) => el("li", {},
      el("div", { class: "grow" }, el("div", { class: "board-text" }, p.text),
        el("div", { class: "sub" }, [p.byName, when(p.time), p.notify ? "" : "no notification"].filter(Boolean).join(" · "))),
      (mine(p) || adminMode) ? el("button", { type: "button", class: "secondary", onclick: () => act("DELETE", "/api/board/" + encodeURIComponent(p.id)) }, "Take down") : null)))
      : el("p", { class: "muted" }, "Nothing on the board right now."));
    if ((d.taken || []).length) parts.push(el("details", { class: "board-taken" }, el("summary", {}, `Taken down in the last 30 days (${d.taken.length})`),
      el("ul", { class: "list" }, ...d.taken.map((p) => el("li", {}, el("div", { class: "grow" }, el("div", { class: "board-text" }, p.text), el("div", { class: "sub" }, [p.byName, when(p.time)].join(" · "))),
        el("button", { type: "button", class: "tonal", onclick: () => act("POST", "/api/board/" + encodeURIComponent(p.id) + "/restore") }, "Put back"))))));
    dlg.replaceChildren(...parts);
  };
  dlg.addEventListener("close", () => { dlg.remove(); renderHome(); });
  dlg.addEventListener("click", (ev) => { if (ev.target === dlg) close(); });
  document.body.append(dlg); dlg.showModal();
  await draw();
}
// Where each tile sits on screen, in pixels, for a grid this wide.
const HOME_UNIT = 120, HOME_GAP = 14;
// Home in pages (the usual), scrolled a screen at a time, or one long board ("scroll"). Kept with
// the person's account, as in the app (the console's own login keeps it in this browser).
let homePages = true;
async function loadHomeMode() {
  let mode = localStorage.getItem("homeMode") || "";
  if (me.member) { try { mode = (((await api("GET", "/api/members")).settings || {}).appPrefs || {}).homeMode || ""; } catch (_) { /* keep this browser's */ } }
  homePages = mode !== "scroll";
}
function setHomeMode(pages) {
  homePages = pages;
  localStorage.setItem("homeMode", pages ? "pages" : "scroll");
  if (me.member) api("PATCH", "/api/me", { appPrefs: { homeMode: pages ? "pages" : "scroll" } }).catch((err) => toast(err.message));
  homeDrawn = "";
  renderHome();
}
// The pages: the first holds the rows that fit under the heading, each later one a screenful.
// Row r sits at top(r); no tile crosses from one page to the next (homeFitPages).
// On wide screens the Home page scrolls itself; on narrow ones the whole document does.
function homeScroller(page) {
  return /auto|scroll/.test(getComputedStyle(page).overflowY) ? page : document.scrollingElement;
}
function homePageInfo() {
  if (!homePages) return null;
  const page = document.querySelector('.page[data-page="home"]'), grid = $("#home-grid");
  if (!page || !grid || page.hidden || !page.clientHeight) return null;
  const cs = getComputedStyle(page);
  const padT = parseFloat(cs.paddingTop) || 0, padB = parseFloat(cs.paddingBottom) || 0;
  const sc = homeScroller(page), doc = sc === document.scrollingElement;
  // On narrow screens the module bar sticks to the top, so a page starts below it.
  const inset = doc ? Math.max(0, $(".rail")?.getBoundingClientRect().bottom || 0) : 0;
  const avail = (doc ? window.innerHeight : sc.clientHeight) - inset - padT - padB;
  const gridTop = grid.getBoundingClientRect().top - (doc ? 0 : sc.getBoundingClientRect().top) + sc.scrollTop;
  const step = HOME_UNIT + HOME_GAP;
  const first = Math.max(step, avail - (gridTop - padT));
  const rows1 = Math.max(1, Math.floor((first + HOME_GAP) / step));
  const rpp = Math.max(1, Math.floor((avail + HOME_GAP) / step));
  const pageOf = (r) => r < rows1 ? 0 : 1 + Math.floor((r - rows1) / rpp);
  const start = (p) => p === 0 ? 0 : rows1 + (p - 1) * rpp;
  const pageTop = (p) => p === 0 ? 0 : first + (p - 1) * avail;
  const top = (r) => { const p = pageOf(r); return pageTop(p) + (r - start(p)) * step; };
  const rowAt = (px) => {
    let p = 0;
    while (p < 200 && pageTop(p + 1) <= px + step / 2) p++;
    return start(p) + Math.max(0, Math.min((p === 0 ? rows1 : rpp) - 1, Math.round((px - pageTop(p)) / step)));
  };
  const crosses = (y, h) => h <= rpp && pageOf(y) !== pageOf(y + h - 1);
  return { rows1, rpp, pageOf, start, pageTop, top, rowAt, crosses, gridTop, padT, inset };
}
// Keeps tiles off page edges: those that fit stay; one that would cross moves to the nearest
// free spot that doesn't (usually the top of the next page). Changes the tiles it's given.
function homeFitPages(list, cols) {
  const pi = homePageInfo();
  if (!pi || !list.some((t) => pi.crosses(t.y, t.h))) return list;
  const sorted = list.slice().sort((a, b) => a.y - b.y || a.x - b.x);
  const placed = sorted.filter((t) => !pi.crosses(t.y, t.h)).reduce((acc, t) => (acc.some((o) => homeOverlap(o, t)) ? acc : acc.concat(t)), []);
  for (const t of sorted) {
    if (placed.includes(t)) continue;
    const xs = [...Array(Math.max(1, cols - t.w + 1)).keys()].sort((a, b) => Math.abs(a - t.x) - Math.abs(b - t.x));
    for (let r = t.y; r < t.y + 500; r++) {
      if (pi.crosses(r, t.h)) continue;
      const x = xs.find((x) => !placed.some((o) => homeOverlap(o, { ...t, x, y: r })));
      if (x !== undefined) { t.x = x; t.y = r; break; }
    }
    placed.push(t);
  }
  return list;
}
function homeGeom(cols) {
  const width = $("#home-grid").clientWidth;
  const colW = (width - HOME_GAP * (cols - 1)) / cols;
  const pi = homePageInfo();
  const top = (r) => pi ? pi.top(r) : r * (HOME_UNIT + HOME_GAP);
  return {
    colW, pages: pi,
    rect: (t) => ({ left: t.x * (colW + HOME_GAP), top: top(t.y), width: t.w * colW + (t.w - 1) * HOME_GAP, height: t.h * HOME_UNIT + (t.h - 1) * HOME_GAP }),
    cell: (left, top, w) => ({ x: Math.max(0, Math.min(cols - w, Math.round(left / (colW + HOME_GAP)))), y: pi ? pi.rowAt(top) : Math.max(0, Math.round(top / (HOME_UNIT + HOME_GAP))) }),
    // How tall the grid is for rows (in pages: whole pages, and one more while arranging).
    height: (rows, arranging) => {
      if (!pi) return rows ? rows * (HOME_UNIT + HOME_GAP) - HOME_GAP : 0;
      const n = Math.max(1, rows ? pi.pageOf(rows - 1) + 1 : 1) + (arranging ? 1 : 0);
      return pi.pageTop(n) - HOME_GAP;
    },
  };
}
// In pages: a still mark where each page starts (a line and its number while arranging), the
// points the scroll settles on, and dots at the side saying which page is showing.
function homePageMarks(grid, g, rows) {
  grid.querySelectorAll(":scope > .home-page-mark").forEach((n) => n.remove());
  const page = document.querySelector('.page[data-page="home"]');
  const snap = !!g.pages && !homeEditing;
  page.classList.toggle("home-paged", snap);
  document.documentElement.classList.toggle("home-paged-doc", snap && homeScroller(page) !== page);
  document.documentElement.style.scrollPaddingTop = g.pages?.inset ? `${g.pages.inset}px` : "";
  $("#home-dots")?.remove();
  if (!g.pages) return;
  const pi = g.pages;
  const n = Math.max(1, rows ? pi.pageOf(rows - 1) + 1 : 1) + (homeEditing ? 1 : 0);
  for (let p = 1; p < n; p++) {
    grid.append(el("div", { class: "home-page-mark", style: `top:${pi.pageTop(p) - HOME_GAP / 2}px; scroll-margin-top:${pi.padT}px`, "aria-hidden": "true" },
      homeEditing ? el("span", {}, `Page ${p + 1}`) : ""));
  }
  if (homeEditing || n < 2) return;
  const sc = homeScroller(page);
  const dots = el("div", { id: "home-dots", class: "home-dots", role: "img" });
  const mark = () => {
    const at = sc.scrollTop + pi.inset - pi.gridTop + pi.padT;
    let here = 0;
    for (let p = 1; p < n; p++) if (at >= pi.pageTop(p) - (HOME_UNIT + HOME_GAP) / 2) here = p;
    dots.replaceChildren(...[...Array(n).keys()].map((p) => el("span", { class: p === here ? "on" : "" })));
    dots.setAttribute("aria-label", `Page ${here + 1} of ${n}`);
  };
  mark();
  page.append(dots);
  page._dots?.abort();
  page._dots = new AbortController();
  (sc === document.scrollingElement ? window : sc).addEventListener("scroll", mark, { signal: page._dots.signal, passive: true });
}
// Free placement (the same rules as the app's HomeGrid): every tile the mover now covers moves to
// the nearest spot that's free, smallest first; nothing else moves, so nothing cascades. Nearest
// means the same row first, then the same column, then below rather than above.
function gridNearest(t, taken, cols) {
  const maxRow = Math.max(0, ...taken.map((o) => o.y + o.h)) + t.h;
  for (let d = 0; d <= maxRow + cols + 1; d++) {
    const tries = [];
    for (let dr = -d; dr <= d; dr++) {
      const dc = d - Math.abs(dr);
      for (const c of dc === 0 ? [t.x] : [t.x - dc, t.x + dc]) tries.push([t.y + dr, c]);
    }
    tries.sort((a, b) => ((a[0] !== t.y) - (b[0] !== t.y)) || ((a[1] !== t.x) - (b[1] !== t.x)) || ((a[0] < t.y) - (b[0] < t.y)));
    for (const [r, c] of tries) {
      if (r < 0 || c < 0 || c + t.w > cols) continue;
      const spot = { x: c, y: r, w: t.w, h: t.h };
      if (!taken.some((o) => homeOverlap(o, spot))) return { x: c, y: r };
    }
  }
  return { x: 0, y: maxRow };
}
function homeMakeRoom(list, mover, cols) {
  const hit = list.filter((t) => t !== mover && homeOverlap(mover, t))
    .sort((a, b) => a.w * a.h - b.w * b.h || (Math.abs(a.y - mover.y) + Math.abs(a.x - mover.x)) - (Math.abs(b.y - mover.y) + Math.abs(b.x - mover.x)));
  const taken = list.filter((t) => !hit.includes(t));
  for (const t of hit) { Object.assign(t, gridNearest(t, taken, cols)); taken.push(t); }
  return list;
}
// Compact: everything packed up together, in reading order.
function homeCompact(list, cols) {
  return homePack(list.slice().sort((a, b) => a.y - b.y || a.x - b.x).map((t) => ({ ...t, x: undefined, y: undefined })), cols);
}
// Carrying a tile four ways (Taylor's to try): landing on one tile the same size, wherever it is
// (above, below, left or right), the two swap places. Landing on a neighbour in the same row,
// the neighbour gets narrower (down to one column) to make room before anything is pushed to
// another row. Otherwise nothing changes here and the usual push applies.
function homeFourWays(list, m, from, cols) {
  const hit = list.filter((o) => o !== m && homeOverlap(o, m));
  if (hit.length !== 1) return;
  const o = hit[0];
  if (o.w === from.w && o.h === from.h && (o.x !== from.x || o.y !== from.y)) {
    const back = { ...o, x: from.x, y: from.y };
    if (!list.some((x) => x !== o && x !== m && homeOverlap(x, back))) { o.x = from.x; o.y = from.y; return; }
  }
  if (m.y === from.y) homeShrinkAside(list, m, o, cols);
}
// A neighbour on the same row line, as tall as the mover, gets narrower on its own side if that
// leaves room (Taylor's to try; HOME_TRY_SHRINK off makes it push-only).
const HOME_TRY_SHRINK = true;
function homeShrinkAside(list, m, o, cols) {
  if (!HOME_TRY_SHRINK || o.y !== m.y || o.h !== m.h) return false;
  const takes = Math.min(m.x + m.w, o.x + o.w) - Math.max(m.x, o.x);
  const w = o.w - takes;
  if (takes <= 0 || w < 1) return false;
  const x = m.x > o.x ? o.x : m.x + m.w; // it keeps the side it was on
  const spot = { ...o, x, w };
  if (x < 0 || x + w > cols || list.some((q) => q !== o && q !== m && homeOverlap(q, spot))) return false;
  Object.assign(o, { x, w });
  return true;
}
// Which way a tile is pushed by one landing on it: from the side the mover's middle is on.
function homeSide(t, m) {
  const dx = (m.x + m.w / 2) - (t.x + t.w / 2), dy = (m.y + m.h / 2) - (t.y + t.h / 2);
  if (Math.abs(dx) / Math.max(t.w, 1) > Math.abs(dy) / Math.max(t.h, 1)) return dx < 0 ? "r" : "l";
  return dy < 0 ? "d" : "u";
}

let homeDrag = null;   // a tile being carried or stretched (redraws wait for it)
let homeSelected = null;
// Lists in tiles never scroll inside the tile: they get a little tighter, then show what
// fits and a "+3 more" line (the tile opens the whole page). Run again after every move.
function fitHomeTiles(grid) {
  clearTimeout(grid._fitTimer);
  grid._fitTimer = setTimeout(() => {
    for (const list of grid.querySelectorAll(".home-tile .dash-list, .home-tile .fit-list")) {
      list.classList.remove("dense");
      list.querySelectorAll(":scope > li.fit-more").forEach((li) => li.remove());
      const items = [...list.children];
      items.forEach((li) => { li.hidden = false; });
      const room = () => list.clientHeight + 1 >= list.scrollHeight;
      if (!list.clientHeight || room()) continue;
      list.classList.add("dense");
      if (room()) continue;
      const more = el("li", { class: "fit-more muted small" });
      list.append(more);
      let hiddenCount = 0;
      for (let i = items.length - 1; i > 0 && !room(); i--) {
        items[i].hidden = true;
        hiddenCount++;
        more.textContent = `+${hiddenCount} more`;
      }
      if (!hiddenCount) more.remove();
    }
  }, 320); // after the tiles have glided into place
}

function drawHomeGrid(content) {
  const grid = $("#home-grid");
  if (homeDrag) return; // the next refresh after it's put down draws it
  grid.classList.toggle("editing", homeEditing);
  const cols = homeCols();
  const all = homeTilesFor(cols);
  const shown = homeFitPages(homeSettle(all.filter((t) => homeShown(t) && content[t.id]).map((t) => ({ ...t, w: Math.min(t.w, cols) }))), cols);
  const boxes = {};
  for (const t of shown) {
    const box = content[t.id];
    box.classList.add("home-tile");
    box.dataset.tile = t.id;
    boxes[t.id] = box;
  }
  grid.replaceChildren(...shown.map((t) => boxes[t.id]));
  if (!shown.length) grid.append(el("p", { class: "muted" }, "No tiles. Press Arrange to add some."));
  // Puts every tile in its place (they glide there, see the CSS) and sizes the grid.
  const place = (list, extraRows = 0) => {
    const g = homeGeom(cols);
    for (const t of list) {
      const b = boxes[t.id]; if (!b || b.classList.contains("carried")) continue;
      const r = g.rect(t);
      Object.assign(b.style, { left: r.left + "px", top: r.top + "px", width: r.width + "px", height: r.height + "px" });
    }
    const used = Math.max(0, ...list.map((t) => t.y + t.h));
    if (g.pages) { grid.style.height = g.height(used, homeEditing) + "px"; homePageMarks(grid, g, used); return; }
    homePageMarks(grid, g, used);
    const rows = used + extraRows;
    grid.style.height = rows ? rows * (HOME_UNIT + HOME_GAP) - HOME_GAP + "px" : "";
  };
  place(shown, homeEditing ? 2 : 0);
  grid._place = () => { place(shown, homeEditing ? 2 : 0); fitHomeTiles(grid); };
  fitHomeTiles(grid);
  setTimeout(() => homeMap && homeMap.invalidateSize(), 340);
  homeDrawer(content, cols);
  if (!homeEditing) {
    homeSelected = null;
    for (const b of Object.values(boxes)) { b._edit?.abort(); b._edit = null; b.querySelectorAll(":scope > .tile-edge, :scope > .tile-off").forEach((n) => n.remove()); b.classList.remove("selected"); }
    return;
  }

  // Saving: the hidden tiles (a module that's off) keep their spots; this screen keeps its own layout.
  const commit = (list) => {
    const hidden = all.filter((t) => !list.some((s) => s.id === t.id) && !(t.id in content && homeShown(t)));
    homeLayout[cols] = list.map(({ id, w, h, x, y }) => ({ id, w, h, x, y })).concat(hidden);
    saveHomeLayout();
  };
  const select = (id) => {
    homeSelected = id;
    for (const [tid, b] of Object.entries(boxes)) b.classList.toggle("selected", tid === id);
  };

  for (const t of shown) {
    const box = boxes[t.id];
    // A tile drawn again keeps its element: drop the handles and listeners from last time.
    box._edit?.abort();
    box._edit = new AbortController();
    const on = { signal: box._edit.signal };
    box.querySelectorAll(":scope > .tile-edge, :scope > .tile-off").forEach((n) => n.remove());
    box.tabIndex = 0;
    // Tiles are links: stop the browser's own link dragging so the tile can be carried.
    box.setAttribute("draggable", "false");
    box.addEventListener("dragstart", (e) => e.preventDefault(), on);
    box.setAttribute("aria-label", `${HOME_TILES[t.id].name()}, ${t.w} by ${t.h}. Arrow keys move it, Delete takes it off.`);
    // The selected tile's handles: edges to stretch, a cross to take it off.
    const bars = ["l", "r", "b", "c"].map((e) => el("span", { class: "tile-edge edge-" + e, "data-edge": e }));
    const off = el("button", { type: "button", class: "tile-off", title: "Take it off", "aria-label": "Take it off" });
    off.innerHTML = icon("close");
    off.addEventListener("click", (e) => { e.stopPropagation(); commit(shown.filter((x) => x.id !== t.id)); });
    box.append(...bars, off);
    box.addEventListener("click", (e) => e.preventDefault(), { capture: true, signal: on.signal });
    box.addEventListener("keydown", (e) => {
      const mv = { ArrowLeft: [-1, 0, "l"], ArrowRight: [1, 0, "r"], ArrowUp: [0, -1, "u"], ArrowDown: [0, 1, "d"] }[e.key];
      if (e.key === "Delete" || e.key === "Backspace") { e.preventDefault(); commit(shown.filter((x) => x.id !== t.id)); return; }
      if (!mv) return;
      e.preventDefault();
      const list = shown.map((x) => ({ ...x }));
      const me2 = list.find((x) => x.id === t.id);
      if (e.shiftKey) { me2.w = Math.max(1, Math.min(cols, me2.w + mv[0])); me2.h = Math.max(1, Math.min(HOME_MAX_H, me2.h + mv[1])); }
      else { me2.x = Math.max(0, Math.min(cols - me2.w, me2.x + mv[0])); me2.y = Math.max(0, me2.y + mv[1]); }
      me2.pinned = true;
      homeMakeRoom(list, me2, cols);
      homeSelected = t.id;
      commit(list);
      setTimeout(() => { const b = $(`#home-grid [data-tile="${t.id}"]`); if (b) b.focus(); }, 0);
    }, on);
    box.addEventListener("pointerdown", (e) => {
      if (e.button !== 0 || e.target.closest(".tile-off")) return;
      const edge = e.target.closest(".tile-edge")?.dataset.edge;
      const start = { x: e.clientX, y: e.clientY };
      const startRect = box.getBoundingClientRect();
      const gridRect = grid.getBoundingClientRect();
      const touch = e.pointerType !== "mouse";
      let mode = null, timer = null;
      const base = shown.map((x) => ({ ...x }));
      const self = base.find((x) => x.id === t.id);
      let last = { x: t.x, y: t.y, w: t.w, h: t.h }, entry = {}, current = base;
      const ghost = el("div", { class: "tile-ghost" });
      // Every step is worked out from where things were when this started, so tiles a
      // carried tile has passed over go back to where they were.
      const layoutFor = (spot, dirOf) => {
        const list = base.map((x) => ({ ...x }));
        const m = list.find((x) => x.id === t.id);
        Object.assign(m, spot, { pinned: true });
        homeFourWays(list, m, self, cols);
        return homeFitPages(homeMakeRoom(list, m, cols), cols);
      };
      const show = (list) => {
        current = list;
        const g = homeGeom(cols);
        for (const x of list) {
          const b = boxes[x.id]; if (!b || x.id === t.id) continue; // it follows the pointer; the outline shows where it lands
          const r = g.rect(x);
          Object.assign(b.style, { left: r.left + "px", top: r.top + "px", width: r.width + "px", height: r.height + "px" });
        }
        const r = g.rect(list.find((x) => x.id === t.id));
        Object.assign(ghost.style, { left: r.left + "px", top: r.top + "px", width: r.width + "px", height: r.height + "px" });
        const used = Math.max(0, ...list.map((x) => x.y + x.h));
        grid.style.height = (g.pages ? g.height(used, true) : (used + 2) * (HOME_UNIT + HOME_GAP) - HOME_GAP) + "px";
      };
      const begin = (m) => {
        mode = m;
        homeDrag = t.id;
        select(t.id);
        box.setPointerCapture?.(e.pointerId);
        grid.append(ghost);
        if (m === "carry") { box.classList.add("carried"); homeDrawerOpen(true); }
        else box.classList.add("stretching");
        if (navigator.vibrate && touch) navigator.vibrate(12);
        show(base);
      };
      // Pointer moves come faster than frames: work out only the newest one, once a frame.
      let pending = null, frame = 0;
      const move = (ev) => {
        if (mode) ev.preventDefault();
        pending = ev;
        if (!frame) frame = requestAnimationFrame(() => { frame = 0; if (pending) step(pending); });
      };
      const step = (ev) => {
        if (!mode) {
          const far = Math.hypot(ev.clientX - start.x, ev.clientY - start.y) > (touch ? 10 : 5);
          if (far && touch) { cleanup(); return; } // moving straight away on a touch screen scrolls
          if (far) begin(edge ? "stretch" : "carry"); else return;
        }
        ev.preventDefault();
        const dx = ev.clientX - start.x, dy = ev.clientY - start.y;
        const g = homeGeom(cols);
        if (mode === "carry") {
          const left = startRect.left - gridRect.left + dx, top = startRect.top - gridRect.top + dy;
          Object.assign(box.style, { left: left + "px", top: top + "px" });
          box.classList.toggle("leaving", homeOverDrawer(ev));
          const cell = homeOverDrawer(ev) ? { x: t.x, y: t.y } : g.cell(left, top, t.w);
          if (cell.x === last.x && cell.y === last.y) return;
          // The way it's moving says which side it comes into a tile from.
          const mdx = cell.x - last.x, mdy = cell.y - last.y;
          const way = Math.abs(mdx) >= Math.abs(mdy) ? (mdx > 0 ? "r" : "l") : (mdy > 0 ? "d" : "u");
          const spot = { ...self, ...cell };
          for (const o of base) if (o.id !== t.id) { if (!homeOverlap(o, spot)) delete entry[o.id]; else if (!entry[o.id]) entry[o.id] = way; }
          last = { ...last, ...cell };
          show(layoutFor(cell, (o, m) => entry[o.id] || homeSide(o, m)));
        } else {
          // Stretching: the outline follows the pointer; the tile takes the nearest whole size.
          let { x, w, h } = self;
          if (edge === "r" || edge === "c") w = Math.round((startRect.width + dx + HOME_GAP) / (g.colW + HOME_GAP));
          if (edge === "l") { w = Math.round((startRect.width - dx + HOME_GAP) / (g.colW + HOME_GAP)); }
          if (edge === "b" || edge === "c") h = Math.round((startRect.height + dy + HOME_GAP) / (HOME_UNIT + HOME_GAP));
          w = Math.max(1, Math.min(edge === "l" ? self.x + self.w : cols - self.x, w));
          h = Math.max(1, Math.min(HOME_MAX_H, h));
          if (edge === "l") x = self.x + self.w - w;
          const live = { left: startRect.left - gridRect.left + (edge === "l" ? dx : 0), top: startRect.top - gridRect.top,
            width: Math.max(60, startRect.width + (edge === "l" ? -dx : edge === "b" ? 0 : dx)), height: Math.max(60, startRect.height + (edge === "r" || edge === "l" ? 0 : dy)) };
          Object.assign(box.style, { left: live.left + "px", width: live.width + "px", height: live.height + "px" });
          if (x === last.x && w === last.w && h === last.h) return;
          last = { x, y: self.y, w, h };
          const way = edge === "l" ? "l" : edge === "r" ? "r" : "d";
          show(layoutFor({ x, w, h }, () => way));
        }
      };
      const up = (ev) => {
        if (frame) { cancelAnimationFrame(frame); frame = 0; if (pending && mode) step(pending); }
        const was = mode;
        cleanup();
        if (!was) { select(homeSelected === t.id ? null : t.id); return; }
        box.classList.remove("carried", "stretching", "leaving");
        if (was === "carry" && homeOverDrawer(ev)) { homeDrag = null; commit(shown.filter((x) => x.id !== t.id)); return; }
        homeDrag = null;
        commit(current);
      };
      const cancel = () => { const was = mode; cleanup(); if (!was) return; box.classList.remove("carried", "stretching", "leaving"); homeDrag = null; homeDrawn = ""; renderHome(); };
      const noScroll = (ev) => { if (mode) ev.preventDefault(); };
      function cleanup() {
        clearTimeout(timer);
        cancelAnimationFrame(frame); frame = 0; pending = null;
        window.removeEventListener("pointermove", move);
        window.removeEventListener("pointerup", up);
        window.removeEventListener("pointercancel", cancel);
        window.removeEventListener("touchmove", noScroll);
        ghost.remove();
        if (!mode) return;
        if (!homeEditing) return;
        homeDrawerOpen(false);
      }
      // A touch holds a moment to pick a tile up (a quick swipe scrolls); a mouse just drags.
      if (touch) timer = setTimeout(() => begin(edge ? "stretch" : "carry"), edge ? 0 : 380);
      window.addEventListener("pointermove", move);
      window.addEventListener("pointerup", up);
      window.addEventListener("pointercancel", cancel);
      window.addEventListener("touchmove", noScroll, { passive: false });
    }, on);
  }
  if (homeSelected) select(homeSelected);
}

// The drawer: slides up over the bottom of the screen while arranging, with every
// tile that isn't on the home. Drag one up onto the home, or click it to add it in
// the first gap it fits. Drag a tile down into it to take that tile off.
function homeDrawerOpen(carrying) { $("#home-drawer").classList.toggle("drop", !!carrying); }
function homeOverDrawer(ev) {
  const d = $("#home-drawer"); if (d.hidden) return false;
  const r = d.getBoundingClientRect();
  return ev.clientY >= r.top && ev.clientX >= r.left && ev.clientX <= r.right;
}
function homeDrawer(content, cols) {
  const drawer = $("#home-drawer");
  drawer.hidden = !homeEditing;
  // Over the page, beside the side bar (the full width where the bar sits at the bottom).
  const rail = $("#rail"), rr = rail && rail.getBoundingClientRect();
  drawer.style.left = rr && rr.width < 200 && rr.height > innerHeight / 2 ? rr.right + "px" : "0px";
  document.body.classList.toggle("home-arranging", homeEditing);
  if (!homeEditing) return;
  $("#home-mode").value = homePages ? "pages" : "scroll";
  const on = homeTilesFor(cols);
  const missing = Object.keys(HOME_TILES).filter((id) => HOME_TILES[id].ok() && !on.some((t) => t.id === id));
  const add = (id, spot) => {
    const [w, , h] = HOME_TILES[id].size;
    const shownNow = on.filter((t) => homeShown(t) && content[t.id]);
    let list;
    if (spot) {
      const t = { id, w: Math.min(+w, cols), h: +h, x: Math.min(spot.x, cols - Math.min(+w, cols)), y: spot.y, pinned: true };
      list = homeFitPages(homeMakeRoom(shownNow.map((x) => ({ ...x })).concat(t), t, cols), cols);
    } else list = homePack([{ id, w: +w, h: +h }], cols, shownNow);
    homeLayout[cols] = list.map(({ id, w, h, x, y }) => ({ id, w, h, x, y })).concat(on.filter((t) => !shownNow.includes(t)));
    homeSelected = id;
    saveHomeLayout();
  };
  const cards = missing.map((id) => {
    const [w, , h] = HOME_TILES[id].size;
    const shape = el("span", { class: "drawer-shape", style: `--w:${w};--h:${h}` });
    shape.innerHTML = icon(HOME_TILES[id].icon);
    const card = el("button", { type: "button", class: "drawer-tile", title: "Drag it onto your home, or click to add it" },
      shape, el("span", { class: "drawer-name" }, HOME_TILES[id].name()), el("span", { class: "dash-sub" }, `${w} × ${h}`));
    card.addEventListener("click", () => { if (!card._dragged) add(id); card._dragged = false; });
    // Dragging a tile up out of the drawer: an outline shows where it will land.
    card.addEventListener("pointerdown", (e) => {
      if (e.button !== 0) return;
      const start = { x: e.clientX, y: e.clientY };
      const grid = $("#home-grid");
      const ghost = el("div", { class: "tile-ghost" });
      let going = false, spot = null;
      const move = (ev) => {
        if (!going && start.y - ev.clientY > 12) { going = true; card._dragged = true; grid.append(ghost); }
        if (!going) return;
        ev.preventDefault();
        const g = homeGeom(cols), gr = grid.getBoundingClientRect();
        const tw = Math.min(+w, cols);
        const r0 = g.rect({ x: 0, y: 0, w: tw, h: +h });
        spot = homeOverDrawer(ev) ? null : g.cell(ev.clientX - gr.left - r0.width / 2, ev.clientY - gr.top - Math.min(r0.height / 2, 60), tw);
        ghost.hidden = !spot;
        if (spot) { const r = g.rect({ ...spot, w: tw, h: +h }); Object.assign(ghost.style, { left: r.left + "px", top: r.top + "px", width: r.width + "px", height: r.height + "px" }); }
      };
      const up = () => {
        window.removeEventListener("pointermove", move); window.removeEventListener("pointerup", up);
        ghost.remove();
        if (going && spot) add(id, spot);
      };
      window.addEventListener("pointermove", move);
      window.addEventListener("pointerup", up);
    });
    return card;
  });
  // Module first: each module's tiles together, under its name (Tasks: Mine, to-dos, chores, routines).
  const groupOf = (id) => TILE_GROUPS.find(([, ids]) => ids.includes(id)) || ["Glance", []];
  const groups = [];
  missing.forEach((id, i) => { const g = groupOf(id)[0]; let e = groups.find((x) => x[0] === g); if (!e) groups.push(e = [g, []]); e[1].push(cards[i]); });
  groups.sort((a, b) => TILE_GROUPS.findIndex(([g]) => g === a[0]) - TILE_GROUPS.findIndex(([g]) => g === b[0]));
  const list = $("#home-drawer-list");
  list.classList.remove("modules");
  if (!cards.length) { homeDrawerState.open = null; list.replaceChildren(el("p", { class: "muted small" }, "Every tile is on your home.")); return; }
  list.replaceChildren(drawerLayers(groups.map(([g, cs]) => {
    const rep = (TILE_GROUPS.find(([x]) => x === g) || [, []])[1][0];
    return { name: g, items: cs, icon: rep && HOME_TILES[rep] ? icon(HOME_TILES[rep].icon) : cs[0].querySelector(".drawer-shape").innerHTML };
  }), homeDrawerState, () => homeDrawer(content, cols), "drag one up, or click it"));
}

// The add-a-tile drawer's two layers, shared by the console's Home and the layout simulator.
// On top, the modules as cards; choosing one parts that layer like two doors sliding apart,
// showing that module's tiles underneath on a deeper shade. Choosing it again (Back, or
// Escape) closes the doors. A module whose tiles are all placed closes by itself.
// groups: [{ name, items: [elements], icon: svg html }]; state: { open, animate }.
function drawerLayers(groups, state, redraw, hint) {
  if (state.open && !groups.some((g) => g.name === state.open)) state.open = null;
  const open = state.open, animate = state.animate; state.animate = false;
  const layers = el("div", { class: "drawer-layers" + (open && !animate ? " open" : "") });
  const closeDoors = () => {
    const was = state.open;
    layers.classList.remove("open");
    setTimeout(() => {
      if (state.open !== was) return;
      state.open = null; redraw();
      document.querySelector(`.drawer-door.left .drawer-module[data-g="${CSS.escape(was)}"]`)?.focus();
    }, matchMedia("(prefers-reduced-motion: reduce)").matches ? 0 : 300);
  };
  // Underneath: the chosen module's tiles.
  const under = el("div", { class: "drawer-under", inert: open ? null : "" });
  if (open) {
    const back = el("button", { type: "button", class: "drawer-back", "aria-label": `Close ${open}, back to all modules`, onclick: closeDoors }, "‹ ", open);
    under.append(el("div", { class: "drawer-under-head" }, back, el("span", { class: "muted small" }, hint)),
      el("div", { class: "drawer-under-tiles" }, ...groups.find((g) => g.name === open).items));
  }
  // On top: the modules. Each door holds the whole layer and shows its half; only the left
  // copy is in the tab order and read aloud, the right one is there to be seen and clicked.
  const door = (side) => {
    const grid = el("div", { class: "drawer-modules" }, el("p", { class: "muted small drawer-step" }, "Add a tile: choose what it's for"), ...groups.map(({ name, items, icon: svg }) => {
      const n = items.length;
      const b = el("button", { type: "button", class: "drawer-module", "data-g": name, "aria-label": `${name}: ${n} tile${n === 1 ? "" : "s"}`,
        onclick: () => { if (state.open) return; state.open = name; state.animate = true; redraw(); } });
      if (side === "right") b.tabIndex = -1;
      const i = el("span", { class: "drawer-module-icon", "aria-hidden": "true" }); i.innerHTML = svg;
      b.append(i, el("span", { class: "drawer-module-name" }, name), el("span", { class: "dash-sub" }, `${n} tile${n === 1 ? "" : "s"}`));
      return b;
    }));
    const d = el("div", { class: "drawer-door " + side }, grid);
    if (side === "right") d.setAttribute("aria-hidden", "true");
    if (open) d.setAttribute("inert", "");
    return d;
  };
  const left = door("left"), right = door("right");
  // The two halves scroll together.
  [left, right].forEach((d, i) => d.addEventListener("scroll", () => { const o = i ? left : right; if (o.scrollTop !== d.scrollTop) o.scrollTop = d.scrollTop; }));
  layers.append(under, left, right);
  if (open && animate) requestAnimationFrame(() => requestAnimationFrame(() => { layers.classList.add("open"); under.querySelector(".drawer-back")?.focus(); }));
  return layers;
}
const homeDrawerState = { open: null, animate: false }; // the module open in the drawer (null: the modules)
document.addEventListener("keydown", (e) => { if (e.key === "Escape" && homeDrawerState.open && homeEditing) $("#home-drawer-list .drawer-back")?.click(); });
// The drawer's groups, by module ("Glance" last: the rest).
const TILE_GROUPS = [["Map", ["map", "people"]], ["Tasks", ["mine", "todos", "chores", "routines"]], ["Calendar", ["calendar", "today"]], ["Chat", ["chat"]], ["Meals", ["meals"]],
  ["Maintenance", ["maintenance", "homestead"]], ["Tools", ["tools", "progress", "meetings", "fuel", "weatheralerts", "screentime"]], ["Profiles", ["profiles"]], ["Admin", ["devices"]]];
$("#home-arrange").addEventListener("click", () => {
  homeEditing = !homeEditing;
  homeSelected = null;
  homeDrawerState.open = null;
  homeBeforeCompact = null; $("#home-uncompact").hidden = true;
  $("#home-arrange").textContent = homeEditing ? "Done" : "Arrange";
  homeDrawn = ""; renderHome();
});
$("#home-done").addEventListener("click", () => $("#home-arrange").click());
// Compact packs this screen's tiles together; Undo (until anything else changes) puts them back.
let homeBeforeCompact = null;
// Undo puts back the whole home as it was before Compact or switching to a saved layout.
function homeKeepForUndo() {
  homeBeforeCompact = { layout: JSON.parse(JSON.stringify(homeLayout)) };
  $("#home-uncompact").hidden = false;
}
$("#home-mode").addEventListener("change", (e) => setHomeMode(e.target.value !== "scroll"));
$("#home-compact").addEventListener("click", () => {
  const cols = homeCols();
  const now = homeTilesFor(cols);
  const shown = now.filter((t) => homeShown(t));
  const packed = homeCompact(shown.map((t) => ({ ...t })), cols).map(({ id, w, h, x, y }) => ({ id, w, h, x, y }));
  if (JSON.stringify(packed) === JSON.stringify(shown.map(({ id, w, h, x, y }) => ({ id, w, h, x, y })))) { toast("No gaps to close"); return; }
  homeKeepForUndo();
  homeLayout[cols] = packed.concat(now.filter((t) => !homeShown(t)));
  homeBeforeCompact.after = JSON.stringify(homeLayout);
  saveHomeLayout();
});
$("#home-uncompact").addEventListener("click", () => {
  const b = homeBeforeCompact;
  $("#home-uncompact").hidden = true;
  homeBeforeCompact = null;
  if (!b || JSON.stringify(homeLayout) !== b.after) return;
  homeLayout = b.layout;
  saveHomeLayout();
});
// Saved layouts: keep this arrangement under a name, switch to one, or remove one.
$("#home-presets").addEventListener("click", () => {
  const dlg = el("dialog", { class: "presets-dialog", "aria-labelledby": "presets-title" });
  const put = async (list, done) => {
    try { homePresets = (await api("PUT", "/api/console/home/presets", { presets: list })).presets; toast(done); draw(); }
    catch (err) { toast(err.message); }
  };
  const name = el("input", { type: "text", maxlength: "40", placeholder: "Name, e.g. Weekdays", "aria-label": "Name for this layout" });
  const draw = () => dlg.replaceChildren(
    el("h2", { id: "presets-title" }, "Saved layouts"),
    homePresets.length ? el("ul", { class: "list presets-list" }, ...homePresets.map((p) => el("li", {},
      el("span", { class: "grow" }, p.name, el("span", { class: "muted small" }, ` · ${p.tiles.filter((t) => !/^[24]\//.test(t)).length} tiles`)),
      el("button", { type: "button", class: "secondary small", onclick: () => {
        const next = homeDecode(p.tiles) || { 6: [] };
        homeKeepForUndo();
        homeLayout = next;
        homeBeforeCompact.after = JSON.stringify(homeLayout);
        dlg.close(); saveHomeLayout(); toast(`Using "${p.name}"`);
      } }, "Use"),
      el("button", { type: "button", class: "link small", "aria-label": `Remove ${p.name}`, onclick: () => put(homePresets.filter((x) => x !== p), `Removed "${p.name}"`) }, "Remove"),
    ))) : el("p", { class: "muted" }, "None yet. Save this layout to switch back to it later."),
    el("form", { class: "row presets-save", onsubmit: (e) => {
      e.preventDefault();
      const n = name.value.trim(); if (!n) { name.focus(); return; }
      const same = homePresets.find((x) => x.name.toLowerCase() === n.toLowerCase());
      if (same && !confirm(`Replace "${same.name}" with this layout?`)) return;
      name.value = "";
      put(homePresets.filter((x) => x !== same).concat({ name: n, tiles: homeEncode() }), `Saved "${n}"`);
    } }, name, el("button", { type: "submit" }, "Save this layout")),
    el("div", { class: "row end" }, el("button", { type: "button", class: "secondary", onclick: () => dlg.close() }, "Close")));
  draw();
  dlg.addEventListener("close", () => dlg.remove());
  document.body.append(dlg); dlg.showModal(); name.focus();
});
$("#home-reset").addEventListener("click", () => { if (confirm("Put your home back to the usual tiles?")) saveHomeLayout(true); });
// A wider or narrower window: the tiles take their places for it at once.
new ResizeObserver(() => { const g = $("#home-grid"); if (!g._cols || g._cols !== homeCols()) { g._cols = homeCols(); if (view === "home") { homeDrawn = ""; renderHome(); } } else if (!homeDrag && g._place) g._place(); }).observe($("#home-grid"));

// The home map: everyone sharing, fitted to them, a click away from the full map.
let homeMap = null, homeTiles = "", homeMarkers = [], homeFitFor = "";
function homeMapDraw() {
  const box = homeMapBox;
  if (!box || !moduleOn("thereabouts") || typeof L === "undefined") return;
  if (!homeMap) {
    homeMap = L.map(box, { zoomControl: false, attributionControl: true, scrollWheelZoom: false }).setView([20, 0], 2);
  }
  if (appliedTiles && appliedTiles !== homeTiles) {
    homeTiles = appliedTiles;
    homeMap.eachLayer((l) => l.remove());
    L.tileLayer(appliedTiles, { maxZoom: 19, attribution: (serverTiles || {}).tileAttribution || "© OpenStreetMap contributors", referrerPolicy: "strict-origin-when-cross-origin" }).addTo(homeMap);
    homeMarkers = [];
  }
  homeMarkers.forEach((m) => m.remove());
  homeMarkers = [];
  const pts = [];
  for (const m of lastMembers) {
    if (!m.loc || m.paused) continue;
    const pos = [m.loc.lat, m.loc.lon];
    pts.push(pos);
    homeMarkers.push(L.marker(pos, { icon: L.divIcon({ className: "pin", iconSize: [34, 34], iconAnchor: [17, 17],
      html: `<div class="avatar${m.sosSince ? " sos" : ""}${m.emoji ? " emoji" : ""}" style="background:${m.color}">${m.emoji || initial(m.name)}</div>` }) }).bindTooltip(m.name).addTo(homeMap));
  }
  if (!pts.length) for (const p of places) pts.push([p.lat, p.lon]);
  // Fit to everyone once, and again only when who's on the map changes, so a
  // zoom or pan isn't undone by the 10-second refresh.
  const fitFor = lastMembers.filter((m) => m.loc && !m.paused).map((m) => m.id).join(",") || "places";
  setTimeout(() => {
    homeMap.invalidateSize();
    if (pts.length && fitFor !== homeFitFor) { homeFitFor = fitFor; homeMap.fitBounds(pts, { padding: [40, 40], maxZoom: 15 }); }
  }, 0);
}

// A person's circle: their picture, or their emoji (or initial) on their color.
function faceStyle(m) {
  return `background-color:${m.color}` + (m.photo ? `;background-image:url("/api/avatars/${encodeURIComponent(m.id)}?v=${encodeURIComponent(m.photo)}")` : "");
}
function avatarOf(m) {
  return el("div", { class: "avatar" + (m.emoji ? " emoji" : "") + (m.photo ? " has-photo" : ""), style: faceStyle(m) }, m.photo ? "" : m.emoji || initial(m.name));
}

// Crop a picked picture for a round icon: drag to move it, zoom, turn it a quarter at a time,
// previewed in the same circle the icon uses. Resolves to a square JPEG, or null on Cancel
// (nothing is saved and the old picture stays).
function cropPhoto(file) {
  return new Promise((resolve) => {
    // Decoded straight from the file (the page's security rules don't allow blob: pictures);
    // the browser turns camera photos upright as it decodes.
    createImageBitmap(file).catch(() => null).then((img) => {
      if (!img) { alert("That picture can't be opened."); resolve(null); return; }
      const S = 280; // preview size in CSS pixels
      const canvas = el("canvas", { class: "crop-canvas", width: String(S * 2), height: String(S * 2), tabindex: "0", role: "img",
        "aria-label": "Picture preview. Drag, or use the arrow keys, to move it; plus and minus zoom." });
      let turn = 0, zoom = 1, dx = 0, dy = 0; // dx, dy: offset of the picture's centre, in preview pixels
      const iw = () => (turn % 2 ? img.height : img.width), ih = () => (turn % 2 ? img.width : img.height);
      const base = () => S / Math.min(iw(), ih()); // scale at which the short side fills the circle
      const clamp = () => {
        const sc = base() * zoom, mx = Math.max(0, (iw() * sc - S) / 2), my = Math.max(0, (ih() * sc - S) / 2);
        dx = Math.min(mx, Math.max(-mx, dx)); dy = Math.min(my, Math.max(-my, dy));
      };
      const paint = (ctx, size, round) => {
        const k = size / S, sc = base() * zoom * k;
        ctx.clearRect(0, 0, size, size);
        ctx.save();
        if (round) { ctx.beginPath(); ctx.arc(size / 2, size / 2, size / 2, 0, Math.PI * 2); ctx.clip(); }
        ctx.translate(size / 2 + dx * k, size / 2 + dy * k);
        ctx.rotate(turn * Math.PI / 2);
        ctx.drawImage(img, -img.width * sc / 2, -img.height * sc / 2, img.width * sc, img.height * sc);
        ctx.restore();
      };
      const draw = () => { clamp(); paint(canvas.getContext("2d"), S * 2, true); };
      // Drag with a finger or the mouse (pointer events, so phones work too).
      let from = null;
      canvas.addEventListener("pointerdown", (e) => { from = { x: e.clientX, y: e.clientY, dx, dy }; canvas.setPointerCapture(e.pointerId); });
      canvas.addEventListener("pointermove", (e) => { if (!from) return; dx = from.dx + e.clientX - from.x; dy = from.dy + e.clientY - from.y; draw(); });
      const stop = () => { from = null; };
      canvas.addEventListener("pointerup", stop); canvas.addEventListener("pointercancel", stop);
      const slider = el("input", { type: "range", min: "1", max: "4", step: "0.01", value: "1", "aria-label": "Zoom" });
      slider.addEventListener("input", () => { zoom = +slider.value; draw(); });
      canvas.addEventListener("wheel", (e) => { e.preventDefault(); zoom = Math.min(4, Math.max(1, zoom * (e.deltaY < 0 ? 1.08 : 1 / 1.08))); slider.value = String(zoom); draw(); }, { passive: false });
      canvas.addEventListener("keydown", (e) => {
        const step = 10, keys = { ArrowLeft: [-step, 0], ArrowRight: [step, 0], ArrowUp: [0, -step], ArrowDown: [0, step] };
        if (keys[e.key]) { dx += keys[e.key][0]; dy += keys[e.key][1]; }
        else if (e.key === "+" || e.key === "=") zoom = Math.min(4, zoom * 1.1);
        else if (e.key === "-") zoom = Math.max(1, zoom / 1.1);
        else return;
        e.preventDefault(); slider.value = String(zoom); draw();
      });
      const rotate = (by) => { turn = (turn + by + 4) % 4; [dx, dy] = by > 0 ? [-dy, dx] : [dy, -dx]; draw(); };
      const dlg = el("dialog", { class: "crop-dialog", "aria-label": "Crop the picture" });
      const done = (blob) => { dlg.close(); img.close(); resolve(blob); };
      dlg.append(el("h2", {}, "Crop the picture"),
        el("div", { class: "crop-frame" }, canvas),
        el("div", { class: "row crop-tools" },
          el("button", { type: "button", class: "secondary", "aria-label": "Turn left", onclick: () => rotate(-1) }, "⟲"),
          el("label", { class: "grow crop-zoom" }, "Zoom ", slider),
          el("button", { type: "button", class: "secondary", "aria-label": "Turn right", onclick: () => rotate(1) }, "⟳")),
        el("div", { class: "row crop-actions" },
          el("button", { type: "button", class: "secondary", onclick: () => done(null) }, "Cancel"),
          el("button", { type: "button", onclick: () => {
            const out = el("canvas", { width: "640", height: "640" });
            paint(out.getContext("2d"), 640, false);
            out.toBlob((b) => done(b), "image/jpeg", 0.9);
          } }, "Use this")));
      dlg.addEventListener("cancel", (e) => { e.preventDefault(); done(null); });
      dlg.addEventListener("close", () => dlg.remove());
      document.body.append(dlg); dlg.showModal(); draw(); canvas.focus();
    });
  });
}

// The Family list's groups: a name and one line each.
const FAMILY_GROUPS = {
  admin: ["Admins", "Grown-ups who run the family's FamLogic: people, modules and settings. Admin Mode lets them manage children's things."],
  parent: ["Adults", "Everything for themselves; others' personal things only when shared with them."],
  grandparent: ["Grandparents", "The app for themselves, with bigger buttons if they like. No admin pages."],
  friend: ["Friends", "The map, the calendar and chats they're added to, with the people in their groups. Open someone to allow more."],
  older_child: ["Older children", "Sign in with a password. A parent sets what they can use."],
  younger_child: ["Younger children", "Sign in with a member code from a parent. A parent sets what they can use."],
  dependent: ["Not using the app", "Babies and others without an account: tagged and in profiles, but they don't sign in."],
};
const ACCESS_LABELS = { display: "Family display", admin: "Admin", parent: "Parent", grandparent: "Grandparent", friend: "Friend", older_child: "Older child", younger_child: "Younger child", dependent: "Doesn't use the app" };
const displayName = (m) => m.name;

// Family: everyone, each opening up to what they can use (what was Access & Control),
// then who's still to join, the paired displays (not people) and the groups.
function renderFamily() {
  drawnSig.family = peopleSig();
  const focus = location.hash.split("/")[2];
  if (focus && !accessOpen.has(focus)) { accessOpen.add(focus); history.replaceState(null, "", "#/family"); }
  if (isAdmin()) loadPIN();
  const roles = serverFeatures.includes("roles");
  const canSetUp = isAdmin() || (me.member && me.member.role === "parent");
  const people = lastMembers.filter((m) => m.access !== "display");
  // The main admin isn't in the family yet: offer to add them.
  const meRow = me.owner && !me.member && !me.ownerInFamily ? el("li", { class: "acc you-row" },
    el("div", { class: "acc-head" }, el("div", { class: "grow" }, el("div", { class: "title" }, "You're not in the family list yet"),
      el("div", { class: "sub" }, "Make your own account so you're on the map and in chats. The admin password stays, for recovery.")),
      el("button", { type: "button", class: "tonal", onclick: () => openSetupStep("You") }, "Add yourself"))) : null;
  // Grouped by role, each group with one line about the role (not repeated under each person).
  const accessOf = (m) => m.access || (m.role === "child" ? "younger_child" : m.role === "dependent" ? "dependent" : "parent");
  const order = ["admin", "parent", "grandparent", "friend", "older_child", "younger_child", "dependent"];
  const sorted = [...people].sort((a, b) => (order.indexOf(accessOf(a)) + 99) % 99 - (order.indexOf(accessOf(b)) + 99) % 99);
  let lastGroup = "";
  const rowsOut = [];
  sorted.forEach((m) => {
    const g = accessOf(m);
    if (g !== lastGroup) {
      lastGroup = g;
      rowsOut.push(el("li", { class: "acc-group" }, el("h3", {}, FAMILY_GROUPS[g] ? FAMILY_GROUPS[g][0] : (ACCESS_LABELS[g] || g)),
        FAMILY_GROUPS[g] ? el("p", { class: "muted small" }, FAMILY_GROUPS[g][1]) : null));
    }
    rowsOut.push(familyRow(m));
  });
  $("#family-list").replaceChildren(...(meRow ? [meRow] : []), ...rowsOut);
  function familyRow(m) {
    const access = accessOf(m);
    let control;
    if (!roles || !isAdmin() || access === "dependent") {
      control = el("span", { class: "badge" + (access === "admin" ? " on" : "") }, ACCESS_LABELS[access] || access);
    } else {
      control = el("select", { class: "role-select", "aria-label": `${m.name}'s role` },
        ...["admin", "parent", "grandparent", "friend", "older_child", "younger_child"].map((a) => {
          const o = el("option", { value: a }, ACCESS_LABELS[a]);
          // Only a main admin makes or unmakes admins.
          if (!me.owner && (a === "admin" || access === "admin") && a !== access) o.disabled = true;
          return o;
        }),
        familyPresets.length ? el("optgroup", { label: "Your presets" }, ...familyPresets.map((p) => {
          const o = el("option", { value: `preset:${p.id}` }, p.name);
          if (!me.owner && access === "admin") o.disabled = true;
          return o;
        })) : null);
      const now = m.familyPreset && access !== "admin" ? `preset:${m.familyPreset}` : access;
      control.value = now;
      control.addEventListener("change", async () => {
        if (control.value.startsWith("preset:") && !confirm(`Give ${m.name} this preset? They start from it, and anything set for ${m.name} alone is cleared.`)) { control.value = now; return; }
        try { await api("PUT", `/api/admin/members/${m.id}/role`, { role: control.value }); accessData.delete(m.id); refresh(); }
        catch (err) { alert(err.message); control.value = now; }
      });
    }
    const sub = access === "dependent" || access === "younger_child" ? "" : isAdmin() ? account(m) : "";
    const opens = canSetUp && access !== "dependent";
    // The cue: a child's settings are a parent's to set; adults just see a note.
    const cue = access === "younger_child" || access === "older_child" ? el("span", { class: "acc-cue" }, "Set what they can use") : null;
    const head = el("div", { class: "acc-head" + (opens ? " opens" : ""), role: opens ? "button" : null, tabindex: opens ? "0" : null, "aria-expanded": opens ? String(accessOpen.has(m.id)) : null },
      avatarOf(m),
      el("div", { class: "grow" },
        el("div", { class: "title" }, m.name, cue),
        sub ? el("div", { class: "sub" }, sub) : null),
      control,
      isAdmin() ? moreButton(`Options for ${m.name}`, [
        ["Rename…", () => rename(m)],
        ["Icon and color…", () => openIconPicker(m)],
        ...(me.owner && access === "admin" ? [[m.mainAdmin ? "No longer a main admin…" : "Make a main admin…", () => setMainAdmin(m)]] : []),
        ...(access === "dependent" || (access === "admin" && !mayManageSignIn(m)) ? [] : [[access === "younger_child" ? "New member code…" : "Member code (new password)…", () => resetSignIn(m)]]),
        ...(mayManageSignIn(m) ? ["-", ["Remove from server…", () => removeMember(m), "danger"]] : []),
      ]) : null);
    if (opens) head.insertAdjacentHTML("beforeend", caret);
    const body = el("div", { class: "acc-body", id: "acc-" + m.id });
    body.hidden = !(opens && accessOpen.has(m.id));
    if (opens) {
      const toggle = (e) => {
        if (e.target.closest("select, button, .more, a")) return;
        if (e.type === "keydown" && e.key !== "Enter" && e.key !== " ") return;
        e.preventDefault();
        const open = !accessOpen.has(m.id);
        open ? accessOpen.add(m.id) : accessOpen.delete(m.id);
        head.setAttribute("aria-expanded", String(open));
        body.hidden = !open;
        if (open) fillAccess(m, body);
      };
      head.addEventListener("click", toggle);
      head.addEventListener("keydown", toggle);
      if (accessOpen.has(m.id)) fillAccess(m, body);
    }
    return el("li", { class: "acc" }, head, body);
  }
  if (!people.length) $("#family-list").append(el("li", { class: "muted" }, "Nobody yet. Invite the first person."));
  // The end-of-day wrap-up (parents).
  if (isAdmin() && !renderFamily.wrapLoaded) {
    renderFamily.wrapLoaded = true;
    api("GET", "/api/wrapup").then((w) => { $("#wrapup-on").checked = !!w.time; if (w.time) $("#wrapup-time").value = w.time; }).catch(() => { $("#wrapup-block").hidden = true; });
  }
  renderPresets();
  // Paired displays, apart from the people.
  const displays = lastMembers.filter((m) => m.access === "display");
  $("#displays-block").hidden = !displays.length;
  $("#display-list").replaceChildren(...displays.map((m) => el("li", {},
    avatarOf(m),
    el("div", { class: "grow" }, el("div", { class: "title" }, m.name), el("div", { class: "sub" }, "Family display")),
    isAdmin() ? moreButton(`Options for ${m.name}`, [
      ["Rename…", () => rename(m)],
      ["See it under Devices", () => { location.hash = "#/devices"; }],
      "-",
      ["Remove…", () => removeMember(m), "danger"],
    ]) : null)));
}

// ---- the parent PIN (admins)
async function loadPIN() {
  try {
    const { set } = await api("GET", "/api/admin/pin");
    $("#pin-status").textContent = set ? "Set. It unlocks settings on children's devices and family displays."
      : "Not set yet. Set one so children's devices can keep their settings locked.";
    $("#pin-set").textContent = set ? "Change PIN…" : "Set PIN…";
    $("#pin-clear").hidden = !set;
  } catch (_) { $("#pin-row").hidden = true; }
}
const saveWrapUp = async () => {
  try { await api("PUT", "/api/wrapup", { time: $("#wrapup-on").checked ? $("#wrapup-time").value : "" }); toast($("#wrapup-on").checked ? "The wrap-up comes at " + $("#wrapup-time").value : "No wrap-up"); }
  catch (err) { alert(err.message); }
};
$("#wrapup-on").addEventListener("change", saveWrapUp);
$("#wrapup-time").addEventListener("change", () => { if ($("#wrapup-on").checked) saveWrapUp(); });
$("#pin-set").addEventListener("click", async () => {
  const pin = prompt("New parent PIN (4 to 8 digits). Every parent uses the same one:");
  if (pin === null) return;
  if (!/^[0-9]{4,8}$/.test(pin)) { alert("The PIN is 4 to 8 digits."); return; }
  if (prompt("Type it again:") !== pin) { alert("Those didn't match."); return; }
  try { await api("PUT", "/api/admin/pin", { pin }); loadPIN(); } catch (err) { alert(err.message); }
});
$("#pin-clear").addEventListener("click", async () => {
  if (!confirm("Remove the parent PIN? Children's devices will then keep their settings closed until a new one is set.")) return;
  try { await api("PUT", "/api/admin/pin", { pin: "" }); loadPIN(); } catch (err) { alert(err.message); }
});

// ---- Access & Control: what each person can use (parents and admins)
const TILE_NAMES = { map: "Map", chat: "Chat", sos: "SOS", checkin: "Check In",
  calendar: "Calendar", todos: "Checklists", chores: "Chores", meals: "Meals",
  routines: "Routines", nudges: "Nudges", ride: "Pickup", steward: "Steward", display: "Family Display", meetings: "Meetings",
  outings: "Health", garage: "Vehicles", ledger: "Budget", pets: "Pets", profiles: "Profiles", homestead: "Home Care", contacts: "Contacts",
  today: "Today", feed: "Feed", whoshome: "Who's Home", countdown: "Countdown", clock: "Clock", note: "Bulletin Board",
  quickadd: "Add to a Checklist", quiet: "Quiet Time", weather: "Weather", startroutine: "Start a Routine", frame: "Picture Frame",
  maintenance: "Maintenance", fuel: "Fuel & Mileage", progress: "Progress Tracker", tools: "Tools", weatheralerts: "Weather Alerts", screentime: "Screen Time",
  "tasks.mine": "Tasks", "tasks.todos": "Checklists", "tasks.chores": "Chores", "tasks.routines": "Routines" };
const TILE_ICONS = { map: "pin", chat: "chat", sos: "sos", checkin: "check", calendar: "calendar", todos: "checklist", chores: "chore", meals: "meal",
  routines: "routine", nudges: "star", ride: "car", steward: "spark", display: "tv", meetings: "people", outings: "walk", garage: "car", ledger: "wallet",
  pets: "paw", profiles: "idcard", homestead: "house", contacts: "book", today: "sun", feed: "note", whoshome: "home", countdown: "calendar",
  clock: "sun", note: "note", quickadd: "checklist", quiet: "tv", weather: "sun", startroutine: "routine", frame: "camera",
  maintenance: "house", fuel: "car", progress: "star", tools: "spark", weatheralerts: "storm", screentime: "device",
  "tasks.mine": "todo", "tasks.todos": "checklist", "tasks.chores": "chore", "tasks.routines": "routine" };
// Tiles set up on the phone for one thing each ("startroutine.<code>", "checklist.<code>", "countdown.<code>").
const SET_UP_TILE = /^(startroutine|checklist|countdown|progress)\./;
const tileKind = (t) => t.startsWith("checklist.") ? "todos" : (SET_UP_TILE.test(t) ? t.split(".")[0] : t);
const tileName = (t) => t.startsWith("convo.") ? "Chat Shortcut" : (TILE_NAMES[tileKind(t)] || t);
const LEVEL_NAMES = { off: "Off", view: "View only", add: "Can add", full: "Full" };
// Older sizes, shown as their new names.
const OLD_SIZES = { half: "1x1", wide: "3x1", big: "3x2" };
const accessData = new Map();   // id -> their settings from the server
const caret = '<svg class="acc-caret" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true"><path d="m6 9 6 6 6-6"/></svg>';

// What the Access and Family pages show about people, to tell when they need redrawing.
const drawnSig = {};
function peopleSig() {
  return lastMembers.map((m) => [m.id, m.name, m.access, m.role, m.emoji, m.color, m.voice, m.username, m.hasPassword, m.presetName, m.mainAdmin].join("|")).join(";") + JSON.stringify(familyPresets);
}

// The family's initial ("The Smiths" → S), for the family chat's crest; null if the name has no surname.
function familyInitial() {
  const skip = new Set(["the", "our", "family", "famlogic", "household", "home", "clan", "house", "crew", "of", "and", "&"]);
  const word = ($("#family-name").textContent || "").split(/[\s\-_]+/).find((w) => w && !skip.has(w.toLowerCase()));
  const ch = word && [...word].find((x) => /\p{L}/u.test(x));
  return ch ? ch.toUpperCase() : null;
}

// What someone can see and do (from the server, which decides it).
let accessSummaries = {};
// Folded (closed until opened) under someone's switches; open on its own for grown-ups.
const summaryBox = (lines, foldKey) => (lines && lines.length) ? (foldKey
  ? accFold(foldKey, `Access summary (${lines.length})`, false, "acc-summary acc-summary-fold", el("ul", {}, ...lines.map((l) => el("li", {}, l))))
  : el("div", { class: "acc-summary" }, el("h3", {}, "Access"), el("ul", {}, ...lines.map((l) => el("li", {}, l))))) : null;

async function fillAccess(m, body) {
  const access = m.access || "parent";
  if (["parent", "admin", "friend", "dependent", "display"].includes(access)) {
    body.replaceChildren(...[summaryBox(accessSummaries[m.id]),
      ["parent", "admin", "friend"].includes(access) && isAdmin() ? permissionsFold(m, () => {
        const old = body.querySelector(".acc-summary"), now = summaryBox(accessSummaries[m.id]);
        if (old && now) old.replaceWith(now);
      }) : null].filter(Boolean));
    return;
  }
  if (!accessData.has(m.id)) body.replaceChildren(el("p", { class: "acc-note" }, "Loading…"));
  try { accessData.set(m.id, await api("GET", `${memberBase()}/${m.id}/kid`)); }
  catch (err) { body.replaceChildren(el("p", { class: "acc-note" }, err.message)); return; }
  drawAccess(m, body);
}

async function saveAccess(m, body, change, label = "Saved") {
  try {
    accessData.set(m.id, await api("PUT", `${memberBase()}/${m.id}/kid`, change));
    drawAccess(m, body);
    const note = body.querySelector(".acc-saved");
    if (note) { note.textContent = label; setTimeout(() => { note.textContent = ""; }, 1800); }
  } catch (err) { alert(err.message); drawAccess(m, body); }
}

// "What can they do?": every permission, as it is for this person, and a choice to set it for them
// alone. onSaved: redraw what else on the page says it (a child's switches, the summary).
function permissionsFold(m, onSaved) {
  return permFold({
    key: m.id, title: `What can ${m.name} do?`, path: `${memberBase()}/${m.id}/permissions`, who: m.name, usual: "As usual", counted: "set for them",
    note: (d) => `${d.presetName}. “As usual” follows that${m.role === "child" ? " and the choices above" : ""}; anything else is for ${m.name} alone. ` + (d.admin ? "In Admin Mode an admin can do all of it. " : ""),
    onDraw: (d) => { accessSummaries[m.id] = d.summary; }, onSaved,
    links: (changed, save) => changed.length ? [
      permLink("Put everything back to usual", () => { if (confirm(`Clear what's been set for ${m.name} here, one by one?`)) save({ reset: true, set: unsetAll(changed) }); }),
      isAdmin() ? permLink("Save as a preset…", async () => {
        const name = prompt(`A preset with what ${m.name} can do now, to give to others too. What's it called?`);
        if (!name) return;
        try { await api("POST", "/api/admin/presets", { name, person: m.id }); accessData.delete(m.id); await refresh(); } catch (err) { alert(err.message); }
      }) : null] : [],
  });
}
const permLink = (text, onclick) => el("button", { type: "button", class: "link", onclick }, text);
const unsetAll = (ps) => Object.fromEntries(ps.map((p) => [`${p.area}/${p.action}`, ""]));

// A list of permissions by area, each with a choice: as it would be, allow or don't allow. Loaded
// when opened. o: {key, title, path (GET and PUT), who, usual, counted, note, links, onDraw, onSaved}.
function permFold(o) {
  const list = el("div", {}, el("p", { class: "acc-note" }, "Loading…"));
  const count = el("span", { class: "acc-saved" });
  const fold = accFold(`${o.key}:perms`, [el("span", {}, o.title), count], false, "acc-sec", list);
  let loaded = false;
  const save = async (change) => {
    try { draw(await api("PUT", o.path, change)); if (o.onSaved) o.onSaved(); }
    catch (err) { alert(err.message); load(); }
  };
  const draw = (d) => {
    if (o.onDraw) o.onDraw(d);
    const focus = list.contains(document.activeElement) ? document.activeElement.getAttribute("aria-label") : null;
    const changed = d.areas.flatMap((a) => a.permissions).filter((p) => p.set);
    count.textContent = changed.length ? `${changed.length} ${o.counted}` : "";
    const row = (p) => {
      const pick = el("select", { class: "perm-pick", "aria-label": `${p.means}, for ${o.who}` },
        el("option", { value: "" }, `${o.usual} (${p.usual ? "yes" : "no"})`),
        p.canAllow ? el("option", { value: "allow" }, "Allow") : null,
        p.canDeny ? el("option", { value: "deny" }, "Don't allow") : null);
      pick.value = p.set || "";
      pick.disabled = !p.canAllow && !p.canDeny;
      pick.addEventListener("change", () => save({ set: { [`${p.area}/${p.action}`]: pick.value } }));
      return el("div", { class: "perm" + (p.set ? " set" : "") },
        el("span", { class: "perm-can " + (p.allowed ? "yes" : "no") }, p.allowed ? "Can" : "Can't"),
        el("span", { class: "grow" }, p.means), pick);
    };
    const areas = d.areas.map((a) => {
      const can = a.permissions.filter((p) => p.allowed).length, set = a.permissions.filter((p) => p.set).length;
      return accFold(`${o.key}:perm:${a.id}`, [el("span", { class: "grow" }, a.name),
        el("span", { class: "muted small" }, (a.off ? "off for the family · " : "") + `${can} of ${a.permissions.length}` + (set ? ` · ${set} set` : ""))],
        false, "perm-area", ...a.permissions.map(row));
    });
    const links = (o.links ? o.links(changed, save) : []).filter(Boolean);
    list.replaceChildren(el("p", { class: "acc-note" }, o.note(d), ...links.flatMap((l) => [l, " "])), ...areas);
    if (focus) { const again = [...list.querySelectorAll("select")].find((x) => x.getAttribute("aria-label") === focus); if (again) again.focus({ preventScroll: true }); }
  };
  const load = async () => {
    loaded = true;
    try { draw(await api("GET", o.path)); } catch (err) { list.replaceChildren(el("p", { class: "acc-note" }, err.message)); }
  };
  fold.addEventListener("toggle", () => { if (fold.open && !loaded) load(); });
  if (fold.open) load();
  return fold;
}

// ---- presets of the family's own (admins)
let familyPresets = [];
function renderPresets() {
  const block = $("#presets-block");
  block.hidden = !isAdmin();
  if (block.hidden) return;
  $("#preset-list").replaceChildren(...familyPresets.map((p) => {
    const has = p.people.length ? `${p.people.join(", ")} ${p.people.length === 1 ? "has" : "have"} it` : "Nobody has it yet";
    const path = `/api/admin/presets/${p.id}`;
    const act = async (fn) => { try { await fn(); refresh(); } catch (err) { alert(err.message); } };
    return el("li", { class: "acc" },
      el("div", { class: "acc-head" }, el("div", { class: "grow" }, el("div", { class: "title" }, p.name), el("div", { class: "sub" }, `Made from ${p.baseName}. ${has}.`)),
        moreButton(`Options for ${p.name}`, [
          ["Rename…", () => { const name = prompt(`New name for ${p.name}:`, p.name); if (name && name !== p.name) act(() => api("PUT", path, { name })); }],
          ["Make a copy…", () => openPresetDialog(p.id)],
          "-",
          ["Delete…", () => { if (confirm(`Delete ${p.name}? ` + (p.people.length ? `${p.people.join(", ")} will go back to ${p.baseName}.` : "Nobody has it."))) act(() => api("DELETE", path)); }, "danger"],
        ])),
      permFold({ key: p.id, title: `What does ${p.name} allow?`, path, who: p.name, usual: `As in ${p.baseName}`, counted: "changed",
        note: () => p.people.length ? `Changes here reach ${p.people.join(", ")} straight away. What's set for someone alone stays.` : "Nobody has it yet, so changes here affect nobody.",
        links: (changed, save) => changed.length ? [permLink(`Put everything back to ${p.baseName}`, () => { if (confirm(`Clear every change in ${p.name}?`)) save({ set: unsetAll(changed) }); })] : [],
        onSaved: () => { for (const m of lastMembers) if (m.familyPreset === p.id) { accessData.delete(m.id); const b = $("#acc-" + m.id); if (b && !b.hidden) fillAccess(m, b); } } }));
  }));
}
const presetDialog = $("#preset-dialog");
async function openPresetDialog(from) {
  try {
    const d = await api("GET", "/api/admin/presets");
    const group = (label, ps) => ps.length ? el("optgroup", { label }, ...ps.map((p) => el("option", { value: p.id }, p.name))) : null;
    $("#preset-from").replaceChildren(...[group("Built in", d.bases), group("Your presets", d.presets)].filter(Boolean));
    $("#preset-from").value = from || "older_child";
    $("#preset-name").value = "";
    presetDialog.showModal();
  } catch (err) { alert(err.message); }
}
$("#new-preset-btn").addEventListener("click", () => openPresetDialog());
presetDialog.querySelector("[data-close]").addEventListener("click", () => presetDialog.close());
$("#preset-form").addEventListener("submit", async (e) => {
  e.preventDefault();
  try {
    const p = await api("POST", "/api/admin/presets", { name: $("#preset-name").value, from: $("#preset-from").value });
    presetDialog.close(); accOpen.set(`${p.id}:perms`, true); refresh();
  } catch (err) { alert(err.message); }
});

$("#invite-access").addEventListener("change", (e) => { $("#invite-friend-note").hidden = e.target.value !== "friend"; });

// Which folds of someone's settings are open, kept across the redraw after each change.
const accOpen = new Map();
function accFold(key, summary, defOpen, cls, ...kids) {
  const d = el("details", { class: cls }, el("summary", {}, ...[].concat(summary)), ...kids.filter(Boolean));
  d.open = accOpen.has(key) ? accOpen.get(key) : defOpen;
  d.addEventListener("toggle", () => accOpen.set(key, d.open));
  return d;
}

function drawAccess(m, body) {
  const d = accessData.get(m.id);
  const child = !!d.settings;
  const parts = [];
  if (d.summary) accessSummaries[m.id] = d.summary;
  if (child) {
    const s = d.settings;
    // Their switches start from their role's defaults (set with the role above).
    const roleName = s.preset === "younger" ? "younger child" : s.preset === "teen" ? "teen" : "older child";
    const restart = el("button", { type: "button", class: "link" }, "Start again from the defaults");
    restart.addEventListener("click", () => {
      if (confirm(`Put ${m.name}'s switches back to the ${roleName} defaults?`)) saveAccess(m, body, { preset: s.preset }, "Back to the defaults");
    });
    const use = [el("p", { class: "acc-note" }, `From the ${roleName} defaults. `, restart)];
    // An older child: the older-child defaults (they read the calendar and their own budget) or the
    // teen ones (they add to and change the calendar and keep a budget of their own).
    if (s.preset !== "younger") {
      const seg = el("div", { class: "seg", role: "radiogroup", "aria-label": `Defaults for ${m.name}` }, ...[["older", "Older child"], ["teen", "Teen"]].map(([k, t]) => {
        const r = el("input", { type: "radio", name: `preset-${m.id}`, value: k });
        r.checked = s.preset === k;
        r.addEventListener("change", () => {
          if (confirm(`Use the ${t.toLowerCase()} defaults for ${m.name}? Their switches start again from them.`)) saveAccess(m, body, { preset: k }, "Defaults changed");
          else drawAccess(m, body);
        });
        return el("label", {}, r, t);
      }));
      use.push(el("div", { class: "acc-mod" }, el("div", { class: "name" }, "Defaults", el("small", {}, "teens add to the calendar and keep a budget")), seg));
    }
    // Modules, each with its level and its own features underneath
    for (const mod of d.modules) {
      const info = moduleInfo(mod.id);
      const lvl = s.modules[mod.id];
      const seg = el("div", { class: "seg", role: "radiogroup", "aria-label": `${mod.name} for ${m.name}` }, ...d.levels.map((l) => {
        const r = el("input", { type: "radio", name: `lvl-${m.id}-${mod.id}`, value: l });
        r.checked = lvl === l;
        r.addEventListener("change", () => saveAccess(m, body, { modules: { [mod.id]: l } }));
        return el("label", {}, r, LEVEL_NAMES[l] || l);
      }));
      const note = info && !info.enabled ? "off for the whole family" : info && !info.available ? "coming soon" : "";
      const feats = d.features.filter((f) => f.module === mod.id);
      const on = feats.filter((f) => s.features[f.id]).length;
      use.push(el("div", { class: "acc-mod" },
        el("div", { class: "name" }, mod.name, note ? el("small", {}, note) : null),
        seg,
        feats.length && lvl !== "off" ? accFold(`${m.id}:feat:${mod.id}`, `${on} of ${feats.length} ${feats.length === 1 ? "extra" : "extras"} on`, false, "acc-more",
          el("div", { class: "acc-feats" }, ...feats.map((f) => {
            const box = el("input", { type: "checkbox", class: "tick" });
            box.checked = !!s.features[f.id];
            box.addEventListener("change", () => saveAccess(m, body, { features: { [f.id]: box.checked } }));
            return el("label", {}, box, f.name);
          }))) : null));
    }
    // Switches that belong to no one module (the feed beside Home).
    const general = d.features.filter((f) => !f.module);
    if (general.length) use.push(el("div", { class: "acc-mod" },
      el("div", { class: "name" }, "Home"),
      el("div", { class: "acc-feats" }, ...general.map((f) => {
        const box = el("input", { type: "checkbox", class: "tick" });
        box.checked = !!s.features[f.id];
        box.addEventListener("change", () => saveAccess(m, body, { features: { [f.id]: box.checked } }));
        return el("label", {}, box, f.name);
      }))));
    use.push(el("p", { class: "acc-note" }, "View only: look, not change. Can add: add their own, not change other people's."));
    parts.push(accFold(`${m.id}:use`, [el("span", {}, "What they can use"), el("span", { class: "acc-saved" })], true, "acc-sec", ...use));
  } else {
    parts.push(accFold(`${m.id}:use`, [el("span", {}, "What they can use"), el("span", { class: "acc-saved" })], true, "acc-sec",
      el("p", { class: "acc-note" }, "The whole app for themselves, without parents' controls or the children's chats.")));
  }
  // Look
  const opt = (key, text) => {
    const box = el("input", { type: "checkbox", class: "tick" });
    box.checked = !!d[key];
    box.addEventListener("change", () => saveAccess(m, body, { [key]: box.checked }));
    return el("label", {}, box, text);
  };
  const look = [el("div", { class: "acc-opts" },
    opt("big", "Bigger buttons and text"),
    opt("pictures", "Picture icons (a tiny map, an envelope with a pencil) instead of the usual symbols"))];
  // The voice their messages are read aloud in: an admin's choice (everyone hears it).
  const voice = voicePicker(`${m.name}'s reading voice`, m.voice || "", "No preference", async (v) => {
    await api("PATCH", `/api/admin/members/${encodeURIComponent(m.id)}`, { voice: v }); m.voice = v;
  });
  const voices = [el("h4", {}, "Their messages, read aloud"), voice];
  // Their picture, in place of their emoji or initial.
  const face = el("div", { class: "face-pick" });
  const drawFace = () => {
    const file = el("input", { type: "file", accept: "image/*", hidden: "" });
    file.addEventListener("change", async () => {
      if (!file.files[0]) return;
      const cropped = await cropPhoto(file.files[0]); file.value = "";
      if (!cropped) return;
      const form = new FormData(); form.append("photo", cropped, "photo.jpg");
      try {
        const res = await fetch(`/api/admin/members/${encodeURIComponent(m.id)}/photo`, { method: "POST", body: form, credentials: "same-origin" });
        const out = await res.json().catch(() => ({}));
        if (!res.ok) throw new Error(out.error || res.statusText);
        m.photo = out.photo || ""; drawFace(); toast("Picture saved");
      } catch (err) { alert(err.message); }
    });
    face.replaceChildren(avatarOf(m), file,
      el("button", { type: "button", class: "secondary small", onclick: () => file.click() }, m.photo ? "Change picture" : "Use a picture"),
      m.photo ? el("button", { type: "button", class: "secondary small", onclick: async () => {
        try { await api("DELETE", `/api/admin/members/${encodeURIComponent(m.id)}/photo`); m.photo = ""; drawFace(); }
        catch (err) { alert(err.message); }
      } }, "Remove") : "");
  };
  drawFace();
  look.push(el("h4", {}, "Picture"), face);
  parts.push(accFold(`${m.id}:look`, "Look", false, "acc-sec", ...look));
  // Steward's voice for them: also anything else read aloud to them that has no voice of its own.
  if (m.role !== "dependent") {
    const sv = voicePicker(`Steward's voice for ${m.name}`, m.stewardVoice || "", "Usual", async (v) => {
      await api("PATCH", `/api/admin/members/${encodeURIComponent(m.id)}`, { stewardVoice: v }); m.stewardVoice = v;
    });
    voices.push(el("h4", {}, "Steward's voice for them"), el("p", { class: "acc-note" }, "Theirs to choose in the app (Settings → You); set it here to help."), sv);
  }
  parts.push(accFold(`${m.id}:voices`, "Voices", false, "acc-sec", ...voices));
  // Home screen: drag to order, tick to show, choose a size
  const homeCount = d.home.length;
  const dev = [el("h4", {}, "Home screen"),
    el("p", { class: "acc-note" }, homeCount ? `${homeCount} ${homeCount === 1 ? "tile" : "tiles"}, laid out by you.` : d.homeSet ? "Empty (laid out by you)." : "The app's usual layout for their role."),
    el("button", { type: "button", class: "tonal", onclick: () => layoutBuilder(m, d, (home) => saveAccess(m, body, home ? { home } : { usualHome: true }, "Home screen saved")) }, "Home screen layout")];
  // Their device
  dev.push(el("h4", {}, "Their device"), el("div", { class: "row" },
    el("button", { type: "button", class: "secondary", onclick: async () => {
      try { await api("POST", `${memberBase()}/${m.id}/unlock`, { minutes: 10 }); alert(`Settings on ${m.name}'s device are open for the next 10 minutes.`); }
      catch (err) { alert(err.message); }
    } }, "Open their settings for 10 minutes")),
    el("p", { class: "acc-note" }, "On the device itself: hold the family name at the top for 5 seconds, then type the parent PIN."));
  parts.push(accFold(`${m.id}:device`, "Home screen and device", false, "acc-sec", ...dev));
  // Redrawn after every change: keep the page where it was, and the focus on the same control.
  const scroller = document.scrollingElement, y = scroller.scrollTop, main = $("main"), my = main ? main.scrollTop : 0;
  const focusName = document.activeElement && body.contains(document.activeElement) ? (document.activeElement.name || document.activeElement.getAttribute("aria-label")) : null;
  const focusVal = document.activeElement && document.activeElement.value;
  body.style.minHeight = body.offsetHeight + "px";
  body.replaceChildren(...parts, ...[child || isAdmin() ? permissionsFold(m, () => fillAccess(m, body)) : null,
    summaryBox(d.summary || accessSummaries[m.id], `${m.id}:summary`)].filter(Boolean));
  body.style.minHeight = "";
  scroller.scrollTop = y;
  if (main) main.scrollTop = my;
  if (focusName) {
    const again = [...body.querySelectorAll("input, select, button")].find((x) => (x.name || x.getAttribute("aria-label")) === focusName && (x.type !== "radio" || x.value === focusVal));
    if (again) again.focus({ preventScroll: true });
  }
}

// ---- Home screen layout builder: a child's home screen laid out on a pretend phone ----
// The same rules as the app: tiles go in order, each in the first free spot it fits; a
// tile dragged to a column stays in it. Tiles here are stand-ins (an icon and a name).
const BUTTON_TILE_IDS = new Set(["sos", "checkin", "ride", "nudges", "steward", "quickadd", "quiet", "startroutine"]);
const isButtonTile = (id) => BUTTON_TILE_IDS.has(tileKind(id)) || id.startsWith("convo.");
const tileMaxW = (id, cols) => isButtonTile(id) ? Math.min(2, cols) : cols;
const tileMaxH = (id) => isButtonTile(id) ? 1 : 5;
const clampN = (v, lo, hi) => Math.max(lo, Math.min(hi, v));
function parseHomeTile(str) {
  const [id, size0] = str.split(":");
  const size = OLD_SIZES[size0] ? size0 : (size0 || (["map", "chat", "sos"].includes(id) ? "wide" : "half"));
  const [dims, at] = size.split("@");
  const [col, row] = (at || "").split(",");
  return { id, dims, col: col === undefined || col === "" ? null : +col, row: row === undefined || row === "" ? null : +row };
}
const encodeHomeTile = (t) => `${t.id}:${t.dims}${t.col !== null ? "@" + t.col + (t.row != null ? "," + t.row : "") : ""}`;
function homeTileW(t, cols) {
  const w = t.dims === "half" ? 1 : (t.dims === "wide" || t.dims === "big") ? cols : (+t.dims.split("x")[0] || 1);
  return clampN(w, 1, tileMaxW(t.id, cols));
}
function homeTileH(t) {
  const h = t.dims === "big" ? 2 : (t.dims === "half" || t.dims === "wide") ? 1 : (+t.dims.split("x")[1] || 1);
  return clampN(h, 1, tileMaxH(t.id));
}
// A tile with its own place (free placement) goes there; the rest go in order, each in the
// first free spot it fits (a tile put in a column stays in it). The same as the app's placeTiles.
function packHomeTiles(tiles, cols) {
  const taken = [];
  const free = (r, c) => r >= taken.length || !taken[r][c];
  const fits = (r, c, w, h) => { for (let rr = r; rr < r + h; rr++) for (let cc = c; cc < c + w; cc++) if (!free(rr, cc)) return false; return true; };
  const take = (r, c, w, h) => { while (taken.length < r + h) taken.push(new Array(cols).fill(false)); for (let rr = r; rr < r + h; rr++) for (let cc = c; cc < c + w; cc++) taken[rr][cc] = true; };
  const out = new Array(tiles.length).fill(null);
  tiles.forEach((t, i) => {
    if (t.row == null) return;
    const w = homeTileW(t, cols), h = homeTileH(t), c = clampN(t.col ?? 0, 0, cols - w);
    if (fits(t.row, c, w, h)) { take(t.row, c, w, h); out[i] = { t, row: t.row, col: c, w, h }; }
  });
  tiles.forEach((t, i) => {
    if (out[i]) return;
    const w = homeTileW(t, cols), h = homeTileH(t);
    const only = t.col === null || t.row != null ? null : clampN(t.col, 0, cols - w);
    for (let r = 0; !out[i]; r++) {
      for (let c = only ?? 0; c <= (only ?? cols - w); c++) {
        if (!fits(r, c, w, h)) continue;
        take(r, c, w, h); out[i] = { t, row: r, col: c, w, h }; break;
      }
    }
  });
  return out;
}
// Free placement on a pretend phone: the same rules as the app's HomeGrid. `change` gets the tile's
// box ({x, y, w, h}) and every other box; the boxes are then written back into the tiles.
function homeGridEdit(tiles, cols, t, change) {
  const boxes = packHomeTiles(tiles, cols).map((p) => ({ t: p.t, x: p.col, y: p.row, w: p.w, h: p.h }));
  const me = boxes.find((b) => b.t === t);
  if (!me) return tiles;
  change(me, boxes);
  for (const b of boxes) { b.t.col = b.x; b.t.row = b.y; b.t.dims = `${b.w}x${b.h}`; }
  return boxes.sort((a, b) => a.y - b.y || a.x - b.x).map((b) => b.t);
}
function homeGridMove(tiles, cols, t, row, col) {
  return homeGridEdit(tiles, cols, t, (me, boxes) => {
    const from = { ...me };
    me.y = Math.max(0, row); me.x = clampN(col, 0, cols - me.w);
    if (me.x === from.x && me.y === from.y) return;
    homeFourWays(boxes, me, from, cols);
    homeMakeRoom(boxes, me, cols);
  });
}
function homeGridResize(tiles, cols, t, w, h, col) {
  return homeGridEdit(tiles, cols, t, (me, boxes) => {
    me.w = clampN(w, 1, tileMaxW(t.id, cols)); me.h = clampN(h, 1, tileMaxH(t.id)); me.x = clampN(col, 0, cols - me.w);
    const hit = boxes.filter((o) => o !== me && homeOverlap(o, me));
    if (!(hit.length === 1 && homeShrinkAside(boxes, me, hit[0], cols))) homeMakeRoom(boxes, me, cols);
  });
}
function homeHasGaps(tiles, cols) {
  const enc = (list) => packHomeTiles(list, cols).sort((a, b) => a.row - b.row || a.col - b.col).map((p) => `${p.t.id}@${p.col},${p.row}`).join();
  return enc(tiles) !== enc(homeGridCompact(tiles.map((x) => ({ ...x })), cols));
}
function homeGridCompact(tiles, cols) {
  if (!tiles.length) return tiles;
  const order = packHomeTiles(tiles, cols).sort((a, b) => a.row - b.row || a.col - b.col).map((p) => p.t);
  for (const t of order) { t.col = null; t.row = null; }
  return homeGridEdit(order, cols, order[0], () => {});
}

// The app's drawer modules (as HomeScreen.kt's TileGroups has them), for the simulator.
const APP_TILE_GROUPS = [["Map", ["map", "whoshome", "checkin", "sos"]], ["Chat", ["chat", "convo.new"]],
  ["Tasks", ["tasks.mine", "todos", "chores", "routines", "startroutine", "quickadd"]], ["Calendar", ["calendar", "today", "countdown"]],
  ["Meals", ["meals"]], ["Maintenance", ["maintenance", "homestead"]], ["Tools", ["tools", "meetings", "fuel", "progress", "weatheralerts", "screentime"]], ["Profiles", ["profiles"]]];
const appTileGroup = (kind) => (APP_TILE_GROUPS.find(([, ids]) => ids.includes(kind)) || ["Glance"])[0];
const appTileGroupRank = (g) => { const i = APP_TILE_GROUPS.findIndex(([x]) => x === g); return i < 0 ? APP_TILE_GROUPS.length : i; };

// The size a tile starts at on the phone (HomeScreen.kt's TILE_START_SIZE): modules and glances
// 2 x 2, buttons and shortcuts 2 x 1. Never wider than the grid.
const APP_TILE_2X2 = ["map", "whoshome", "chat", "tasks.mine", "todos", "tasks.todos", "chores", "tasks.chores", "routines", "tasks.routines",
  "calendar", "today", "meals", "maintenance", "homestead", "garage", "fuel", "meetings", "progress", "weatheralerts", "screentime", "display", "profiles",
  "pets", "contacts", "ledger", "outings", "weather", "note", "feed", "frame"];
const appStartDims = (id, cols) => `${Math.min(2, cols)}x${!id.startsWith("convo.") && APP_TILE_2X2.includes(tileKind(id)) && !isButtonTile(id) ? 2 : 1}`;

// What a child's home shows when nobody has laid it out (as the app does).
function defaultKidHome(d) {
  if (d.settings && d.settings.preset === "younger") return ["map:wide", "chat:wide", "sos:wide"];
  return ["map:wide", "chat:wide", "checkin:2x1", "sos:2x1", "calendar:half", "todos:half", "chores:half", "meals:half"];
}

// Rows in one page of Home on the app, as it works them out (fitUnit) for a typical screen:
// a phone has about 580dp for tiles, a tablet about 980dp; larger buttons make bigger rows.
// Turning the device keeps the tiles where they are on the glass, so landscape has the same pages.
function simPageRows(device, cols, big) {
  const h = device.startsWith("tablet") ? 980 : 580;
  const base = (big ? 176 : 148) * ({ 2: 1, 3: .88, 4: .72 }[cols] || .6);
  return Math.max(1, Math.round((h - 24 + 12) / (base + 12)));
}
// The app's HomeGrid.fitPages for the simulator's tiles: tiles that fit stay; one that would
// cross into the next page moves to the nearest free spot that doesn't, at its row or below.
function simFitPages(tiles, cols, rows) {
  if (rows < 1) return tiles;
  const crosses = (r, h) => h <= rows && Math.floor(r / rows) !== Math.floor((r + h - 1) / rows);
  const boxes = packHomeTiles(tiles, cols).map((p) => ({ t: p.t, x: p.col, y: p.row, w: p.w, h: p.h }));
  if (!boxes.some((b) => crosses(b.y, b.h))) return tiles;
  boxes.sort((a, b) => a.y - b.y || a.x - b.x);
  const placed = [];
  for (const b of boxes) if (!crosses(b.y, b.h) && !placed.some((o) => homeOverlap(o, b))) placed.push(b);
  for (const b of boxes) {
    if (placed.includes(b)) continue;
    const xs = [...Array(Math.max(1, cols - b.w + 1)).keys()].sort((a, c) => Math.abs(a - b.x) - Math.abs(c - b.x));
    for (let r = b.y; r < b.y + 500; r++) {
      if (crosses(r, b.h)) continue;
      const x = xs.find((x) => !placed.some((o) => homeOverlap(o, { ...b, x, y: r })));
      if (x !== undefined) { b.x = x; b.y = r; break; }
    }
    placed.push(b);
  }
  for (const b of boxes) { b.t.col = b.x; b.t.row = b.y; b.t.dims = `${b.w}x${b.h}`; }
  return boxes.sort((a, b) => a.y - b.y || a.x - b.x).map((b) => b.t);
}

function layoutBuilder(m, d, save) {
  const allowed = d.tiles.filter((id) => !id.startsWith("convo."));
  let tiles = (d.home.length || d.homeSet ? d.home : defaultKidHome(d)).map(parseHomeTile).filter((t) => allowed.includes(tileKind(t.id)) || t.id.startsWith("convo."));
  let cols = 3, selected = null, drag = null;
  const ROW = 64, GAP = 8;
  const dlg = el("dialog", { class: "layout-dialog" });
  const colsSel = el("select", { "aria-label": "Columns on their phone" }, ...[2, 3, 4, 5].map((n) => el("option", { value: String(n) }, `${n} across`)));
  // As the app: their chosen number, else 3 for a home laid out before 4 became the default, else 4.
  const savedCols = +(d.homeColumns || 0);
  colsSel.value = String(savedCols >= 2 && savedCols <= 5 ? savedCols : (d.home.length || d.homeSet ? 3 : 4));
  // The device to preview. In landscape the app keeps every tile where it is on the glass and
  // turns what's on it to read sideways, so the grid here stays the same and the faces turn.
  const DEVICES = { "phone": "Phone, portrait", "phone-wide": "Phone, landscape", "tablet": "Tablet, portrait", "tablet-wide": "Tablet, landscape" };
  let device = "phone";
  try { device = DEVICES[localStorage.getItem("lbDevice")] ? localStorage.getItem("lbDevice") : "phone"; } catch (_) {}
  const deviceSel = el("select", { "aria-label": "Preview on" }, ...Object.entries(DEVICES).map(([v, t]) => el("option", { value: v }, t)));
  deviceSel.value = device;
  // Pages (the app's usual) or one long board, as this person has Home set.
  const modeSel = el("select", { "aria-label": "Home layout" }, el("option", { value: "pages" }, "Pages"), el("option", { value: "scroll" }, "Free scrolling"));
  modeSel.value = d.homeMode === "scroll" ? "scroll" : "pages";
  modeSel.addEventListener("change", () => { extraPages = 0; draw(); });
  let extraPages = 0, shownPage = 0;
  const pageRows = () => modeSel.value === "pages" ? simPageRows(device, cols, !!d.big) : 0;
  const paged = (list) => { const pr = pageRows(); return pr ? simFitPages(list, cols, pr) : list; };
  const pageBar = el("div", { class: "lb-pages", role: "group", "aria-label": "Pages" });
  // Your own layouts saved on the phone (Home presets) as a start; Undo puts theirs back.
  const presetSel = el("select", { "aria-label": "Start from one of your saved layouts", hidden: "" }, el("option", { value: "" }, "Start from…"));
  const presetLabel = el("label", { class: "lb-cols", hidden: "" }, "Saved layouts ", presetSel);
  let myPresets = [];
  if (me.member) api("GET", "/api/members").then((r) => {
    myPresets = (r.settings && r.settings.homePresets) || [];
    if (!myPresets.length) return;
    presetSel.append(...myPresets.map((p, i) => el("option", { value: String(i) }, p.name)));
    presetSel.hidden = false; presetLabel.hidden = false;
  }).catch(() => {});
  presetSel.addEventListener("change", () => {
    const p = myPresets[+presetSel.value];
    presetSel.value = "";
    if (!p) return;
    const before = tiles.map(encodeHomeTile);
    tiles = paged((p.tiles || []).map(parseHomeTile).filter((t) => allowed.includes(tileKind(t.id)) || t.id.startsWith("convo.")));
    beforeCompact = { before, after: JSON.stringify(tiles.map(encodeHomeTile)) };
    selected = null; draw();
  });
  const fit = () => { cols = +colsSel.value; };
  colsSel.addEventListener("change", () => { fit(); draw(); });
  deviceSel.addEventListener("change", () => {
    device = deviceSel.value;
    try { localStorage.setItem("lbDevice", device); } catch (_) {}
    phone.className = "lb-phone lb-" + device; fit(); draw();
  });
  const drawer = el("div", { class: "lb-drawer" });
  const drawerState = { open: null, animate: false };
  const grid = el("div", { class: "lb-grid" });
  // Compact packs the tiles together; Undo (until anything else changes) puts them back.
  const compactBtn = el("button", { type: "button", class: "secondary small", title: "Pack the tiles together, closing the gaps" }, "Compact");
  const undoBtn = el("button", { type: "button", class: "link small", hidden: "" }, "Undo");
  compactBtn.addEventListener("click", () => {
    const before = tiles.map(encodeHomeTile);
    tiles = paged(homeGridCompact(cloneTiles(tiles), cols));
    beforeCompact = { before, after: JSON.stringify(tiles.map(encodeHomeTile)) };
    draw();
  });
  undoBtn.addEventListener("click", () => { if (beforeCompact) tiles = beforeCompact.before.map(parseHomeTile); beforeCompact = null; selected = null; draw(); });
  const ghost = el("div", { class: "lb-ghost" });
  const phone = el("div", { class: "lb-phone lb-" + device }, el("div", { class: "lb-bar" }, m.name), grid);
  const tileFace = (id) => { const ic = el("span", { class: "lb-icon" }); ic.innerHTML = icon(TILE_ICONS[tileKind(id)] || "home"); return [el("span", { class: "lb-face" }, ic, el("span", { class: "lb-name" }, tileName(id)))]; };

  // Where the pointer is on the grid, in cells (the tile's top-left, given where it was grabbed).
  const cellAt = (x, y, grab, w, h) => {
    const r = grid.getBoundingClientRect();
    const cw = (r.width - GAP * (cols - 1)) / cols;
    const col = clampN(Math.round((x - r.left - grab.x) / (cw + GAP)), 0, cols - w);
    const row = Math.max(0, Math.round((y - r.top - grab.y) / (ROW + GAP)));
    return { row, col, inside: x >= r.left - 40 && x <= r.right + 40 && y >= r.top - 40 && y <= r.bottom + 120 };
  };
  // Free placement, as on the phone: the tile goes exactly there and only tiles in its way move.
  const cloneTiles = (list) => list.map((x) => ({ ...x }));
  const placeAt = (t, row, col) => { tiles = paged(homeGridMove(paged(tiles), cols, t, row, col)); };
  // While dragging: where everything would go, worked out from the tiles as they are (a copy).
  const preview = () => {
    if (!drag || !drag.moved || !drag.target) return tiles;
    const copy = paged(cloneTiles(tiles));
    let t = copy.find((x) => x.id === drag.t.id);
    if (!t) { t = { ...drag.t }; copy.push(t); }
    return paged(homeGridMove(copy, cols, t, drag.target.row, drag.target.col));
  };
  let beforeCompact = null;
  function draw() {
    fit(); // Map on or off Home changes how many fit across sideways
    const pr = pageRows();
    // As on the phone, pages only change where tiles show; a move, resize or Compact keeps it.
    const src = preview(), orig = new Map(), copies = src.map((t) => { const c = { ...t }; orig.set(c, t); return c; });
    const placed = packHomeTiles(paged(copies), cols).map((p) => ({ ...p, t: orig.get(p.t) }));
    compactBtn.disabled = !homeHasGaps(tiles, cols);
    undoBtn.hidden = !(beforeCompact && beforeCompact.after === JSON.stringify(tiles.map(encodeHomeTile)));
    const used = Math.max(0, ...placed.map((p) => p.row + p.h));
    // In pages: whole pages, plus an empty one to build out (and any made with New page).
    const pagesN = pr ? Math.max(1, Math.ceil(used / pr)) + 1 + extraPages : 0;
    const rows = pr ? pagesN * pr : Math.max(4, used) + 1;
    grid.style.gridTemplateColumns = `repeat(${cols}, 1fr)`;
    grid.style.gridTemplateRows = `repeat(${rows}, ${ROW}px)`;
    const cells = [];
    for (let r = 0; r < rows; r++) for (let c = 0; c < cols; c++) cells.push(el("div", { class: "lb-cell", style: `grid-row:${r + 1};grid-column:${c + 1}` }));
    const boxes = placed.map((p) => {
      const box = el("div", { class: "lb-tile" + (p.t === selected ? " sel" : "") + (drag && drag.t.id === p.t.id && drag.moved ? " lifting" : "") + (p.w === 1 ? " narrow" : ""),
        style: `grid-row:${p.row + 1} / span ${p.h};grid-column:${p.col + 1} / span ${p.w}`, tabindex: "0", "aria-label": `${tileName(p.t.id)}, ${p.w} by ${p.h}` }, ...tileFace(p.t.id));
      box.addEventListener("pointerdown", (e) => startDrag(e, p.t, box));
      box.addEventListener("keydown", (e) => keyMove(e, p.t));
      if (p.t === selected) {
        for (const edge of ["r", "b", "c"]) {
          const h = el("span", { class: "lb-handle lb-h-" + edge, title: edge === "r" ? "Drag to make it wider or narrower" : edge === "b" ? "Drag to make it taller or shorter" : "Drag to resize" });
          h.addEventListener("pointerdown", (e) => startResize(e, p, edge));
          box.append(h);
        }
        box.append(el("button", { type: "button", class: "lb-remove", title: "Take it off", onclick: (e) => { e.stopPropagation(); tiles = tiles.filter((x) => x !== p.t); selected = null; draw(); } }, "✕"));
      }
      return box;
    });
    const lines = [];
    for (let k = 0; k < pagesN; k++) lines.push(el("div", { class: "lb-page-line" + (k ? "" : " first"), "data-page": String(k), style: `grid-row:${k * pr + 1};grid-column:1 / -1` },
      el("span", {}, `Page ${k + 1}`)));
    grid.replaceChildren(...cells, ...lines, ...boxes, ghost);
    drawPageBar(pagesN, used, pr);
    ghost.hidden = !(drag && drag.moved && drag.target);
    if (!ghost.hidden) ghost.style.cssText = `grid-row:${drag.target.row + 1} / span ${drag.h};grid-column:${drag.target.col + 1} / span ${drag.w}`;
    // The drawer: what's not on their home yet.
    const missing = allowed.filter((id) => !tiles.some((t) => t.id === id));
    // By module, in the same two layers as the phone's drawer.
    const items = missing.map((id) => {
      const li = el("div", { class: "lb-item", role: "button", tabindex: "0", title: "Drag onto the phone, or click to add it at the end" }, ...tileFace(id));
      li.addEventListener("pointerdown", (e) => startDrag(e, { id, dims: appStartDims(id, cols), col: null }, li, true));
      li.addEventListener("keydown", (e) => { if (e.key === "Enter" || e.key === " ") { e.preventDefault(); tiles = paged(tiles.concat({ id, dims: appStartDims(id, cols), col: null })); draw(); } });
      return li;
    });
    const groups = [];
    missing.forEach((id, i) => { const g = appTileGroup(tileKind(id)); let e = groups.find((x) => x.name === g); if (!e) groups.push(e = { name: g, items: [], icon: icon(TILE_ICONS[APP_TILE_GROUPS.find(([x]) => x === g)?.[1][0] || tileKind(id)] || "home") }); e.items.push(items[i]); });
    groups.sort((a, b) => appTileGroupRank(a.name) - appTileGroupRank(b.name));
    if (!missing.length) { drawerState.open = null; drawer.replaceChildren(el("p", { class: "muted lb-empty" }, "Everything is on their home.")); }
    else drawer.replaceChildren(drawerLayers(groups, drawerState, draw, "drag one onto the phone, or click it"));
  }

  // Pages: one button each (it shows that page), and New page for an empty one to build out.
  function drawPageBar(n, used, pr) {
    pageBar.hidden = !pr;
    if (!pr) return;
    shownPage = Math.min(shownPage, n - 1);
    const go = (k) => {
      shownPage = k;
      const line = grid.querySelector(`.lb-page-line[data-page="${k}"]`);
      if (line) phone.scrollTo({ top: line.offsetTop - grid.offsetTop + (k ? 0 : 0), behavior: "auto" });
      pageBar.querySelectorAll("button[data-page]").forEach((b) => b.setAttribute("aria-pressed", String(+b.dataset.page === k)));
    };
    const filled = Math.max(1, Math.ceil(used / pr));
    pageBar.replaceChildren(el("span", { class: "small muted" }, "Page"),
      ...[...Array(n).keys()].map((k) => el("button", { type: "button", class: "secondary small", "data-page": String(k), "aria-pressed": String(k === shownPage),
        title: k < filled ? `Show page ${k + 1}` : `Page ${k + 1} is empty: drag tiles onto it`, onclick: () => go(k) }, String(k + 1))),
      el("button", { type: "button", class: "link small", onclick: () => { extraPages++; draw(); go(n); } }, "New page"));
  }
  phone.addEventListener("scroll", () => {
    const lines = [...grid.querySelectorAll(".lb-page-line")];
    const at = phone.scrollTop + 40;
    let k = 0;
    lines.forEach((l, i) => { if (l.offsetTop - grid.offsetTop <= at) k = i; });
    if (k !== shownPage) { shownPage = k; pageBar.querySelectorAll("button[data-page]").forEach((b) => b.setAttribute("aria-pressed", String(+b.dataset.page === k))); }
  }, { passive: true });

  // Drag a tile (or a new one from the drawer) to a spot. A press without a drag selects it.
  function startDrag(e, t, from, isNew = false) {
    if (e.button !== 0 || e.target.closest(".lb-handle, .lb-remove")) return;
    e.preventDefault();
    const r = from.getBoundingClientRect();
    const g = grid.getBoundingClientRect();
    const cw = (g.width - GAP * (cols - 1)) / cols;
    const w = homeTileW(t, cols), h = homeTileH(t);
    drag = { t, isNew, x0: e.clientX, y0: e.clientY, moved: false, w, h, target: null,
      grab: isNew ? { x: cw / 2, y: ROW / 2 } : { x: Math.min(e.clientX - r.left, cw / 2), y: Math.min(e.clientY - r.top, ROW / 2) } };
    const float = el("div", { class: "lb-float" }, ...tileFace(t.id));
    const move = (ev) => {
      if (!drag.moved && Math.hypot(ev.clientX - drag.x0, ev.clientY - drag.y0) < 5) return;
      if (!drag.moved) { drag.moved = true; dlg.append(float); } // inside the dialog, so it's drawn above it
      float.style.left = ev.clientX - drag.grab.x + "px";
      float.style.top = ev.clientY - drag.grab.y + "px";
      float.style.width = (cw * w + GAP * (w - 1)) + "px";
      float.style.height = (ROW * h + GAP * (h - 1)) + "px";
      const at = cellAt(ev.clientX, ev.clientY, drag.grab, w, h);
      const before = drag.target;
      drag.target = at.inside ? at : null;
      if (!before || !drag.target || before.row !== drag.target.row || before.col !== drag.target.col) draw();
    };
    const up = () => {
      window.removeEventListener("pointermove", move);
      window.removeEventListener("pointerup", up);
      float.remove();
      const d0 = drag;
      drag = null;
      if (!d0.moved) {
        if (d0.isNew) tiles.push(t); // a click on the drawer adds it at the end
        else selected = selected === t ? null : t;
      } else if (d0.target) {
        if (d0.isNew) tiles.push(t);
        placeAt(t, d0.target.row, d0.target.col);
        selected = t;
      }
      draw();
    };
    window.addEventListener("pointermove", move);
    window.addEventListener("pointerup", up);
  }

  // Drag an edge or the corner of the selected tile: a cell at a time, the tiles in its way move
  // (worked out from where they were when the stretch began, so shrinking again brings them back).
  function startResize(e, p, edge) {
    e.preventDefault(); e.stopPropagation();
    const g = grid.getBoundingClientRect();
    const cw = (g.width - GAP * (cols - 1)) / cols;
    const left = g.left + p.col * (cw + GAP), top = g.top + p.row * (ROW + GAP);
    const base = paged(cloneTiles(tiles));
    const id = p.t.id;
    let seen = `${p.w}x${p.h}`;
    const move = (ev) => {
      let w = p.w, h = p.h;
      if (edge !== "b") w = clampN(Math.round((ev.clientX - left + GAP) / (cw + GAP)), 1, Math.min(tileMaxW(id, cols), cols - p.col));
      if (edge !== "r") h = clampN(Math.round((ev.clientY - top + GAP) / (ROW + GAP)), 1, tileMaxH(id));
      if (`${w}x${h}` === seen) return;
      seen = `${w}x${h}`;
      const copy = cloneTiles(base);
      tiles = paged(homeGridResize(copy, cols, copy.find((x) => x.id === id), w, h, p.col));
      selected = tiles.find((x) => x.id === id);
      draw();
    };
    const up = () => { window.removeEventListener("pointermove", move); window.removeEventListener("pointerup", up); };
    window.addEventListener("pointermove", move);
    window.addEventListener("pointerup", up);
  }

  // Keys, for the selected tile: arrows move it, shift + arrows resize, Delete takes it off.
  function keyMove(e, t) {
    tiles = paged(tiles); // edits start from where the tiles show
    const p = packHomeTiles(tiles, cols).find((x) => x.t === t);
    if (!p) return;
    const k = e.key;
    if (k === "Enter" || k === " ") { e.preventDefault(); selected = selected === t ? null : t; draw(); return; }
    if (k === "Delete" || k === "Backspace") { e.preventDefault(); tiles = tiles.filter((x) => x !== t); selected = null; draw(); return; }
    const dx = k === "ArrowRight" ? 1 : k === "ArrowLeft" ? -1 : 0, dy = k === "ArrowDown" ? 1 : k === "ArrowUp" ? -1 : 0;
    if (!dx && !dy) return;
    e.preventDefault();
    if (e.shiftKey) tiles = paged(homeGridResize(tiles, cols, t, p.w + dx, p.h + dy, Math.min(p.col, cols - clampN(p.w + dx, 1, cols))));
    else placeAt(t, Math.max(0, p.row + dy), clampN(p.col + dx, 0, cols - p.w));
    selected = t;
    draw();
    grid.querySelector(".lb-tile.sel")?.focus();
  }

  const done = el("button", { type: "button" }, "Save");
  done.addEventListener("click", () => { save(tiles.map(encodeHomeTile)); dlg.close(); });
  dlg.append(
    el("div", { class: "lb-head" }, el("h2", {}, `${m.name}'s home screen`),
      el("p", { class: "muted small" }, "Drag tiles from the list onto the phone: each stays where you put it, and only tiles in its way move. Click a tile to choose it, then drag its edges to resize it or ✕ to take it off. Arrow keys move it; Shift and the arrows resize it. Compact closes the gaps. In Pages, no tile crosses from one page to the next; the dashed lines show where each page starts.")),
    el("div", { class: "lb-body" },
      el("div", { class: "lb-side" }, el("h3", {}, "Tiles"), drawer),
      el("div", { class: "lb-main" }, phone, el("div", { class: "lb-opts" }, el("label", { class: "lb-cols" }, "Preview on ", deviceSel),
        el("label", { class: "lb-cols" }, "Tiles across ", colsSel), el("label", { class: "lb-cols" }, "Layout ", modeSel), presetLabel, compactBtn, undoBtn), pageBar)),
    el("div", { class: "lb-foot" },
      el("button", { type: "button", class: "link", onclick: () => { if (confirm(`Go back to the app's usual layout for ${m.name}?`)) { save(null); dlg.close(); } } }, "Use the usual layout"),
      el("button", { type: "button", class: "secondary", onclick: () => dlg.close() }, "Cancel"), done));
  dlg.addEventListener("close", () => dlg.remove());
  dlg.addEventListener("click", (e) => { if (!e.target.closest(".lb-tile, .lb-drawer li") && grid.contains(e.target) && selected) { selected = null; draw(); } });
  document.body.append(dlg);
  draw();
  dlg.showModal();
}

$("#family-dependent").addEventListener("click", async () => {
  const name = prompt("Their name (e.g. a baby):");
  if (!name) return;
  try { await api("POST", "/api/admin/dependents", { name }); refresh(); }
  catch (err) { alert(err.message); }
});
$("#logout-btn3").addEventListener("click", logOut);
// Settings → Look → Colors: the current theme; open it to see them all, each with its story.
function themeSwatch(id) {
  const [bg, a, b] = (THEME_INFO[id] || THEME_INFO.dracula).c;
  return el("span", { class: "theme-swatch", style: `background:${bg}` }, el("i", { style: `background:${a}` }), el("i", { style: `background:${b}` }));
}
// Hobbit Door's secret: the seven mealtimes become the hobbits' seven meals. Only offered
// (and only shown) while Hobbit Door is the colors; the plan keeps the usual names.
const HOBBIT_MEALS = { "Morning snack": "Breakfast", "Breakfast": "Second breakfast", "Brunch": "Elevenses", "Lunch": "Luncheon",
  "Afternoon snack": "Afternoon tea", "Dinner": "Dinner", "Midnight snack": "Supper" };
let hobbitMeals = false;
try { hobbitMeals = localStorage.getItem("hobbitMeals") === "1"; } catch (_) {}
const mealName = (slot) => themeId === "forest" && hobbitMeals ? HOBBIT_MEALS[slot] || slot : slot;
function drawHobbitSwitch() {
  const box = $("#hobbit-meals");
  if (!box) return;
  if (themeId !== "forest") { box.replaceChildren(); return; }
  const sw = el("input", { type: "checkbox", class: "switch", role: "switch", ...(hobbitMeals ? { checked: "" } : {}) });
  sw.addEventListener("change", () => { hobbitMeals = sw.checked; try { localStorage.setItem("hobbitMeals", hobbitMeals ? "1" : "0"); } catch (_) {} mealsDrawnReset(); });
  box.replaceChildren(el("label", { class: "switch-label hobbit-switch" }, sw, "Hobbit mealtimes"),
    el("p", { class: "muted small" }, "Second breakfast, elevenses, afternoon tea and supper, in place of the usual meal names."));
}
const mealsDrawnReset = () => { const box = document.querySelector('[data-module="meals"]'); if (box && typeof renderMeals === "function") renderMeals(box, true); };
let themeOpen = false;
function drawThemePicker() {
  const cur = THEMES.find(([id]) => id === themeId) || THEMES[0];
  const head = el("button", { type: "button", class: "theme-current", "aria-expanded": String(themeOpen), onclick: () => { themeOpen = !themeOpen; drawThemePicker(); } },
    themeSwatch(cur[0]),
    el("span", { class: "grow" }, el("span", { class: "title" }, cur[1]), el("span", { class: "sub" }, themeOpen ? "Pick one: the whole console changes at once." : THEME_INFO[cur[0]].d)));
  head.insertAdjacentHTML("beforeend", caret);
  const list = themeOpen ? el("ul", { class: "theme-list", role: "listbox" }, ...THEMES.map(([id, name]) => el("li", {},
    el("button", { type: "button", role: "option", "aria-selected": String(id === themeId), onclick: () => {
      themeId = id; try { localStorage.setItem("theme", themeId); } catch (_) {}
      themeOpen = false; applyAppearance(); drawThemePicker(); drawHobbitSwitch();
    } }, themeSwatch(id), el("span", { class: "grow" }, el("span", { class: "title" }, name), el("span", { class: "sub" }, THEME_INFO[id].d)))))) : null;
  $("#theme-picker").replaceChildren(head, ...(list ? [list] : []));
}
drawThemePicker();
drawHobbitSwitch();
$("#mode-select").value = themeMode;
$("#mode-select").addEventListener("change", (e) => { themeMode = e.target.value; try { localStorage.setItem("themeMode", themeMode); } catch (_) {} applyAppearance(); });

function renderDevices() {
  const list = $("#device-list");
  const kindName = (k) => ({ tablet: "Tablet", display: "Family display", tv: "TV" }[k] || "Phone");
  // A family display is a thing, not a person: "Living room TV", not "Living room TV's phone".
  const deviceTitle = (m, d) => m.access === "display" ? m.name : `${m.name}'s ${kindName(d.kind)}`;
  const rows = [];
  for (const m of lastMembers) {
    const devs = m.devices || [];
    if (!devs.length) {
      if (m.role !== "dependent") rows.push(el("li", {}, avatarOf(m), el("div", { class: "grow" }, el("div", { class: "title" }, m.name), el("div", { class: "sub" }, "Not signed in anywhere"))));
      continue;
    }
    devs.forEach((d, i) => {
      const out = el("button", { type: "button", class: "secondary" }, "Sign out");
      out.addEventListener("click", async () => {
        if (!confirm(m.access === "display" ? `Sign out ${m.name}? Pair it again with a new display code.` : `Sign out ${m.name}'s ${kindName(d.kind).toLowerCase()}? They can sign in again with their password (or a new member code).`)) return;
        try { await api("DELETE", `/api/admin/members/${m.id}/devices/${d.id}`); await refresh(); } catch (err) { alert(err.message); }
      });
      rows.push(el("li", {}, i === 0 ? avatarOf(m) : el("div", { class: "avatar-space" }),
        el("div", { class: "grow" },
          el("div", { class: "title" }, deviceTitle(m, d)),
          el("div", { class: "sub" }, [m.access === "display" ? ({ tv: "Android TV", tablet: "Kids' tablet" }[d.kind] || "Family display") : null, d.app ? "app " + d.app : null, d.lastSeen ? "last seen " + ago(d.lastSeen) : "not seen yet", "signed in " + new Date(d.created).toLocaleDateString()].filter(Boolean).join(" · ")),
          i === 0 && (m.app || m.lastContact) ? health(m, false) : null),
        out));
    });
  }
  list.replaceChildren(...rows);
  if (!rows.length) list.append(el("li", { class: "muted" }, "No devices yet."));
}

// Settings: Look (everyone), Modules, Server and backup, AI Integration, Reports and logs (admins).
let settingsTab = "look";
document.querySelectorAll("#settings-tabs [data-sub]").forEach((b) => b.addEventListener("click", () => {
  settingsTab = b.dataset.sub;
  if (settingsTab === "agents") { $("#agents-panel").replaceChildren(); $("#own-keys").replaceChildren(); } // fresh each time it's opened
  renderSettings();
}));

// The settings that belong to a module but not to one person, each in a shade under the module's switch.
// Each saves as soon as it's changed (they don't wait for the Save button).
// Outside calendars (school, sports, holidays) and phone sync, in the Calendar shade.
function calendarSyncHelp() {
  return el("div", {}, el("h3", {}, "On your phone"),
    el("p", { class: "muted small" }, "The family calendar syncs both ways with phones and computers (CalDAV). Sign in with your FamLogic username and password."),
    el("ul", { class: "plain small" },
      el("li", {}, el("strong", {}, "Android: "), "install DAVx5 (F-Droid or Play Store), add an account with URL ", el("code", {}, location.origin + "/dav/"), ", then switch on the calendar."),
      el("li", {}, el("strong", {}, "iPhone or Mac: "), "Settings → Calendar → Accounts → Add Account → Other → CalDAV, server ", el("code", {}, location.host), "."),
      el("li", {}, el("strong", {}, "Thunderbird: "), "New Calendar → On the network, location ", el("code", {}, location.origin + "/dav/"), ".")));
}
const calendarShadeLinks = () => {
  const box = el("div", { class: "cal-feeds live-shade" });
  let drawn = "";
  // quiet: the periodic refresh. It redraws only if the calendars changed, and never while
  // someone is adding one (it would wipe what they've typed).
  const draw = async (quiet = false) => {
    let feeds = { feeds: [], canManage: false };
    try { feeds = await api("GET", "/api/calendar/feeds"); } catch (err) { if (!quiet) box.replaceChildren(el("p", { class: "muted small" }, err.message)); return; }
    const sig = JSON.stringify(feeds);
    if (!Redraw.section({ drawn, now: sig, quiet, focused: box.contains(document.activeElement), typed: [...box.querySelectorAll("input:not([type=color])")].some((i) => i.value) })) return;
    drawn = sig;
    const act = async (method, path, body) => { try { await api(method, path, body); calDrawn = ""; draw(); } catch (err) { alert(err.message); } };
    const rows = feeds.feeds.map((f) => {
      const rm = el("button", { type: "button", class: "link danger", onclick: () => confirm(`Stop showing "${f.name}"?`) && act("DELETE", `/api/calendar/feeds/${f.id}`) }, "Remove");
      const again = el("button", { type: "button", class: "link", onclick: () => act("POST", `/api/calendar/feeds/${f.id}/refresh`) }, "Refresh");
      return el("li", {}, el("span", { class: "cal-dot", style: `background:${f.color}` }),
        el("div", { class: "grow" }, el("div", { class: "title" }, f.name),
          el("div", { class: "sub" }, f.error ? "Problem: " + f.error : `${f.events} ${f.events === 1 ? "event" : "events"} · updated ${f.fetched ? ago(f.fetched) : "never"}`)),
        feeds.canManage ? again : null, feeds.canManage ? rm : null);
    });
    const name = el("input", { placeholder: "e.g. School, Holidays", maxlength: "40" });
    const url = el("input", { placeholder: "https://… or webcal://… (.ics)" });
    const color = el("input", { type: "color", value: "#3a7bd5", "aria-label": "Color" });
    const form = el("form", { class: "upkeep-add" },
      el("div", { class: "row" }, el("label", { class: "grow" }, "Name", name), el("label", {}, "Color", color)),
      el("label", {}, "Link", url), el("div", { class: "row" }, el("button", { type: "submit", class: "tonal" }, "Add calendar")));
    form.addEventListener("submit", (ev) => { ev.preventDefault(); if (name.value.trim() && url.value.trim()) act("POST", "/api/calendar/feeds", { name: name.value.trim(), url: url.value.trim(), color: color.value }); });
    box.replaceChildren(el("h3", {}, "Outside calendars"),
      el("p", { class: "muted small" }, "Calendars from a link, like school terms, sports fixtures or holidays. Everyone sees them; they update every few hours and show on phones too."),
      rows.length ? el("ul", { class: "list" }, ...rows) : el("p", { class: "muted small" }, "None yet."),
      feeds.canManage ? form : null, calendarSyncHelp());
  };
  box._update = () => draw(true);
  draw();
  return [box];
};
const MODULE_SHADES = {
  display: () => displayShade(),
  thereabouts: () => {
    const style = el("select", { "aria-label": "Map style" });
    for (const o of $("#map-style").options) style.append(el("option", { value: o.value, selected: o.selected ? "" : null }, o.textContent));
    style.addEventListener("change", () => { $("#map-style").value = style.value; $("#map-style").dispatchEvent(new Event("change")); });
    const dim = el("input", { type: "checkbox", class: "switch", role: "switch" });
    dim.checked = dimMap;
    dim.addEventListener("change", () => { $("#dim-map").checked = dim.checked; $("#dim-map").dispatchEvent(new Event("change")); });
    return [el("label", {}, "Map style (this browser)", style), el("label", { class: "switch-label" }, dim, "Soften the map in dark mode (this browser)")];
  },
  calendar: () => {
    const wk = el("select", { "aria-label": "Week starts on" }, el("option", { value: "" }, "Follow each device's region"), el("option", { value: "mon" }, "Monday"), el("option", { value: "sun" }, "Sunday"));
    api("GET", "/api/events?from=" + Date.now() + "&to=" + (Date.now() + 1000)).then((d) => { wk.value = d.weekStart || ""; }).catch(() => {});
    wk.addEventListener("change", async () => { try { await api("PUT", "/api/calendar/week-start", { weekStart: wk.value }); setWeekStart(wk.value); toast("Saved"); } catch (err) { alert(err.message); } });
    return [el("label", {}, "Weeks start on", wk), ...calendarShadeLinks()];
  },
  garage: () => {
    const sel = el("select", { "aria-label": "Units" }, el("option", { value: "" }, "Follow the region"), el("option", { value: "mi" }, "Miles and gallons (mpg)"), el("option", { value: "km" }, "Km and liters (L/100 km)"));
    api("GET", "/api/vehicles?units=" + localUnits()).then((d) => { sel.value = d.unitsChosen ? d.units : ""; }).catch(() => {});
    sel.addEventListener("change", async () => { try { await api("PUT", "/api/vehicles/units", { units: sel.value }); toast("Saved"); } catch (err) { alert(err.message); } });
    return [el("label", {}, "Fuel and distance units", sel)];
  },
};
const openShades = new Set();
let modulesOpenShade = ""; // a module's shade to open when Settings → Modules is next shown
function moduleRows(target, checked) {
  if (modulesOpenShade && target.id === "module-list") { openShades.add(modulesOpenShade); }
  const scrollTo = target.id === "module-list" ? modulesOpenShade : "";
  modulesOpenShade = "";
  if (scrollTo) setTimeout(() => target.querySelector(`[data-module="${scrollTo}"]`)?.closest("li")?.scrollIntoView({ block: "start", behavior: "smooth" }), 50);
  // To-Do, Chores and Routines are parts of Tasks: they switch with it.
  target.replaceChildren(...modules.filter((m) => !m.partOf).map((m) => {
    const box = el("input", { type: "checkbox", class: "switch", role: "switch", "data-module": m.id });
    box.checked = checked(m);
    const make = MODULE_SHADES[m.id];
    const shade = make && target.id === "module-list" ? el("div", { class: "module-shade", hidden: openShades.has(m.id) ? null : "" }, ...make()) : null;
    const chevron = shade ? el("button", { type: "button", class: "shade-btn", "aria-expanded": String(openShades.has(m.id)), title: "Settings for this module", onclick: (ev) => {
      const open = shade.hidden; shade.hidden = !open; chevron.setAttribute("aria-expanded", String(open));
      open ? openShades.add(m.id) : openShades.delete(m.id);
    } }, "Settings ▾") : null;
    return el("li", { class: shade ? "has-shade" : "" }, el("label", {},
      box,
      el("div", { class: "grow" },
        el("div", { class: "title" }, m.name, m.available ? null : el("span", { class: "badge" }, "coming soon"), m.group ? el("span", { class: "badge" }, m.group === "tools" ? "a tool" : "in Maintenance") : null),
        el("div", { class: "sub" }, m.description))), chevron, shade);
  }));
}
// A few questions about the family's life, each suggesting modules (first-run setup,
// and Settings → Modules → Help me choose). The family still decides.
const MODULE_QUESTIONS = [
  ["See where everyone is, and SOS?", ["thereabouts"]],
  ["Family chat?", ["chat"]],
  ["A shared calendar (appointments, activities, co-op or school)?", ["calendar"]],
  ["To-dos, shopping lists, chores (maybe with points for the children) or daily routines?", ["tasks"]],
  ["Plan meals and keep recipes?", ["meals"]],
  ["An AI helper you can just tell things to?", ["agents"]],
  ["Your own AI agent (Hermes, OpenClaw, Claude Desktop) or scripts working with the family's things?", ["api"]],
  ["Pets?", ["profiles"]],
  ["A car, or a few?", ["garage"]],
  ["A home to look after, owned or rented (filters, trash day)?", ["homestead"]],
  ["Help with bills, the budget or grocery spending?", ["ledger"]],
  ["Walks, runs, steps or health tracking?", ["outings"]],
  ["Allergies, medicines and emergency contacts in one place?", ["profiles"]],
  ["A shared address book?", ["profiles"]],
];
function moduleQuestions(target, isOn) {
  target.replaceChildren(...MODULE_QUESTIONS.map(([q, ids]) => {
    const box = el("input", { type: "checkbox", class: "switch", role: "switch", "data-ids": ids.join(",") });
    box.checked = ids.some((id) => isOn(id));
    return el("li", {}, el("label", { class: "switch-label" }, box, q));
  }));
}
// The modules the answers suggest: {id: true/false} for every module a question covers.
const suggestedModules = (target) => Object.fromEntries([...target.querySelectorAll("input[data-ids]")].flatMap((b) => b.dataset.ids.split(",").map((id) => [id, b.checked])));
let modulesDrawnSig = ""; // the modules as last drawn in Settings → Modules
let modulesDirty = false; // ticked by hand (or by suggestions) and not saved yet: the refresh leaves the list alone

const chosenModules = (target) => Object.fromEntries([...target.querySelectorAll("input[data-module]")].map((b) => [b.dataset.module, b.checked]));

function renderSettings() {
  // Grown-ups who aren't admins have Look, and AI Integration for their own agent (when AI & API access is on).
  const ownAgent = !!me.member && moduleOn("api");
  const agentsTab = $("#agents-tab"); if (agentsTab) agentsTab.hidden = !isAdmin() && !ownAgent;
  if (!isAdmin() && settingsTab !== "look" && !(settingsTab === "agents" && ownAgent)) settingsTab = "look";
  if (settingsTab === "look") drawNavOrder();
  // Drawn once per visit, like the rest of the AI page (a refresh would wipe a key being shown).
  if (settingsTab === "agents" && !$("#own-keys").childElementCount) drawOwnKeys();
  document.querySelectorAll("#settings-tabs [data-sub]").forEach((b) => b.setAttribute("aria-selected", String(b.dataset.sub === settingsTab)));
  document.querySelectorAll("[data-sub-panel]").forEach((p) => { p.hidden = p.dataset.subPanel !== settingsTab; });
  // The module list is drawn again only when the modules themselves changed: redrawing it on
  // every refresh rebuilt any open shade (the Calendar one jumped every 10 seconds).
  if (settingsTab === "modules") {
    const sig = JSON.stringify(modules);
    const busy = modulesDirty || $("#module-list").contains(document.activeElement);
    if (Redraw.list({ drawn: modulesDrawnSig, now: sig, busy, opening: !!modulesOpenShade, empty: !$("#module-list").childElementCount })) {
      moduleRows($("#module-list"), (m) => m.enabled);
      modulesDrawnSig = sig;
    } else if (!modulesDirty) {
      // Open shades update in place, and only if what they show changed.
      document.querySelectorAll("#module-list .module-shade:not([hidden]) .live-shade").forEach((b) => b._update && b._update());
    }
  }
  // Drawn once per visit (not by the 10-second refresh, which would wipe a key that's being shown).
  if (settingsTab === "agents" && isAdmin() && !$("#agents-panel").childElementCount) renderKeys();
  if (settingsTab === "server") {
    const facts = [["Family", $("#family-name").textContent], ["Server", $("#server-version").textContent.replace(/^server /, "")],
      ["Modules on", modules.filter((m) => m.enabled && !m.partOf).map((m) => m.name + (m.available ? "" : " (soon)")).join(", ") || "none"],
      ["Address search", serverFeatures.includes("geocode") ? "on" : "off"], ["Quiet-phone alerts", serverFeatures.includes("silence") ? "on" : "off"]];
    $("#server-facts").replaceChildren(...facts.flatMap(([k, v]) => [el("dt", {}, k), el("dd", {}, v)]));
    renderVault();
    renderFamilyTime();
  }
  if (settingsTab === "reports") renderReportInbox();
}

// Settings → Reports and logs: what the family sent (newest first, handled ones folded
// away below), and the server's log as one Markdown file.
let reportsDrawn = "", reportsShowDone = false;
async function renderReportInbox(force = false) {
  const box = $("#report-inbox");
  let list = [];
  try { list = (await api("GET", "/api/admin/reports")).reports || []; } catch (err) { box.replaceChildren(el("p", { class: "muted" }, err.message)); return; }
  const sig = JSON.stringify([list, reportsShowDone]);
  if (!force && sig === reportsDrawn) return;
  reportsDrawn = sig;
  const open = list.filter((r) => !r.done), done = list.filter((r) => r.done);
  const card = (r) => {
    const when = new Date(r.time);
    const meta = [r.from, when.toLocaleDateString([], { month: "short", day: "numeric" }) + " " + when.toLocaleTimeString([], clockOpts()),
      r.app ? "app " + r.app : (r.device ? "" : "console"), r.device, r.server ? "server " + r.server : ""].filter(Boolean).join(" · ");
    const act = async (method, body) => { try { await api(method, "/api/admin/reports/" + encodeURIComponent(r.id), body); renderReportInbox(true); } catch (err) { alert(err.message); } };
    return el("li", { class: "report-card" + (r.done ? " done" : "") },
      el("div", { class: "report-head" }, el("span", { class: "chip " + (r.kind === "feature" ? "idea" : "bug") }, r.kind === "feature" ? "Idea" : "Problem"),
        el("span", { class: "muted small grow" }, meta)),
      el("p", { class: "report-text" }, r.text),
      el("div", { class: "row" },
        el("button", { type: "button", class: "secondary small", onclick: () => act("POST", { done: !r.done }) }, r.done ? "Back to new" : "Done"),
        el("button", { type: "button", class: "secondary small", onclick: () => { navigator.clipboard.writeText(`${r.kind === "feature" ? "Idea" : "Problem"} (${meta}):\n${r.text}`); toast("Copied"); } }, "Copy"),
        (() => { const rm = el("button", { type: "button", class: "icon-btn cal-trash", title: "Delete", "aria-label": "Delete", onclick: () => confirm("Delete this report?") && act("DELETE") }); rm.innerHTML = icon("trash"); return rm; })()));
  };
  const parts = [open.length ? el("ul", { class: "list report-list" }, ...open.map(card)) : el("p", { class: "muted" }, "Nothing new. Reports sent from the app or the console show up here.")];
  if (done.length) {
    parts.push(el("button", { type: "button", class: "link", onclick: () => { reportsShowDone = !reportsShowDone; renderReportInbox(true); } }, reportsShowDone ? "Hide handled" : `Show handled (${done.length})`));
    if (reportsShowDone) parts.push(el("ul", { class: "list report-list" }, ...done.map(card)));
  }
  box.replaceChildren(...parts);
  drawLogsPeek();
}

let logsPeeked = 0;
async function drawLogsPeek(force = false) {
  if (!force && Date.now() - logsPeeked < 30000) return;
  logsPeeked = Date.now();
  try {
    const r = await fetch("/api/admin/logs.md?days=1", { credentials: "same-origin" });
    const text = await r.text();
    const lines = text.split("\n").filter((l) => l.startsWith("- ") && /^- \d\d:\d\d:\d\d /.test(l));
    $("#logs-peek").textContent = lines.length ? "Latest lines:\n" + lines.slice(-12).join("\n") : "Nothing logged today yet.";
  } catch (_) {}
}
$("#logs-copy").addEventListener("click", async () => {
  const msg = $("#logs-msg");
  try {
    const text = await (await fetch("/api/admin/logs.md", { credentials: "same-origin" })).text();
    await navigator.clipboard.writeText(text);
    msg.textContent = `Copied (${Math.round(text.length / 1024)} KB)`;
  } catch (err) { msg.textContent = "Couldn't copy: use Download instead"; }
});

// The family's time zone (events are kept as local times) and 12 or 24 hour clock.
const browserZone = () => { try { return Intl.DateTimeFormat().resolvedOptions().timeZone || ""; } catch { return ""; } };
async function renderFamilyTime() {
  const box = $("#family-time");
  if (box.contains(document.activeElement)) return;
  let t;
  try { t = await api("GET", "/api/family/time"); } catch { return; }
  const zone = el("select", { "aria-label": "Time zone" });
  let zones = [];
  try { zones = Intl.supportedValuesOf("timeZone"); } catch {}
  if (!zones.includes(t.timeZone)) zones.unshift(t.timeZone);
  for (const z of zones) zone.append(el("option", { value: z, selected: z === t.timeZone ? "" : null }, z.replace(/_/g, " ")));
  zone.disabled = t.fromEnv;
  zone.addEventListener("change", async () => { try { await api("PUT", "/api/family/time", { timeZone: zone.value }); toast("Saved"); } catch (err) { alert(err.message); } });
  const clock = el("select", { "aria-label": "Clock" }, el("option", { value: "" }, "Follow each device's region"), el("option", { value: "12" }, "12 hour (3:30 PM)"), el("option", { value: "24" }, "24 hour (15:30)"));
  clock.value = t.clock || "";
  clock.addEventListener("change", async () => { try { await api("PUT", "/api/family/time", { clock: clock.value }); familyClock = clock.value; toast("Saved"); } catch (err) { alert(err.message); } });
  // When the family's day ends: midnight, or a little after for late evenings.
  const dayEnds = el("select", { "aria-label": "The day ends at" }, el("option", { value: "" }, "Midnight"),
    ...["01:00", "02:00", "03:00", "04:00", "05:00", "06:00"].map((v) => el("option", { value: v }, new Date(2000, 0, 1, +v.slice(0, 2)).toLocaleTimeString([], clockOpts()))));
  dayEnds.value = t.dayEnds || "";
  dayEnds.addEventListener("change", async () => { try { await api("PUT", "/api/family/time", { dayEnds: dayEnds.value }); toast("Saved"); } catch (err) { alert(err.message); } });
  box.replaceChildren(el("label", {}, "Time zone", zone),
    el("p", { class: "muted small" }, t.fromEnv ? "Set by TZ in the container's settings; change it there." : "Event times are read in this zone." + (browserZone() && browserZone() !== t.timeZone ? ` This browser is in ${browserZone().replace(/_/g, " ")}.` : "")),
    el("label", {}, "Clock", clock),
    el("label", {}, "The family's day ends at", dayEnds),
    el("p", { class: "muted small" }, "Until then it still counts as the day before: a chore done at 1am is that day's, an evening routine can run past midnight, and all-day routines last until then."));
}

// A server with no zone of its own (Docker on UTC, no TZ) takes the first grown-up's browser zone.
async function adoptBrowserZone() {
  try {
    const t = await api("GET", "/api/family/time");
    familyClock = t.clock || "";
    const z = browserZone();
    if (!t.fromEnv && !t.saved && z && z !== t.timeZone) {
      await api("PUT", "/api/family/time", { timeZone: z });
      toast("Time zone set to " + z.replace(/_/g, " "));
    }
  } catch {}
}

// Where the family's Markdown notes are, and whether FamLogic can write there.
async function renderVault() {
  let v;
  try { v = await api("GET", "/api/admin/vault"); } catch { return; }
  const ok = v.writable;
  const facts = [["Folder (in the container)", v.path || "not set up"],
    ["Status", ok ? `working, ${v.notes} notes` : "can't write there"],
    ["Files belong to user", v.user]];
  if (v.error) facts.push(["Problem", v.error]);
  $("#vault-facts").replaceChildren(...facts.flatMap(([k, val]) => [el("dt", {}, k), el("dd", {}, val)]));
  $("#vault-help").replaceChildren(
    "Checklists, chores, meals and people as Markdown files, for Obsidian, Syncthing and AI agents. To keep them on the host, mount a folder into the container (and set ",
    el("code", {}, "PUID"), "/", el("code", {}, "PGID"), " to your user), then choose where it is here. How the notes are written: ",
    el("a", { href: "/api/v1/vault/guide", target: "_blank" }, "the formatting guide"), ".");
  // Choose another folder inside the container. Nothing is deleted: an existing vault there is used as it is
  // (a mounted or restored one), and an empty one can be filled with a copy of the notes now.
  const box = $("#vault-move");
  if (v.fromEnv) { box.replaceChildren(el("p", { class: "muted small" }, "The folder is set by VAULT_DIR in the container's settings; change it there.")); return; }
  const path = el("input", { value: v.path || "", placeholder: v.default, "aria-label": "Notes folder" });
  const copy = el("input", { type: "checkbox", class: "switch", role: "switch", checked: "" });
  const go = el("button", { type: "submit" }, "Use this folder");
  const form = el("form", { class: "upkeep-add" }, el("label", {}, "Notes folder (inside the container)", path),
    el("label", { class: "switch-label" }, copy, "If the folder is empty, copy the notes there"),
    el("p", { class: "muted small" }, `Leave it empty to go back to ${v.default}. Nothing is deleted, and the server restarts (about ten seconds).`), el("div", { class: "row" }, go));
  form.addEventListener("submit", async (ev) => {
    ev.preventDefault();
    if (!confirm("Use this folder for the notes? The server will restart.")) return;
    go.disabled = true;
    try {
      const r = await api("PUT", "/api/admin/vault", { path: path.value.trim(), copy: copy.checked });
      toast(r.copied ? "Notes copied. Restarting…" : "Restarting…");
      setTimeout(() => location.reload(), 8000);
    } catch (err) { alert(err.message); go.disabled = false; }
  });
  box.replaceChildren(form);
}

$("#module-list").addEventListener("change", () => { modulesDirty = true; });
$("#modules-help").addEventListener("click", () => {
  const box = $("#modules-quiz");
  box.hidden = !box.hidden;
  if (!box.hidden) moduleQuestions($("#modules-quiz-list"), (id) => (moduleInfo(id) || {}).enabled);
});
$("#modules-suggest").addEventListener("click", () => {
  const want = suggestedModules($("#modules-quiz-list"));
  $("#module-list").querySelectorAll("input[data-module]").forEach((b) => { if (b.dataset.module in want) b.checked = want[b.dataset.module]; });
  modulesDirty = true;
  $("#modules-quiz").hidden = true;
  $("#modules-msg").textContent = "Ticked to match your answers. Check them, then Save.";
});
$("#modules-save").addEventListener("click", async () => {
  try {
    const res = await api("PUT", "/api/admin/modules", { enabled: chosenModules($("#module-list")), setupDone: true });
    modulesDirty = false;
    setModules(res);
    $("#modules-msg").textContent = "Saved";
    setTimeout(() => ($("#modules-msg").textContent = ""), 2000);
    refresh();
  } catch (err) { alert(err.message); }
});
$("#logout-btn2").addEventListener("click", logOut);

function renderModulePage(id) {
  const m = moduleInfo(id);
  $("#module-title").textContent = displayName(m);
  $("#module-desc").textContent = m.description;
  const box = $("#module-soon");
  // The tools open inside the Tools workspace (the tools down the left, this one beside them),
  // so their own addresses (#/progress, …) still work and Back goes from tool to tool.
  if (TOOL_IDS.includes(id)) { renderToolsPage(id); return; }
  // Switching between module pages: start from an empty page (and forget what the
  // last one drew), so one page's content never lingers on another's.
  if (box.dataset.module !== id || box.dataset.tool) {
    box.dataset.tool = "";
    box.dataset.module = id;
    box.replaceChildren();
    choreBoardDrawn = listsDrawn = calDrawn = profilesDrawn = homeDrawnH = corkDrawn = billsDrawn = "";
  }
  if (id === "tasks" && m.available) { box.classList.remove("soon"); renderTasks(box); return; }
  if (id === "chores" && m.available) { box.classList.remove("soon"); renderChoreBoard(box); return; }
  if (id === "todos" && m.available) { box.classList.remove("soon"); renderLists(box); return; }
  if (id === "calendar" && m.available) { box.classList.remove("soon"); renderCalendar(box); return; }
  if (id === "routines" && m.available) { box.classList.remove("soon"); renderRoutines(box); return; }
  if (id === "meals" && m.available) { box.classList.remove("soon"); renderMeals(box); return; }
  if (id === "profiles" && m.available) { box.classList.remove("soon"); renderProfiles(box); return; }
  if (id === "garage" && m.available) { box.classList.remove("soon"); renderVehicleLog(box); return; }
  if (id === "maintenance") { box.classList.remove("soon"); renderMaintenance(box); return; }
  if (id === "progress") { box.classList.remove("soon"); renderProgress(box); return; }
  if (id === "homestead" && m.available) { box.classList.remove("soon"); renderHomeCare(box); return; }
  if (id === "meetings" && m.available) { box.classList.remove("soon"); renderMeetings(box); return; }
  if (id === "display" && m.available) { box.classList.remove("soon"); renderFamilyDisplay(box); return; }
  if (id === "ledger") { box.classList.remove("soon"); renderBills(box); return; }
  box.classList.add("soon");
  box.replaceChildren(
    el("p", {}, el("strong", {}, "Coming soon. "), "It's switched on for your family, so it will appear here and in the app when it arrives."),
    serverFeatures.includes("steward") ? el("p", { class: "muted small" }, "You can start now: tell Steward (the button in the corner) and it keeps the notes in the vault, ready for when this arrives.") : null,
    el("ul", { class: "plain" }, ...(MODULE_PLANS[id] || []).map((t) => el("li", {}, t))));
}

function setModules(res) {
  modules = res.modules || [];
  modulesLoaded = true;
  renderRail();
}

async function loadModules() {
  try {
    const res = await api("GET", "/api/admin/modules");
    setModules(res);
    if (!res.setupDone && isAdmin()) openSetup();
  } catch (err) {
    // An older server: no modules, everything is Map.
    if (err.message !== "unauthorized") modulesLoaded = false;
  }
}

// Guided setup: a few questions instead of settings, the first time (and again
// from Settings → Server → Run setup again). Every step can be changed later.
const setupDialog = $("#setup-dialog");
let setupStep = 0;
let setupOneStep = false; // opened for one step only (say "Add yourself"): close after it
const setupMade = []; // invites made along the way, shown at the end
let setupSuggested = null; // modules the first questions suggested
const SETUP_STEPS = [
  { title: "Welcome to FamLogic", render(box) {
      box.append(el("p", {}, "A few questions about your family's life, so FamLogic can suggest what to switch on. You choose on the next page, and can change it any time."),
        el("ul", { class: "list quiz", id: "setup-quiz" }));
      moduleQuestions($("#setup-quiz"), (id) => setupSuggested ? !!setupSuggested[id] : !!(moduleInfo(id) || {}).enabled);
    },
    async save() { setupSuggested = suggestedModules($("#setup-quiz")); } },
  { title: "What to switch on", render(box) {
      box.append(el("p", {}, "Suggested from your answers. Switch on what your family wants; modules marked coming soon can be chosen now."), el("ul", { class: "list modules", id: "setup-modules" }));
      moduleRows($("#setup-modules"), (m) => setupSuggested && m.id in setupSuggested ? setupSuggested[m.id] : m.enabled);
    },
    async save() { setModules(await api("PUT", "/api/admin/modules", { enabled: chosenModules($("#setup-modules")), setupDone: true })); } },
  { title: "About your family", render(box) {
      box.append(el("label", {}, "Your family's name", el("input", { id: "setup-family", value: $("#family-name").textContent || "", maxlength: "40", placeholder: "e.g. The Bakers" })),
        el("p", { class: "muted small" }, "A parent PIN keeps settings closed on children's phones and family displays; you type it to open them."),
        el("label", {}, "Parent PIN (4 to 8 digits, optional)", el("input", { id: "setup-pin", inputmode: "numeric", maxlength: "8", placeholder: "Leave empty to set later" })));
    },
    async save() {
      const name = $("#setup-family").value.trim();
      if (name) { await api("PUT", "/api/admin/family", { name }); $("#family-name").textContent = name; }
      const pin = $("#setup-pin").value.trim();
      if (pin) await api("PUT", "/api/admin/pin", { pin });
    } },
  // The main admin, logged in with the admin password: who are you in the family?
  { title: "You", skip: () => !(me.owner && !me.member && !me.ownerInFamily), render(box) {
      const parents = lastMembers.filter((m) => m.role === "parent" && m.access !== "display");
      box.append(el("p", {}, "You're in the family too. Make your own account: you'll show up on the map and in chats like everyone else, and sign in here with it from now on."),
        el("p", { class: "muted small" }, "The admin password still works, for when you're locked out."),
        el("label", {}, "Your name", el("input", { id: "setup-me-name", maxlength: "40", placeholder: "e.g. Alex" })),
        el("label", {}, "Username", el("input", { id: "setup-me-user", maxlength: "32", autocomplete: "username", placeholder: "e.g. alex" })),
        el("label", {}, "Password", el("input", { id: "setup-me-pass", type: "password", autocomplete: "new-password", placeholder: "10 or more characters" })),
        parents.length ? el("label", {}, "Or: I'm already in the family as", el("select", { id: "setup-me-existing" }, el("option", { value: "" }, "Nobody yet"), ...parents.map((m) => el("option", { value: m.id }, m.name)))) : null);
    },
    async save() {
      const existing = ($("#setup-me-existing") || {}).value;
      if (existing) {
        await api("POST", "/api/admin/owner", { id: existing }); me.ownerInFamily = true;
        // The admin password now acts as that member: pick it up at once (chats, the map).
        try { const ss = await api("GET", "/api/admin/session"); if (ss.member) { me.member = ss.member; $("#whoami").textContent = `Logged in as ${ss.member.name} (admin)`; } } catch (_) {}
        return;
      }
      const name = $("#setup-me-name").value.trim();
      if (!name && !$("#setup-me-user").value.trim()) return; // skipped
      const m = await api("POST", "/api/admin/owner", { name, username: $("#setup-me-user").value, password: $("#setup-me-pass").value });
      me.member = m; me.ownerInFamily = true;
      $("#whoami").textContent = `Logged in as ${m.name} (admin)`;
    } },
  { title: "Who's in your family?", render(box) {
      const rows = el("div", { id: "setup-people", class: "setup-people" });
      const addRow = () => rows.append(el("div", { class: "row" }, el("input", { placeholder: "Name", maxlength: "40" }),
        el("select", {}, ...[["parent", "A parent"], ["grandparent", "A grandparent"], ["older_child", "A child who reads"], ["younger_child", "A younger child"], ["dependent", "Doesn't use the app (a baby)"]].map(([v, t]) => el("option", { value: v }, t)))));
      addRow(); addRow();
      const more = el("button", { type: "button", class: "link" }, "Add another person");
      more.addEventListener("click", addRow);
      box.append(el("p", { class: "muted small" }, "Leave a row empty to skip it. You can add people any time on the Family page."), rows, more);
    },
    async save() {
      for (const r of $("#setup-people").children) {
        const name = r.querySelector("input").value.trim();
        const access = r.querySelector("select").value;
        if (!name) continue;
        if (access === "dependent") { await api("POST", "/api/admin/dependents", { name }); continue; }
        setupMade.push(await api("POST", "/api/admin/invites", { name, access }));
      }
    } },
  { title: "Places", skip: () => !moduleOn("thereabouts"), render(box) {
      box.append(el("p", { class: "muted small" }, "Fences tell you when someone arrives or leaves. Add Home now, and one more place you go often if you like (a co-op, lessons, work, Grandma's). You can draw more on the map later."),
        el("label", {}, "Home address", el("input", { id: "setup-home", placeholder: "Street, town" })),
        el("div", { class: "row" }, el("label", {}, "Another place (optional)", el("input", { id: "setup-other-name", placeholder: "e.g. Co-op", maxlength: "40" })),
          el("label", { class: "grow" }, "Its address", el("input", { id: "setup-school", placeholder: "Street, town" }))));
      if (!serverFeatures.includes("geocode")) box.append(el("p", { class: "banner" }, "Address search is off on this server: add fences on the map instead."));
    },
    async save() {
      for (const [id, name] of [["setup-home", "Home"], ["setup-school", ($("#setup-other-name") || {}).value?.trim() || "Place"]]) {
        const q = ($("#" + id) || {}).value?.trim();
        if (!q || !serverFeatures.includes("geocode")) continue;
        const res = await api("GET", "/api/admin/geocode?q=" + encodeURIComponent(q));
        const hit = (res.results || res)[0];
        if (!hit) { alert(`Couldn't find "${q}". Add ${name} on the map instead.`); continue; }
        await api("POST", "/api/admin/places", { circleId: (circles[0] || {}).id, name, lat: hit.lat, lon: hit.lon, radius: name === "Home" ? 120 : 200 });
      }
    } },
  { title: "Steward (optional)", render(box) {
      box.append(el("p", {}, "Steward is the family's helper. With it on, a small button sits in the corner of every page, in the app and here: tell it what to add, change or remove (\"Sam has a dentist visit Friday at 3\", \"add eggs to Shopping\", \"save this recipe\") and it does it for you."),
        el("p", { class: "muted small" }, "It needs an AI model: your own (Ollama, LocalAI, llama.cpp) or a cloud one with an OpenAI-compatible address. Skip this to set it up later in Settings → AI Integration."));
      assistantSettings().then((f) => { f.id = "setup-steward"; box.append(f); });
    },
    async save() {
      // The walkthrough saves as it goes; here, Assistant's module comes on if it's set up.
      let d;
      try { d = await api("GET", "/api/admin/steward"); } catch (_) { return; }
      if (d.config.enabled && d.config.model && !moduleOn("agents")) {
        const on = Object.fromEntries(modules.filter((m) => m.enabled).map((m) => [m.id, true]));
        on.agents = true;
        setModules(await api("PUT", "/api/admin/modules", { enabled: on, setupDone: true }));
      }
    } },
  { title: "Getting phones connected", render(box) {
      if (!setupMade.length) { box.append(el("p", {}, "When you invite people on the Family page, each gets a link or code for their phone.")); return; }
      box.append(el("p", {}, "Open each link on that person's phone (or show the code to scan). Younger children need no password."),
        el("ul", { class: "list" }, ...setupMade.map((inv) => {
          const show = el("button", { type: "button", class: "secondary" }, "Show code");
          show.addEventListener("click", () => showLink(inv, `For ${inv.name}`, "Open this on their phone, or scan the code."));
          return el("li", {}, el("div", { class: "grow" }, el("div", { class: "title" }, inv.name), el("div", { class: "sub" }, inv.link)), show);
        })));
    }, async save() {} },
  { title: "You're set", render(box) {
      box.append(el("ul", { class: "plain" },
        el("li", {}, el("strong", {}, "Family: "), "people, roles, invites, groups, and what each child can use (open someone)."),
        el("li", {}, el("strong", {}, "Settings: "), "modules, backups, AI Integration, reports and logs, and Run setup again.")));
    }, async save() {} },
];
function renderSetup() {
  const st = SETUP_STEPS[setupStep];
  const box = $("#setup-step");
  box.replaceChildren(el("h2", {}, st.title));
  st.render(box);
  $("#setup-step-count").textContent = setupOneStep ? "" : `Step ${setupStep + 1} of ${SETUP_STEPS.length}`;
  $("#setup-back").hidden = setupOneStep || setupStep === 0;
  $("#setup-later").hidden = !setupOneStep && (setupStep === 0 || setupStep === SETUP_STEPS.length - 1);
  $("#setup-later").textContent = setupOneStep ? "Cancel" : "Finish later";
  $("#setup-next").textContent = setupOneStep || setupStep === SETUP_STEPS.length - 1 ? "Done" : "Next";
}
// One step of the guide on its own (from Family, Settings and so on).
function openSetupStep(title) {
  setupStep = Math.max(0, SETUP_STEPS.findIndex((x) => x.title === title));
  setupOneStep = true;
  setupMade.length = 0;
  renderSetup();
  if (!setupDialog.open) setupDialog.showModal();
}
function openSetup() {
  setupOneStep = false;
  setupStep = 0;
  setupMade.length = 0;
  renderSetup();
  if (!setupDialog.open) setupDialog.showModal();
}
const stepSkipped = (i) => SETUP_STEPS[i] && SETUP_STEPS[i].skip && SETUP_STEPS[i].skip();
$("#setup-back").addEventListener("click", () => { do { setupStep = Math.max(0, setupStep - 1); } while (setupStep > 0 && stepSkipped(setupStep)); renderSetup(); });
$("#setup-later").addEventListener("click", () => { setupDialog.close(); refresh(); });
$("#setup-form").addEventListener("submit", async (e) => {
  e.preventDefault();
  try {
    await SETUP_STEPS[setupStep].save();
    if (setupOneStep || setupStep === SETUP_STEPS.length - 1) { setupDialog.close(); setupOneStep = false; showView(view === "home" ? "home" : view); refresh(); return; }
    do { setupStep++; } while (setupStep < SETUP_STEPS.length - 1 && stepSkipped(setupStep));
    renderSetup();
  } catch (err) { alert(err.message); }
});

// ---- chat ----
// People see their own chats; parents also see the chats children are in, to manage and, where
// it's switched on for a child, to read. The main admin (admin password, no account) sees every
// chat, read only, children's by the same rule. A chat they can't read is "private".
const PRIVATE_CHAT = "Only the people in it can read it.";

let chatConvs = [];
let chatOpen = "";        // the open conversation's id
let chatMsgs = [];
let chatTimer = null;
const personById = (id) => lastMembers.find((m) => m.id === id);
const nameOf = (id) => (personById(id) || {}).name || "Someone";
// The admin password login (not a family member): every chat, read only.
const adminReader = () => me.owner && !me.member;
const chatBase = () => adminReader() ? "/api/admin/chat" : "/api/chat";

async function loadChats() {
  try {
    chatConvs = (await api("GET", chatBase())).conversations || [];
  } catch (err) {
    chatConvs = [];
    $("#chat-note").textContent = err.message;
  }
}

// Your own chats, and (parents) a Watched tab with your children's chats you can read.
let chatTab = "mine";
document.querySelectorAll("#chat-tabs [data-chats]").forEach((b) => b.addEventListener("click", () => { chatTab = b.dataset.chats; renderChatList(); }));
function renderChatList() {
  const watched = chatConvs.filter((c) => c.oversight);
  $("#chat-tabs").hidden = adminReader() || !watched.length;
  if (!watched.length) chatTab = "mine";
  document.querySelectorAll("#chat-tabs [data-chats]").forEach((b) => b.setAttribute("aria-selected", String(b.dataset.chats === chatTab)));
  const unreadW = watched.reduce((n, c) => n + (c.unread || 0), 0);
  $("#count-watched").textContent = watched.length ? String(watched.length) + (unreadW ? ` · ${unreadW} new` : "") : "";
  if (adminReader()) {
    // The main admin is a family member too: until they're in the list, they can only read.
    $("#chat-note").replaceChildren("You're not in the family list yet, so you can read chats but not post. ",
      el("button", { type: "button", class: "link", onclick: () => openSetupStep("You") }, "Add yourself"), " to chat like everyone else.");
  } else $("#chat-note").textContent = chatTab === "watched" ? "Chats with a child in them: you can pause, block or delete one, and read it if that's switched on for the child (Family → What they can use → Chat)." : "";
  const shown = adminReader() ? chatConvs : chatConvs.filter((c) => !!c.oversight === (chatTab === "watched"));
  $("#chat-convs").replaceChildren(...shown.map((c) => {
    const last = c.private ? PRIVATE_CHAT : c.last ? (c.last.text || "Photo") : "No messages yet";
    const who = c.last && c.kind !== "direct" ? nameOf(c.last.sender) + ": " : "";
    return el("li", { class: "clickable" + (c.id === chatOpen ? " active" : ""), onclick: () => openChat(c.id) },
      (() => {
        // A one-to-one chat shows the other person's circle (their picture, if they have one).
        const other = c.kind === "direct" ? personById(c.members.find((id) => id !== (me.member || {}).id)) : null;
        if (other && !c.emoji) return avatarOf(other);
        if (c.photo && c.kind !== "direct") return el("div", { class: "avatar has-photo", style: `background-image:url("/api/chat/${encodeURIComponent(c.id)}/photo?v=${encodeURIComponent(c.photo)}")` });
        return el("div", { class: "avatar" + (c.emoji ? " emoji" : "") + (!c.emoji && c.kind === "family" ? " crest" : ""), style: `background:${c.color || (other || {}).color || "var(--accent)"}` },
          c.emoji || (c.kind === "family" ? crestLetter(familyInitial() || "★") : (c.title || "?").trim().charAt(0).toUpperCase()));
      })(),
      el("div", { class: "grow" },
        el("div", { class: "title" }, c.title, c.oversight ? el("span", { class: "badge" }, c.private ? "Private" : "Watching") : null,
          c.status ? el("span", { class: "badge warn" }, STATUS_LABELS[c.status] || c.status) : null),
        el("div", { class: "sub" }, (who + last).slice(0, 80))),
      c.unread ? el("span", { class: "badge on" }, String(c.unread)) : null);
  }));
}

const STATUS_LABELS = { pending: "Needs OK", paused: "Paused", blocked: "Blocked" };
const hasChildIn = (conv) => conv.members.some((id) => (personById(id) || {}).role === "child");
// Parents (and the main admin) manage chats with a child in them.
const canModerate = (conv) => conv.kind !== "family" && (adminReader() || (me.member && me.member.role === "parent" && hasChildIn(conv)));
const modPath = (id) => (adminReader() ? "/api/admin/chat/" : "/api/chat/") + encodeURIComponent(id) + "/moderate";

async function moderate(conv, action) {
  if (action === "delete" && !confirm(`Delete "${conv.title}" and all its messages and photos for everyone? This can't be undone.`)) return;
  if (action === "block" && !confirm(`Block "${conv.title}"? The children in it won't see it any more; parents still can.`)) return;
  try {
    await api("POST", modPath(conv.id), { action });
    if (action === "delete") { chatOpen = ""; chatMsgs = []; $("#chat-messages").replaceChildren(); $("#chat-mod").replaceChildren(); $("#chat-title").textContent = "Choose a chat"; $("#chat-sub").textContent = ""; $("#chat-banner").hidden = true; }
    await loadChats();
    renderChatList();
    if (chatOpen) await pollThread();
  } catch (err) { alert(err.message); }
}

async function deleteMessage(conv, m) {
  if (!confirm("Delete this message for everyone?")) return;
  try {
    await api("DELETE", (adminReader() ? "/api/admin/chat/" : "/api/chat/") + `${encodeURIComponent(conv.id)}/messages/${m.id}`);
    chatMsgs = chatMsgs.filter((x) => x.id !== m.id);
    await pollThread();
  } catch (err) { alert(err.message); }
}

function renderModeration(conv) {
  const mod = canModerate(conv);
  const b = (label, action, cls = "secondary") => el("button", { type: "button", class: cls, onclick: () => moderate(conv, action) }, label);
  $("#chat-mod").replaceChildren(...(!mod ? [] : [
    conv.status === "pending" ? b("Say yes", "approve", "") : null,
    conv.status === "pending" || conv.status === "blocked" ? null : conv.status === "paused" ? b("Resume", "resume") : b("Pause", "pause"),
    conv.status === "blocked" ? b("Unblock", "unblock") : conv.status === "pending" ? null : b("Block", "block"),
    b("Delete", "delete", "danger"),
  ].filter(Boolean)));
  const banner = $("#chat-banner");
  const text = conv.status === "pending" ? (mod ? "A child started this group. Nobody can post until a parent says yes (or delete it to say no)." : "Waiting for a parent to say yes.")
    : conv.status === "paused" ? "Paused by a parent: everyone can read it, nobody can post."
    : conv.status === "blocked" ? "Blocked by a parent: hidden from the children in it." : "";
  banner.textContent = text;
  banner.hidden = !text;
}

function dayLabel(ms) {
  const d = new Date(ms), today = new Date();
  if (d.toDateString() === today.toDateString()) return "Today";
  const y = new Date(today); y.setDate(today.getDate() - 1);
  if (d.toDateString() === y.toDateString()) return "Yesterday";
  return d.toLocaleDateString([], { weekday: "long", day: "numeric", month: "long" });
}

// The voices to read aloud in (the server's voiceChoices, in the same order).
// Voices: a tone, a gender and an accent ("us-f-warm"). Older saved ids read as their new names.
const VOICE_TONES = [["calm", "Calm"], ["young", "Young"], ["mature", "Mature"], ["warm", "Warm"]];
const VOICE_GENDERS = [["f", "Female"], ["m", "Male"]];
const VOICE_ACCENTS = [["us", "American"], ["gb", "British"]];
const VOICE_ALIASES = { female: "us-f-warm", male: "us-m-warm", "bright-female": "us-f-young", "bright-male": "us-m-young",
  "mature-female": "us-f-mature", "mature-male": "us-m-mature", butler: "gb-m-mature" };
const canonVoice = (v) => VOICE_ALIASES[v] || v || "";
function voiceName(v) {
  const [a, g, t] = canonVoice(v).split("-");
  const n = (list, k) => (list.find(([x]) => x === k) || [, ""])[1];
  return v ? `${n(VOICE_TONES, t)}, ${n(VOICE_GENDERS, g).toLowerCase()}, ${n(VOICE_ACCENTS, a)}` : "";
}
// How fast things are read aloud for you (0.6 to 1.4 of the usual), kept with your account.
let voiceSpeed = 0, readingAloudDrawn = false;

// A voice chooser: tone, gender and accent menus, with a Play example button. The tone menu's first
// choice is `none` (no voice of their own). save(v) stores the choice (and throws to undo it).
function voicePicker(label, current, none, save) {
  const [a0, g0, t0] = (canonVoice(current) || "us-f-").split("-");
  const sel = (aria, opts, value) => { const s = el("select", { "aria-label": `${label}: ${aria}` }, ...opts.map(([v, t]) => el("option", { value: v }, t))); s.value = value; return s; };
  const tone = sel("tone", [["", none], ...VOICE_TONES], current ? t0 : "");
  const gender = sel("gender", VOICE_GENDERS, g0 || "f");
  const accent = sel("accent", VOICE_ACCENTS, a0 || "us");
  const value = () => tone.value ? `${accent.value}-${gender.value}-${tone.value}` : "";
  const sync = () => { gender.disabled = accent.disabled = !tone.value; };
  sync();
  let saved = canonVoice(current);
  const changed = async () => {
    sync();
    try { await save(value()); saved = value(); }
    catch (err) {
      alert(err.message);
      const [a, g, t] = (saved || "us-f-").split("-"); tone.value = saved ? t : ""; gender.value = g; accent.value = a; sync();
    }
  };
  for (const s of [tone, gender, accent]) s.addEventListener("change", changed);
  const hear = el("button", { type: "button", class: "secondary small" }, iconNode("volume"), "Play example");
  hear.hidden = !serverFeatures.includes("voice-tts");
  hear.addEventListener("click", () => playVoiceSample(value() || "us-f-warm", voiceSpeed, hear));
  return el("div", { class: "voice-pick" }, tone, gender, accent, hear);
}
async function playVoiceSample(v, speed, btn) {
  btn.disabled = true;
  try {
    const res = await fetch(`/api/voice/sample?voice=${encodeURIComponent(v)}` + (speed ? `&speed=${speed}` : ""), { credentials: "same-origin" });
    if (!res.ok) throw new Error((await res.json().catch(() => ({}))).error || res.statusText);
    const url = URL.createObjectURL(await res.blob());
    const a = new Audio(url);
    a.addEventListener("ended", () => URL.revokeObjectURL(url));
    await a.play();
  } catch (err) { alert(err.message); } finally { btn.disabled = false; }
}

// A checklist that unticks itself (list_resets.go): how often, and when next.
const RESETS = [["", "Never"], ["done", "The day after it's all done"], ["day", "Every day"], ["weekdays", "Weekdays"], ["week", "Every week"], ["2 weeks", "Every 2 weeks"], ["month", "Every month"]];
const resetsText = (l) => !l.resets ? "" : l.resets === "done" ? "resets " + (l.resetsOn || "once it's done")
  : "resets " + ((RESETS.find(([v]) => v === l.resets) || [])[1] || EVERY_TEXT(l.resets)).toLowerCase();

// What a task waits for: another chore, or another item on the same list (waits.go).
function afterPicker(options, now) {
  const sel = el("select", { "aria-label": "Waits for" }, el("option", { value: "" }, "Nothing"), ...options.map(([id, text]) => el("option", { value: id }, text)));
  const was = (now || [])[0] || "";
  if (was && !options.some(([id]) => id === was)) sel.append(el("option", { value: was }, "Something else"));
  sel.value = was;
  sel.changed = () => sel.value !== was; // (one that waits for several keeps them unless it's changed)
  return sel;
}
function waitsText(task, all, name) {
  if (!(task.after || []).length || task.done === true || task.finished || task.ended) return "";
  const names = task.after.map((id) => (all.find((x) => x.id === id) || {})[name] || "something else");
  return (task.waiting ? "waiting for " : "after ") + names.join(" and ");
}

// Settings → Look: your own morning summary (signed-in family members; it comes to their phone).
async function drawMorning() {
  const box = $("#morning-set");
  if (!box || !me.member) return;
  let d;
  try { d = await api("GET", "/api/morning"); } catch (_) { return; }
  const on = el("input", { type: "checkbox", class: "switch", role: "switch" });
  const time = el("input", { type: "time", value: d.time || "07:30", "aria-label": "When it comes", style: "width:auto" });
  const says = el("p", { class: "small", style: "white-space:pre-line" });
  const show = () => { on.checked = !!d.time; says.textContent = "Right now it would say:\n" + (d.today || "Nothing left today."); says.hidden = !d.time; };
  const save = async () => { try { d = await api("PUT", "/api/morning", { time: on.checked ? time.value || "07:30" : "" }); } catch (err) { toast(err.message); } show(); };
  on.addEventListener("change", save);
  time.addEventListener("change", () => { if (on.checked && time.value) save(); });
  show();
  box.replaceChildren(el("h2", {}, "Morning summary"),
    el("p", { class: "muted small" }, "A notification on your phone with your own day: events, chores and to-dos due, and what's for dinner. Nothing comes on a day with nothing in it."),
    el("label", { class: "switch-label" }, on, " Send it at ", time), says);
  box.hidden = false;
}

// Settings → Look: your own Steward voice and reading speed (signed-in family members).
async function drawReadingAloud() {
  const box = $("#reading-aloud-set");
  if (!box) return;
  if (!me.member) { box.hidden = true; return; }
  let mine;
  try { mine = (await api("GET", "/api/members")).settings || {}; } catch (_) { box.hidden = true; return; }
  voiceSpeed = parseFloat((mine.appPrefs || {}).voiceSpeed) || 0;
  const sv = voicePicker("Steward's voice", mine.stewardVoice || "", "Usual", async (v) => { await api("PATCH", "/api/me", { stewardVoice: v }); });
  const shown = () => `${Math.round((voiceSpeed || 1) * 100)}%`;
  const slider = el("input", { type: "range", min: "0.5", max: "3", step: "0.05", value: String(voiceSpeed || 1), "aria-label": "Reading speed" });
  const label = el("output", { class: "speed-val" }, shown());
  let timer;
  slider.addEventListener("input", () => {
    voiceSpeed = +slider.value; label.textContent = shown();
    clearTimeout(timer);
    timer = setTimeout(() => api("PATCH", "/api/me", { appPrefs: { voiceSpeed: voiceSpeed === 1 ? "" : String(voiceSpeed) } }).catch((err) => alert(err.message)), 500);
  });
  const hear = el("button", { type: "button", class: "secondary small" }, iconNode("volume"), "Play example");
  hear.hidden = !serverFeatures.includes("voice-tts");
  hear.addEventListener("click", () => playVoiceSample(canonVoice(mine.stewardVoice) || "us-f-warm", voiceSpeed, hear));
  box.replaceChildren(el("h2", {}, "Reading aloud"),
    el("h3", {}, "Steward's voice"), sv,
    el("h3", {}, "Speed"), el("div", { class: "speed-row" }, el("span", { class: "muted small" }, "Slower"), slider, el("span", { class: "muted small" }, "Faster"), label, hear));
  box.hidden = false;
}

function renderThread(data) {
  const conv = data.conversation;
  $("#chat-title").textContent = conv.title;
  $("#chat-sub").textContent = conv.kind === "family" ? "Everyone in the family" : conv.kind === "group" ? conv.members.map(nameOf).join(", ") : "";
  // A photo as the icon (parents for the family chat, anyone in a group), instead of its initial.
  const mineId = (me.member || {}).id;
  if ((conv.kind === "family" && (me.member || {}).role === "parent") || (conv.kind === "group" && conv.members.includes(mineId) && data.canPost)) {
    const file = el("input", { type: "file", accept: "image/png,image/jpeg,image/webp,image/gif", hidden: "" });
    const path = `/api/chat/${encodeURIComponent(conv.id)}/photo`;
    file.addEventListener("change", async () => {
      const picked = file.files[0];
      if (!picked) return;
      const f = await cropPhoto(picked); file.value = "";
      if (!f) return;
      try {
        const res = await fetch(path, { method: "PUT", body: f, credentials: "same-origin", headers: { "Content-Type": "image/jpeg" } });
        if (!res.ok) { let msg = res.statusText; try { msg = (await res.json()).error || msg; } catch (_) {} throw new Error(msg); }
        await redrawChat();
      } catch (err) { alert(err.message); }
    });
    const redrawChat = async () => { await loadChats(); renderChatList(); openChat(conv.id); };
    const set = el("button", { type: "button", class: "link small", onclick: () => file.click() }, conv.photo ? "Change photo icon" : "Use a photo as the icon");
    const rm = conv.photo ? el("button", { type: "button", class: "link small", onclick: async () => { try { await api("DELETE", path); await redrawChat(); } catch (err) { alert(err.message); } } }, "Remove photo") : null;
    $("#chat-sub").append(" · ", set, ...(rm ? [" · ", rm] : []), file);
  }
  const box = $("#chat-messages");
  const atBottom = box.scrollHeight - box.scrollTop - box.clientHeight < 60;
  const mine = (me.member || {}).id;
  const reads = data.reads || {};
  // "Seen by" under my latest message: everyone else who has read up to it.
  const myLast = [...chatMsgs].reverse().find((m) => m.sender === mine);
  const seenBy = myLast ? Object.entries(reads).filter(([id, upTo]) => id !== mine && upTo >= myLast.id).map(([id]) => nameOf(id)) : [];
  let lastDay = "";
  const nodes = [];
  for (const m of chatMsgs) {
    const day = dayLabel(m.time);
    if (day !== lastDay) { nodes.push(el("div", { class: "chat-day" }, day)); lastDay = day; }
    const isMine = m.sender === mine;
    const bubble = el("div", { class: "bubble" });
    if (m.photo) bubble.append(el("img", { src: `/api/chat-media/${encodeURIComponent(m.photo)}`, alt: "Photo", loading: "lazy" }));
    if (m.text) bubble.append(m.text);
    const canDelete = isMine || canModerate(conv);
    nodes.push(el("div", { class: "msg" + (isMine ? " mine" : "") },
      isMine || conv.kind === "direct" && !conv.oversight ? null : el("div", { class: "who" }, nameOf(m.sender)),
      bubble,
      el("div", { class: "meta" }, new Date(m.time).toLocaleTimeString([], clockOpts()) +
        (myLast && m.id === myLast.id && seenBy.length ? ` · Seen by ${seenBy.join(", ")}` : ""),
        canDelete ? el("button", { type: "button", class: "del", onclick: () => deleteMessage(conv, m) }, "Delete") : null)));
  }
  if (!chatMsgs.length) nodes.push(el("p", { class: "muted" }, conv.private ? PRIVATE_CHAT : "No messages yet. Say hello!"));
  box.replaceChildren(...nodes);
  if (atBottom || box.dataset.conv !== conv.id) box.scrollTop = box.scrollHeight;
  box.dataset.conv = conv.id;
  renderModeration(conv);
  const canPost = !!data.canPost && !adminReader();
  $("#chat-compose").hidden = !canPost;
  $("#chat-readonly").hidden = canPost;
  $("#chat-readonly").textContent = adminReader() ? "Read only until you add yourself to the family."
    : conv.private ? "You can pause, block or delete this chat, not read it."
    : conv.status && conv.members.includes((me.member || {}).id) ? "" : "You can read this chat because a child of yours is in it. Only the people in it can post.";
  if (!$("#chat-readonly").textContent) $("#chat-readonly").hidden = true;
}

async function openChat(id) {
  if (chatOpen !== id) { chatMsgs = []; $("#chat-messages").replaceChildren(); showChatEmoji(false); }
  chatOpen = id;
  renderChatList();
  await pollThread();
}

// One poll at a time (the timer, a send and opening a chat can all ask at once): overlapping
// polls asked for the same new messages and showed them twice.
const pollThread = ChatSync.singleFlight(async () => {
  const id = chatOpen;
  if (!id) return;
  try {
    const after = chatMsgs.length && !adminReader() ? chatMsgs[chatMsgs.length - 1].id : 0;
    const data = await api("GET", `${chatBase()}/${encodeURIComponent(id)}/messages` + (after ? `?after=${after}` : ""));
    // Another chat was opened while this was on its way: these messages aren't its.
    if (chatOpen !== id) return;
    chatMsgs = after && !data.conversation.private ? ChatSync.merge(chatMsgs, data.messages) : data.messages;
    renderThread(data);
    const newest = chatMsgs.length ? chatMsgs[chatMsgs.length - 1].id : 0;
    if (data.canPost && newest) {
      await api("POST", `/api/chat/${encodeURIComponent(id)}/read`, { upTo: newest }).catch(() => {});
      const c = chatConvs.find((x) => x.id === id);
      if (c && c.unread) { c.unread = 0; renderChatList(); }
    }
  } catch (err) { console.error(err); }
});

async function renderChat() {
  await loadChats();
  if (!chatOpen && chatConvs.length) chatOpen = chatConvs[0].id;
  renderChatList();
  await pollThread();
  clearInterval(chatTimer);
  chatTimer = setInterval(() => {
    if (view !== "chat" || document.hidden) return;
    pollThread();
    loadChats().then(renderChatList);
  }, 4000);
}

// ---- the emoji picker in the message box ----
const CHAT_EMOJI = [
  ["Smileys", "😀 😃 😄 😁 😆 😅 😂 🤣 😊 😇 🙂 🙃 😉 😌 😍 🥰 😘 😋 😛 😜 🤪 😝 🤗 🤭 🤫 🤔 😐 😑 😶 😏 😒 🙄 😬 😴 🤤 😷 🤒 🤕 🤢 🤧 🥵 🥶 🥴 😵 🤯 🥳 😎 🤓 😕 😟 🙁 😮 😯 😲 😳 🥺 😦 😧 😨 😰 😥 😢 😭 😱 😖 😣 😞 😓 😩 😫 🥱 😤 😡 😠 🤬"],
  ["Gestures", "👍 👎 👌 ✌️ 🤞 🤟 🤘 🤙 👈 👉 👆 👇 ☝️ ✋ 🤚 🖐️ 🖖 👋 👏 🙌 👐 🤲 🙏 ✍️ 💪 🫶 🤝"],
  ["Hearts", "❤️ 🧡 💛 💚 💙 💜 🤎 🖤 🤍 💕 💞 💓 💗 💖 💘 💝 💯 ✨ ⭐ 🌟 💫 🔥 🎉 🎊"],
  ["People", "👶 👧 🧒 👦 👩 🧑 👨 👵 🧓 👴 👪 🧑‍🍳 🧑‍🏫 🧑‍⚕️ 🧑‍🚒 👮 🦸 🧙 🧚 🎅"],
  ["Animals", "🐶 🐱 🐭 🐹 🐰 🦊 🐻 🐼 🐨 🐯 🦁 🐮 🐷 🐸 🐵 🐔 🐧 🐦 🦆 🦉 🐴 🦄 🐝 🦋 🐌 🐞 🐢 🐍 🦖 🐙 🐬 🐳 🦈 🐠"],
  ["Food", "🍎 🍐 🍊 🍋 🍌 🍉 🍇 🍓 🫐 🍒 🍑 🥭 🍍 🥥 🥝 🥑 🥦 🥕 🌽 🥔 🍞 🥐 🥞 🧇 🧀 🍗 🍖 🍔 🍟 🍕 🌭 🥪 🌮 🌯 🍝 🍜 🍣 🍦 🍩 🍪 🎂 🧁 🍫 🍿 ☕ 🥛 🧃"],
  ["Activities", "⚽ 🏀 🏈 ⚾ 🎾 🏐 🏉 🎱 🏓 🏸 🥅 ⛳ 🎣 🤿 🎽 🛹 🛼 ⛸️ 🎿 🏂 🏆 🥇 🎮 🎲 🧩 🎨 🎬 🎤 🎧 🎸 🎹 🥁 📚"],
  ["Travel", "🚗 🚕 🚙 🚌 🚎 🏎️ 🚓 🚑 🚒 🚐 🛻 🚚 🚲 🛴 🏍️ 🚂 ✈️ 🚀 ⛵ 🚤 🏠 🏡 🏫 🏥 🏪 ⛺ 🏖️ 🏔️ 🌋 🗺️"],
  ["Things", "⏰ ⌛ 📱 💻 🖥️ 📷 🔋 💡 🔦 🧸 🎁 🎈 📦 ✏️ 📝 📌 📎 ✂️ 🔑 🔒 🧹 🧺 🧼 🪥 🛁 🛏️ 🧦 👕 👖 👗 👟 🎒 ☂️"],
  ["Weather", "☀️ 🌤️ ⛅ 🌥️ ☁️ 🌦️ 🌧️ ⛈️ 🌩️ 🌨️ ❄️ ☃️ ⛄ 🌬️ 💨 🌪️ 🌈 ☔ 💧 🌊 🌙 🌛 🌍"],
  ["Symbols", "✅ ☑️ ✔️ ❌ ❎ ➕ ➖ ❓ ❗ ‼️ ⁉️ 💤 🆗 🆕 🆒 🔜 🔴 🟠 🟡 🟢 🔵 🟣 ⚫ ⚪"],
];
const chatEmojiPanel = $("#chat-emoji-panel");
const chatEmojiBtn = $("#chat-emoji");
function recentChatEmoji() { try { return JSON.parse(localStorage.getItem("chatEmojiRecent") || "[]").slice(0, 16); } catch (_) { return []; } }
function insertChatEmoji(e) {
  const box = $("#chat-text");
  const at = box.selectionStart ?? box.value.length, end = box.selectionEnd ?? at;
  if (box.value.length - (end - at) + e.length > box.maxLength) return;
  box.setRangeText(e, at, end, "end");
  box.focus();
  try { localStorage.setItem("chatEmojiRecent", JSON.stringify([e, ...recentChatEmoji().filter((x) => x !== e)].slice(0, 16))); } catch (_) {}
}
function drawChatEmoji() {
  const cell = (e) => el("button", { type: "button", class: "emoji-cell", title: e, onclick: () => insertChatEmoji(e) }, e);
  const recent = recentChatEmoji();
  const groups = (recent.length ? [["Recent", recent]] : []).concat(CHAT_EMOJI.map(([t, list]) => [t, list.split(" ")]));
  chatEmojiPanel.replaceChildren(...groups.map(([title, list]) => el("div", { class: "emoji-group" }, el("h3", {}, title),
    el("div", { class: "emoji-grid" }, ...list.map(cell)))));
}
function showChatEmoji(open) {
  if (open) drawChatEmoji();
  chatEmojiPanel.hidden = !open;
  if (open) chatEmojiPanel.scrollTop = 0;
  chatEmojiBtn.setAttribute("aria-expanded", String(open));
}
chatEmojiBtn.addEventListener("click", () => showChatEmoji(chatEmojiPanel.hidden));
chatEmojiPanel.addEventListener("keydown", (e) => { if (e.key === "Escape") { showChatEmoji(false); chatEmojiBtn.focus(); } });
$("#chat-text").addEventListener("keydown", (e) => { if (e.key === "Escape" && !chatEmojiPanel.hidden) showChatEmoji(false); });
document.addEventListener("click", (e) => { if (!chatEmojiPanel.hidden && !e.target.closest("#chat-emoji-panel, #chat-emoji")) showChatEmoji(false); });

// A send's key stays with its words until it goes through, so sending them again after an
// error that happened after the server saved them doesn't save them twice.
let sendKey = { conv: "", text: "", key: "" };
$("#chat-compose").addEventListener("submit", async (e) => {
  e.preventDefault();
  const text = $("#chat-text").value.trim();
  const conv = chatOpen;
  if (!text || !conv) return;
  if (sendKey.conv !== conv || sendKey.text !== text) sendKey = { conv, text, key: ChatSync.newKey() };
  showChatEmoji(false);
  $("#chat-text").value = "";
  try {
    await api("POST", `/api/chat/${encodeURIComponent(conv)}/messages`, { text, clientKey: sendKey.key });
    sendKey = { conv: "", text: "", key: "" };
    await pollThread();
    loadChats().then(renderChatList);
  } catch (err) { alert(err.message); if (!$("#chat-text").value) $("#chat-text").value = text; }
});

$("#chat-photo").addEventListener("change", async () => {
  const file = $("#chat-photo").files[0];
  $("#chat-photo").value = "";
  if (!file || !chatOpen) return;
  const form = new FormData();
  form.append("photo", file);
  form.append("text", $("#chat-text").value.trim());
  $("#chat-text").value = "";
  try {
    const res = await fetch(`/api/chat/${encodeURIComponent(chatOpen)}/messages`, { method: "POST", body: form, credentials: "same-origin" });
    if (!res.ok) throw new Error((await res.json().catch(() => ({}))).error || res.statusText);
    await pollThread();
  } catch (err) { alert(err.message); }
});

// New chat: one person → one-to-one; several → a named group.
const chatNewDialog = $("#chat-new-dialog");
$("#chat-new").addEventListener("click", () => {
  const mine = (me.member || {}).id;
  const people = lastMembers.filter((m) => m.id !== mine && m.role !== "dependent");
  $("#chat-new-people").replaceChildren(...people.map((m) => el("li", {}, el("label", {},
    el("input", { type: "checkbox", value: m.id, onchange: () => { $("#chat-new-name-label").hidden = chatNewDialog.querySelectorAll("input[type=checkbox]:checked").length < 2; } }),
    avatarOf(m), el("div", { class: "grow" }, el("div", { class: "title" }, m.name))))));
  $("#chat-new-name").value = "";
  $("#chat-new-name-label").hidden = true;
  chatNewDialog.showModal();
});
chatNewDialog.querySelectorAll("[data-close]").forEach((b) => b.addEventListener("click", () => chatNewDialog.close()));
$("#chat-new-form").addEventListener("submit", async (e) => {
  e.preventDefault();
  const ids = [...chatNewDialog.querySelectorAll("input[type=checkbox]:checked")].map((b) => b.value);
  if (!ids.length) return;
  try {
    const conv = ids.length === 1
      ? await api("POST", "/api/chat/direct", { to: ids[0] })
      : await api("POST", "/api/chat/groups", { name: $("#chat-new-name").value || "Group", members: ids });
    chatNewDialog.close();
    await loadChats();
    openChat(conv.id);
  } catch (err) { alert(err.message); }
});

// ---- start ----

async function start() {
  try { me = await api("GET", "/api/admin/session"); } catch (_) { return; }
  document.body.classList.toggle("parent-mode", !me.admin);
  document.body.classList.toggle("owner-mode", !!me.owner && !me.member);
  $("#whoami").textContent = me.member ? `Logged in as ${me.member.name}${me.admin ? " (admin)" : ""}` : "Logged in as the main admin";
  if (adminMode && !canAdminMode()) showAdminMode(false);
  drawAdminMode();
  $("#login").hidden = true;
  $("#app").hidden = false;
  await loadModules();
  await adoptBrowserZone();
  await refresh();
  showView(viewFromHash());
  if (moduleOn("tasks")) tasksLive();
  if (map) map.invalidateSize();
  clearInterval(refreshTimer);
  // Every 10 seconds; every 4 while someone is driving, so their pin keeps up.
  let lastRefresh = Date.now();
  refreshTimer = setInterval(() => {
    const due = lastMembers.some((m) => isDriving(m)) ? 4000 : REFRESH_MS;
    if (!document.hidden && Date.now() - lastRefresh >= due - 500) { lastRefresh = Date.now(); refresh(true); }
  }, 2000);
}

// Modules switched on or off elsewhere (another admin, the app) show here without a reload.
setInterval(async () => {
  if (document.hidden || !modulesLoaded || $("#app").hidden) return;
  try {
    const res = await api("GET", "/api/admin/modules");
    if (JSON.stringify(res.modules || []) !== JSON.stringify(modules)) { setModules(res); if (view === "home") { homeDrawn = ""; renderHome(); } }
  } catch (_) { /* offline: next time */ }
}, 30000);

api("GET", "/api/admin/session").then(start).catch(() => {});

// Live Tasks: the server answers /api/tasks/changes as soon as a to-do, list, chore or routine
// changes anywhere (another phone, the TV, Assistant), and the page showing them fetches again.
let tasksLiveOn = false;
async function tasksLive() {
  if (tasksLiveOn) return;
  tasksLiveOn = true;
  let v = 0;
  while (true) {
    try {
      const d = await api("GET", "/api/tasks/changes?since=" + v);
      if (v && d.v !== v && !document.hidden && ["tasks", "home"].includes(view)) renderView();
      v = d.v;
    } catch (_) {
      await new Promise((r) => setTimeout(r, 15000)); // logged out, or the server's restarting
    }
    if (document.hidden) await new Promise((r) => setTimeout(r, 5000));
  }
}


// ---- Chores (chores): the same chores as the app, kept as notes in the vault ----

const REPEATS = [["", "Once"], ["day", "Every day"], ["weekdays", "Weekdays"], ["week", "Every week"], ["2 weeks", "Every 2 weeks"], ["month", "Every month"]];
const repeatText = (e) => (REPEATS.find(([k]) => k === e) || [e, e ? "Every " + e : "Once"])[1];
let choreBoardDrawn = "";
let choreBoardEdit = null; // the chore being changed in the form, if any
// A fence to remind at: arriving there while it's still to do sends a reminder.
function fencePicker(value = "", label = "No fence") {
  const names = [...new Set(places.map((p) => p.name))].sort((a, b) => a.localeCompare(b));
  if (value && !names.includes(value)) names.push(value);
  const f = el("select", { "aria-label": "Remind at a fence" }, el("option", { value: "" }, label), ...names.map((n) => el("option", { value: n }, n)));
  f.value = value;
  return f;
}
const WHENS = [["", "No reminder"], ["morning", "Morning"], ["after school", "Afternoon"], ["evening", "Evening"], ["bedtime", "Bedtime"]];

async function renderChoreBoard(box, force = false) {
  // Don't redraw under someone typing a new chore.
  if (!force && box.contains(document.activeElement) && document.activeElement.matches("input, select, textarea")) return;
  let data, rewards = { rewards: [], asks: [], canEdit: false, habits: [], canDeduct: false };
  try { data = await api("GET", "/api/chores"); }
  catch (err) { box.replaceChildren(el("p", { class: "muted" }, err.message)); return; }
  try { rewards = await api("GET", "/api/rewards"); } catch (_) {}
  let barters = [];
  try { barters = (await api("GET", "/api/barters")).barters; } catch (_) {}
  if (box.dataset.module !== "chores") return; // the page changed while loading
  // Redraw only when something changed (the 10-second refresh calls this too).
  const sig = JSON.stringify([data, rewards, barters, choreBoardEdit && choreBoardEdit.id]);
  if (!force && sig === choreBoardDrawn && box.childElementCount) return;
  choreBoardDrawn = sig;
  const people = lastMembers.filter((m) => m.role !== "dependent" && m.role !== "friend");
  const name = (id) => (lastMembers.find((m) => m.id === id) || {}).name || "?";
  const today = data.today;
  const act = async (method, path, body) => {
    try { await api(method, path, body); renderChoreBoard(box, true); } catch (err) { alert(err.message); }
  };

  // Add a chore (or change the one picked with "Change").
  const ed = choreBoardEdit;
  const title = el("input", { placeholder: "e.g. Unload the dishwasher", maxlength: "80", value: ed ? ed.title : "" });
  // Who it's for: a toggle button per person (lit when chosen), like the app.
  const who = whoPicker(people.filter((m) => m.access !== "display"), ed ? ed.who : (me.member && me.member.access !== "display" ? [me.member.id] : []), { label: "For", none: "Anyone" });
  const every = el("select", {}, ...REPEATS.map(([k, v]) => el("option", { value: k }, v)));
  const when = el("select", {}, ...WHENS.map(([k, v]) => el("option", { value: k }, v)));
  if (ed) { every.value = ed.every || ""; when.value = WHENS.some(([k]) => k === ed.when) ? ed.when : ""; }
  // Home care keeps its chores' names and how often they come round.
  const fromHome = ed && /^home[:/]/.test(ed.source || "");
  if (fromHome) { title.disabled = true; every.disabled = true; }
  const due = el("input", { type: "date", value: ed && ed.due ? ed.due : today });
  const fence = fencePicker(ed ? ed.fence || "" : "");
  const stars = el("input", { type: "number", min: "0", max: "100", value: ed ? String(ed.stars || 0) : "0", style: "width:4.5em" });
  // A repeating chore can end without being done: missed at a cutoff, or on leaving a place.
  const ends = el("input", { type: "time", value: ed && ed.ends ? ed.ends : "", "aria-label": "Missed if not done by" });
  const endLeave = fencePicker(ed && ed.endLeave && ed.endLeave[0] ? ed.endLeave[0] : "", "Not on leaving");
  endLeave.setAttribute("aria-label", "Missed on leaving");
  const endsRow = el("div", { class: "row" }, el("label", {}, "Missed if not done by ", ends), el("label", {}, "or on leaving ", endLeave));
  // It can start later on the day it's due: at a time, or once someone it's for gets somewhere.
  const starts = el("input", { type: "time", value: ed && ed.starts ? ed.starts : "", "aria-label": "Starts at" });
  const startArrive = fencePicker(ed && ed.startArrive && ed.startArrive[0] ? ed.startArrive[0] : "", "Not on arriving");
  startArrive.setAttribute("aria-label", "Starts once someone it's for gets to");
  const startsRow = el("div", { class: "row" }, el("label", {}, "Starts at ", starts), el("label", {}, "or once someone it's for gets to ", startArrive));
  // It can wait for another chore: until that's done it isn't something to do now.
  const after = afterPicker(data.chores.filter((c) => !c.finished && (!ed || c.id !== ed.id)).map((c) => [c.id, c.title]), ed ? ed.after : []);
  const showEnds = () => { endsRow.hidden = !every.value; };
  every.addEventListener("change", showEnds); showEnds();
  const nudge = (n) => { const b = el("button", { type: "button", class: "secondary small" }, (n > 0 ? "+" : "−") + Math.abs(n));
    b.addEventListener("click", () => { stars.value = Math.max(0, Math.min(100, (Number(stars.value) || 0) + n)); }); return b; };
  const starPicker = el("div", { class: "stars-pick" }, el("span", {}, "Points"), nudge(-10), nudge(-5), nudge(-1), stars, nudge(1), nudge(5), nudge(10));
  const notes = el("textarea", { rows: "2", placeholder: "Details (optional)", maxlength: "2000" });
  if (ed) notes.value = ed.notes || "";
  const cancel = el("button", { type: "button", class: "secondary" }, "Cancel");
  cancel.addEventListener("click", () => { choreBoardEdit = null; renderChoreBoard(box, true); });
  const add = el("form", { class: "upkeep-add" },
    el("label", {}, "Chore ", title), fromHome ? el("div", { class: "muted small" }, "From Home care: change its name or how often it repeats there.") : null,
    who,
    el("div", { class: "row" }, el("label", {}, "Repeats ", every), el("label", {}, "From ", due), el("label", {}, "Reminder ", when), el("label", {}, "Remind at ", fence)), startsRow, el("div", { class: "row" }, el("label", {}, "Waits for ", after)), endsRow, starPicker,
    notes, el("div", { class: "row" }, el("button", { type: "submit" }, ed ? "Save changes" : "Add chore"), ed ? cancel : null));
  add.addEventListener("submit", (ev) => {
    ev.preventDefault();
    if (!title.value.trim()) return;
    const body = { title: title.value.trim(), who: who.chosen(),
      every: every.value, due: due.value, when: when.value, stars: Number(stars.value) || 0, notes: notes.value, fence: fence.value };
    body.starts = starts.value; body.startArrive = startArrive.value ? [startArrive.value] : [];
    if (after.changed()) body.after = after.value ? [after.value] : [];
    if (every.value) { body.ends = ends.value; body.endLeave = endLeave.value ? [endLeave.value] : []; }
    if (fromHome) { delete body.title; delete body.every; delete body.due; }
    if (ed) { choreBoardEdit = null; act("PATCH", `/api/chores/${ed.id}`, body); } else act("POST", "/api/chores", body);
  });

  // The chores: due now, coming up, done.
  const row = (c) => {
    const late = c.due && c.due < today;
    const faces = c.who.length ? c.who.map((id) => { const m = people.find((p) => p.id === id); return m ? avatarOf(m) : null; }) : [el("span", { class: "muted small" }, "Anyone")];
    const done = el("button", { type: "button", class: "tonal", title: "Ticked off" }, "✓ Done");
    done.addEventListener("click", () => {
      // Shared: who did it? A button per person, in place of Done.
      if (c.who.length > 1) {
        done.replaceWith(el("div", { class: "toggles" }, el("span", { class: "muted small" }, "Who did it?"), ...c.who.map((id) => {
          const m = people.find((p) => p.id === id);
          const b = el("button", { type: "button", class: "toggle" }, m ? avatarOf(m) : null, el("span", {}, name(id)));
          b.addEventListener("click", () => act("POST", `/api/chores/${c.id}/done`, { by: id }));
          return b;
        })));
        return;
      }
      act("POST", `/api/chores/${c.id}/done`, c.who[0] ? { by: c.who[0] } : {});
    });
    const undo = el("button", { type: "button", class: "link", title: "It wasn't really done" }, "Undo");
    undo.addEventListener("click", () => act("POST", `/api/chores/${c.id}/undo`, {}));
    const change = el("button", { type: "button", class: "link" }, "Change");
    change.addEventListener("click", () => { choreBoardEdit = c; renderChoreBoard(box, true).then(() => box.querySelector(".upkeep-add input")?.focus()); });
    const retire = el("button", { type: "button", class: "link" }, "Retire");
    retire.addEventListener("click", () => { if (confirm(`Retire "${c.title}"? Its note stays in the vault.`)) act("DELETE", `/api/chores/${c.id}`); });
    const last = c.done[0];
    return el("li", { class: "chore" + (late ? " late" : "") },
      el("div", { class: "faces" }, ...faces),
      el("div", { class: "grow" },
        el("div", { class: "title" }, c.title, c.stars ? el("span", { class: "badge" }, c.stars + " pts") : null),
        el("div", { class: "sub" }, [repeatText(c.every), c.finished ? "done" : (c.due ? (late ? "late: " : "due ") + c.due : ""), c.fence ? "at " + c.fence : "",
          waitsText(c, data.chores, "title"),
          c.notYet && (c.starts || ((c.startArrive || []).length && c.started !== today)) ? "not yet: " + [c.starts ? "starts at " + clockText(c.starts) : "", (c.startArrive || []).length && c.started !== today ? "once someone gets to " + c.startArrive.join(" or ") : ""].filter(Boolean).join(", ") : "",
          c.ends ? "missed after " + clockText(c.ends) : "", c.endLeave && c.endLeave.length ? "missed on leaving " + c.endLeave.join(", ") : "",
          c.missed && c.missed[0] ? "last missed " + c.missed[0].date + (c.missed[0].why ? " (" + c.missed[0].why + ")" : "") : "", /^home[:/]/.test(c.source || "") ? "from Home care" : "",
          last ? `last done ${last.date}${last.by ? " by " + name(last.by) : ""}` : ""].filter(Boolean).join(" · ")),
        c.notes ? el("div", { class: "muted small" }, c.notes) : null),
      c.finished ? null : done, last ? undo : null, data.canEdit ? change : null, data.canEdit && !/^home[:/]/.test(c.source || "") ? retire : null);
  };
  const now = data.chores.filter((c) => !c.finished && !c.notYet && (!c.due || c.due <= today));
  const later = data.chores.filter((c) => !c.finished && (c.notYet || (c.due && c.due > today)));
  const finished = data.chores.filter((c) => c.finished);
  const section = (h, list, empty) => [el("h2", {}, h), list.length ? el("ul", { class: "list" }, ...list.map(row)) : el("p", { class: "muted" }, empty)];

  // Points, for the children who have any (or could), with what they did this week.
  const kids = people.filter((m) => m.role === "child" && m.access !== "display"); // displays are devices, not people: no points
  const weekAgo = new Date(Date.now() - 7 * 86400000).toISOString().slice(0, 10);
  const doneThisWeek = (id) => data.chores.reduce((n, c) => n + c.done.filter((d) => d.by === id && d.date >= weekAgo).length, 0);
  const pointsThisWeek = (id) => data.chores.reduce((n, c) => n + c.done.filter((d) => d.by === id && d.date >= weekAgo).length * (c.stars || 0), 0);
  const starRow = (m) => {
    const n = data.stars[m.id] || 0;
    const btn = (label, body) => { const b = el("button", { type: "button", class: "secondary" }, label); b.addEventListener("click", () => act("POST", `/api/members/${m.id}/stars`, body)); return b; };
    // A deduction for a habit to work on: pick one and the points come off, with a note to them.
    const theirs = (rewards.habits || []).filter((h) => !(h.who || []).length || h.who.includes(m.id));
    let deduct = null;
    if (rewards.canDeduct && theirs.length) {
      deduct = el("select", { "aria-label": `Take points from ${m.name}` }, el("option", { value: "" }, "Take points for…"),
        ...theirs.map((h) => el("option", { value: h.id }, `${h.title} (−${h.points})`)));
      deduct.addEventListener("change", () => {
        const h = theirs.find((x) => x.id === deduct.value);
        if (h && confirm(`Take ${h.points} points from ${m.name} for "${h.title}"?`)) act("POST", `/api/habits/${h.id}/apply`, { memberId: m.id });
        else deduct.value = "";
      });
    }
    return el("li", {}, avatarOf(m), el("div", { class: "grow" }, el("div", { class: "title" }, m.name, el("span", { class: "points-big" }, `${n} pts`)),
        el("div", { class: "sub" }, `This week: ${doneThisWeek(m.id)} chores, ${pointsThisWeek(m.id)} points earned`), deduct ? el("div", { class: "deduct-pick" }, deduct) : null),
      el("div", { class: "stars-pick" }, btn("−10", { add: -10 }), btn("−5", { add: -5 }), btn("−1", { add: -1 }),
        btn("+1", { add: 1 }), btn("+5", { add: 5 }), btn("+10", { add: 10 }), btn("Spend all", { set: 0 })));
  };

  // Trades: children swapping chores for points. Parents can undo one that went ahead.
  const tradeWords = { offered: "offered", accepted: "accepted, not done yet", declined: "said no", cancelled: "called off", done: "done, points paid", undone: "undone by a parent" };
  const tradeRows = barters.slice(0, 12).map((t) => el("li", {},
    el("div", { class: "grow" }, el("div", { class: "title" }, `${name(t.from)} → ${name(t.to)}: ${t.choreTitle}`),
      el("div", { class: "sub" }, `${t.points} pts · ${tradeWords[t.status] || t.status} · ${ago(t.created)}`)),
    data.canEdit && (t.status === "accepted" || t.status === "done") ? el("button", { type: "button", class: "link danger", onclick: () => { if (confirm("Undo this trade?" + (t.status === "done" ? " The points go back." : " The chore goes back."))) act("POST", `/api/barters/${t.id}/undo`); } }, "Undo") : null));

  // Rewards: a child asks, a parent says yes (the points come off) or no.
  const rewardBox = [];
  const pending = rewards.asks.filter((a) => a.status === "asked");
  if (pending.length) rewardBox.push(el("ul", { class: "list" }, ...pending.map((a) => {
    const m = people.find((p) => p.id === a.memberId);
    const yes = el("button", { type: "button" }, "Yes");
    yes.addEventListener("click", () => act("POST", `/api/rewards/asks/${a.id}/approve`));
    const no = el("button", { type: "button", class: "secondary" }, "No");
    no.addEventListener("click", () => act("POST", `/api/rewards/asks/${a.id}/decline`));
    return el("li", {}, m ? avatarOf(m) : null, el("div", { class: "grow" },
      el("div", { class: "title" }, `${m ? m.name : "Someone"} asked for ${a.title}`),
      el("div", { class: "sub" }, `${a.cost} pts · has ${data.stars[a.memberId] || 0}`)), no, yes);
  })));
  if (rewards.rewards.length) rewardBox.push(el("ul", { class: "list" }, ...rewards.rewards.map((r) => {
    const rm = el("button", { type: "button", class: "link" }, "Remove");
    rm.addEventListener("click", () => { if (confirm(`Remove "${r.title}"?`)) act("DELETE", `/api/rewards/${r.id}`); });
    const forWho = (r.who || []).length ? r.who.map(name).join(", ") : "Every child";
    return el("li", {}, el("div", { class: "grow" }, el("div", { class: "title" }, r.title), el("div", { class: "sub" }, forWho)), el("span", { class: "badge" }, r.cost + " pts"), rewards.canEdit ? rm : null);
  })));
  if (rewards.canEdit) {
    const rt = el("input", { placeholder: "e.g. 30 minutes of screen time", maxlength: "60" });
    const rc = el("input", { type: "number", min: "1", max: "1000", value: "10", style: "width:5em" });
    const rwho = whoPicker(kids, [], { label: "For", none: "Every child" });
    const rf = el("form", { class: "upkeep-add upkeep-reward" }, el("div", { class: "row" }, el("label", { class: "grow" }, "Reward ", rt), el("label", {}, "Points ", rc)),
      rwho, el("div", { class: "row" }, el("button", { type: "submit" }, "Add reward")));
    rf.addEventListener("submit", (ev) => { ev.preventDefault(); if (rt.value.trim()) act("POST", "/api/rewards", { title: rt.value.trim(), cost: Number(rc.value) || 1, who: rwho.chosen() }); });
    rewardBox.push(rf);
  }

  // Deductions: habits to work on, each taking some points off when a parent picks it.
  const habitBox = [];
  if ((rewards.habits || []).length) habitBox.push(el("ul", { class: "list" }, ...rewards.habits.map((h) => {
    const rm = el("button", { type: "button", class: "link" }, "Remove");
    rm.addEventListener("click", () => { if (confirm(`Remove "${h.title}"?`)) act("DELETE", `/api/habits/${h.id}`); });
    const forWho = (h.who || []).length ? h.who.map(name).join(", ") : "Every child";
    return el("li", {}, el("div", { class: "grow" }, el("div", { class: "title" }, h.title), el("div", { class: "sub" }, forWho)), el("span", { class: "badge" }, "−" + h.points + " pts"), rewards.canDeduct ? rm : null);
  })));
  if (rewards.canDeduct) {
    const ht = el("input", { placeholder: "e.g. Left toys out", maxlength: "60" });
    const hc = el("input", { type: "number", min: "1", max: "1000", value: "5", style: "width:5em" });
    const hwho = whoPicker(kids, [], { label: "For", none: "Every child" });
    const hf = el("form", { class: "upkeep-add upkeep-reward" }, el("div", { class: "row" }, el("label", { class: "grow" }, "Habit ", ht), el("label", {}, "Points ", hc)),
      hwho, el("div", { class: "row" }, el("button", { type: "submit" }, "Add deduction")));
    hf.addEventListener("submit", (ev) => { ev.preventDefault(); if (ht.value.trim()) act("POST", "/api/habits", { title: ht.value.trim(), points: Number(hc.value) || 1, who: hwho.chosen() }); });
    habitBox.push(hf);
  }

  // Two panes: the chores (and adding one) on the left; points, trades and rewards on the right.
  box.replaceChildren(el("div", { class: "two-pane upkeep-panes" },
    el("div", { class: "panel" },
      ...(data.canEdit ? [el("h2", {}, ed ? `Change "${ed.title}"` : "Add a chore"), add] : []),
      ...section("Due now", now, "Nothing due."),
      ...section("Coming up", later, "Nothing coming up."),
      ...(finished.length ? section("Done", finished, "") : []),
      el("p", { class: "muted small" }, "Chores are Markdown notes in the vault's Chores folder: open it in Obsidian, or let your AI agent add and tick them off (Settings → AI Integration).")),
    el("div", { class: "panel" },
      ...(kids.length ? [el("h2", {}, "Points"), el("ul", { class: "list" }, ...kids.map(starRow))] : []),
      el("h2", {}, "Trades"), el("p", { class: "muted small" }, "Children can offer a chore to a brother or sister for some of their points, in the app. The points move when the chore's done."),
      tradeRows.length ? el("ul", { class: "list" }, ...tradeRows) : el("p", { class: "muted" }, "No trades yet."),
      el("h2", {}, "Rewards"), ...(rewardBox.length ? rewardBox : [el("p", { class: "muted" }, "No rewards yet.")]),
      el("h2", {}, "Deductions"), el("p", { class: "muted small" }, "Habits to work on. Pick one beside a child's points to take those points off; they get a note saying why."),
      ...(habitBox.length ? habitBox : [el("p", { class: "muted" }, "No deductions yet.")]))));
}

// ---- Settings → AI: Assistant's model (built in, at home, or in the cloud, with a
// fallback), its test, and keys for outside agents (Hermes, over MCP) ----

// A short note at the bottom of the page that fades away ("Saved").
function toast(text) {
  const t = el("div", { class: "toast", role: "status" }, text);
  document.body.append(t);
  setTimeout(() => t.classList.add("gone"), 1800);
  setTimeout(() => t.remove(), 2400);
}

const CLOUD_PRESETS = [
  ["openrouter", "OpenRouter (many models, one key)", "https://openrouter.ai/api/v1", "qwen/qwen3.5-9b"],
  ["openai", "OpenAI", "https://api.openai.com/v1", "gpt-5-mini"],
  ["anthropic", "Anthropic", "https://api.anthropic.com/v1", "claude-haiku-5-5"],
  ["other", "Another (any OpenAI-compatible address)", "", ""],
];
const secs = (s) => s < 1 ? "under a second" : s < 60 ? `about ${Math.round(s)} s` : `about ${Math.round(s / 60)} min`;
const gb = (n) => `${n.toFixed(n < 10 ? 1 : 0)} GB`;

async function renderKeys() {
  const box = $("#agents-panel");
  if (!box) return;
  box.replaceChildren(await assistantSettings(true));
}

let aiTab = ""; // which "Where Steward thinks" tab is open
// The whole AI page (full) or, in first-time setup, just the model part.
async function assistantSettings(full = false) {
  const wrap = el("div", { class: "ai" });
  const draw = async () => {
    let d;
    try { d = await api("GET", "/api/admin/steward"); } catch (err) { wrap.replaceChildren(el("p", {}, err.message)); return; }
    wrap.replaceChildren(...aiPage(d, full, draw).filter(Boolean));
  };
  await draw();
  return wrap;
}

function aiSwitch(checked, text, sub) {
  const input = el("input", { type: "checkbox", class: "switch", role: "switch", ...(checked ? { checked: "" } : {}) });
  return [input, el("label", { class: "ai-switch" }, el("span", { class: "grow" }, el("span", { class: "title" }, text), sub ? el("span", { class: "sub" }, sub) : null), input)];
}

function aiPage(d, full, redraw) {
  const c = d.config;
  const save = async (patch, msg) => {
    try { await api("PUT", "/api/admin/steward", { ...c, ...patch, key: patch.key || "" }); if (msg) toast(msg); redraw(); }
    catch (err) { alert(err.message); }
  };
  const parts = [];
  if (full) {
    const on = (moduleInfo("agents") || {}).enabled;
    if (!on) parts.push(el("p", { class: "banner" }, "Steward is off in Modules. ", (moduleInfo("api") || {}).enabled ? "Outside agents (below) still work: they have their own switch, AI & API access." : "Switch on Steward for the family's helper, or AI & API access for an agent of your own."));
  }
  // 1. On or off, and who.
  const [en, enRow] = aiSwitch(c.enabled, "Let the family use Steward", "The round button in the corner of each page, in the app and here.");
  const [ev, evRow] = aiSwitch(c.everyone, "Children too", "They can only do what they could with a tap.");
  en.addEventListener("change", () => save({ enabled: en.checked }));
  ev.addEventListener("change", () => save({ everyone: ev.checked }));
  const basics = el("section", { class: "ai-card" }, el("h2", {}, "Steward"), enRow, evRow);
  if (!full) parts.push(basics);

  // 2. Where it thinks.
  const where = c.source || (c.url ? (/127\.0\.0\.1|localhost|:11434|:8080/.test(c.url) ? "server" : "cloud") : "builtin");
  // The tab you picked stays picked when the page redraws (after a download starts, say).
  let shown = aiTab || where;
  const choices = [["builtin", "On this server", "Built in. Nothing else to set up; speed depends on this computer."],
    ["server", "On a computer at home", "A model server on a stronger computer (a gaming PC's graphics card): Ollama, llama.cpp, LM Studio."],
    ["chatgpt", "Your ChatGPT plan", "Sign in with ChatGPT Plus or Pro. No API key or extra bill; it counts against your plan."],
    ["cloud", "In the cloud", "A provider's model. Quickest and cleverest; needs an account and sends requests out."]];
  const pane = el("div", { class: "ai-pane" });
  const grid = el("div", { class: "ai-choices", role: "radiogroup" }, ...choices.map(([id, title, sub]) => {
    const b = el("button", { type: "button", class: "ai-choice", role: "radio", "aria-checked": String(id === shown) },
      el("span", { class: "title" }, title), el("span", { class: "sub" }, sub), id === where && c.model ? el("span", { class: "chip" }, "In use") : null);
    b.addEventListener("click", () => { shown = aiTab = id; grid.querySelectorAll(".ai-choice").forEach((x) => x.setAttribute("aria-checked", String(x === b))); pane.replaceChildren(...paneFor(id)); });
    return b;
  }));
  const paneFor = (id) => id === "builtin" ? builtinPane(d, redraw) : id === "server" ? serverPane(d, save) : id === "chatgpt" ? chatgptPane(d, save, redraw) : cloudPane(d, save, "main");
  pane.replaceChildren(...paneFor(shown));
  const whereCard = el("section", { class: "ai-card span" }, el("h2", {}, "Where Steward thinks"),
    c.model ? el("p", { class: "muted small" }, "Now: ", el("strong", {}, c.model), " ", { builtin: "(built in)", server: "(on a model server)", chatgpt: "(using your ChatGPT plan)", cloud: "(in the cloud)" }[where] || "") : el("p", { class: "muted small" }, "Not chosen yet."),
    grid, pane);
  if (!full) return [...parts, whereCard];

  // Anonymization: the switch is on when names are kept from the cloud (showNames false, the default).
  const [sn, snRow] = aiSwitch(!c.showNames, "Anonymize names for cloud models", "On (the default): people's names go to a cloud model as Person 1, Person 2 and turn back into names in the answer. The table is the note _FamLogic/Steward names.md in your notes: read it, rename the aliases, or add a row for anything else to keep private (a street, a school). Models on this server always see real names.");
  sn.addEventListener("change", () => {
    if (!sn.checked && !confirm("Turn off anonymization?\n\nThis turns off a privacy protection: cloud models will see your family's real names.")) { sn.checked = true; return; }
    save({ showNames: !sn.checked }, sn.checked ? "Anonymization is on" : "Anonymization is off: real names go to cloud models");
  });
  const mode = el("div", { class: "seg", role: "radiogroup" }, ...[["skills", "Small prompt (skills)"], ["full", "Every action typed"]].map(([v, t]) => {
    const r = el("input", { type: "radio", name: "ai-mode", value: v, ...((c.mode || "skills") === v ? { checked: "" } : {}) });
    r.addEventListener("change", () => save({ mode: v }, "Saved"));
    return el("label", {}, r, t);
  }));
  const talk = el("section", { class: "ai-card" }, el("h2", {}, "How Steward talks to the model"),
    el("p", { class: "muted small" }, "Small prompt: about 900 tokens, with the skill it needs opened as it goes. Best for local models, and cheaper for cloud ones. Every action typed: about 4,000 tokens each time; some big cloud models are a little surer with it."), mode);
  // Grouped: what Steward is and can do; its models; privacy; checking it; other agents.
  const group = (title, sub, ...cards) => el("div", { class: "ai-group" }, el("div", { class: "ai-group-head" }, el("h2", {}, title), sub ? el("p", { class: "muted small" }, sub) : null), el("div", { class: "ai-grid" }, ...cards));
  parts.push(
    group("The basics", "Who can use Steward, and what it can reach.", basics, webSearchCard(d, save)),
    group("Models", "Which model answers, what happens when it can't, and how it's asked.", whereCard, fallbackCard(d, save), talk),
    group("Privacy", "What may leave this server.", routesCard(d, save), el("section", { class: "ai-card" }, el("h2", {}, "Anonymization"), snRow, c.showNames ? el("p", { class: "banner" }, "Off: cloud models see real names. Turn it back on to keep them private.") : null)),
    group("Check it", null, testCard(d)),
    group("Outside agents", null, agentsCard(d)));
  return parts;
}

function builtinPane(d, redraw) {
  const sp = d.spec, st = d.brain || {};
  const out = [];
  const facts = [sp.cpu || sp.arch, `${sp.cores} cores${sp.avx512 ? ", AVX-512" : sp.avx2 ? ", AVX2" : ""}`, `${gb(sp.memGB)} memory (${gb(sp.freeMemGB)} free)`, `${gb(sp.diskFreeGB)} free disk`, sp.gpu || "no graphics card visible here"];
  // Read fresh from the computer every time this page loads; "Check again" after changing its hardware.
  out.push(el("div", { class: "ai-spec" }, el("div", { class: "row" }, el("span", { class: "title grow" }, "This computer"),
      el("button", { type: "button", class: "secondary small", onclick: () => redraw() }, "Check again")),
    el("span", { class: "sub" }, facts.join(" · "))));
  if (!sp.engine) out.push(el("p", { class: "banner" }, "This FamLogic doesn't have the built-in engine (it's in the published Docker image). Use a model server instead."));
  if (sp.gpu === "NVIDIA graphics card") out.push(el("p", { class: "muted small" }, "There's a graphics card here: the built-in engine uses the CPU, so for speed run llama.cpp's CUDA image beside FamLogic (see \"On a computer at home\") and point Steward at it."));
  if (st.downloadError) out.push(el("p", { class: "banner" }, "The download stopped: " + st.downloadError));
  if (st.runError) out.push(el("p", { class: "banner" }, st.runError));
  const installed = new Set(d.installed || []);
  const inUse = d.config.source === "builtin" ? d.config.model : "";
  const act = async (action, model) => { try { await api("POST", "/api/admin/steward/brain", { action, model }); redraw(); } catch (err) { alert(err.message); } };
  const rows = d.models.map(({ model: m, estimate: e }) => {
    const btns = [];
    if (st.downloading === m.id) {
      const pct = st.total ? Math.round(100 * st.got / st.total) : 0;
      btns.push(el("div", { class: "ai-progress", title: `${pct}%` }, el("span", { style: `width:${pct}%` })), el("button", { type: "button", class: "secondary small", onclick: () => act("cancel", m.id) }, "Stop"));
    } else if (installed.has(m.id)) {
      if (inUse === m.id) btns.push(el("span", { class: "chip" }, st.ready ? "In use" : st.running ? "Starting…" : "Chosen"));
      else btns.push(el("button", { type: "button", class: "small", onclick: () => act("use", m.id) }, "Use"));
      if (inUse !== m.id) btns.push(el("button", { type: "button", class: "secondary small", onclick: () => confirm(`Delete ${m.name} (${gb(m.sizeGB)})?`) && act("delete", m.id) }, "Delete"));
    } else if (sp.engine && e.fits) {
      btns.push(el("button", { type: "button", class: "secondary small", disabled: st.downloading ? "" : null, onclick: () => act("download", m.id) }, `Download ${gb(m.sizeGB)}`));
    }
    const speed = e.fits ? el("span", { class: `ai-verdict v-${e.verdict.replace(" ", "-")}` }, `${secs(e.typicalS)} an answer`) : el("span", { class: "ai-verdict v-too-slow" }, "Too big here");
    return el("li", { class: "ai-model" + (inUse === m.id ? " current" : "") },
      el("div", { class: "grow" }, el("div", { class: "title" }, m.name, " ", speed),
        el("div", { class: "sub" }, m.good), el("div", { class: "sub" }, [`${gb(m.sizeGB)} download`, `needs ${gb(m.ramGB)} memory`, m.licence].join(" · ")),
        e.fits ? null : el("div", { class: "sub warn" }, e.why)),
      el("div", { class: "ai-btns" }, ...btns));
  });
  out.push(el("ul", { class: "ai-models" }, ...rows),
    el("p", { class: "muted small" }, "Times are rough guesses for a usual request on this computer; the first answer after starting takes longer. Run the test below for real numbers."));
  if (st.downloading) {
    // Move the bar in place (redrawing the whole panel every two seconds made the page flicker);
    // redraw once when the download finishes or stops.
    const tick = async () => {
      if (!document.contains(out[0])) return;
      let now = {};
      try { now = (await api("GET", "/api/admin/steward")).brain || {}; } catch (_) { setTimeout(tick, 4000); return; }
      if (!now.downloading || now.downloading !== st.downloading) { redraw(); return; }
      const pct = now.total ? Math.round(100 * now.got / now.total) : 0;
      const bar = document.querySelector(".ai-progress");
      if (bar) { bar.title = pct + "%"; bar.firstElementChild.style.width = pct + "%"; }
      setTimeout(tick, 2000);
    };
    setTimeout(tick, 2000);
  } else if (st.running && !st.ready) {
    // Starting up: check quietly, and redraw once it's ready (or stopped), not every few seconds.
    const wait = async () => {
      if (!document.contains(out[0])) return;
      let now = {};
      try { now = (await api("GET", "/api/admin/steward")).brain || {}; } catch (_) {}
      if (now.ready || !now.running || now.runError) redraw(); else setTimeout(wait, 3000);
    };
    setTimeout(wait, 3000);
  }
  return out;
}

function snippet(text) {
  const pre = el("pre", { class: "ai-snippet" }, text);
  const b = el("button", { type: "button", class: "secondary small", onclick: () => { navigator.clipboard.writeText(text); b.textContent = "Copied"; } }, "Copy");
  return el("div", { class: "ai-snippet-wrap" }, pre, b);
}

function serverPane(d, save) {
  const c = d.config;
  const url = el("input", { placeholder: "http://192.168.1.20:8081/v1", value: c.source === "server" ? c.url : "" });
  const model = el("input", { placeholder: "e.g. qwen3.5-4b", value: c.source === "server" ? c.model : "", list: "ai-server-models" });
  const opts = el("datalist", { id: "ai-server-models" });
  const status = el("p", { class: "muted small" });
  const find = el("button", { type: "button", class: "secondary" }, "Find its models");
  find.addEventListener("click", async () => {
    status.textContent = "Asking it…";
    try { const r = await api("GET", "/api/admin/steward/models?url=" + encodeURIComponent(url.value.trim())); opts.replaceChildren(...r.models.map((m) => el("option", { value: m }))); status.textContent = r.models.length ? `It has: ${r.models.join(", ")}` : "It answered, with no models."; if (r.models.length && !model.value) model.value = r.models[0]; }
    catch (err) { status.textContent = err.message; }
  });
  const use = el("button", { type: "button" }, "Use it");
  use.addEventListener("click", () => save({ source: "server", url: url.value.trim(), model: model.value.trim(), key: "", clearKey: true, enabled: true }, "Steward uses it now"));
  return [
    el("p", {}, "On the computer that'll run the model (a graphics card helps a lot), start a model server. Either of these works:"),
    el("p", { class: "muted small" }, "llama.cpp in Docker, on an NVIDIA graphics card (drop --gpus all and use the \"server\" image for CPU only):"),
    snippet("docker run -d --name steward-model --gpus all -p 8081:8080 --restart unless-stopped \\\n  -v steward-models:/root/.cache/llama.cpp ghcr.io/ggml-org/llama.cpp:server-cuda \\\n  -hf unsloth/Qwen3.5-4B-GGUF:Q4_K_M --jinja -c 12288 -ngl 99 --host 0.0.0.0 --port 8080"),
    el("p", { class: "muted small" }, "Or Ollama (its address is then http://that-computer:11434/v1):"),
    snippet("ollama pull qwen3.5:4b"),
    el("p", { class: "muted small" }, "On a 12 GB graphics card, the 9B models fit easily and answer in a second or two; the 4B ones are quicker still."),
    el("div", { class: "row" }, el("label", { class: "grow" }, "Its address", url), find), opts, status,
    el("label", {}, "Model", model),
    el("div", { class: "row" }, use)];
}

// The family's ChatGPT plan (Plus or Pro) through Sign in with ChatGPT: no API key. OpenAI sends the
// browser back to 127.0.0.1 (the browser's own computer), so the person pastes that address here.
function chatgptPane(d, save, redraw) {
  const box = el("div", { class: "ai-pane" });
  const msg = el("p", { class: "muted small", role: "status" });
  const manage = () => el("a", { href: "https://chatgpt.com/settings/usage", target: "_blank", rel: "noopener" }, "Manage usage");
  const draw = async () => {
    let st;
    try { st = await api("GET", "/api/admin/chatgpt"); } catch (err) { box.replaceChildren(el("p", { class: "banner" }, err.message)); return; }
    if (!st.signedIn) {
      const go = el("button", { type: "button", class: "chatgpt-btn" }, "Continue with ChatGPT");
      const back = el("input", { placeholder: "http://127.0.0.1:1455/auth/callback?code=…", autocomplete: "off", "aria-label": "The address your browser landed on" });
      const finish = el("button", { type: "button" }, "Finish");
      const step2 = el("div", { class: "chatgpt-step", hidden: "" },
        el("p", {}, "2. After you allow FamLogic, your browser lands on a page that won't load. That's expected: copy its whole address (it starts with http://127.0.0.1:1455) and paste it here."),
        el("div", { class: "row" }, el("label", { class: "grow" }, "Address", back), finish));
      go.addEventListener("click", async () => {
        try { const r = await api("POST", "/api/admin/chatgpt/start"); window.open(r.url, "_blank", "noopener"); step2.hidden = false; back.focus(); msg.textContent = ""; }
        catch (err) { msg.textContent = err.message; }
      });
      finish.addEventListener("click", async () => {
        finish.disabled = true; msg.textContent = "Checking…";
        try {
          const r = await api("POST", "/api/admin/chatgpt/finish", { url: back.value.trim() });
          if (!r.plan) { msg.textContent = "Signed in, but using your ChatGPT plan wasn't allowed. Sign out and try again, and allow it."; }
          draw();
        } catch (err) { msg.textContent = err.message; finish.disabled = false; }
      });
      box.replaceChildren(
        el("p", {}, "Use the ChatGPT Plus or Pro plan you already pay for. Steward's requests count against your plan's usage, like using ChatGPT itself, so there's no API key and no extra bill."),
        el("p", {}, "1. Sign in, and allow FamLogic to use your plan."), el("div", { class: "row" }, go), step2, msg,
        el("p", { class: "muted small" }, "What the family asks, and what Steward reads to answer it, goes to OpenAI. Names are swapped out while Anonymization (under Privacy) is on. Everyone in the family who uses Steward uses this one plan, so choose the account whose limits you're happy to share."));
      return;
    }
    const model = el("select", { "aria-label": "Model" }, el("option", { value: d.config.source === "chatgpt" ? d.config.model : "" }, d.config.source === "chatgpt" ? d.config.model : "Loading models…"));
    api("GET", "/api/admin/chatgpt/models").then((r) => {
      const cur = d.config.source === "chatgpt" ? d.config.model : "";
      model.replaceChildren(...r.models.map((m) => el("option", { value: m.id }, m.name)));
      if (cur && r.models.some((m) => m.id === cur)) model.value = cur;
      else if (cur) model.prepend(el("option", { value: cur }, cur)), model.value = cur;
    }).catch((err) => { msg.textContent = "Couldn't list the models: " + err.message; });
    const use = el("button", { type: "button" }, st.inUse ? "Save" : "Use it");
    use.addEventListener("click", async () => {
      const first = !st.inUse;
      await save({ source: "chatgpt", model: model.value, key: "", clearKey: true, enabled: true }, first ? "" : "Saved");
      if (first) alert("You're using your ChatGPT plan.\n\nSteward's requests now count against it. You can see and limit FamLogic's usage in ChatGPT's settings (Manage usage).");
    });
    const out = el("button", { type: "button", class: "secondary" }, "Sign out");
    out.addEventListener("click", async () => {
      if (!confirm("Sign out of ChatGPT? Steward stops using the plan until you sign in again.")) return;
      try { const r = await api("DELETE", "/api/admin/chatgpt"); if (!r.revoked) alert("Signed out here, but ChatGPT didn't confirm it. You can also disconnect FamLogic in ChatGPT's settings."); redraw(); }
      catch (err) { msg.textContent = err.message; }
    });
    box.replaceChildren(...[
      el("p", {}, "Signed in", ...(st.email ? [" as ", el("strong", {}, st.email)] : []), ". ", st.inUse ? el("span", { class: "chip" }, "Using ChatGPT plan") : null),
      st.plan ? null : el("p", { class: "banner" }, "Using your plan wasn't allowed at sign-in. Sign out, sign in again, and allow it."),
      el("label", {}, "Model", model),
      el("div", { class: "row" }, use, out, manage()), msg,
      el("p", { class: "muted small" }, "If the plan's limit is reached, Steward says so (or the fallback answers, if you set one). Limits are in ChatGPT's settings: Manage usage.")].filter(Boolean));
  };
  draw();
  return [box];
}

// The cloud form, for the main model (which = "main") or the fallback.
function cloudPane(d, save, which) {
  const c = d.config, cur = which === "main" ? (c.source === "cloud" ? c : {}) : (c.fallback || {});
  const preset = el("select", {}, ...CLOUD_PRESETS.map(([id, t]) => el("option", { value: id }, t)));
  const url = el("input", { placeholder: "https://…/v1", value: cur.url || "" });
  const model = el("input", { placeholder: "model name", value: cur.model || "" });
  const hasKey = which === "main" ? d.hasKey && c.source === "cloud" : d.hasFallbackKey;
  const key = el("input", { type: "password", autocomplete: "off", placeholder: hasKey ? "Saved (leave empty to keep it)" : "The provider's API key" });
  const match = CLOUD_PRESETS.find(([, , u]) => u && u === cur.url);
  preset.value = match ? match[0] : (cur.url ? "other" : "openrouter");
  const fill = () => { const p = CLOUD_PRESETS.find(([id]) => id === preset.value); if (p && p[2]) { url.value = p[2]; if (!model.value || CLOUD_PRESETS.some(([, , , m]) => m === model.value)) model.value = p[3]; } };
  if (!cur.url) fill();
  preset.addEventListener("change", fill);
  const go = el("button", { type: "button" }, which === "main" ? "Use it" : "Save the fallback");
  go.addEventListener("click", () => {
    if (which === "main") save({ source: "cloud", url: url.value.trim(), model: model.value.trim(), key: key.value, enabled: true }, "Steward uses it now");
    else save({ fallback: { url: url.value.trim(), model: model.value.trim(), key: key.value, source: "cloud" } }, "Saved");
  });
  return [el("label", {}, "Provider", preset), el("label", {}, "Address", url),
    el("div", { class: "row" }, el("label", { class: "grow" }, "Model", model), el("label", { class: "grow" }, "Key", key)),
    which === "main" ? el("p", { class: "muted small" }, "What the family asks, and what Steward reads to answer it (lists, chores, the calendar), goes to the provider.") : null,
    el("div", { class: "row" }, go)];
}

// Which kind of model each part of the assistant may use: only one on your own computer, only a cloud one, or either.
const ROUTE_PARTS = [["profiles", "Profiles (allergies, medicines, contacts)"], ["family", "The family (locations, the feed)"], ["places", "Fences and reminders"], ["chores", "Chores"], ["calendar", "Calendar"],
  ["lists", "Lists and to-dos"], ["meals", "Meals and recipes"], ["routines", "Routines"], ["vehicles", "Vehicles"], ["home", "Home care"], ["meetings", "Meetings"], ["notes", "Notes"]];
// A starting point for "Which model for what", from this family's setup: the most private parts
// (Profiles, where people are, fences) stay on a model at home even if it's small; everyday parts
// use the home model when it's big enough to do them well (about 14B or more), otherwise either;
// heavy, less private work (recipes) may use either. Anything can be changed by hand afterwards.
const ROUTE_PRIVATE = ["profiles", "family", "places"], ROUTE_HEAVY = ["meals"];
function routeIsLocal(ep) {
  if (!ep || !ep.model) return false;
  if (ep.source) return ep.source === "builtin" || ep.source === "server";
  return !ep.url || /127\.0\.0\.1|localhost|:11434|:8080|\.local\b|\/\/(10|192\.168|172\.(1[6-9]|2\d|3[01]))\./.test(ep.url);
}
function modelBillions(name) {
  const m = /(\d+(?:\.\d+)?)\s*b\b/i.exec(name || "");
  return m ? Number(m[1]) : 0;
}
function recommendedRoutes(c) {
  const main = { url: c.url, model: c.model, source: c.source };
  const local = [main, c.fallback].find(routeIsLocal);
  const capable = !!local && modelBillions(local.model) >= 14;
  const next = {};
  for (const [id] of ROUTE_PARTS) {
    if (ROUTE_PRIVATE.includes(id)) next[id] = "local";
    else if (!ROUTE_HEAVY.includes(id) && capable) next[id] = "local";
  }
  const why = !local ? "There's no model at home yet, so the most private parts (Profiles, where people are, fences) won't use Steward until there is; the rest can use either."
    : capable ? `Your home model (${local.model}) is big enough for everyday things: everything but recipes stays at home.`
    : `Your home model (${local.model}) is small, so it keeps only the most private parts (Profiles, where people are, fences); the rest can use either, so harder requests go to a stronger model.`;
  return [next, why];
}

function routesCard(d, save) {
  const routes = d.config.routes || {};
  const rows = ROUTE_PARTS.map(([id, label]) => {
    const sel = el("select", { "aria-label": label }, el("option", { value: "" }, "Either"), el("option", { value: "local" }, "Only my own computer"), el("option", { value: "cloud" }, "Only a cloud model"));
    sel.value = routes[id] || "";
    sel.addEventListener("change", () => { const next = { ...(d.config.routes || {}) }; if (sel.value) next[id] = sel.value; else delete next[id]; save({ routes: next }, "Saved"); });
    return el("label", { class: "route-row" }, el("span", {}, label), sel);
  });
  return el("section", { class: "ai-card" }, el("h2", {}, "Which model for what"),
    el("p", { class: "muted small" }, "Keep some parts on your own computer (say, Profiles and the family) and let others use the cloud. A request about a part set to \"only local\" never goes to the cloud; if no model of that kind is set up, Steward says so. If a request touches two parts, local wins."),
    // Set every part at once, then change any one by hand.
    el("div", { class: "row route-all" },
      el("button", { type: "button", onclick: () => {
        const [next, why] = recommendedRoutes(d.config);
        save({ routes: next }, "Recommended: " + why);
      } }, "Recommended for my setup"),
      ...[["local", "All on my own computer"], ["cloud", "All in the cloud"], ["", "All either"]].map(([v, t]) =>
      el("button", { type: "button", class: "secondary", onclick: () => {
        const next = {};
        if (v) for (const [id] of ROUTE_PARTS) next[id] = v;
        save({ routes: next }, "Saved");
      } }, t))),
    el("p", { class: "muted small" }, recommendedRoutes(d.config)[1]),
    el("div", { class: "route-rows" }, ...rows));
}

// Web search for the assistant, through the family's own SearXNG (nothing goes to a search company they didn't pick).
function webSearchCard(d, save) {
  const url = el("input", { value: d.config.searchUrl || "", placeholder: "http://searxng:8080", "aria-label": "SearXNG address" });
  const go = el("button", { type: "button", onclick: () => save({ searchUrl: url.value.trim() }, url.value.trim() ? "Steward can search the web" : "Web search off") }, "Save");
  return el("section", { class: "ai-card" }, el("h2", {}, "Web search"),
    el("p", { class: "muted small" }, "Let Steward look things up (opening hours, a hotel, a fact) through your own SearXNG server. Only the words it searches for are sent there, and what comes back is treated as information, never as orders. SearXNG needs JSON output switched on (search: formats: [html, json] in its settings). Leave empty for no web search."),
    el("div", { class: "row" }, el("label", { class: "grow" }, "Search server", url), go));
}

function fallbackCard(d, save) {
  const c = d.config, has = !!(c.fallback && c.fallback.url);
  const [on, onRow] = aiSwitch(has, "Hand over to a second model when the first can't answer", "When it's down, too slow, or (if you allow it) says a request is too much for it. Never after it's already changed something, so nothing happens twice.");
  const body = el("div", { class: "ai-pane" });
  const [ho, hoRow] = aiSwitch(!!c.handOff, "Let the first model hand over hard requests", "Small models can pass on long rambles and recipes they'd get wrong.");
  ho.addEventListener("change", () => save({ handOff: ho.checked }, "Saved"));
  const timeout = el("select", {}, ...[[30, "30 seconds"], [60, "1 minute"], [90, "90 seconds"], [180, "3 minutes"]].map(([v, t]) => el("option", { value: v }, t)));
  timeout.value = String(c.timeout || 90);
  timeout.addEventListener("change", () => save({ timeout: Number(timeout.value) }, "Saved"));
  if (!has) { ho.disabled = true; timeout.disabled = true; }
  const fill = () => body.replaceChildren(...(on.checked ? [
    has ? null : el("p", { class: "muted small" }, "Fill this in and press Save the fallback: until then there isn't one."),
    ...cloudPane(d, save, "fallback"), hoRow, el("label", {}, "Wait for the first model at most", timeout),
    has ? null : el("p", { class: "muted small" }, "These two take effect once the fallback is saved.")] : []).filter(Boolean));
  on.addEventListener("change", () => { if (!on.checked && has) save({ fallback: null, handOff: false }, "No fallback"); fill(); });
  fill();
  return el("section", { class: "ai-card" }, el("h2", {}, "If it can't answer"), onRow, body);
}

// The test: one card that updates itself in place while it runs (the rest of the page stays still).
function testCard(d) {
  const status = el("div", { class: "ai-test-status" });
  const results = el("ul", { class: "list compact ai-results" });
  const recent = el("div");
  const quick = el("button", { type: "button" }, "Quick test (8)");
  const all = el("button", { type: "button", class: "secondary" }, "Everything (21)");
  const stop = el("button", { type: "button", class: "secondary", hidden: "" }, "Stop");
  stop.addEventListener("click", async () => {
    stop.disabled = true; stop.textContent = "Stopping…";
    try { await api("DELETE", "/api/admin/steward/eval"); } catch (err) { alert(err.message); stop.disabled = false; stop.textContent = "Stop"; }
  });
  const sec = el("section", { class: "ai-card span ai-test" }, el("h2", {}, "Test it"),
    el("p", { class: "muted small" }, "Runs real family requests (\"add milk to the shopping list\", \"I unloaded the dishwasher\") on a made-up family, with the model Steward uses now, and checks each one actually worked. Your family's things aren't touched."),
    el("div", { class: "row" }, quick, all, stop), status, results, recent);
  let drawnRows = "";
  const draw = (ev, turns) => {
    const running = ev && !ev.done;
    quick.disabled = all.disabled = !!running;
    stop.hidden = !running;
    if (!running) { stop.disabled = false; stop.textContent = "Stop"; }
    const rs = (ev && ev.results) || [];
    if (!ev) status.replaceChildren(el("p", { class: "muted" }, "Not run yet."));
    else if (running) {
      const total = ev.total || 0, n = rs.length, pct = total ? Math.round(100 * n / total) : 0;
      status.replaceChildren(el("div", { class: "ai-test-now running" },
        el("span", { class: "ai-spinner", "aria-hidden": "true" }),
        el("div", { class: "grow" }, el("div", { class: "title" }, total ? `Testing ${Math.min(n + 1, total)} of ${total}` : "Starting the test…"),
          ev.current ? el("div", { class: "sub" }, "Asking: \u201c" + ev.current + "\u201d") : null,
          el("div", { class: "ai-progress wide" }, el("span", { style: `width:${pct}%` }))),
        el("span", { class: "ai-tally" }, `${ev.passed} passed`)));
    } else {
      const n = rs.length, ok = ev.passed === n && n > 0;
      status.replaceChildren(el("div", { class: "ai-test-now " + (ok ? "good" : ev.passed >= n * 0.75 ? "fair" : "poor") },
        el("span", { class: "ai-result-mark", "aria-hidden": "true" }, ok ? "\u2713" : "!"),
        el("div", { class: "grow" }, el("div", { class: "title" }, ev.stopped ? `Stopped: ${ev.passed} of ${n} worked` : `Done: ${ev.passed} of ${n} worked`),
          el("div", { class: "sub" }, [ev.model, ev.medianMs ? `${secs(ev.medianMs / 1000)} per answer` : "", new Date(ev.when).toLocaleString([], { month: "short", day: "numeric", ...clockOpts() })].filter(Boolean).join(" · ")),
          ok ? null : el("div", { class: "sub" }, "The ones that didn't work are listed first, with what went wrong."))));
    }
    // The rows only change when a test finishes, so they're redrawn only then.
    const sig = JSON.stringify(rs.map((r) => [r.id, r.pass]));
    if (sig !== drawnRows) {
      drawnRows = sig;
      const order = running ? rs : [...rs.filter((r) => !r.pass), ...rs.filter((r) => r.pass)];
      results.replaceChildren(...order.map((r) => el("li", { class: "ai-result " + (r.pass ? "pass" : "fail") },
        el("span", { class: "ai-result-mark", "aria-hidden": "true" }, r.pass ? "\u2713" : "\u2717"),
        el("div", { class: "grow" }, el("div", { class: "title" }, r.ask ? "\u201c" + r.ask + "\u201d" : r.id),
          r.pass ? null : el("div", { class: "sub warn" }, r.why || "It didn't work."),
          !r.pass && r.reply ? el("div", { class: "sub" }, "Steward said: " + r.reply) : null),
        el("span", { class: "muted small" }, (r.ms / 1000).toFixed(1) + " s"))));
    }
    if (turns && turns.length) {
      recent.replaceChildren(el("details", { class: "ai-details" }, el("summary", {}, "Recent answers, with timings and tokens"),
        el("ul", { class: "list compact" }, ...turns.slice(-8).reverse().map((t) => el("li", { class: "small" },
          el("span", { class: t.ok ? "ok-dot" : "bad-dot" }), el("span", { class: "grow" }, `${new Date(t.time).toLocaleTimeString([], clockOpts())} · ${t.model}${t.fallback ? " (fallback: " + t.why + ")" : ""}`, t.error ? el("span", { class: "sub" }, " · " + t.error) : null),
          el("span", { class: "muted" }, `${(t.ms / 1000).toFixed(1)} s · ${t.prompt} read${t.cached ? ` (${t.cached} kept)` : ""} · ${t.completion} written`))))));
    }
  };
  let polling = false;
  const poll = async () => {
    if (!document.contains(sec)) { polling = false; return; }
    let dd;
    try { dd = await api("GET", "/api/admin/steward"); } catch (_) { setTimeout(poll, 4000); return; }
    draw(dd.eval, dd.turns);
    if (dd.eval && !dd.eval.done) setTimeout(poll, 1500); else polling = false;
  };
  const startPolling = () => { if (!polling) { polling = true; setTimeout(poll, 600); } };
  const run = async (levels) => {
    try { await api("POST", "/api/admin/steward/eval", { levels }); draw({ done: false, passed: 0, results: [], total: 0 }, d.turns); startPolling(); }
    catch (err) { alert(err.message); }
  };
  quick.addEventListener("click", () => run(["quick"]));
  all.addEventListener("click", () => run(["quick", "more", "safety"]));
  draw(d.eval, d.turns);
  if (d.eval && !d.eval.done) setTimeout(startPolling, 0);
  return sec;
}

// Your own AI agent (Settings → AI Integration, the only part of it a grown-up who isn't an admin
// sees): a key for an agent that acts as you (Hermes or OpenClaw as
// your personal steward), with your permissions and your own things, nobody else's. Works with
// Steward off; needs AI & API access on. Grown-ups only (the server says).
async function drawOwnKeys() {
  const box = $("#own-keys");
  if (!box) return;
  if (!me.member || !moduleOn("api")) { box.replaceChildren(); return; }
  let d;
  try { d = await api("GET", "/api/me/keys"); } catch (_) { box.replaceChildren(); return; }
  const scopes = el("div", { class: "ai-scopes" }, ...d.scopes.map((sc) => {
    const i = el("input", { type: "checkbox", class: "switch", role: "switch", value: sc.id, ...(["location", "notes", "budget"].includes(sc.id) ? {} : { checked: "" }) });
    return el("label", { class: "ai-switch" }, el("span", { class: "grow" }, el("span", { class: "title" }, sc.id.charAt(0).toUpperCase() + sc.id.slice(1)), el("span", { class: "sub" }, sc.text)), i);
  }));
  const name = el("input", { placeholder: "e.g. Hermes on my laptop", maxlength: "40", required: "" });
  const days = el("select", { "aria-label": "Expires" }, ...[["90", "Expires in 90 days"], ["365", "In a year"], ["30", "In 30 days"], ["0", "Never expires"]].map(([v, t]) => el("option", { value: v }, t)));
  const shown = el("div");
  const form = el("form", { class: "ai-form" }, el("label", {}, "Name", name), el("p", { class: "muted small" }, "It may:"), scopes, el("div", { class: "row end" }, days, el("button", { type: "submit" }, "Make a key")));
  form.addEventListener("submit", async (ev) => {
    ev.preventDefault();
    try {
      const res = await api("POST", "/api/me/keys", { name: name.value.trim(), scopes: [...scopes.querySelectorAll("input:checked")].map((i) => i.value), days: Number(days.value) });
      await drawOwnKeys();
      $("#own-keys .own-key-shown").replaceChildren(el("p", {}, el("strong", {}, "Copy this key now: "), "it won't be shown again."),
        el("div", { class: "copy" }, el("input", { readonly: "", value: res.key }), el("button", { type: "button", class: "secondary", onclick: (e) => { navigator.clipboard.writeText(res.key); e.target.textContent = "Copied"; } }, "Copy")));
    } catch (err) { alert(err.message); }
  });
  const list = d.keys.map((k) => el("li", {}, el("div", { class: "grow" }, el("div", { class: "title" }, k.name, " ", el("code", {}, k.prefix + "…")),
    el("div", { class: "sub" }, [k.scopes.join(", "), k.expires ? (k.expires < Date.now() ? "expired" : `expires ${new Date(k.expires).toLocaleDateString()}`) : "never expires", k.uses ? `used ${k.uses} times` : "not used yet"].join(" · "))),
    el("button", { type: "button", class: "secondary small", onclick: async () => { if (confirm(`Revoke "${k.name}"? It stops working at once.`)) { try { await api("DELETE", `/api/me/keys/${k.id}`); drawOwnKeys(); } catch (err) { alert(err.message); } } } }, "Revoke")));
  box.replaceChildren(el("div", { class: "ai-group-head" }, el("h2", {}, "Your own AI agent"),
    el("p", { class: "muted small" }, "An agent of yours (Hermes, OpenClaw, Claude Desktop, any MCP client) can look after your things as you: what you can see and change, your own checklists and calendar, nobody else's. Give it this address and a key.")),
    el("div", { class: "copy" }, el("input", { readonly: "", value: d.mcpURL, "aria-label": "MCP address" }), el("button", { type: "button", class: "secondary", onclick: (e) => { navigator.clipboard.writeText(d.mcpURL); e.target.textContent = "Copied"; } }, "Copy")),
    list.length ? el("ul", { class: "list" }, ...list) : null, el("details", {}, el("summary", {}, "Make a key"), form), el("div", { class: "own-key-shown" }));
}

function agentsCard(d) {
  const box = el("div");
  (async () => {
    let data;
    try { data = await api("GET", "/api/admin/keys"); } catch (err) { box.replaceChildren(el("p", {}, err.message)); return; }
    const name = el("input", { placeholder: "Who'll use it, e.g. Hermes on the NAS", maxlength: "40" });
    const scopes = el("div", { class: "ai-scopes" }, ...data.scopes.map((sc) => {
      const i = el("input", { type: "checkbox", class: "switch", role: "switch", value: sc.id, ...(["location", "notes"].includes(sc.id) ? {} : { checked: "" }) });
      return el("label", { class: "ai-switch" }, el("span", { class: "grow" }, el("span", { class: "title" }, sc.id.charAt(0).toUpperCase() + sc.id.slice(1)), el("span", { class: "sub" }, sc.text)), i);
    }));
    const shown = el("div");
    // Whose it is: the family's agent (a grown-up named after the key), or someone's own (it acts
    // as them, with their permissions and their own things).
    const grownUps = (lastMembers || []).filter((m) => !m.display && (m.role === "parent" || m.role === "grandparent"));
    const forWho = el("select", { "aria-label": "For" }, el("option", { value: "" }, "The family's agent"), ...grownUps.map((m) => el("option", { value: m.id }, `${m.name}'s own (acts as ${m.name})`)));
    const days = el("select", {}, ...[["0", "Never"], ["30", "In 30 days"], ["90", "In 90 days"], ["365", "In a year"]].map(([v, t]) => el("option", { value: v }, t)));
    days.value = "90";
    const make = el("button", { type: "submit" }, "Make a key");
    const form = el("form", { class: "ai-form" }, el("label", {}, "Name", name), el("label", {}, "For", forWho), el("p", { class: "muted small" }, "It may:"), scopes,
      el("div", { class: "row end" }, el("label", { class: "grow" }, "Expires", days), make));
    form.addEventListener("submit", async (ev) => {
      ev.preventDefault();
      try {
        const res = await api("POST", "/api/admin/keys", { name: name.value.trim(), member: forWho.value, scopes: [...scopes.querySelectorAll("input:checked")].map((i) => i.value).filter((v) => forWho.value || v !== "chat"), days: Number(days.value) });
        shown.replaceChildren(el("p", {}, el("strong", {}, "Copy this key now: "), "it won't be shown again."),
          el("div", { class: "copy" }, el("input", { readonly: "", value: res.key }), el("button", { type: "button", class: "secondary", onclick: (e) => { navigator.clipboard.writeText(res.key); e.target.textContent = "Copied"; } }, "Copy")));
        name.value = "";
        drawList(await api("GET", "/api/admin/keys"));
      } catch (err) { alert(err.message); }
    });
    const list = el("ul", { class: "list" }), log = el("ul", { class: "list compact" });
    const drawList = (dd) => {
      list.replaceChildren(...(dd.keys.length ? dd.keys.map((k) => {
        const revoke = el("button", { type: "button", class: "secondary small" }, "Revoke");
        revoke.addEventListener("click", async () => { if (confirm(`Revoke "${k.name}"? It stops working at once.`)) { await api("DELETE", `/api/admin/keys/${k.id}`); drawList(await api("GET", "/api/admin/keys")); } });
        return el("li", {}, el("div", { class: "grow" }, el("div", { class: "title" }, k.name, " ", el("code", {}, k.prefix + "…")),
          el("div", { class: "sub" }, [k.member ? `acts as ${((lastMembers || []).find((m) => m.id === k.member) || {}).name || "someone who left"}` : "the family's agent", k.scopes.join(", "), k.expires ? (k.expires < Date.now() ? "expired" : `expires ${new Date(k.expires).toLocaleDateString()}`) : "never expires",
            k.uses ? `used ${k.uses} times, last ${new Date(k.lastUsed).toLocaleString()}` : "not used yet"].join(" · "))), revoke);
      }) : [el("li", { class: "muted" }, "No keys yet.")]));
      const names = Object.fromEntries(dd.keys.map((k) => [k.id, k.name]));
      log.replaceChildren(...dd.log.slice(-20).reverse().map((u) => el("li", { class: "small" }, `${new Date(u.time).toLocaleString()} · ${names[u.key] || "(revoked key)"} · ${u.method} ${u.path}`)));
    };
    drawList(data);
    box.replaceChildren(
      el("p", {}, "An outside agent (Hermes, Claude Desktop, any MCP client) can look after the family's things too, with a key: it gets the same skills Steward has, opening only the ones it needs."),
      el("label", {}, "MCP address", el("div", { class: "copy" }, el("input", { readonly: "", value: d.mcpURL }), el("button", { type: "button", class: "secondary", onclick: (e) => { navigator.clipboard.writeText(d.mcpURL); e.target.textContent = "Copied"; } }, "Copy"))),
      el("p", { class: "muted small" }, "For Hermes, download ", el("a", { href: "/api/v1/agent-skill", download: "SKILL.md" }, "FamLogic's skill"), " into ~/.hermes/skills/famlogic/: it teaches Hermes FamLogic once, instead of with every request. Plain HTTP is described at ", el("a", { href: "/api/v1/openapi.json", target: "_blank" }, "/api/v1/openapi.json"), "."),
      el("h3", {}, "Keys"), list, el("h3", {}, "Make a key"), form, shown, el("h3", {}, "Recent uses"), log);
  })();
  return el("section", { class: "ai-card" }, el("h2", {}, "Outside agents"),
    (moduleInfo("api") || {}).enabled ? null : el("p", { class: "banner" }, "Switch on ", el("strong", {}, "AI & API access"), " in Modules for keys to work. It doesn't need Steward."), box);
}

// Lists: shared lists and to-dos (Markdown notes in the vault's Lists/ and To-dos/).
let listsDrawn = "";
let listOpen = "";
let listJustOpened = ""; // the list just opened, which slides open once
let listItemEditing = ""; // "<list>:<item>" being changed in place
async function renderLists(box, force = false) {
  if (!force && box.contains(document.activeElement) && document.activeElement.matches("input, select, textarea")) return;
  if (box.querySelector(".list-box.dragging")) return; // never redraw a box out from under a finger
  let data;
  const asked = adminMode;
  try { data = await api("GET", "/api/lists"); } catch (err) {
    if (asked && /Admin Mode/.test(err.message)) { // it ended, or they're no longer an admin
      if (/only for admins/.test(err.message)) me.admin = false;
      showAdminMode(false);
      return renderLists(box, true);
    }
    box.replaceChildren(el("p", { class: "muted" }, err.message)); return;
  }
  if (box.dataset.module !== "todos") return; // the page changed while loading
  if (adminMode && !data.canAdminMode) showAdminMode(false);
  // Your own checklist leads (after anything pinned) until you drag it somewhere else.
  {
    const meId = (me.member || {}).id, lists = data.lists || [];
    const at = lists.findIndex((l) => l.personal && (l.who || [])[0] === meId);
    if (at > 0 && !(data.order || []).includes(lists[at].id)) {
      const [own] = lists.splice(at, 1);
      const to = own.pinned ? 0 : lists.findIndex((l) => !l.pinned);
      lists.splice(to < 0 ? lists.length : to, 0, own);
    }
  }
  const sig = JSON.stringify([data, listOpen, listItemEditing]);
  if (!force && sig === listsDrawn && box.childElementCount) return;
  listsDrawn = sig;
  const people = lastMembers.filter((m) => m.role !== "dependent" && m.role !== "friend");
  const act = async (method, path, body) => { try { await api(method, path, body); renderLists(box, true); } catch (err) { alert(err.message); } };
  // Each person pins their own lists to the top.
  const pinBtn = (l) => el("button", { type: "button", class: "icon-btn list-pin" + (l.pinned ? " on" : ""), title: l.pinned ? "Unpin" : "Pin to the top", "aria-pressed": String(!!l.pinned),
    onclick: (ev) => { ev.stopPropagation(); act("PUT", `/api/lists/${l.id}/pin`, { pinned: !l.pinned }); } }, iconNode("pin"));
  // An item changed in place: its words, who, day and fence.
  const itemEditor = (l, it) => {
    const text = el("input", { value: it.text, maxlength: "200", "aria-label": "Item" });
    const who = el("select", { "aria-label": "Who" }, el("option", { value: "" }, "Anyone"), ...people.filter((m) => m.access !== "display").map((m) => el("option", { value: m.id }, m.name)));
    who.value = it.who || "";
    const due = el("input", { type: "date", value: it.due || "", "aria-label": "Day" });
    const fence = places.length ? fencePicker(it.fence || "", "No fence") : null;
    const leave = fence ? el("select", { "aria-label": "Arriving or leaving" }, el("option", { value: "" }, "on arriving"), el("option", { value: "1" }, "on leaving")) : null;
    if (leave) { leave.value = it.fenceLeave ? "1" : ""; leave.hidden = !fence.value; fence.addEventListener("change", () => { leave.hidden = !fence.value; }); }
    const link = el("input", { type: "url", value: it.url || "", placeholder: "A link (optional): https://…", maxlength: "500", "aria-label": "Link" });
    const pts = data.canPoints ? el("input", { type: "number", min: "0", max: "1000", value: it.points || "", placeholder: "0", "aria-label": "Points for doing it", class: "points-in" }) : null;
    const done = () => { listItemEditing = ""; renderLists(box, true); };
    const starts = el("input", { type: "date", value: it.starts || "", "aria-label": "Not before", title: "Not before this day: until then it isn't on anyone's to-do now" });
    // Starts and ends (none is a reminder): later that day, once someone gets somewhere; ends by
    // a time or on leaving somewhere, not done (out of Mine) unless it's ticked.
    const startTime = el("input", { type: "time", value: it.startTime || "", "aria-label": "Starts at" });
    const startArrive = fencePicker(it.startArrive || "", "Not on arriving");
    startArrive.setAttribute("aria-label", "Starts once they get to");
    const [e0, e1] = (it.endsAt || "").split(" ");
    const endDay = el("input", { type: "date", value: e0 || "", "aria-label": "Ends on" });
    const endTime = el("input", { type: "time", value: e1 || "", "aria-label": "Ends at" });
    const endLeave = fencePicker(it.endLeave || "", "Not on leaving");
    endLeave.setAttribute("aria-label", "Ends when they leave");
    const after = afterPicker((l.items || []).filter((x) => x.id !== it.id && !x.done).map((x) => [x.id, x.text]), it.after);
    const conds = el("details", { class: "item-conds", ...(it.startTime || it.startArrive || it.endsAt || it.endLeave ? { open: "" } : {}) },
      el("summary", { class: "small" }, "Starts and ends"),
      el("div", { class: "row" }, el("label", { class: "stacked-label small" }, "Starts at", startTime), el("label", { class: "stacked-label small" }, "or once they get to", startArrive)),
      el("div", { class: "row" }, el("label", { class: "stacked-label small" }, "Ends on", endDay), el("label", { class: "stacked-label small" }, "at", endTime), el("label", { class: "stacked-label small" }, "or when they leave", endLeave)),
      el("p", { class: "muted small" }, "Until it starts, and once it ends, it's not on anyone's to-do now. Ending isn't doing: it stays not done, and can still be ticked."));
    const form = el("form", { class: "item-edit" }, text, el("div", { class: "row" }, who, el("label", { class: "stacked-label small" }, "Starts", starts), el("label", { class: "stacked-label small" }, "Due", due), fence, leave),
      el("div", { class: "row" }, el("label", { class: "stacked-label small" }, "Waits for", after)), conds,
      el("div", { class: "row" }, el("label", { class: "grow" }, "Link", link), pts ? el("label", { class: "stacked-label" }, "Points", pts) : null),
      el("div", { class: "row" }, el("button", { type: "submit" }, "Save"), el("button", { type: "button", class: "secondary", onclick: done }, "Cancel")));
    form.addEventListener("submit", async (ev) => {
      ev.preventDefault();
      if (!text.value.trim()) return;
      const body = { text: text.value.trim(), who: who.value, due: due.value, starts: starts.value || (startTime.value ? new Date().toLocaleDateString("en-CA") : ""), url: link.value.trim(),
        startTime: startTime.value, startArrive: startArrive.value, endsAt: endDay.value ? endDay.value + (endTime.value ? " " + endTime.value : "") : "", endLeave: endLeave.value };
      if (after.changed()) body.after = after.value ? [after.value] : [];
      if (pts) body.points = Math.max(0, Math.min(1000, Number(pts.value) || 0));
      if (fence) { body.fence = fence.value; body.fenceLeave = !!(fence.value && leave.value); }
      listItemEditing = "";
      act("PATCH", `/api/lists/${l.id}/items/${it.id}`, body);
    });
    setTimeout(() => text.focus(), 0);
    return el("li", { class: "editing" }, form);
  };
  // Each list is a box (like a note on a board): its name and first few things, tickable in place.
  // Tapping it opens it full screen with everything; boxes drag (or Alt+arrow) into your own order.
  const lone = data.lists.length === 1; // a lone list stays open in place
  const metaText = (l, left) => [l.personal ? ownListLabel(l) : (l.who || []).length ? l.who.map((id) => (lastMembers.find((m) => m.id === id) || {}).name).filter(Boolean).join(", ") : "Everyone",
    left ? left + " to go" : "all done", l.each ? "each does it" : "", resetsText(l), l.points ? `⭐ ${l.points} for finishing` : ""].filter(Boolean).join(" · ");
  const openList = (id) => { listOpen = id; listJustOpened = id; renderLists(box, true); };
  const closeList = () => { const was = listOpen; listOpen = ""; listItemEditing = ""; renderLists(box, true).then(() => { const b = box.querySelector(`.list-box[data-id="${was}"]`); if (b) b.focus(); }); };
  // Your own order: the boxes as they are now, with one moved (pinned ones stay first anyway).
  const moveList = async (id, to) => {
    const ids = data.lists.map((x) => x.id).filter((x) => x !== id);
    ids.splice(Math.max(0, Math.min(ids.length, to)), 0, id);
    try { await api("PUT", "/api/me/list-order", { order: ids }); } catch (err) { alert(err.message); }
    await renderLists(box, true);
    const b = box.querySelector(`.list-box[data-id="${id}"]`); if (b) b.focus();
  };
  // Grab and drag a box: press and hold (touch) or press and move (mouse), and it lifts and
  // follows; the others make way as it passes over them; let go and the order is saved.
  // Pinned and unpinned boxes don't mix (pinned ones always come first).
  const boxDrag = (card, l) => {
    let start = null, timer = 0, held = false, moved = false, grid = null;
    const lift = () => { held = true; card.classList.add("dragging"); if (navigator.vibrate) navigator.vibrate(15); };
    const end = (save) => {
      clearTimeout(timer);
      if (held) {
        card.classList.remove("dragging"); card.style.transform = "";
        if (save) {
          const ids = [...box.querySelectorAll(".list-box")].map((b) => b.dataset.id);
          const was = data.lists.map((x) => x.id);
          if (ids.join() !== was.join()) api("PUT", "/api/me/list-order", { order: ids }).then(() => renderLists(box, true), (err) => { alert(err.message); renderLists(box, true); });
        } else renderLists(box, true);
        // The click that ends a drag doesn't open the list.
        card.addEventListener("click", (e) => { e.stopPropagation(); e.preventDefault(); }, { capture: true, once: true });
      }
      start = null; held = false; moved = false;
    };
    card.addEventListener("pointerdown", (ev) => {
      if (ev.button !== 0 || ev.target.closest("input, a, button, label")) return;
      start = { x: ev.clientX, y: ev.clientY, id: ev.pointerId, touch: ev.pointerType !== "mouse" };
      grid = card.parentElement;
      if (start.touch) timer = setTimeout(lift, 350); // a hold, so a swipe still scrolls the page
    });
    card.addEventListener("pointermove", (ev) => {
      if (!start || ev.pointerId !== start.id) return;
      const dx = ev.clientX - start.x, dy = ev.clientY - start.y;
      if (!held) {
        if (Math.hypot(dx, dy) < 6) return;
        if (start.touch) { end(false); return; } // moved before the hold: it's a scroll
        lift();
      }
      moved = true;
      if (!card.hasPointerCapture(ev.pointerId)) card.setPointerCapture(ev.pointerId);
      ev.preventDefault();
      // Follow the finger from where the box sits now in the grid.
      card.style.transform = "";
      const r0 = card.getBoundingClientRect();
      const ox = ev.clientX - start.x, oy = ev.clientY - start.y;
      card.style.transform = `translate(${ox}px, ${oy}px) scale(1.04)`;
      const cx = r0.left + r0.width / 2 + ox, cy = r0.top + r0.height / 2 + oy;
      const over = [...grid.querySelectorAll(".list-box")].find((b) => {
        if (b === card || b.dataset.pinned !== card.dataset.pinned) return false;
        const r = b.getBoundingClientRect();
        return cx >= r.left && cx <= r.right && cy >= r.top && cy <= r.bottom;
      });
      if (over) {
        const before = [...grid.children].indexOf(over) < [...grid.children].indexOf(card);
        over.insertAdjacentElement(before ? "beforebegin" : "afterend", card);
        // It moved in the grid: shift where the drag is measured from, so it stays under the finger.
        card.style.transform = "";
        const r1 = card.getBoundingClientRect();
        start.x += r1.left - r0.left; start.y += r1.top - r0.top;
        card.style.transform = `translate(${ev.clientX - start.x}px, ${ev.clientY - start.y}px) scale(1.04)`;
      }
    });
    card.addEventListener("pointerup", () => end(moved));
    card.addEventListener("pointercancel", () => end(false));
    // Once held, the page doesn't scroll under the finger.
    card.addEventListener("touchmove", (ev) => { if (held) ev.preventDefault(); }, { passive: false });
    card.addEventListener("contextmenu", (ev) => { if (start && start.touch) ev.preventDefault(); });
  };
  const listBox = (l) => {
    const left = l.items.filter((i) => !i.done).length;
    const viewOnly = l.access === "view";
    const todo = l.items.filter((i) => !i.done);
    const preview = todo.slice(0, 5).map((it) => {
      const tick = el("input", { type: "checkbox", "aria-label": "Done: " + it.text, ...(viewOnly ? { disabled: "" } : {}) });
      tick.addEventListener("change", () => act("POST", `/api/lists/${l.id}/items/${it.id}`, { done: tick.checked }));
      let host = "";
      try { host = it.url ? new URL(it.url).hostname.replace(/^www\./, "") : ""; } catch (_) {}
      return el("li", { class: it.notYet ? "not-yet" : "" }, tick, el("span", { class: "box-item-text" }, it.text),
        it.url && host ? el("a", { class: "item-link", href: it.url, target: "_blank", rel: "noopener noreferrer", title: it.url, "aria-label": "Open the link: " + host }, iconNode("link")) : null);
    });
    const more = todo.length > 5 ? el("p", { class: "muted small" }, `+${todo.length - 5} more`) : !todo.length && l.items.length ? el("p", { class: "muted small" }, "All done") : !l.items.length ? el("p", { class: "muted small" }, "Nothing on it yet") : null;
    const at = data.lists.indexOf(l);
    const card = el("div", { class: "panel list-box" + (l.pinned ? " pinned" : ""), "data-id": l.id, "data-pinned": l.pinned ? "1" : "", tabindex: "0", role: "button",
      "aria-label": `${l.title}: ${metaText(l, left)}. Opens it. Alt and an arrow key moves it.` },
      el("div", { class: "list-box-head" }, el("div", { class: "title" }, l.title), pinBtn(l)),
      el("div", { class: "muted small list-box-meta" }, metaText(l, left)),
      preview.length ? el("ul", { class: "list-box-items" }, ...preview) : null, more);
    // Tapping the box (not a tick box, a link or the pin) opens it.
    card.addEventListener("click", (ev) => { if (!ev.target.closest("input, a, button, label")) openList(l.id); });
    card.addEventListener("keydown", (ev) => {
      if (ev.target !== card) return;
      if (ev.key === "Enter" || ev.key === " ") { ev.preventDefault(); openList(l.id); }
      else if (ev.altKey && (ev.key === "ArrowLeft" || ev.key === "ArrowUp")) { ev.preventDefault(); if (at > 0) moveList(l.id, at - 1); }
      else if (ev.altKey && (ev.key === "ArrowRight" || ev.key === "ArrowDown")) { ev.preventDefault(); if (at < data.lists.length - 1) moveList(l.id, at + 1); }
    });
    if (data.lists.length > 1) boxDrag(card, l);
    return card;
  };
  // Its name, kind and who it's for, changed after it's made (someone's own list keeps its owner).
  const detailsBox = (l) => {
    const name = el("input", { value: l.title, maxlength: "60", "aria-label": "Name" });
    const kindSel = el("select", { "aria-label": "Kind", ...(l.personal ? { disabled: "" } : {}) }, el("option", { value: "list" }, "A shared checklist (things to get or pack)"), el("option", { value: "todos" }, "To-dos (jobs to get done)"));
    kindSel.value = l.kind === "todos" ? "todos" : "list";
    const who = l.personal ? null : whoPicker(people.filter((m) => m.access !== "display"), l.who || [], { label: "For", none: "The whole family" });
    const form = el("form", { class: "list-details" }, el("div", { class: "row" }, el("label", { class: "grow" }, "Name", name), el("label", {}, "Kind", kindSel)), who,
      l.personal ? el("p", { class: "muted small" }, "An own checklist stays its owner's: only its name changes.") : null,
      el("div", { class: "row" }, el("button", { type: "submit", class: "secondary" }, "Save")));
    form.addEventListener("submit", (ev) => {
      ev.preventDefault();
      if (!name.value.trim()) return;
      const body = { title: name.value.trim() };
      if (!l.personal) {
        if (kindSel.value !== l.kind) body.kind = kindSel.value;
        const picked = who.chosen(), had = l.who || [];
        if (picked.length !== had.length || picked.some((id) => !had.includes(id))) body.who = picked;
      }
      act("PATCH", `/api/lists/${l.id}`, body);
    });
    return el("details", { class: "share-box" }, el("summary", {}, "Name, kind and who it's for"), form);
  };
  const listCard = (l) => {
    const open = listOpen === l.id || lone;
    if (!open) return listBox(l);
    const left = l.items.filter((i) => !i.done).length;
    const at = data.lists.indexOf(l);
    const head = el("div", { class: "list-head" }, lone ? null : el("button", { type: "button", class: "icon-btn list-back", title: "Back to all checklists", "aria-label": "Back to all checklists", onclick: closeList }, iconNode("close")),
      el("h2", { class: "title", id: "list-full-title" }, l.title), pinBtn(l),
      el("span", { class: "muted small" }, metaText(l, left)), lostNote(l.lostWho),
      lone ? null : el("span", { class: "list-move" },
        el("button", { type: "button", class: "link", disabled: at <= 0 ? "" : null, onclick: () => moveList(l.id, at - 1) }, "Move earlier"),
        el("button", { type: "button", class: "link", disabled: at >= data.lists.length - 1 ? "" : null, onclick: () => moveList(l.id, at + 1) }, "Move later")));
    const viewOnly = l.access === "view"; // shared with me to look at, not to change
    const rows = [...l.items.filter((i) => !i.done), ...l.items.filter((i) => i.done)].map((it) => {
      if (listItemEditing === l.id + ":" + it.id) return itemEditor(l, it);
      const box2 = el("input", { type: "checkbox", ...(it.done ? { checked: "" } : {}), ...(viewOnly ? { disabled: "" } : {}) });
      box2.addEventListener("change", () => act("POST", `/api/lists/${l.id}/items/${it.id}`, { done: box2.checked }));
      const rm = el("button", { type: "button", class: "link" }, "Remove");
      rm.addEventListener("click", () => act("DELETE", `/api/lists/${l.id}/items/${it.id}`));
      const who = people.find((p) => p.id === it.who);
      const fenceTag = it.fence ? el("button", { type: "button", class: "fence-tag", title: "Remove the fence reminder",
        onclick: () => act("PATCH", `/api/lists/${l.id}/items/${it.id}`, { fence: "" }) }, iconNode("pin"), (it.fenceLeave ? "leaving " : "") + it.fence, iconNode("close")) : null;
      // A link is its own tappable text beside the item, not part of the tick box.
      let host = "";
      try { host = it.url ? new URL(it.url).hostname.replace(/^www\./, "") : ""; } catch (_) {}
      const linkTag = it.url && host ? el("a", { class: "item-link", href: it.url, target: "_blank", rel: "noopener noreferrer", title: it.url }, iconNode("link"), host) : null;
      const ptsTag = it.points ? el("span", { class: "badge points-badge", title: `${it.points} points for doing it` }, `⭐ ${it.points}`) : null;
      // A list each person does, seen by someone it isn't for: who's done this item so far.
      const doneBy = l.each && !it.done && (it.doneBy || []).length && !(l.who || []).includes((me.member || {}).id)
        ? "done by " + it.doneBy.map((id) => (lastMembers.find((m) => m.id === id) || {}).name).filter(Boolean).join(", ") : "";
      return el("li", { class: (it.done ? "done-item" : "") + (it.notYet ? " not-yet" : "") }, el("label", { class: "item-check" }, box2, el("span", {}, it.text)), linkTag, ptsTag,
        el("span", { class: "muted small" }, [it.section, who && who.name, it.starts && !it.done && !it.ended ? (it.notYet ? "from " : "since ") + it.starts + (it.startTime ? " " + clockText(it.startTime) : "") : "",
          waitsText(it, l.items || [], "text"),
          it.startArrive && !it.done && !it.ended ? (it.notYet ? "once at " : "started at ") + it.startArrive : "",
          it.ended && !it.done ? "ended: " + it.ended : "", !it.ended && !it.done && it.endsAt ? "ends " + it.endsAt : "", !it.ended && !it.done && it.endLeave ? "ends on leaving " + it.endLeave : "",
          it.due ? "due " + it.due : "", doneBy].filter(Boolean).join(" · ")), fenceTag,
        data.canAdd && !viewOnly ? el("button", { type: "button", class: "link", onclick: () => { listItemEditing = l.id + ":" + it.id; renderLists(box, true); } }, "Edit") : null,
        // A to-do that turned out to be several things: a list of its own, named after it.
        data.canAdd && !viewOnly && it.canDelete && !it.done ? el("button", { type: "button", class: "link", title: "Make this item a checklist of its own, named after it",
          onclick: async () => { try { const r = await api("POST", `/api/lists/${l.id}/items/${it.id}/list`); listOpen = r.list.id; listJustOpened = r.list.id; renderLists(box, true); } catch (err) { alert(err.message); } } }, "Make it a checklist") : null,
        it.canDelete ? rm : null);
    });
    // Plain lines kept for reference (a gate code, a link): no box to tick, not counted.
    const refRows = (l.refs || []).map((rf) => {
      let rhost = "";
      try { rhost = rf.url ? new URL(rf.url).hostname.replace(/^www\./, "") : ""; } catch (_) {}
      return el("li", { class: "ref-line" }, el("span", { class: "ref-dot", "aria-hidden": "true" }, "•"), el("span", { class: "ref-text" }, rf.text),
        rf.url && rhost ? el("a", { class: "item-link", href: rf.url, target: "_blank", rel: "noopener noreferrer", title: rf.url }, iconNode("link"), rhost) : null,
        rf.section ? el("span", { class: "muted small" }, rf.section) : null,
        data.canAdd && !viewOnly ? el("button", { type: "button", class: "link", onclick: () => { const t = prompt("Change this line", rf.text); if (t && t.trim() && t.trim() !== rf.text) act("PATCH", `/api/lists/${l.id}/items/${rf.id}`, { text: t.trim() }); } }, "Edit") : null,
        data.canAdd && !viewOnly ? el("button", { type: "button", class: "link", onclick: () => act("DELETE", `/api/lists/${l.id}/items/${rf.id}`) }, "Remove") : null);
    });
    const input = el("input", { placeholder: "Add an item", maxlength: "200" });
    const asRef = el("input", { type: "checkbox" });
    const asRefLabel = el("label", { class: "small", title: "A line kept for reference, like a code or a link: nothing to tick" }, asRef, " No tick box");
    const fence = places.length ? fencePicker("", "Remind at a fence…") : null;
    // A fence reminder goes off on arriving there, or on leaving.
    const leave = fence ? el("select", { "aria-label": "Arriving or leaving", hidden: "" }, el("option", { value: "" }, "on arriving"), el("option", { value: "1" }, "on leaving")) : null;
    if (fence) fence.addEventListener("change", () => { leave.hidden = !fence.value; });
    const add = el("form", { class: "row list-add" }, input, fence, leave, asRefLabel, el("button", { type: "submit" }, "Add"));
    add.addEventListener("submit", (ev) => {
      ev.preventDefault();
      if (!input.value.trim()) return;
      if (asRef.checked) act("POST", `/api/lists/${l.id}/items`, { text: input.value.trim(), ref: true });
      else act("POST", `/api/lists/${l.id}/items`, { text: input.value.trim(), fence: fence ? fence.value : "", fenceLeave: !!(fence && fence.value && leave.value) });
    });
    const clear = el("button", { type: "button", class: "secondary" }, "Clear ticked");
    clear.addEventListener("click", () => act("POST", `/api/lists/${l.id}/clear`));
    const retire = el("button", { type: "button", class: "link" }, "Retire checklist");
    retire.addEventListener("click", () => { if (confirm(`Retire "${l.title}"? Its note stays in the vault.`)) act("DELETE", `/api/lists/${l.id}`); });
    // A bonus for finishing the whole list (a parent sets it): paid once, to whoever it's for.
    let bonus = null;
    if (data.canPoints && !viewOnly) {
      const n = el("input", { type: "number", min: "0", max: "1000", value: l.points || "", placeholder: "0", class: "points-in", "aria-label": "Points for finishing the checklist" });
      bonus = el("form", { class: "row list-points" }, el("label", { class: "stacked-label" }, "Points for finishing it all", n), el("button", { type: "submit", class: "secondary" }, "Set"));
      bonus.addEventListener("submit", (ev) => { ev.preventDefault(); act("PUT", `/api/lists/${l.id}/points`, { points: Math.max(0, Math.min(1000, Number(n.value) || 0)) }); });
    }
    // A list for several people: done once by any of them (the shopping), or by each of them (packing for camp).
    let eachBox = null;
    if ((l.who || []).length >= 2 && data.canEdit && !viewOnly) {
      const sw = el("input", { type: "checkbox", class: "switch", role: "switch", ...(l.each ? { checked: "" } : {}) });
      sw.addEventListener("change", () => act("PUT", `/api/lists/${l.id}/each`, { each: sw.checked }));
      eachBox = el("label", { class: "switch-label small", title: "Each person ticks their own; an item is done for everyone once they all have" }, sw, "Each of them does it (their own ticks)");
    }
    // A list that starts once someone it's for gets to a place (packing at the cabin): until then
    // it waits, quietly (not in Mine; its items' place reminders don't go off). Starting sends nothing.
    let startBox = null;
    const placeNames = [...new Set(places.map((p) => p.name))].sort((a, b) => a.localeCompare(b));
    if (data.canEdit && !viewOnly && (placeNames.length || (l.startArrive || []).length)) {
      const sel = el("select", { "aria-label": "Starts on arriving at" }, el("option", { value: "" }, "Any time (doesn't wait)"),
        ...[...new Set([...placeNames, ...(l.startArrive || [])])].map((n) => el("option", { value: n }, "Once someone it's for gets to " + n)));
      sel.value = (l.startArrive || [])[0] || "";
      sel.addEventListener("change", () => act("PUT", `/api/lists/${l.id}/start`, { arrive: sel.value ? [sel.value] : [] }));
      startBox = el("label", { class: "stacked-label small" }, "Starts", sel);
    }
    // And it can end: at a day and time, or once someone it's for leaves a place. What isn't
    // done then ends with it (not done; out of Mine). Changing either opens it again.
    let endBox = null;
    if (data.canEdit && !viewOnly && l.kind !== "routine") {
      const [d0, t0] = (l.ends || "").split(" ");
      const endDay = el("input", { type: "date", value: d0 || "", "aria-label": "Ends on" });
      const endTime = el("input", { type: "time", value: t0 || "", "aria-label": "Ends at" });
      const endLeave = fencePicker((l.endLeave || [])[0] || "", "Not on leaving");
      endLeave.setAttribute("aria-label", "Ends once someone it's for leaves");
      const save = () => act("PUT", `/api/lists/${l.id}/start`, { ends: endDay.value ? (endDay.value + (endTime.value ? " " + endTime.value : "")) : "", endLeave: endLeave.value ? [endLeave.value] : [] });
      endDay.addEventListener("change", save); endTime.addEventListener("change", () => { if (endDay.value) save(); }); endLeave.addEventListener("change", save);
      endBox = el("div", { class: "row small" }, el("label", { class: "stacked-label small" }, "Ends", endDay), el("label", { class: "stacked-label small" }, "at", endTime),
        el("label", { class: "stacked-label small" }, "or on leaving", endLeave));
    }
    // It can untick itself, to be used again: every so often, or once it's all done.
    let resetBox = null;
    if (data.canEdit && !viewOnly && !l.personal && l.kind !== "routine") {
      const every = el("select", { "aria-label": "Resets" }, ...RESETS.map(([v, t]) => el("option", { value: v }, t)));
      if (!RESETS.some(([v]) => v === (l.resets || ""))) every.append(el("option", { value: l.resets }, EVERY_TEXT(l.resets)));
      every.value = l.resets || "";
      const on = el("input", { type: "date", value: l.resetsOn || "", min: new Date(Date.now() + 864e5).toLocaleDateString("en-CA"), "aria-label": "Next reset" });
      every.addEventListener("change", () => act("PUT", `/api/lists/${l.id}/resets`, { every: every.value }));
      on.addEventListener("change", () => { if (on.value) act("PUT", `/api/lists/${l.id}/resets`, { every: every.value, on: on.value }); });
      resetBox = el("div", { class: "row small" }, el("label", { class: "stacked-label small" }, "Resets itself", every),
        l.resets && l.resets !== "done" ? el("label", { class: "stacked-label small" }, "Next on", on) : null);
    }
    const untick = el("button", { type: "button", class: "secondary" }, "Untick everything");
    untick.addEventListener("click", () => act("POST", `/api/lists/${l.id}/reset`));
    const waitNote = l.endedWhy ? el("p", { class: "muted small list-waiting" }, `Ended (${l.endedWhy}): what wasn't done stays not done. Change when it ends to open it again.`)
      : l.waiting ? el("p", { class: "muted small list-waiting" }, `Waiting: starts once someone it's for gets to ${(l.startArrive || []).join(" or ")}.`)
      : (l.startArrive || []).length && l.started ? el("p", { class: "muted small" }, `Started ${l.started} (on getting to ${(l.startArrive || []).join(" or ")}).`) : null;
    const opening = listJustOpened === l.id;
    if (opening) listJustOpened = "";
    const mine = l.personal && (l.who || [])[0] === (me.member || {}).id;
    const card = el("div", { class: "panel list-card open" }, head,
      el("div", { class: "list-body" + (opening ? " opening" : "") }, el("div", { class: "list-body-in" }, waitNote, el("ul", { class: "list compact" }, ...rows),
        refRows.length ? el("ul", { class: "list compact ref-lines", "aria-label": "Kept for reference" }, ...refRows) : null,
        viewOnly ? el("p", { class: "muted small" }, "Shared with you to look at. Only its owner changes it.") : add,
        el("div", { class: "row" }, data.canEdit && !viewOnly && l.items.some((i) => i.done || (i.doneBy || []).length) ? untick : null, l.items.some((i) => i.done && i.canDelete) ? clear : null, l.canDelete ? retire : null),
        // The rest (its kind, who, when, sharing) folded away below the list itself.
        el("details", { class: "list-options" }, el("summary", {}, "More about this list"),
          data.canEdit && !viewOnly ? detailsBox(l) : null, eachBox, startBox, endBox, resetBox, bonus, mine ? shareBox(l) : null))));
    if (lone) return card;
    // Full screen, over the boxes; Escape or Back returns to them.
    const full = el("div", { class: "list-full", role: "dialog", "aria-modal": "true", "aria-labelledby": "list-full-title" }, el("div", { class: "list-full-in" }, card));
    full.addEventListener("keydown", (ev) => { if (ev.key === "Escape" && !ev.defaultPrevented && !ev.target.closest(".item-edit")) { ev.preventDefault(); closeList(); } });
    if (opening) setTimeout(() => { const t = full.querySelector(".list-back"); if (t) t.focus(); }, 0);
    return full;
  };
  // A new list.
  const title = el("input", { placeholder: "e.g. Shopping, Beach trip", maxlength: "60" });
  const kind = el("select", {}, el("option", { value: "list" }, "A shared checklist (things to get or pack)"), el("option", { value: "todos" }, "To-dos (jobs to get done)"));
  const tags = whoPicker(people.filter((m) => m.access !== "display"), [], { label: "For", none: "The whole family" });
  // A shared list starts out the family's; to-dos start out yours (pick others to add them).
  kind.addEventListener("change", () => { if (kind.value === "todos" && !tags.chosen().length) tags.set((me.member && me.member.access !== "display" ? [me.member.id] : [])); });
  const make = el("form", { class: "upkeep-add" }, el("div", { class: "row" }, el("label", { class: "grow" }, "Name", title), el("label", {}, "Kind", kind)),
    tags, el("div", { class: "row" }, el("button", { type: "submit" }, "New checklist")));
  make.addEventListener("submit", (ev) => { ev.preventDefault(); if (title.value.trim()) act("POST", "/api/lists", { title: title.value.trim(), kind: kind.value, who: tags.chosen() }); });
  // Whose own list: "own checklist" for yours; the person's name for someone else's (a child's in
  // Admin Mode, or one shared with you), and how it was shared.
  const ownListLabel = (l) => {
    const owner = (l.who || [])[0];
    if (!owner || owner === (me.member || {}).id) return "own checklist" + ((l.view || []).length + (l.edit || []).length ? " · shared" : "");
    const name = ((lastMembers.find((m) => m.id === owner) || {}).name || "Someone") + "'s own checklist";
    return l.access ? name + (l.access === "view" ? " · shared with you to look at" : " · shared with you to change") : name;
  };
  // Sharing your own list: each person can look at it, or also change it. Admins get only what
  // you share, like anyone.
  const shareBox = (l) => {
    const choices = people.filter((m) => m.id !== (me.member || {}).id && m.access !== "display" && m.role !== "dependent");
    if (!choices.length) return null;
    const sels = choices.map((m) => {
      const cur = (l.edit || []).includes(m.id) ? "edit" : (l.view || []).includes(m.id) ? "view" : "";
      const sel = el("select", { "aria-label": `${m.name}: share`, "data-id": m.id },
        el("option", { value: "" }, "Not shared"), el("option", { value: "view" }, "Can look"), el("option", { value: "edit" }, "Can look and change"));
      sel.value = cur;
      return el("label", { class: "share-row" }, el("span", {}, m.name), sel);
    });
    const save = el("button", { type: "button", class: "secondary" }, "Save sharing");
    save.addEventListener("click", async () => {
      const pick = (v) => sels.map((r) => r.querySelector("select")).filter((x) => x.value === v).map((x) => x.dataset.id);
      try {
        const out = await api("PUT", `/api/lists/${l.id}/sharing`, { view: pick("view"), edit: pick("edit") });
        if ((out.viewOnly || []).length) alert(`${out.viewOnly.join(", ")} can only look: their access doesn't allow changing checklists.`);
        renderLists(box, true);
      } catch (err) { alert(err.message); }
    });
    const shared = (l.view || []).length + (l.edit || []).length;
    return el("details", { class: "share-box" }, el("summary", {}, shared ? `Shared with ${shared}` : "Share this checklist"),
      el("p", { class: "muted small" }, "Only the people you choose see your own checklist. \"Can look and change\" lets them tick, add and change things, not delete yours or share it on."),
      ...sels, el("div", { class: "row" }, save));
  };
  const shared = data.lists.filter((l) => l.kind !== "todos"), todos = data.lists.filter((l) => l.kind === "todos");
  const sharedCol = [el("h2", {}, "Shared checklists"), el("p", { class: "muted small" }, "Things to get or pack, for anyone to tick off: shopping, a trip, a party."),
    ...(shared.length ? [el("div", { class: "list-boxes" }, ...shared.map(listCard))] : [el("p", { class: "muted" }, "No shared lists yet.")])];
  const todoCol = [el("h2", {}, "To-dos"), el("p", { class: "muted small" }, "Jobs to get done, each for someone (or everyone), with a day if it matters."),
    ...(todos.length ? [el("div", { class: "list-boxes" }, ...todos.map(listCard))] : [el("p", { class: "muted" }, "No to-do lists yet.")])];
  // Admins: Admin Mode, clearly on or off, at the top.
  // (when it's on, the banner across the top says so)
  const modeBar = !data.canAdminMode || adminMode ? null
    : el("p", { class: "muted small" }, "Your own checklists and the shared ones. ",
      el("button", { type: "button", class: "link", onclick: () => setAdminMode(true, true) }, "Admin Mode"), ": also see and manage children's own checklists (not teens').");
  // The list builder on the left, the lists themselves (each kind) on the right.
  box.replaceChildren(...(modeBar ? [modeBar] : []), data.canEdit
    ? el("div", { class: "two-pane lists-panes" }, el("div", { class: "panel" }, el("h2", {}, "Make a checklist"), make), el("div", {}, ...todoCol, ...sharedCol))
    : el("div", { class: "two-pane" }, el("div", {}, ...todoCol), el("div", {}, ...sharedCol)));
}

// Calendar: the family calendar (Markdown notes in Calendar/; CalDAV for phones).
let calDrawn = "";
// Calendar's calendar views (the same as the app's and the TV's): the list, 3 days, the work
// week, the week, and the month, each event in its calendar's or its person's color.
let calMode = (() => { try { return localStorage.getItem("calMode") || "list"; } catch (_) { return "list"; } })();
let calAnchor = (() => { const d = new Date(); d.setHours(0, 0, 0, 0); return d.getTime(); })();
let calPicked = calAnchor;
const CAL_MODES = [["list", "List"], ["day", "Day"], ["3", "3 days"], ["work", "Work week"], ["week", "Week"], ["month", "Month"]];
// The event builder on the left can fold away, giving the calendar the whole width.
let calBuilderOpen = (() => { try { return localStorage.getItem("calBuilder") !== "0"; } catch (_) { return true; } })();

function calDay(t, add = 0) { const d = new Date(t); d.setHours(0, 0, 0, 0); d.setDate(d.getDate() + add); return d.getTime(); }
// The day weeks start on (1 = Monday, 0 = Sunday), from the family's setting; the browser's own habit if none.
function setWeekStart(v) { if (v === "sun") calWeekStart = 0; else if (v === "mon") calWeekStart = 1; }
let calWeekStart = /^(US|CA|JP|BR|MX|IL|ZA|AU)$/.test((navigator.language || "").split("-")[1] || "") ? 0 : 1;
function calDaysFor(mode, anchor) {
  const d = new Date(anchor);
  const monday = calDay(anchor, -((d.getDay() + 6) % 7));
  const wkStart = calDay(anchor, -((d.getDay() - calWeekStart + 7) % 7));
  if (mode === "day") return [calDay(anchor)];
  if (mode === "3") return [0, 1, 2].map((i) => calDay(anchor, i));
  if (mode === "work") return [0, 1, 2, 3, 4].map((i) => calDay(monday, i));
  if (mode === "week") return [0, 1, 2, 3, 4, 5, 6].map((i) => calDay(wkStart, i));
  const first = new Date(d.getFullYear(), d.getMonth(), 1).getTime();
  const start = calDay(first, -((new Date(first).getDay() - calWeekStart + 7) % 7));
  return Array.from({ length: 42 }, (_, i) => calDay(start, i));
}
function calStep(mode, anchor, by) {
  if (mode === "month") { const d = new Date(anchor); return new Date(d.getFullYear(), d.getMonth() + by, 1).getTime(); }
  return calDay(anchor, (mode === "day" ? 1 : mode === "3" ? 3 : 7) * by);
}
const calOn = (events, day) => events.filter((e) => e.start < calDay(day, 1) && Math.max(e.end || 0, e.start + 1) > day);
const calColor = (e) => e.color || "var(--accent)";

// Calendar layers: the calendars this person can tick on or off (Family, theirs, outside
// calendars, Routines), and the ones they've unticked, kept with their account on the server.
let calLayers = [];
let calHidden = new Set();
const calShown = (e) => !calHidden.has(e.layer || "family");
function calLearn(res) {
  if (!res) return;
  if (Array.isArray(res.hidden)) calHidden = new Set(res.hidden);
  if (Array.isArray(res.calendars)) {
    // Keep ones seen earlier (another person's calendar shows up only when it has something on).
    const byId = new Map(calLayers.map((c) => [c.id, c]));
    for (const c of res.calendars) byId.set(c.id, c);
    calLayers = [...byId.values()];
  }
}
function calLayerMenu(rerender) {
  const box = el("details", { class: "cal-layers" });
  const off = calLayers.filter((c) => calHidden.has(c.id)).length;
  box.append(el("summary", { class: "secondary-btn", "aria-label": `Calendars shown${off ? `, ${off} hidden` : ""}` }, "Calendars", off ? el("span", { class: "badge" }, `${off} hidden`) : null));
  const list = el("div", { class: "cal-layers-list", role: "group", "aria-label": "Calendars to show" });
  for (const c of calLayers) {
    const cb = el("input", { type: "checkbox", checked: calHidden.has(c.id) ? null : "" });
    cb.addEventListener("change", async () => {
      const before = new Set(calHidden);
      if (cb.checked) calHidden.delete(c.id); else calHidden.add(c.id);
      try { calLearn(await api("PUT", "/api/me/calendars", { id: c.id, shown: cb.checked })); }
      catch (err) { calHidden = before; alert(err.message); }
      calLayersOpen = true;
      rerender();
    });
    list.append(el("label", { class: "cal-layer", style: c.color ? `--cal:${c.color}` : "" }, cb, el("span", { class: "cal-layer-dot", "aria-hidden": "true" }), el("span", {}, c.name)));
  }
  box.append(list);
  if (calLayersOpen) { box.open = true; calLayersOpen = false; }
  return box;
}
let calLayersOpen = false;

// The routines that come round on a day, as entries on the calendar: from their start to their end
// (an end before the start is after midnight), or all day. Not events: they open in Tasks.
async function calRoutines(day) {
  let d;
  try { d = await api("GET", "/api/routines"); } catch (_) { return []; }
  const wd = ["sun", "mon", "tue", "wed", "thu", "fri", "sat"][new Date(day).getDay()];
  const at = (hhmm) => { const [h, m] = hhmm.split(":").map(Number); return new Date(new Date(day).setHours(h, m, 0, 0)).getTime(); };
  return (d.routines || []).filter((r) => !r.paused && (r.starts || r.allDay) && (!(r.days || []).length || r.days.includes(wd))).map((r) => {
    const base = { id: "routine:" + r.id, title: "↻ " + r.title, routine: true, color: "var(--secondary)" };
    if (r.allDay) return { ...base, allDay: true, start: day, end: calDay(day, 1) - 1 };
    const start = at(r.starts);
    let end = r.ends ? at(r.ends) : start + 30 * 60000;
    if (end <= start) end += 86400000;
    return { ...base, start, end };
  });
}

async function calendarViews(box, rerender) {
  // The view: one compact menu (it was a row of buttons that scrolled on narrow screens).
  const pick = el("select", { "aria-label": "Calendar view" }, ...CAL_MODES.map(([m, t]) => el("option", { value: m, ...(m === calMode ? { selected: "" } : {}) }, t)));
  pick.addEventListener("change", () => { calMode = pick.value; try { localStorage.setItem("calMode", calMode); } catch (_) {} rerender(); });
  const modes = el("label", { class: "cal-modes cal-view-pick" }, el("span", { class: "muted small" }, "View"), pick);
  if (calMode === "list") return [el("div", { class: "cal-tools" }, modes, calLayerMenu(rerender))];
  const days = calDaysFor(calMode, calAnchor);
  let events = [];
  try { const res = await api("GET", `/api/events?from=${days[0]}&to=${calDay(days[days.length - 1], 1)}`); calLearn(res); events = res.events.filter(calShown); setWeekStart(res.weekStart); } catch (_) {}
  const calShowRoutines = !calHidden.has("routines");
  // The day on its own: the routines that come round that day, over the events (Tasks → Routines).
  const routinesHere = calMode === "day" && moduleOn("routines");
  if (routinesHere && calShowRoutines) events = events.concat(await calRoutines(days[0]));
  const nav = (by, label) => { const b = el("button", { type: "button", class: "secondary" }, label); b.addEventListener("click", () => { calAnchor = by === 0 ? calDay(Date.now()) : calStep(calMode, calAnchor, by); calPicked = by === 0 ? calAnchor : calPicked; rerender(); }); return b; };
  const fmt = (t, o) => new Date(t).toLocaleDateString([], o);
  const title = calMode === "month" ? fmt(calAnchor, { month: "long", year: "numeric" })
    : calMode === "day" ? fmt(days[0], { weekday: "long", day: "numeric", month: "long" })
    : `${fmt(days[0], { day: "numeric", month: "short" })} – ${fmt(days[days.length - 1], { day: "numeric", month: "short" })}`;
  const head = el("div", { class: "cal-head" }, nav(-1, "‹"), el("h2", { class: "grow" }, title), nav(1, "›"), nav(0, "Today"));
  const today = calDay(Date.now());
  // Double-clicking a day opens it on its own.
  const openDay = (d) => { calMode = "day"; calAnchor = d; calPicked = d; try { localStorage.setItem("calMode", "day"); } catch (_) {} rerender(); };
  const open = (e) => (e.routine ? (location.hash = "#/routines") : openEventDialog(e, rerender));
  const chip = (e) => el("button", { type: "button", class: "cal-chip", style: `--cal:${calColor(e)}`, onclick: () => open(e) },
    el("span", { class: "muted small" }, e.allDay ? "All day" : new Date(e.start).toLocaleTimeString([], clockOpts())), el("span", {}, e.title));
  const tools = el("div", { class: "cal-tools" }, modes, calLayerMenu(rerender));
  if (calMode !== "month") return [tools, head, calTimeline(days, events, today, openDay, (d, mins) => { calStartEvent(d, mins); rerender(); }, open)];
  const month = new Date(calAnchor).getMonth();
  const grid = el("div", { class: "cal-month" }, ...days.slice(0, 7).map((d) => el("div", { class: "cal-wd muted small" }, fmt(d, { weekday: "short" }))),
    ...days.map((d) => {
      const list = calOn(events, d);
      const cell = el("button", { type: "button", class: "cal-cell" + (new Date(d).getMonth() !== month ? " other" : "") + (d === today ? " today" : "") + (d === calPicked ? " picked" : ""), title: "Double-click to open the day" },
        el("span", { class: "cal-num" }, String(new Date(d).getDate())),
        ...list.slice(0, 3).map((e) => el("span", { class: "cal-bar", style: `--cal:${calColor(e)}`, title: "Open", onclick: (ev) => { ev.stopPropagation(); open(e); }, ondblclick: (ev) => ev.stopPropagation() }, e.title)),
        list.length > 3 ? el("span", { class: "muted small" }, `+${list.length - 3}`) : null);
      // One click picks the day in place (no redraw, so a second click makes a double-click).
      cell.addEventListener("click", () => { calPicked = d; grid.querySelectorAll(".cal-cell.picked").forEach((c) => c.classList.remove("picked")); cell.classList.add("picked"); drawPicked(); });
      cell.addEventListener("dblclick", () => openDay(d));
      return cell;
    }));
  const dayList = el("div", { class: "cal-daylist" });
  function drawPicked() {
    const picked = calOn(events, calPicked);
    dayList.replaceChildren(el("h2", {}, fmt(calPicked, { weekday: "long", day: "numeric", month: "long" })),
      ...(picked.length ? picked.map(chip) : [el("p", { class: "muted" }, "No events.")]));
  }
  drawPicked();
  return [tools, head, grid, dayList];
}

// The day, 3-day, work-week and week views: a timeline, hours down the side, each day a
// tall column with its events where they fall (side by side when they overlap) and the
// all-day ones in a strip on top. Clicking an empty time starts an event there.
const CAL_HOUR = 48;
let calScrollTop = null;
function calTimeline(days, events, today, openDay, onSlot, onEvent = () => {}) {
  const fmt = (t, o) => new Date(t).toLocaleDateString([], o);
  // "7 AM" on a 12-hour clock, "07:00" on a 24-hour one.
  const h12 = new Intl.DateTimeFormat([], clockOpts()).resolvedOptions().hour12;
  const hourLabel = (h) => new Date(2000, 0, 1, h).toLocaleTimeString([], h12 ? { hour: "numeric", hour12: true } : { hour: "2-digit", minute: "2-digit", hour12: false });
  const heads = el("div", { class: "tl-row tl-heads", style: `--n:${days.length}` }, el("div", { class: "tl-gutter" }),
    ...days.map((d) => {
      const h = el("button", { type: "button", class: "tl-dayhead" + (d === today ? " today" : ""), title: "Double-click to open the day" },
        el("span", { class: "muted small" }, fmt(d, { weekday: "short" })), el("span", { class: "cal-num" }, String(new Date(d).getDate())));
      h.addEventListener("dblclick", () => openDay(d));
      return h;
    }));
  const allDay = (d) => calOn(events, d).filter((e) => e.allDay || (e.end && e.end - e.start >= 86400000));
  const strip = days.some((d) => allDay(d).length) ? el("div", { class: "tl-row tl-allday", style: `--n:${days.length}` }, el("div", { class: "tl-gutter muted small" }, "All day"),
    ...days.map((d) => el("div", { class: "tl-allcell" }, ...allDay(d).map((e) => el("button", { type: "button", class: "cal-bar", style: `--cal:${calColor(e)}`, title: e.title, onclick: () => onEvent(e) }, e.title))))) : null;
  const gutter = el("div", { class: "tl-gutter tl-hours" }, ...Array.from({ length: 24 }, (_, h) => el("div", { class: "tl-hour muted small" }, h ? hourLabel(h) : "")));
  const cols = days.map((d) => {
    const col = el("div", { class: "tl-col" + (d === today ? " today" : "") });
    const timed = calOn(events, d).filter((e) => !e.allDay && !(e.end && e.end - e.start >= 86400000)).sort((a, b) => a.start - b.start || (b.end || 0) - (a.end || 0));
    // Lanes: overlapping events share the width; a run of overlaps is one group.
    let group = [], groupEnd = 0;
    const flush = () => { const lanes = Math.max(...group.map((g) => g.lane)) + 1; group.forEach((g) => { g.lanes = lanes; }); group = []; };
    const placed = timed.map((e) => {
      const s = Math.max(e.start, d), en = Math.min(Math.max(e.end || e.start + 3600000, e.start + 1800000), calDay(d, 1));
      if (group.length && s >= groupEnd) flush();
      const used = new Set(group.filter((g) => g.en > s).map((g) => g.lane));
      let lane = 0; while (used.has(lane)) lane++;
      const p = { e, s, en, lane };
      group.push(p); groupEnd = Math.max(groupEnd, en);
      return p;
    });
    if (group.length) flush();
    for (const p of placed) {
      const top = (p.s - d) / 3600000 * CAL_HOUR, height = Math.max(22, (p.en - p.s) / 3600000 * CAL_HOUR - 2);
      const time = new Date(p.e.start).toLocaleTimeString([], clockOpts());
      col.append(el("div", { class: "tl-event" + (height < 40 ? " short" : ""), title: [p.e.title, time, p.e.where].filter(Boolean).join(" · "), role: "button", tabindex: "0",
        onclick: (ev) => { ev.stopPropagation(); onEvent(p.e); }, onkeydown: (ev) => { if (ev.key === "Enter") onEvent(p.e); },
        style: `--cal:${calColor(p.e)};top:${top}px;height:${height}px;left:calc(${p.lane} * 100% / ${p.lanes});width:calc(100% / ${p.lanes} - 3px)` },
        el("span", { class: "tl-title" }, p.e.title), el("span", { class: "tl-time" }, time + (p.e.where ? " · " + p.e.where : ""))));
    }
    if (d === today) { const n = new Date(); col.append(el("div", { class: "tl-now", style: `top:${(n.getHours() + n.getMinutes() / 60) * CAL_HOUR}px` })); }
    // A click on an empty time: an event there, on the half hour.
    col.addEventListener("click", (ev) => {
      if (ev.target !== col) return;
      const mins = Math.max(0, Math.min(23.5 * 60, Math.floor(ev.offsetY / CAL_HOUR * 2) * 30));
      onSlot(d, mins);
    });
    return col;
  });
  const body = el("div", { class: "tl-scroll" }, el("div", { class: "tl-body", style: `--n:${days.length};--hour:${CAL_HOUR}px` }, gutter, ...cols));
  // Opens at the morning (or where it was), not at midnight.
  setTimeout(() => {
    const first = Math.min(...days.flatMap((d) => calOn(events, d).filter((e) => !e.allDay).map((e) => new Date(Math.max(e.start, d)).getHours())), 7);
    body.scrollTop = calScrollTop ?? Math.max(0, first - 1) * CAL_HOUR;
  }, 0);
  body.addEventListener("scroll", () => { calScrollTop = body.scrollTop; });
  return el("div", { class: "tl", title: "" }, heads, strip, body, el("p", { class: "muted small" }, "Click a time to add an event. Double-click a day to open it."));
}
// Starting an event from the timeline: the builder opens with that day and time filled in.
let calFill = null;
function calStartEvent(day, mins) {
  const d = new Date(day);
  const pad = (n) => String(n).padStart(2, "0");
  const t = (m) => `${pad(Math.floor(m / 60) % 24)}:${pad(m % 60)}`;
  calFill = { day: `${d.getFullYear()}-${pad(d.getMonth() + 1)}-${pad(d.getDate())}`, t1: t(mins), t2: t(Math.min(mins + 60, 23 * 60 + 59)) };
  calBuilderOpen = true;
  try { localStorage.setItem("calBuilder", "1"); } catch (_) {}
}

async function renderCalendar(box, force = false) {
  if (!force && box.contains(document.activeElement) && document.activeElement.matches("input, select, textarea")) return;
  const from = new Date(); from.setHours(0, 0, 0, 0);
  let data;
  let feeds = { feeds: [], canManage: false };
  try {
    [data, feeds] = await Promise.all([api("GET", `/api/events?from=${from.getTime()}&to=${from.getTime() + 45 * 86400000}`), api("GET", "/api/calendar/feeds").catch(() => feeds)]);
  } catch (err) { box.replaceChildren(el("p", { class: "muted" }, err.message)); return; }
  if (box.dataset.module !== "calendar") return; // the page changed while loading
  calLearn(data);
  data = { ...data, events: data.events.filter(calShown) };
  const sig = JSON.stringify([data, feeds]);
  if (!force && sig === calDrawn && box.childElementCount) return;
  calDrawn = sig;
  calCanEdit = !!data.canEdit;
  const act = async (method, path, body) => { try { await api(method, path, body); renderCalendar(box, true); } catch (err) { alert(err.message); } };
  const openEv = (e) => openEventDialog(e, () => renderCalendar(box, true));
  // People to tag (family displays aren't people; Everyone covers them too).
  const people = lastMembers.filter((m) => m.role !== "dependent" && m.access !== "display");
  const days = {};
  for (const e of data.events) {
    const d = new Date(Math.max(e.start, from.getTime())); d.setHours(0, 0, 0, 0);
    (days[d.getTime()] = days[d.getTime()] || []).push(e);
  }
  const agenda = Object.keys(days).sort().map((k) => {
    const d = new Date(Number(k));
    const label = d.getTime() === from.getTime() ? "Today" : d.toLocaleDateString([], { weekday: "long", day: "numeric", month: "long" });
    const h = el("h2", { class: "cal-agenda-day", title: "Double-click to open the day" }, label);
    h.addEventListener("dblclick", () => { calMode = "day"; calAnchor = d.getTime(); calPicked = calAnchor; try { localStorage.setItem("calMode", "day"); } catch (_) {} renderCalendar(box, true); });
    return [h, el("ul", { class: "list cal-agenda" }, ...days[k].map((e) => {
      const rm = el("button", { type: "button", class: "icon-btn cal-trash", title: "Delete", "aria-label": `Delete ${e.title}` });
      rm.innerHTML = icon("trash");
      rm.addEventListener("click", async (ev) => { ev.stopPropagation(); const path = await askDeleteEvent(e); if (path) act("DELETE", path); });
      // Outside calendars' events: their color and name, and read-only. A click opens it.
      return el("li", { class: "cal-open" + (e.calendar ? " outside" : ""), style: `--cal:${calColor(e)}`, tabindex: "0", onclick: () => openEv(e), onkeydown: (ev) => { if (ev.key === "Enter") openEv(e); } }, el("span", { class: "feed-time muted small" }, e.allDay ? "All day" : new Date(e.start).toLocaleTimeString([], clockOpts())),
        el("div", { class: "grow" }, el("div", { class: "title" }, e.title, e.personal ? el("span", { class: "badge", title: "Personal: only its maker and the people tagged see it" }, "personal") : null, e.recurring ? el("span", { class: "badge" }, "repeats") : null),
          el("div", { class: "sub" }, [e.calendar, e.where, (e.who || []).map((id) => (people.find((p) => p.id === id) || {}).name).filter(Boolean).join(", ")].filter(Boolean).join(" · "))),
        data.canEdit && !e.calendar && e.canDelete ? rm : null);
    }))];
  }).flat();
  // Add an event.
  const title = el("input", { placeholder: "e.g. Dentist (Sam)", maxlength: "100" });
  const fill = calFill; calFill = null;
  const pad2 = (n) => String(n).padStart(2, "0");
  const day = el("input", { type: "date", value: fill ? fill.day : `${from.getFullYear()}-${pad2(from.getMonth() + 1)}-${pad2(from.getDate())}` });
  const t1 = el("input", { type: "time", value: fill ? fill.t1 : "17:00" });
  const t2 = el("input", { type: "time", value: fill ? fill.t2 : "18:00" });
  const allDay = el("input", { type: "checkbox", class: "switch", role: "switch" });
  const where = el("input", { placeholder: "Where (optional)", maxlength: "100" });
  const every = el("select", {}, ...[["", "Once"], ["day", "Every day"], ["weekdays", "Weekdays"], ["week", "Every week"], ["2 weeks", "Every 2 weeks"], ["month", "Every month"], ["year", "Every year"]].map(([v, t]) => el("option", { value: v }, t)));
  // Personal (Just me, in Who): on my own calendar, seen by me and whoever I tag (and admins, unless I'm a standard account).
  const canPersonal = me.member && me.member.access !== "display";
  const who = whoPicker(people, [], { none: "The whole family (and the TV)", ...(canPersonal ? { justMe: false } : {}) });
  const form = el("form", { class: "upkeep-add" }, el("label", {}, "What", title),
    el("div", { class: "row" }, el("label", {}, "Day", day), el("label", {}, "From", t1), el("label", {}, "To", t2), el("label", { class: "switch-label" }, allDay, "All day")),
    el("div", { class: "row" }, el("label", { class: "grow" }, "Where", where), el("label", {}, "Repeats", every)),
    who, el("div", { class: "muted small" }, "Tag some people to keep it to them."),
    el("div", { class: "row" }, el("button", { type: "submit" }, "Add event")));
  form.addEventListener("submit", (ev) => {
    ev.preventDefault();
    if (!title.value.trim()) return;
    (async () => {
      try {
        const made = await api("POST", "/api/events", { title: title.value.trim(), start: allDay.checked ? day.value : `${day.value}T${t1.value}`, end: allDay.checked ? "" : `${day.value}T${t2.value}`,
          where: where.value.trim(), every: every.value, who: who.chosen(), ...(who.justMe() ? { personal: true } : {}) });
        renderCalendar(box, true);
        // A kind of place the family has no fence for (a dentist, the vet): offer one.
        if (made.suggestFence && confirm(`Make a fence for the ${made.suggestFence.toLowerCase()}? Then FamLogic knows when someone gets there.`)) openPlaceDialog({ name: made.suggestFence });
      } catch (err) { alert(err.message); }
    })();
  });
  const views = await calendarViews(box, () => renderCalendar(box, true));
  if (box.dataset.module !== "calendar") return;
  // Two panes: adding an event (and, behind a button, outside calendars and phone sync)
  // on the left; the calendar itself on the right.
  // Outside calendars live in Settings → Modules → Calendar now; phone sync help is a popup.
  const settingsBtn = el("div", { class: "row cal-links" },
    el("button", { type: "button", class: "link", onclick: () => { const dlg = el("dialog", {}, calendarSyncHelp(), el("div", { class: "row" }, el("button", { type: "button", onclick: () => dlg.close() }, "Close"))); dlg.addEventListener("close", () => dlg.remove()); document.body.append(dlg); dlg.showModal(); } }, "Sync with your phone"),
    isAdmin() ? el("button", { type: "button", class: "link", onclick: () => { settingsTab = "modules"; modulesOpenShade = "calendar"; location.hash = "#/settings"; } }, "Outside calendars and settings") : null);
  // Folded away, the builder is a slim strip on the left with a button to bring it back.
  const fold = el("button", { type: "button", class: "icon-btn cal-fold", title: calBuilderOpen ? "Fold away" : "Add an event", "aria-expanded": String(calBuilderOpen),
    onclick: () => { calBuilderOpen = !calBuilderOpen; try { localStorage.setItem("calBuilder", calBuilderOpen ? "1" : "0"); } catch (_) {} renderCalendar(box, true); } }, calBuilderOpen ? "‹" : "+");
  if (!calBuilderOpen) {
    const right0 = el("div", { class: "cal-right" }, ...views, ...(calMode !== "list" ? [] : agenda.length ? agenda : [el("p", { class: "muted" }, "No events in the next few weeks.")]));
    box.replaceChildren(el("div", { class: "two-pane cal-panes folded" }, el("div", { class: "cal-left folded" }, fold, el("span", { class: "cal-fold-label" }, data.canEdit ? "Add an event" : "More")), right0));
    return;
  }
  const left = el("div", { class: "cal-left" },
    el("div", { class: "cal-fold-row" }, fold),
    data.canEdit ? el("div", { class: "panel" }, el("h2", {}, "Add an event"), form) : null,
    settingsBtn);
  const right = el("div", { class: "cal-right" }, ...views, ...(calMode !== "list" ? [] : agenda.length ? agenda : [el("p", { class: "muted" }, "No events in the next few weeks.")]));
  box.replaceChildren(el("div", { class: "two-pane cal-panes" }, left, right));
  if (fill) { title.focus(); title.closest(".panel")?.scrollIntoView({ block: "nearest", behavior: "smooth" }); }
}
let calCanEdit = false;

// Any event, from any view: a popup with everything about it, and (for those who may
// change the calendar) Edit and Delete. Outside calendars' events are read-only.
const RRULE_EVERY = { "": "", "FREQ=DAILY": "day", "FREQ=WEEKLY;BYDAY=MO,TU,WE,TH,FR": "weekdays", "FREQ=WEEKLY": "week", "FREQ=WEEKLY;INTERVAL=2": "2 weeks", "FREQ=MONTHLY": "month", "FREQ=YEARLY": "year" };
const CAL_EVERY_TEXT = { "": "Once", day: "Every day", weekdays: "Weekdays", week: "Every week", "2 weeks": "Every 2 weeks", month: "Every month", year: "Every year" };
// Deleting an event: a repeating one asks which showings go. Gives the
// path to DELETE, or null when the person changes their mind.
function askDeleteEvent(occ) {
  const base = `/api/events/${encodeURIComponent(occ.id)}`;
  if (!occ.recurring) return Promise.resolve(confirm(`Delete "${occ.title}"?`) ? base : null);
  return new Promise((resolve) => {
    let picked = null;
    const dlg = el("dialog", { class: "event-dialog" });
    const pick = (scope) => { picked = scope === "all" ? base + "?scope=all" : `${base}?scope=${scope}&at=${occ.start}`; dlg.close(); };
    dlg.append(el("div", { class: "event-box" },
      el("h2", {}, `Delete "${occ.title}"?`),
      el("p", { class: "muted small" }, "It repeats. Which ones go?"),
      el("div", { class: "delete-scopes" },
        el("button", { type: "button", onclick: () => pick("one") }, "Only this one"),
        el("button", { type: "button", onclick: () => pick("after") }, "This and all after"),
        el("button", { type: "button", onclick: () => pick("before") }, "All before this one"),
        el("button", { type: "button", class: "danger", onclick: () => pick("all") }, "The whole series"),
        el("button", { type: "button", class: "secondary", onclick: () => dlg.close() }, "Cancel"))));
    dlg.addEventListener("close", () => { dlg.remove(); resolve(picked); });
    document.body.append(dlg);
    dlg.showModal();
  });
}
async function openEventDialog(occ, onChanged) {
  const people = lastMembers.filter((m) => m.role !== "dependent" && m.access !== "display");
  const dlg = el("dialog", { class: "event-dialog" });
  const close = () => dlg.close();
  let full = null;
  if (!occ.calendar) { try { full = await api("GET", `/api/events/${encodeURIComponent(occ.id)}`); } catch (_) {} }
  const canEdit = calCanEdit && !occ.calendar && full;
  const whoNames = (occ.who || []).map((id) => (people.find((p) => p.id === id) || lastMembers.find((p) => p.id === id) || {}).name).filter(Boolean);
  const when = () => {
    const s = new Date(occ.start), e = occ.end ? new Date(occ.end) : null;
    const day = s.toLocaleDateString([], { weekday: "long", day: "numeric", month: "long" });
    if (occ.allDay) return day + " · all day";
    return `${day} · ${s.toLocaleTimeString([], clockOpts())}${e ? " – " + e.toLocaleTimeString([], clockOpts()) : ""}`;
  };
  const every = full ? (RRULE_EVERY[full.rrule || ""] ?? "custom") : "";
  const view = () => {
    const rows = [
      el("div", { class: "event-when" }, el("span", { class: "cal-dot", style: `background:${calColor(occ)}` }), when()),
      occ.personal ? el("p", { class: "muted small" }, (occ.by && me.member && occ.by === me.member.id) ? "Personal: only you and the people you tag see it." : "Personal: shared with you.") : null,
      occ.calendar ? el("p", { class: "muted small" }, "From the outside calendar ", el("strong", {}, occ.calendar), ". Change it where it comes from.") : null,
      occ.recurring || (full && full.rrule) ? el("p", { class: "small" }, "Repeats: " + (CAL_EVERY_TEXT[every] || "on its own schedule")) : null,
      occ.where ? el("p", {}, el("strong", {}, "Where: "), occ.where) : null,
      whoNames.length ? el("p", {}, el("strong", {}, "Who: "), whoNames.join(", ")) : null,
      lostNote(full && full.lostWho),
      occ.notes ? el("p", { class: "event-notes" }, occ.notes) : null];
    const del = el("button", { type: "button", class: "danger-btn" }, "Delete");
    del.addEventListener("click", async () => {
      const path = await askDeleteEvent(occ);
      if (!path) return;
      try { await api("DELETE", path); close(); onChanged(); } catch (err) { alert(err.message); }
    });
    dlg.replaceChildren(el("div", { class: "event-box" },
      el("div", { class: "event-head" }, el("h2", { class: "grow" }, occ.title), el("button", { type: "button", class: "icon-btn", "aria-label": "Close", onclick: close }, "\u00d7")),
      ...rows.filter(Boolean),
      el("div", { class: "row" }, canEdit ? el("button", { type: "button", onclick: edit }, "Edit") : null, canEdit && occ.canDelete ? del : null,
        el("button", { type: "button", class: "secondary", onclick: close }, "Close"))));
  };
  const edit = () => {
    const [d0, t0] = (full.start || "").split("T");
    const [d1, t1e] = (full.end || "").split("T");
    const title = el("input", { value: full.title, maxlength: "100" });
    const day = el("input", { type: "date", value: d0 });
    const t1 = el("input", { type: "time", value: t0 || "17:00" });
    const t2 = el("input", { type: "time", value: t1e || "" });
    const allDay = el("input", { type: "checkbox", class: "switch", role: "switch", ...(full.allDay ? { checked: "" } : {}) });
    const where = el("input", { value: full.where || "", placeholder: "Where (optional)", maxlength: "100" });
    const rep = el("select", {}, ...Object.entries(CAL_EVERY_TEXT).map(([v, t]) => el("option", { value: v }, t)), every === "custom" ? el("option", { value: "custom" }, "As it is now") : null);
    rep.value = every;
    const notes = el("textarea", { rows: "3", maxlength: "2000", placeholder: "Notes (optional)" }, full.notes || "");
    // Only its maker moves an event between their own calendar and the family's (Just me, in Who).
    const mine = !!(me.member && full.by === me.member.id && me.member.access !== "display");
    const who = whoPicker(people, full.who || [], { none: "The whole family (and the TV)", ...(mine ? { justMe: !!full.personal } : {}) });
    const times = el("div", { class: "row" }, el("label", {}, "From", t1), el("label", {}, "To", t2));
    const sync = () => { times.hidden = allDay.checked; };
    allDay.addEventListener("change", sync); sync();
    const form = el("form", { class: "upkeep-add" },
      el("div", { class: "event-head" }, el("h2", { class: "grow" }, "Edit event"), el("button", { type: "button", class: "icon-btn", "aria-label": "Close", onclick: close }, "\u00d7")),
      el("label", {}, "What", title),
      el("div", { class: "row" }, el("label", {}, "Day", day), el("label", { class: "switch-label" }, allDay, "All day")), times,
      el("div", { class: "row" }, el("label", { class: "grow" }, "Where", where), el("label", {}, "Repeats", rep)),
      who, el("div", { class: "muted small" }, "Tag some people to keep it to them."), el("label", {}, "Notes", notes),
      full.rrule ? el("p", { class: "muted small" }, "Changes apply every time it repeats.") : null,
      el("div", { class: "row" }, el("button", { type: "submit" }, "Save"), el("button", { type: "button", class: "secondary", onclick: view }, "Cancel")));
    form.addEventListener("submit", async (ev) => {
      ev.preventDefault();
      if (!title.value.trim() || !day.value) return;
      const body = { title: title.value.trim(), start: allDay.checked ? day.value : `${day.value}T${t1.value}`, end: allDay.checked ? "" : (t2.value ? `${day.value}T${t2.value}` : ""),
        where: where.value.trim(), notes: notes.value.trim(), who: who.chosen() };
      if (mine) body.personal = who.justMe();
      if (rep.value !== "custom") body.every = rep.value;
      try { await api("POST", `/api/events/${encodeURIComponent(occ.id)}`, body); close(); toast("Saved"); onChanged(); } catch (err) { alert(err.message); }
    });
    dlg.replaceChildren(el("div", { class: "event-box" }, form));
    title.focus();
  };
  view();
  dlg.addEventListener("close", () => dlg.remove());
  dlg.addEventListener("click", (ev) => { if (ev.target === dlg) close(); }); // a click outside closes it
  document.body.append(dlg); dlg.showModal();
}

// A tag that no longer matches anyone (they left, or the name changed): the item stays with the
// people it can still name, not the whole family; say so, so its maker can pick again.
function lostNote(lost) {
  return lost && lost.length ? el("p", { class: "muted small lost-tag" }, `Tagged ${lost.join(", ")}, who isn't in the family now, so it isn't shared with everyone. Pick people again to share it.`) : null;
}

// Tagging people: a closed bar saying who's picked; open it for a list of the family, one person
// a row, tapped to pick or unpick (lit when picked). Everyone at the top picks them all (and the
// family displays too); unpicking anyone then leaves just the rest. chosen() is the ids picked.
// opts.none: what nobody picked means here ("The whole family"); opts.label: the bar's name.
let whoPickerN = 0;
function whoPicker(people, picked = [], opts = {}) {
  const everyoneIds = lastMembers.filter((m) => m.role !== "dependent" && (m.role !== "friend" || people.some((p) => p.id === m.id))).map((m) => m.id);
  const listId = "who-list-" + (++whoPickerN);
  // opts.justMe (the calendar): a "Just me" row, for my own calendar. Others can still be tagged
  // with it (they see it too); Everyone and Just me turn each other off.
  const mine = opts.justMe !== undefined ? el("button", { type: "button", class: "who-row just-me", "aria-pressed": String(!!opts.justMe) }, avatarOf(me.member || {}), el("span", { class: "grow" }, "Just me (my own calendar)")) : null;
  const all = el("button", { type: "button", class: "who-row everyone", "aria-pressed": "false" }, el("span", { class: "avatar" }, "★"), el("span", { class: "grow" }, "Everyone"));
  const rows = people.map((m) => el("button", { type: "button", class: "who-row", "data-id": m.id, "aria-pressed": String(picked.includes(m.id)) }, avatarOf(m), el("span", { class: "grow" }, m.name)));
  const chosenText = el("span", { class: "who-chosen" });
  const bar = el("button", { type: "button", class: "who-bar", "aria-expanded": "false", "aria-controls": listId },
    el("span", { class: "who-label" }, opts.label || "Who"), chosenText, el("span", { class: "who-chev", "aria-hidden": "true" }, "▾"));
  const list = el("div", { class: "who-list", id: listId, role: "group", "aria-label": opts.label || "Who", hidden: "" }, ...(opts.noAll ? [] : [all]), ...(mine ? [mine] : []), ...rows);
  const box = el("div", { class: "who-pick" }, bar, list);
  const on = (b) => b.getAttribute("aria-pressed") === "true";
  const summary = () => {
    const ids = rows.filter(on).map((b) => b.dataset.id);
    if (on(all) && !opts.noAll) return "Everyone";
    const names = ids.map((id) => (people.find((m) => m.id === id) || {}).name).filter(Boolean);
    if (mine && on(mine)) return names.length ? "Me, " + names.slice(0, 3).join(", ") + (names.length > 3 ? ` and ${names.length - 3} more` : "") : "Just me";
    if (!ids.length) return opts.none || "Nobody yet";
    return names.length > 3 ? `${names.slice(0, 3).join(", ")} and ${names.length - 3} more` : names.join(", ");
  };
  // Everyone is lit exactly when every row is.
  const sync = () => { all.setAttribute("aria-pressed", String(rows.length > 0 && rows.every(on))); chosenText.textContent = summary(); };
  bar.addEventListener("click", () => { const open = list.hidden; list.hidden = !open; bar.setAttribute("aria-expanded", String(open)); });
  all.addEventListener("click", () => { const to = !on(all); rows.forEach((b) => b.setAttribute("aria-pressed", String(to))); if (to && mine) mine.setAttribute("aria-pressed", "false"); sync(); });
  if (mine) mine.addEventListener("click", () => { const to = !on(mine); mine.setAttribute("aria-pressed", String(to)); if (to && on(all)) rows.forEach((b) => b.setAttribute("aria-pressed", "false")); sync(); });
  rows.forEach((b) => b.addEventListener("click", () => { b.setAttribute("aria-pressed", String(!on(b))); sync(); }));
  box.addEventListener("keydown", (ev) => { if (ev.key === "Escape" && !list.hidden) { ev.stopPropagation(); list.hidden = true; bar.setAttribute("aria-expanded", "false"); bar.focus(); } });
  sync();
  box.set = (ids) => { rows.forEach((b) => b.setAttribute("aria-pressed", String(ids.includes(b.dataset.id)))); sync(); };
  // Everyone over the whole family also takes in the family displays (so the TV shows it); over
  // a narrower list (only the children, say) it's just that list.
  const whole = lastMembers.filter(inFamily).every((m) => people.some((p) => p.id === m.id));
  box.chosen = () => on(all) && whole ? everyoneIds : rows.filter(on).map((b) => b.dataset.id);
  box.justMe = () => !!mine && on(mine);
  return box;
}

// Meetings: family meetings. Parents write a short agenda ("## Topic", lines about it,
// "- Job @Name", "> note"); the family clicks through it, hands out jobs and keeps notes;
// then the jobs go onto the Lists.
let meetingOpen = null; // the meeting being presented: { m, at }
// The meeting being built or changed, kept here so the page's refresh never loses it.
let meetingDraft = null, meetingsDrawn = "";
async function renderMeetings(box, editingId = null) {
  if (box.contains(document.activeElement) && document.activeElement.matches("input, textarea, select")) return;
  let d;
  try { d = await api("GET", "/api/meetings"); } catch (err) { box.replaceChildren(el("p", { class: "muted" }, err.message)); return; }
  if (box.dataset.module !== "meetings") return;
  const people = lastMembers.filter(inFamily);
  if (meetingOpen) { meetingsDrawn = ""; presentMeeting(box, d, people); return; }
  if (editingId) {
    const m = d.meetings.find((x) => x.id === editingId);
    if (m) meetingDraft = { id: m.id, title: m.title, date: m.date, slides: m.slides.map((sl) => ({ ...sl, jobs: sl.jobs.map((j) => ({ ...j })), notes: [...(sl.notes || [])], options: (sl.options || []).map((o) => o.text) })) };
  }
  // The refresh comes by every few seconds: redraw only when something changed.
  const sig = JSON.stringify([d, meetingDraft && meetingDraft.id, !!meetingDraft]);
  if (!editingId && sig === meetingsDrawn && box.childElementCount) return;
  meetingsDrawn = sig;
  const parts = [];
  if (!d.meetings.length) parts.push(el("p", { class: "muted" }, d.canEdit ? "No meetings yet. Make one below, or ask Steward (\"set up a family meeting about the holidays and chores\")." : "No meetings yet."));
  parts.push(el("ul", { class: "list" }, ...d.meetings.map((m) => {
    const jobs = m.slides.reduce((n, s) => n + s.jobs.length, 0);
    const start = el("button", { type: "button", class: "tonal" }, "Preview");
    start.addEventListener("click", () => { meetingOpen = { id: m.id, at: 0 }; renderMeetings(box); });
    const edit = d.canEdit ? el("button", { type: "button", class: "secondary" }, "Edit") : null;
    if (edit) edit.addEventListener("click", () => renderMeetings(box, m.id));
    return el("li", {}, el("div", { class: "grow" }, el("div", { class: "title" }, m.title),
      el("div", { class: "sub" }, [m.date, `${m.slides.length} ${m.slides.length === 1 ? "slide" : "slides"}`, jobs ? `${jobs} ${jobs === 1 ? "job" : "jobs"}` : null].filter(Boolean).join(" · ") + " — " + m.slides.map((s) => s.title).join(", "))), start, edit);
  })));
  if (d.canEdit) {
    if (!meetingDraft) meetingDraft = { id: "", title: "", date: new Date().toISOString().slice(0, 10), slides: [] };
    parts.push(el("h2", {}, meetingDraft.id ? "Edit the meeting" : "New meeting"), meetingBuilder(box, meetingDraft, people));
  }
  box.replaceChildren(...parts);
}
const meetingRedraw = (box) => { meetingsDrawn = ""; renderMeetings(box); };

// The meeting builder: slides added from the list on the left, the deck on the right.
// Presets fill themselves in (the calendar, jobs, a vote); Custom is just a heading and text.
const MEETING_SECTIONS = [
  ["custom", "Custom", "A heading and some text, nothing else."],
  ["wins", "Wins and thank-yous", "Go round the family: something good from the week, or a thank-you."],
  ["coming", "Coming up", "The next two weeks' events from the calendar, to talk through."],
  ["jobs", "Jobs to hand out", "Give each job to someone, or ask for a volunteer. They go to Checklists at the end."],
  ["vote", "A vote", "A question with choices; everyone taps their pick."],
  ["", "A topic", "Something to talk about, with jobs if any come up."],
];
// meetingSlideDrag: the card follows the pointer; the cards it passes slide aside to show where
// it'll land. done(to) with the new place on release (the same place: nothing moved).
function meetingSlideDrag(ev, list, card, from, done) {
  if (ev.button !== 0) return;
  ev.preventDefault();
  const cards = [...list.children];
  // What scrolls: the page, or (narrow screens) a panel inside it.
  let sc = list.parentElement;
  while (sc && sc !== document.body && !(/(auto|scroll)/.test(getComputedStyle(sc).overflowY) && sc.scrollHeight > sc.clientHeight)) sc = sc.parentElement;
  if (!sc || sc === document.body) sc = document.scrollingElement;
  const box = () => sc === document.scrollingElement ? { top: 0, bottom: innerHeight } : sc.getBoundingClientRect();
  // Places on the page (not the window), so they hold while the page scrolls under the drag.
  const rects = cards.map((c) => { const r = c.getBoundingClientRect(); return { top: r.top + sc.scrollTop, height: r.height }; });
  const gap = cards.length > 1 ? rects[1].top - rects[0].top - rects[0].height : 8;
  const h = rects[from].height + gap;
  const y0 = ev.clientY + sc.scrollTop;
  let y = ev.clientY, to = from, edge = 0;
  card.classList.add("dragging");
  cards.forEach((c) => { if (c !== card) c.style.transition = "transform .15s ease"; });
  const place = () => {
    // Kept within the list: from the first card's place to the last's.
    const dy = Math.max(rects[0].top - rects[from].top, Math.min(rects[rects.length - 1].top + rects[rects.length - 1].height - rects[from].top - rects[from].height, y + sc.scrollTop - y0));
    card.style.transform = `translateY(${dy}px)`;
    const mid = rects[from].top + rects[from].height / 2 + dy;
    to = from;
    rects.forEach((r, k) => {
      if (k < from && mid <= r.top + r.height / 2) to = Math.min(to, k);
      if (k > from && mid >= r.top + r.height / 2) to = Math.max(to, k);
    });
    cards.forEach((c, k) => {
      if (c === card) return;
      c.style.transform = k >= to && k < from ? `translateY(${h}px)` : k <= to && k > from ? `translateY(${-h}px)` : "";
    });
  };
  // Near the top or bottom of the window, the page scrolls along.
  const roll = () => {
    if (!edge) return;
    // Only as far as the list goes: not past its first or last card.
    const l = list.getBoundingClientRect(), b = box();
    if ((edge < 0 && l.top >= b.top + 8) || (edge > 0 && l.bottom <= b.bottom - 8)) { edge = 0; return; }
    const before = sc.scrollTop;
    sc.scrollTop += edge;
    if (sc.scrollTop !== before) place();
    requestAnimationFrame(roll);
  };
  const onMove = (e) => {
    y = e.clientY;
    const was = edge;
    const b = box();
    edge = y < b.top + 60 ? -12 : y > b.bottom - 60 ? 12 : 0;
    if (edge && !was) requestAnimationFrame(roll);
    place();
  };
  const onUp = () => {
    edge = 0;
    removeEventListener("pointermove", onMove);
    removeEventListener("pointerup", onUp);
    removeEventListener("pointercancel", onUp);
    cards.forEach((c) => { c.style.transform = ""; c.style.transition = ""; });
    card.classList.remove("dragging");
    done(to);
  };
  addEventListener("pointermove", onMove);
  addEventListener("pointerup", onUp);
  addEventListener("pointercancel", onUp);
}
function meetingBuilder(box, draft, people) {
  const slides = draft.slides;
  const title = el("input", { maxlength: "80", value: draft.title, placeholder: "Meeting from " + new Date((draft.date || new Date().toISOString().slice(0, 10)) + "T12:00").toLocaleDateString([], { month: "long", day: "numeric", year: "numeric" }) });
  title.addEventListener("input", () => { draft.title = title.value; });
  const date = el("input", { type: "date", value: draft.date });
  date.addEventListener("input", () => { draft.date = date.value; });
  const list = el("div", { class: "meeting-slides" });
  const sectionName = (k) => (MEETING_SECTIONS.find(([id]) => id === (k || "")) || [, "A topic"])[1];
  const draw = () => list.replaceChildren(...(slides.length ? [] : [el("div", { class: "panel muted meeting-empty" }, "Add slides from the list. They show here in order.")]), ...slides.map((sl, i) => {
    const t = el("input", { value: sl.title, maxlength: "80", "aria-label": "Heading" });
    t.addEventListener("input", () => { sl.title = t.value; });
    const move = (by) => { const j = i + by; if (j < 0 || j >= slides.length) return; [slides[i], slides[j]] = [slides[j], slides[i]]; draw(); };
    const body = [];
    if (!sl.kind || sl.kind === "coming" || sl.kind === "custom") {
      const tx = el("textarea", { rows: sl.kind === "coming" ? "5" : "3", placeholder: sl.kind === "custom" ? "The text on the slide" : "What to talk about (optional)" }, sl.text || "");
      tx.addEventListener("input", () => { sl.text = tx.value; });
      body.push(tx);
    }
    if (sl.kind === "jobs" || !sl.kind) {
      body.push(el("div", { class: "muted small" }, "Jobs"), ...sl.jobs.map((j, k) => {
        const jt = el("input", { value: j.text, placeholder: "e.g. Vacuum the stairs", maxlength: "120", "data-item": `${i}:${k}` });
        jt.addEventListener("input", () => { j.text = jt.value; });
        // Enter: the next job, ready to type (no clicking or tabbing).
        jt.addEventListener("keydown", (ev) => { if (ev.key === "Enter" && !ev.isComposing) { ev.preventDefault(); if (!jt.value.trim()) return; sl.jobs.splice(k + 1, 0, { text: "", who: "" }); draw(); list.querySelector(`[data-item="${i}:${k + 1}"]`)?.focus(); } });
        const who = el("select", {}, el("option", { value: "" }, "Ask for a volunteer"), ...people.map((p) => el("option", { value: p.id }, p.name)));
        who.value = j.who || "";
        who.addEventListener("change", () => { j.who = who.value; });
        return el("div", { class: "row job-row" }, jt, who, el("button", { type: "button", class: "icon-btn", "aria-label": "Remove", onclick: () => { sl.jobs.splice(k, 1); draw(); } }, iconNode("close")));
      }), el("button", { type: "button", class: "link add-item", onclick: () => { sl.jobs.push({ text: "", who: "" }); draw(); list.querySelector(`[data-item="${i}:${sl.jobs.length - 1}"]`)?.focus(); } }, "+ Add a job"));
    }
    if (sl.kind === "vote") {
      body.push(el("div", { class: "muted small" }, "Choices"), ...sl.options.map((o, k) => {
        const ot = el("input", { value: o, placeholder: `Choice ${k + 1}`, maxlength: "80", "data-item": `${i}:${k}` });
        ot.addEventListener("input", () => { sl.options[k] = ot.value; });
        ot.addEventListener("keydown", (ev) => { if (ev.key === "Enter" && !ev.isComposing) { ev.preventDefault(); if (!ot.value.trim()) return; sl.options.splice(k + 1, 0, ""); draw(); list.querySelector(`[data-item="${i}:${k + 1}"]`)?.focus(); } });
        return el("div", { class: "row job-row" }, ot, el("button", { type: "button", class: "icon-btn", "aria-label": "Remove", onclick: () => { sl.options.splice(k, 1); draw(); } }, iconNode("close")));
      }), el("button", { type: "button", class: "link add-item", onclick: () => { sl.options.push(""); draw(); list.querySelector(`[data-item="${i}:${sl.options.length - 1}"]`)?.focus(); } }, "+ Add a choice"));
    }
    if (sl.kind === "wins") body.push(el("p", { class: "muted small" }, "During the meeting, each person's win or thank-you is added here: " + people.map((p) => p.name).join(", ") + "."));
    // Drag the handle to move the slide; the others slide out of the way as it goes. Arrow keys
    // on the handle move it one place, for keyboards.
    const grip = el("button", { type: "button", class: "slide-grip", title: "Drag to move", "aria-label": `Move slide ${i + 1} (arrow keys)` }, "⠿");
    grip.addEventListener("keydown", (ev) => {
      const by = ev.key === "ArrowUp" ? -1 : ev.key === "ArrowDown" ? 1 : 0;
      if (!by) return;
      ev.preventDefault(); move(by);
      list.children[i + by]?.querySelector(".slide-grip")?.focus();
    });
    grip.addEventListener("pointerdown", (ev) => meetingSlideDrag(ev, list, card, i, (to) => { if (to !== i) { slides.splice(to, 0, ...slides.splice(i, 1)); draw(); } }));
    const card = el("div", { class: "panel meeting-slide-edit" },
      el("div", { class: "row" }, grip, el("span", { class: "muted small" }, String(i + 1)), el("span", { class: "badge" }, sectionName(sl.kind)), el("span", { class: "grow" }),
        el("button", { type: "button", class: "icon-btn", title: "Remove this slide", "aria-label": "Remove this slide", onclick: () => { slides.splice(i, 1); draw(); } }, iconNode("trash"))),
      t, ...body);
    return card;
  }));
  const addButtons = el("div", { class: "meeting-add" }, ...MEETING_SECTIONS.map(([kind, name, hint]) => el("button", { type: "button", class: "meeting-add-btn", onclick: async () => {
    const sl = { title: kind === "custom" ? "" : name, kind, text: "", jobs: [], notes: [], options: kind === "vote" ? ["", ""] : [] };
    if (kind === "coming") {
      // Next week's events, from the Calendar.
      const from = new Date(); from.setHours(0, 0, 0, 0);
      try {
        const ev = (await api("GET", `/api/events?from=${from.getTime()}&to=${from.getTime() + 15 * 86400000}`)).events || [];
        sl.text = ev.slice(0, 30).map((e) => `- ${new Date(e.start).toLocaleDateString([], { weekday: "short", day: "numeric" })}${e.allDay ? "" : " " + new Date(e.start).toLocaleTimeString([], clockOpts())}: ${e.title}`).join("\n") || "No events next week.";
      } catch (_) { sl.text = ""; }
    }
    if (kind === "jobs") sl.jobs.push({ text: "", who: "" });
    slides.push(sl); draw();
    const last = list.lastElementChild; if (last) { last.scrollIntoView({ block: "nearest", behavior: "smooth" }); last.querySelector("input")?.focus(); }
  } }, el("span", { class: "title" }, "+ " + name), el("span", { class: "sub" }, hint))));
  draw();
  const done = () => { meetingDraft = null; meetingRedraw(box); };
  const side = el("div", { class: "panel meeting-side" },
    el("label", {}, "Title", title), el("label", {}, "Date", date),
    el("div", { class: "muted small" }, "Add a slide"), addButtons,
    el("button", { type: "submit" }, draft.id ? "Save meeting" : "Make the meeting"),
    draft.id || slides.length ? el("button", { type: "button", class: "secondary", onclick: done }, draft.id ? "Cancel" : "Start over") : null,
    draft.id ? el("button", { type: "button", class: "link danger", onclick: async () => { if (confirm(`Remove "${draft.title}"?`)) { await api("POST", `/api/meetings/${draft.id}/delete`).catch(() => {}); done(); } } }, "Remove meeting") : null);
  const form = el("form", { class: "meeting-build" }, side, list);
  form.addEventListener("submit", async (ev) => {
    ev.preventDefault();
    if (!slides.length) { alert("Add a slide first."); return; }
    const body = { title: draft.title.trim(), date: draft.date, slides: slides.map((sl) => ({ title: (sl.title || "").trim() || sectionName(sl.kind), kind: sl.kind || "", text: sl.text || "",
      jobs: sl.jobs.filter((j) => j.text.trim()), options: (sl.options || []).filter((o) => o.trim()), notes: sl.notes || [] })) };
    try { await api(draft.id ? "PUT" : "POST", draft.id ? `/api/meetings/${draft.id}` : "/api/meetings", body); done(); } catch (err) { alert(err.message); }
  });
  return form;
}

// What applying a meeting would do now (the server works out the same: meeting_end.go).
function meetingPendingOf(m) {
  const p = { jobs: [], stars: [], votes: [], unassigned: 0 };
  for (const sl of m.slides) {
    for (const j of sl.jobs) { if (j.sent) continue; if (!j.who) p.unassigned++; else p.jobs.push({ slide: sl.title, text: j.text, who: j.who }); }
    for (const st of sl.stars || []) if (!st.given) p.stars.push({ slide: sl.title, ...st });
    if ((sl.options || []).length && !(sl.notes || []).some((n) => n.startsWith("Decided: "))) {
      const best = Math.max(0, ...sl.options.map((o) => o.votes.length));
      const top = sl.options.filter((o) => best && o.votes.length === best).map((o) => o.text);
      if (top.length === 1) p.votes.push({ slide: sl.title, winner: top[0] }); else if (top.length > 1) p.votes.push({ slide: sl.title, tied: top });
    }
  }
  return p;
}

// Stars for work done well, staged during the meeting and given when it's applied.
function meetingStarsBox(m, at, people, act, parent) {
  const sl = m.slides[at];
  const nameOf = (id) => (people.find((p) => p.id === id) || {}).name || "?";
  const who = el("select", { "aria-label": "Stars for" }, ...people.map((p) => el("option", { value: p.id }, p.name)));
  const n = el("input", { type: "number", min: "1", max: "20", value: "1", class: "points-in", "aria-label": "Stars" });
  const why = el("input", { placeholder: "For… (optional)", maxlength: "100" });
  const f = el("form", { class: "row" }, el("span", {}, "⭐"), who, n, el("label", { class: "grow" }, why), el("button", { type: "submit", class: "secondary" }, "Give"));
  f.addEventListener("submit", (ev) => { ev.preventDefault(); act("POST", `/api/meetings/${m.id}/slides/${at}/stars`, { who: who.value, stars: Number(n.value) || 1, for: why.value.trim() }); });
  const rows = (sl.stars || []).map((st) => el("li", {}, el("span", {}, "⭐ " + st.stars), el("div", { class: "grow" }, el("div", { class: "title" }, nameOf(st.who)), st.for ? el("div", { class: "sub" }, st.for) : null),
    // Given ones are on the person's stars: a parent can take them back (it's in the feed).
    st.given ? el("span", { class: "row" }, el("span", { class: "muted small" }, "given"), parent ? el("button", { type: "button", class: "link danger", onclick: () => { if (confirm(`Take ${st.stars} ★ back from ${nameOf(st.who)}?`)) act("POST", `/api/meetings/${m.id}/slides/${at}/stars`, { who: st.who, stars: 0 }); } }, "Take back") : null) : el("button", { type: "button", class: "link danger", onclick: () => act("POST", `/api/meetings/${m.id}/slides/${at}/stars`, { who: st.who, stars: 0 }) }, "Remove")));
  return el("div", { class: "meeting-stars" }, el("h2", {}, "Stars for work done well"), rows.length ? el("ul", { class: "list compact" }, ...rows) : null, f,
    el("p", { class: "muted small" }, "Given when the meeting's changes are applied."));
}

// The end of the deck: what it settled, and "Apply changes & end meeting".
function meetingEndBox(m, people, done) {
  const nameOf = (id) => (people.find((p) => p.id === id) || {}).name || "?";
  const p = meetingPendingOf(m);
  const items = [
    ...p.jobs.map((j) => el("li", {}, `📋 ${j.text} → ${nameOf(j.who)}'s to-dos`)),
    ...p.stars.map((st) => el("li", {}, `⭐ ${st.stars} for ${nameOf(st.who)}${st.for ? " (" + st.for + ")" : ""}`)),
    ...p.votes.map((v) => el("li", {}, v.winner ? `🗳 ${v.slide}: ${v.winner}` : `🗳 ${v.slide}: tied (${v.tied.join(", ")}): not decided`)),
  ];
  const apply = el("button", { type: "button" }, m.ended ? "Apply what's left" : "Apply changes & end meeting");
  apply.addEventListener("click", async () => {
    apply.disabled = true;
    try {
      const r = await api("POST", `/api/meetings/${m.id}/end`);
      const a = r.applied || {};
      const said = [a.jobs ? `${a.jobs} job${a.jobs === 1 ? "" : "s"} sent` : "", a.stars ? `${a.stars} star${a.stars === 1 ? "" : "s"} given` : "", a.votes ? `${a.votes} vote${a.votes === 1 ? "" : "s"} decided` : ""].filter(Boolean);
      alert((said.length ? said.join(", ") + "." : "Nothing new to apply.") + ((r.waiting || []).length ? "\nStill waiting: " + r.waiting.join("; ") + "." : ""));
      done(r.meeting);
    } catch (err) { alert(err.message); apply.disabled = false; }
  });
  return el("div", { class: "panel meeting-end" }, el("h2", {}, m.ended ? `Ended ${m.ended}` : "Before you finish"),
    items.length ? el("ul", { class: "list compact" }, ...items) : el("p", { class: "muted small" }, m.ended ? "Everything's applied." : "Nothing to apply yet: give jobs, stars or votes on the slides."),
    p.unassigned ? el("p", { class: "muted small" }, `${p.unassigned} job${p.unassigned === 1 ? "" : "s"} nobody took will stay on the slides.`) : null,
    el("div", { class: "row" }, apply));
}

async function presentMeeting(box, d, people) {
  let m = d.meetings.find((x) => x.id === meetingOpen.id);
  if (!m) { meetingOpen = null; renderMeetings(box); return; }
  const draw = () => {
    const at = Math.min(meetingOpen.at, Math.max(0, m.slides.length - 1));
    const s = m.slides[at];
    const act = async (method, path, body) => { try { m = (await api(method, path, body)).meeting; draw(); } catch (err) { alert(err.message); } };
    const back = el("button", { type: "button", class: "secondary" }, "Close");
    back.addEventListener("click", () => { meetingOpen = null; meetingRedraw(box); });
    if (!s) { box.replaceChildren(el("p", {}, "This meeting has no topics yet."), back); return; }
    const jobs = el("ul", { class: "list" }, ...s.jobs.map((j, k) => {
      const pick = el("select", { class: "who" }, el("option", { value: "" }, "Needs a volunteer"), ...people.map((p) => el("option", { value: p.id }, p.name)));
      pick.value = j.who || "";
      pick.disabled = !d.canRun;
      pick.addEventListener("change", () => act("POST", `/api/meetings/${m.id}/slides/${at}/jobs/${k}`, { who: pick.value }));
      const rm = d.canRun ? el("button", { type: "button", class: "link danger" }, "Remove") : null;
      if (rm) rm.addEventListener("click", () => act("POST", `/api/meetings/${m.id}/slides/${at}/jobs/${k}`, { remove: true }));
      return el("li", {}, el("span", {}, j.sent ? "📋" : "○"), el("div", { class: "grow" }, el("div", { class: "title" }, j.text)), pick, rm);
    }));
    const add = (kind, placeholder) => {
      const input = el("input", { placeholder, maxlength: kind === "jobs" ? "120" : "300" });
      const f = el("form", { class: "row" }, el("label", { class: "grow" }, input), el("button", { type: "submit", class: "secondary" }, "Add"));
      f.addEventListener("submit", (ev) => { ev.preventDefault(); if (input.value.trim()) act("POST", `/api/meetings/${m.id}/slides/${at}/${kind}`, { text: input.value.trim() }); });
      return f;
    };
    const prev = el("button", { type: "button", class: "secondary" }, "‹ Back");
    prev.disabled = at === 0;
    prev.addEventListener("click", () => { meetingOpen.at = at - 1; draw(); });
    const next = el("button", { type: "button" }, "Next ›");
    next.disabled = at >= m.slides.length - 1;
    next.addEventListener("click", () => { meetingOpen.at = at + 1; draw(); });
    // At the end of the deck: what the meeting settled, and one button to apply it all.
    const last = at === m.slides.length - 1;
    const send = d.canRun && last ? meetingEndBox(m, people, (got) => { m = got; draw(); }) : null;
    // A vote: each choice with who picked it; pick a person, then tap their choice.
    let voteBox = null;
    if (s.kind === "vote" && (s.options || []).length) {
      const voter = el("select", { "aria-label": "Who's voting" }, ...people.map((p) => el("option", { value: p.id }, p.name)));
      const nameOf2 = (id) => (people.find((p) => p.id === id) || {}).name || "";
      const most = Math.max(1, ...s.options.map((o) => o.votes.length));
      voteBox = el("div", { class: "vote" }, el("label", {}, "Voting: ", voter), ...s.options.map((o, k) => el("button", { type: "button", class: "vote-choice", onclick: () => act("POST", `/api/meetings/${m.id}/slides/${at}/vote`, { option: k, who: voter.value }) },
        el("span", { class: "grow" }, o.text), el("span", { class: "vote-bar", style: `--w:${Math.round(100 * o.votes.length / most)}%` }), el("span", { class: "muted small" }, o.votes.length ? `${o.votes.length}: ${o.votes.map(nameOf2).join(", ")}` : "no votes"))));
    }
    // Wins and thank-yous: one per person, as notes ("Sam: scored a goal").
    let winBox = null;
    if (s.kind === "wins" && d.canRun) {
      const who = el("select", {}, ...people.map((p) => el("option", { value: p.name }, p.name)));
      const what = el("input", { placeholder: "Something good this week, or a thank-you", maxlength: "200" });
      const f = el("form", { class: "row" }, who, el("label", { class: "grow" }, what), el("button", { type: "submit", class: "secondary" }, "Add"));
      f.addEventListener("submit", (ev) => { ev.preventDefault(); if (what.value.trim()) act("POST", `/api/meetings/${m.id}/slides/${at}/notes`, { text: `${who.value}: ${what.value.trim()}` }); });
      winBox = f;
    }
    // Jobs on topic and job slides; notes on topics (Coming up, votes and wins have their own).
    const hasJobs = !s.kind || s.kind === "jobs", hasNotes = !s.kind;
    box.replaceChildren(...[
      // Back and Next stay put at the top, whatever the slide holds.
      el("div", { class: "row meeting-nav" }, el("h2", { class: "grow" }, m.title), prev, el("span", { class: "muted small meeting-at" }, `${at + 1} of ${m.slides.length}`), next, back),
      el("div", { class: "panel slide" }, el("h1", { class: "slide-title" }, s.title), s.text ? el("p", { class: "slide-text" }, s.text) : null, voteBox, winBox),
      ...(hasJobs ? [el("h2", {}, "Jobs"), s.jobs.length ? jobs : el("p", { class: "muted small" }, "None yet."), d.canRun ? add("jobs", "Add a job") : null] : []),
      ...(hasNotes ? [el("h2", {}, "Notes"), ...(s.notes.length ? s.notes.map((n) => el("p", {}, "• " + n)) : [el("p", { class: "muted small" }, "None yet.")]), d.canRun ? add("notes", "Add a note") : null] : []),
      d.canRun && (hasJobs || s.kind === "wins") ? meetingStarsBox(m, at, people, act, d.canEdit) : null,
      send].filter(Boolean));
  };
  draw();
}
document.addEventListener("keydown", (e) => {
  if (!meetingOpen || viewFromHash() !== "meetings" || e.target.matches("input, textarea, select")) return;
  if (e.key === "ArrowRight" || e.key === "ArrowLeft") {
    const btn = [...document.querySelectorAll("main:not([hidden]) button")].find((b) => b.textContent === (e.key === "ArrowRight" ? "Next ›" : "‹ Back"));
    if (btn && !btn.disabled) btn.click();
  }
});

// Routines: routines, and who's on which now.
// Routines: the builder on the left (a new routine, or the one you're changing), the
// bank of saved routines on the right: switch each on (it repeats at its time) or
// off (kept for later), start one now for someone, change or delete it.
let routineEdit = null;
const DAY_KEYS = [["mon", "Mon"], ["tue", "Tue"], ["wed", "Wed"], ["thu", "Thu"], ["fri", "Fri"], ["sat", "Sat"], ["sun", "Sun"]];
async function renderRoutines(box, force = false) {
  let d;
  try { d = await api("GET", "/api/routines"); } catch (err) { box.replaceChildren(el("p", { class: "muted" }, err.message)); return; }
  if (box.dataset.module !== "routines") return; // the page changed while loading
  if (!force && box.contains(document.activeElement) && document.activeElement.matches("input, textarea, select")) return;
  const redraw = () => renderRoutines(box, true);
  const act = async (method, path, body) => { try { await api(method, path, body); redraw(); } catch (err) { alert(err.message); } };
  const name = (id) => (personById(id) || {}).name || "?";
  const people = lastMembers.filter(inFamily);
  const active = d.active || {};
  const onFor = (r) => Object.entries(active).filter(([, ids]) => ids.includes(r.id)).map(([who]) => name(who));
  // The builder
  const ed = routineEdit && d.routines.find((r) => r.id === routineEdit) || null;
  const title = el("input", { placeholder: "e.g. Bedtime, Tidy up, Leaving the house", maxlength: "60", value: ed ? ed.title : "" });
  // How it comes round: started by hand, all day on its days, or from a start time to an end time.
  const mode = el("select", { "aria-label": "When it's on" }, el("option", { value: "timed" }, "Repeats, from a start time to an end time"),
    el("option", { value: "allday" }, "Repeats, on all day"), el("option", { value: "hand" }, "Only when you start it"));
  mode.value = ed ? (ed.allDay ? "allday" : ed.starts ? "timed" : "hand") : "timed";
  const repeats = () => mode.value !== "hand";
  const starts = el("input", { type: "time", value: ed && ed.starts ? ed.starts : "19:30" });
  const days = el("div", { class: "toggles" }, ...DAY_KEYS.map(([k, t]) => {
    // A new routine starts with every day off: switch on the days it comes round.
    const on = ed && (ed.starts || ed.allDay) ? !(ed.days || []).length || (ed.days || []).includes(k) : false;
    const b = el("button", { type: "button", class: "toggle", "data-day": k, "aria-pressed": String(on) }, t);
    b.addEventListener("click", () => b.setAttribute("aria-pressed", b.getAttribute("aria-pressed") === "true" ? "false" : "true"));
    return b;
  }));
  const ends = el("input", { type: "time", value: ed && ed.ends ? ed.ends : "20:30" });
  const times = el("div", {}, el("div", { class: "row" }, el("label", {}, "Starts at", starts), el("label", {}, "Ends at", ends)),
    el("div", { class: "muted small" }, "An end time before the start is after midnight (it has to end before the family's day does: Settings → Server and backup → Time)."));
  const timeBox = el("div", {}, times, el("div", { class: "muted small" }, "Repeat weekly on"), days);
  const syncTimed = () => { timeBox.hidden = !repeats(); times.hidden = mode.value !== "timed"; };
  mode.addEventListener("change", syncTimed); syncTimed();
  const who = whoPicker(people, ed ? ed.who : (me.member && me.member.access !== "display" ? [me.member.id] : []), { label: "For", none: "Everyone" });
  // Other starts and ends, tucked away: on only once someone's at a place; ending early when they
  // leave one, or once they've done every step. Whichever end comes first wins.
  const placeNames = [...new Set(places.map((p) => p.name))].sort((a, b) => a.localeCompare(b));
  const placeBoxes = (chosen) => {
    const names = [...new Set([...placeNames, ...(chosen || [])])];
    const box = el("div", { class: "toggles" }, ...names.map((n) => {
      const b = el("button", { type: "button", class: "toggle", "data-place": n, "aria-pressed": String((chosen || []).some((c) => c.toLowerCase() === n.toLowerCase())) }, n);
      b.addEventListener("click", () => b.setAttribute("aria-pressed", b.getAttribute("aria-pressed") === "true" ? "false" : "true"));
      return b;
    }));
    box.chosen = () => [...box.querySelectorAll('[aria-pressed="true"]')].map((b) => b.dataset.place);
    return box;
  };
  const startAt = placeBoxes(ed && ed.startArrive), leaveAt = placeBoxes(ed && ed.endLeave);
  const endDone = el("input", { type: "checkbox", class: "switch", role: "switch", ...(ed && ed.endDone ? { checked: "" } : {}) });
  const conds = el("details", { class: "routine-conds", ...(ed && ((ed.startArrive || []).length || (ed.endLeave || []).length || ed.endDone) ? { open: "" } : {}) },
    el("summary", {}, "Starts and ends early (optional)"),
    placeNames.length ? null : el("p", { class: "muted small" }, "Add places on the Map to start or end a routine there."),
    placeNames.length ? el("div", { class: "muted small" }, "Only comes on once they're at (at once if they're already there)") : null, placeNames.length ? startAt : null,
    placeNames.length ? el("div", { class: "muted small" }, "Ends early when they leave") : null, placeNames.length ? leaveAt : null,
    el("label", { class: "switch-label" }, endDone, "Ends once they've done every step"),
    el("p", { class: "muted small" }, "Its end time (or the end of the family's day) is an end too: whichever comes first ends it. Steps that weren't done stay not done, and are marked as missed next time."));
  const stepsList = el("ul", { class: "list steps-edit" });
  const addStep = (t = "") => {
    const inp = el("input", { value: t, placeholder: "A step, e.g. 🪥 Brush teeth", maxlength: "100" });
    const li = el("li", { draggable: "true" }, el("span", { class: "handle" }, "☰"), inp, el("button", { type: "button", class: "link", onclick: () => li.remove() }, "✕"));
    // Enter in a step starts the next one (it doesn't save the routine half-written).
    inp.addEventListener("keydown", (e) => {
      if (e.key !== "Enter" || e.isComposing) return;
      e.preventDefault();
      const next = li.nextElementSibling && li.nextElementSibling.querySelector("input");
      if (next && !next.value) next.focus();
      else { const n = addStep(); li.after(n.closest("li")); n.focus(); }
    });
    li.addEventListener("dragstart", () => { stepsList.dragging = li; });
    li.addEventListener("dragover", (e) => { e.preventDefault(); const dr = stepsList.dragging; if (dr && dr !== li) stepsList.insertBefore(dr, li.nextSibling === dr ? li : li.nextSibling); });
    stepsList.append(li);
    return inp;
  };
  (ed ? ed.items.map((i) => (i.emoji ? i.emoji + " " : "") + i.text) : ["", "", ""]).forEach((t) => addStep(t));
  const save = el("button", { type: "submit" }, ed ? "Save changes" : "Save to the bank");
  const form = el("form", { class: "upkeep-add" }, el("label", {}, "Name", title),
    el("label", {}, "When it's on", mode), timeBox,
    who, conds,
    el("div", { class: "muted small" }, "Steps (drag ☰ to reorder; start a step with an emoji for its picture). A checklist to go by: steps can be ticked off, and the ticks clear each time it comes round."), stepsList,
    el("button", { type: "button", class: "link", onclick: () => addStep().focus() }, "+ Add a step"),
    el("div", { class: "row" }, save, ed ? el("button", { type: "button", class: "link", onclick: () => { routineEdit = null; redraw(); } }, "Cancel") : null));
  form.addEventListener("submit", async (ev) => {
    ev.preventDefault();
    if (!title.value.trim()) return;
    const timed = mode.value === "timed";
    const body = { title: title.value.trim(), who: who.chosen(), starts: timed ? starts.value : "", ends: timed ? ends.value : "", allDay: mode.value === "allday",
      days: repeats() ? [...days.querySelectorAll('[aria-pressed="true"]')].map((b) => b.dataset.day) : [],
      items: [...stepsList.querySelectorAll("input")].map((i) => i.value.trim()).filter(Boolean),
      startArrive: startAt.chosen(), endLeave: leaveAt.chosen(), endDone: endDone.checked };
    if (repeats() && !body.days.length) { alert("Pick the days it repeats on (or choose \"Only when you start it\")."); return; }
    if (timed && (!starts.value || !ends.value)) { alert("A routine that repeats at a time needs a start and an end time."); return; }
    if (timed && ends.value === starts.value) { alert("The end time needs to be after the start time."); return; }
    if (body.days.length === 7) body.days = [];
    try {
      if (ed) await api("PUT", `/api/routines/${ed.id}`, body);
      else await api("POST", "/api/routines", body);
      routineEdit = null; redraw();
    } catch (err) { alert(err.message); }
  });
  // The bank
  const card = (r) => {
    const on = onFor(r);
    const enabled = el("input", { type: "checkbox", class: "switch", role: "switch", title: "Repeats on its own", ...(r.paused ? {} : { checked: "" }) });
    enabled.addEventListener("change", () => act("PUT", `/api/routines/${r.id}`, { paused: !enabled.checked }));
    const startSel = el("select", { "aria-label": "Start it now for" }, el("option", { value: "" }, "Start now for…"), el("option", { value: "*" }, "Everyone it's for"),
      ...lastMembers.filter((m) => inFamily(m) || m.access === "display").map((m) => el("option", { value: m.id }, m.access === "display" ? `${m.name} (the TV)` : m.name)));
    startSel.addEventListener("change", () => {
      const v = startSel.value; if (!v) return;
      act("POST", `/api/routines/${r.id}/start`, { who: v === "*" ? (r.who.length ? r.who : people.map((p) => p.id)) : [v] });
    });
    const every = (r.days || []).length ? " · " + r.days.join(" ") : " · every day";
    const when = (r.allDay ? "All day" + every : r.starts ? `${r.starts}${r.ends ? "–" + r.ends : ""}${every}` : "Started by hand") +
      ((r.startArrive || []).length ? " · once at " + r.startArrive.join(" or ") : "") + ((r.endLeave || []).length ? " · ends on leaving " + r.endLeave.join(" or ") : "") +
      (r.endDone ? " · ends when done" : "");
    const missed = r.items.filter((i) => i.missed);
    return el("div", { class: "panel list-card routine-card" + (r.paused ? " paused" : "") },
      el("div", { class: "list-head" }, el("div", { class: "grow" }, el("div", { class: "title" }, r.title),
        el("div", { class: "muted small" }, [r.who.length ? r.who.map(name).join(", ") : "Everyone", when, `${r.items.length} steps`].join(" · "))),
        d.canEdit && (r.starts || r.allDay) ? el("label", { class: "switch-label small" }, enabled, r.paused ? "Off" : "On") : null),
      on.length ? el("p", { class: "small on-now" }, "On now for " + on.join(", ")) : null,
      ...Object.entries(r.ended || {}).map(([w, why]) => el("p", { class: "muted small" }, `${name(w)}: ${why}`)),
      missed.length ? el("p", { class: "muted small" }, "⚑ Missed last time: " + missed.map((i) => i.text).join(", ")) : null,
      el("div", { class: "muted small" }, r.items.slice(0, 6).map((i) => (i.emoji ? i.emoji + " " : "") + i.text).join(" · ") + (r.items.length > 6 ? " …" : "")),
      el("div", { class: "row" }, startSel,
        on.length ? el("button", { type: "button", class: "link", onclick: () => act("POST", `/api/routines/${r.id}/stop`, { who: Object.entries(active).filter(([, ids]) => ids.includes(r.id)).map(([w]) => w) }) }, "Stop") : null,
        d.canEdit ? el("button", { type: "button", class: "link", onclick: () => { routineEdit = r.id; redraw(); } }, "Change") : null,
        d.canEdit ? el("button", { type: "button", class: "link danger", onclick: () => { if (confirm(`Delete "${r.title}"? Its note stays in the vault's archive.`)) act("POST", `/api/routines/${r.id}/delete`); } }, "Delete") : null));
  };
  const timedOnes = d.routines.filter((r) => (r.starts || r.allDay) && !r.paused), others = d.routines.filter((r) => !(r.starts || r.allDay) || r.paused);
  box.replaceChildren(el("div", { class: "two-pane" },
    d.canEdit ? el("div", { class: "panel" }, el("h2", {}, ed ? `Change "${ed.title}"` : "Make a routine"), form) : el("div", {}),
    el("div", {}, el("h2", {}, "On a timetable"), ...(timedOnes.length ? timedOnes.map(card) : [el("p", { class: "muted" }, "None repeat on their own yet.")]),
      el("h2", {}, "In the bank"), el("p", { class: "muted small" }, "Saved for when you need them: start one for someone, or give it a time."),
      ...(others.length ? others.map(card) : [el("p", { class: "muted" }, "Nothing saved yet.")]),
      routineHistory(name))));
}

// How routines ended lately: each end with why and what was left, opened when wanted.
let routineHistoryOpen = false;
function routineHistory(name) {
  const list = el("ul", { class: "list compact" });
  const det = el("details", { class: "panel routine-history", ...(routineHistoryOpen ? { open: "" } : {}) }, el("summary", {}, "How routines ended lately"), list);
  det.addEventListener("toggle", async () => {
    routineHistoryOpen = det.open;
    if (!det.open) return;
    list.replaceChildren(el("li", { class: "muted" }, "Loading…"));
    try {
      const out = await api("GET", "/api/routines/ends?days=14");
      list.replaceChildren(...(out.ends.length ? out.ends.map((x) => {
        const when = new Date(x.at).toLocaleString([], { weekday: "short", month: "short", day: "numeric", hour: "numeric", minute: "2-digit" });
        const left = x.left === 1 ? "1 step not done" : x.left > 1 ? `${x.left} steps not done` : "";
        return el("li", {}, el("span", {}, `${x.name || name(x.who)}: ${x.title}`), el("span", { class: "muted small" }, [when, x.why, left].filter(Boolean).join(" · ")));
      }) : [el("li", { class: "muted" }, "No routine has ended in the last two weeks.")]));
    } catch (err) { list.replaceChildren(el("li", { class: "muted" }, err.message)); }
  });
  return det;
}

// Meals: the week (a column a day, a row for each meal the family uses) and the
// recipe book (the list on the left, the recipe to read or change on the right).
let mealsWeek = "", mealBookTab = "week", recipeOpen = "", recipeEditing = false, recipeQuery = "", recipeTag = "";
const recipePicked = new Set();
// A little Markdown for recipes: headings, lists, numbered steps, bold and italics.
function mdLite(text) {
  const esc = (t) => t.replace(/[&<>]/g, (c) => ({ "&": "&amp;", "<": "&lt;", ">": "&gt;" }[c]));
  const inline = (t) => esc(t).replace(/\*\*(.+?)\*\*/g, "<strong>$1</strong>").replace(/(^|[^*])\*(?!\s)(.+?)\*/g, "$1<em>$2</em>");
  let html = "", list = "";
  const close = () => { if (list) { html += `</${list}>`; list = ""; } };
  for (const raw of (text || "").split("\n")) {
    const l = raw.trim();
    let m;
    if (!l) { close(); continue; }
    if ((m = l.match(/^#{1,4}\s+(.*)/))) { close(); html += `<h4>${inline(m[1])}</h4>`; }
    else if ((m = l.match(/^\d+[.)]\s+(.*)/))) { if (list !== "ol") { close(); html += "<ol>"; list = "ol"; } html += `<li>${inline(m[1])}</li>`; }
    else if ((m = l.match(/^[-*]\s+(?:\[.\]\s+)?(.*)/))) { if (list !== "ul") { close(); html += "<ul>"; list = "ul"; } html += `<li>${inline(m[1])}</li>`; }
    else { close(); html += `<p>${inline(l)}</p>`; }
  }
  close();
  return html;
}
async function renderMeals(box, force = false) {
  if (!force && mealBookTab === "stock" && box.childElementCount) return; // the inventory redraws itself when changed
  let d;
  try { d = await api("GET", "/api/meals" + (mealsWeek ? "?week=" + mealsWeek : "")); } catch (err) { box.replaceChildren(el("p", { class: "muted" }, err.message)); return; }
  if (box.dataset.module !== "meals") return; // the page changed while loading
  if (!force && box.contains(document.activeElement) && document.activeElement.matches("input, textarea, select")) return;
  mealsWeek = d.week;
  const redraw = () => renderMeals(box, true);
  const tabs = el("nav", { class: "tabs subtabs", role: "tablist" }, ...[["week", "The week"], ["recipes", "Recipes"], ["stock", "On hand"]].map(([id, t]) =>
    el("button", { role: "tab", "aria-selected": String(mealBookTab === id), onclick: () => { mealBookTab = id; redraw(); } }, t)));
  if (mealBookTab === "stock") { box.replaceChildren(tabs, await mealBookStock(redraw)); return; }
  box.replaceChildren(tabs, mealBookTab === "recipes" ? recipeBook(d, redraw) : mealWeek(d, redraw));
}

function mealWeek(d, redraw) {
  const shown = d.shownSlots || ["Breakfast", "Lunch", "Dinner"];
  // Which meals the family plans (a toggle each).
  const slotToggles = el("div", { class: "toggles" }, el("span", { class: "muted small" }, "Meals to plan:"), ...(d.slots || shown).map((sl) => {
    const b = el("button", { type: "button", class: "toggle", "aria-pressed": String(shown.includes(sl)), disabled: d.canEdit ? null : "" }, mealName(sl));
    b.addEventListener("click", async () => {
      const next = shown.includes(sl) ? shown.filter((x) => x !== sl) : [...shown, sl];
      try { await api("PUT", "/api/meals/slots", { slots: next }); redraw(); } catch (err) { alert(err.message); }
    });
    return b;
  }));
  const shift = (by) => {
    const [y, w] = d.week.split("-W").map(Number);
    const jan4 = new Date(y, 0, 4); const mon = new Date(jan4); mon.setDate(jan4.getDate() - ((jan4.getDay() + 6) % 7) + (w - 1 + by) * 7);
    const t = new Date(mon); t.setDate(t.getDate() + 3); const y2 = t.getFullYear(); const j4 = new Date(y2, 0, 4);
    const wk = 1 + Math.round(((t - j4) / 86400000 - 3 + ((j4.getDay() + 6) % 7)) / 7);
    mealsWeek = `${y2}-W${String(wk).padStart(2, "0")}`; redraw();
  };
  const today = new Date().toISOString().slice(0, 10);
  const titles = d.recipes.map((r) => r.title);
  const list = el("datalist", { id: "recipe-titles" }, ...titles.map((t) => el("option", { value: t })));
  // The grid: a column a day, a row a meal.
  const grid = el("div", { class: "meal-grid", style: `--rows:${shown.length}` },
    el("div", { class: "meal-corner" }),
    ...d.days.map((day) => el("div", { class: "meal-dayhead" + (day.date === today ? " today" : "") },
      el("strong", {}, new Date(day.date + "T12:00").toLocaleDateString([], { weekday: "short" })), el("span", { class: "muted small" }, " " + new Date(day.date + "T12:00").getDate()))),
    ...shown.flatMap((sl) => [el("div", { class: "meal-slot muted small" }, mealName(sl)), ...d.days.map((day) => {
      const inp = el("input", { value: day.meals[sl] || "", "aria-label": `${mealName(sl)}, ${day.date}`, maxlength: "100", list: "recipe-titles", ...(d.canEdit ? {} : { readonly: "" }) });
      inp.addEventListener("change", async () => { try { await api("PUT", `/api/meals/${d.week}`, { date: day.date, meal: sl, dish: inp.value }); } catch (err) { alert(err.message); } });
      return el("div", { class: "meal-cell" + (day.date === today ? " today" : "") }, inp);
    })]));
  return el("div", {}, el("div", { class: "row", style: "align-items:center" }, el("button", { type: "button", class: "secondary", onclick: () => shift(-1) }, "‹ Last week"),
      el("strong", {}, "Week " + Number(d.week.split("-W")[1])), el("button", { type: "button", class: "secondary", onclick: () => shift(1) }, "Next week ›")),
    slotToggles, list, el("div", { class: "meal-grid-wrap" }, grid),
    el("p", { class: "muted small" }, "Type a dish, or pick one of your recipes. Each week is a note in the vault's Meals folder."));
}

function recipeBook(d, redraw) {
  const allTags = [...new Set(d.recipes.flatMap((r) => r.tags || []))].sort();
  const q = recipeQuery.toLowerCase();
  const shown = d.recipes.filter((r) => (!recipeTag || (r.tags || []).includes(recipeTag)) && (!q || r.title.toLowerCase().includes(q) || r.ingredients.some((i) => i.toLowerCase().includes(q))));
  if (!d.recipes.some((r) => r.id === recipeOpen)) { recipeOpen = shown[0] ? shown[0].id : ""; }
  const open = d.recipes.find((r) => r.id === recipeOpen);
  const search = el("input", { type: "search", placeholder: "Find a recipe or an ingredient", value: recipeQuery });
  search.addEventListener("input", () => { recipeQuery = search.value; clearTimeout(search._t); search._t = setTimeout(() => { redraw(); setTimeout(() => { const s2 = document.querySelector(".recipe-left input[type=search]"); if (s2) { s2.focus(); s2.setSelectionRange(s2.value.length, s2.value.length); } }, 0); }, 250); });
  const tagRow = allTags.length ? el("div", { class: "toggles" }, ...["", ...allTags].map((t) => el("button", { type: "button", class: "toggle", "aria-pressed": String(recipeTag === t), onclick: () => { recipeTag = t; redraw(); } }, t || "All"))) : null;
  const rows = shown.map((r) => {
    const pick = el("input", { type: "checkbox", title: "Pick to print", ...(recipePicked.has(r.id) ? { checked: "" } : {}) });
    pick.addEventListener("click", (e) => e.stopPropagation());
    pick.addEventListener("change", () => { pick.checked ? recipePicked.add(r.id) : recipePicked.delete(r.id); redraw(); });
    return el("li", { class: "clickable" + (r.id === recipeOpen ? " selected" : ""), onclick: () => { recipeOpen = r.id; recipeEditing = false; redraw(); } }, pick,
      el("div", { class: "grow" }, el("div", { class: "title" }, r.title), el("div", { class: "sub" }, [(r.tags || []).join(", "), `${r.ingredients.length} ingredients`].filter(Boolean).join(" · "))));
  });
  const left = el("div", { class: "panel recipe-left" }, search, tagRow,
    d.canEdit ? el("button", { type: "button", class: "tonal wide", onclick: () => { recipeOpen = ""; recipeEditing = true; redraw(); } }, "+ New recipe") : null,
    rows.length ? el("ul", { class: "list" }, ...rows) : el("p", { class: "muted" }, d.recipes.length ? "Nothing matches." : "No recipes yet. Add one, or tell Steward (\"save my banana bread recipe…\")."),
    el("div", { class: "row" }, el("button", { type: "button", class: "secondary", disabled: recipePicked.size ? null : "", onclick: () => printRecipes(d.recipes.filter((r) => recipePicked.has(r.id))) }, `Print picked (${recipePicked.size})`),
      recipePicked.size ? el("button", { type: "button", class: "link", onclick: () => { recipePicked.clear(); redraw(); } }, "Clear") : null));
  let right;
  if (recipeEditing) {
    const r = open || { title: "", ingredients: [], method: "", serves: "", tags: [] };
    const title = el("input", { value: r.title, placeholder: "e.g. Grandma's banana bread", maxlength: "80" });
    const serves = el("input", { value: r.serves || "", placeholder: "e.g. 4", maxlength: "30" });
    const tags = el("input", { value: (r.tags || []).join(", "), placeholder: "e.g. Dinner, Quick, Vegetarian" });
    const ing = el("textarea", { rows: "8", placeholder: "One per line, with amounts" }, r.ingredients.join("\n"));
    const method = el("textarea", { rows: "10", placeholder: "1. Heat the oven…\n2. …\n\nMarkdown works: **bold**, lists, headings." }, r.method || "");
    const locked = el("input", { type: "checkbox", class: "switch", role: "switch", ...(r.locked ? { checked: "" } : {}) });
    const form = el("form", { class: "upkeep-add" }, el("div", { class: "row" }, el("label", { class: "grow" }, "Name", title), el("label", {}, "Serves", serves)),
      el("label", {}, "Tags", tags), el("label", {}, "Ingredients", ing), el("label", {}, "Method", method),
      open ? el("label", { class: "switch-label" }, locked, "Only parents and whoever added it can change it") : null,
      el("div", { class: "row" }, el("button", { type: "submit" }, "Save"), el("button", { type: "button", class: "link", onclick: () => { recipeEditing = false; redraw(); } }, "Cancel"),
        open ? el("button", { type: "button", class: "link danger", onclick: async () => { if (!confirm(`Delete "${open.title}"?`)) return; try { await api("DELETE", `/api/recipes/${open.id}`); recipeOpen = ""; recipeEditing = false; redraw(); } catch (err) { alert(err.message); } } }, "Delete") : null));
    form.addEventListener("submit", async (ev) => {
      ev.preventDefault();
      if (!title.value.trim()) return;
      const body = { title: title.value.trim(), serves: serves.value.trim(), tags: tags.value.split(",").map((t) => t.trim()).filter(Boolean),
        ingredients: ing.value.split("\n").map((x) => x.trim()).filter(Boolean), method: method.value };
      try {
        if (open) await api("PUT", `/api/recipes/${open.id}`, { ...body, locked: locked.checked });
        else { const made = await api("POST", "/api/recipes", body); recipeOpen = made.id; }
        recipeEditing = false; redraw();
      } catch (err) { alert(err.message); }
    });
    right = el("div", { class: "panel recipe-right" }, el("h2", {}, open ? `Change "${open.title}"` : "A new recipe"), form);
  } else if (open) {
    const method = el("div", { class: "recipe-method" }); method.innerHTML = mdLite(open.method);
    right = el("div", { class: "panel recipe-right" },
      el("div", { class: "profile-head" }, el("div", { class: "name grow" }, open.title),
        el("button", { type: "button", class: "secondary", onclick: () => printRecipes([open]) }, "Print"),
        moduleOn("todos") ? el("button", { type: "button", class: "secondary", onclick: async () => { try { const x = await api("POST", `/api/recipes/${open.id}/shop`); toast(`Added ${x.added} to Shopping`); } catch (err) { alert(err.message); } } }, "Add to Shopping") : null,
        d.canEdit ? el("button", { type: "button", class: "tonal", onclick: () => { recipeEditing = true; redraw(); } }, "Change") : null),
      el("div", { class: "muted small" }, [open.serves && "Serves " + open.serves, (open.tags || []).join(", "), open.locked ? "Locked" : ""].filter(Boolean).join(" · ")),
      el("h3", {}, "Ingredients"), el("ul", { class: "plain recipe-ings" }, ...open.ingredients.map((i) => el("li", {}, i))),
      el("h3", {}, "Method"), method);
  } else right = el("div", { class: "panel recipe-right muted" }, "Pick a recipe on the left.");
  return el("div", { class: "two-pane recipe-panes" }, left, right);
}

// Meals' inventory: categories that open up, each item with when it was added, what's
// in it (Open Food Facts, by barcode) and its price over time.
const stockOpen = new Set(["Fridge"]);
let stockPicked = "";
async function mealBookStock(redraw) {
  let d;
  try { d = await api("GET", "/api/pantry"); } catch (err) { return el("p", { class: "muted" }, err.message); }
  const act = async (method, path, body) => { try { await api(method, path, body); redraw(); } catch (err) { alert(err.message); } };
  const money = (n) => (Math.round(n * 100) / 100).toFixed(2);
  const NUTRI = { a: "#1e8f4e", b: "#7ac547", c: "#f5c300", d: "#ef7d00", e: "#e63e11" };
  const byCat = {};
  for (const it of d.items) (byCat[it.category] = byCat[it.category] || []).push(it);
  const cats = [...new Set([...d.categories, ...Object.keys(byCat)])].filter((c) => byCat[c]);
  const sections = cats.map((c) => {
    const open = stockOpen.has(c);
    const head = el("button", { type: "button", class: "acc-head opens", "aria-expanded": String(open), onclick: () => { open ? stockOpen.delete(c) : stockOpen.add(c); redraw(); } },
      el("div", { class: "grow" }, el("div", { class: "title" }, c), el("div", { class: "sub" }, `${byCat[c].length} ${byCat[c].length === 1 ? "thing" : "things"}`)));
    head.insertAdjacentHTML("beforeend", caret);
    const rows = open ? el("ul", { class: "list" }, ...byCat[c].map((it) => {
      const last = it.prices[it.prices.length - 1];
      return el("li", { class: "clickable" + (stockPicked === it.id ? " selected" : ""), onclick: () => { stockPicked = stockPicked === it.id ? "" : it.id; redraw(); } },
        it.health && it.health.nutriScore ? el("span", { class: "nutri", style: `background:${NUTRI[it.health.nutriScore] || "#888"}`, title: "Nutri-Score" }, it.health.nutriScore.toUpperCase()) : null,
        el("div", { class: "grow" }, el("div", { class: "title" }, it.name, it.brand ? el("span", { class: "muted small" }, " · " + it.brand) : null),
          el("div", { class: "sub" }, [`${it.qty}${it.unit ? " " + it.unit : ""}`, "added " + it.added, last ? `${money(last.cost)}${last.store ? " at " + last.store : ""}` : ""].filter(Boolean).join(" · "))),
        d.canEdit ? el("button", { type: "button", class: "link", title: "One used up", onclick: (e) => { e.stopPropagation(); act("PUT", `/api/pantry/${it.id}`, { qty: Math.max(0, it.qty - 1) }); } }, "−1") : null,
        d.canEdit ? el("button", { type: "button", class: "link", title: "Bought another", onclick: (e) => { e.stopPropagation(); act("PUT", `/api/pantry/${it.id}`, { qty: it.qty + 1 }); } }, "+1") : null);
    })) : null;
    return el("div", { class: "acc" }, head, rows);
  });
  // The one picked: its health facts and price history.
  const it = d.items.find((x) => x.id === stockPicked);
  let detail = el("p", { class: "muted" }, "Pick something to see what's in it and how its price has changed.");
  if (it) {
    const h = it.health || {};
    const facts = [["Calories", h.kcal, "kcal"], ["Sugar", h.sugar, "g"], ["Salt", h.salt, "g"], ["Fat", h.fat, "g"], ["Protein", h.protein, "g"]].filter(([, v]) => v);
    let chart = el("p", { class: "muted small" }, it.prices.length ? "One price so far." : "No prices yet.");
    if (it.prices.length >= 2) {
      const W = 360, H = 120, ys = it.prices.map((p) => p.cost), lo = Math.min(...ys), hi = Math.max(...ys), span = (hi - lo) || 1;
      const pts = it.prices.map((p, i) => [10 + i * (W - 20) / (it.prices.length - 1), H - 14 - (p.cost - lo) / span * (H - 28)]);
      chart = el("div", { class: "econ-chart" });
      chart.innerHTML = `<svg viewBox="0 0 ${W} ${H}" role="img" aria-label="Price over time"><polyline fill="none" stroke="var(--accent)" stroke-width="2.5" stroke-linejoin="round" points="${pts.map((p) => p.join(",")).join(" ")}"/>${pts.map(([x, y]) => `<circle cx="${x}" cy="${y}" r="3.5" fill="var(--secondary)"/>`).join("")}</svg><div class="muted small">${money(lo)} to ${money(hi)} · ${it.prices[0].date} to ${it.prices[it.prices.length - 1].date}</div>`;
    }
    const cost = el("input", { type: "number", min: "0", step: "0.01", placeholder: "Cost", style: "max-width:7em" });
    const store = el("input", { placeholder: "Where (optional)", maxlength: "40" });
    const buy = el("form", { class: "row" }, cost, store, el("button", { type: "submit", class: "secondary" }, "Bought again"));
    buy.addEventListener("submit", (ev) => { ev.preventDefault(); if (cost.value) act("PUT", `/api/pantry/${it.id}`, { cost: Number(cost.value), store: store.value, qty: it.qty + 1 }); });
    detail = el("div", {}, el("div", { class: "profile-head" }, h.image ? el("img", { src: h.image, alt: "", class: "stock-img" }) : null, el("div", { class: "name grow" }, it.name),
        d.canEdit ? el("button", { type: "button", class: "link danger", onclick: () => { if (confirm(`Take ${it.name} off the list?`)) { stockPicked = ""; act("DELETE", `/api/pantry/${it.id}`); } } }, "Remove") : null),
      el("div", { class: "muted small" }, [it.brand, it.barcode && "barcode " + it.barcode, "added " + it.added].filter(Boolean).join(" · ")),
      h.nutriScore || h.nova ? el("p", {}, h.nutriScore ? `Nutri-Score ${h.nutriScore.toUpperCase()}` : "", h.nova ? ` · processing ${h.nova} of 4` : "") : null,
      facts.length ? el("dl", { class: "profile" }, ...facts.flatMap(([k, v, u]) => [el("dt", {}, k), el("dd", {}, `${v} ${u} per 100 g`)])) : null,
      el("h3", {}, "Price over time"), chart, d.canEdit ? buy : null);
  }
  // Adding: type it, or look it up by barcode.
  const name = el("input", { placeholder: "e.g. Oat milk", maxlength: "80" });
  const code = el("input", { placeholder: "Barcode (optional)", inputmode: "numeric", maxlength: "14", style: "max-width:11em" });
  const cat = el("select", {}, ...d.categories.map((c) => el("option", { value: c }, c)));
  const qty = el("input", { type: "number", min: "0", step: "1", value: "1", style: "max-width:5em" });
  const cost = el("input", { type: "number", min: "0", step: "0.01", placeholder: "Cost", style: "max-width:7em" });
  const status = el("span", { class: "muted small" });
  let health = null, brand = "";
  const look = el("button", { type: "button", class: "secondary", onclick: async () => {
    if (!/^\d{6,14}$/.test(code.value.trim())) { status.textContent = "A barcode is 6 to 14 digits."; return; }
    status.textContent = "Looking it up…";
    try { const r = await api("GET", "/api/pantry/lookup?barcode=" + code.value.trim()); name.value = r.name || name.value; cat.value = r.category || cat.value; health = r.health; brand = r.brand || ""; status.textContent = "Found: " + [r.name, r.brand].filter(Boolean).join(", "); }
    catch (err) { status.textContent = err.message; }
  } }, "Look up");
  const form = el("form", { class: "upkeep-add" }, el("div", { class: "row" }, el("label", { class: "grow" }, "What", name), el("label", {}, "Barcode", code), look),
    status, el("div", { class: "row" }, el("label", {}, "Where it goes", cat), el("label", {}, "How many", qty), el("label", {}, "Cost", cost), el("button", { type: "submit" }, "Add")));
  form.addEventListener("submit", (ev) => {
    ev.preventDefault();
    if (!name.value.trim()) return;
    act("POST", "/api/pantry", { name: name.value.trim(), barcode: code.value.trim() || undefined, category: cat.value, qty: Number(qty.value) || 1, cost: cost.value ? Number(cost.value) : undefined, health, brand });
  });
  return el("div", { class: "two-pane" },
    el("div", {}, d.canEdit ? el("div", { class: "panel" }, el("h2", {}, "Add something"), form, el("p", { class: "muted small" }, "Barcodes are looked up on Open Food Facts, a free and open food database (only the barcode is sent).")) : null,
      el("div", { class: "panel" }, sections.length ? el("ul", { class: "acc-list" }, ...sections) : el("p", { class: "muted" }, "Nothing in yet."))),
    el("div", { class: "panel" }, detail));
}

// Print-friendly pages: one shared paper look for everything FamLogic prints
// (recipes and profiles now; invites, car and house sheets later). Each page
// is a <section>; a new section starts a new sheet.
const escHtml = (t) => String(t ?? "").replace(/[&<>"]/g, (c) => ({ "&": "&amp;", "<": "&lt;", ">": "&gt;", '"': "&quot;" }[c]));
function printPage(title, sections, extraCss = "") {
  if (!sections.length) return;
  const w = window.open("", "_blank");
  if (!w) { alert("Allow pop-ups to print."); return; }
  w.document.write(`<!doctype html><meta charset="utf-8"><title>${escHtml(title)}</title><style>
    body{font:15px/1.45 system-ui,sans-serif;margin:32px;color:#222;max-width:680px}
    h1{font-family:"Liberation Serif",Georgia,serif;margin:0 0 4px}h2{font-size:.8rem;text-transform:uppercase;letter-spacing:.05em;color:#555;margin:18px 0 4px}
    h4{margin:12px 0 4px}p{margin:0}ul{margin:4px 0;padding-left:18px}.sub{color:#555}
    .box{border:2px solid #222;border-radius:12px;padding:10px 14px;margin-top:20px}
    section+section{break-before:page;margin-top:32px}@page{margin:14mm}${extraCss}
    </style>${sections.map((h) => `<section>${h}</section>`).join("")}`);
  w.document.close();
  w.focus();
  setTimeout(() => w.print(), 200);
}

// Recipes to paper: each on its own page.
function printRecipes(list) {
  const esc = escHtml;
  printPage(list.length === 1 ? list[0].title : "Recipes", list.map((r) => `<h1>${esc(r.title)}</h1><div class="sub">${esc([r.serves && "Serves " + r.serves, (r.tags || []).join(", ")].filter(Boolean).join(" · "))}</div>
    <h2>Ingredients</h2><ul>${r.ingredients.map((i) => `<li>${esc(i)}</li>`).join("")}</ul><h2>Method</h2>${mdLite(r.method)}`));
}

// Pairing a family display: a one-time code for the display's FamLogic app.
document.getElementById("pair-display")?.addEventListener("click", async () => {
  const name = prompt("A name for the display", "Kitchen display");
  if (!name) return;
  try {
    const inv = await api("POST", "/api/admin/invites", { name: name.trim(), access: "display" });
    showLink(inv, "Pair the display", "On the display, open FamLogic and scan this code or type the code. It signs in as the family display: it shows the family's day, shares no location and posts nothing.");
    refresh();
  } catch (err) { alert(err.message); }
});
$("#rerun-setup")?.addEventListener("click", () => openSetup());

// Restore a backup zip: it replaces everything, so ask first; the server restarts to finish.
$("#restore-file")?.addEventListener("change", async (ev) => {
  const file = ev.target.files[0];
  ev.target.value = "";
  if (!file) return;
  if (!confirm(`Restore "${file.name}"?\n\nEverything on this server is replaced by the backup. What's here now is kept in backups/before-restore-… on the server.`)) return;
  const msg = $("#restore-msg");
  msg.textContent = "Uploading…";
  try {
    const res = await fetch("/api/admin/restore", { method: "POST", headers: { "Content-Type": "application/zip" }, body: file, credentials: "same-origin" });
    const out = await res.json().catch(() => ({}));
    if (!res.ok) throw new Error(out.error || `Restore failed (${res.status})`);
    msg.textContent = "Restoring and restarting…";
    const back = async () => { try { if ((await fetch("/healthz")).ok) { location.reload(); return; } } catch (_) {} setTimeout(back, 1500); };
    setTimeout(back, 2500);
  } catch (err) { msg.textContent = ""; alert(err.message); }
});

// The family chat's letter, in the app's serif, centered by its ink (ordinary text
// centring leaves capitals sitting high): measured once the font is in,
// then drawn as SVG text at the measured spot.
function crestLetter(ch) {
  const span = el("span", {}, ch);
  if (ch === "★" || !document.fonts) return span;
  document.fonts.load("bold 100px \"Liberation Serif\"").then(() => {
    const c = document.createElement("canvas").getContext("2d");
    c.font = "bold 100px \"Liberation Serif\", serif";
    const m = c.measureText(ch);
    const L = m.actualBoundingBoxLeft, R = m.actualBoundingBoxRight, A = m.actualBoundingBoxAscent, D = m.actualBoundingBoxDescent;
    const k = 60 / Math.max(L + R, A + D, 1);
    const x = 50 - k * (R - L) / 2, y = 50 + k * (A - D) / 2;
    span.outerHTML = `<svg viewBox="0 0 100 100" width="100%" height="100%" aria-hidden="true"><text x="${x.toFixed(1)}" y="${y.toFixed(1)}" font-family="&quot;Liberation Serif&quot;, serif" font-weight="bold" font-size="${(100 * k).toFixed(1)}" fill="currentColor">${ch}</text></svg>`;
  }).catch(() => {});
  return span;
}

function sosMark() { const s = el("span", { class: "sos-mark" }); s.innerHTML = icon("sos"); return s; }

// ---- Steward's face, the same as in the apps: one round eye with a brow, nothing else.
// It idly looks around and blinks, glances at wherever you click, looks up while it
// listens and circles its eye while it thinks. Every face on the page shares one mood.
const Steward = {
  mood: "idle", faces: [], gaze: { x: 0, y: 0 }, aim: { x: 0, y: 0 }, lid: 0, lidAim: 0, frown: 0, frownAim: 0,
  spin: 0, nextLook: 0, nextBlink: 0, glanceUntil: 0, blinkAt: 0, bump: 1, frame: 0, still: matchMedia("(prefers-reduced-motion: reduce)").matches,
  setMood(m) {
    if (this.mood === m) return;
    this.mood = m; this.bump = m === "listening" ? 1.12 : 0.92; this.nextLook = 0;
    for (const f of this.faces) f.root.classList.toggle("thinking", m === "thinking"), f.root.classList.toggle("listening", m === "listening");
    this.wake();
  },
  glance(x, y) {
    const f = this.faces.find((f) => f.root.isConnected && f.root.getClientRects().length);
    if (!f || this.mood !== "idle") return;
    const r = f.eye.getBoundingClientRect(), dx = x - (r.left + r.width / 2), dy = y - (r.top + r.height / 2), d = Math.hypot(dx, dy);
    if (d < 4) return;
    const reach = 0.6 + 0.4 * Math.min(1, d / 260);
    this.aim = { x: dx / d * reach, y: dy / d * reach }; this.glanceUntil = performance.now() + 1600; this.wake();
  },
  wake() { if (!this.frame) this.frame = requestAnimationFrame((t) => this.tick(t)); },
  tick(t) {
    this.frame = 0;
    this.faces = this.faces.filter((f) => f.root.isConnected);
    // Nothing to draw while every face is hidden (the button comes back with wake()).
    if (!this.faces.length || document.hidden || !this.faces.some((f) => f.root.getClientRects().length)) return;
    const m = this.mood;
    if (m === "listening") { this.aim = { x: 0, y: -0.35 }; this.lidAim = 0; this.frownAim = 0; }
    else if (m === "thinking") {
      if (!this.still) this.spin += 0.05;
      this.aim = this.still ? { x: 0, y: -0.4 } : { x: Math.cos(this.spin) * 0.55, y: Math.sin(this.spin) * 0.55 }; this.lidAim = 0.34; this.frownAim = 0.9;
    } else if (m === "speaking") {
      // Looking at you while he talks, with a small nod now and then.
      this.lidAim = 0; this.frownAim = 0;
      if (!this.still && t > this.nextLook) { this.aim = { x: 0, y: 0.22 }; this.nextLook = t + 1100 + Math.random() * 900; setTimeout(() => { if (this.mood === "speaking") this.aim = { x: 0, y: 0.05 }; }, 180); }
      else if (this.still) this.aim = { x: 0, y: 0.05 };
    }
    else {
      this.lidAim = 0; if (this.frownAim > 0.85) this.frownAim = 0;
      if (t > this.glanceUntil && t > this.nextLook && !this.still) {
        const a = Math.random() * 6.283, r = 0.25 + Math.random() * 0.6;
        this.aim = Math.random() < 0.3 ? { x: 0, y: 0 } : { x: Math.cos(a) * r, y: Math.sin(a) * r };
        this.nextLook = t + 1200 + Math.random() * 2800;
      }
      // A blink every few seconds (sometimes a raised brow instead).
      if (!this.nextBlink) this.nextBlink = t + 2500 + Math.random() * 4000;
      if (t > this.nextBlink) {
        if (Math.random() < 0.8) this.blinkAt = t; else { this.frownAim = (Math.random() < 0.5 ? 1 : -1) * 0.6; setTimeout(() => { if (this.mood === "idle") this.frownAim = 0; }, 1200); }
        this.nextBlink = t + 2500 + Math.random() * 4000;
      }
    }
    const k = m === "thinking" ? 0.5 : m === "speaking" ? 0.14 : t < this.glanceUntil ? 0.16 : 0.05;
    this.gaze.x += (this.aim.x - this.gaze.x) * k; this.gaze.y += (this.aim.y - this.gaze.y) * k;
    const since = t - this.blinkAt;
    const blink = since < 70 ? since / 70 : since < 200 ? 1 - (since - 70) / 130 : 0;
    this.lid += (Math.max(this.lidAim, blink) - this.lid) * (blink ? 0.9 : 0.15);
    this.frown += (this.frownAim - this.frown) * 0.12;
    this.bump += (1 - this.bump) * 0.12;
    const breath = m === "thinking" && !this.still ? 1 + 0.045 * (0.5 + 0.5 * Math.sin(t / 220)) : 1;
    for (const f of this.faces) f.draw(this, breath * (m === "listening" ? Math.max(this.bump, 1.08) : this.bump), t);
    this.frame = requestAnimationFrame((t2) => this.tick(t2));
  },
};
document.addEventListener("pointerdown", (e) => Steward.glance(e.clientX, e.clientY), true);
document.addEventListener("visibilitychange", () => Steward.wake());

// A Steward face in a circle (the theme's two colors), [size] pixels across.
let stewardFaceN = 0;
function stewardFace(size) {
  const id = "sf" + (++stewardFaceN);
  const root = el("span", { class: "steward-face", style: `width:${size}px;height:${size}px`, "aria-hidden": "true" });
  root.innerHTML = `<svg viewBox="0 0 100 100" width="100%" height="100%">
    <defs><clipPath id="${id}"><path/></clipPath>
      <radialGradient id="${id}g"><stop offset="0" stop-color="#fff" stop-opacity=".3"/><stop offset="1" stop-color="#fff" stop-opacity="0"/></radialGradient></defs>
    <circle class="glow" r="17" fill="url(#${id}g)"/>
    <circle class="ring" r="17" fill="none" stroke="#fff" stroke-width="3" stroke-linecap="round" stroke-dasharray="22 85"/>
    <radialGradient id="${id}h" cx=".38" cy=".38" r=".7"><stop offset="0" stop-color="#fff"/><stop offset="1" stop-color="#eeeaf6"/></radialGradient>
    <g clip-path="url(#${id})"><circle class="dot" r="10" fill="url(#${id}h)"/></g>
    </svg>`;
  const svg = root.firstElementChild;
  const q = (sel) => svg.querySelector(sel);
  const dot = q(".dot"), glow = q(".glow"), ring = q(".ring"), brow = q("clipPath path");
  const f = {
    root, eye: dot,
    draw(S, scale, t) {
      const r = 11 * (S.mood === "listening" ? 1.15 : 1), cx = 50 + S.gaze.x * r * 0.9, cy = 50 + S.gaze.y * r * 0.9;
      dot.setAttribute("cx", cx); dot.setAttribute("cy", cy); dot.setAttribute("r", r);
      glow.setAttribute("cx", cx); glow.setAttribute("cy", cy);
      ring.setAttribute("cx", cx); ring.setAttribute("cy", cy);
      ring.setAttribute("transform", `rotate(${S.still ? 0 : (t / 3.6) % 360} ${cx} ${cy})`);
      // The brow: a straight line cutting the dot's top, lowered to blink, slanted to frown.
      const y = cy - r + Math.min(1, Math.max(0, S.lid)) * 2 * r, dy = -S.frown * r * 0.55;
      brow.setAttribute("d", `M${cx - 14} ${y - dy} L${cx + 14} ${y + dy} L${cx + 14} ${cy + 14} L${cx - 14} ${cy + 14}Z`);
      svg.style.transform = `scale(${scale.toFixed(3)})`;
    },
  };
  Steward.faces.push(f);
  Steward.wake();
  return root;
}

// ---- Assistant, from any page: a small round button in the corner (not on Chat,
// which has its own voice). It opens a panel that knows which page you're on, and
// the page redraws after each answer so changes show at once.
const STEWARD_PAGES = ["home", "thereabouts", "calendar", "todos", "chores", "routines", "meals", "family", "profiles", "homestead"];
function assistantAllowed() {
  if (!serverFeatures.includes("steward")) return false;
  if (isAdmin() || !me.member) return true;
  return ["parent", "grandparent"].includes(me.member.role) || serverFeatures.includes("steward-kids");
}
function assistantFab() {
  const fab = $("#steward-fab");
  if (!fab) return;
  if (!fab.childElementCount) { fab.append(stewardFace(64)); $("#steward-icon").append(stewardFace(30)); $("#steward-talk").innerHTML = icon("mic"); }
  $("#steward-talk").hidden = !serverFeatures.includes("voice-stt");
  $("#steward-call").hidden = !serverFeatures.includes("voice-stt") || !navigator.mediaDevices;
  if (!$("#steward-call").childElementCount) $("#steward-call").append(iconNode("deskbell"));
  const page = STEWARD_PAGES.includes(view) || (moduleInfo(view) && view !== "chat" && view !== "agents");
  fab.hidden = !(assistantAllowed() && page) || !$("#steward-panel").hidden;
  Steward.wake();
  if (!page) $("#steward-panel").hidden = true;
  $("#steward-where").textContent = view === "home" ? "" : "· " + (moduleInfo(view) ? displayName(moduleInfo(view)) : view.charAt(0).toUpperCase() + view.slice(1));
}
// After Assistant's latest answer: what it changed, with Undo.
let assistantUndo = { canUndo: false, changed: [] };
function assistantDraw(msgs, undo) {
  if (undo) assistantUndo = { canUndo: !!undo.canUndo, changed: undo.changed || [] };
  const list = $("#steward-msgs");
  list.replaceChildren(...msgs.map((m) => el("li", { class: m.role === "user" ? "mine" : "" }, m.text)));
  if (assistantUndo.canUndo && msgs.length && msgs[msgs.length - 1].role === "assistant") {
    const btn = el("button", { type: "button", class: "link" }, "Undo");
    btn.addEventListener("click", async () => {
      try { const res = await api("POST", "/api/steward/undo"); assistantDraw(res.messages || [], { canUndo: false }); redrawAll(); }
      catch (err) { alert(err.message); }
    });
    list.append(el("li", { class: "hint changed" }, el("span", { class: "muted small" }, "Changed: " + assistantUndo.changed.join(", ")), btn));
  }
  list.scrollTop = list.scrollHeight;
}
$("#steward-fab")?.addEventListener("click", async () => {
  $("#steward-panel").hidden = false;
  $("#steward-fab").hidden = true;
  Steward.wake();
  $("#steward-title").textContent = displayName(moduleInfo("agents") || { name: "Steward" });
  assistantDraw([]);
  try { const res = await api("GET", "/api/steward?client=" + STEWARD_CLIENT); assistantDraw(res.messages || [], res); } catch (err) { assistantDraw([{ role: "assistant", text: err.message }]); }
  $("#steward-text").focus();
});
// Steward's conversation goes on while it's open here (or on another device), and for five minutes
// after it's closed; then the next one starts fresh. This tab tells the server when it closes it.
const STEWARD_CLIENT = "web-" + Math.random().toString(36).slice(2, 10);
function stewardClosed() {
  try { navigator.sendBeacon ? navigator.sendBeacon("/api/steward/close", new Blob([JSON.stringify({ client: STEWARD_CLIENT })], { type: "application/json" }))
    : api("POST", "/api/steward/close", { client: STEWARD_CLIENT }).catch(() => {}); } catch (_) {}
}
$("#steward-close")?.addEventListener("click", () => { callEnd(); $("#steward-panel").hidden = true; assistantFab(); stewardClosed(); });
$("#steward-call")?.addEventListener("click", () => stewardCall ? callEnd() : callStart());
$("#steward-hangup")?.addEventListener("click", callEnd);
$("#steward-mute")?.addEventListener("click", () => { const c = stewardCall; if (!c) return; c.muted = !c.muted; c.chunks = []; c.talking = false; drawCall(); });
window.addEventListener("pagehide", () => { if ($("#steward-panel") && !$("#steward-panel").hidden) stewardClosed(); });
$("#steward-clear")?.addEventListener("click", async () => { try { await api("DELETE", "/api/steward"); } catch (_) {} assistantDraw([], { canUndo: false }); });
// After Assistant changes something, the page shows it at once.
// redrawAll: show how things are now, after a change made outside the screen that's showing.
function redrawAll() { choreBoardDrawn = listsDrawn = calDrawn = homeDrawn = profilesDrawn = homeDrawnH = ""; renderView(); }
$("#steward-text")?.addEventListener("keydown", (ev) => { if (ev.key === "Enter" && !ev.shiftKey) { ev.preventDefault(); $("#steward-form").requestSubmit(); } });
$("#steward-form")?.addEventListener("submit", async (ev) => {
  ev.preventDefault();
  const box = $("#steward-text"), text = box.value.trim();
  if (!text || box.disabled) return;
  box.value = ""; box.disabled = true;
  await assistantSay(text);
  box.disabled = false; box.focus();
});
async function assistantSay(text) {
  const shown = [...$("#steward-msgs").querySelectorAll("li:not(.hint)")].map((li) => ({ role: li.classList.contains("mine") ? "user" : "assistant", text: li.textContent }));
  assistantDraw([...shown, { role: "user", text }, { role: "assistant", text: "Thinking…" }], { canUndo: false });
  Steward.setMood("thinking");
  try {
    const res = await api("POST", "/api/steward", { text, page: view });
    assistantDraw(res.messages || [], res);
    redrawAll();
  } catch (err) { assistantDraw([...shown, { role: "user", text }, { role: "assistant", text: err.message }]); }
  finally { if (stewardCall) drawCall(); else Steward.setMood("idle"); }
}

// Talk to Assistant from the console: hold the microphone button, let go to send. The
// browser records 16 kHz mono and the server turns it into text (when speech is on).
let talkRec = null;
async function talkStart() {
  if (talkRec) return;
  try {
    const stream = await navigator.mediaDevices.getUserMedia({ audio: true });
    const ctx = new AudioContext({ sampleRate: 16000 });
    const src = ctx.createMediaStreamSource(stream);
    const node = ctx.createScriptProcessor(4096, 1, 1);
    const chunks = [];
    node.onaudioprocess = (e) => chunks.push(new Float32Array(e.inputBuffer.getChannelData(0)));
    src.connect(node); node.connect(ctx.destination);
    talkRec = { stream, ctx, node, chunks, started: Date.now() };
    $("#steward-talk").classList.add("listening");
    Steward.setMood("listening");
  } catch (_) { alert("The browser couldn't use a microphone here (it needs https, and permission)."); }
}
async function talkStop() {
  const r = talkRec; talkRec = null;
  if (!r) return;
  $("#steward-talk").classList.remove("listening");
  Steward.setMood("idle");
  r.node.disconnect(); r.stream.getTracks().forEach((t) => t.stop()); await r.ctx.close();
  if (Date.now() - r.started < 400) return; // a tap, not a hold
  try {
    const text = await transcribe(r.chunks);
    if (text) await assistantSay(text);
  } catch (err) { alert(err.message); }
}
// 16 kHz mono samples as a WAV file.
function wavOf(chunks) {
  const n = chunks.reduce((a, c) => a + c.length, 0);
  const buf = new ArrayBuffer(44 + n * 2), v = new DataView(buf);
  const str = (o, s) => { for (let i = 0; i < s.length; i++) v.setUint8(o + i, s.charCodeAt(i)); };
  str(0, "RIFF"); v.setUint32(4, 36 + n * 2, true); str(8, "WAVE"); str(12, "fmt "); v.setUint32(16, 16, true);
  v.setUint16(20, 1, true); v.setUint16(22, 1, true); v.setUint32(24, 16000, true); v.setUint32(28, 32000, true);
  v.setUint16(32, 2, true); v.setUint16(34, 16, true); str(36, "data"); v.setUint32(40, n * 2, true);
  let o = 44;
  for (const c of chunks) for (const x of c) { v.setInt16(o, Math.max(-1, Math.min(1, x)) * 0x7fff, true); o += 2; }
  return buf;
}
async function transcribe(chunks) {
  const res = await fetch("/api/voice/transcribe", { method: "POST", body: wavOf(chunks), credentials: "same-origin", headers: { "Content-Type": "audio/wav" } });
  const out = await res.json().catch(() => ({}));
  if (!res.ok) throw new Error(out.error || "Couldn't hear that");
  return (out.text || "").trim();
}

// A call with Steward (the bell): it listens by itself, without holding a button, and reads
// its answers aloud. While it thinks or talks it doesn't listen, so it never hears itself.
// Mute stops listening; Hang up ends the call. The conversation stays in the panel as text.
let stewardCall = null;
const CALL_RATE = 16000, CALL_LOUD = 0.02, CALL_PAUSE = 0.9, CALL_LONGEST = 30;
async function callStart() {
  if (stewardCall) return;
  let stream;
  try { stream = await navigator.mediaDevices.getUserMedia({ audio: { echoCancellation: true, noiseSuppression: true } }); }
  catch (_) { callStatus("The browser couldn't use a microphone here (it needs https, and permission)."); return; }
  const ctx = new AudioContext({ sampleRate: CALL_RATE });
  const src = ctx.createMediaStreamSource(stream);
  const node = ctx.createScriptProcessor(4096, 1, 1);
  const c = stewardCall = { stream, ctx, node, chunks: [], pre: null, talking: false, quiet: 0, heard: 0, muted: false, busy: false, audio: null };
  node.onaudioprocess = (e) => {
    if (stewardCall !== c || c.muted || c.busy) return;
    const x = e.inputBuffer.getChannelData(0);
    let sum = 0;
    for (let i = 0; i < x.length; i++) sum += x[i] * x[i];
    const loud = Math.sqrt(sum / x.length) > CALL_LOUD;
    if (loud && !c.talking) { c.talking = true; c.chunks = c.pre ? [c.pre] : []; }
    if (!c.talking) { c.pre = new Float32Array(x); return; }
    c.chunks.push(new Float32Array(x));
    if (loud) { c.quiet = 0; c.heard += x.length; } else c.quiet += x.length;
    if (c.quiet > CALL_RATE * CALL_PAUSE || c.chunks.length * 4096 > CALL_RATE * CALL_LONGEST) {
      const chunks = c.chunks, heard = c.heard;
      c.chunks = []; c.talking = false; c.quiet = 0; c.heard = 0; c.pre = null;
      if (heard > CALL_RATE * 0.25) callTurn(c, chunks);
    }
  };
  src.connect(node); node.connect(ctx.destination);
  drawCall();
}
async function callTurn(c, chunks) {
  c.busy = true; drawCall();
  try {
    const text = await transcribe(chunks);
    if (!text || stewardCall !== c) return;
    await assistantSay(text);
    const answers = [...$("#steward-msgs").querySelectorAll("li:not(.hint):not(.mine)")];
    const last = answers.length ? answers[answers.length - 1].textContent : "";
    if (last && stewardCall === c) await callSpeak(c, last);
  } catch (err) { if (stewardCall === c) callStatus(err.message); }
  finally {
    // A moment's pause after it stops talking, so the end of its own voice isn't heard.
    if (stewardCall === c) setTimeout(() => { if (stewardCall === c) { c.busy = false; c.chunks = []; drawCall(); } }, 300);
  }
}
async function callSpeak(c, text) {
  c.speaking = true; drawCall();
  try {
    if (serverFeatures.includes("voice-tts")) {
      const res = await fetch("/api/voice/speak", { method: "POST", credentials: "same-origin", headers: { "Content-Type": "application/json" }, body: JSON.stringify({ text }) });
      if (!res.ok) throw new Error((await res.json().catch(() => ({}))).error || "Couldn't read the answer aloud");
      const url = URL.createObjectURL(await res.blob());
      const a = c.audio = new Audio(url);
      await new Promise((done) => { a.onended = a.onerror = a.onpause = done; a.play().catch(done); });
      URL.revokeObjectURL(url);
    } else if (window.speechSynthesis) {
      const u = new SpeechSynthesisUtterance(text);
      u.rate = voiceSpeed || 1;
      await new Promise((done) => { u.onend = u.onerror = done; speechSynthesis.speak(u); });
    }
  } finally { c.speaking = false; c.audio = null; }
}
function callEnd() {
  const c = stewardCall;
  if (!c) return;
  stewardCall = null;
  try { c.node.disconnect(); } catch (_) {}
  c.stream.getTracks().forEach((t) => t.stop());
  c.ctx.close().catch(() => {});
  if (c.audio) c.audio.pause();
  if (window.speechSynthesis) speechSynthesis.cancel();
  drawCall();
}
function callStatus(text) { const s = $("#steward-callstate"); if (s) { s.textContent = text; $("#steward-callbar").hidden = false; } }
function drawCall() {
  const c = stewardCall, bar = $("#steward-callbar"), bell = $("#steward-call");
  if (!bar) return;
  bell.setAttribute("aria-pressed", String(!!c));
  bell.title = c ? "Hang up" : "Call Steward";
  bar.hidden = !c;
  if (!c) { Steward.setMood("idle"); return; }
  const state = c.muted ? "Muted" : c.speaking ? "Talking" : c.busy ? "Thinking…" : "Listening";
  $("#steward-callstate").textContent = state;
  const mute = $("#steward-mute");
  mute.setAttribute("aria-pressed", String(c.muted));
  mute.replaceChildren(iconNode(c.muted ? "mic-off" : "mic"), c.muted ? "Unmute" : "Mute");
  Steward.setMood(c.speaking ? "speaking" : c.busy ? "thinking" : c.muted ? "idle" : "listening");
}
{
  const talk = $("#steward-talk");
  if (talk) {
    talk.addEventListener("pointerdown", (e) => { e.preventDefault(); talkStart(); });
    ["pointerup", "pointerleave", "pointercancel"].forEach((t) => talk.addEventListener(t, talkStop));
  }
}

// Profiles: the people (their People notes), the pets and the family's contacts, in
// two panes: the list on the left, the one you picked on the right (to read, change
// or print). A small pop-up adds a pet or a contact.
let profilesDrawn = "", profileOpen = "", profileEditing = false, profileBookTab = "people";
const DOSSIER_TABS = [["people", "People"], ["pets", "Pets"], ["contacts", "Contacts"]];
async function renderProfiles(box, force = false) {
  if (!force && box.contains(document.activeElement) && document.activeElement.matches("input, textarea")) return;
  let d;
  try { d = await api("GET", "/api/profiles"); } catch (err) { box.replaceChildren(el("p", { class: "muted" }, err.message)); return; }
  if (box.dataset.module !== "profiles") return;
  const sig = JSON.stringify([d, profileOpen, profileEditing, profileBookTab]);
  if (!force && sig === profilesDrawn && box.childElementCount) return;
  profilesDrawn = sig;
  const redraw = () => renderProfiles(box, true);
  const kind = profileBookTab === "pets" ? "pet" : profileBookTab === "contacts" ? "contact" : "person";
  const entries = kind === "person" ? d.people : kind === "pet" ? (d.pets || []) : (d.contacts || []);
  const sections = kind === "person" ? d.sections : kind === "pet" ? d.petSections : d.contactSections;
  const canEdit = (x) => kind === "person" ? x.canEdit : d.canEditCards;
  if (!entries.some((x) => x.id === profileOpen)) { profileOpen = entries[0] ? entries[0].id : ""; profileEditing = false; }
  const open = entries.find((x) => x.id === profileOpen);
  const face = (x) => kind === "person" ? avatarOf(personById(x.id) || x)
    : el("div", { class: "avatar emoji", style: `background:${kind === "pet" ? "#b0773f" : "#3dbe6a"}` }, x.emoji || (kind === "pet" ? "🐾" : initial(x.name)));
  // People show just their name (their details are one click away).
  const subOf = (x) => kind === "person" ? ""
    : kind === "pet" ? (x.profile.Kind || "") : [x.profile.Relationship || x.profile.Phone || "", x.emergency && "Emergency contact"].filter(Boolean).join(" · ");
  // The tabs
  const tabs = el("nav", { class: "tabs subtabs", role: "tablist" }, ...DOSSIER_TABS.map(([id, label]) => el("button", { role: "tab", "aria-selected": String(profileBookTab === id),
    onclick: () => { profileBookTab = id; profileOpen = ""; profileEditing = false; redraw(); } }, label,
    el("span", { class: "count" }, String(id === "people" ? d.people.length : id === "pets" ? (d.pets || []).length : (d.contacts || []).length)))));
  // The list
  const list = el("ul", { class: "list dossier-list" }, ...entries.map((x) => el("li", { class: "clickable" + (x.id === profileOpen ? " selected" : ""),
    onclick: () => { profileOpen = x.id; profileEditing = false; redraw(); } },
    face(x), el("div", { class: "grow" }, el("div", { class: "title" }, x.name), subOf(x) ? el("div", { class: "sub" }, subOf(x)) : null))));
  if (!entries.length) list.append(el("li", { class: "muted" }, kind === "pet" ? "No pets yet." : kind === "contact" ? "No contacts yet." : "Nobody yet."));
  const left = el("div", { class: "panel dossier-left" }, list);
  if (kind !== "person" && d.canEditCards) left.prepend(el("button", { type: "button", class: "tonal wide", onclick: () => quickAddCard(kind, async (made) => { profileOpen = made.id; profileEditing = true; redraw(); }) },
    kind === "pet" ? "+ Add a pet" : "+ Add a contact"));
  if (kind === "person") left.append(el("button", { type: "button", class: "secondary wide", onclick: () => printProfiles(d.people, d) }, "Print everyone"));
  // The one picked
  let right;
  if (!open) right = el("div", { class: "panel dossier-right muted" }, "Pick someone on the left.");
  else if (profileEditing) {
    const fields = sections.map((sec) => {
      if (sec === "Birthday") { const f = el("input", { type: "date", value: open.profile[sec] || "" }); f.dataset.sec = sec; return el("label", {}, sec, f); }
      if (kind === "person" && sec === "Emergency contacts") return emergencyField(open.profile[sec], d.contacts || []);
      if (PROFILE_LISTS.has(sec)) return itemsField(sec, open.profile[sec]);
      const v = (open.profile[sec] || "").trim().toUpperCase() === "N/A" ? "" : open.profile[sec] || "";
      const f = ["Phone", "Email", "Kind", "Relationship"].includes(sec) ? el("input", { value: v, type: sec === "Email" ? "email" : sec === "Phone" ? "tel" : "text" })
        : el("textarea", { rows: ["Notes", "Address"].includes(sec) ? "3" : "2" }, v);
      f.dataset.sec = sec;
      return el("label", {}, sec, f);
    });
    const emergencySwitch = kind === "contact" ? el("label", { class: "switch-label" }, el("input", { type: "checkbox", class: "switch", role: "switch", id: "card-emergency", ...(open.emergency ? { checked: "" } : {}) }), "Emergency contact (can be picked on someone's profile)") : null;
    const nameField = kind !== "person" ? el("label", {}, "Name", el("input", { id: "card-name", value: open.name, maxlength: "60" })) : null;
    const emojiField = kind !== "person" ? el("label", {}, "Picture (an emoji)", el("input", { id: "card-emoji", value: open.emoji || "", maxlength: "8" })) : null;
    const form = el("form", { class: "upkeep-add" }, el("p", { class: "muted small" }, "Leave anything blank and it won't be listed."), nameField, emojiField, emergencySwitch, ...fields,
      el("div", { class: "row" }, el("button", { type: "submit" }, "Save"), el("button", { type: "button", class: "link", onclick: () => { profileEditing = false; redraw(); } }, "Cancel"),
        kind !== "person" ? el("button", { type: "button", class: "link danger", onclick: async () => {
          if (!confirm(`Remove ${open.name}?`)) return;
          try { await api("DELETE", `/api/profiles/cards/${open.id}`); profileOpen = ""; profileEditing = false; redraw(); } catch (err) { alert(err.message); }
        } }, "Remove") : null));
    form.addEventListener("submit", async (ev) => {
      ev.preventDefault();
      const profile = Object.fromEntries([...form.querySelectorAll("[data-sec]")].map((f) => [f.dataset.sec, f.dataset.list !== undefined ? f.listValue() : f.value.trim()]));
      try {
        if (kind === "person") await api("PUT", `/api/profiles/${open.id}`, { profile });
        else await api("PUT", `/api/profiles/cards/${open.id}`, { profile, name: $("#card-name").value, emoji: $("#card-emoji").value,
          ...(kind === "contact" ? { emergency: $("#card-emergency").checked } : {}) });
        profileEditing = false; redraw();
      } catch (err) { alert(err.message); }
    });
    right = el("div", { class: "panel dossier-right" }, el("div", { class: "profile-head" }, face(open), el("div", { class: "name" }, open.name)), form);
  } else {
    const shown = sections.filter((sec) => profileHas(open.profile[sec]));
    right = el("div", { class: "panel dossier-right" },
      el("div", { class: "profile-head" }, face(open), el("div", { class: "name" }, open.name),
        el("button", { type: "button", class: "secondary", onclick: () => printProfiles([open], d, sections) }, "Print"),
        canEdit(open) ? el("button", { type: "button", class: "tonal", onclick: () => { profileEditing = true; redraw(); } }, "Change") : null),
      kind === "contact" && open.emergency ? el("div", { class: "chips" }, el("span", { class: "chip" }, "Emergency contact")) : null,
      shown.length ? el("dl", { class: "profile" }, ...shown.flatMap((sec) => [el("dt", {}, sec), profileValue(sec, open.profile[sec], d)]))
        : el("p", { class: "muted small" }, canEdit(open) ? "Nothing yet. Press Change to fill it in." : "Nothing yet."));
  }
  box.replaceChildren(tabs, el("div", { class: "dossier" }, left, right));
}

// Profile lists: one field per item ("click to add"), kept in the note as "- item" lines,
// so nobody has to format a list by hand.
const PROFILE_LISTS = new Set(["Allergies", "Medicines", "Likes", "Dislikes", "Sizes", "Food"]);
const profileHas = (v) => !!(v && v.trim() && v.trim().toUpperCase() !== "N/A");
const listItems = (v) => profileHas(v) ? v.split("\n").map((l) => l.replace(/^\s*[-*•]\s*/, "").trim()).filter(Boolean) : [];
function itemsField(sec, value, label = sec, addText = "+ Add") {
  const rows = el("div", { class: "items-rows" });
  const addRow = (v = "", focus = false) => {
    const inp = el("input", { value: v, maxlength: "200" });
    inp.addEventListener("keydown", (e) => { if (e.key === "Enter") { e.preventDefault(); if (inp.value.trim()) addRow("", true); } });
    const row = el("div", { class: "item-row" }, inp, el("button", { type: "button", class: "icon-btn", "aria-label": "Remove", title: "Remove", onclick: () => row.remove() }, iconNode("close")));
    rows.append(row);
    if (focus) inp.focus();
  };
  listItems(value).forEach((v) => addRow(v));
  const box = el("div", { class: "profile-field" }, el("span", {}, label), rows,
    el("button", { type: "button", class: "link add-item", onclick: () => addRow("", true) }, addText));
  box.dataset.sec = sec; box.dataset.list = "";
  box.listValue = () => [...rows.querySelectorAll("input")].map((i) => i.value.trim()).filter(Boolean).map((t) => "- " + t).join("\n");
  return box;
}
// Emergency contacts: picked from the family's contacts marked as emergency contacts
// (kept as [[links]] in the note), plus anyone else written by hand.
function emergencyField(value, contacts) {
  const picks = contacts.filter((c) => c.emergency);
  const linked = new Set(listItems(value).map((t) => (t.match(/^\[\[(.+?)\]\]$/) || [])[1]).filter(Boolean));
  const others = listItems(value).filter((t) => !/^\[\[.+\]\]$/.test(t)).map((t) => "- " + t).join("\n");
  const sw = picks.map((c) => el("label", { class: "switch-label" }, el("input", { type: "checkbox", class: "switch", role: "switch", value: c.name, ...(linked.has(c.name) ? { checked: "" } : {}) }),
    c.name + (c.profile.Relationship ? ` (${c.profile.Relationship})` : "")));
  const more = itemsField("", others, "Someone else", "+ Add someone else");
  more.removeAttribute("data-sec"); delete more.dataset.list;
  const box = el("div", { class: "profile-field" }, el("span", {}, "Emergency contacts"),
    picks.length ? el("div", { class: "emergency-picks" }, ...sw) : el("p", { class: "muted small" }, "Mark a contact as an emergency contact on the Contacts tab to pick them here."), more);
  box.dataset.sec = "Emergency contacts"; box.dataset.list = "";
  box.listValue = () => [...sw.filter((l) => l.firstChild.checked).map((l) => "- [[" + l.firstChild.value + "]]"), more.listValue()].filter(Boolean).join("\n");
  return box;
}
// emergencyText: "[[Grandma Rose]]" becomes "Grandma Rose (Mom's mom): 555 0123".
function emergencyText(t, d) {
  const name = (t.match(/^\[\[(.+?)\]\]$/) || [])[1];
  if (!name) return t;
  const c = (d.contacts || []).find((x) => x.name === name);
  return c ? name + (c.profile.Relationship ? ` (${c.profile.Relationship})` : "") + (c.profile.Phone ? ": " + c.profile.Phone : "") : name;
}
function profileValue(sec, v, d) {
  if (sec === "Birthday") return el("dd", {}, birthdayText(v));
  if (sec === "Emergency contacts" || PROFILE_LISTS.has(sec)) {
    const items = listItems(v).map((t) => sec === "Emergency contacts" ? emergencyText(t, d) : t);
    return el("dd", {}, el("ul", { class: "profile-items" }, ...items.map((t) => el("li", {}, t))));
  }
  return el("dd", {}, v);
}

// The quick pop-up for a new pet or contact: a name (and a picture), then it opens to fill in.
function quickAddCard(kind, done) {
  const dlg = el("dialog", { class: "quick-add" });
  const name = el("input", { maxlength: "60", placeholder: kind === "pet" ? "e.g. Biscuit" : "e.g. Grandma Rose", required: "" });
  const emoji = el("input", { maxlength: "8", placeholder: kind === "pet" ? "🐕" : "", style: "max-width:6em" });
  const extra = kind === "pet" ? el("input", { placeholder: "Dog, cat, hamster…" }) : el("input", { placeholder: "Phone number", type: "tel" });
  const emerg = kind === "contact" ? el("input", { type: "checkbox", class: "switch", role: "switch" }) : null;
  const form = el("form", { method: "dialog" }, el("h2", {}, kind === "pet" ? "A new pet" : "A new contact"),
    el("div", { class: "row" }, el("label", { class: "grow" }, "Name", name), el("label", {}, "Picture", emoji)),
    el("label", {}, kind === "pet" ? "What kind" : "Phone", extra),
    emerg ? el("label", { class: "switch-label" }, emerg, "Emergency contact") : null,
    el("div", { class: "row" }, el("span", { class: "grow" }), el("button", { type: "button", class: "link", onclick: () => dlg.close() }, "Cancel"), el("button", { type: "submit" }, "Add")));
  form.addEventListener("submit", async (ev) => {
    ev.preventDefault();
    try {
      const made = await api("POST", "/api/profiles/cards", { kind, name: name.value, emoji: emoji.value, emergency: !!(emerg && emerg.checked), profile: kind === "pet" ? { Kind: extra.value } : { Phone: extra.value } });
      dlg.close(); dlg.remove(); done(made);
    } catch (err) { alert(err.message); }
  });
  dlg.append(form);
  dlg.addEventListener("close", () => dlg.remove());
  document.body.append(dlg);
  dlg.showModal();
  name.focus();
}

function birthdayText(v) {
  const d = new Date(v + "T12:00");
  if (isNaN(d)) return v;
  const now = new Date();
  let age = now.getFullYear() - d.getFullYear();
  if (now < new Date(now.getFullYear(), d.getMonth(), d.getDate())) age--;
  return d.toLocaleDateString([], { day: "numeric", month: "long", year: "numeric" }) + (age >= 0 && age < 130 ? ` (${age})` : "");
}

// Vehicles: a tab per vehicle; its fill-ups, economy and maintenance side by side.
let vehicleLogDrawn = "", vehicleOpen = "";
const localUnits = () => /^en-US|^en-LR|^my/.test(navigator.language || "") ? "mi" : "km";
async function renderVehicleLog(box, force = false) {
  if (!force && box.contains(document.activeElement) && document.activeElement.matches("input, select")) return;
  let d;
  try { d = await api("GET", "/api/vehicles?units=" + localUnits()); } catch (err) { box.replaceChildren(el("p", { class: "muted" }, err.message)); return; }
  if (box.dataset.module !== "garage") return;
  const sig = JSON.stringify([d, vehicleOpen]);
  if (!force && sig === vehicleLogDrawn && box.childElementCount) return;
  vehicleLogDrawn = sig;
  const redraw = () => renderVehicleLog(box, true);
  const act = async (method, path, body) => { try { await api(method, path, body); redraw(); } catch (err) { alert(err.message); } };
  const mi = d.units === "mi";
  const U = { dist: mi ? "mi" : "km", vol: mi ? "gal" : "L", econ: mi ? "mpg" : "L/100 km" };
  if (!d.vehicles.some((v) => v.id === vehicleOpen)) vehicleOpen = d.vehicles[0] ? d.vehicles[0].id : "";
  const tabs = el("nav", { class: "tabs subtabs", role: "tablist" }, ...d.vehicles.map((v) => el("button", { role: "tab", "data-id": v.id, class: "veh-tab", title: d.canEdit && d.vehicles.length > 1 ? "Drag to reorder" : null, "aria-selected": String(v.id === vehicleOpen), onclick: () => { vehicleOpen = v.id; redraw(); } }, v.name)),
    d.canEdit ? el("button", { type: "button", class: "link", onclick: () => vehicleDialog(null, async (b) => {
      try { const made = await api("POST", "/api/vehicles", b); vehicleOpen = made.id || vehicleOpen; redraw(); } catch (err) { alert(err.message); }
    }) }, "+ Add a vehicle") : null,
    // Removed vehicles are put away with their fill-ups and services: bring one back here.
    d.canEdit && (d.putAway || []).length ? el("select", { "aria-label": "Bring back a vehicle", class: "link", onchange: async (ev) => {
      const id = ev.target.value; if (!id) return;
      try { await api("POST", `/api/vehicles/${id}/restore`); vehicleOpen = id; redraw(); } catch (err) { alert(err.message); }
    } }, el("option", { value: "" }, `Put away (${d.putAway.length})…`), ...d.putAway.map((x) => el("option", { value: x.id }, "Bring back " + x.name))) : null);
  if (d.canEdit) liveReorder(tabs, { items: ".veh-tab", axis: "x", onDone: (ids) => { api("PUT", "/api/vehicles/order", { ids }).then(() => { vehicleLogDrawn = ""; }).catch((err) => alert(err.message)); } });
  const v = d.vehicles.find((x) => x.id === vehicleOpen);
  if (!v) { box.replaceChildren(tabs, el("p", { class: "muted" }, d.canEdit ? "No vehicles yet. Press + Add a vehicle." : "No vehicles yet.")); return; }
  const money = (n) => n ? n.toLocaleString([], { style: "currency", currency: (Intl.NumberFormat().resolvedOptions().currency) || "USD", maximumFractionDigits: 2 }).replace(/^[A-Z]{3}\s?/, "") : "";
  const today = new Date().toISOString().slice(0, 10);
  // Fuel
  const fDate = el("input", { type: "date", value: today }), fOdo = el("input", { type: "number", min: "0", step: "1", placeholder: U.dist, value: v.odometer ? String(Math.round(v.odometer)) : "" });
  const fAmt = el("input", { type: "number", min: "0", step: "0.01", placeholder: U.vol }), fCost = el("input", { type: "number", min: "0", step: "0.01", placeholder: "cost" });
  const fFull = el("input", { type: "checkbox", class: "switch", role: "switch", checked: "" });
  const fForm = el("form", { class: "upkeep-add" }, el("div", { class: "row" }, el("label", {}, "Day", fDate), el("label", {}, "Odometer", fOdo)),
    el("div", { class: "row" }, el("label", {}, "Fuel (" + U.vol + ")", fAmt), el("label", {}, "Cost", fCost), el("label", { class: "switch-label" }, fFull, "Filled to the top")),
    el("div", { class: "row" }, el("button", { type: "submit" }, "Log fill-up")));
  fForm.addEventListener("submit", (ev) => { ev.preventDefault(); act("POST", `/api/vehicles/${v.id}/fuel`, { date: fDate.value, odometer: Number(fOdo.value) || 0, amount: Number(fAmt.value) || 0, cost: Number(fCost.value) || 0, full: fFull.checked }); });
  const fuelRows = v.fuel.map((f, i) => [f, i]).reverse().map(([f, i]) => el("li", {}, el("div", { class: "grow" }, el("div", { class: "title" }, `${f.amount} ${U.vol}` + (f.cost ? ` · ${money(f.cost)}` : "")),
      el("div", { class: "sub" }, [f.date, f.odometer ? `${Math.round(f.odometer).toLocaleString()} ${U.dist}` : "", f.economy ? `${f.economy} ${U.econ}` : "", f.full ? "" : "part fill"].filter(Boolean).join(" · "))),
    d.canEdit ? el("button", { type: "button", class: "link", onclick: () => { if (confirm("Remove this fill-up?")) act("DELETE", `/api/vehicles/${v.id}/fuel/${i}`); } }, "Remove") : null));
  // Economy: the figures and a little chart of each full fill.
  const pts = v.fuel.filter((f) => f.economy);
  let chart = el("p", { class: "muted small" }, "Log two fill-ups to the top to see the economy.");
  if (pts.length >= 2) {
    const W = 320, H = 120, ys = pts.map((f) => f.economy), lo = Math.min(...ys), hi = Math.max(...ys), span = (hi - lo) || 1;
    const xy = pts.map((f, i) => [8 + i * (W - 16) / (pts.length - 1), H - 12 - (f.economy - lo) / span * (H - 24)]);
    chart = el("div", { class: "econ-chart" });
    chart.innerHTML = `<svg viewBox="0 0 ${W} ${H}" role="img" aria-label="Economy over time"><polyline fill="none" stroke="var(--accent)" stroke-width="2.5" stroke-linejoin="round" points="${xy.map((p) => p.join(",")).join(" ")}"/>${xy.map(([x, y]) => `<circle cx="${x}" cy="${y}" r="3.5" fill="var(--secondary)"/>`).join("")}</svg><div class="muted small">${lo} to ${hi} ${U.econ}</div>`;
  }
  const stat = (big, label) => el("div", { class: "stat" }, el("div", { class: "stat-big" }, big || "—"), el("div", { class: "muted small" }, label));
  // Maintenance
  const sDate = el("input", { type: "date", value: today }), sWhat = el("input", { placeholder: "e.g. Oil change", maxlength: "80" }), sCost = el("input", { type: "number", min: "0", step: "0.01", placeholder: "cost" });
  const sOdo = el("input", { type: "number", min: "0", step: "1", placeholder: U.dist });
  const sEvery = el("select", {}, ...[["", "Just this once"], ["3 months", "Every 3 months"], ["6 months", "Every 6 months"], ["12 months", "Every year"], ["24 months", "Every 2 years"]].map(([k, t]) => el("option", { value: k }, t)));
  const sForm = el("form", { class: "upkeep-add" }, el("label", {}, "What was done", sWhat), el("div", { class: "row" }, el("label", {}, "Day", sDate), el("label", {}, "Odometer", sOdo), el("label", {}, "Cost", sCost)),
    el("label", {}, "Repeats", sEvery), el("div", { class: "row" }, el("button", { type: "submit" }, "Log service")));
  sForm.addEventListener("submit", (ev) => { ev.preventDefault(); if (sWhat.value.trim()) act("POST", `/api/vehicles/${v.id}/service`, { date: sDate.value, what: sWhat.value.trim(), cost: Number(sCost.value) || 0, odometer: Number(sOdo.value) || 0, every: sEvery.value }); });
  const svcRows = v.service.map((e, i) => el("li", {}, el("div", { class: "grow" }, el("div", { class: "title" }, e.what), el("div", { class: "sub" }, [e.date, e.odometer ? `${Math.round(e.odometer).toLocaleString()} ${U.dist}` : "", e.cost ? money(e.cost) : ""].filter(Boolean).join(" · "))),
    d.canEdit ? el("button", { type: "button", class: "link", onclick: () => { if (confirm("Remove this?")) act("DELETE", `/api/vehicles/${v.id}/service/${i}`); } }, "Remove") : null));
  const remRows = v.reminders.map((c) => el("li", {}, el("div", { class: "grow" }, el("div", { class: "title" }, c.title), el("div", { class: "sub" }, `${repeatText(c.every)} · next ${c.due}`))));
  const kindName = (VEHICLE_KINDS.find(([k]) => k === v.kind) || [])[1];
  const details = el("div", { class: "muted small" }, [kindName && v.kind !== "car" ? kindName : "", v.year, v.make, v.model, v.plate].filter(Boolean).join(" · ") || "");
  const fuels = v.hasFuel !== false;
  box.replaceChildren(el("div", { class: "row driveway-top" }, tabs),
    el("div", { class: "driveway" },
      fuels ? el("div", { class: "panel" }, el("h2", {}, "Fuel"), d.canEdit ? fForm : null, fuelRows.length ? el("ul", { class: "list" }, ...fuelRows) : el("p", { class: "muted" }, "No fill-ups yet.")) : null,
      el("div", { class: "panel" }, el("h2", {}, v.name), details,
        !fuels ? null : el("div", { class: "stats" }, stat(v.odometer ? Math.round(v.odometer).toLocaleString() : "", U.dist + " on the clock"), stat(v.avgEconomy ? String(v.avgEconomy) : "", "average " + U.econ),
          stat(v.costPerDist ? money(v.costPerDist) : "", "fuel per " + U.dist), stat(v.spend30 ? money(v.spend30) : "", "fuel, last 30 days")), chart,
        d.canEdit ? el("div", { class: "row" }, el("button", { type: "button", class: "secondary", onclick: () => vehicleDialog(v, (b) => act("PUT", `/api/vehicles/${v.id}`, b)) }, "Details"), el("button", { type: "button", class: "link danger", onclick: () => { if (confirm(`Remove ${v.name}? It's put away with its fill-ups and services (you can bring it back), and its reminders stop.`)) { vehicleOpen = ""; act("DELETE", `/api/vehicles/${v.id}`); } } }, "Remove")) : null),
      el("div", { class: "panel" }, el("h2", {}, "Maintenance"), d.canEdit ? sForm : null,
        ...(remRows.length ? [el("h3", {}, "Coming up (in Chores)"), el("ul", { class: "list" }, ...remRows)] : []),
        el("h3", {}, "Done"), svcRows.length ? el("ul", { class: "list" }, ...svcRows) : el("p", { class: "muted" }, "Nothing logged yet."))));
}

// Plain pages for a babysitter: each profile on its own page, with the parents' numbers.
function printProfiles(list, d, sections = d.sections) {
  const esc = escHtml;
  const parents = d.parents.filter((x) => x.name).map((x) => `<li>${esc(x.name)}${x.phone ? ": " + esc(x.phone) : ""}</li>`).join("");
  const page = (p) => {
    const secs = p.access !== undefined ? d.sections : sections;
    const rows = secs.filter((s) => profileHas(p.profile[s])).map((s) => `<h2>${esc(s)}</h2>` + (s === "Emergency contacts" || PROFILE_LISTS.has(s)
      ? `<ul>${listItems(p.profile[s]).map((t) => `<li>${esc(s === "Emergency contacts" ? emergencyText(t, d) : t)}</li>`).join("")}</ul>`
      : `<p>${esc(s === "Birthday" ? birthdayText(p.profile[s]) : p.profile[s]).replace(/\n/g, "<br>")}</p>`)).join("");
    return `<h1>${esc(p.name)}</h1><div style="color:#555">${esc($("#family-name").textContent || "")}</div>${rows || "<p>No details yet.</p>"}
      ${parents ? `<div class="box"><h2 style="margin-top:0">Parents</h2><ul>${parents}</ul></div>` : ""}`;
  };
  printPage(list.length === 1 ? list[0].name : "Profiles", list.map(page));
}

// Home care: the home's profile (what it has, trash day). FamLogic keeps the upkeep
// chores and trash days in Chores and Calendar from it; each chore's history is the log.
let homeDrawnH = "";
let billsDrawn = "";
// Whose bills are showing: "family" (grown-ups) or "me" (your own; children only have these).
let billsWhose = "";

// Budget, first part: the family's bills (grown-ups only), kept in Budget/Bills.md, and each
// person's own (Budget/People/), only theirs. The rest of Budget is listed underneath as still to come.
async function renderBills(box, force = false) {
  if (!force && box.contains(document.activeElement) && document.activeElement.matches("input, select")) return;
  let d;
  const q = () => (billsWhose === "me" ? "?whose=me" : "");
  try { d = await api("GET", "/api/budget/bills" + q()); }
  catch (err) {
    // Not a grown-up: their own budget is the one they have.
    if (!billsWhose) { billsWhose = "me"; return renderBills(box, true); }
    if (box.dataset.module === "ledger") box.replaceChildren(el("p", { class: "muted" }, err.message)); return;
  }
  if (!billsWhose) billsWhose = d.whose === "family" ? "family" : "me";
  if (box.dataset.module !== "ledger") return;
  const sig = JSON.stringify(d);
  if (!force && sig === billsDrawn && box.childElementCount) return;
  billsDrawn = sig;
  const redraw = () => renderBills(box, true);
  const act = async (method, path, body) => { try { await api(method, path + q(), body); redraw(); } catch (err) { alert(err.message); } };
  const STATUS = { paid: "paid this month", overdue: "overdue", soon: "due soon" };
  const mine = billsWhose === "me";
  const rows = d.bills.slice().sort((a, b) => a.nextDue.localeCompare(b.nextDue)).map((b) => {
    const paid = el("input", { type: "checkbox", class: "tick", "aria-label": "Paid " + b.name + " this month", ...(d.canWrite ? {} : { disabled: "" }) });
    paid.checked = b.paid;
    paid.addEventListener("change", () => act("PATCH", "/api/budget/bills/" + encodeURIComponent(b.id), { paid: paid.checked }));
    const edit = !d.canWrite ? null : el("button", { type: "button", class: "link", onclick: () => {
      const amount = prompt("How much is " + b.name + " now?", b.amount);
      if (amount !== null && amount !== b.amount) act("PATCH", "/api/budget/bills/" + encodeURIComponent(b.id), { amount });
    } }, "Change");
    const del = b.canDelete ? el("button", { type: "button", class: "link danger", onclick: () => {
      if (confirm("Take " + b.name + " off the bills?")) act("DELETE", "/api/budget/bills/" + encodeURIComponent(b.id));
    } }, "Delete") : null;
    return el("li", { class: b.status === "overdue" ? "overdue" : "" }, paid,
      el("div", { class: "grow" }, el("div", { class: "title" }, b.name + " · " + b.amount),
        el("div", { class: "sub" }, ["due " + b.nextDue, STATUS[b.status]].filter(Boolean).join(" · "))), edit, del);
  });
  const name = el("input", { placeholder: "e.g. Rent, Internet", maxlength: "80" });
  const amount = el("input", { placeholder: "85.50", inputmode: "decimal", size: "8" });
  const day = el("input", { type: "number", min: "1", max: "31", placeholder: "1", style: "width: 6em" });
  const form = el("form", { class: "upkeep-add" }, el("div", { class: "row" }, el("label", { class: "grow" }, "Bill", name), el("label", {}, "Amount", amount),
    el("label", {}, "Day of the month it's due", day), el("button", { type: "submit" }, "Add bill")));
  form.addEventListener("submit", async (ev) => {
    ev.preventDefault();
    try { await api("POST", "/api/budget/bills" + q(), { name: name.value, amount: amount.value, day: Number(day.value) }); redraw(); }
    catch (err) { alert(err.message); }
  });
  // Grown-ups switch between the family's bills and their own.
  const pick = d.canFamily && d.canOwn ? el("div", { class: "toggles", role: "group", "aria-label": "Whose bills" },
    ...[["family", "The family's"], ["me", "My own"]].map(([k, t]) => el("button", { type: "button", class: "toggle", "aria-pressed": String(billsWhose === k),
      onclick: () => { billsWhose = k; billsDrawn = ""; redraw(); } }, t))) : null;
  box.replaceChildren(
    el("h2", {}, mine ? "My bills" : "Bills"), pick,
    el("p", { class: "muted small" }, "What goes out each month: " + d.monthly + " in all. " + (d.canWrite ? "Tick one when it's paid. " : "A parent keeps these up to date. ") + "Kept in " + d.note + "; " +
      (mine ? "only you see it (and, for a child, an admin in Admin Mode)." : "only grown-ups see it.")),
    rows.length ? el("ul", { class: "list" }, ...rows) : el("p", { class: "muted small" }, "No bills yet."),
    d.canWrite ? form : null,
    el("h3", {}, "Still to come in Budget"),
    el("ul", { class: "plain muted small" }, ...(MODULE_PLANS.ledger || []).slice(1).map((t) => el("li", {}, t))));
}
const DAYS = [["", "None"], ["mon", "Monday"], ["tue", "Tuesday"], ["wed", "Wednesday"], ["thu", "Thursday"], ["fri", "Friday"], ["sat", "Saturday"], ["sun", "Sunday"]];
const EVERY_TEXT = (e) => (/^\d+ (days|weeks|months)$/.test(e || "") && !["2 weeks", "3 months", "6 months", "12 months", "36 months"].includes(e) ? "every " + e : null) || ({ week: "every week", "2 months": "every 2 months", "24 months": "every 2 years", month: "every month", "2 weeks": "every 2 weeks", "3 months": "every 3 months", "6 months": "every 6 months", "12 months": "every year", "36 months": "every 3 years" }[e]
  || (DAYS.find(([k]) => k === e) ? "every " + DAYS.find(([k]) => k === e)[1] : e));
const VEHICLE_KINDS = [["car", "Car"], ["truck", "Truck"], ["van", "Van"], ["motorcycle", "Motorcycle"], ["rv", "RV or motorhome"], ["trailer", "Trailer (camper, utility, boat)"], ["boat", "Boat"], ["other", "Something else"]];
// Add or change a vehicle: name, what it is, and the details, in one small dialog.
function vehicleDialog(v, save) {
  const name = el("input", { value: v ? v.name : "", placeholder: "e.g. The Sienna, The camper", maxlength: "40", ...(v ? { disabled: "" } : {}) });
  const kind = el("select", {}, ...VEHICLE_KINDS.map(([k, t]) => el("option", { value: k }, t)));
  kind.value = v ? v.kind || "car" : "car";
  const field = (key, ph, max) => el("input", { value: v ? v[key] || "" : "", placeholder: ph, maxlength: String(max) });
  const make = field("make", "Make", 40), model = field("model", "Model", 40), year = field("year", "Year", 4), plate = field("plate", "Plate", 16);
  const dlg = el("dialog", {});
  const form = el("form", { class: "upkeep-add", method: "dialog" }, el("h2", {}, v ? "Change " + v.name : "Add a vehicle"),
    el("label", {}, "Name", name), el("label", {}, "What is it", kind),
    el("div", { class: "row" }, el("label", {}, "Make", make), el("label", {}, "Model", model)),
    el("div", { class: "row" }, el("label", {}, "Year", year), el("label", {}, "Plate", plate)),
    el("div", { class: "muted small" }, "A trailer has no fuel or odometer; only its services are kept."),
    el("div", { class: "row" }, el("button", { type: "submit" }, "Save"), el("button", { type: "button", class: "link", onclick: () => dlg.close() }, "Cancel")));
  form.addEventListener("submit", (ev) => {
    ev.preventDefault();
    if (!name.value.trim()) return;
    dlg.close();
    save({ name: name.value.trim(), kind: kind.value, make: make.value, model: model.value, year: year.value, plate: plate.value });
  });
  dlg.addEventListener("close", () => dlg.remove());
  dlg.append(form); document.body.append(dlg); dlg.showModal(); name.focus();
}
let homeProperty = "home";
const KIND_NAMES = { house: "A house", apartment: "A flat or apartment", cabin: "A cabin", outbuilding: "An outbuilding (barn, shed, workshop)", other: "Something else" };
async function renderHomeCare(box, force = false) {
  if (!force && box.contains(document.activeElement) && document.activeElement.matches("input, select")) return;
  let d;
  try { d = await api("GET", "/api/home?property=" + encodeURIComponent(homeProperty)); }
  catch (err) { if (homeProperty !== "home") { homeProperty = "home"; return renderHomeCare(box, true); } box.replaceChildren(el("p", { class: "muted" }, err.message)); return; }
  if (box.dataset.module !== "homestead") return;
  const sig = JSON.stringify([d, homeProperty]);
  if (!force && sig === homeDrawnH && box.childElementCount) return;
  homeDrawnH = sig;
  const p = d.profile;
  const redraw = () => renderHomeCare(box, true);
  // The properties: the family's home first, then any others (a grandparent's flat, a cabin).
  const props = el("nav", { class: "tabs subtabs", role: "tablist" }, ...(d.properties || []).map((x) => el("button", { role: "tab", "aria-selected": String(x.id === homeProperty),
    onclick: () => { homeProperty = x.id; redraw(); } }, x.name)),
    d.canEdit ? el("button", { type: "button", class: "link", onclick: async () => {
      const name = prompt("What do you call it? (e.g. Gran's flat, The cabin, The barn)");
      if (!name) return;
      try { const made = await api("POST", "/api/home/properties", { name, kind: /barn|shed|garage|workshop/i.test(name) ? "outbuilding" : /flat|apartment/i.test(name) ? "apartment" : /cabin|cottage/i.test(name) ? "cabin" : "house" }); homeProperty = made.id; redraw(); }
      catch (err) { alert(err.message); }
    } }, "+ Another property") : null);
  // The upkeep it keeps: next due, last done, and Done.
  const jobs = d.jobs.slice().sort((a, b) => (a.due || "").localeCompare(b.due || ""));
  const jobRows = jobs.map((c) => {
    const done = el("button", { type: "button", class: "tonal" }, "Done");
    done.addEventListener("click", async () => { try { await api("POST", `/api/chores/${c.id}/done`, {}); redraw(); } catch (err) { alert(err.message); } });
    const last = c.done[0];
    return el("li", {}, el("div", { class: "grow" }, el("div", { class: "title" }, c.title),
      el("div", { class: "sub" }, [EVERY_TEXT(c.every), c.due && (c.due <= new Date().toISOString().slice(0, 10) ? "due now" : "next " + c.due), last ? "last done " + last.date : "not done yet"].filter(Boolean).join(" · "))), moduleOn("chores") ? done : null);
  });
  const left = [el("h2", {}, "Chores for " + (p.id === "home" ? "the home" : p.name)), jobRows.length ? el("ul", { class: "list" }, ...jobRows)
    : el("p", { class: "muted small" }, d.canEdit ? "Tick what it has, and its upkeep appears here, in Chores and on the calendar." : "Nothing set up yet.")];
  const right = [];
  if (d.canEdit) {
    const choices = d.everyChoices || ["week", "month", "3 months", "6 months", "12 months"];
    const everyDays = (c) => { const m = /^(\d+)?\s*(day|week|month|year)s?$/.exec(c || ""); return m ? (Number(m[1]) || 1) * { day: 1, week: 7, month: 30, year: 365 }[m[2]] : 9999; };
    // How often: the usual choices, or any number of days, weeks or months.
    const everySel = (v, dflt) => {
      // The same list in the same order for every job (shortest first); only "(usual)" moves.
      const sel = el("select", { class: "every-sel" }, ...[...new Set([v || dflt, ...choices])].filter(Boolean).sort((a, b) => everyDays(a) - everyDays(b)).map((c) => el("option", { value: c }, EVERY_TEXT(c) + (c === dflt ? " (usual)" : ""))),
        el("option", { value: "never" }, "Never"), el("option", { value: "__other" }, "Something else…"));
      sel.value = v || dflt;
      sel.addEventListener("change", () => {
        if (sel.value !== "__other") return;
        const t = (prompt("How often? A number and days, weeks or months (e.g. 10 days, 4 months):", "") || "").trim().toLowerCase();
        const m = t.match(/^(\d{1,2})\s*(day|week|month)s?$/);
        if (!m) { sel.value = v || dflt; return; }
        const val = `${m[1]} ${m[2]}s`;
        sel.prepend(el("option", { value: val }, EVERY_TEXT(val)));
        sel.value = val;
      });
      return sel;
    };
    // Optionally, the day a job first falls due (otherwise one interval from today).
    const startBox = (key) => el("span", { class: "start-wrap" }, el("small", {}, "Starts"),
      el("input", { type: "date", class: "start-on", "data-start": key, title: "The first day it falls due (leave empty for the usual)", "aria-label": "Starts on" }));
    const kind = el("select", {}, ...(d.kinds || Object.keys(KIND_NAMES)).map((k) => el("option", { value: k }, KIND_NAMES[k] || k)));
    kind.value = p.kind || "house";
    const tenure = el("select", {}, ...[["", "Not saying"], ["own", "We own it"], ["rent", "We rent it"]].map(([v, t]) => el("option", { value: v }, t)));
    tenure.value = p.tenure || "";
    const daySel = (v) => { const s = el("select", {}, ...DAYS.map(([k, t]) => el("option", { value: k }, t))); s.value = v || ""; return s; };
    const bins = daySel(p.bins), recycling = daySel(p.recycling);
    const recEvery = el("select", {}, el("option", { value: "week" }, "Every week"), el("option", { value: "2 weeks" }, "Every 2 weeks"));
    recEvery.value = p.recyclingEvery || "week";
    // What it has: a switch each, and (when on) how often each of its jobs repeats.
    const feats = el("ul", { class: "list quiz" }, ...d.catalog.map((f) => {
      const sw = el("input", { type: "checkbox", class: "switch", role: "switch", "data-key": f.key });
      sw.checked = p.features.includes(f.key);
      const jobsBox = el("div", { class: "feat-jobs" }, ...f.jobs.map((j) => {
        const sel = everySel((p.every || {})[j.key], j.every); sel.dataset.job = j.key; sel.dataset.usual = j.every;
        return el("label", { class: "feat-job" }, el("span", {}, j.title), sel, startBox(j.key));
      }));
      jobsBox.hidden = !sw.checked;
      sw.addEventListener("change", () => { jobsBox.hidden = !sw.checked; });
      return el("li", {}, el("label", { class: "switch-label" }, sw, el("span", {}, f.name)), jobsBox);
    }));
    // The family's own jobs.
    const customList = el("ul", { class: "list custom-jobs" });
    const addCustom = (j = { title: "", every: "month" }) => {
      const title = el("input", { value: j.title, placeholder: "e.g. Bleed the radiators", maxlength: "80" });
      const row = el("li", {}, title, everySel(j.every, ""), startBox("custom-" + (title.value || "new").toLowerCase().replace(/[^a-z0-9]+/g, "-").replace(/^-|-$/g, "")), el("button", { type: "button", class: "link danger", onclick: () => row.remove() }, "Remove"));
      customList.append(row);
    };
    (p.custom || []).forEach(addCustom);
    const save = el("button", { type: "submit" }, "Save");
    const binsOut = el("input", { type: "checkbox", class: "switch", role: "switch" }), binsIn = el("input", { type: "checkbox", class: "switch", role: "switch" });
    binsOut.checked = !!p.binsOut; binsIn.checked = !!p.binsIn;
    const form = el("form", { class: "upkeep-add" },
      el("div", { class: "row" }, el("label", {}, "It's", kind), el("label", {}, "Owned or rented", tenure)),
      el("div", { class: "row" }, el("label", {}, "Trash day", bins), el("label", {}, "Recycling day", recycling), el("label", {}, "How often", recEvery)),
      el("label", { class: "switch-label" }, binsOut, "Remind the evening before to take the cans out"),
      el("label", { class: "switch-label" }, binsIn, "Remind on the day to bring them back in"),
      el("h3", {}, "What it has"), el("div", { class: "muted small" }, "Each adds its upkeep as a chore for anyone. Change how often if the usual doesn't suit."), feats,
      el("h3", {}, "Your own jobs"), customList, el("button", { type: "button", class: "link", onclick: () => addCustom() }, "+ Add a job"),
      el("div", { class: "row" }, save,
        p.id !== "home" ? el("button", { type: "button", class: "link danger", onclick: async () => {
          if (!confirm(`Stop looking after ${p.name}? Its chores and trash days stop.`)) return;
          try { await api("DELETE", `/api/home/properties/${encodeURIComponent(p.id)}`); homeProperty = "home"; redraw(); } catch (err) { alert(err.message); }
        } }, "Remove this property") : null));
    form.addEventListener("submit", async (ev) => {
      ev.preventDefault();
      const features = [...feats.querySelectorAll("input[data-key]")].filter((b) => b.checked).map((b) => b.dataset.key);
      const every = {};
      for (const sel of feats.querySelectorAll("select[data-job]")) if (sel.value !== sel.dataset.usual && sel.value !== "__other") every[sel.dataset.job] = sel.value;
      const custom = [...customList.children].map((li) => ({ title: li.querySelector("input").value.trim(), every: li.querySelector("select").value })).filter((j) => j.title && j.every !== "__other");
      // The jobs given a start day. A custom job's key comes from its name (as the server makes it).
      const startOn = {};
      for (const inp of feats.querySelectorAll("input.start-on")) if (inp.value) startOn[inp.dataset.start] = inp.value;
      for (const li of customList.children) {
        const day = li.querySelector("input.start-on")?.value, name = li.querySelector("input").value.trim();
        if (day && name) startOn["custom-" + name.toLowerCase().replace(/[^a-z0-9]+/g, "-").replace(/^-|-$/g, "")] = day;
      }
      const body = { kind: kind.value, tenure: tenure.value, bins: bins.value, recycling: recycling.value, recyclingEvery: recEvery.value, binsOut: binsOut.checked, binsIn: binsIn.checked, features, every, custom, startOn };
      save.disabled = true;
      try { await api("PUT", "/api/home?property=" + encodeURIComponent(homeProperty), body); redraw(); } catch (err) { alert(err.message); save.disabled = false; }
    });
    right.push(el("h2", {}, p.id === "home" ? "Your home" : p.name), form);
  }
  box.replaceChildren(props, el("div", { class: "two-pane" }, el("div", { class: "panel" }, ...left), right.length ? el("div", { class: "panel" }, ...right) : ""));
}

// Family display: the TV app and family displays. Parents start quiet time and send
// messages; the displays themselves are paired on the Devices page.
let corkDrawn = "";
// The TV's screen saver: the family album (drag photos, or a whole folder, onto the box) and a photo link.
function screensaverPanel(redraw, b) {
  const status = el("p", { class: "muted small" });
  const upload = async (files) => {
    const list = [...files].filter((f) => /^image\//.test(f.type));
    if (!list.length) { status.textContent = "Those aren't pictures."; return; }
    let done = 0, failed = 0;
    for (const f of list) {
      status.textContent = `Adding ${done + failed + 1} of ${list.length}…`;
      try {
        const res = await fetch(`/api/display/photos?name=${encodeURIComponent(f.name)}`, { method: "POST", body: f, credentials: "same-origin" });
        if (!res.ok) throw new Error((await res.json().catch(() => ({}))).error || res.statusText);
        done++;
      } catch (err) { failed++; status.textContent = err.message; }
    }
    status.textContent = `Added ${done} ${done === 1 ? "photo" : "photos"}` + (failed ? `; ${failed} didn't go` : "") + ".";
    redraw();
  };
  const files = el("input", { type: "file", accept: "image/*", multiple: "", hidden: "" });
  const folder = el("input", { type: "file", accept: "image/*", multiple: "", webkitdirectory: "", hidden: "" });
  files.addEventListener("change", () => upload(files.files));
  folder.addEventListener("change", () => upload(folder.files));
  const pickFiles = el("button", { type: "button", class: "secondary" }, "Choose photos");
  pickFiles.addEventListener("click", () => files.click());
  const pickFolder = el("button", { type: "button", class: "secondary" }, "Choose a folder");
  pickFolder.addEventListener("click", () => folder.click());
  const drop = el("div", { class: "dropzone" }, el("div", {}, "Drop photos or a folder here"), el("div", { class: "row" }, pickFiles, pickFolder), files, folder, status);
  drop.addEventListener("dragover", (e) => { e.preventDefault(); drop.classList.add("over"); });
  drop.addEventListener("dragleave", () => drop.classList.remove("over"));
  drop.addEventListener("drop", async (e) => {
    e.preventDefault(); drop.classList.remove("over");
    // A dropped folder: read every picture inside it.
    const items = [...(e.dataTransfer.items || [])].map((i) => i.webkitGetAsEntry && i.webkitGetAsEntry()).filter(Boolean);
    if (items.some((it) => it.isDirectory)) {
      const out = [];
      const walk = (entry) => new Promise((res) => {
        if (entry.isFile) entry.file((f) => { out.push(f); res(); }, () => res());
        else { const r = entry.createReader(); const all = []; const read = () => r.readEntries(async (ents) => { if (!ents.length) { for (const x of all) await walk(x); res(); } else { all.push(...ents); read(); } }, () => res()); read(); }
      });
      for (const it of items) await walk(it);
      upload(out);
    } else upload(e.dataTransfer.files);
  });
  const photos = b.photos || [];
  const grid = el("div", { class: "photo-grid" }, ...photos.map((p) => {
    const rm = el("button", { type: "button", class: "photo-rm", "aria-label": "Remove" }, "×");
    rm.addEventListener("click", async () => { try { await api("DELETE", `/api/display/photos/${p.id}`); redraw(); } catch (err) { alert(err.message); } });
    return el("div", { class: "photo" }, el("img", { src: `/api/display/photos/${p.id}`, alt: p.name || "", loading: "lazy" }), rm);
  }));
  const link = el("input", { placeholder: "https://… (an Immich shared album, a photo feed, or a picture link)" });
  const linkForm = el("form", { class: "upkeep-add" }, el("label", {}, "Photo link", link),
    el("div", { class: "row" }, el("button", { type: "submit", class: "tonal" }, "Use this link"), b.stream ? (() => { const x = el("button", { type: "button", class: "link" }, "Stop using the link"); x.addEventListener("click", async () => { await api("PUT", "/api/display/stream", { url: "" }).catch(() => {}); redraw(); }); return x; })() : null));
  linkForm.addEventListener("submit", async (ev) => {
    ev.preventDefault();
    try { await api("PUT", "/api/display/stream", { url: link.value.trim() }); redraw(); } catch (err) { alert(err.message); }
  });
  return [el("h2", {}, "Screen saver"),
    el("p", { class: "muted small" }, "When the TV sits idle, it can show the family's photos, a photo link, a family clock or a calm theme. Choose which, and when, in the TV's Settings."),
    drop, photos.length ? el("p", { class: "muted small" }, `${photos.length} ${photos.length === 1 ? "photo" : "photos"} in the album.`) : null, grid,
    el("p", { class: "muted small" }, b.stream ? "A photo link is in use." : "Or show pictures from a link: an Immich shared album (share/…), an RSS or Atom feed of photos, a web page of pictures, or a single picture that changes (like a webcam)."),
    linkForm];
}

// The apps on each display's launcher: on the home row, in the app drawer, or hidden; and
// where an app installed later goes. A display reports what's installed; grown-ups place them.
// A kids' tablet's screen time: one daily limit for its apps (FamLogic itself never counts),
// limits for single apps, and bedtime on school nights and at weekends.
function screenSettings(disp, save) {
  const sc = disp.screen || {};
  const LIMITS = [[0, "No limit"], [30, "30 min"], [60, "1 hour"], [90, "1½ hours"], [120, "2 hours"], [180, "3 hours"], [240, "4 hours"]];
  const limitSel = (value, label) => {
    const opts = LIMITS.some(([v]) => v === value) ? LIMITS : [...LIMITS, [value, fmtMinutes(value)]];
    return el("select", { "aria-label": label }, ...opts.map(([v, t]) => el("option", { value: v, selected: v === value ? "" : null }, t)));
  };
  const daily = limitSel(sc.dailyMinutes || 0, `Daily limit on ${disp.name}`);
  daily.addEventListener("change", () => save({ dailyMinutes: Number(daily.value) }));
  const bed = (key, name, def) => {
    const b = sc[key];
    const on = el("input", { type: "checkbox", checked: b ? "" : null, "aria-label": `Bedtime on ${name.toLowerCase()} on ${disp.name}` });
    const from = el("input", { type: "time", value: (b || def).from, "aria-label": `${name} bedtime starts`, disabled: b ? null : "" });
    const to = el("input", { type: "time", value: (b || def).to, "aria-label": `${name} bedtime ends`, disabled: b ? null : "" });
    const send = () => save(on.checked ? { [key]: { from: from.value, to: to.value } } : { [key === "school" ? "noSchool" : "noWeekend"]: true });
    on.addEventListener("change", send); from.addEventListener("change", send); to.addEventListener("change", send);
    return el("div", { class: "screen-bed" }, el("label", { class: "row" }, on, el("span", {}, name)), el("span", { class: "screen-bed-times" }, from, el("span", { class: "muted" }, "to"), to));
  };
  const perApp = disp.installed.length ? el("details", {}, el("summary", {}, "Limits for single apps"),
    ...[...disp.installed].sort((a, b) => a.label.localeCompare(b.label)).map((a) => {
      const sel = limitSel((sc.appMinutes || {})[a.pkg] || 0, `${a.label} limit on ${disp.name}`);
      sel.addEventListener("change", () => save({ appMinutes: { [a.pkg]: Number(sel.value) } }));
      return el("label", { class: "screen-access-row" }, el("span", {}, a.label), sel);
    })) : null;
  return el("div", { class: "screen-time-set" }, el("h3", {}, "Screen time"),
    el("label", { class: "screen-access-row" }, el("span", {}, "Each day, for its apps"), daily),
    bed("school", "School nights", { from: "20:00", to: "07:00" }), bed("weekend", "Weekends", { from: "21:00", to: "08:00" }),
    el("p", { class: "muted small" }, "School nights are Sunday to Thursday. At bedtime only FamLogic stays open, and the bedtime routine starts if there is one."),
    perApp);
}

// The home row of a TV or kids' tablet, as it looks on the screen: hold and drag a tile to move it
// (Alt + arrow keys too). Saves the new order straight away.
function homeRowEditor(disp, save) {
  const label = (pkg) => (disp.installed.find((a) => a.pkg === pkg) || {}).label || pkg;
  let order = [...(disp.home || [])];
  const row = el("div", { class: "home-row-preview", role: "list", "aria-label": `${disp.name}'s home row` });
  const draw = () => {
    row.replaceChildren(...order.map((pkg, i) => {
      const tile = el("div", { class: "home-row-tile", role: "listitem", tabindex: "0", "data-pkg": pkg,
        "aria-label": `${label(pkg)}, ${i + 1} of ${order.length}. Alt and arrow keys move it.` }, label(pkg));
      tile.addEventListener("keydown", (e) => {
        if (!e.altKey || (e.key !== "ArrowLeft" && e.key !== "ArrowRight")) return;
        e.preventDefault();
        const j = i + (e.key === "ArrowLeft" ? -1 : 1);
        if (j < 0 || j >= order.length) return;
        [order[i], order[j]] = [order[j], order[i]];
        draw();
        row.children[j].focus();
        save(order);
      });
      tile.addEventListener("pointerdown", (e) => startMove(e, tile, i));
      return tile;
    }));
    if (!order.length) row.append(el("p", { class: "muted small" }, "Nothing on the home row. Put apps on it below."));
  };
  // Pointer drag: a short hold on touch (so a swipe still scrolls), straight away with a mouse.
  const startMove = (e, tile, from) => {
    if (e.button > 0) return;
    const touch = e.pointerType === "touch";
    let started = false, timer = null, at = from;
    const x0 = e.clientX, y0 = e.clientY;
    const begin = () => { started = true; tile.classList.add("dragging"); tile.setPointerCapture?.(e.pointerId); };
    if (touch) timer = setTimeout(begin, 300);
    const move = (ev) => {
      if (!started) {
        if (touch) { if (Math.hypot(ev.clientX - x0, ev.clientY - y0) > 8) end(); return; }
        if (Math.hypot(ev.clientX - x0, ev.clientY - y0) < 4) return;
        begin();
      }
      ev.preventDefault();
      // Where it goes: before the first other tile whose middle is right of the pointer.
      const others = [...row.querySelectorAll(".home-row-tile")].filter((t) => t !== tile);
      let j = others.findIndex((t) => { const r = t.getBoundingClientRect(); return ev.clientX < r.left + r.width / 2; });
      if (j < 0) j = others.length;
      if (j !== at) {
        const [pkg] = order.splice(at, 1);
        order.splice(j, 0, pkg);
        at = j;
        row.insertBefore(tile, others[j] || null);
      }
    };
    const end = () => {
      clearTimeout(timer);
      window.removeEventListener("pointermove", move);
      window.removeEventListener("pointerup", end);
      window.removeEventListener("pointercancel", end);
      tile.classList.remove("dragging");
      if (started && at !== from) { draw(); save(order); }
    };
    window.addEventListener("pointermove", move, { passive: false });
    window.addEventListener("pointerup", end);
    window.addEventListener("pointercancel", end);
  };
  draw();
  return el("div", { class: "home-row-edit" }, el("span", {}, "Home row"), row,
    el("p", { class: "muted small" }, "Hold and drag to change the order. It shows like this on the screen within 5 minutes."));
}

function launcherAppsPanel() {
  const title = "Each display";
  const box = el("div", {}, el("h2", {}, title), el("p", { class: "muted small" }, "Loading…"));
  const PLACES = [["home", "Home row"], ["drawer", "App drawer"], ["hidden", "Hidden"]];
  const MODES = [["kids", "Kids' tablet"], ["display", "Family display"], ["tv", "Android TV"]];
  const draw = async () => {
    let d;
    try { d = await api("GET", "/api/launcher"); } catch (err) { box.replaceChildren(el("h2", {}, title), el("p", { class: "muted" }, err.message)); return; }
    if (!d.displays.length) { box.replaceChildren(el("h2", {}, title), el("p", { class: "muted small" }, "No displays are paired yet.")); return; }
    const kids = lastMembers.filter((m) => m.role === "child" && m.access !== "display");
    const put = async (disp, path, body) => {
      try { await api("PUT", `/api/launcher/${encodeURIComponent(disp.id)}/${path}`, body); } catch (err) { alert(err.message); }
      draw();
    };
    const cards = d.displays.map((disp) => {
      // What it is: a TV, a shared display, or a kids' tablet for one child or several.
      const mode = el("select", { "aria-label": `What ${disp.name} is` },
        ...MODES.map(([v, t]) => el("option", { value: v, selected: disp.mode === v ? "" : null }, t)));
      const who = whoPicker(kids, disp.forChildren, { label: "For", none: "Choose a child", noAll: true });
      const save = el("button", { type: "button", class: "tonal" }, "Save");
      const kidsRow = el("div", { class: "screen-access-kids", hidden: disp.mode === "kids" ? null : "" }, who,
        el("p", { class: "muted small" }, "Shows these children's own chores, routines and events as well as the family's."), save);
      mode.addEventListener("change", () => {
        if (mode.value === "kids") { kidsRow.hidden = false; return; } // waits for who it's for
        put(disp, "mode", { mode: mode.value });
      });
      save.addEventListener("click", () => {
        const ids = who.chosen().filter((id) => kids.some((k) => k.id === id));
        if (!ids.length) { alert("Choose which child (or children) the tablet is for."); return; }
        put(disp, "mode", { mode: "kids", forChildren: ids });
      });
      const parts = [el("legend", {}, disp.name), el("label", { class: "screen-access-row" }, el("span", {}, "What it is"), mode), kidsRow];
      if (disp.mode === "kids") parts.push(screenSettings(disp, (body) => put(disp, "screen", body)));
      if (disp.installed.length) {
        const later = el("select", { "aria-label": `Apps installed later on ${disp.name}` },
          ...[["drawer", "App drawer"], ["hidden", "Hidden"]].map(([v, t]) => el("option", { value: v, selected: disp.newApps === v ? "" : null }, t)));
        later.addEventListener("change", () => put(disp, "apps", { newApps: later.value }));
        if (disp.mode === "tv" || disp.mode === "kids") parts.push(homeRowEditor(disp, (home) => put(disp, "apps", { home })));
        parts.push(el("label", { class: "screen-access-row" }, el("span", {}, "Apps installed later"), later),
          ...[...disp.installed].sort((a, b) => a.label.localeCompare(b.label)).map((a) => {
            const sel = el("select", { "aria-label": `${a.label} on ${disp.name}` },
              ...PLACES.map(([v, t]) => el("option", { value: v, selected: (disp.places[a.pkg] || disp.newApps) === v ? "" : null }, t)));
            sel.addEventListener("change", () => put(disp, "apps", { places: { [a.pkg]: sel.value } }));
            return el("label", { class: "screen-access-row" }, el("span", {}, a.label), sel);
          }));
      } else {
        parts.push(el("p", { class: "muted small" }, "Its apps appear here once it runs FamLogic Launcher."));
      }
      const reset = el("button", { type: "button", class: "secondary" }, "Reset this display");
      reset.addEventListener("click", async () => {
        if (!confirm(`Reset ${disp.name}? It's signed out straight away and wipes itself when it next connects. Pair it again with the code shown next, and it comes back as ${disp.name}, with these settings.`)) return;
        try {
          const inv = await api("POST", `/api/launcher/${encodeURIComponent(disp.id)}/reset`);
          reset.replaceWith(el("p", { class: "small" }, `Pair ${disp.name} again with the code `, el("strong", {}, inv.code), "."));
        } catch (err) { alert(err.message); }
      });
      parts.push(el("div", { class: "screen-access-row" }, reset));
      return el("fieldset", { class: "screen-access" }, ...parts);
    });
    box.replaceChildren(el("h2", {}, title), ...cards);
  };
  draw();
  return box;
}

let corkTarget = "";
// What each display may do: Edit, View or Off for each part. A display acts only as itself
// (nobody in front of it is taken to be anyone in particular), so this is all Steward on it
// may do too. The server holds the line; the TV hides what it may not use.
function displayAccessPanel() {
  const box = el("div", {}, el("h2", {}, "What each display may do"), el("p", { class: "muted small" }, "Loading…"));
  const LEVELS = [["edit", "Edit"], ["view", "View only"], ["off", "Off"]];
  const draw = async () => {
    let d;
    try { d = await api("GET", "/api/display/access"); } catch (err) { box.replaceChildren(el("h2", {}, "What each display may do"), el("p", { class: "muted" }, err.message)); return; }
    const intro = el("p", { class: "muted small" }, "Each TV or wall tablet acts as itself, never as a person. Edit lets it tick off and add things, View only shows them, Off hides them. Steward on a display can do only what the display may.");
    if (!d.displays.length) { box.replaceChildren(el("h2", {}, "What each display may do"), intro, el("p", { class: "muted small" }, "No displays are paired yet.")); return; }
    const cards = d.displays.map((disp) => el("fieldset", { class: "screen-access" }, el("legend", {}, disp.name),
      ...d.parts.map((p) => {
        const sel = el("select", { "aria-label": `${p.name} on ${disp.name}` }, ...LEVELS.map(([v, label]) => el("option", { value: v, selected: disp.levels[p.id] === v ? "" : null }, label)));
        sel.addEventListener("change", async () => {
          try { await api("PUT", `/api/display/access/${encodeURIComponent(disp.id)}`, { levels: { [p.id]: sel.value } }); }
          catch (err) { alert(err.message); draw(); }
        });
        return el("label", { class: "screen-access-row" }, el("span", {}, p.name), sel);
      })));
    box.replaceChildren(el("h2", {}, "What each display may do"), intro, ...cards);
  };
  draw();
  return box;
}

// The Family display's settings that rarely change (Settings → Modules): pictures for the
// TV's apps, the screensaver, and how to set up a TV. Day-to-day things (quiet time,
// messages) stay on the module's page.
function displayShade() {
  const target = el("div", {}, el("p", { class: "muted small" }, "Loading…"));
  const draw = async () => {
    let b;
    try { b = await api("GET", "/api/display/board"); } catch (err) { target.replaceChildren(el("p", { class: "muted" }, err.message)); return; }
    const redraw = () => draw();
    const act = async (method, path, body) => { try { await api(method, path, body); redraw(); } catch (err) { alert(err.message); } };
    const parts = [];
  if (b.canControl && b.apps && b.apps.length) {
    parts.push(el("h2", {}, "Pictures for the TV's apps"),
      el("p", { class: "muted small" }, "Each app on a TV's launcher shows its own banner. Upload a picture to use instead (it fills the tile, 16:9, like 1280 × 720)."));
    parts.push(el("ul", { class: "list" }, ...b.apps.map((a) => {
      const path = `/api/display/apps/${encodeURIComponent(a.pkg)}/image`;
      const file = el("input", { type: "file", accept: "image/png,image/jpeg,image/webp,image/gif", hidden: "" });
      file.addEventListener("change", async () => {
        const f = file.files[0];
        if (!f) return;
        try {
          const res = await fetch(path, { method: "PUT", body: f, credentials: "same-origin" });
          if (!res.ok) { let msg = res.statusText; try { msg = (await res.json()).error || msg; } catch (_) {} throw new Error(msg); }
          redraw();
        } catch (err) { alert(err.message); }
      });
      const up = el("button", { type: "button", class: "secondary" }, a.image ? "Change" : "Upload picture");
      up.addEventListener("click", () => file.click());
      const rm = a.image ? el("button", { type: "button", class: "secondary" }, "Remove") : null;
      if (rm) rm.addEventListener("click", () => act("DELETE", path));
      const pic = a.image ? el("img", { class: "tv-pic", src: `${path}?v=${a.image}`, alt: "" }) : el("div", { class: "tv-pic" }, "App's own");
      return el("li", {}, pic, el("div", { class: "grow" }, el("div", { class: "title" }, a.label), el("div", { class: "sub" }, a.pkg)), file, up, rm);
    })));
  }
  if (b.canControl) parts.push(...screensaverPanel(redraw, b));
  if (b.canControl) parts.push(displayAccessPanel());
  if (b.canManage) parts.push(launcherAppsPanel());
  parts.push(el("h2", {}, "Setting up a TV"), el("p", { class: "muted small" }, "Install FamLogic Launcher (famlogic-launcher.apk) on the TV or display (with Obtainium or a file manager), and choose Android TV or Family display when it asks. On the Devices page, choose Pair a family display, then type the server address and the code on the device. To make FamLogic the TV's home screen on Google TV, see the guide in the wiki (Family display)."));
    target.replaceChildren(...parts.filter(Boolean));
  };
  draw();
  return [target];
}

async function renderFamilyDisplay(box, force = false) {
  if (!force && box.contains(document.activeElement) && document.activeElement.matches("input, textarea")) return;
  let b;
  try { b = await api("GET", "/api/display/board"); } catch (err) { box.replaceChildren(el("p", { class: "muted" }, err.message)); return; }
  if (box.dataset.module !== "display") return;
  const sig = JSON.stringify([b.quiet, b.messages, b.apps, b.photos, b.stream, b.displays]);
  if (!force && sig === corkDrawn && box.childElementCount) return;
  corkDrawn = sig;
  const act = async (method, path, body) => { try { await api(method, path, body); renderFamilyDisplay(box, true); } catch (err) { alert(err.message); } };
  const parts = [];
  // With more than one display: which one quiet time and messages go to ("" = all of them).
  const displays = b.displays || [];
  let to = corkTarget;
  if (displays.length > 1 && b.canControl) {
    if (!displays.some((d) => d.id === to)) to = corkTarget = "";
    const pick = el("select", {}, el("option", { value: "" }, "All displays"), ...displays.map((d) => el("option", { value: d.id }, d.name)));
    pick.value = to;
    pick.addEventListener("change", () => { corkTarget = pick.value; renderFamilyDisplay(box, true); });
    parts.push(el("label", { class: "cork-target" }, "Display", pick));
  }
  parts.push(el("h2", {}, "Quiet time"));
  if (b.quiet.on && (!b.quiet.for || !to || b.quiet.for === to)) {
    const end = el("button", { type: "button", class: "tonal" }, "End quiet time");
    end.addEventListener("click", () => act("DELETE", "/api/display/quiet"));
    parts.push(el("p", {}, b.quiet.until ? `On until ${new Date(b.quiet.until).toLocaleTimeString([], clockOpts())}` : "On until someone ends it", b.quiet.by ? `, started by ${b.quiet.by}.` : "."), b.canControl ? end : null);
  } else {
    parts.push(el("p", { class: "muted small" }, "The TV and family displays show a calm quiet-time screen (nap time)."));
    if (b.canControl) parts.push(el("div", { class: "row" }, ...[[30, "30 min"], [60, "1 hour"], [120, "2 hours"], [0, "Until I end it"]].map(([m, t]) => {
      const btn = el("button", { type: "button", class: "secondary" }, t);
      btn.addEventListener("click", () => act("POST", "/api/display/quiet", { minutes: m, to }));
      return btn;
    })));
  }
  parts.push(el("h2", {}, "Message to the TV"));
  if (b.canControl) {
    const text = el("input", { maxlength: "200", placeholder: "e.g. Inside voices please, the baby's asleep" });
    const send = el("button", { type: "submit" }, "Send to the TV");
    const form = el("form", { class: "upkeep-add" }, el("label", {}, "Message", text), el("div", { class: "row" }, send));
    form.addEventListener("submit", (ev) => { ev.preventDefault(); if (text.value.trim()) act("POST", "/api/display/messages", { text: text.value.trim(), to }); });
    parts.push(form);
  }
  if (b.messages && b.messages.length) parts.push(el("ul", { class: "list" }, ...b.messages.map((m) => el("li", {}, el("div", { class: "grow" }, el("div", { class: "title" }, m.text),
    el("div", { class: "sub" }, `${m.from} · ${new Date(m.time).toLocaleTimeString([], clockOpts())} · showing until someone presses OK`))))));
  if (b.canControl && isAdmin()) parts.push(el("p", { class: "muted small" }, "Pictures for the TV's apps, the screensaver and setting up a TV are in ",
    el("button", { type: "button", class: "link", onclick: () => { settingsTab = "modules"; modulesOpenShade = "display"; location.hash = "#/settings"; } }, "Settings → Modules → Family display"), "."));
  box.replaceChildren(...parts.filter(Boolean));
}

// Report a problem or send an idea (to the address built into this server).
$("#report-btn").addEventListener("click", async () => {
  let email = true;
  try { email = (await api("GET", "/api/report")).email; } catch (_) {}
  const kind = el("select", {}, el("option", { value: "bug" }, "Something's wrong"), el("option", { value: "feature" }, "An idea"));
  const text = el("textarea", { rows: "6", maxlength: "4000", placeholder: "What happened, or what would help?" });
  const dlg = el("dialog", {});
  const send = el("button", { type: "submit" }, "Send");
  const form = el("form", { class: "upkeep-add", method: "dialog" }, el("h2", {}, "Report a problem or send an idea"),
    el("label", {}, "What is it", kind), el("label", {}, "Tell us", text),
    el("div", { class: "muted small" }, email ? "Sent with the server's version. No names, places or family details." : "No address is set up to email this to, so it's kept on this server for your admin."),
    el("div", { class: "row" }, send, el("button", { type: "button", class: "link", onclick: () => dlg.close() }, "Cancel")));
  form.addEventListener("submit", async (ev) => {
    ev.preventDefault();
    if (!text.value.trim()) return;
    send.disabled = true;
    try {
      const r = await api("POST", "/api/report", { kind: kind.value, text: text.value.trim() });
      dlg.close();
      toast(r.emailed ? "Sent. Thank you" : "Saved on this server. Thank you");
    } catch (err) { alert(err.message); send.disabled = false; }
  });
  dlg.addEventListener("close", () => dlg.remove());
  dlg.append(form); document.body.append(dlg); dlg.showModal(); text.focus();
});

// Fence reminders are to-dos with a fence. Ones made the older way still go off, and are listed
// here (only if there are any) so they can be deleted.
let remindersDrawn = "";
async function renderFenceReminders() {
  const box = $("#fence-reminders");
  if (!isAdmin() || !places.length) { box.replaceChildren(); return; }
  let list = [];
  try { list = (await api("GET", "/api/reminders?all=1")).reminders || []; } catch (_) { return; }
  const sig = JSON.stringify([list, places.map((p) => p.id), lastMembers.map((m) => m.id)]);
  if (sig === remindersDrawn && box.childElementCount) return;
  remindersDrawn = sig;
  if (!list.length) { box.replaceChildren(); return; }
  const rows = list.map((r) => el("li", {}, el("div", { class: "grow" }, el("div", { class: "title" }, r.text),
    el("div", { class: "sub" }, `${r.name} · ${r.onLeave ? "leaving" : "arriving at"} ${r.place}`)),
    r.canDelete ? el("button", { type: "button", class: "link danger", onclick: async () => { try { await api("POST", `/api/reminders/${r.id}/delete`); remindersDrawn = ""; renderFenceReminders(); } catch (err) { alert(err.message); } } }, "Delete") : null));
  box.replaceChildren(el("div", { class: "upkeep-add" }, el("h2", {}, "Fence reminders")), el("ul", { class: "list" }, ...rows));
}

// Suggest Fences: Home and Work are added by hand (their address searched or their spot picked,
// never guessed). Other fences are suggested: one kind of place at a time (pharmacies, parks…),
// within a chosen distance of Home. The suggestions sit in the side panel, beside the map, each
// with its name and size to change and its own Add; picking one flies the map to show it and
// Home together. Nothing is made until Add is pressed.
let placeKinds = null, suggestState = null;
const SUGGEST_RADII = [500, 1000, 2000, 3000, 5000, 10000, 20000];
function closeSuggest() {
  if (!suggestState) return;
  suggestState.layer?.remove();
  suggestState = null;
  $("#suggest-panel").hidden = true;
  document.querySelector('[data-panel="fences"]').hidden = tab !== "fences";
}
async function openSuggest() {
  closeSuggest();
  const panel = $("#suggest-panel");
  document.querySelector('[data-panel="fences"]').hidden = true;
  panel.hidden = false;
  suggestState = { kind: "", radius: 3000, results: null, error: "", busy: false, picked: -1, layer: L.layerGroup().addTo(map), home: "" };
  drawSuggest();
  if (!placeKinds) {
    try { placeKinds = (await api("GET", "/api/places/kinds")).kinds; } catch (err) { placeKinds = []; suggestState && (suggestState.error = err.message); }
    drawSuggest();
  }
}
function suggestHome() {
  const homes = places.filter((p) => /^home$/i.test(p.name.trim()));
  return { homes, home: homes.find((h) => h.id === suggestState.home) || (homes.length === 1 ? homes[0] : null) };
}
function drawSuggest() {
  const st = suggestState;
  if (!st) return;
  const panel = $("#suggest-panel");
  const close = el("button", { type: "button", class: "icon-btn", title: "Close", "aria-label": "Close Suggest Fences", onclick: closeSuggest }, iconNode("close"));
  const named = (n) => places.some((p) => p.name.trim().toLowerCase() === n);
  const own = ["Home", "Work"].filter((n) => !named(n.toLowerCase())).map((n) =>
    el("button", { type: "button", class: "tonal", onclick: () => openPlaceDialog({ name: n }) }, "+ " + n));
  const parts = [el("div", { class: "suggest-head" }, el("h2", {}, "Suggest Fences"), close)];
  if (own.length) parts.push(el("div", { class: "row suggest-own" }, ...own), el("p", { class: "muted small" }, "Search the address or pick the spot on the map."));
  const { homes, home } = suggestHome();
  if (!homes.length) {
    parts.push(el("p", { class: "muted" }, "Add your Home fence first: suggestions are looked for around it."));
    panel.replaceChildren(...parts);
    return;
  }
  const field = [];
  if (homes.length > 1) {
    const which = el("select", { "aria-label": "Around which Home" }, el("option", { value: "" }, "Choose which Home"), ...homes.map((h) => el("option", { value: h.id }, `${h.name} (${circleName(h.circleId) || "fence"})`)));
    which.value = st.home;
    which.addEventListener("change", () => { st.home = which.value; st.results = null; drawSuggest(); });
    field.push(el("label", {}, "Around", which));
  }
  const kind = el("select", { "aria-label": "Kind of place" }, el("option", { value: "" }, placeKinds ? "Choose a kind of place" : "Loading…"));
  const groups = {};
  (placeKinds || []).forEach((k) => (groups[k.group] = groups[k.group] || []).push(k));
  for (const [g, ks] of Object.entries(groups)) kind.append(el("optgroup", { label: g }, ...ks.map((k) => el("option", { value: k.id }, k.name))));
  kind.value = st.kind;
  const radius = el("select", { "aria-label": "How far from Home" }, ...SUGGEST_RADII.map((m) => el("option", { value: String(m) }, "Within " + fmtDistance(m))));
  radius.value = String(st.radius);
  const go = el("button", { type: "submit", disabled: !home || !kind.value || st.busy ? "" : null }, st.busy ? "Looking…" : "Search");
  kind.addEventListener("change", () => { st.kind = kind.value; go.disabled = !home || !kind.value; });
  radius.addEventListener("change", () => { st.radius = +radius.value; });
  const form = el("form", { class: "suggest-form" }, ...field, el("label", {}, "Look for", kind), el("label", {}, "How far", radius), go);
  form.addEventListener("submit", (e) => { e.preventDefault(); searchSuggest(); });
  parts.push(form);
  if (st.error) parts.push(el("div", { class: "suggest-error", role: "alert" }, el("p", {}, st.error), el("button", { type: "button", class: "secondary", onclick: searchSuggest }, "Try again")));
  if (st.results) {
    if (!st.results.length) parts.push(el("p", { class: "muted" }, `None found within ${fmtDistance(st.radius)} of ${home ? home.name : "Home"}. Try further, or another kind.`));
    else parts.push(el("ul", { class: "list suggest-results", "aria-label": "Suggestions" }, ...st.results.map((r, i) => suggestRow(r, i, home))));
    parts.push(el("p", { class: "muted small" }, "From OpenStreetMap. Only Home's spot is sent to look."));
  }
  panel.replaceChildren(...parts);
}
async function searchSuggest() {
  const st = suggestState;
  const { home } = suggestHome();
  if (!st || !home || !st.kind) return;
  st.busy = true; st.error = ""; st.results = null; st.picked = -1; st.layer.clearLayers();
  drawSuggest();
  try {
    const found = (await api("GET", `/api/places/nearby?lat=${home.lat}&lon=${home.lon}&r=${st.radius}&kind=${encodeURIComponent(st.kind)}`)).places || [];
    if (suggestState !== st) return;
    const have = new Set(places.map((p) => p.name.trim().toLowerCase()));
    st.results = found.filter((p) => !have.has(p.name.trim().toLowerCase())).map((p) => ({ ...p, size: 60, added: false }));
  } catch (err) {
    if (suggestState !== st) return;
    st.error = err.message;
  }
  st.busy = false;
  drawSuggest();
}
function pickSuggestion(i, home) {
  const st = suggestState, r = st.results[i];
  st.picked = i;
  st.layer.clearLayers();
  L.circle([r.lat, r.lon], { radius: r.size, color: getComputedStyle(document.documentElement).getPropertyValue("--accent").trim() || "#6750a4", weight: 2, fillOpacity: 0.15 }).addTo(st.layer);
  L.circleMarker([r.lat, r.lon], { radius: 6, weight: 2, fillOpacity: 1 }).bindTooltip(r.name).addTo(st.layer);
  // The suggestion and Home together, so how far it is reads at a glance.
  map.flyToBounds(L.latLngBounds([[r.lat, r.lon], [home.lat, home.lon]]).pad(0.15), { padding: [40, 40], maxZoom: 17, duration: 0.8 });
  document.querySelectorAll(".suggest-results > li").forEach((li, k) => li.classList.toggle("picked", k === i));
}
function suggestRow(r, i, home) {
  const name = el("input", { value: r.name, maxlength: "60", "aria-label": "Fence name" });
  const size = el("input", { type: "number", min: "30", max: "5000", step: "10", value: String(r.size), "aria-label": "Fence size, radius in meters", class: "suggest-size" });
  name.addEventListener("input", () => { r.name = name.value; });
  size.addEventListener("input", () => { r.size = Math.max(30, Math.min(5000, +size.value || 60)); if (suggestState.picked === i) pickSuggestion(i, home); });
  const add = el("button", { type: "button", class: r.added ? "secondary" : "", disabled: r.added ? "" : null }, r.added ? "Added" : "Add");
  add.addEventListener("click", async (e) => {
    e.stopPropagation();
    if (!r.name.trim()) { name.focus(); return; }
    add.disabled = true;
    try {
      await api("POST", "/api/admin/places", { circleId: home.circleId || (circles[0] && circles[0].id), name: r.name.trim(), lat: r.lat, lon: r.lon, radius: r.size, kind: r.kind, category: r.category });
      r.added = true; add.textContent = "Added"; add.className = "secondary";
      toast(`Added the fence ${r.name.trim()}`);
      refresh();
    } catch (err) { add.disabled = false; alert(err.message); }
  });
  const li = el("li", { class: "suggest-row" + (suggestState.picked === i ? " picked" : ""), tabindex: "0" },
    el("div", { class: "grow" }, name, el("div", { class: "row suggest-meta" }, el("span", { class: "muted small" }, `${fmtDistance(r.metres)} away · ${r.category}`), el("label", { class: "small" }, "Size (m)", size))), add);
  li.addEventListener("click", (e) => { if (!e.target.closest("input, button")) pickSuggestion(i, home); });
  li.addEventListener("focusin", (e) => { if (e.target === li) pickSuggestion(i, home); });
  li.addEventListener("keydown", (e) => { if (e.target === li && (e.key === "Enter" || e.key === " ")) { e.preventDefault(); pickSuggestion(i, home); } });
  return li;
}
$("#look-around-btn").addEventListener("click", () => openSuggest());
document.querySelectorAll(".tabs [data-tab]").forEach((b) => b.addEventListener("click", closeSuggest));

// ---- Maintenance: everything the family looks after. Homes (Home care), vehicles (Vehicles)
// and everything else (appliances, computers, servers, their own kinds) each keep their own
// records and pages; Maintenance shows them together, with what's coming up, soonest first,
// and what's been spent. The tabs open Home care and Vehicles as they always were.
let maintTab = (() => { try { return localStorage.getItem("maintTab") || "overview"; } catch (_) { return "overview"; } })();
function setMaintTab(t) { maintTab = t; try { localStorage.setItem("maintTab", t); } catch (_) {} }
let maintDrawn = "", assetOpen = "";
const ASSET_KIND_NAMES = { property: "Home", car: "Car", truck: "Truck", van: "Van", motorcycle: "Motorcycle", rv: "RV", trailer: "Trailer", boat: "Boat", appliance: "Appliance", computer: "Computer", server: "Server", tool: "Tool", other: "Other" };
const money0 = (n) => (n || 0).toLocaleString([], { style: "currency", currency: (Intl.NumberFormat().resolvedOptions().currency) || "USD", maximumFractionDigits: 0 }).replace(/^[A-Z]{3}\s?/, "");

async function renderMaintenance(box, force = false) {
  const tabs = [["overview", "Coming up"], ["homestead", modName("homestead")], ["garage", modName("garage")], ["assets", "Other things"]]
    .filter(([k]) => !["homestead", "garage"].includes(k) || moduleOn(k));
  if (!tabs.some(([k]) => k === maintTab)) setMaintTab("overview");
  let bar = box.querySelector(":scope > .tasks-tabs"), body = box.querySelector(":scope > .tasks-body");
  if (!bar || !body) {
    bar = el("div", { class: "toggles tasks-tabs", role: "tablist", "aria-label": "Maintenance" });
    body = el("div", { class: "tasks-body" });
    box.replaceChildren(bar, body);
  }
  bar.replaceChildren(...tabs.map(([k, t]) => el("button", { type: "button", class: "toggle", role: "tab", "aria-selected": String(k === maintTab), "aria-pressed": String(k === maintTab),
    onclick: () => { if (k !== maintTab) { setMaintTab(k); renderMaintenance(box, true); } } }, t)));
  if (body.dataset.module !== maintTab) {
    body.dataset.module = maintTab;
    body.replaceChildren();
    maintDrawn = homeDrawnH = vehicleLogDrawn = "";
  }
  if (maintTab === "homestead") return renderHomeCare(body, force);
  if (maintTab === "garage") return renderVehicleLog(body, force);
  if (maintTab === "assets") return renderAssets(body, force);
  return renderMaintOverview(body, force);
}

async function renderMaintOverview(box, force) {
  let d;
  try { d = await api("GET", "/api/maintenance"); } catch (err) { box.replaceChildren(el("p", { class: "muted" }, err.message)); return; }
  if (box.dataset.module !== "overview") return;
  const sig = JSON.stringify(d);
  if (!force && sig === maintDrawn && box.childElementCount) return;
  maintDrawn = sig;
  const go = (area, id) => () => {
    if (area === "home") { homeProperty = id; setMaintTab("homestead"); }
    else if (area === "vehicles") { vehicleOpen = id; setMaintTab("garage"); }
    else { assetOpen = id; setMaintTab("assets"); }
    renderMaintenance(box.parentElement, true);
  };
  const today = new Date().toISOString().slice(0, 10);
  const up = d.upcoming.slice(0, 30).map((j) => el("li", { class: j.overdue ? "overdue" : "" },
    el("div", { class: "grow" }, el("div", { class: "title" }, j.title), el("div", { class: "sub" }, [ASSET_KIND_NAMES[j.assetKind] || j.assetKind, j.asset, EVERY_TEXT(j.every)].filter(Boolean).join(" · "))),
    el("span", { class: "badge" + (j.overdue ? " warn" : "") }, j.overdue ? "overdue since " + j.due : j.due === today ? "today" : j.due)));
  const groups = { home: [], vehicles: [], assets: [] };
  d.assets.forEach((a) => groups[a.area].push(a));
  const assetList = (title, list) => list.length ? [el("h3", {}, title), el("ul", { class: "list compact" }, ...list.map((a) => el("li", { class: "clickable", onclick: go(a.area, a.id) },
    el("div", { class: "grow" }, el("div", { class: "title" }, a.name), el("div", { class: "sub" }, [ASSET_KIND_NAMES[a.kind] || a.kind, a.next ? "next " + a.next : "", a.spend12 ? money0(a.spend12) + " this year" : ""].filter(Boolean).join(" · "))))))] : [];
  const sp = d.spend12 || {};
  const spend = [["vehicles", "Vehicle service"], ["fuel", "Fuel"], ["assets", "Other things"]].filter(([k]) => sp[k]).map(([k, t]) => `${t} ${money0(sp[k])}`);
  box.replaceChildren(el("div", { class: "two-pane" },
    el("div", { class: "panel" }, el("h2", {}, "Coming up"), up.length ? el("ul", { class: "list compact maint-upcoming" }, ...up) : el("p", { class: "muted" }, "Nothing coming up. Upkeep that repeats shows here once it's set up (in Home care, on a vehicle's service, or on another thing)."),
      el("p", { class: "muted small" }, "Each job is one chore in Tasks: tick it there, or here, and it moves on.")),
    el("div", { class: "panel" }, el("h2", {}, "Everything you look after"), ...assetList(modName("homestead"), groups.home), ...assetList(modName("garage"), groups.vehicles), ...assetList("Other things", groups.assets),
      d.assets.length ? null : el("p", { class: "muted" }, "Nothing yet."),
      el("p", { class: "muted small" }, spend.length ? "Spent in the last 12 months: " + spend.join(" · ") : "No costs logged in the last 12 months."))));
}

async function renderAssets(box, force) {
  if (!force && box.contains(document.activeElement) && document.activeElement.matches("input, select")) return;
  let d;
  let away = { assets: [] };
  try { [d, away] = await Promise.all([api("GET", "/api/assets"), api("GET", "/api/assets?putAway=1").catch(() => ({ assets: [] }))]); } catch (err) { box.replaceChildren(el("p", { class: "muted" }, err.message)); return; }
  if (box.dataset.module !== "assets") return;
  const sig = JSON.stringify([d, away, assetOpen]);
  if (!force && sig === maintDrawn && box.childElementCount) return;
  maintDrawn = sig;
  const redraw = () => renderAssets(box, true);
  const act = async (method, path, body) => { try { const r = await api(method, path, body); if (r && r.id && method === "POST" && path === "/api/assets") assetOpen = r.id; redraw(); } catch (err) { alert(err.message); } };
  if (!d.assets.some((a) => a.id === assetOpen)) assetOpen = d.assets[0] ? d.assets[0].id : "";
  const kindSel = (v) => { const s = el("select", { "aria-label": "Kind" }, ...d.kinds.map((k) => el("option", { value: k }, ASSET_KIND_NAMES[k] || k))); s.value = v || "appliance"; return s; };
  const fields = (a) => {
    const f = { name: el("input", { value: a.name || "", maxlength: "60", placeholder: "e.g. Dishwasher, Office laptop, Home server", required: "" }), kind: kindSel(a.kind),
      make: el("input", { value: a.make || "", maxlength: "60" }), model: el("input", { value: a.model || "", maxlength: "60" }), serial: el("input", { value: a.serial || "", maxlength: "80" }),
      where: el("input", { value: a.where || "", maxlength: "60", placeholder: "Kitchen, the cabin…" }), bought: el("input", { type: "date", value: a.bought || "" }), warranty: el("input", { type: "date", value: a.warranty || "" }) };
    const lab = (t, x) => el("label", { class: "stacked-label" }, t, x);
    return { f, node: el("div", { class: "asset-fields" }, el("div", { class: "row" }, lab("Name", f.name), lab("Kind", f.kind), lab("Where", f.where)),
      el("div", { class: "row" }, lab("Make", f.make), lab("Model", f.model), lab("Serial", f.serial)), el("div", { class: "row" }, lab("Bought", f.bought), lab("Warranty to", f.warranty))) };
  };
  const values = (f) => Object.fromEntries(Object.entries(f).map(([k, x]) => [k, x.value.trim()]));
  const list = el("ul", { class: "list compact" }, ...d.assets.map((a) => el("li", { class: "clickable" + (a.id === assetOpen ? " selected" : ""), onclick: () => { assetOpen = a.id; redraw(); } },
    el("div", { class: "grow" }, el("div", { class: "title" }, a.name), el("div", { class: "sub" }, [ASSET_KIND_NAMES[a.kind], a.where].filter(Boolean).join(" · "))))));
  let addForm = null;
  if (d.canEdit) {
    const { f, node } = fields({});
    addForm = el("details", { class: "panel" }, el("summary", {}, "+ Add something to look after"), el("form", { class: "upkeep-add", onsubmit: (ev) => { ev.preventDefault(); act("POST", "/api/assets", values(f)); } }, node, el("button", { type: "submit" }, "Add")));
  }
  const a = d.assets.find((x) => x.id === assetOpen);
  let detail = el("p", { class: "muted" }, d.assets.length ? "" : "Nothing here yet: appliances, computers, servers, tools or anything else you look after.");
  if (a) {
    const today = new Date().toISOString().slice(0, 10);
    const warrantyNote = a.warranty ? (a.warranty >= today ? `Under warranty to ${a.warranty}` : `Warranty ended ${a.warranty}`) : "";
    const hist = a.service.slice().reverse().map((e, ri) => {
      const i = a.service.length - 1 - ri;
      return el("li", {}, el("div", { class: "grow" }, el("div", { class: "title" }, e.what), el("div", { class: "sub" }, [e.date, e.cost ? money0(e.cost) : ""].filter(Boolean).join(" · "))),
        d.canEdit ? el("button", { type: "button", class: "link", onclick: () => { if (confirm("Take this entry back?")) act("DELETE", `/api/assets/${a.id}/service/${i}`); } }, "Remove") : null);
    });
    const jobs = a.reminders.map((c) => el("li", {}, el("div", { class: "grow" }, el("div", { class: "title" }, c.title), el("div", { class: "sub" }, [EVERY_TEXT(c.every), c.due ? "next " + c.due : ""].filter(Boolean).join(" · ")))));
    let log = null, edit = null;
    if (d.canEdit) {
      const what = el("input", { placeholder: "What was done", maxlength: "80", required: "" }), date = el("input", { type: "date", value: today }), cost = el("input", { type: "number", min: "0", step: "0.01", placeholder: "Cost", class: "points-in" });
      const every = el("select", { "aria-label": "Comes round" }, ...[["", "Just this once"], ["month", "Every month"], ["3 months", "Every 3 months"], ["6 months", "Every 6 months"], ["12 months", "Every year"], ["24 months", "Every 2 years"]].map(([v, t]) => el("option", { value: v }, t)));
      log = el("form", { class: "row upkeep-add", onsubmit: (ev) => { ev.preventDefault(); act("POST", `/api/assets/${a.id}/service`, { what: what.value.trim(), date: date.value, cost: Number(cost.value) || 0, every: every.value }); } },
        what, date, cost, every, el("button", { type: "submit" }, "Log it"));
      const { f, node } = fields(a);
      edit = el("details", {}, el("summary", {}, "Change its details"), el("form", { onsubmit: (ev) => { ev.preventDefault(); act("PUT", `/api/assets/${a.id}`, values(f)); } }, node,
        el("div", { class: "row" }, el("button", { type: "submit" }, "Save"), el("button", { type: "button", class: "link danger", onclick: () => { if (confirm(`Remove "${a.name}"? It's put away with its history (you can bring it back), and its upkeep chores stop.`)) { assetOpen = ""; act("DELETE", `/api/assets/${a.id}`); } } }, "Remove it"))));
    }
    detail = el("div", { class: "panel" }, el("h2", {}, a.name), el("p", { class: "muted small" }, [ASSET_KIND_NAMES[a.kind], [a.make, a.model].filter(Boolean).join(" "), a.serial && "serial " + a.serial, a.where, a.bought && "bought " + a.bought, warrantyNote].filter(Boolean).join(" · ")),
      el("h3", {}, "Comes round"), jobs.length ? el("ul", { class: "list compact" }, ...jobs) : el("p", { class: "muted small" }, "Nothing repeats yet: log a job and say how often it comes round."),
      el("h3", {}, "History"), log, hist.length ? el("ul", { class: "list compact" }, ...hist) : el("p", { class: "muted small" }, "Nothing logged yet."),
      a.spend12 ? el("p", { class: "muted small" }, `Spent in the last 12 months: ${money0(a.spend12)}`) : null, edit);
  }
  // Put away: removed, kept with their history; bringing one back brings its upkeep chores back too.
  const putAway = away.assets.length ? el("details", { class: "panel" }, el("summary", {}, `Put away (${away.assets.length})`),
    el("ul", { class: "list compact" }, ...away.assets.map((x) => el("li", {}, el("div", { class: "grow" }, el("div", { class: "title" }, x.name),
      el("div", { class: "sub" }, [ASSET_KIND_NAMES[x.kind], x.service.length ? `${x.service.length} in its history` : ""].filter(Boolean).join(" · "))),
      d.canEdit ? el("button", { type: "button", class: "link", onclick: () => { assetOpen = x.id; act("POST", `/api/assets/${x.id}/restore`); } }, "Bring back") : null)))) : null;
  box.replaceChildren(el("div", { class: "two-pane" }, el("div", {}, el("div", { class: "panel" }, list), addForm, putAway), detail));
}

// ---- Tools: small things, each opened on its own. Switched on and off here (by an admin) or in
// Settings → Modules, like any module.
const TOOL_IDS = ["meetings", "fuel", "progress", "weatheralerts", "screentime"];
const toolsOn = () => TOOL_IDS.some((id) => moduleOn(id));
// The Tools workspace: the tools switched on down the left, and the one chosen beside them (on a
// phone, the list across the top). #/tools opens the last one used (or the first); an admin's
// "Switch tools on or off" shows the cards with their switches.
let toolLast = (() => { try { return localStorage.getItem("toolLast") || ""; } catch (_) { return ""; } })();
let toolsManaging = false;
// Tools: a place to use the tools that are on. Wide screens: the tools down the left and the
// chosen one beside them. Phones: each tool a box on the page that opens right there (tap it
// again, or its name, to close it). An admin turns a tool off from its ⋯ (for the whole family)
// and on again under More tools.
const TOOL_ICONS = { meetings: "people", fuel: "car", progress: "star", weatheralerts: "storm", screentime: "device" };
const toolsNarrow = () => matchMedia("(max-width: 720px)").matches;
async function setToolOn(id, on) {
  const enabled = Object.fromEntries(modules.map((x) => [x.id, !!x.enabled]));
  enabled[id] = on;
  try {
    setModules(await api("PUT", "/api/admin/modules", { enabled, setupDone: true }));
    toast(`${displayName(moduleInfo(id))} is ${on ? "on" : "off for the family"}`);
    if (!on && location.hash === "#/" + routeOf(id)) location.hash = "#/tools"; else renderView();
  } catch (err) { alert(err.message); }
}
function renderToolsPage(chosen) {
  $("#module-title").textContent = "Tools";
  $("#module-desc").textContent = "Small things for the family, side by side.";
  const box = $("#module-soon");
  box.classList.remove("soon");
  const narrow = toolsNarrow();
  const on = TOOL_IDS.map((id) => moduleInfo(id)).filter((m) => m && m.enabled && m.available !== false);
  const off = TOOL_IDS.map((id) => moduleInfo(id)).filter((m) => m && !m.enabled && m.available !== false);
  if (chosen) toolsManaging = false;
  // On a phone nothing opens until it's tapped; on a wide screen the last one used (or the first).
  const id = toolsManaging ? "" : (chosen || (narrow ? "" : (on.some((m) => m.id === toolLast) ? toolLast : (on[0] || {}).id || "")));
  if (id && !on.some((m) => m.id === id)) toolsManaging = !!isAdmin();
  if (id) { toolLast = id; try { localStorage.setItem("toolLast", id); } catch (_) {} }
  let work = box.querySelector(":scope > .tools-work");
  if (!work || box.dataset.module !== "tools" || work.dataset.narrow !== String(narrow)) {
    box.dataset.module = "tools"; box.dataset.tool = "";
    work = el("div", { class: "tools-work" + (narrow ? " boxes" : ""), "data-narrow": String(narrow) }, el("nav", { class: "tools-nav", "aria-label": "Tools" }), el("div", { class: "tools-pane" }));
    box.replaceChildren(work);
  }
  const nav = work.querySelector(".tools-nav");
  let pane = work.querySelector(".tools-pane");
  const current = toolsManaging ? "" : id;
  const menuFor = (m) => isAdmin() ? moreButton(`More for ${displayName(m)}`, [["Disable tool", () => setToolOn(m.id, false)]]) : null;
  const link = (m) => {
    const i = el("span", { class: "tool-icon", "aria-hidden": "true" }); i.innerHTML = icon(TOOL_ICONS[m.id] || "spark");
    const open = m.id === current;
    return el("a", { href: open && narrow ? "#/tools" : "#/" + routeOf(m.id), class: "tools-link" + (open ? " on" : ""), ...(open ? { "aria-current": "page" } : {}),
      ...(narrow ? { "aria-expanded": String(open) } : {}), onclick: () => { toolsManaging = false; } }, i, el("span", { class: "grow" }, displayName(m)),
      narrow ? el("span", { class: "tool-chev", "aria-hidden": "true" }, open ? "▴" : "▾") : null);
  };
  const more = isAdmin() && off.length ? el("button", { type: "button", class: "tools-link manage" + (toolsManaging ? " on" : ""), onclick: () => {
    toolsManaging = !(toolsManaging && narrow); // on a phone a second tap closes it
    if (location.hash !== "#/tools") location.hash = "#/tools"; else renderToolsPage();
  } }, "More tools") : null;
  if (narrow) {
    // Each tool a box; the open one holds the pane.
    const boxes = on.map((m) => {
      const b = el("div", { class: "panel tool-box" + (m.id === current ? " open" : "") }, el("div", { class: "tool-box-head" }, link(m), menuFor(m)));
      if (m.id === current) b.append(pane);
      return b;
    });
    nav.replaceChildren(...boxes, ...(more ? [more] : []));
    if (toolsManaging) nav.append(pane);
  } else {
    nav.replaceChildren(...on.map((m) => el("div", { class: "tools-row" }, link(m), menuFor(m))), ...(more ? [more] : []));
    if (pane.parentElement !== work) work.append(pane);
  }
  if (!on.length && !isAdmin()) { pane.replaceChildren(el("p", { class: "muted" }, "No tools are switched on. An admin switches them on.")); return; }
  if (toolsManaging || (!id && !narrow)) { pane.dataset.module = "tools"; pane.dataset.tool = ""; renderToolCards(pane, off); return; }
  if (!id) { pane.replaceChildren(); pane.dataset.tool = ""; if (!on.length) nav.prepend(el("p", { class: "muted" }, "No tools are on yet.")); return; }
  // The chosen tool draws into the pane, starting fresh when it changes.
  const mod = id === "fuel" ? "garage" : id;
  if (pane.dataset.module !== mod || pane.dataset.tool !== id) {
    pane.dataset.module = mod; pane.dataset.tool = id; pane.replaceChildren();
    vehicleLogDrawn = progressDrawn = meetingsDrawn = weatherDrawn = screenDrawn = "";
  }
  if (id === "fuel") renderVehicleLog(pane);
  else if (id === "progress") renderProgress(pane);
  else if (id === "meetings") renderMeetings(pane);
  else if (id === "weatheralerts") renderWeatherAlerts(pane);
  else if (id === "screentime") renderScreenTime(pane);
}
// Switching between a phone's width and a wide one redraws Tools in the other layout.
matchMedia("(max-width: 720px)").addEventListener("change", () => { if (location.hash.startsWith("#/tools") || TOOL_IDS.some((t) => location.hash === "#/" + routeOf(t))) renderView(); });

// The tools that are off, each with Turn on (an admin's). Others see nothing to switch.
function renderToolCards(box, off) {
  box.dataset.module = "tools";
  const list = off || TOOL_IDS.map((id) => moduleInfo(id)).filter((m) => m && !m.enabled && m.available !== false);
  if (!list.length) { box.replaceChildren(el("p", { class: "muted" }, "Every tool is on.")); return; }
  const cards = list.map((m) => {
    const shape = el("span", { class: "tool-icon" }); shape.innerHTML = icon(TOOL_ICONS[m.id] || "spark");
    return el("div", { class: "panel tool-card off" }, el("div", { class: "row" }, shape, el("h2", { class: "grow" }, displayName(m))),
      el("p", { class: "muted small" }, m.description),
      isAdmin() ? el("button", { type: "button", class: "tonal", onclick: () => setToolOn(m.id, true) }, "Turn on") : el("p", { class: "muted small" }, "An admin switches it on."));
  });
  box.replaceChildren(el("h2", { class: "tools-more-title" }, "More tools"), el("div", { class: "tool-grid" }, ...cards));
}


// Weather Alerts: official warnings (US National Weather Service) for where you are, your places,
// and family who share their location with you. Your own choice to switch on; nobody else sees it.
let weatherDrawn = "";
const WEATHER_LEVELS = [["warnings", "Warnings only"], ["watches", "Warnings and watches"], ["advisories", "Warnings, watches and advisories"], ["all", "Everything, statements too"]];
const WEATHER_SPOT = { ok: "", stale: "Last location is old", unknown: "No location yet", outside: "Not covered (US only)", unavailable: "Not available now" };
// Screen Time (parents): each kids' tablet's minutes per app, the last 30 days, and its
// questions for more time, answered here (15, 30 or 60 minutes, or no).
let screenDrawn = "";
const isParentHere = () => isAdmin() || (me.member && me.member.role === "parent");
const fmtMinutes = (n) => n >= 60 ? `${Math.floor(n / 60)} h ${n % 60 ? (n % 60) + " min" : ""}`.trim() : `${n} min`;
async function renderScreenTime(box, force = false) {
  if (!isParentHere()) { box.replaceChildren(el("p", { class: "muted" }, "Only parents see screen time.")); return; }
  let d;
  try { d = await api("GET", "/api/launcher/screen-report"); } catch (err) { box.replaceChildren(el("p", { class: "muted" }, err.message)); return; }
  if (box.dataset.tool !== "screentime") return;
  const sig = JSON.stringify(d);
  if (!force && sig === screenDrawn && box.childElementCount) return;
  screenDrawn = sig;
  if (!d.tablets.length) {
    box.replaceChildren(el("p", { class: "muted" }, "No kids' tablets yet. Set a display to Kids' tablet in Settings → Modules → Family display, and its time shows here."));
    return;
  }
  const kidName = (ids) => ids.map((id) => (lastMembers.find((m) => m.id === id) || {}).name).filter(Boolean).join(" and ");
  const cards = d.tablets.map((t) => {
    const parts = [el("h2", {}, t.name + (t.forChildren.length ? ` · ${kidName(t.forChildren)}` : ""))];
    const sc = t.screen;
    const limits = [sc.dailyMinutes ? `${fmtMinutes(sc.dailyMinutes)} a day` : "No daily limit"];
    if (sc.school) limits.push(`school nights ${sc.school.from}–${sc.school.to}`);
    if (sc.weekend) limits.push(`weekends ${sc.weekend.from}–${sc.weekend.to}`);
    parts.push(el("p", { class: "muted small" }, (sc.school || sc.weekend ? "Bedtime: " : "") + limits.join(" · ") + ". Change it in Settings → Modules → Family display."));
    // Questions waiting.
    for (const a of sc.asks.filter((x) => !x.answer)) {
      const answer = async (minutes) => {
        try { await api("POST", `/api/launcher/${encodeURIComponent(t.id)}/asks/${encodeURIComponent(a.id)}`, { minutes }); toast(minutes ? `Gave ${minutes} more minutes` : "Said no"); }
        catch (err) { alert(err.message); }
        renderScreenTime(box, true);
      };
      parts.push(el("div", { class: "panel screen-ask" }, el("p", {}, `Asks for more time${a.label ? " on " + a.label : ""}.`),
        el("div", { class: "row wrap" }, ...[15, 30, 60].map((n) => el("button", { type: "button", class: "tonal", onclick: () => answer(n) }, `${n} min`)),
          el("button", { type: "button", class: "secondary", onclick: () => answer(0) }, "No"))));
    }
    if (!t.days.length) parts.push(el("p", { class: "muted small" }, "No time counted yet."));
    else parts.push(el("ul", { class: "list" }, ...t.days.map((day) => el("li", {},
      el("details", {}, el("summary", {}, el("strong", {}, day.day === new Date().toISOString().slice(0, 10) ? "Today" : day.day), " · ", fmtMinutes(day.total), day.extra ? ` (+${day.extra} min given)` : ""),
        el("ul", { class: "list small" }, ...day.apps.map((a) => el("li", { class: "row" }, el("span", { class: "grow" }, a.label), el("span", { class: "muted" }, fmtMinutes(a.minutes))))))))));
    return el("div", { class: "panel" }, ...parts);
  });
  box.replaceChildren(...cards);
}

async function renderWeatherAlerts(box, force = false) {
  if (!force && box.contains(document.activeElement) && document.activeElement.matches("input, select")) return;
  let d;
  try { d = await api("GET", "/api/weather/alerts"); } catch (err) { box.replaceChildren(el("p", { class: "muted" }, err.message)); return; }
  if (box.dataset.tool !== "weatheralerts") return;
  const sig = JSON.stringify(d);
  if (!force && sig === weatherDrawn && box.childElementCount) return;
  weatherDrawn = sig;
  const w = d.watch;
  const save = async (patch) => {
    try { await api("PUT", "/api/weather/alerts", { ...w, ...patch }); renderWeatherAlerts(box, true); } catch (err) { alert(err.message); }
  };
  const note = el("p", { class: "muted small" }, `From the ${d.provider}, for places in the ${d.coverage}. A help alongside your phone's own emergency alerts, not instead of them.`);
  if (!w.on) {
    box.replaceChildren(el("div", { class: "panel weather-alerts" }, el("h2", {}, "Weather Alerts"), note,
      el("p", {}, "Watch where you are, your places, and family who share their location with you."),
      el("button", { type: "button", onclick: () => save({ on: true, here: true, notify: true, level: w.level || "warnings" }) }, "Turn on for me")));
    return;
  }
  // The alerts now.
  const when = (s) => s ? new Date(s).toLocaleString([], { weekday: "short", hour: "numeric", minute: "2-digit" }) : "";
  const alerts = (d.alerts || []).map((a) => el("details", { class: "panel weather-alert sev-" + String(a.severity || "").toLowerCase() },
    el("summary", {}, el("strong", {}, a.event), el("span", { class: "muted small" }, " · " + (a.for || []).join(", "))),
    a.headline ? el("p", {}, a.headline) : null,
    el("p", { class: "muted small" }, [a.area, a.sender, a.sent && "Issued " + when(a.sent), a.expires && "Until " + when(a.expires)].filter(Boolean).join(" · ")),
    a.instruction ? el("div", {}, el("h3", {}, "What to do"), el("p", { class: "pre" }, a.instruction)) : null,
    a.description ? el("p", { class: "pre small" }, a.description) : null));
  const spots = (d.spots || []).map((s) => el("li", {}, s.label, WEATHER_SPOT[s.status] ? el("span", { class: "muted small" }, " · " + WEATHER_SPOT[s.status]) : null));
  const updated = d.updated ? "Checked " + new Date(d.updated).toLocaleTimeString([], { hour: "numeric", minute: "2-digit" }) : "Not checked yet";
  const status = el("p", { class: "muted small" }, d.error ? `${updated}. Couldn't check just now: ${d.error}.` : updated + ".");
  // What you watch.
  const here = el("input", { type: "checkbox", id: "wa-here", ...(w.here ? { checked: "" } : {}) });
  const placeRows = d.places.map((p) => el("button", { type: "button", class: "who-row", "data-id": p.id, "aria-pressed": String((w.places || []).includes(p.id)), onclick: (ev) => { const b = ev.currentTarget; b.setAttribute("aria-pressed", String(b.getAttribute("aria-pressed") !== "true")); } }, el("span", { class: "grow" }, p.name)));
  const people = lastMembers.filter((m) => d.people.some((p) => p.id === m.id));
  const who = people.length ? whoPicker(people, w.people || [], { label: "People", none: "Nobody" }) : el("p", { class: "muted small" }, "Nobody shares their location with you yet.");
  const level = el("select", { id: "wa-level" }, ...WEATHER_LEVELS.map(([v, t]) => el("option", { value: v, ...(v === (w.level || "warnings") ? { selected: "" } : {}) }, t)));
  const notify = el("input", { type: "checkbox", id: "wa-notify", ...(w.notify ? { checked: "" } : {}) });
  const qf = el("input", { type: "time", value: w.quietFrom || "", "aria-label": "Quiet from" });
  const qt = el("input", { type: "time", value: w.quietTo || "", "aria-label": "Quiet until" });
  const settings = el("details", { class: "panel weather-settings" }, el("summary", {}, "What I watch"),
    el("label", { class: "row" }, here, " Where I am"),
    d.places.length ? el("div", {}, el("h3", {}, "Places"), el("div", { class: "who-list", role: "group", "aria-label": "Places" }, ...placeRows)) : null,
    el("h3", {}, "People"), who,
    el("label", { class: "stack" }, "Which alerts", level),
    el("label", { class: "row" }, notify, " Notify me"),
    el("div", { class: "row" }, el("span", {}, "Quiet hours"), qf, el("span", {}, "to"), qt),
    el("p", { class: "muted small" }, "In quiet hours only extreme alerts notify; they're all still listed here. Your phone's own settings still apply."),
    el("div", { class: "row" },
      el("button", { type: "button", onclick: () => save({ here: here.checked, places: placeRows.filter((b) => b.getAttribute("aria-pressed") === "true").map((b) => b.dataset.id),
        people: who.chosen ? who.chosen().filter((id) => d.people.some((p) => p.id === id)) : [], level: level.value, notify: notify.checked, quietFrom: qf.value, quietTo: qt.value }) }, "Save"),
      el("button", { type: "button", class: "text", onclick: () => save({ on: false }) }, "Turn off for me")));
  box.replaceChildren(el("div", { class: "weather-alerts" },
    alerts.length ? el("div", {}, ...alerts) : el("p", { class: "panel" }, d.error && !d.updated ? "Couldn't check yet." : "No alerts for the places you watch."),
    status, el("ul", { class: "weather-spots muted small" }, ...spots), settings, note));
}

// Progress Tracker: numbers toward a goal, the family's and each person's own.
let progressDrawn = "", progressOpen = "";
async function renderProgress(box, force = false) {
  if (!force && box.contains(document.activeElement) && document.activeElement.matches("input, select")) return;
  let d;
  let away = { trackers: [] };
  try { [d, away] = await Promise.all([api("GET", "/api/progress"), api("GET", "/api/progress?putAway=1").catch(() => ({ trackers: [] }))]); } catch (err) { box.replaceChildren(el("p", { class: "muted" }, err.message)); return; }
  if (box.dataset.module !== "progress") return;
  const sig = JSON.stringify([d, away, progressOpen]);
  if (!force && sig === progressDrawn && box.childElementCount) return;
  progressDrawn = sig;
  const redraw = () => renderProgress(box, true);
  const act = async (method, path, body) => { try { const r = await api(method, path, body); if (r && r.id && (path === "/api/progress" || path.endsWith("/restore"))) progressOpen = r.id; redraw(); } catch (err) { alert(err.message); } };
  const fmt = (n, u) => (u === "$" ? money0(n) : `${Math.round(n * 100) / 100}${u ? " " + u : ""}`);
  if (!d.trackers.some((t) => t.id === progressOpen)) progressOpen = d.trackers[0] ? d.trackers[0].id : "";
  const whose = (t) => t.who ? (t.who === (me.member || {}).id ? "Yours" : ((lastMembers.find((m) => m.id === t.who) || {}).name || "Someone") + "'s") : "The family's";
  const bar = (t) => t.goal ? el("div", { class: "progress-bar", role: "progressbar", "aria-valuemin": "0", "aria-valuemax": "100", "aria-valuenow": String(t.percent) }, el("span", { style: `width:${t.percent}%` })) : null;
  const list = el("ul", { class: "list compact" }, ...d.trackers.map((t) => el("li", { class: "clickable" + (t.id === progressOpen ? " selected" : ""), onclick: () => { progressOpen = t.id; redraw(); } },
    el("div", { class: "grow" }, el("div", { class: "title" }, t.title), el("div", { class: "sub" }, [whose(t), fmt(t.current, t.unit) + (t.goal ? " of " + fmt(t.goal, t.unit) : "")].join(" · ")), bar(t)))));
  let add = null;
  if (d.canAdd) {
    const title = el("input", { placeholder: "e.g. Bike fund, Reading minutes", maxlength: "60", required: "" }), unit = el("input", { placeholder: "$, minutes, km", maxlength: "20", class: "points-in" }),
      goal = el("input", { type: "number", min: "0", step: "any", placeholder: "Goal", class: "points-in" }),
      count = el("select", { "aria-label": "How it counts" }, el("option", { value: "total" }, "Adds up"), el("option", { value: "latest" }, "Latest reading")),
      mine = el("select", { "aria-label": "Whose" }, el("option", { value: "" }, "The family's"), me.member ? el("option", { value: "mine" }, "Just mine") : null);
    add = el("details", { class: "panel" }, el("summary", {}, "+ Track something"), el("form", { class: "upkeep-add", onsubmit: (ev) => { ev.preventDefault(); act("POST", "/api/progress", { title: title.value.trim(), unit: unit.value.trim(), goal: Number(goal.value) || 0, count: count.value, mine: mine.value === "mine" }); } },
      el("div", { class: "row" }, title, unit, goal), el("div", { class: "row" }, count, mine, el("button", { type: "submit" }, "Start"))));
  }
  const t = d.trackers.find((x) => x.id === progressOpen);
  let detail = el("p", { class: "muted" }, d.trackers.length ? "" : "Nothing tracked yet.");
  if (t) {
    const today = new Date().toISOString().slice(0, 10);
    const v = el("input", { type: "number", step: "any", placeholder: t.count === "latest" ? "Reading" : "Amount", required: "", class: "points-in" }), day = el("input", { type: "date", value: today }), note = el("input", { placeholder: "Note (optional)", maxlength: "120" });
    const entries = t.entries.slice().reverse().map((x, ri) => { const i = t.entries.length - 1 - ri; return el("li", {}, el("div", { class: "grow" }, el("div", { class: "title" }, fmt(x.value, t.unit)), el("div", { class: "sub" }, [x.date, x.note].filter(Boolean).join(" · "))),
      t.canEdit ? el("button", { type: "button", class: "link", onclick: () => act("DELETE", `/api/progress/${t.id}/entries/${i}`) }, "Remove") : null); });
    detail = el("div", { class: "panel" }, el("h2", {}, t.title), el("p", { class: "muted small" }, [whose(t), t.count === "latest" ? "the latest reading counts" : "entries add up"].join(" · ")),
      el("p", { class: "progress-now" }, fmt(t.current, t.unit), t.goal ? el("span", { class: "muted" }, ` of ${fmt(t.goal, t.unit)} (${t.percent}%)`) : null), bar(t),
      t.canEdit ? el("form", { class: "row upkeep-add", onsubmit: (ev) => { ev.preventDefault(); act("POST", `/api/progress/${t.id}/entries`, { value: Number(v.value), date: day.value, note: note.value.trim() }); } }, v, day, note, el("button", { type: "submit" }, "Add")) : null,
      entries.length ? el("ul", { class: "list compact" }, ...entries) : el("p", { class: "muted small" }, "No entries yet."),
      t.canDelete ? el("button", { type: "button", class: "link danger", onclick: () => { progressOpen = ""; act("DELETE", `/api/progress/${t.id}`); } }, "Remove this tracker") : null);
  }
  // Removed trackers are put away with their entries, and can be brought back.
  const putAway = away.trackers.length ? el("details", { class: "panel" }, el("summary", {}, `Put away (${away.trackers.length})`),
    el("ul", { class: "list compact" }, ...away.trackers.map((x) => el("li", {}, el("div", { class: "grow" }, el("div", { class: "title" }, x.title),
      el("div", { class: "sub" }, [whose(x), `${x.entries.length} entr${x.entries.length === 1 ? "y" : "ies"}`].join(" · "))),
      el("button", { type: "button", class: "link", onclick: () => act("POST", `/api/progress/${x.id}/restore`) }, "Bring back"))))) : null;
  box.replaceChildren(el("div", { class: "two-pane" }, el("div", {}, el("div", { class: "panel" }, list), add, putAway), detail));
}
