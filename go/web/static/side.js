// The sidebar of an iPad on its side and a laptop (D112): the views, the courses, the search, the shelves, «Machine»
// and «Add» on the left, in place of the views bar, the courses' chips and the header's buttons of the phone.
import { ICONS, html, icon } from "./common.js";
import { t } from "./i18n.js";
import { useLoad } from "./screens.js";
import { TOOLS, toolAt } from "./tools.js";

const hash = (path, params = {}) => {
  const query = new URLSearchParams(Object.entries(params).filter(([, v]) => v)).toString();
  return "#" + path + (query ? "?" + query : "");
};

// where is the view and the course of the screen at `at` (a card's: the screen under it).
function where(at) {
  const p = at.params, path = at.path;
  if (path === "/" || path === "/course") return { view: "list", course: p.get("key") };
  if (path === "/week") return { view: "week", course: p.get("course"), start: p.get("start") };
  if (path === "/news") return { view: "news", course: p.get("course") };
  if (path === "/rooms") return { view: "rooms" };
  if (path.startsWith("/find")) return { view: "find" };
  if (path.startsWith("/machine")) return { view: "machine" };
  return { view: "shelf", course: p.get("course") };  // the shelves and their lists
}

// A course in the view on screen: the list shows its lens, the week and the news keep their own.
function courseHash(view, key, start) {
  if (view === "week") return hash("/week", { start, course: key });
  if (view === "news") return hash("/news", { course: key });
  return key ? hash("/course", { key }) : "#/";
}

export function Sidebar({ at, onOut }) {
  const { data, error } = useLoad("/feed", onOut);
  const { view, course, start } = where(at);
  const viewOfCourse = view === "week" || view === "news" ? view : "list";
  const state = error || !data ? "off" : data.problems ? "bad" : "ok";
  const current = (on) => (on ? "page" : undefined);
  const link = (href, ic, label, on, aside) => html`<a class="side-link" href=${href} aria-current=${current(on)}>
    ${icon(ic, 18)}<span>${label}</span>${aside}</a>`;
  const courseLink = (c, dim) => html`<a key=${c.key} class=${"side-link side-course" + (dim ? " dim" : "")}
    href=${courseHash(viewOfCourse, c.key, start)} aria-current=${current(course === c.key)} title=${c.title}>
    <span>${c.title}</span></a>`;
  return html`<nav class="sidebar" aria-label=${t("menu")}>
    <a class="side-brand" href="#/"><img src="/web/static/icons/icon.svg" alt="" /><span>infomaster</span></a>
    <a class="btn side-add" href=${course ? hash("/add", { course }) : "#/add"}>${icon(ICONS.plus, 20)}${t("add")}</a>
    <div class="side-group">
      ${link(course ? hash("/course", { key: course }) : "#/", ICONS.list, t("list"), view === "list")}
      ${link(hash("/week", { course }), ICONS.calendar, t("weekView"), view === "week")}
      ${link(hash("/news", { course }), ICONS.news, t("newsView"), view === "news")}
    </div>
    ${data && html`<div class="side-group">
      <div class="lab">${t("courses")}</div>
      <a class="side-link side-course" href=${courseHash(viewOfCourse, null, start)}
        aria-current=${current(!course && view === viewOfCourse)}><span>${t("allCourses")}</span></a>
      ${data.courses.map((c) => courseLink(c))}
      ${data.archived && data.archived.length > 0 && html`<details class="side-archive"
          open=${data.archived.some((c) => c.key === course)}>
        <summary class="side-link side-course"><span>${t("archive")}</span></summary>
        ${data.archived.map((c) => courseLink(c, true))}
      </details>`}
    </div>`}
    <div class="side-group side-tools">
      ${TOOLS.map((tool) => link(tool.href, tool.icon, t(tool.label), toolAt(at) === tool.id))}
      ${link(data && data.inbox > 0 ? "#/inbox" : "#/shelf", ICONS.shelf, t("shelves"), view === "shelf",
        data && data.inbox > 0 && html`<span class="count">${data.inbox}</span>`)}
      ${link("#/machine", ICONS.machine, t("machine"), view === "machine", html`<span class=${"dot " + state}></span>`)}
    </div>
  </nav>`;
}
