// The web app (§8.6, D61): the login (a code from the bot, then a passkey), the devices, and the frame that routes
// to the screens (screens.js).
import { render } from "preact";
import { useEffect, useRef, useState } from "preact/hooks";
import { ApiError, CHANGED, DOCK, ICONS, SIDEBAR, TOAST, api, backTo, closeTo, go, html, icon, route, useMedia } from "./common.js";
import { Sidebar } from "./side.js";
import { getLang, setLang, t, when } from "./i18n.js";
import * as passkey from "./passkey.js";
import { Card, CheckQueue, Feed, Week, useLoad } from "./screens.js";
import { TabBar } from "./nav.js";
import { Notifications } from "./notifications.js";
import { AddSheet } from "./add.js";
import { NewsCard, NewsList } from "./news.js";
import { HandedIn, Hidden } from "./fixes.js";
import { Find, Person, Room, Rooms, Timetable } from "./find.js";
import { DocsList, GradesList, Inbox, ItemCard, RawList, SheetCard, SheetList, ShelfHome } from "./shelves.js";
import { Chat, Chats, ConnectorScreen, Courses, TwinDrafts, Gradebook, Gradebooks, HseApp, Journal, Llm, Machine, Wiki,
         NotificationPrefs, Processing, Tab } from "./machine.js";

const LANG_KEY = "infomaster.lang";  // the login screen's choice, before the server's setting is known

const passkeyError = (e) => (e.name === "NotAllowedError" || e.name === "AbortError") ? t("cancelled")
  : (e instanceof ApiError ? e.message : t("failed"));


// --- the login ---------------------------------------------------------------------------------------------

function Login({ onIn }) {
  const [sent, setSent] = useState(false);
  const [code, setCode] = useState("");
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState("");
  const [, redraw] = useState(0);

  const run = async (job) => {
    setBusy(true); setError("");
    try { await job(); } catch (e) { setError(passkeyError(e)); } finally { setBusy(false); }
  };
  const send = () => run(async () => { await api("POST", "/login/code", {}); setSent(true); setCode(""); });
  const check = (event) => {
    event.preventDefault();
    run(async () => { await api("POST", "/login/code/check", { code }); onIn(true); });
  };
  const withPasskey = () => run(async () => {
    const options = await api("POST", "/login/passkey/options", {});
    const credential = await passkey.get(options);
    await api("POST", "/login/passkey", { credential });
    onIn(false);
  });
  const choose = (value) => {
    setLang(value);
    try { localStorage.setItem(LANG_KEY, value); } catch { /* private mode: the choice lasts this visit */ }
    redraw((n) => n + 1);
  };

  return html`<main class="screen">
    <div class="brand">
      <img class="logo" src="/web/static/icons/icon.svg" alt="" />
      <h1>infomaster</h1>
      <p>${t("tagline")}</p>
    </div>
    <div class="grow"></div>
    <div class="stack">
      ${passkey.supported() && html`
        <button class="btn" disabled=${busy} onClick=${withPasskey}>${icon(ICONS.key, 22)}${t("passkeyLogin")}</button>
        <div class="mut small" style="text-align:center">${t("passkeyHint")}</div>
        <div class="or">${t("newDevice")}</div>`}
      <form class="box stack" onSubmit=${check}>
        <div class="note">${sent ? t("codeSent") : t("codeIntro")}</div>
        ${sent && html`
          <label class="lab" for="code">${t("codeLabel")}</label>
          <input id="code" class="code" inputmode="numeric" autocomplete="one-time-code" maxlength="6"
                 pattern="[0-9]{6}" value=${code} onInput=${(e) => setCode(e.target.value.replace(/\D/g, ""))}
                 autofocus />
          <button class="btn" type="submit" disabled=${busy || code.length !== 6}>${t("logIn")}</button>`}
        <button class="sec wide" type="button" disabled=${busy} onClick=${send}>
          ${sent ? t("sendAgain") : t("sendCode")}</button>
      </form>
      <div class="err" role="alert">${error}</div>
      <div class="langs">
        <button aria-pressed=${getLang() === "ru"} onClick=${() => choose("ru")}>Русский</button> ·
        <button aria-pressed=${getLang() === "en"} onClick=${() => choose("en")}>English</button>
      </div>
    </div>
  </main>`;
}

