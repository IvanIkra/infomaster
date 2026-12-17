// The screens (stages 16.2, 16.3): the feed with its lenses and the «Check» questions, a course's lens, the week, an
// item's card with its actions, and the «Check» queue one question at a time.
import { useEffect, useRef, useState } from "preact/hooks";
import { ApiError, CHANGED, ICONS, WIDE, act, api, changed, go, html, icon, mark, toast, useMedia } from "./common.js";
import { day, kind, moscowToday, t, today } from "./i18n.js";
import { EntryFix } from "./fixes.js";
import { TeacherRow } from "./find.js";

const hm = (iso) => iso.slice(11, 16);
const dateOf = (iso) => iso.slice(0, 10);
const daysBetween = (a, b) => Math.round((new Date(b + "T12:00:00") - new Date(a + "T12:00:00")) / 86400000);
const clock = (text) => Number(text.slice(0, 2)) * 60 + Number(text.slice(3, 5));  // "13:00" -> 780
const minutes = (iso) => clock(iso.slice(11, 16));
const capital = (text) => text.charAt(0).toUpperCase() + text.slice(1);

// Load a screen's JSON; again when the app comes back to the front, and every five minutes.
export function useLoad(path, onOut) {
  const [state, setState] = useState({ data: null, error: "" });
  useEffect(() => {
    if (!path) return undefined;
    let alive = true;
    const load = async () => {
      try {
        const data = await api("GET", path);
        if (alive) setState({ data, error: "" });
      } catch (e) {
        if (e instanceof ApiError && e.status === 401) onOut();
        else if (alive) setState((s) => ({ data: s.data, error: e.message }));
      }
    };
    load();
    const visible = () => { if (document.visibilityState === "visible") load(); };
    document.addEventListener("visibilitychange", visible);
    window.addEventListener(CHANGED, load);
    const timer = setInterval(load, 300000);
    return () => {
      alive = false; clearInterval(timer);
      document.removeEventListener("visibilitychange", visible); window.removeEventListener(CHANGED, load);
    };
  }, [path]);
  return state;
}

// iPadOS Safari says it is a Mac: a Mac with a touch screen is an iPad
const isIos = () => /iPhone|iPad/.test(navigator.userAgent) || (/Macintosh/.test(navigator.userAgent) && navigator.maxTouchPoints > 1);
const standalone = () => window.matchMedia("(display-mode: standalone)").matches || navigator.standalone === true;

const openItem = (item) => go(item.kind === "deadline" ? "/d" : "/c", { uid: item.uid });

export function dueWhen(due, todayIso) {
  const n = daysBetween(todayIso, due);
  return n === 0 ? t("todayDue") : n > 0 ? t("inDays", { n }) : t("daysAgo", { n: -n });
}

function placeOf(item) {
  if (!item.place) return "";
  return item.online ? t("online") : item.place;
}

// A class away from Pokrovka (D87): its building as a mark that catches the eye.
const Building = ({ item }) => item.building ? html`<span class="chip bld">${item.building}</span>` : null;

// --- rows ----------------------------------------------------------------------------------------------------

function Row({ item, todayIso }) {
  if (item.kind === "class") {
    const small = [placeOf(item), item.cancelled && t("cancelledClass"), ...item.notes,
                   item.due.length && `${t("handIn")}: ${item.due.map((d) => d.title).join(", ")}`].filter(Boolean);
    const title = `${item.title} · ${kind(item.type)}`;
    return html`<button class=${"it" + (item.past ? " past" : "")} onClick=${() => openItem(item)}>
      <span class="t">${item.all_day ? "—" : hm(item.start)}</span>${mark(item.type)}
      <span class="ttl">${item.cancelled ? html`<s>${title}</s>` : title}<small>${small.join(" · ")}</small></span>
      <${Building} item=${item} />
    </button>`;
  }
  const small = [item.course_title, item.from].filter(Boolean);
  return html`<button class="it" onClick=${() => openItem(item)}>
    <span class="t due">${item.at_class ? hm(item.at_class.start) : ""}</span>${mark("Deadline")}
    <span class="ttl"><b>${item.title}</b><small>${small.join(" · ")}</small></span>
    ${item.submit && html`<span class="mut" title=${t("submitWork")}>${icon(ICONS.link, 16)}</span>`}
    ${item.assumed && html`<span class="chip">${t("assumed")}</span>`}
    ${!item.at_class && todayIso && html`<span class="mut small">${dueWhen(item.due, todayIso)}</span>`}
  </button>`;
}

function dayTitle(date, todayIso) {
  const n = daysBetween(todayIso, date);
  if (n === 0) return [t("today"), day(date, { weekday: "short", day: "numeric", month: "short" })];
  if (n === 1) return [t("tomorrow"), day(date, { weekday: "short", day: "numeric", month: "short" })];
  return [capital(day(date, { weekday: "long" })), day(date, { day: "numeric", month: "long" })];
}

function NowCard({ item, now }) {
  const going = item.start <= now;
  const left = minutes(item.start) - minutes(now);
  const label = going ? `${t("goingOn")} · ${t("until")} ${hm(item.end)}`
    : left <= 120 ? t("inMinutes", { n: left }) : `${t("laterToday")} · ${hm(item.start)}`;
  const small = [`${hm(item.start)}–${hm(item.end)}`, placeOf(item),
                 item.due.length && `${t("handIn")}: ${item.due.map((d) => d.title).join(", ")}`].filter(Boolean);
  return html`<button class="now" onClick=${() => openItem(item)}>
    <span class="lab">${label}</span><b>${item.title} · ${kind(item.type)}</b><p>${small.join(" · ")}
      ${item.building && html` <${Building} item=${item} />`}</p>
  </button>`;
}

