// infomaster's own tools (D114): the search of people, groups and rooms, the free rooms, the owner's teachers and the
// favourites. One list for both places that show them: the dropdown behind the header's button on a phone, and the
// sidebar of an iPad on its side and a laptop (side.js).
import { useEffect, useRef, useState } from "preact/hooks";
import { ICONS, html, icon } from "./common.js";
import { t } from "./i18n.js";

// `show` in a href names the section of the search screen the entry opens on (find.js); none: the search itself.
export const TOOLS = [
  { id: "search", href: "#/find", icon: ICONS.search, label: "search" },
  { id: "rooms", href: "#/rooms", icon: ICONS.door, label: "freeRooms" },
  { id: "teachers", href: "#/find?show=teachers", icon: ICONS.teacher, label: "myTeachers" },
  { id: "favourites", href: "#/find?show=favourites", icon: ICONS.star, label: "favourites" },
  { id: "handed", href: "#/handed-in", icon: ICONS.check, label: "handedIn" }, // D113
];

// Which tool is on screen at `at` ({path, params}), if any.
export function toolAt(at) {
  if (at.path === "/rooms") return "rooms";
  if (at.path === "/handed-in") return "handed";
  if (at.path.startsWith("/find")) {
    const show = at.path === "/find" && at.params.get("show");
    return show === "teachers" || show === "favourites" ? show : "search";
  }
  return null;
}

// A button in the header and the list under it: a disclosure, not an ARIA menu, so the links are reached by Tab and
// read as links. It closes on a tap outside, on Esc (the focus returns to the button), when the focus leaves it and
// when the route changes.
export function ToolsMenu() {
  const [open, setOpen] = useState(false);
  const box = useRef(null);
  const button = useRef(null);
  useEffect(() => {
    if (!open) return undefined;
    const close = () => setOpen(false);
    const away = (e) => { if (box.current && !box.current.contains(e.target)) close(); };
    const key = (e) => {
      if (e.key !== "Escape") return;
      e.preventDefault();  // the card's Esc (app.js) leaves it alone
      close();
      if (button.current) button.current.focus();
    };
    document.addEventListener("pointerdown", away);
    document.addEventListener("keydown", key, true);
    window.addEventListener("hashchange", close);
    return () => {
      document.removeEventListener("pointerdown", away);
      document.removeEventListener("keydown", key, true);
      window.removeEventListener("hashchange", close);
    };
  }, [open]);
  const leave = (e) => { if (e.relatedTarget && box.current && !box.current.contains(e.relatedTarget)) setOpen(false); };
  return html`<div class="tools" ref=${box} onFocusOut=${leave}>
    <button class="rb navbtn" ref=${button} aria-expanded=${open} aria-controls="tools-list" aria-label=${t("tools")}
      title=${t("tools")} onClick=${() => setOpen(!open)}>${icon(ICONS.tools)}</button>
    <nav class="tools-list" id="tools-list" aria-label=${t("tools")} hidden=${!open}>
      ${TOOLS.map((tool) => html`<a key=${tool.id} href=${tool.href} onClick=${() => setOpen(false)}>
        ${icon(tool.icon, 20)}<span>${t(tool.label)}</span></a>`)}
    </nav>
  </div>`;
}
