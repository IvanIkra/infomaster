import type { Deadline } from './api'
import type { Strings } from './i18n'

/**
 * A list item's name is limited in BYTES, not in characters: the SDK's docs say 64 characters, but the simulator's
 * validation refuses "list item text length 73 exceeds limit of 63 bytes" for a Cyrillic line of 42 letters.
 */
export const ITEM_MAX_BYTES = 63
/** The firmware's list holds 20 items at most. */
export const LIST_MAX = 20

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

/** «! Линал · ДЗ 2 — сб 05.12»: the date is the part that is never cut. */
export function itemLabel(d: Deadline, maxBytes = ITEM_MAX_BYTES): string {
  const prefix = d.overdue ? '! ' : ''
  const tail = d.due_text ? ` — ${d.due_text}` : ''
  const head = [d.course, d.title].filter(Boolean).join(' · ')
  const room = maxBytes - utf8Bytes(prefix + tail)
  if (room < utf8Bytes('Ы…')) return clipBytes(prefix + tail.replace(/^ — /, ''), maxBytes) // a date alone is the line
  return prefix + clipBytes(head, room) + tail
}

/** The list's names: all of them if they fit, else the first 19 and a last line that counts the rest. */
export function listNames(items: Deadline[], t: Strings): { names: string[]; shown: number } {
  if (items.length <= LIST_MAX) return { names: items.map((d) => itemLabel(d)), shown: items.length }
  const shown = LIST_MAX - 1
  return {
    names: [...items.slice(0, shown).map((d) => itemLabel(d)), `… ${t.more} ${items.length - shown}`],
    shown,
  }
}

/** The details screen of one deadline. A text container takes 1000 characters at the start; this stays well under. */
export function detailText(d: Deadline, t: Strings): string {
  const lines = [d.course, d.title, '']
  const date = d.due && d.due !== d.due_text ? `${d.due_text} (${d.due})` : d.due_text || d.due
  lines.push(`${t.due}: ${date}${d.overdue ? ` — ${t.overdue}` : ''}`)
  if (d.source) lines.push(`${t.source}: ${t.sources[d.source] ?? d.source}`)
  return clip(lines.filter((l, i) => l !== '' || i === 2).join('\n'), 900)
}
