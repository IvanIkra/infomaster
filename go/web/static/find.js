// HSE App X's directory (D93, D94): the search of people, groups and rooms, a person's card, the timetable of a
// person, a group or a room, and the rooms free in a window. Read from HSE App X when opened, never kept.
import { useEffect, useRef, useState } from "preact/hooks";
import { ApiError, ICONS, api, backTo, go, html, icon, mark } from "./common.js";
import { day, kind, t } from "./i18n.js";

const RECENT_KEY = "infomaster.find.recent";   // the last searches, on this device
const BUILDING_KEY = "infomaster.rooms.building";  // the last building chosen for the free rooms
const ROOM_ICON = '<path d="M5 21V4h10v17M15 6h4v15M3 21h18M12 12v1"/>';

const hm = (iso) => iso.slice(11, 16);
const capital = (text) => text.charAt(0).toUpperCase() + text.slice(1);
const stored = (key, fallback) => {
  try { return JSON.parse(localStorage.getItem(key)) ?? fallback; } catch { return fallback; }
};
const store = (key, value) => { try { localStorage.setItem(key, JSON.stringify(value)); } catch { /* private mode */ } };

// Moscow local "YYYY-MM-DDTHH:MM" shifted by minutes: read and written as the device's local time, so the zone
// never enters.
function shift(iso, minutes) {
  const at = new Date(iso + ":00");
  at.setMinutes(at.getMinutes() + minutes);
  const two = (n) => String(n).padStart(2, "0");
  return `${at.getFullYear()}-${two(at.getMonth() + 1)}-${two(at.getDate())}T${two(at.getHours())}:${two(at.getMinutes())}`;
}
const addDays = (date, n) => shift(date + "T12:00", n * 1440).slice(0, 10);

// A request to HSE App X: its data, or the reason it failed; a missing login says where to log in.
function useAsk(path, onOut) {
  const [state, setState] = useState({ data: null, error: null, busy: false });
  useEffect(() => {
    if (!path) { setState({ data: null, error: null, busy: false }); return undefined; }
    let alive = true;
    setState((s) => ({ ...s, busy: true }));
    api("GET", path).then((data) => { if (alive) setState({ data, error: null, busy: false }); }, (e) => {
      if (e instanceof ApiError && e.status === 401) onOut();
      else if (alive) setState((s) => ({ data: s.data, error: e, busy: false }));
    });
    return () => { alive = false; };
  }, [path]);
  return state;
}

function Failure({ error }) {
  if (!error) return null;
  if (error.status === 409) {
    return html`<div class="hint">${error.message}. <a class="acc" href="#/machine/hseapp">${t("hseLogin")}</a></div>`;
  }
  return html`<div class="err" role="alert">${error.message}</div>`;
}

function Head({ kicker, title, children }) {
  return html`<header class="top">
    <a class="rb" href=${backTo("#/")} aria-label=${t("back")}>${icon(ICONS.back)}</a>
    <div><div class="kicker">${kicker}</div><h1>${title}</h1></div>
    ${children}
  </header>`;
}

const ROLES = { student: "roleStudent", staff: "roleStaff" };
const role = (r) => (ROLES[r] ? t(ROLES[r]) : r);

// --- the search ------------------------------------------------------------------------------------------------