function Days({ days, todayIso, skipToday }) {
  return days.filter((d) => d.items.length).map((d) => {
    const [title, note] = dayTitle(d.date, todayIso);
    return html`<section key=${d.date}>
      <div class="dh">${title}<span>${note}</span></div>
      ${d.items.map((item) => html`<${Row} key=${item.kind + item.uid} item=${item} todayIso=${todayIso} />`)}
    </section>`;
  });
}

// The lens: «All» and a «Courses» button that opens the list of courses in a card; with a course chosen the button
// names it, and «All» goes back.
function Lenses({ courses, archived = [], active, onPick }) {
  const [open, setOpen] = useState(false);
  const chosen = courses.find((c) => c.key === active) || archived.find((c) => c.key === active);
  const pick = (key) => { setOpen(false); if (key !== (active || null)) onPick(key); };
  return html`<div class="lenses courses">
    <button class="lens" aria-pressed=${!active} onClick=${() => pick(null)}>${t("all")}</button>
    <button class="lens" aria-pressed=${!!active} aria-haspopup="dialog" onClick=${() => setOpen(true)}>
      ${chosen ? chosen.title : t("courses")}<span class="caret" aria-hidden="true">▾</span></button>
    ${open && html`<div class="scrim" onClick=${() => setOpen(false)}></div>
      <section class="sheet" role="dialog" aria-label=${t("courses")}><div>
        <div class="grab" aria-hidden="true"></div>
        <h1>${t("courses")}</h1>
        <div class="box list">
          <button class="row pick" aria-current=${!active} onClick=${() => pick(null)}>
            <b>${t("allCourses")}</b>${!active && icon(ICONS.check, 18)}</button>
          ${courses.map((c) => html`<button key=${c.key} class="row pick" aria-current=${active === c.key}
            onClick=${() => pick(c.key)}><span><b>${c.title}</b>${c.key !== c.title && html`<div class="mut small">${c.key}</div>`}</span>
            ${active === c.key && icon(ICONS.check, 18)}</button>`)}
        </div>
        ${archived.length > 0 && html`<h2>${t("archive")}</h2>
          <div class="box list">${archived.map((c) => html`<button key=${c.key} class="row pick"
            aria-current=${active === c.key} onClick=${() => pick(c.key)}><span><b class="mut">${c.title}</b>
              ${c.key !== c.title && html`<div class="mut small">${c.key}</div>`}</span>
            ${active === c.key && icon(ICONS.check, 18)}</button>`)}</div>`}
      </div></section>`}
  </div>`;
}

// The status dot of «Machine»: green when all works, red when something needs attention, grey while there is no
// answer from infomaster (no connection, or not yet loaded) — then nothing is known about the machine.
export function MachineDot({ data, error }) {
  const state = error || !data ? "off" : data.problems ? "bad" : "ok";
  const label = state === "off" ? t(error ? "machineOff" : "machineWait")
    : state === "bad" ? t("machineBad", { n: data.problems }) : t("machineOk");
  return html`<a class="rb navbtn" href="#/machine" aria-label=${label} title=${label}><span class=${"dot " + state}></span></a>`;
}

export function Bar({ view, course }) {
  return html`<div class="bar"><div>
    <div class="views" role="tablist" aria-label="View">
      <button role="tab" aria-selected=${view === "list"} onClick=${() => go(course ? "/course" : "/", { key: course })}>
        ${t("list")}</button>
      <button role="tab" aria-selected=${view === "week"} onClick=${() => go("/week", { course })}>
        ${t("weekView")}</button>
      <button role="tab" aria-selected=${view === "news"} onClick=${() => go("/news", { course })}>
        ${t("newsView")}</button>
    </div>
    <a class="plus" href=${course ? "#/add?course=" + encodeURIComponent(course) : "#/add"} aria-label=${t("add")}>${icon(ICONS.plus, 26)}</a>
  </div></div>`;
}

// --- the feed and a course's lens ----------------------------------------------------------------------------

const PUSH_HINT = "infomaster.pushHint";  // «Not now» on the feed's offer of notifications, for this browser

function PushHint() {
  const [shown, setShown] = useState(() => {
    try { return localStorage.getItem(PUSH_HINT) !== "no"; } catch { return true; }
  });
  if (!shown || !("PushManager" in window) || (isIos() && !standalone())) return null;
  const later = () => {
    try { localStorage.setItem(PUSH_HINT, "no"); } catch { /* private mode: it shows again next time */ }
    setShown(false);
  };
  return html`<div class="box stack" style="gap:10px">
    <span class="note">${t("pushHint")}</span>
    <div class="acts"><a class="sec" href="#/machine/push">${t("turnOn")}</a>
      <button class="sec" onClick=${later}>${t("notNow")}</button></div>
  </div>`;
}