function OfferPasskey({ onDone }) {
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState("");
  const create = async () => {
    setBusy(true); setError("");
    try {
      const options = await api("POST", "/passkeys/options", {});
      await api("POST", "/passkeys", { credential: await passkey.create(options) });
      onDone();
    } catch (e) { setError(passkeyError(e)); } finally { setBusy(false); }
  };
  return html`<main class="screen">
    <div class="brand">
      <div class="logo" aria-hidden="true">${icon(ICONS.key, 34)}</div>
      <h1 style="font-size:26px">${t("offerTitle")}</h1>
      <p>${t("offerText")}</p>
    </div>
    <div class="grow"></div>
    <div class="stack">
      <div class="err" role="alert">${error}</div>
      <button class="btn" disabled=${busy} onClick=${create}>${icon(ICONS.key, 22)}${t("createPasskey")}</button>
      <button class="sec wide" disabled=${busy} onClick=${onDone}>${t("later")}</button>
    </div>
  </main>`;
}

// --- after the login ---------------------------------------------------------------------------------------

function Devices({ onOut }) {
  const [state, setState] = useState(null);
  const [error, setError] = useState("");
  const [busy, setBusy] = useState(false);
  const run = async (job) => {
    setBusy(true); setError("");
    try { const next = await job(); if (next) setState(next); } catch (e) {
      if (e.status === 401) onOut(); else setError(passkeyError(e));
    } finally { setBusy(false); }
  };
  useEffect(() => { run(() => api("GET", "/devices")); }, []);

  const end = (id) => run(async () => {
    const next = await api("DELETE", `/sessions/${id}`);
    if (id === state.current) { onOut(); return null; }
    return next;
  });
  const remove = (id) => run(() => api("DELETE", `/passkeys/${id}`));
  const add = () => run(async () => {
    const options = await api("POST", "/passkeys/options", {});
    return api("POST", "/passkeys", { credential: await passkey.create(options) });
  });
  const logout = () => run(async () => { await api("POST", "/logout", {}); onOut(); return null; });

  return html`<main class="screen">
    <header class="top">
      <a class="rb" href=${backTo("#/more")} aria-label=${t("back")}>${icon(ICONS.back)}</a>
      <div><h1>${t("login")}</h1></div>
    </header>
    <div class="err" role="alert">${error}</div>
    ${state && html`<div class="stack">
      <h2>${t("devices")}</h2>
      <div>${state.sessions.map((s) => html`<div class="row" key=${s.id}>
        <div><b>${s.device}</b>${s.id === state.current && html`<span class="tag">${t("thisDevice")}</span>`}
          <div class="mut small">${t("lastUsed")} ${when(s.used_at)}</div></div>
        ${s.id === state.current
          ? html`<button class="sec" disabled=${busy} onClick=${() => confirm(t("logOutAsk")) && logout()}>
              ${t("logOut")}</button>`
          : html`<button class="sec" disabled=${busy} onClick=${() => confirm(t("endSessionAsk")) && end(s.id)}>
              ${t("endSession")}</button>`}
      </div>`)}</div>
      <h2>${t("passkeys")}</h2>
      <div>${state.passkeys.length === 0 ? html`<div class="note">${t("noPasskeys")}</div>`
        : state.passkeys.map((p) => html`<div class="row" key=${p.id}>
          <div><b>${p.device}</b><div class="mut small">${t("added")} ${when(p.created_at)}${p.used_at
            ? html` · ${t("lastUsed")} ${when(p.used_at)}` : ""}</div></div>
          <button class="sec danger" disabled=${busy} onClick=${() => confirm(t(state.passkeys.length === 1 ? "removeLastKeyAsk" : "removeKeyAsk")) && remove(p.id)}>
            ${t("remove")}</button>
        </div>`)}</div>
      ${passkey.supported() && html`<button class="sec wide" disabled=${busy} onClick=${add}>
        ${icon(ICONS.key, 18)}${t("addPasskey")}</button>`}
      <button class="sec wide danger" disabled=${busy} onClick=${() => confirm(t("logOutAsk")) && logout()}>
        ${t("logOut")}</button>
    </div>`}
  </main>`;
}

// --- the note after a change, with its undo ------------------------------------------------------------------

