// The sidebar of an iPad on its side and a laptop (D112, D124): «Add», then the four sections of the phone's bar at the
// bottom (nav.js), with the courses under «Courses» so that one is a tap away.
import { Fragment } from "preact";
import { ICONS, html, icon } from "./common.js";
import { t } from "./i18n.js";
import { SECTIONS, machineLabel, machineState, sectionOf } from "./nav.js";

export function Sidebar({ at, data, error }) {
  const on = sectionOf(at);
  const course = at.path === "/course" ? at.params.get("key") : at.params.get("course");
  const state = machineState(data, error);
  const current = (yes) => (yes ? "page" : undefined);
  const courseLink = (c, dim) => html`<a key=${c.key} class=${"side-link side-course" + (dim ? " dim" : "")}
    href=${"#/course?key=" + encodeURIComponent(c.key)} aria-current=${current(course === c.key)} title=${c.title}>
    <span>${c.title}</span></a>`;
  return html`<nav class="sidebar" aria-label=${t("menu")}>
    <a class="side-brand" href="#/"><img src="/web/static/icons/icon.svg" alt="" /><span>infomaster</span></a>
    <a class="btn side-add" href=${course ? "#/add?course=" + encodeURIComponent(course) : "#/add"}>
      ${icon(ICONS.plus, 20)}${t("add")}</a>
    <div class="side-group">
      ${SECTIONS.map((s) => html`<${Fragment} key=${s.id}>
        <a class="side-link" href=${s.href} aria-current=${current(on === s.id && !(s.id === "courses" && course))}>
          ${icon(s.icon, 18)}<span>${t(s.label)}</span>
          ${s.id === "more" && (state === "bad" || error) && html`<span class=${"dot " + state} role="img"
            title=${machineLabel(data, error)} aria-label=${machineLabel(data, error)}></span>`}</a>
        ${s.id === "courses" && data && html`<div class="side-sub">
          ${data.courses.map((c) => courseLink(c))}
          ${data.archived && data.archived.length > 0 && html`<details class="side-archive"
              open=${data.archived.some((c) => c.key === course)}>
            <summary class="side-link side-course"><span>${t("archive")}</span></summary>
            ${data.archived.map((c) => courseLink(c, true))}
          </details>`}
        </div>`}
      <//>`)}
    </div>
  </nav>`;
}
