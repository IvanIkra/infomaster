import type { CourseGrades, Deadline, Home, NewsItem, Room } from './api'
import type { Strings } from './i18n'
import { fit } from './ui'

/**
 * A list item's name is limited in BYTES, not in characters: the SDK's docs say 64 characters, but the simulator's
 * validation refuses "list item text length 73 exceeds limit of 63 bytes" for a Cyrillic line of 42 letters.
 */
export const ITEM_MAX_BYTES = 63
/** The firmware's list holds 20 items at most. */
export const LIST_MAX = 20
/** A tile's line inside its frame and padding, in px. */
export const TILE_PX = 256

export const utf8Bytes = (s: string): number => new TextEncoder().encode(s).length

/** Cuts to `max` bytes (whole characters, never half a pair) and marks the cut with «…». */
export function clipBytes(s: string, max: number): string {
  if (utf8Bytes(s) <= max) return s
  let out = ''
  for (const ch of s) {
    if (utf8Bytes(out + ch + '…') > max) break
    out += ch
  }
  return out.trimEnd() + '…'
}

/** Cuts to `max` characters (code points, never half a pair) and marks the cut with «…». */
export function clip(s: string, max: number): string {
  const chars = Array.from(s)
  if (chars.length <= max) return s
  return chars.slice(0, Math.max(0, max - 1)).join('').trimEnd() + '…'
}

/** One line of text, whatever breaks it had. */
const oneLine = (s: string) => s.replace(/\s+/g, ' ').trim()

/** How many of n items a list shows: all, if they fit; else 19, and a last line counts the rest. */
export const shownOf = (n: number): number => (n <= LIST_MAX ? n : LIST_MAX - 1)

/** A list's names: every one cut to the byte limit, and «… more N» when the list is longer than the firmware's. */
export function listOf<T>(items: T[], shown: number, label: (item: T) => string, t: Strings): string[] {
  const names = items.slice(0, shown).map((item) => clipBytes(oneLine(label(item)) || '—', ITEM_MAX_BYTES))
  return shown < items.length ? [...names, `… ${t.more} ${items.length - shown}`] : names
}

/** «! Линал · ДЗ 2 — сб 05.12»: the date is the part that is never cut. */
export function itemLabel(d: Deadline, maxBytes = ITEM_MAX_BYTES): string {
  const prefix = d.overdue ? '! ' : ''
  const tail = d.due_text ? ` — ${d.due_text}` : ''
  const head = oneLine([d.course, d.title].filter(Boolean).join(' · '))
  const room = maxBytes - utf8Bytes(prefix + tail)
  if (room < utf8Bytes('Ы…')) return clipBytes(prefix + tail.replace(/^ — /, ''), maxBytes) // a date alone is the line
  return prefix + clipBytes(head, room) + tail
}

/** The deadline's date under its title: «Срок: сегодня · 07.12», or what is overdue. */
export function dueLine(d: Deadline, t: Strings): string {
  const m = /^\d{4}-(\d{2})-(\d{2})$/.exec(d.due)
  const short = m ? `${m[2]}.${m[1]}` : d.due
  const date = d.due_text && !d.due_text.includes(short) && short ? `${d.due_text} · ${short}` : d.due_text || short
  return d.overdue ? `${t.overdue.toUpperCase()} · ${date}` : `${t.due}: ${date}`
}

/** «Линал · итог 7.4 · ● 2»: the course, its grade now, how many are new. */
export function courseLabel(c: CourseGrades, t: Strings): string {
  return [c.title, c.now ? `${t.now} ${c.now}` : '', c.new ? `● ${c.new}` : ''].filter(Boolean).join(' · ')
}

/** A course's works, a line each: the new ones marked, the ones being checked said so. */
export function courseText(c: CourseGrades, t: Strings): string {
  if (c.works.length === 0) return t.noGrades
  const lines = c.works.map((w) => `${w.new ? '● ' : ''}${oneLine(w.label)} — ${w.pending ? t.pending : w.value || '—'}`)
  return clip(lines.join('\n'), 900)
}

/** «14:05 · Матан: перенос пары на 4-ю»: when, where from, what. */
export function newsLabel(n: NewsItem): string {
  return [n.when, [n.chat, n.short || n.full].filter(Boolean).join(': ')].filter(Boolean).join(' · ')
}

export const roomLabel = (r: Room, t: Strings): string => `${r.name} — ${t.roomsUntil(r.until)}`

/** A tile of the main screen: its name, then two short lines of what is there; the selected one is marked. */
export function tileText(i: number, home: Home | null, t: Strings, selected: boolean): string {
  const name = (selected ? '▶ ' : '') + t.sections[i].toUpperCase()
  let lines: string[] = []
  if (home) {
    switch (i) {
      case 0:
        lines = [t.tileDeadlines(home.deadlines.count, home.deadlines.overdue), t.tileNext(home.deadlines.next)]
        break
      case 1:
        lines = [t.tileGrades(home.grades.new), home.grades.latest]
        break
      case 2:
        lines = [t.tileNews(home.news.count), home.news.latest]
        break
    }
  }
  if (i === 3) lines = [t.tileRooms, t.tileRoomsWhere] // asked of HSE App X only when the tile is opened
  return [name, ...lines.filter(Boolean).map((l) => fit(oneLine(l), TILE_PX))].join('\n')
}