export function Feed({ course, push, onOut }) {
  const { data, error } = useLoad("/feed" + (course ? "?course=" + encodeURIComponent(course) : ""), onOut);
  const info = useLoad(course ? "/course?key=" + encodeURIComponent(course) : null, onOut).data;
  const pick = (key) => go(key ? "/course" : "/", { key });
  const { weekday, day: date } = today(data && data.today);
  const header = course
    ? html`<div><div class="kicker">${t("course")}</div><h1>${(info && info.title) || course}</h1></div>`
    : html`<div><div class="kicker">${weekday}${data ? ` · ${hm(data.now)}` : ""}</div>
        <h1>${date}</h1></div>`;
  return html`<main class="screen wide">
    <header class="top">
      ${header}
      ${!course && html`<a class="rb navbtn" href="#/find" aria-label=${t("findTitle")} title=${t("findTitle")}>
        ${icon(ICONS.search)}</a>`}
      <a class="rb navbtn" href="#/shelf" aria-label=${t("shelves")}>${icon(ICONS.shelf)}
        ${data && data.inbox > 0 && html`<span class="count">${data.inbox}</span>`}</a>
      <${MachineDot} data=${data} error=${error} />
    </header>
    ${data && html`<${Lenses} courses=${data.courses} archived=${data.archived} active=${course} onPick=${pick} />`}
    <div class="err" role="alert">${error}</div>
    ${data && html`<div class="feed">
      <div class="side">
      ${!course && isIos() && !standalone() && html`<div class="hint">${t("installIos")}</div>`}
      ${!course && push === false && html`<${PushHint} />`}
      ${course && info && info.key && html`<${CourseHead} info=${info} todayIso=${data.today} />`}
      ${data.check.length > 0 && html`<${CheckBox} items=${data.check} course=${course} />`}
      ${!course && data.current && html`<${NowCard} item=${data.current} now=${data.now} />`}
      ${data.overdue.length > 0 && html`<section class="overdue">
        <div class="lab" style="color:var(--rev-fg)">${t("overdue")} · ${data.overdue.length}</div>
        ${data.overdue.map((item) => html`<${Row} key=${item.uid} item=${item} todayIso=${data.today} />`)}
      </section>`}
      </div>
      <div class="main">
      ${course && html`<h2>${t("ahead")}</h2>`}
      <${Days} days=${data.days} todayIso=${data.today} />
      ${!data.days.some((d) => d.items.length) && !data.overdue.length &&
        html`<div class="empty">${t("nothingAhead")}</div>`}
      </div>
    </div>`}
    <${Bar} view="list" course=${course} />
  </main>`;
}

// A course's lens on top of its feed: the average and the next class, and its four shelves; each opens its own
// screen (the shelves' screens, and the knowledge base and the grades in shelves.js).
function CourseHead({ info, todayIso }) {
  const g = info.grades, n = info.next;
  const open = (name) => go("/" + name, { course: info.key });
  const shelf = (name, title, note, badge) => html`<button class="shelf" onClick=${() => open(name)}>
    <b>${title}${badge ? html`<span class="count">${badge}</span>` : ""}</b><span>${note}</span></button>`;
  return html`<div class="stack">
    ${info.archived && html`<div class="hint">${t("inArchive")}</div>`}
    <div class="stats">
      <button class="stat dark" onClick=${() => open("grades")}>
        ${g.now ? html`<span class="lab">${t("gradeNow")} · ${g.now.name}</span>
          <big>${typeof g.now.value === "number" ? String(Math.round(g.now.value * 100) / 100).replace(".", getDecimal())
            : g.now.value ?? "—"}</big>
          <small>${[g.average !== null && `${t("byCourse")} ${String(g.average).replace(".", getDecimal())}`,
            g.new && t("newN", { n: g.new })].filter(Boolean).join(" · ")}</small>`
        : html`<span class="lab">${t("byCourse")}</span>
        <big>${g.average === null ? "—" : String(g.average).replace(".", getDecimal())}<small> / 10</small></big>
        <small>${g.count ? t("worksN", { n: g.count }) + (g.new ? " · " + t("newN", { n: g.new }) : "")
          : t("noGrades")}</small>${g.no_formula && html`<small>${t("noFormula")}</small>`}`}
      </button>
      ${n ? html`<button class="stat" onClick=${() => openItem(n)}>
        <span class="lab">${t("nextClass")}</span>
        <em>${capital(day(n.start, { weekday: "short", day: "numeric" }))}, ${hm(n.start)}</em>
          <small>${[kind(n.type), placeOf(n), n.building, n.due.length && `${t("handIn")}: ${n.due.map((d) => d.title)
            .join(", ")}`].filter(Boolean).join(" · ")}</small>
      </button>` : html`<div class="stat"><span class="lab">${t("nextClass")}</span>
        <small>${t("noNext")}</small></div>`}
    </div>
    <h2>${t("shelves")}</h2>
    <div class="shelves">
      ${shelf("docs", t("knowledge"), t("docsN", { n: info.documents.length }))}
      ${shelf("sheets", t("sheets"), t("sheetsN", { n: info.sheets.count }))}
      ${shelf("grades", t("grades"), g.count ? t("worksN", { n: g.count }) : t("noGrades"), g.new)}
      ${shelf("raw", t("raw"), t("rawN", { n: info.materials.count }), info.materials.new)}
    </div>
    ${info.teachers && info.teachers.length > 0 && html`<section class="stack" style="gap:8px">
      <h2>${t("teachers")}</h2>
      <div class="box list">${info.teachers.map((p) => html`<${TeacherRow} key=${p.email || p.name} teacher=${p} />`)}</div>
    </section>`}
    <${ArchiveButton} info=${info} />
  </div>`;
}