function Toast() {
  const [note, setNote] = useState(null);  // {text, changeId}
  const [busy, setBusy] = useState(false);
  const [shift, setShift] = useState(null);  // a finger's drag: {x, y}
  const timer = useRef(null);
  const start = useRef(null);  // where the finger touched
  const hide = () => { clearTimeout(timer.current); setNote(null); setShift(null); };
  useEffect(() => {
    const show = (event) => {
      clearTimeout(timer.current);
      setNote(event.detail);
      setShift(null);
      timer.current = setTimeout(() => setNote(null), 10000);
    };
    window.addEventListener(TOAST, show);
    return () => { clearTimeout(timer.current); window.removeEventListener(TOAST, show); };
  }, []);
  if (!note) return null;
  const undo = async () => {
    setBusy(true);
    try {
      await api("POST", `/changes/${note.changeId}/undo`, {});
      window.dispatchEvent(new Event(CHANGED));
      setNote({ text: t("undone"), changeId: null });
    } catch (e) {
      setNote({ text: e.message, changeId: null });
    } finally { setBusy(false); }
  };
  // Swiped up or aside, the note goes; a short drag springs back.
  const down = (e) => { start.current = { x: e.touches[0].clientX, y: e.touches[0].clientY }; };
  const move = (e) => {
    if (!start.current) return;
    const x = e.touches[0].clientX - start.current.x, y = e.touches[0].clientY - start.current.y;
    setShift({ x: Math.abs(x) > Math.abs(y) ? x : 0, y: Math.abs(y) >= Math.abs(x) ? Math.min(y, 0) : 0 });
  };
  const up = () => {
    start.current = null;
    if (shift && (shift.y < -30 || Math.abs(shift.x) > 80)) hide();
    else setShift(null);
  };
  const style = shift ? { transform: `translate(${shift.x}px, ${shift.y}px)`, transition: "none",
    opacity: Math.max(0.3, 1 - (Math.abs(shift.x) + Math.abs(shift.y)) / 200) } : null;
  return html`<div class="toast" role="status"><div style=${style}
      onTouchStart=${down} onTouchMove=${move} onTouchEnd=${up} onTouchCancel=${up}>
    <span>${note.text}</span>
    ${note.changeId !== null && html`<button disabled=${busy} onClick=${undo}>${t("undo")}</button>`}
    <button class="x" aria-label=${t("close")} onClick=${hide}>${icon(ICONS.cross, 18)}</button>
  </div></div>`;
}

// --- «Machine» (16.6) ---------------------------------------------------------------------------------------

function machineScreen(at, out, load) {
  const p = at.params;
  switch (at.path) {
    case "/more": case "/machine": return html`<${Machine} onOut=${out} onLang=${load} />`;  // D124: «Machine» is in «More»
    case "/machine/login": return html`<${Devices} onOut=${out} />`;
    case "/machine/push": return html`<${Notifications} onOut=${out} onChange=${load}>
      <${NotificationPrefs} onOut=${out} /><//>`;
    case "/machine/journal": return html`<${Journal} onOut=${out} />`;
    case "/machine/chats": return html`<${Chats} onOut=${out} />`;
    case "/machine/chat": return html`<${Chat} key=${p.get("id")} id=${p.get("id")} onOut=${out} />`;
    case "/machine/hseapp": return html`<${HseApp} onOut=${out} />`;
    case "/machine/processing": return html`<${Processing} key=${p.get("at")} at=${p.get("at")} onOut=${out} />`;
    case "/machine/wiki": return html`<${Wiki} onOut=${out} />`;
    case "/machine/courses": return html`<${Courses} onOut=${out} />`;
    case "/machine/llm": return html`<${Llm} onOut=${out} />`;
    case "/machine/grades": return html`<${Gradebooks} onOut=${out} />`;
    case "/machine/gradebook": return html`<${Gradebook} key=${p.get("id")} id=${p.get("id")} back=${p.get("back")}
      onOut=${out} />`;
    case "/machine/tab": return html`<${Tab} key=${p.get("id") + "|" + p.get("tab")} id=${p.get("id")}
      name=${p.get("tab")} onOut=${out} />`;
    case "/machine/connector": return html`<${ConnectorScreen} onOut=${out} />`;
    case "/machine/twin": return html`<${TwinDrafts} onOut=${out} />`;
    case "/machine/hidden": return html`<${Hidden} onOut=${out} />`;
    default: return null;
  }
}

