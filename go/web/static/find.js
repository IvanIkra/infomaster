// The directory (D93, D94): the search of people, groups and rooms, a person's card, the timetable of a person, a
// group or a room, and the rooms free in a window. Read from HSE App X when opened, never kept.
import { useEffect, useRef, useState } from "preact/hooks";
import { ApiError, ICONS, api, backTo, go, html, icon, mark } from "./common.js";
import { day, kind, t } from "./i18n.js";

const BUILDING_KEY = "infomaster.rooms.building";  // the last building chosen for the free rooms
const ROOM_ICON = '<path d="M5 21V4h10v17M15 6h4v15M3 21h18M12 12v1"/>';
const MAP_ICON = '<path d="M9 4 3 6v14l6-2 6 2 6-2V4l-6 2-6-2ZM9 4v14M15 6v14"/>';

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

// The header of a screen of «Search»; `back` null: the search itself, a section of its own (D124).
function Head({ kicker, title, back = "#/find", children }) {
  return html`<header class="top">
    ${back && html`<a class="rb" href=${backTo(back)} aria-label=${t("back")}>${icon(ICONS.back)}</a>`}
    <div><div class="kicker">${kicker}</div><h1>${title}</h1></div>
    ${children}
  </header>`;
}

const ROLES = { student: "roleStudent", staff: "roleStaff" };
const role = (r) => (ROLES[r] ? t(ROLES[r]) : r);

// --- the search ------------------------------------------------------------------------------------------------

// The search as in HSE App X (D100): kinds, favourites, recently opened, the owner's teachers; photos come through
// the server.
const OPENED_KEY = "infomaster.find.opened";  // the cards and timetables opened last, on this device
const GROUP_ICON = '<circle cx="9" cy="8" r="3.2"/><path d="M3 20c0-3.3 2.7-6 6-6s6 2.7 6 6"/><circle cx="17" cy="9" r="2.4"/><path d="M16 14.2c2.9.3 5 2.7 5 5.8"/>';
const KINDS = [["", "allWord"], ["student", "studentsWord"], ["staff", "staffWord"], ["group", "groups"],
               ["room", "roomsWord"]];
const HINTS = { "": "findHint", student: "findStudents", staff: "findStaff", group: "findGroups", room: "findRooms" };

const photoSrc = (link) => "/web/api/find/photo?u=" + encodeURIComponent(link);
const initials = (name) => name.split(/\s+/).filter(Boolean).slice(0, 2).map((w) => w[0]).join("").toUpperCase();

// A person's photo, else their initials; a group's or a room's icon.
export function Avatar({ item, size = 40 }) {
  const [broken, setBroken] = useState(false);
  const style = `width:${size}px;height:${size}px;font-size:${Math.round(size * 0.36)}px`;
  if (item.kind === "person" && item.photo && !broken) {
    return html`<img class="ava" style=${style} src=${photoSrc(item.photo)} alt="" loading="lazy"
      onError=${() => setBroken(true)} />`;
  }
  if (item.kind === "person") return html`<span class="ava" style=${style} aria-hidden="true">${initials(item.title)}</span>`;
  return html`<span class="ava ic-ava" style=${style} aria-hidden="true">${icon(item.kind === "room" ? ROOM_ICON : GROUP_ICON,
    Math.round(size * 0.5))}</span>`;
}

// An item of the search's lists: {kind, id, title, subtitle, photo}.
const asItem = {
  person: (p) => ({ kind: "person", id: p.id, title: p.title, subtitle: p.subtitle, photo: p.photo || "" }),
  group: (g) => ({ kind: "group", id: g.id, title: g.title, subtitle: [g.subtitle, g.course && t("yearN", { n: g.course })]
    .filter(Boolean).join(" · "), photo: "" }),
  room: (r) => ({ kind: "room", id: r.id, title: r.title, subtitle: [r.type, r.subtitle].filter(Boolean).join(" · "), photo: "" }),
};

function remember(item) {
  const list = [item, ...stored(OPENED_KEY, []).filter((x) => !(x.kind === item.kind && x.id === item.id))].slice(0, 15);
  store(OPENED_KEY, list);
}

export function openItem(item) {
  remember(item);
  if (item.kind === "person") go("/find/person", { email: item.id });
  else if (item.kind === "room") go("/find/room", { id: item.id, title: item.title });
  else go("/find/tt", { kind: item.kind, id: item.id, title: item.title });
}

// A teacher of a course (D115): their card opens when the email is known, else the name stands alone.
export function TeacherRow({ teacher }) {
  const item = { kind: "person", id: teacher.email || "", title: teacher.name, subtitle: "", photo: "" };
  const role = teacher.role === "lecture" ? t("roleLecture") : teacher.role === "seminar" ? t("roleSeminar") : "";
  const body = html`<span class="who"><${Avatar} item=${item} />
    <span style="min-width:0"><b>${teacher.name}</b>${role && html`<div class="mut small">${role}</div>`}</span></span>`;
  return teacher.email
    ? html`<button class="row pick" onClick=${() => openItem(item)}>${body}</button>`
    : html`<div class="row pick" style="cursor:default">${body}</div>`;
}

