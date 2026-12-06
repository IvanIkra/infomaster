import {
  ListContainerProperty,
  MenuContainerProperty,
  MenuItemProperty,
  TextContainerProperty,
} from '@evenrealities/even_hub_sdk'
import type { CourseGrades, Deadline, Home, NewsItem, Rooms } from './api'
import { courseLabel, courseText, dueLine, itemLabel, listOf, newsLabel, roomLabel, tileText } from './format'
import type { Strings } from './i18n'
import { BRIGHT, DIM, H, header, list, rightBox, rule, text, TOP, W } from './ui'

export const MENU_REFRESH = 1
export const MENU_DONE = 2

/** What a screen is, before the SDK's classes wrap it. */
export interface PageSpec {
  containerTotalNum: number
  listObject?: ListContainerProperty[]
  textObject?: TextContainerProperty[]
  menuObject: MenuContainerProperty
}

/** The main screen's tiles, in the order a swipe down walks them. */
export const SECTIONS = ['deadlines', 'grades', 'news', 'rooms'] as const
export type Section = (typeof SECTIONS)[number]

export type Screen =
  | { kind: 'message'; text: string; from: Section | 'home' }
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

/**
 * The main screen's tile i: a rounded frame; the selected one is marked and bright. Every frame is drawn alike: a swipe
 * changes the tiles' text in place, and only a rebuild could redraw a border.
 */
export const TILE_ID = 10
export function tile(i: number, content: string, selected: boolean) {
  const w = 280
  const h = 114
  return text(
    TILE_ID + i,
    `tile${i}`,
    { x: i % 2 === 0 ? 4 : W - 4 - w, y: i < 2 ? 50 : 50 + h + 8, w, h },
    content,
    { border: 1, borderColor: 8, radius: 8, pad: 10, color: selected ? BRIGHT : DIM },
  )
}

/** A screen of one thing: a dim line above, the text that takes the gestures (it scrolls if long), a hint below. */
function card(meta: string, body: string, foot: string, hint: string): TextContainerProperty[] {
  const out = [
    text(2, 'meta', { x: 8, y: 2, w: W - 16, h: 38 }, meta, { color: DIM }),
    rule(4, 41),
    text(1, 'body', { x: 8, y: TOP + 2, w: W - 16, h: foot ? 124 : 192 }, body, { capture: true, pad: 6 }),
  ]
  if (foot) out.push(text(3, 'foot', { x: 8, y: 174, w: W - 16, h: 66 }, foot, { pad: 6 }))
  out.push(text(5, 'hint', { x: 8, y: H - 42, w: W - 16, h: 40 }, hint, { color: DIM, pad: 6 }))
  return out
}

const withList = (head: TextContainerProperty[], names: string[], items: [string, number][]): PageSpec => ({
  containerTotalNum: head.length + 1,
  listObject: [list(names)],
  textObject: head,
  menuObject: menu(items),
})

const withText = (texts: TextContainerProperty[], items: [string, number][]): PageSpec => ({
  containerTotalNum: texts.length,
  textObject: texts,
  menuObject: menu(items),
})

export function build(screen: Screen, t: Strings): PageSpec {
  const refresh: [string, number] = [t.refresh, MENU_REFRESH]
  switch (screen.kind) {
    case 'message':
      return withText([text(1, 'body', { x: 24, y: 64, w: W - 48, h: 160 }, screen.text, { capture: true, pad: 8 })], [refresh])
    case 'home':
      return withText(
        [
          // Behind everything, the whole screen takes the gestures: a tile cannot be selected natively.
          text(1, 'capture', { x: 0, y: 0, w: W, h: H }, ' ', { capture: true, pad: 0 }),
          text(2, 'date', { x: 4, y: 2, w: 400, h: 38 }, screen.date, { color: DIM }),
          text(3, 'clock', rightBox('00:00', 2, 38, 4), screen.clock, { color: DIM }),
          rule(4, 43),
          ...SECTIONS.map((_, i) => tile(i, tileText(i, screen.home, t, i === screen.selected), i === screen.selected)),
        ],
        [refresh],
      )
    case 'deadlines': {
      const overdue = screen.items.filter((d) => d.overdue).length
      return withList(
        header(t.sections[0], [t.count(screen.items.length), t.overdueCount(overdue)].filter(Boolean).join(' · ')),
        listOf(screen.items, screen.shown, (d) => itemLabel(d), t),
        [refresh],
      )
    }
    case 'deadline': {
      const d = screen.items[screen.index]
      const meta = [d.course, t.sources[d.source] ?? d.source].filter(Boolean).join(' · ')
      return withText(card(meta, d.title, dueLine(d, t), t.hintDetail), [[t.markDone, MENU_DONE], refresh])
    }
    case 'confirm': {
      const d = screen.items[screen.index]
      return withText(card(d.course, t.confirmDone(d.title), '', t.confirmHint), [])
    }
    case 'grades': {
      const fresh = screen.courses.reduce((n, c) => n + c.new, 0)
      return withList(header(t.sections[1], t.newCount(fresh)), listOf(screen.courses, screen.shown, (c) => courseLabel(c, t), t), [
        refresh,
      ])
    }
    case 'course': {
      const c = screen.courses[screen.index]
      const meta = [c.title, c.now ? `${t.now} ${c.now}` : ''].filter(Boolean).join(' · ')
      return withText(card(meta, courseText(c, t), '', t.hintBack), [refresh])
    }
    case 'news':
      return withList(header(t.sections[2], t.count(screen.items.length)), listOf(screen.items, screen.shown, newsLabel, t), [refresh])
    case 'article': {
      const n = screen.items[screen.index]
      return withText(card([n.chat, n.when].filter(Boolean).join(' · '), n.full || n.short, '', t.hintBack), [refresh])
    }
    case 'rooms': {
      const r = screen.rooms
      return withList(
        header(r.building || t.sections[3], [r.from, r.to].filter(Boolean).join('–')),
        listOf(r.items, screen.shown, (room) => roomLabel(room, t), t),
        [refresh],
      )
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