export function Find({ q, onOut }) {
  const [typed, setTyped] = useState(q || "");
  const [query, setQuery] = useState((q || "").trim());
  const [recent, setRecent] = useState(() => stored(RECENT_KEY, []));
  const timer = useRef(null);
  const enough = query.length >= 2;
  const { data, error, busy } = useAsk(enough ? "/find?q=" + encodeURIComponent(query) : null, onOut);

  const type = (value) => {
    setTyped(value);
    clearTimeout(timer.current);
    timer.current = setTimeout(() => {
      const next = value.trim();
      setQuery(next);
      history.replaceState(null, "", "#/find" + (next ? "?q=" + encodeURIComponent(next) : ""));
    }, 350);
  };
  useEffect(() => () => clearTimeout(timer.current), []);
  const open = (path, params) => {
    const list = [query, ...recent.filter((r) => r !== query)].slice(0, 8);
    store(RECENT_KEY, list); setRecent(list);
    go(path, params);
  };
  const forget = () => { store(RECENT_KEY, []); setRecent([]); };
  const shown = data && data.query === query ? data : null;
  const none = shown && !shown.people.length && !shown.groups.length && !shown.rooms.length;

  return html`<main class="screen">
    <${Head} kicker="HSE App X" title=${t("findTitle")} />
    <input class="field" type="search" enterkeyhint="search" autofocus value=${typed} maxlength="100"
      placeholder=${t("findHint")} aria-label=${t("findHint")} onInput=${(e) => type(e.target.value)} />
    <${Failure} error=${error} />
    ${!enough && html`<a class="sec wide" href="#/rooms">${icon(ROOM_ICON, 18)}${t("freeRooms")}</a>`}
    ${!enough && recent.length > 0 && html`<div class="stack" style="gap:6px">
      <div style="display:flex;justify-content:space-between;align-items:center"><span class="lab">${t("recentSearches")}</span>
        <button class="linkish mut small" onClick=${forget}>${t("clear")}</button></div>
      <div class="lenses" style="flex-wrap:wrap">${recent.map((r) => html`<button key=${r} class="lens"
        onClick=${() => { setTyped(r); setQuery(r); }}>${r}</button>`)}</div>
    </div>`}
    ${!enough && !recent.length && html`<div class="mut small">${t("findAbout")}</div>`}
    ${busy && !shown && html`<div class="mut small">${t("searching")}</div>`}
    ${none && html`<div class="empty">${t("nothingFound")}</div>`}
    ${shown && shown.people.length > 0 && html`<h2>${t("people")}</h2><div class="box list">
      ${shown.people.map((p) => html`<button key=${p.id} class="row pick"
        onClick=${() => open("/find/person", { email: p.id })}>
        <span style="min-width:0"><b>${p.title}</b><div class="mut small">${p.subtitle}</div></span>
        ${p.role && html`<span class="chip">${role(p.role)}</span>`}</button>`)}
    </div>`}
    ${shown && shown.groups.length > 0 && html`<h2>${t("groups")}</h2><div class="box list">
      ${shown.groups.map((g) => html`<button key=${g.id} class="row pick"
        onClick=${() => open("/find/tt", { kind: "group", id: g.id, title: g.title })}>
        <span style="min-width:0"><b>${g.title}</b><div class="mut small">${[g.subtitle,
          g.course && t("yearN", { n: g.course })].filter(Boolean).join(" · ")}</div></span>
        ${icon(ICONS.next, 18)}</button>`)}
    </div>`}
    ${shown && shown.rooms.length > 0 && html`<h2>${t("roomsWord")}</h2><div class="box list">
      ${shown.rooms.map((r) => html`<button key=${r.id} class="row pick"
        onClick=${() => open("/find/tt", { kind: "room", id: r.id, title: r.title })}>
        <span style="min-width:0"><b>${r.title}</b><div class="mut small">${[r.type, r.subtitle].filter(Boolean)
          .join(" · ")}</div></span>${icon(ICONS.next, 18)}</button>`)}
    </div>`}
  </main>`;
}

// --- a person ----------------------------------------------------------------------------------------------------

