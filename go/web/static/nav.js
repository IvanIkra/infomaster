// The app's four sections (D124): Home (the feed and what needs the owner), Courses (each course with everything of
// it), Search (people, groups, rooms) and More (news, what was handed in or hidden, the journal, and «Machine»). On a
// phone they are the bar at the bottom; on an iPad on its side or a laptop, the sidebar (side.js).
import { ICONS, html, icon } from "./common.js";
import { t } from "./i18n.js";

export const SECTIONS = [
  { id: "home", href: "#/", icon: ICONS.home, label: "home" },
  { id: "courses", href: "#/courses", icon: ICONS.shelf, label: "courses" },
  { id: "find", href: "#/find", icon: ICONS.search, label: "search" },
  { id: "more", href: "#/more", icon: ICONS.more, label: "more" },
];

// sectionOf is the section a screen belongs to; at is the screen under a card when a card is open.
export function sectionOf(at) {
  const path = at.path, course = at.params.get("course");
  if (path === "/courses" || path === "/shelf" || path === "/course" || path === "/sheets" || path === "/docs"
    || path === "/raw" || path === "/grades" || (path === "/week" && course)) return "courses";
  if (path.startsWith("/find") || path === "/rooms") return "find";
  if (path === "/more" || path.startsWith("/machine") || path === "/handed-in" || path === "/news") return "more";
  return "home";
}

// The status of «Machine» on «More»: red when something needs the owner, grey while infomaster does not answer.
export function machineState(data, error) {
  return error || !data ? "off" : data.problems ? "bad" : "ok";
}

// What the dot says to a screen reader and on hover.
export function machineLabel(data, error) {
  const state = machineState(data, error);
  return state === "off" ? t(error ? "machineOff" : "machineWait")
    : state === "bad" ? t("machineBad", { n: data.problems }) : t("machineOk");
}

export function TabBar({ at, data, error }) {
  const on = sectionOf(at);
  const state = machineState(data, error);
  return html`<nav class="tabbar" aria-label=${t("menu")}><div>
    ${SECTIONS.map((s) => html`<a key=${s.id} href=${s.href} aria-current=${on === s.id ? "page" : undefined}>
      <span class="tab-ic">${icon(s.icon, 22)}${s.id === "more" && (state === "bad" || error) && html`<span
        class=${"dot " + state} title=${machineLabel(data, error)} role="img" aria-label=${machineLabel(data, error)}></span>`}</span>
      <span>${t(s.label)}</span></a>`)}
  </div></nav>`;
}