// «To the archive» (D91): the course leaves the feed, the week, the lists, the shelves and the pushes, and stays
// here and in the courses' card under «Archive»; «Back from the archive» undoes it, as the toast does.
function ArchiveButton({ info }) {
  const { busy, error, run } = useAct();
  const flip = () => run(async () => {
    const answer = await api("POST", "/course/archive", { key: info.key, archived: !info.archived });
    changed();
    toast(t(info.archived ? "unarchived" : "archived"), answer.change.undo ? answer.change.id : null);
  });
  return html`<div class="stack" style="gap:6px">
    <div class="err" role="alert">${error}</div>
    <button class="sec" style="align-self:flex-start" disabled=${busy} onClick=${flip}>
      ${icon(ICONS.archive, 18)}${t(info.archived ? "fromArchive" : "toArchive")}</button>
  </div>`;
}

export const getDecimal = () => (document.documentElement.lang === "ru" ? "," : ".");

// --- the week ------------------------------------------------------------------------------------------------

const PPM = 0.62;       // pixels a minute in the week's grid
const PPM_WIDE = 0.95;  // on an iPad or a laptop (D111), where the classes' names get room

// lanes places a day's classes that overlap side by side: uid → {lane, of}, `of` the lanes of its group of classes
// that overlap one another.
export function lanes(classes) {
  const placed = {};
  const sorted = [...classes].sort((a, b) => minutes(a.start) - minutes(b.start) || minutes(b.end) - minutes(a.end));
  let group = [], ends = [], groupEnd = -1;
  const close = () => { for (const c of group) placed[c.uid].of = ends.length; group = []; ends = []; };
  for (const c of sorted) {
    const from = minutes(c.start), to = Math.max(minutes(c.end), from + 1);
    if (from >= groupEnd) close();
    let lane = ends.findIndex((end) => end <= from);
    if (lane < 0) { lane = ends.length; ends.push(to); } else ends[lane] = to;
    placed[c.uid] = { lane, of: 1 };
    group.push(c);
    groupEnd = Math.max(groupEnd, to);
  }
  close();
  return placed;
}

export function Week({ start, course, onOut }) {
  const query = new URLSearchParams(Object.entries({ start, course }).filter(([, v]) => v)).toString();
  const { data, error } = useLoad("/week" + (query ? "?" + query : ""), onOut);
  const [opened, setOpened] = useState(null);  // the date of a day whose deadlines are listed
  const ppm = useMedia(WIDE) ? PPM_WIDE : PPM;
  const shift = (n) => {
    const monday = new Date(data.start + "T12:00:00");
    monday.setDate(monday.getDate() + 7 * n);
    go("/week", { start: monday.toISOString().slice(0, 10), course });
  };
  if (!data) {  // loading, or failed: the views bar stays, so the owner is never stuck here
    return html`<main class="screen wide">
      <header class="top"><div><div class="kicker">${t("weekView")}</div><h1>…</h1></div></header>
      <div class="err" role="alert">${error}</div>
      <${Bar} view="week" course=${course} />
    </main>`;
  }
  const openedDay = opened && data.days.find((d) => d.date === opened);
  const thisWeek = data.days.some((d) => d.date === data.today);
  const classes = data.days.flatMap((d) => d.items.filter((i) => i.kind === "class" && !i.all_day));
  const first = Math.min(9 * 60, ...classes.map((c) => minutes(c.start)));
  const last = Math.max(18 * 60, ...classes.map((c) => minutes(c.end)));
  const top = Math.floor(first / 60) * 60;
  const height = (Math.ceil(last / 60) * 60 - top) * ppm;
  const starts = [...new Set(classes.map((c) => c.start.slice(11, 16)))].sort();
  const sunday = data.days[6].date;
  const range = `${day(data.start, { day: "numeric" })} – ${day(sunday, { day: "numeric", month: "long" })}`;
  return html`<main class="screen wide">
    <header class="top">
      <div><div class="kicker">${thisWeek ? t("thisWeek") : html`<button class="linkish"
          onClick=${() => go("/week", { course })}>${t("backToThisWeek")}</button>`}</div>
        <h1>${range}</h1></div>
      <button class="rb" aria-label=${t("prevWeek")} onClick=${() => shift(-1)}>${icon(ICONS.back)}</button>
      <button class="rb" aria-label=${t("nextWeek")} onClick=${() => shift(1)}>${icon(ICONS.next)}</button>
    </header>
    <${Lenses} courses=${data.courses} archived=${data.archived} active=${course}
      onPick=${(key) => go("/week", { start: data.start, course: key })} />
    <div class="err" role="alert">${error}</div>
    <div class="wk">
      <div class="wk-head"><span></span>${data.days.map((d) => html`<div key=${d.date}
        class=${d.date === data.today ? "today" : ""}>${day(d.date, { weekday: "short" })}
        <b>${Number(d.date.slice(8))}</b></div>`)}</div>
      <div class="wk-due"><span title=${t("deadlinesShort")} aria-label=${t("deadlinesShort")}>${mark("Deadline", 14)}</span>${data.days.map((d) => {
        const due = d.items.filter((i) => i.kind === "deadline");
        return html`<div key=${d.date}>${due.length > 0 && html`<button class=${d.date < data.today ? "past" : ""}
          onClick=${() => (due.length === 1 ? openItem(due[0]) : setOpened(d.date))}>
          <span class="k kd" style="width:6px;height:6px"></span>${due.length}</button>`}</div>`;
      })}</div>
      <div class="wk-grid" style=${{ height: height + "px" }}>
        ${starts.map((s) => html`<span key=${s} class="wk-time" style=${{ top: (clock(s) - top) * ppm + "px" }}>${s}</span>
          <div class="wk-line" style=${{ top: (clock(s) - top) * ppm + "px" }}></div>`)}
        <span></span>
        ${data.days.map((d) => {
          const ofDay = d.items.filter((i) => i.kind === "class" && !i.all_day);
          const placed = lanes(ofDay);
          return html`<div key=${d.date} class=${"wk-col" + (d.date === data.today ? " today" : "")}>
          ${ofDay.map((c) => html`<button key=${c.uid}
            class=${"wk-class" + (c.past ? " past" : "") + (c.due.length ? " hand" : "") + (c.cancelled ? " cancelled" : "")
              + (c.building ? " far" : "")}
            style=${{ top: (minutes(c.start) - top) * ppm + 1 + "px",
                      height: Math.max(22, (minutes(c.end) - minutes(c.start)) * ppm - 2) + "px",
                      ...(placed[c.uid].of > 1 && { left: `calc(${placed[c.uid].lane * 100 / placed[c.uid].of}% + 1px)`,
                        right: "auto", width: `calc(${100 / placed[c.uid].of}% - 2px)` }) }}
            title=${c.title} onClick=${() => openItem(c)}>
            <b>${c.course || c.title}</b><span>${kind(c.type)}</span>${c.building && html`<i>${c.building}</i>`}
            </button>`)}
          ${d.date === data.today && minutes(data.now) >= top && minutes(data.now) <= top + height / ppm &&
            html`<div class="wk-now" style=${{ top: (minutes(data.now) - top) * ppm + "px" }}></div>`}
        </div>`;
        })}
      </div>
    </div>
    ${openedDay && html`<div class="scrim" onClick=${() => setOpened(null)}></div>
      <section class="sheet" role="dialog"><div>
        <div class="grab"></div>
        <h2>${capital(day(openedDay.date, { weekday: "long", day: "numeric", month: "long" }))}</h2>
        <div>${openedDay.items.filter((i) => i.kind === "deadline").map((i) => html`<${Row} key=${i.uid} item=${i} />`)}</div>
        <button class="sec wide" onClick=${() => setOpened(null)}>${t("close")}</button>
      </div></section>`}
    <${Bar} view="week" course=${course} />
  </main>`;
}

