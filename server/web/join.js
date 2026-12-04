// The invite page: join in the browser (a username and password), no app needed.
const form = document.getElementById("web-join");
if (form) form.addEventListener("submit", async (ev) => {
  ev.preventDefault();
  const err = form.querySelector(".error"), btn = form.querySelector("button");
  const v = (n) => form.elements[n].value.trim();
  err.hidden = true; btn.disabled = true;
  try {
    const r = await fetch("/api/join", { method: "POST", headers: { "Content-Type": "application/json" },
      body: JSON.stringify({ code: form.dataset.code, name: v("name"), username: v("username"), password: form.elements.password.value, web: true }) });
    const out = await r.json().catch(() => ({}));
    if (!r.ok) throw new Error(out.error || "Couldn't join. Try again.");
    form.hidden = true;
    document.getElementById("web-joined").hidden = false;
    document.getElementById("web-joined-text").textContent = out.console
      ? `Welcome, ${out.name}. Your username is ${out.username}. On your phone, sign in to the FamLogic app with it.`
      : `Welcome, ${out.name}. Your username is ${out.username}. Install the FamLogic app and sign in with it.`;
    document.getElementById("web-joined-go").hidden = !out.console;
  } catch (e) { err.textContent = e.message; err.hidden = false; btn.disabled = false; }
});