function ItemRow({ item }) {
  return html`<button class="row pick" onClick=${() => openItem(item)}>
    <span class="who"><${Avatar} item=${item} />
      <span style="min-width:0"><b>${item.title}</b>${item.subtitle && html`<div class="mut small">${item.subtitle}</div>`}</span>
    </span></button>`;
}

// The favourites: who and what is starred, and a star to put or take away.
export function useStar(item, onOut) {
  const [list, setList] = useState(null);
  const [busy, setBusy] = useState(false);
  useEffect(() => {
    api("GET", "/find/favourites").then((d) => setList(d.favourites), (e) => {
      if (e instanceof ApiError && e.status === 401) onOut();
    });
  }, []);
  const on = !!(list && item && list.some((f) => f.kind === item.kind && f.id === item.id));
  const toggle = async () => {
    if (!item || busy) return;
    setBusy(true);
    try {
      await api("POST", "/find/favourites", { on: !on, ...item });
      setList(on ? list.filter((f) => !(f.kind === item.kind && f.id === item.id)) : [item, ...(list || [])]);
    } catch (e) {
      if (e instanceof ApiError && e.status === 401) onOut();
    } finally { setBusy(false); }
  };
  return [list === null ? null : on, toggle];
}

export function StarButton({ item, onOut }) {
  const [on, toggle] = useStar(item, onOut);
  if (on === null) return null;
  return html`<button class=${"rb" + (on ? " starred" : "")} aria-pressed=${on} aria-label=${t(on ? "unstar" : "star")}
    onClick=${toggle}>${icon(ICONS.star)}</button>`;
}

export function Find({ q, kind: kindParam, show, onOut }) {
  const [typed, setTyped] = useState(q || "");
  const [query, setQuery] = useState((q || "").trim());
  const [kind, setKind] = useState(KINDS.some(([k]) => k === kindParam) ? kindParam || "" : "");
  const [opened, setOpened] = useState(() => stored(OPENED_KEY, []));
  const timer = useRef(null);
  const enough = query.length >= 2;
  const path = enough ? "/find?" + new URLSearchParams({ q: query, ...(kind ? { kind } : {}) }).toString() : null;
  const { data, error, busy } = useAsk(path, onOut);
  const { data: stars } = useAsk(enough ? null : "/find/favourites", onOut);
  const { data: mine, error: mineError } = useAsk(enough ? null : "/find/teachers", onOut);

  const place = (value, k) => history.replaceState(null, "", "#/find" + (value || k ? "?" + new URLSearchParams({
    ...(value ? { q: value } : {}), ...(k ? { kind: k } : {}) }).toString() : ""));
  const type = (value) => {
    setTyped(value);
    clearTimeout(timer.current);
    timer.current = setTimeout(() => { const next = value.trim(); setQuery(next); place(next, kind); }, 350);
  };
  const pickKind = (k) => { setKind(k); place(query, k); };
  useEffect(() => () => clearTimeout(timer.current), []);
  const forget = () => { store(OPENED_KEY, []); setOpened([]); };
  const shown = data && data.query === query ? data : null;
  const items = shown ? [...shown.people.map(asItem.person), ...shown.groups.map(asItem.group),
                         ...shown.rooms.map(asItem.room)] : [];
  const favourites = stars ? stars.favourites : [];
  const teachers = mine ? mine.teachers : [];

  // A link may open the search on a section of it (D114): the search is emptied, and the section is scrolled to and
  // focused once its list is there (the lists above it may still load).
  useEffect(() => { if (show) { setTyped(""); setQuery(""); } }, [show]);
  useEffect(() => {
    const section = show && !enough ? document.getElementById("find-" + show) : null;
    if (!section) return;
    section.scrollIntoView({ block: "start" });
    section.focus({ preventScroll: true });
  }, [show, enough, stars, mine]);

  return html`<main class="screen flow">
    <${Head} kicker=${t("search")} title=${t("findTitle")} back=${null} />
    <div class="panes"><div class="pane-a">
    <input class="field" type="search" enterkeyhint="search" autofocus=${!show} value=${typed} maxlength="100"
      placeholder=${t(HINTS[kind])} aria-label=${t(HINTS[kind])} onInput=${(e) => type(e.target.value)} />
    <div class="lenses">${KINDS.map(([k, word]) => html`<button key=${k} class="lens"
      aria-pressed=${kind === k} onClick=${() => pickKind(k)}>${t(word)}</button>`)}</div>
    <${Failure} error=${error} />
    ${!enough && (favourites.length > 0 || (show === "favourites" && stars)) && html`<section class="sect" id="find-favourites"
      tabindex="-1"><div class="sech"><span class="lab">${t("favourites")}</span></div>
      ${favourites.length === 0 && html`<div class="mut small">${t("noFavourites")}</div>`}
      <div class="stars">${favourites.map((f) => html`<button
      key=${f.kind + f.id} class="star" onClick=${() => openItem(f)}><${Avatar} item=${f} size=${56} />
      <span class="star-name">${f.kind === "person" ? f.title.split(/\s+/).slice(0, 2).join(" ") : f.title}</span></button>`)}</div>
    </section>`}
    ${!enough && html`<a class="sec wide" href="#/rooms">${icon(ROOM_ICON, 18)}${t("freeRooms")}</a>`}
    </div><div class="pane-b">
    ${!enough && opened.length > 0 && html`<section class="sect">
      <div class="sech"><span class="lab">${t("recentSearches")}</span>
        <button class="linkish acc small" onClick=${forget}>${t("clear")}</button></div>
      <div class="box list">${opened.map((it) => html`<${ItemRow} key=${it.kind + it.id} item=${it} />`)}</div>
    </section>`}
    ${!enough && (teachers.length > 0 || (show === "teachers" && mine)) && html`<section class="sect" id="find-teachers"
      tabindex="-1">
      <div class="sech"><span class="lab">${t("myTeachers")}</span></div>
      ${teachers.length === 0 && html`<div class="mut small">${t("noTeachers")}</div>`}
      ${teachers.length > 0 && html`<div class="box list">${teachers.map((p) => html`<${ItemRow} key=${p.email} item=${{
        kind: "person", id: p.email, title: p.name, subtitle: [p.subtitle, p.courses.join(", ")].filter(Boolean).join(" · "),
        photo: p.photo || "" }} />`)}</div>`}
    </section>`}
    ${!enough && !opened.length && !favourites.length && !teachers.length && html`<div class="mut small">${t("findAbout")}</div>`}
    ${!enough && mineError && mineError.status === 409 && html`<${Failure} error=${mineError} />`}
    ${busy && !shown && html`<div class="mut small">${t("searching")}</div>`}
    ${shown && items.length === 0 && html`<div class="empty">${t("nothingFound")}</div>`}
    ${items.length > 0 && html`<section class="sect"><div class="sech"><span class="lab">${t("resultsWord")}</span></div>
      <div class="box list">${items.map((it) => html`<${ItemRow} key=${it.kind + it.id} item=${it} />`)}</div></section>`}
    </div></div>
  </main>`;
}