// --- an item's card ------------------------------------------------------------------------------------------

export function Card({ kind: what, uid, onClose, onOut }) {
  const { data, error } = useLoad(`/${what === "d" ? "deadline" : "class"}?uid=${encodeURIComponent(uid)}`, onOut);
  return html`<div class="scrim" onClick=${onClose}></div>
    <section class="sheet" role="dialog" aria-label=${data ? data.title : ""}><div>
      <div class="grab" aria-hidden="true"></div>
      <div class="err" role="alert">${error}</div>
      ${data && (what === "d" ? html`<${DeadlineCard} d=${data} onClose=${onClose} />` : html`<${ClassCard} c=${data} onClose=${onClose} />`)}
      <button class="sec wide" onClick=${onClose}>${t("close")}</button>
    </div></section>`;
}

// Run a change; its error stays on the screen, and `after` runs once it is done.
export function useAct(after) {
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState("");
  const run = async (job) => {
    setBusy(true); setError("");
    try { await job(); if (after) after(); } catch (e) { setError(e.message); } finally { setBusy(false); }
  };
  return { busy, error, run };
}

function CourseLink({ course, title }) {
  if (!course) return null;
  return html`<button class="sec courselink" style="min-height:40px" onClick=${() => go("/course", { key: course })}>
    <span>${title || course}</span>${icon(ICONS.next, 16)}</button>`;
}

export function Quote({ quote, link, from }) {
  if (!quote && !link) return null;
  return html`<div class="stack" style="gap:8px">
    <span class="lab">${t("from")}</span>
    ${quote && quote.text ? html`<blockquote>${quote.text}</blockquote>`
      : quote && html`<div class="note">${t("messageGone")}</div>`}
    <div style="display:flex;justify-content:space-between;gap:10px;font-size:12px" class="mut">
      <span>${[from, quote && quote.sender, quote && quote.at && day(quote.at, { day: "numeric", month: "short" })]
        .filter(Boolean).join(" · ")}</span>
      ${link && html`<a class="acc" href=${link} target="_blank" rel="noopener">${t("openMessage")}</a>`}
    </div>
  </div>`;
}

