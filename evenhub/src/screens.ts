import {
  ImageContainerProperty,
  ListContainerProperty,
  MenuContainerProperty,
  MenuItemProperty,
  TextContainerProperty,
} from '@evenrealities/even_hub_sdk'
import type { CourseGrades, Deadline, Home, NewsItem, Rooms, Work } from './api'
import { CHART_H, CHART_W, ICON, TILE_ART_H, TILE_ART_W, type IconName } from './art'
import { courseLabel, courseText, dueLine, itemLabel, listOf, newsLabel, roomLabel, tileText } from './format'
import type { Strings } from './i18n'
import { BRIGHT, DIM, H, HEAD_ICON, header, image, list, rightBox, rule, text, TOP, W, type Box } from './ui'

export const MENU_REFRESH = 1
export const MENU_DONE = 2

/** A picture a screen shows: sent to its image container once the page is up (a new container starts empty). */
export type Art =
  | { kind: 'icon'; icon: IconName; lit: boolean }
  | { kind: 'tile'; icon: IconName; lit: boolean }
  | { kind: 'bars'; works: Work[] }
export interface Picture {
  id: number
  name: string
  art: Art
}

/** What a screen is, before the SDK's classes wrap it, and the pictures to send to it after. */
export interface PageSpec {
  containerTotalNum: number
  listObject?: ListContainerProperty[]
  textObject?: TextContainerProperty[]
  imageObject?: ImageContainerProperty[]
  menuObject: MenuContainerProperty
  pictures: Picture[]
}

/** The main screen's tiles, in the order a swipe down walks them. */
export const SECTIONS = ['deadlines', 'grades', 'news', 'rooms'] as const
export type Section = (typeof SECTIONS)[number]

export type Screen =
  | { kind: 'message'; text: string; from: Section | 'home'; icon?: IconName }
  | { kind: 'home'; home: Home | null; selected: number; date: string; clock: string }
  | { kind: 'deadlines'; items: Deadline[]; shown: number }
  | { kind: 'deadline'; items: Deadline[]; shown: number; index: number }
  | { kind: 'confirm'; items: Deadline[]; shown: number; index: number }
  | { kind: 'grades'; courses: CourseGrades[]; shown: number }
  | { kind: 'course'; courses: CourseGrades[]; shown: number; index: number }
  | { kind: 'news'; items: NewsItem[]; shown: number }
  | { kind: 'article'; items: NewsItem[]; shown: number; index: number }
  | { kind: 'rooms'; rooms: Rooms; shown: number }

// The contextual menu is replaced wholesale by every rebuild, so every screen carries its own.
const menu = (items: [string, number][]) =>
  new MenuContainerProperty({ menuItems: items.map(([itemName, itemID]) => new MenuItemProperty({ itemName, itemID })) })

// The main screen: a header (date, clock), then four tiles in a grid, no frames or lines between them. A tile is a
// picture (its icon; a thin bar down its side when selected) and a text of three lines, lit when selected, else dim.
export const TILE_ID = 10
export const TILE_ICON_ID = 20
const CELL_W = W / 2
const CELL_H = 118
const GRID_Y = 50

export function tileBox(i: number): Box {
  const x = (i % 2) * CELL_W
  const y = GRID_Y + Math.floor(i / 2) * CELL_H
  return { x: x + 56, y, w: CELL_W - 56 - 10, h: CELL_H - 6 }
}

export function tileArtBox(i: number): Box {
  return { x: (i % 2) * CELL_W + 6, y: GRID_Y + Math.floor(i / 2) * CELL_H + 4, w: TILE_ART_W, h: TILE_ART_H }
}

export const tile = (i: number, content: string, selected: boolean) =>
  text(TILE_ID + i, `tile${i}`, tileBox(i), content, { pad: 6, color: selected ? BRIGHT : DIM })

const ICON_ID = 30
const CHART_ID = 31

const iconOf = (icon: IconName, lit = true): { image: ImageContainerProperty; picture: Picture } => ({
  image: image(ICON_ID, 'icon', HEAD_ICON),
  picture: { id: ICON_ID, name: 'icon', art: { kind: 'icon', icon, lit } },
})