// --- the directory (D93, D94) -------------------------------------------------------------------------

function findScreen(at, out) {
  const p = at.params;
  switch (at.path) {
    case "/handed-in": return html`<${HandedIn} onOut=${out} />`;
    case "/find": return html`<${Find} q=${p.get("q")} kind=${p.get("kind")} show=${p.get("show")} onOut=${out} />`;
    case "/find/person": return html`<${Person} key=${p.get("email")} email=${p.get("email")} onOut=${out} />`;
    case "/find/tt": return html`<${Timetable} key=${p.toString()} kind=${p.get("kind")} id=${p.get("id")}
      title=${p.get("title")} start=${p.get("start")} days=${p.get("days")} onOut=${out} />`;
    case "/find/room": return html`<${Room} key=${p.get("id")} id=${p.get("id")} title=${p.get("title")} date=${p.get("date")}
      onOut=${out} />`;
    case "/rooms": return html`<${Rooms} onOut=${out} />`;
    default: return null;
  }
}

// --- the frame ---------------------------------------------------------------------------------------------

let base = { path: "/", params: new URLSearchParams() };  // the screen under a card

// The frame of a logged-in screen: the four sections (D124) as the bar at the bottom of a phone, and as the sidebar on
// the left of an iPad on its side or a laptop (D112). The feed tells both the courses and the state of «Machine».
function Shell({ at, onOut, children }) {
  const side = useMedia(SIDEBAR);
  const { data, error } = useLoad("/feed", onOut);
  return html`<div class=${"shell" + (side ? " menu" : "")}>
    ${side && html`<${Sidebar} at=${at} data=${data} error=${error} />`}
    <div class="shell-main">${children}</div>
    ${!side && html`<${TabBar} at=${at} data=${data} error=${error} />`}
  </div>`;
}

function App() {
  const [me, setMe] = useState(undefined);   // undefined: asking; null: logged out
  const [offer, setOffer] = useState(false); // a passkey to offer after a login by code
  const [at, setAt] = useState(route());

  const load = async () => {
    try {
      const answer = await api("GET", "/me");
      setLang(answer.lang);
      setMe(answer);
    } catch {
      setMe(null);
    }
  };
  useEffect(() => {
    load();
    const changed = () => setAt(route());
    window.addEventListener("hashchange", changed);
    return () => window.removeEventListener("hashchange", changed);
  }, []);

  if (me === undefined) return null;
  if (me === null) {
    return html`<${Login} onIn=${(byCode) => { setOffer(byCode && passkey.supported()); load(); }} />`;
  }
  if (offer) return html`<${OfferPasskey} onDone=${() => { setOffer(false); load(); }} />`;
  const out = () => { setMe(null); location.hash = ""; };
  const machine = machineScreen(at, out, load);
  if (machine) return html`<${Shell} at=${at} onOut=${out}>${machine}<//><${Toast} />`;
  const found = findScreen(at, out);
  if (found) return html`<${Shell} at=${at} onOut=${out}>${found}<//><${Toast} />`;

  const card = at.path === "/d" || at.path === "/c";
  const newsCard = at.path === "/n";
  const shelfCard = at.path === "/s" || at.path === "/i";
  const check = at.path === "/check";
  const adding = at.path === "/add";
  if (!card && !newsCard && !shelfCard && !check && !adding) base = at;
  const close = () => {
    const query = base.params.toString();
    closeTo("#" + base.path + (query ? "?" + query : ""));
  };
  const shelf = base.path === "/courses" || base.path === "/shelf" ? html`<${ShelfHome} onOut=${out} />`
    : base.path === "/sheets" ? html`<${SheetList} course=${base.params.get("course")} onOut=${out} />`
    : base.path === "/raw" ? html`<${RawList} course=${base.params.get("course")} onOut=${out} />`
    : base.path === "/docs" ? html`<${DocsList} course=${base.params.get("course")} onOut=${out} />`
    : base.path === "/grades" ? html`<${GradesList} course=${base.params.get("course")} onOut=${out} />`
    : base.path === "/inbox" ? html`<${Inbox} onOut=${out} />` : null;
  const screen = shelf ? shelf : base.path === "/news" ? html`<${NewsList} onOut=${out} />` : base.path === "/week"
    ? html`<${Week} start=${base.params.get("start")} course=${base.params.get("course")} onOut=${out} />`
    : html`<${Feed} course=${base.path === "/course" ? base.params.get("key") : null} push=${me.push} onOut=${out} />`;
  return html`<${Shell} at=${base} onOut=${out}>${screen}${card && html`<${Card} key=${at.params.get("uid")} kind=${at.path.slice(1)}
    uid=${at.params.get("uid")} onClose=${close} onOut=${out} />`}
    ${newsCard && html`<${NewsCard} key=${at.params.get("id")} id=${at.params.get("id")} onClose=${close}
      onOut=${out} />`}
    ${at.path === "/s" && html`<${SheetCard} key=${at.params.get("id")} id=${at.params.get("id")} onClose=${close}
      onOut=${out} />`}
    ${at.path === "/i" && html`<${ItemCard} key=${at.params.get("id")} id=${at.params.get("id")} onClose=${close}
      onOut=${out} />`}
    ${check && html`<${CheckQueue} start=${at.params.get("id")} course=${at.params.get("course")} onClose=${close}
      onOut=${out} />`}
    ${adding && html`<${AddSheet} shared=${at.params.get("shared")} course=${at.params.get("course")} onClose=${close} onOut=${out} />`}
    <//><${Toast} />`;
}