function DeadlineActions({ d, onClose }) {
  const [mode, setMode] = useState(null);  // null, "edit" or "twin"
  const { busy, error, run } = useAct();
  const doIt = (action, text, extra = {}) => run(() => act(action, { uid: d.uid, ...extra }, t(text), onClose));
  return html`<div class="stack" style="gap:10px">
    <div class="err" role="alert">${error}</div>
    ${mode === null && html`<div class="acts">
      <button class="btn" disabled=${busy} onClick=${() => doIt("done", d.own ? "deleted" : "markedDone")}>
        ${icon(ICONS.check)}${t("done")}</button>
      ${d.assumed && html`<button class="sec" disabled=${busy} onClick=${() => doIt("confirm", "confirmed")}>
        ${t("dateRight")}</button>`}
      <button class="sec" disabled=${busy} onClick=${() => setMode("edit")}>${icon(ICONS.edit, 18)}${t("edit")}</button>
      <button class="sec" disabled=${busy} onClick=${() => setMode("twin")}>${t("isDuplicate")}</button>
    </div>`}
    ${mode === null && !d.own && html`<button class="sec danger wide" disabled=${busy}
      onClick=${() => doIt("not-mine", "hiddenNotMine")}>${icon(ICONS.cross, 18)}${t("delete")}
      </button>`}
    ${mode === "edit" && html`<${EditForm} d=${d} busy=${busy} onCancel=${() => setMode(null)}
      onSave=${(fields) => doIt("edit", "saved", fields)} />`}
    ${mode === "twin" && html`<div class="box stack" style="gap:6px">
      <div class="note">${t("twinOf")}</div>
      ${d.twins.length ? d.twins.map((x) => html`<button key=${x.uid} class="it" disabled=${busy}
          onClick=${() => doIt("merge", "merged", { keep: x.uid })}>
          ${mark("Deadline")}<span class="ttl"><b>${x.title}</b><small>${[shortDay(x.due), x.course_title,
            x.from].filter(Boolean).join(" · ")}</small></span>${icon(ICONS.merge, 18)}</button>`)
        : html`<div class="note">${t("noTwins")}</div>`}
      <button class="sec wide" onClick=${() => setMode(null)}>${t("cancel")}</button>
    </div>`}
  </div>`;
}

function EditForm({ d, busy, onSave, onCancel }) {
  const [title, setTitle] = useState(d.title);
  const [due, setDue] = useState(d.due);
  const [category, setCategory] = useState(d.category);
  const submit = (event) => {
    event.preventDefault();
    const fields = {};
    if (title.trim() !== d.title) fields.title = title.trim();
    if (due !== d.due) fields.due = due;
    if (category !== d.category) fields.category = category;
    if (Object.keys(fields).length) onSave(fields); else onCancel();
  };
  return html`<form class="box stack" style="gap:10px" onSubmit=${submit}>
    <label class="lab" for="e-title">${t("title")}</label>
    <input id="e-title" class="field" value=${title} maxlength="200" required
           onInput=${(e) => setTitle(e.target.value)} />
    <label class="lab" for="e-due">${t("date")}</label>
    <input id="e-due" class="field" type="date" value=${due} required onInput=${(e) => setDue(e.target.value)} />
    <div class="views" role="radiogroup" style="box-shadow:none;align-self:flex-start">
      ${["study", "personal"].map((c) => html`<button key=${c} type="button" role="radio"
        aria-checked=${category === c} aria-selected=${category === c} onClick=${() => setCategory(c)}>
        ${t(c)}</button>`)}
    </div>
    ${!d.own && html`<div class="note small">${t("editNote")}</div>`}
    <div class="acts">
      <button class="btn" type="submit" disabled=${busy || !title.trim() || !due}>${t("save")}</button>
      <button class="sec" type="button" onClick=${onCancel}>${t("cancel")}</button>
    </div>
  </form>`;
}

const shortDay = (iso) => capital(day(iso, { weekday: "short", day: "numeric", month: "short" }));

// The host of a hand-in link, so the button tells where it leads (D88).
export function hostOf(link) {
  try { return new URL(link).host.replace(/^www\./, ""); } catch { return ""; }
}

function DeadlineCard({ d, onClose }) {
  const when = [capital(day(d.due, { weekday: "short", day: "numeric", month: "long" })),
                d.at_class && `${t("atClass")} ${hm(d.at_class.start)}`].filter(Boolean).join(", ");
  const what = { found: t("found"), moved: t("movedFrom"), hseapp: t("fromHseApp"), own: t("ownAdded") };
  return html`
    <div style="display:flex;justify-content:space-between;align-items:center;gap:10px">
      <span class="lab" style="color:var(--due);display:flex;align-items:center;gap:8px">
        ${mark("Deadline")}${t("deadline")}</span>
      <${CourseLink} course=${d.course} title=${d.course_title} />
    </div>
    <div>
      <h1>${d.title}</h1>
      <div class="when">${when} · ${dueWhen(d.due, todayIso())}</div>
      ${d.assumed && html`<div style="margin-top:8px"><span class="chip">${t("assumed")}</span></div>`}
    </div>
    ${d.submit && html`<a class="sec wide submit" href=${d.submit} target="_blank" rel="noopener noreferrer">
      ${icon(ICONS.link, 18)}${t("submitWork")}<small class="host">${hostOf(d.submit)}</small></a>`}
    ${d.sheet && html`<div class="acts">
      ${d.sheet.pdf && html`<a class="sec" href=${d.sheet.pdf} target="_blank" rel="noopener">
        ${icon(ICONS.sheet, 18)}${t("sheetPdf")}</a>`}
      <button class="sec" onClick=${() => go("/s", { id: d.sheet.id })}>${t("theSheet")}${icon(ICONS.next, 16)}</button>
    </div>`}
    <${Quote} quote=${d.quote} link=${d.link} from=${d.from} />
    ${d.history.length > 0 && html`<div class="stack" style="gap:8px">
      <span class="lab">${t("history")}</span>
      <ol class="history">${d.history.map((h, i) => html`<li key=${i}>
        <span>${h.at ? day(h.at, { day: "numeric", month: "short" }) : "—"}</span>
        <span>${what[h.what] || h.what}${h.what === "moved"
          ? html`: <s class="mut">${day(h.was, { day: "numeric", month: "short" })}</s> → ${day(h.due,
            { day: "numeric", month: "short" })}` : ""}${h.from && h.what !== "hseapp" ? html` · ${h.from}` : ""}</span>
      </li>`)}</ol>
    </div>`}
    <${DeadlineActions} d=${d} onClose=${onClose} />`;
}