function page(
  texts: TextContainerProperty[],
  items: [string, number][],
  extra: { list?: ListContainerProperty; images?: ImageContainerProperty[]; pictures?: Picture[] } = {},
): PageSpec {
  const images = extra.images ?? []
  return {
    containerTotalNum: texts.length + (extra.list ? 1 : 0) + images.length,
    ...(extra.list ? { listObject: [extra.list] } : {}),
    textObject: texts,
    ...(images.length ? { imageObject: images } : {}),
    menuObject: menu(items),
    pictures: extra.pictures ?? [],
  }
}

/** A section's screen: its header with the icon, the native list under it. */
function listPage(icon: IconName, title: string, aside: string, names: string[], items: [string, number][]): PageSpec {
  const { image: img, picture } = iconOf(icon)
  return page(header(title, aside), items, { list: list(names), images: [img], pictures: [picture] })
}

/**
 * A screen of one thing: the header (icon, where it is from), the text that takes the gestures (it scrolls if long),
 * a line under it that matters, a dim hint at the bottom.
 */
function card(icon: IconName, meta: string, aside: string, body: string, foot: string, hint: string, bodyW = W - 24) {
  const texts = [
    ...header(meta, aside, DIM),
    text(1, 'body', { x: 12, y: TOP + 6, w: bodyW, h: foot ? 98 : 186 }, body, { capture: true, pad: 6 }),
  ]
  // The line that matters sits under the title (three lines of it at most), not at the bottom of the screen.
  if (foot) texts.push(text(5, 'foot', { x: 12, y: TOP + 110, w: W - 24, h: 40 }, foot, { pad: 6 }))
  texts.push(text(6, 'hint', { x: 12, y: H - 44, w: W - 24, h: 42 }, hint, { color: DIM, pad: 6 }))
  return { texts, ...iconOf(icon) }
}

export function build(screen: Screen, t: Strings): PageSpec {
  const refresh: [string, number] = [t.refresh, MENU_REFRESH]
  switch (screen.kind) {
    case 'message': {
      const body = text(1, 'body', { x: 72, y: 72, w: W - 144, h: 150 }, screen.text, { capture: true, pad: 8 })
      if (!screen.icon) return page([body], [refresh])
      const box = { x: 72 + 8, y: 30, w: ICON, h: ICON }
      return page([body], [refresh], {
        images: [image(ICON_ID, 'icon', box)],
        pictures: [{ id: ICON_ID, name: 'icon', art: { kind: 'icon', icon: screen.icon, lit: true } }],
      })
    }
    case 'home':
      return page(
        [
          // The gestures go to an empty container under the whole screen: one with text in it would be scrolled
          // by the firmware itself on a swipe, as the date was.
          text(1, 'input', { x: 0, y: 0, w: W, h: H }, ' ', { capture: true, pad: 0 }),
          text(2, 'date', { x: 12, y: 2, w: 380, h: 38 }, screen.date, { color: DIM }),
          text(3, 'clock', rightBox('00:00', 2, 38, 4, 12), screen.clock),
          rule(4, 43),
          ...SECTIONS.map((_, i) => tile(i, tileText(i, screen.home, t), i === screen.selected)),
        ],
        [refresh],
        {
          images: SECTIONS.map((_, i) => image(TILE_ICON_ID + i, `icon${i}`, tileArtBox(i))),
          pictures: SECTIONS.map((icon, i) => ({ id: TILE_ICON_ID + i, name: `icon${i}`, art: { kind: 'tile', icon, lit: i === screen.selected } })),
        },
      )
    case 'deadlines': {
      const overdue = screen.items.filter((d) => d.overdue).length
      const aside = [t.openCount(screen.items.length), t.overdueCount(overdue)].filter(Boolean).join(' · ')
      return listPage('deadlines', t.sections[0], aside, listOf(screen.items, screen.shown, (d) => itemLabel(d), t), [refresh])
    }
    case 'deadline': {
      const d = screen.items[screen.index]
      const c = card('deadlines', d.course || t.sections[0], t.sources[d.source] ?? d.source, d.title, dueLine(d, t), t.hintDetail)
      return page(c.texts, [[t.markDone, MENU_DONE], refresh], { images: [c.image], pictures: [c.picture] })
    }
    case 'confirm': {
      const d = screen.items[screen.index]
      const c = card('done', t.confirmDone, d.course, d.title, '', t.confirmHint)
      return page(c.texts, [], { images: [c.image], pictures: [c.picture] })
    }
    case 'grades': {
      const fresh = screen.courses.reduce((n, c) => n + c.new, 0)
      return listPage('grades', t.sections[1], t.newCount(fresh), listOf(screen.courses, screen.shown, (c) => courseLabel(c, t), t), [refresh])
    }
    case 'course': {
      const c = screen.courses[screen.index]
      const chart: Box = { x: W - 12 - CHART_W, y: TOP + 14, w: CHART_W, h: CHART_H }
      const k = card('grades', c.title, c.now ? `${t.now} ${c.now}` : '', courseText(c, t), '', t.hintBack, chart.x - 24)
      return page(k.texts, [refresh], {
        images: [k.image, image(CHART_ID, 'chart', chart)],
        pictures: [k.picture, { id: CHART_ID, name: 'chart', art: { kind: 'bars', works: c.works } }],
      })
    }
    case 'news':
      return listPage('news', t.sections[2], t.count(screen.items.length), listOf(screen.items, screen.shown, newsLabel, t), [refresh])
    case 'article': {
      const n = screen.items[screen.index]
      const c = card('news', n.chat || t.sections[2], n.when, n.full || n.short, '', t.hintBack)
      return page(c.texts, [refresh], { images: [c.image], pictures: [c.picture] })
    }
    case 'rooms': {
      const r = screen.rooms
      const names = listOf(r.items, screen.shown, (room) => roomLabel(room, t), t)
      return listPage('rooms', r.building || t.sections[3], [r.from, r.to].filter(Boolean).join('–'), names, [refresh])
    }
  }
}

