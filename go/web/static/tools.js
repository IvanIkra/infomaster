// infomaster's own tools (D114, D121): the search of people, groups and rooms, the free rooms, the owner's teachers, the
// favourites and the work handed in, as the sidebar of an iPad on its side and a laptop lists them (side.js). On a
// phone the header's magnifier opens the search screen, which holds them all (find.js).
import { ICONS } from "./common.js";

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