export function Person({ email, onOut }) {
  const { data, error } = useAsk("/find/person?email=" + encodeURIComponent(email || ""), onOut);
  const [copied, setCopied] = useState(false);
  const copy = async () => {
    try { await navigator.clipboard.writeText(data.email); setCopied(true); setTimeout(() => setCopied(false), 1500); }
    catch { /* no clipboard: the address is on screen */ }
  };
  return html`<main class="screen">
    <${Head} kicker=${data ? role(data.role) : "HSE App X"} title=${data ? data.name : "…"} />
    <${Failure} error=${error} />
    ${data && html`
      ${data.subtitle && html`<div class="note">${data.subtitle}</div>`}
      <div class="box stack" style="gap:8px">
        <span class="lab">${t("emailWord")}</span>
        <b style="overflow-wrap:anywhere">${data.email}</b>
        <div class="acts">
          <button class="sec" onClick=${copy}>${copied ? t("copied") : t("copy")}</button>
          <a class="sec" href=${"mailto:" + data.email}>${t("writeMail")}</a>
        </div>
      </div>
      ${data.timetable ? html`<button class="btn" onClick=${() => go("/find/tt", { kind: "person", id: data.email,
          title: data.name })}>${mark("Class", 20)}${t("timetableWord")}</button>`
        : html`<div class="mut small">${t("noTimetable")}</div>`}`}
  </main>`;
}

// --- a timetable -------------------------------------------------------------------------------------------------

const KICKERS = { person: "ttPerson", group: "ttGroup", room: "ttRoom" };

// A room's state now from today's classes: busy until the end of the one going on, else free until the next.
function roomNow(today, now) {
  if (!today) return null;
  const going = today.lessons.find((l) => l.start <= now && now < l.end);
  if (going) return { free: false, text: t("busyUntil", { at: hm(going.end) }) };
  const next = today.lessons.find((l) => l.start > now);
  return { free: true, text: next ? t("freeUntil", { at: hm(next.start) }) : t("freeAllDay") };
}

// A building other than Pokrovka is named (D87); the room's own timetable leaves the room out.
const far = (building) => (building && !/Покровский б-р/.test(building) ? building : "");

function LessonRow({ lesson, kindOf }) {
  const parts = [kindOf === "room" ? "" : lesson.room, kindOf === "room" ? "" : far(lesson.building),
                 kindOf === "group" ? "" : lesson.groups].filter(Boolean);
  const who = kindOf === "person" ? [] : lesson.lecturers;
  return html`<div class="it">
    <span class="t">${hm(lesson.start)}<br /><span class="mut">${hm(lesson.end)}</span></span>${mark(lesson.type)}
    <span class="ttl">${lesson.title} · ${kind(lesson.type)}<small>${parts.join(" · ")}${who.length > 0
      && html`${parts.length ? " · " : ""}${who.map((l, i) => html`${i > 0 ? ", " : ""}${l.email
        ? html`<a class="acc" href=${"#/find/person?email=" + encodeURIComponent(l.email)}>${l.name}</a>`
        : l.name}`)}`}</small></span>
  </div>`;
}

export function Timetable({ kind: kindOf, id, title, start, days, onOut }) {
  const n = Number(days) || 7;
  const query = new URLSearchParams(Object.entries({ kind: kindOf, id, start, days: n === 7 ? "" : String(n) })
    .filter(([, v]) => v)).toString();
  const { data, error, busy } = useAsk("/find/timetable?" + query, onOut);
  const move = (k) => go("/find/tt", { kind: kindOf, id, title, start: addDays(data.start, k * n),
    days: n === 7 ? "" : String(n) });
  const last = data && data.days[data.days.length - 1].date;
  const range = data && (n === 1 ? capital(day(data.start, { weekday: "long", day: "numeric", month: "long" }))
    : `${day(data.start, { day: "numeric" })} – ${day(last, { day: "numeric", month: "long" })}`);
  const today = data && data.days.find((d) => d.date === data.today);
  const state = kindOf === "room" && today ? roomNow(today, data.now) : null;
  const filled = data ? data.days.filter((d) => d.lessons.length) : [];
  return html`<main class="screen">
    <${Head} kicker=${t(KICKERS[kindOf] || "timetableWord")} title=${title || id}>
      ${data && html`<button class="rb" aria-label=${t(n === 7 ? "prevWeek" : "prevDay")} onClick=${() => move(-1)}>${icon(ICONS.back)}</button>
        <button class="rb" aria-label=${t(n === 7 ? "nextWeek" : "nextDay")} onClick=${() => move(1)}>${icon(ICONS.next)}</button>`}
    <//>
    <${Failure} error=${error} />
    ${data && html`<div class="mut small">${range}${busy ? " · …" : ""}</div>`}
    ${state && html`<div class=${"note" + (state.free ? "" : " mut")}><b>${state.text}</b></div>`}
    ${data && (filled.length === 0 ? html`<div class="empty">${t("noClassesHere")}</div>`
      : html`<div class="feed">${filled.map((d) => html`<section key=${d.date}>
        <div class="dh">${capital(day(d.date, { weekday: "long" }))}<span>${day(d.date, { day: "numeric", month: "long" })}</span></div>
        ${d.lessons.map((l, i) => html`<${LessonRow} key=${i} lesson=${l} kindOf=${kindOf} />`)}
      </section>`)}</div>`)}
  </main>`;
}