/** The loose shape of what the SDK delivers (fields of zero value arrive as undefined). */
export interface GlassesEvent {
  menuItemClickEvent?: { itemID?: number }
  listEvent?: { currentSelectItemIndex?: number; eventType?: number }
  textEvent?: { eventType?: number }
  sysEvent?: { eventType?: number }
}

export type Intent =
  | { kind: 'open'; index: number }
  | { kind: 'move'; by: 1 | -1 }
  | { kind: 'back' }
  | { kind: 'refresh' }
  | { kind: 'ask-done' }
  | { kind: 'done' }
  | { kind: 'exit' }
  | { kind: 'foreground' }
  | { kind: 'teardown' }

const opens: Partial<Record<Screen['kind'], true>> = { deadlines: true, grades: true, news: true }
const pressBack: Partial<Record<Screen['kind'], true>> = { deadline: true, course: true, article: true }

/** Which of the user's gestures means what on this screen. */
export function route(event: GlassesEvent, screen: Screen): Intent | null {
  // A menu choice ignores which container captures input, so it comes first.
  if (event.menuItemClickEvent) {
    const id = event.menuItemClickEvent.itemID ?? 0
    if (id === MENU_REFRESH) return { kind: 'refresh' }
    if (id === MENU_DONE && screen.kind === 'deadline') return { kind: 'ask-done' }
    return null
  }
  if (event.listEvent) {
    if ((event.listEvent.eventType ?? 0) !== 0 || !opens[screen.kind] || !('shown' in screen)) return null
    const index = event.listEvent.currentSelectItemIndex ?? 0
    return index < screen.shown ? { kind: 'open', index } : null
  }
  if (event.textEvent) {
    // On the main screen a swipe walks the tiles; elsewhere the firmware scrolls a long text itself.
    if (screen.kind !== 'home') return null
    const type = event.textEvent.eventType ?? 0
    return type === 1 ? { kind: 'move', by: -1 } : type === 2 ? { kind: 'move', by: 1 } : null
  }
  if (event.sysEvent) {
    switch (event.sysEvent.eventType ?? 0) {
      case 0: // a press on a text container
        if (screen.kind === 'home') return { kind: 'open', index: screen.selected }
        if (screen.kind === 'confirm') return { kind: 'done' }
        if (screen.kind === 'message') return { kind: 'refresh' }
        return pressBack[screen.kind] ? { kind: 'back' } : null
      case 3: // a double press: one level up, or from the main screen the system's exit dialog
        return screen.kind === 'home' ? { kind: 'exit' } : { kind: 'back' }
      case 4:
        return { kind: 'foreground' }
      case 6:
      case 7:
        return { kind: 'teardown' }
    }
  }
  return null
}