function ClassCard({ c, onClose }) {
  const when = c.all_day ? capital(day(c.start, { weekday: "long", day: "numeric", month: "long" }))
    : `${capital(day(c.start, { weekday: "short", day: "numeric", month: "long" }))}, ${hm(c.start)}–${hm(c.end)}`;
  return html`
    <div style="display:flex;justify-content:space-between;align-items:center;gap:10px">
      <span class="lab" style="display:flex;align-items:center;gap:8px">${mark(c.type)}${kind(c.type)}${c.cancelled ? " · " + t("cancelledClass") : ""}</span>
      <${CourseLink} course=${c.course} title=${c.course_title} />
    </div>
    <div>
      <h1>${c.cancelled ? html`<s>${c.title}</s>` : c.title}</h1>
      <div class="when cls">${when}</div>
      ${c.place && html`<div class="mut" style="margin-top:4px">${c.online
        ? html`<a class="acc" href=${c.place} target="_blank" rel="noopener">${t("online")}</a>` : c.place}
        ${c.building && html` <${Building} item=${c} />`}</div>`}
    </div>
    ${c.notes.length > 0 && html`<div class="note">${c.notes.join(" · ")}</div>`}
    ${c.due.length > 0 && html`<div class="stack" style="gap:4px"><span class="lab">${t("handedHere")}</span>
      ${c.due.map((d) => html`<button key=${d.uid} class="it" onClick=${() => go("/d", { uid: d.uid })}>
        ${mark("Deadline")}<span class="ttl"><b>${d.title}</b></span></button>`)}</div>`}
    <${Quote} quote=${c.quote} link=${c.link} from=${c.origin} />
    ${c.materials > 0 && (c.course ? html`<button class="sec wide" onClick=${() => go("/raw", { course: c.course })}>
        ${icon(ICONS.shelf, 18)}${t("materialsN", { n: c.materials })}</button>`
      : html`<div class="note">${t("materialsN", { n: c.materials })}</div>`)}
    <${EntryFix} c=${c} onClose=${onClose} />`;
}

export const todayIso = moscowToday;

// --- the «Check» queue ---------------------------------------------------------------------------------------

function question(q) {
  if (q.kind === "duplicate") return t("sameQ", { a: q.items[0].title, b: q.items[1].title });
  if (q.kind === "assumed") return t("assumedQ", { title: q.item.title });
  return t("courseQ", { title: q.item.title });
}

// The feed's box: how many questions, the first two with their quick answer (all of them once unfolded); a tap on
// a question opens the queue at it.
function CheckBox({ items, course }) {
  const { busy, error, run } = useAct();
  const [all, setAll] = useState(false);
  const shown = all ? items : items.slice(0, 2);
  const quick = (q) => {
    if (q.kind === "duplicate") {
      const drop = q.items.find((x) => x.uid !== q.keep);
      return [t("merge"), () => run(() => act("merge", { uid: drop.uid, keep: q.keep }, t("merged")))];
    }
    if (q.kind === "assumed") return [t("right"), () => run(() => act("confirm", { uid: q.item.uid }, t("confirmed")))];
    return [t("choose"), () => go("/check", { id: q.id, course })];
  };
  return html`<section class="check">
    <div class="lab">${t("checkPlease")} · ${items.length}</div>
    ${shown.map((q) => {
      const [label, answer] = quick(q);
      return html`<div class="cq" key=${q.id}>
        <button class="cq-text" onClick=${() => go("/check", { id: q.id, course })}>${question(q)}</button>
        <button class="sec" disabled=${busy} onClick=${answer}>${label}</button>
      </div>`;
    })}
    ${items.length > 2 && html`<button class="acc cq-more" aria-expanded=${String(all)} onClick=${() => setAll(!all)}>
      ${all ? t("fewer") : t("moreN", { n: items.length - 2 })}</button>`}
    <div class="err" role="alert">${error}</div>
  </section>`;
}