// A card over the screen (.sheet after its .scrim) closes when pulled down from its top, as its scrim's tap does.
// Pulled up, or when it is scrolled, it scrolls as usual; the screen behind never scrolls (app.css).
function pullToClose() {
  let pull = null;
  const docked = window.matchMedia(DOCK);
  document.addEventListener("touchstart", (e) => {
    const sheet = docked.matches ? null : e.target.closest(".sheet");  // a card docked on the right stays
    pull = sheet && sheet.scrollTop <= 0 && !e.target.closest("input, textarea, select")
      ? { sheet, y: e.touches[0].clientY, at: Date.now(), dy: 0 } : null;
  }, { passive: true });
  document.addEventListener("touchmove", (e) => {
    if (!pull) return;
    const dy = e.touches[0].clientY - pull.y;
    if (dy <= 0 && pull.dy === 0) { pull = null; return; }  // up: the sheet's own scroll
    pull.dy = Math.max(0, dy);
    pull.sheet.style.transition = "none";
    pull.sheet.style.transform = `translateY(${pull.dy}px)`;
    if (e.cancelable) e.preventDefault();
  }, { passive: false });
  const end = () => {
    if (!pull) return;
    const { sheet, dy, at } = pull;
    pull = null;
    const scrim = sheet.previousElementSibling;
    const away = dy > 110 || (dy > 40 && dy / (Date.now() - at) > 0.6);
    sheet.style.transition = "transform 0.2s ease";
    if (away && scrim && scrim.classList.contains("scrim")) {
      sheet.style.transform = "translateY(100%)";
      setTimeout(() => scrim.click(), 180);
    } else {
      sheet.style.transform = "";
    }
  };
  document.addEventListener("touchend", end);
  document.addEventListener("touchcancel", end);
}
pullToClose();

// Esc on a laptop or an iPad's keyboard closes the card on top, as a tap on its scrim does (D111).
document.addEventListener("keydown", (e) => {
  if (e.key !== "Escape" || e.defaultPrevented) return;
  const scrims = document.querySelectorAll(".scrim");
  if (scrims.length) scrims[scrims.length - 1].click();
});

let saved = null;
try { saved = localStorage.getItem(LANG_KEY); } catch { /* no storage: the browser's language decides */ }
setLang(saved || (navigator.language.startsWith("ru") ? "ru" : "en"));
render(html`<${App} />`, document.getElementById("app"));

if ("serviceWorker" in navigator) {
  navigator.serviceWorker.register("/web/sw.js", { scope: "/web/" }).catch(() => {});
  // A tap on a notification while the app is open: the service worker names the screen.
  navigator.serviceWorker.addEventListener("message", (event) => {
    if (event.data && typeof event.data.open === "string") location.hash = event.data.open || "#/";
  });
}