// --- a person ----------------------------------------------------------------------------------------------------

// Where a person is today, from their timetable: in a class until its end, the next one, or none left.
function whereNow(day, now) {
  if (!day) return null;
  const going = day.lessons.find((l) => l.start <= now && now < l.end);
  const room = (l) => [l.room, far(l.building)].filter(Boolean).join(", ");
  if (going) return { busy: true, text: t("inClassUntil", { at: hm(going.end), room: room(going) || "—" }), lesson: going };
  const next = day.lessons.find((l) => l.start > now);
  if (next) return { busy: false, text: t("nextClassAt", { at: hm(next.start), room: room(next) || "—" }), lesson: next };
  return { busy: false, text: t(day.lessons.length ? "noMoreClasses" : "noClassesToday") };
}

const birthText = (b) => (b.startsWith("--") ? day("2000" + b.slice(1), { day: "numeric", month: "long" })
  : day(b, { day: "numeric", month: "long", year: "numeric" }));

function Info({ ic, children }) {
  return html`<div class="info">${ic && icon(ic, 18)}<div style="min-width:0">${children}</div></div>`;
}

function Field({ label, children }) {
  return html`<div class="field-row"><span class="mut small">${label}</span><div>${children}</div></div>`;
}

export function Person({ email, onOut }) {
  const { data, error } = useAsk("/find/person?email=" + encodeURIComponent(email || ""), onOut);
  const ttPath = data && data.timetable ? "/find/timetable?" + new URLSearchParams({ kind: "person", id: data.email,
    days: "6" }).toString() : null;
  const { data: tt } = useAsk(ttPath, onOut);
  const [copied, setCopied] = useState(false);
  const copy = async () => {
    try { await navigator.clipboard.writeText(data.email); setCopied(true); setTimeout(() => setCopied(false), 1500); }
    catch { /* no clipboard: the address is on screen */ }
  };
  const item = data && { kind: "person", id: data.email, title: data.name, subtitle: data.subtitle, photo: data.photo || "" };
  const where = tt ? whereNow(tt.days.find((d) => d.date === tt.today), tt.now) : null;
  const coming = tt ? tt.days.filter((d) => d.lessons.length) : [];
  const place = data && data.places[0];
  const staff = data && (data.positions.length || data.places.length);

  return html`<main class="screen flow">
    <header class="top">
      <a class="rb" href=${backTo("#/find")} aria-label=${t("back")}>${icon(ICONS.back)}</a><div></div>
      ${item && html`<${StarButton} item=${item} onOut=${onOut} />`}
    </header>
    <${Failure} error=${error} />
    ${!data && !error && html`<div class="mut small">…</div>`}
    ${data && html`
      <div class="pcard">
        <${Avatar} item=${item} size=${96} />
        <div class="kicker acc">${role(data.role).toUpperCase()}</div>
        <h1>${data.name}</h1>
        ${data.subtitle && html`<div class="mut">${data.subtitle}</div>`}
        <div class="acts" style="justify-content:center;width:100%">
          <a class="btn" style="flex:1" href=${"mailto:" + data.email}>${t("writeMail")}</a>
          ${data.mobile && html`<a class="sec" style="flex:1" href=${"tel:" + data.mobile.replace(/[^\d+]/g, "")}>${t("callWord")}</a>`}
        </div>
      </div>
      <div class="box stack" style="gap:12px">
        <${Info} ic='<circle cx="12" cy="12" r="4"/><path d="M16 8v5a3 3 0 0 0 6 0v-1a10 10 0 1 0-4 8"/>'>
          <button class="linkish" style="overflow-wrap:anywhere;text-align:left" onClick=${copy}
            title=${t("copy")}>${data.email}</button>${copied && html` <span class="mut small">${t("copied")}</span>`}<//>
        ${place && html`<${Info} ic=${ROOM_ICON}>${[place.address, place.room && t("roomN", { n: place.room })]
          .filter(Boolean).join(", ")}<//>`}
        ${data.studies.map((e, i) => html`<${Info} key=${i} ic=${GROUP_ICON}>${[e.faculty, e.program,
          e.group && e.year ? `${e.group} · ${t("sinceYear", { n: e.year })}` : e.group].filter(Boolean).join(" · ")}<//>`)}
        ${data.portal && html`<${Info} ic=${ICONS.link}><a class="acc" href=${data.portal} target="_blank"
          rel="noopener noreferrer">${t("portalPage")}</a><//>`}
      </div>
      ${where && html`<div class=${"note" + (where.busy ? "" : " mut")}><b>${where.text}</b>${where.lesson
        && html`<div class="small">${where.lesson.title}</div>`}</div>`}
      ${coming.length > 0 && html`<div class="feed">${coming.map((d) => html`<section key=${d.date}>
        <div class="dh">${capital(day(d.date, { weekday: "long" }))}<span>${day(d.date, { day: "numeric", month: "long" })}</span></div>
        ${d.lessons.map((l, i) => html`<${LessonRow} key=${i} lesson=${l} kindOf="person" />`)}
      </section>`)}</div>`}
      ${data.timetable ? html`<button class="sec wide" onClick=${() => go("/find/tt", { kind: "person", id: data.email,
          title: data.name })}>${mark("Class", 20)}${t("wholeTimetable")}</button>`
        : html`<div class="mut small">${t("noTimetable")}</div>`}
      ${(staff || data.birthday) && html`<div class="box stack" style="gap:12px">
        ${staff && html`<span class="lab">${t("aboutStaff")}</span>`}
        ${data.places.map((pl, i) => html`<div key=${"p" + i} class="stack">
          ${pl.hours && html`<${Field} label=${pl.hours_kind || t("workHours")}>${pl.hours}<//>`}
          ${pl.phone && html`<${Field} label=${t("innerPhone")}>${pl.phone}<//>`}
        </div>`)}
        ${data.positions.map((p, i) => html`<div key=${"j" + i} class=${"stack" + (i > 0 ? " parted" : "")}>
          ${p.title && html`<${Field} label=${t("positionWord")}>${p.title}<//>`}
          ${p.unit && html`<${Field} label=${t("unitWord")}>${p.unit}<//>`}
          ${p.chief && html`<${Field} label=${t("chiefWord")}><div class="box list" style="padding:0 10px">
            <${ItemRow} item=${asItem.person(p.chief)} /></div><//>`}
        </div>`)}
        ${data.birthday && html`<${Field} label=${t("birthdayWord")}>${birthText(data.birthday)}<//>`}
      </div>`}`}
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

// A building other than Pokrovka is named (D87), in either language (D111); the room's own timetable leaves the room out.
const far = (building) => (building && !/Покровский б-р|Pokrovsky Blvd/.test(building) ? building : "");

function LessonRow({ lesson, kindOf }) {
  const room = kindOf !== "room" && lesson.room && (lesson.room_id
    ? html`<a class="acc" href=${"#/find/room?" + new URLSearchParams({ id: lesson.room_id, title: lesson.room,
      date: lesson.start.slice(0, 10) }).toString()}>${lesson.room}</a>` : lesson.room);
  const parts = [room, kindOf === "room" ? "" : far(lesson.building), kindOf === "group" ? "" : lesson.groups]
    .filter(Boolean).flatMap((p, i) => (i ? [" · ", p] : [p]));
  const who = kindOf === "person" ? [] : lesson.lecturers;
  return html`<div class="it">
    <span class="t">${hm(lesson.start)}<br /><span class="mut">${hm(lesson.end)}</span></span>${mark(lesson.type)}
    <span class="ttl">${lesson.title} · ${kind(lesson.type)}<small>${parts}${who.length > 0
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
  return html`<main class="screen flow">
    <${Head} kicker=${t(KICKERS[kindOf] || "timetableWord")} title=${title || id}>
      ${kindOf !== "person" && html`<${StarButton} item=${{ kind: kindOf, id, title: title || id, subtitle: "", photo: "" }}
        onOut=${onOut} />`}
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

// --- a room ------------------------------------------------------------------------------------------------------

// A room's card as in HSE App X (D102): what it has, the day's busy times to the minute on a strip, the floor's
// map, the day's classes.
const COUNTED = { FACILITY_SOCKET: "socketsN", FACILITY_INTERNET_SOCKET: "netSocketsN", FACILITY_COMPUTER_SEAT: "computersN" };
const HAD = { FACILITY_PROJECTOR: "hasProjector", FACILITY_WHITEBOARD: "hasWhiteboard", FACILITY_BLACKBOARD: "hasBlackboard",
  FACILITY_TV_MONITOR: "hasScreen", FACILITY_ADDITIONAL_SCREEN: "hasScreen", FACILITY_INTERACTIVE_SCREEN: "hasScreen",
  FACILITY_SPEAKER_SOUND_SYSTEM: "hasSound" };
const minuteOf = (iso) => Number(iso.slice(11, 13)) * 60 + Number(iso.slice(14, 16));

function Strip({ spans, now }) {
  const from = 8 * 60, to = 22 * 60;
  const x = (m) => ((Math.min(Math.max(m, from), to) - from) / (to - from)) * 100;
  return html`<div class="strip" role="img" aria-label=${spans.map((s) => `${hm(s.start)}–${hm(s.end)}`).join(", ") || t("freeAllDay")}>
    ${[8, 10, 12, 14, 16, 18, 20].map((h) => html`<span key=${h} class="strip-h" style=${`left:${x(h * 60)}%`}>${h}:00</span>`)}
    ${spans.map((s, i) => html`<span key=${i} class="strip-b" title=${`${hm(s.start)}–${hm(s.end)} ${s.title}`}
      style=${`left:${x(minuteOf(s.start))}%;width:${x(minuteOf(s.end)) - x(minuteOf(s.start))}%`}></span>`)}
    ${now && html`<span class="strip-now" style=${`left:${x(minuteOf(now))}%`}></span>`}
  </div>`;
}

// Taken now until the end of the busy times that run on from each other; else free until the next one.
function roomState(spans, now) {
  const sorted = [...spans].sort((a, b) => (a.start < b.start ? -1 : 1));
  const going = sorted.find((s) => s.start <= now && now < s.end);
  if (going) {
    let end = going.end;
    for (const s of sorted) if (s.start <= end && s.end > end) end = s.end;
    return { free: false, text: t("busyUntil", { at: hm(end) }) };
  }
  const next = sorted.find((s) => s.start > now);
  return { free: true, text: next ? t("freeUntil", { at: hm(next.start) }) : t("freeAllDay") };
}

export function Room({ id, title, date, onOut }) {
  const { data: card, error } = useAsk("/find/room?id=" + encodeURIComponent(id || ""), onOut);
  const [shown, setShown] = useState(date || "");
  const ttPath = "/find/timetable?" + new URLSearchParams({ kind: "room", id, days: "1", ...(shown ? { start: shown } : {}) })
    .toString();
  const { data: tt, error: ttError, busy } = useAsk(ttPath, onOut);
  const dayISO = tt ? tt.start : shown;
  const lessons = tt ? tt.days[0].lessons : [];
  const spans = [...lessons.map((l) => ({ start: l.start, end: l.end, title: l.title })),
                 ...(card && dayISO ? card.busy.filter((b) => b.start.startsWith(dayISO)) : [])];
  const today = tt && dayISO === tt.today;
  const state = today ? roomState(spans, tt.now) : null;
  const name = card ? card.name : title || id;
  const item = { kind: "room", id, title: name, subtitle: card ? card.address : "", photo: "" };
  const chips = card ? [card.seats && t("seatsN", { n: card.seats }),
    ...card.facilities.filter((f) => COUNTED[f.type] && /^\d+$/.test(f.value)).map((f) => t(COUNTED[f.type], { n: f.value })),
    ...[...new Set(card.facilities.filter((f) => HAD[f.type]).map((f) => t(HAD[f.type])))]].filter(Boolean) : [];
  const more = card ? card.facilities.filter((f) => !COUNTED[f.type] && !HAD[f.type] && f.caption) : [];

  return html`<main class="screen flow">
    <header class="top">
      <a class="rb" href=${backTo("#/find")} aria-label=${t("back")}>${icon(ICONS.back)}</a><div></div>
      <${StarButton} item=${item} onOut=${onOut} />
    </header>
    <${Failure} error=${error || ttError} />
    <div class="stack" style="gap:4px">
      ${card && card.type && html`<div class="kicker acc">${card.type.toUpperCase()}</div>`}
      <h1 style="margin:0">${name}</h1>
      ${card && html`<div class="mut">${[card.address, card.floor && t("floorN", { n: card.floor })].filter(Boolean).join(" · ")}</div>`}
    </div>
    ${chips.length > 0 && html`<div class="lenses" style="flex-wrap:wrap;margin-bottom:0">${chips.map((c) => html`<span key=${c}
      class="chip plain">${c}</span>`)}</div>`}
    ${more.length > 0 && html`<details class="small"><summary class="mut">${t("allEquipment")}</summary>
      <ul style="margin:6px 0 0;padding-left:18px">${more.map((f) => html`<li key=${f.type}>${f.caption}${f.value
        ? `: ${f.value}` : ""}</li>`)}</ul></details>`}
    ${dayISO && html`<div class="daynav">
      <button class="rb" aria-label=${t("prevDay")} onClick=${() => setShown(addDays(dayISO, -1))}>${icon(ICONS.back)}</button>
      <div><b>${capital(day(dayISO, { weekday: "long" }))}</b><span class="mut small">${day(dayISO, { day: "numeric",
        month: "long" })}${busy ? " · …" : ""}</span></div>
      <button class="rb" aria-label=${t("nextDay")} onClick=${() => setShown(addDays(dayISO, 1))}>${icon(ICONS.next)}</button>
    </div>`}
    ${state && html`<div class=${"note" + (state.free ? "" : " mut")}><b>${state.text}</b></div>`}
    ${tt && html`<${Strip} spans=${spans} now=${today ? tt.now : null} />`}
    <div class="acts">
      ${card && card.map && html`<a class="sec" href=${card.map} target="_blank" rel="noopener noreferrer">${icon(MAP_ICON, 18)}${t("onMap")}</a>`}
      <button class="sec" onClick=${() => go("/find/tt", { kind: "room", id, title: name })}>${mark("Class", 18)}${t("weekWord")}</button>
    </div>
    ${tt && (lessons.length === 0 ? html`<div class="empty">${t("noClassesThatDay")}</div>`
      : html`<div class="feed"><section>${lessons.map((l, i) => html`<${LessonRow} key=${i} lesson=${l} kindOf="room" />`)}</section></div>`)}
  </main>`;
}

// --- free rooms --------------------------------------------------------------------------------------------------

const SEATS = [0, 10, 20, 30, 50, 100];
const FACILITY_WORDS = { FACILITY_PROJECTOR: "projector", FACILITY_COMPUTER_SEAT: "computers",
  FACILITY_WHITEBOARD: "whiteboard", FACILITY_SOCKET: "sockets" };

// The pairs picked (D103, after HSE App X): a range on a slider with two ends, {a, b} by pair numbers; a tap on a
// pair's mark takes it alone; "own" for the owner's own time. The day's map says which rooms are free in each pair
// (D99), so a pick, a filter and «free until» ask nothing more.

// Until when a room stays free after `to`: the start of the first later pair it is busy in, else the day's end.
function freeUntil(room, pairs, to) {
  const busy = pairs.find((p) => p.from >= to && !p.free.includes(room.id));
  return busy ? t("freeTill", { at: hm(busy.from) }) : t("tillDayEnd");
}

// A room's building by the letters its name starts with: «D102» is in D; "" for none.
const letterOf = (name) => (name.match(/^[A-Za-zА-Яа-яЁё]+/) || [""])[0].toUpperCase();

// The day as App X says it: «5 декабря, сегодня».
function dayText(date, today) {
  const words = { 0: t("today"), 1: t("tomorrow") };
  const n = Math.round((new Date(date + "T12:00") - new Date(today + "T12:00")) / 864e5);
  const said = day(date, { day: "numeric", month: "long" });
  return words[n] ? `${said}, ${words[n].toLowerCase()}` : `${said}, ${day(date, { weekday: "long" })}`;
}

// Two ends on one track, a pair a step; the marks below name the pairs, the owner's own with a dot.
function PairRange({ pairs, a, b, mine, onPick }) {
  const last = pairs.length - 1;
  const lo = Math.max(0, pairs.findIndex((p) => p.n === a));
  const hi = Math.max(lo, pairs.findIndex((p) => p.n === b));
  const at = (i) => (last ? i / last : 0.5);
  const pos = (i) => `calc(var(--thumb) / 2 + (100% - var(--thumb)) * ${at(i)})`;
  // An end dragged past the other pushes it along, so they never lock
  const moveLo = (i) => onPick(pairs[i].n, pairs[Math.max(i, hi)].n);
  const moveHi = (i) => onPick(pairs[Math.min(i, lo)].n, pairs[i].n);
  // Ends on one pair: the one that can still move outwards lies on top
  const loOnTop = lo === hi && lo > last / 2;
  return html`<div class="prange">
    <div class="prange-track">
      <span class="prange-fill" style=${`left:${pos(lo)};right:calc(100% - ${pos(hi)})`}></span>
      <input type="range" min="0" max=${last} step="1" value=${lo} disabled=${!last} aria-label=${t("pairFrom")}
        style=${loOnTop ? "z-index:3" : ""} onInput=${(e) => moveLo(Number(e.target.value))} />
      <input type="range" min="0" max=${last} step="1" value=${hi} disabled=${!last} aria-label=${t("pairTo")}
        onInput=${(e) => moveHi(Number(e.target.value))} />
    </div>
    <div class="prange-marks">${pairs.map((p, i) => html`<button key=${p.n} class=${"prange-mark" + (i >= lo && i <= hi
      ? " on" : "")} style=${`left:${pos(i)}`} onClick=${() => onPick(p.n, p.n)} title=${`${p.start}–${p.end}`}
      aria-label=${`${p.n}: ${p.start}–${p.end}`}><b>${p.n}</b><span>${p.now ? t("nowWord") : p.start}</span>${mine.includes(p.n)
        && html`<i title=${t("yourPair")}></i>`}</button>`)}</div>
  </div>`;
}

export function Rooms({ onOut }) {
  const { data: state, error: stateError } = useAsk("/rooms", onOut);
  const [building, setBuilding] = useState(null);
  const [date, setDate] = useState(null);
  const [pick, setPick] = useState(null);  // {a, b}: the first and last pair numbers; "own"; null: the first pair
  const [own, setOwn] = useState(null);    // {from, to}: HH:MM of the chosen day
  const [seats, setSeats] = useState(0);
  const [wants, setWants] = useState([]);
  const [filtering, setFiltering] = useState(false);

  useEffect(() => {
    if (!state || building !== null) return;
    // The building of the class going on or next today; with none left today, the one chosen last time
    setBuilding(state.class ? state.building : stored(BUILDING_KEY, state.building));
    setDate(state.today);
  }, [state]);

  const dayPath = state && building && date ? "/rooms/day?" + new URLSearchParams({ building, date }).toString() : null;
  const { data: dayData, error: dayError, busy: dayBusy } = useAsk(dayPath, onOut);
  const day0 = dayData && dayData.building === building && dayData.date === date ? dayData : null;
  const pairs = day0 ? day0.pairs : [];

  const ownOn = pick === "own" && own;
  const ownWrong = ownOn && !(own.from && own.to && own.to > own.from);
  let sel = null;  // {a, b, from, to, pairs?}
  if (ownOn && !ownWrong) sel = { from: `${date}T${own.from}`, to: `${date}T${own.to}` };
  else if (!ownOn && pairs.length) {
    const a = pick && pick !== "own" && pairs.some((p) => p.n === pick.a) ? pick.a : pairs[0].n;
    const b = pick && pick !== "own" && pick.b >= a && pairs.some((p) => p.n === pick.b) ? pick.b : a;
    const chosen = pairs.filter((p) => p.n >= a && p.n <= b);
    sel = { a, b, from: chosen[0].from, to: chosen[chosen.length - 1].to, pairs: chosen };
  }
  const ownPath = ownOn && sel ? "/rooms/free?" + new URLSearchParams({ building, from: sel.from, to: sel.to }).toString()
    : null;
  const { data: ownData, error: ownError, busy: ownBusy } = useAsk(ownPath, onOut);

  let found = null;
  if (sel && sel.pairs && day0) {
    const ids = new Set(sel.pairs[0].free.filter((id) => sel.pairs.every((p) => p.free.includes(id))));
    found = day0.rooms.filter((r) => ids.has(r.id));
  } else if (sel && ownData && ownData.building === building && ownData.from === sel.from && ownData.to === sel.to) {
    found = ownData.rooms;
  }
  const shown = found && found.filter((r) => (!seats || r.seats >= seats) && wants.every((f) => r.has.includes(f)));
  const groups = [];
  for (const r of shown || []) {
    const letter = letterOf(r.name);
    const g = groups.find((x) => x.letter === letter);
    if (g) g.rooms.push(r); else groups.push({ letter, rooms: [r] });
  }
  groups.sort((x, y) => (x.letter === "") - (y.letter === "") || x.letter.localeCompare(y.letter));

  const pickBuilding = (id) => { setBuilding(id); store(BUILDING_KEY, id); };
  const pickDate = (value) => {
    if (!value) return;
    setDate(value);
    if (!ownOn) setPick(null);
  };
  // Own time starts from the pairs picked, else from now
  const pickOwn = () => {
    if (ownOn) { setPick(null); return; }
    if (!own) setOwn(sel ? { from: hm(sel.from), to: hm(sel.to) } : { from: hm(state.now), to: hm(shift(state.now, 80)) });
    setPick("own");
  };
  const toggle = (f) => setWants(wants.includes(f) ? wants.filter((x) => x !== f) : [...wants, f]);
  const clusters = state ? [...new Set(state.buildings.map((b) => b.cluster))] : [];
  const mine = day0 ? day0.mine : [];
  const place = state && building && (state.buildings.find((b) => b.id === building) || {}).name;
  const filters = (seats ? 1 : 0) + wants.length;
  const time = sel ? `${hm(sel.from)}–${hm(sel.to)}` : "";

  return html`<main class="screen flow">
    <${Head} kicker=${t("search")} title=${t("freeRooms")} />
    <${Failure} error=${stateError || dayError || ownError} />
    <div class="panes"><div class="pane-a">
    ${state && building && html`
      <div class="box list">
        <label class="row pick over"><span>${place || t("buildingWord")}</span>${icon(ICONS.next, 16)}
          <select value=${building} aria-label=${t("buildingWord")} onChange=${(e) => pickBuilding(e.target.value)}>
            ${clusters.map((cl) => html`<optgroup key=${cl} label=${cl || t("otherBuildings")}>
              ${state.buildings.filter((b) => b.cluster === cl).map((b) => html`<option key=${b.id} value=${b.id}>${b.name}</option>`)}
            </optgroup>`)}
          </select></label>
        <label class="row pick over"><span>${date && dayText(date, state.today)}</span>${icon(ICONS.next, 16)}
          <input type="date" value=${date} min=${state.today} aria-label=${t("dayWord")}
            onInput=${(e) => pickDate(e.target.value)} /></label>
      </div>
      <div class="acts">
        <button class="sec" aria-expanded=${filtering} onClick=${() => setFiltering(!filtering)}>${t("filterWord")}
          <span class=${"count" + (filters ? "" : " off")}>${filters}</span></button>
        <button class="sec" aria-pressed=${!!ownOn} onClick=${pickOwn}>${t("ownTime")}</button>
      </div>
      ${filtering && html`<div class="box stack">
        <span class="lab">${t("seatsWord")}</span>
        <div class="lenses" style="flex-wrap:wrap">${SEATS.map((n) => html`<button key=${n} class="lens"
          aria-pressed=${seats === n} onClick=${() => setSeats(n)}>${n ? t("seatsAtLeast", { n }) : t("anySeats")}</button>`)}</div>
        <span class="lab">${t("hasWord")}</span>
        <div class="lenses" style="flex-wrap:wrap">${state.facilities.map((f) => html`<button key=${f} class="lens"
          aria-pressed=${wants.includes(f)} onClick=${() => toggle(f)}>${t(FACILITY_WORDS[f] || f)}</button>`)}</div>
      </div>`}
      ${state.class && html`<div class="mut small">${t("yourClass", { at: hm(state.class.start), title: state.class.title })}</div>`}
      <div class="box stack">
        <div class="sech"><b>${ownOn ? t("ownTime") : t("pairsRange")}</b><span class="mut">${time}</span></div>
        ${!ownOn && sel && html`<${PairRange} pairs=${pairs} a=${sel.a} b=${sel.b} mine=${mine}
          onPick=${(a, b) => setPick({ a, b })} />`}
        ${!ownOn && day0 && pairs.length === 0 && html`<div class="mut small">${t("dayIsOver")}</div>`}
        ${ownOn && html`<div class="acts">
          <input class="field" style="flex:1 1 100px;width:auto" type="time" value=${own.from} aria-label=${t("timeFrom")}
            onInput=${(e) => setOwn({ ...own, from: e.target.value })} />
          <input class="field" style="flex:1 1 100px;width:auto" type="time" value=${own.to} aria-label=${t("timeTo")}
            onInput=${(e) => setOwn({ ...own, to: e.target.value })} />
        </div>`}
        ${ownWrong && html`<div class="err small">${t("endAfterStart")}</div>`}
      </div>`}
    </div><div class="pane-b">
    ${sel && html`<div class="dh">${t("freeN", { n: shown ? shown.length : "…" })}
      <span>${dayBusy || ownBusy ? "…" : ""}</span></div>`}
    ${shown && shown.length === 0 && html`<div class="empty">${t("noFreeRooms")}</div>`}
    ${groups.map((g) => html`<section key=${g.letter} class="sect">
      ${groups.length > 1 && html`<div class="sech"><span class="lab">${g.letter ? t("buildingN", { n: g.letter })
        : t("otherBuildings")}</span></div>`}
      <div class="box list">${g.rooms.map((r) => html`<div key=${r.id} class="row sheetrow">
        <button class="row plain" onClick=${() => go("/find/room", { id: r.id, title: r.name, date })}>
          <div><b>${r.name}</b>${day0 && sel.pairs && html`<div class="acc small">${freeUntil(r, pairs, sel.to)}</div>`}
            <div class="mut small">${[r.type, r.seats && t("seatsN", { n: r.seats }), r.floor && t("floorN", { n: r.floor }),
              r.has.includes("FACILITY_PROJECTOR") && t("projector").toLowerCase()].filter(Boolean).join(" · ")}</div></div></button>
        ${r.map && html`<a class="rb" href=${r.map} target="_blank" rel="noopener noreferrer" aria-label=${t("onMap")}
          title=${t("onMap")}>${icon(MAP_ICON, 20)}</a>`}
      </div>`)}</div>
    </section>`)}
    </div></div>
  </main>`;
}