export function CheckQueue({ start, course, onClose, onOut }) {
  const { data, error } = useLoad("/check" + (course ? "?course=" + encodeURIComponent(course) : ""), onOut);
  const [later, setLater] = useState([]);  // put off for this visit
  const [first, setFirst] = useState(start);
  const { busy, error: failed, run } = useAct();
  if (!data) {
    return html`<div class="scrim" onClick=${onClose}></div><section class="sheet" role="dialog"><div>
      <div class="grab" aria-hidden="true"></div>
      <div class="err">${error}</div>
      <button class="sec wide" onClick=${onClose}>${t("close")}</button></div></section>`;
  }
  const open = data.items.filter((q) => !later.includes(q.id));
  const at = Math.max(0, open.findIndex((q) => q.id === first));
  const q = open[at];
  const next = () => setFirst(open[at + 1] ? open[at + 1].id : null);
  const answer = (action, data, text) => run(async () => { await act(action, data, t(text)); next(); });
  const aside = () => run(async () => {
    const answered = await api("POST", "/check/put-aside", { id: q.id });
    next();
    changed();
    toast(t("putAside"), answered.change.id);
  });
  return html`<div class="scrim" onClick=${onClose}></div>
    <section class="sheet" role="dialog" aria-label=${t("checkPlease")}><div>
      <div class="grab" aria-hidden="true"></div>
      ${q ? html`<span class="lab">${t("checkOf", { i: at + 1, n: open.length })}</span>
        ${q.kind === "duplicate" && html`<${SameQuestion} q=${q} busy=${busy}
          onMerge=${(keep) => answer("merge", { uid: q.items.find((x) => x.uid !== keep).uid, keep }, "merged")}
          onDifferent=${aside} />`}
        ${q.kind === "assumed" && html`<${AssumedQuestion} q=${q} busy=${busy}
          onRight=${() => answer("confirm", { uid: q.item.uid }, "confirmed")}
          onDate=${(due) => answer("edit", { uid: q.item.uid, due }, "saved")} />`}
        ${q.kind === "course" && html`<${CourseQuestion} q=${q} courses=${data.courses} busy=${busy}
          onPick=${(key) => answer("course", { uid: q.item.uid, course: key }, "courseSet")} onOutside=${aside} />`}
        <div class="err" role="alert">${failed || error}</div>
        <button class="sec wide" disabled=${busy} onClick=${() => { setLater([...later, q.id]); next(); }}>
          ${t("laterDecide")}</button>`
      : html`<h1>${later.length ? t("checkLater") : t("allChecked")}</h1>
        <button class="sec wide" onClick=${onClose}>${t("close")}</button>`}
    </div></section>`;
}

// A deadline in a question, and under it a way to its own card: where it came from, the message, the course (D123).
function Choice(props) {
  return html`<div class="stack" style="gap:6px"><${ChoiceBody} ...${props} />
    <a class="sec sm" href=${"#/d?uid=" + encodeURIComponent(props.d.uid)}>${t("whatIsIt")}</a></div>`;
}

function ChoiceBody({ d, kept, onPick }) {
  const Tag = onPick ? "button" : "div";
  return html`<${Tag} class=${"choice" + (kept ? " kept" : "")} onClick=${onPick}
      type=${onPick ? "button" : undefined} aria-pressed=${onPick ? String(!!kept) : undefined}>
    <b>${d.title}</b>
    <small>${[d.from, d.course_title].filter(Boolean).join(" · ")}</small>
    <span class="when">${shortDay(d.due)}${d.at_class ? `, ${t("atClass")} ${hm(d.at_class.start)}` : ""}</span>
    ${d.assumed && html`<span><span class="chip">${t("assumed")}</span></span>`}
  </${Tag}>`;
}

// The deadline that stays is the server's guess at first (a real date, the more reliable source); a tap on the
// other card keeps that one instead.
function SameQuestion({ q, busy, onMerge, onDifferent }) {
  const [kept, setKept] = useState(q.keep);
  useEffect(() => setKept(q.keep), [q.id]);
  const keep = q.items.find((x) => x.uid === kept) || q.items[0];
  return html`<h1>${t("sameTitle")}</h1>
    <div class="note">${t("sameText", { course: keep.course_title || q.course })}</div>
    <div class="pair">${q.items.map((d) => html`<${Choice} key=${d.uid} d=${d} kept=${d.uid === keep.uid}
      onPick=${busy ? undefined : () => setKept(d.uid)} />`)}</div>
    <div class="box"><span class="lab">${t("stays")}</span>
      <div><b>${keep.title}</b> · ${shortDay(keep.due)}${keep.from ? ` · ${keep.from}` : ""}</div></div>
    <div class="acts">
      <button class="btn" disabled=${busy} onClick=${() => onMerge(keep.uid)}>${icon(ICONS.merge)}${t("merge")}</button>
      <button class="sec" disabled=${busy} onClick=${onDifferent}>${t("different")}</button>
    </div>`;
}

function AssumedQuestion({ q, busy, onRight, onDate }) {
  const [due, setDue] = useState(null);
  return html`<h1>${t("assumedTitle")}</h1>
    <div class="note">${t("assumedText")}</div>
    <${Choice} d=${q.item} />
    ${due === null ? html`<div class="acts">
        <button class="btn" disabled=${busy} onClick=${onRight}>${icon(ICONS.check)}${t("right")}</button>
        <button class="sec" disabled=${busy} onClick=${() => setDue(q.item.due)}>${t("otherDate")}</button>
      </div>`
      : html`<form class="acts" onSubmit=${(e) => { e.preventDefault(); if (due === q.item.due) onRight(); else onDate(due); }}>
        <input class="field" type="date" value=${due} required onInput=${(e) => setDue(e.target.value)} />
        <button class="btn" type="submit" disabled=${busy || !due}>${t("save")}</button>
        <button class="sec" type="button" onClick=${() => setDue(null)}>${t("cancel")}</button>
      </form>`}`;
}

function CourseQuestion({ q, courses, busy, onPick, onOutside }) {
  return html`<h1>${t("courseTitle")}</h1>
    <div class="note">${t("courseText")}</div>
    <${Choice} d=${q.item} />
    <div class="picks">${courses.map((c) => html`<button key=${c.key} class="lens" disabled=${busy} title=${c.title}
      onClick=${() => onPick(c.key)}>${c.title}</button>`)}</div>
    <button class="sec wide" disabled=${busy} onClick=${onOutside}>${t("outside")}</button>`;
}