// --- free rooms --------------------------------------------------------------------------------------------------

const SEATS = [0, 10, 20, 30, 50, 100];
const FACILITY_WORDS = { FACILITY_PROJECTOR: "projector", FACILITY_COMPUTER_SEAT: "computers",
  FACILITY_WHITEBOARD: "whiteboard", FACILITY_SOCKET: "sockets" };

// The windows to pick from: until the owner's next class, the next hour, and the day's pairs not over yet.
function windows(state, date) {
  const list = [];
  const now = state.now;
  const today = date === state.today;
  const c = state.class;
  if (today && c && c.start > now && c.start >= shift(now, 15)) {
    list.push({ key: "mine", label: t("untilMyClass", { at: hm(c.start) }), from: now, to: c.start });
  }
  if (today) list.push({ key: "hour", label: t("nextHour"), from: now, to: shift(now, 60) });
  for (const s of state.slots) {
    const from = `${date}T${s.start}`, to = `${date}T${s.end}`;
    if (today && to <= now) continue;
    list.push({ key: s.start, label: `${s.start}–${s.end}`, from: today && from < now ? now : from, to });
  }
  return list;
}

export function Rooms({ onOut }) {
  const { data: state, error: stateError } = useAsk("/rooms", onOut);
  const [building, setBuilding] = useState(null);
  const [date, setDate] = useState(null);
  const [win, setWin] = useState(null);   // {key, from, to}; key "own" is the owner's own time, in own
  const [own, setOwn] = useState(null);   // {from, to}: HH:MM of the chosen day
  const [seats, setSeats] = useState(0);
  const [wants, setWants] = useState([]);

  useEffect(() => {
    if (!state || building !== null) return;
    // The building of the class going on or next today; with none left today, the one chosen last time
    setBuilding(state.class ? state.building : stored(BUILDING_KEY, state.building));
    setDate(state.today);
    setWin(windows(state, state.today)[0] || null);
  }, [state]);

  const choices = state && date ? windows(state, date) : [];
  const mine = win && win.key === "own" && own;
  const ownWrong = mine && !(own.from && own.to && own.to > own.from);
  const chosen = mine ? (ownWrong ? null : { key: "own", from: `${date}T${own.from}`, to: `${date}T${own.to}` })
    : win && choices.find((w) => w.key === win.key) ? win : choices[0] || null;
  const query = state && building && chosen ? new URLSearchParams({ building, from: chosen.from, to: chosen.to,
    ...(seats ? { seats: String(seats) } : {}), ...(wants.length ? { facilities: wants.join(",") } : {}) }).toString() : null;
  const { data, error, busy } = useAsk(query ? "/rooms/free?" + query : null, onOut);

  const pickBuilding = (id) => { setBuilding(id); store(BUILDING_KEY, id); };
  const pickDate = (value) => {
    if (!value) return;
    setDate(value);
    if (!mine) setWin(windows(state, value)[0] || null);
  };
  // Own time starts from the window chosen before, else from the next hour
  const pickOwn = () => {
    if (!own) {
      const from = chosen ? hm(chosen.from) : hm(state.now);
      setOwn({ from, to: chosen ? hm(chosen.to) : hm(shift(state.now, 60)) });
    }
    setWin({ key: "own" });
  };
  const toggle = (f) => setWants(wants.includes(f) ? wants.filter((x) => x !== f) : [...wants, f]);
  const clusters = state ? [...new Set(state.buildings.map((b) => b.cluster))] : [];
  const shown = data && query && data.building === building ? data : null;

  return html`<main class="screen">
    <${Head} kicker="HSE App X" title=${t("freeRooms")} />
    <${Failure} error=${stateError || error} />
    ${state && building && html`<div class="stack" style="gap:10px">
      ${state.class && html`<div class="mut small">${t("yourClass", { at: hm(state.class.start), title: state.class.title })}</div>`}
      <select class="field" value=${building} aria-label=${t("buildingWord")} onChange=${(e) => pickBuilding(e.target.value)}>
        ${clusters.map((cl) => html`<optgroup key=${cl} label=${cl || t("otherBuildings")}>
          ${state.buildings.filter((b) => b.cluster === cl).map((b) => html`<option key=${b.id} value=${b.id}>${b.name}</option>`)}
        </optgroup>`)}
      </select>
      <div class="acts">
        <input class="field" style="flex:1 1 140px;width:auto" type="date" value=${date} min=${state.today}
          aria-label=${t("dayWord")} onInput=${(e) => pickDate(e.target.value)} />
        <select class="field" style="flex:1 1 120px;width:auto" value=${String(seats)} aria-label=${t("seatsWord")}
          onChange=${(e) => setSeats(Number(e.target.value))}>
          ${SEATS.map((s) => html`<option key=${s} value=${String(s)}>${s ? t("seatsAtLeast", { n: s }) : t("anySeats")}</option>`)}
        </select>
      </div>
      <div class="lenses" style="flex-wrap:wrap">${choices.map((w) => html`<button key=${w.key} class="lens"
        aria-pressed=${!mine && chosen && chosen.key === w.key} onClick=${() => setWin(w)}>${w.label}</button>`)}
        <button class="lens" aria-pressed=${!!mine} onClick=${pickOwn}>${t("ownTime")}</button></div>
      ${mine && html`<div class="acts">
        <input class="field" style="flex:1 1 100px;width:auto" type="time" value=${own.from} aria-label=${t("timeFrom")}
          onInput=${(e) => setOwn({ ...own, from: e.target.value })} />
        <input class="field" style="flex:1 1 100px;width:auto" type="time" value=${own.to} aria-label=${t("timeTo")}
          onInput=${(e) => setOwn({ ...own, to: e.target.value })} />
      </div>`}
      ${ownWrong && html`<div class="err small">${t("endAfterStart")}</div>`}
      ${!mine && choices.length === 0 && html`<div class="mut small">${t("dayIsOver")}</div>`}
      <div class="lenses" style="flex-wrap:wrap">${state.facilities.map((f) => html`<button key=${f} class="lens"
        aria-pressed=${wants.includes(f)} onClick=${() => toggle(f)}>${t(FACILITY_WORDS[f] || f)}</button>`)}</div>
    </div>`}
    ${chosen && html`<div class="dh">${t("freeN", { n: shown ? shown.rooms.length : "…" })}
      <span>${hm(chosen.from)}–${hm(chosen.to)}${busy ? " · …" : ""}</span></div>`}
    ${shown && (shown.rooms.length === 0 ? html`<div class="empty">${t("noFreeRooms")}</div>`
      : html`<div class="box list">${shown.rooms.map((r) => html`<div key=${r.id} class="row sheetrow">
        <button class="row plain" onClick=${() => go("/find/tt", { kind: "room", id: r.id, title: r.name, start: date,
          days: "1" })}>
          <div><b>${r.name}</b><div class="mut small">${[r.type, r.seats && t("seatsN", { n: r.seats }),
            r.floor && t("floorN", { n: r.floor })].filter(Boolean).join(" · ")}</div></div></button>
        ${r.map && html`<a class="sec sm" href=${r.map} target="_blank" rel="noopener noreferrer">${t("onMap")}</a>`}
      </div>`)}</div>`)}
  </main>`;
}
