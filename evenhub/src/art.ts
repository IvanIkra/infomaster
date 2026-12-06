import type { Work } from './api'
import { Bitmap } from './pixels'

// The glasses' pictures: icons, one per section, in the Even app's own manner (thin 1 px outlines, corners cut by a
// pixel, diagonals in steps), and a course's grades as bars. Two strengths only: lit for what is selected or new, dim
// for the rest, as the text beside them.

export const LIT = 15
export const DIMMED = 5

export const ICON = 32
export type IconName = 'deadlines' | 'grades' | 'news' | 'rooms' | 'done'

/** The outline of a box 1 px thick with its corners cut by a pixel, as the Even app rounds its icons. */
function rounded(b: Bitmap, x: number, y: number, w: number, h: number, v: number): void {
  b.fill(x + 2, y, w - 4, 1, v)
  b.fill(x + 2, y + h - 1, w - 4, 1, v)
  b.fill(x, y + 2, 1, h - 4, v)
  b.fill(x + w - 1, y + 2, 1, h - 4, v)
  b.dot(x + 1, y + 1, v)
  b.dot(x + w - 2, y + 1, v)
  b.dot(x + 1, y + h - 2, v)
  b.dot(x + w - 2, y + h - 2, v)
}

/** A section's icon, 32×32, in 1 px lines. */
export function icon(name: IconName, v: number): Bitmap {
  const b = new Bitmap(ICON, ICON)
  const ln = (x0: number, y0: number, x1: number, y1: number) => b.line(x0, y0, x1, y1, v, 1)
  switch (name) {
    case 'deadlines': // a calendar page, its two rings, a tick on it
      rounded(b, 4, 7, 24, 21, v)
      b.fill(5, 12, 22, 1, v)
      b.fill(10, 4, 1, 6, v)
      b.fill(21, 4, 1, 6, v)
      ln(10, 19, 13, 22)
      ln(13, 22, 21, 14)
      break
    case 'grades': // three bars rising from a line
      b.fill(4, 27, 24, 1, v)
      rounded(b, 5, 18, 6, 10, v)
      rounded(b, 13, 12, 6, 16, v)
      rounded(b, 21, 5, 6, 23, v)
      break
    case 'news': // a speech bubble with two lines in it
      rounded(b, 4, 5, 24, 17, v)
      b.fill(9, 10, 14, 1, v)
      b.fill(9, 15, 9, 1, v)
      ln(9, 21, 9, 26)
      ln(9, 26, 14, 21)
      break
    case 'rooms': // a door and its handle, on the floor line
      rounded(b, 9, 4, 14, 24, v)
      b.fill(4, 27, 24, 1, v)
      b.fill(18, 15, 2, 2, v)
      break
    case 'done': // a box with a tick, the Even app's reminders
      rounded(b, 4, 4, 24, 24, v)
      ln(10, 16, 14, 20)
      ln(14, 20, 22, 11)
      break
  }
  return b
}

/** A main screen tile's picture: its icon and, when the tile is selected, a thin bar down its left side. */
export const TILE_ART_W = 44
export const TILE_ART_H = 96
export function tileArt(name: IconName, lit: boolean): Bitmap {
  const b = new Bitmap(TILE_ART_W, TILE_ART_H)
  if (lit) b.fill(0, 2, 2, TILE_ART_H - 4, LIT)
  b.stamp(icon(name, LIT), 10, 4, lit ? LIT : DIMMED)
  return b
}

export const CHART_W = 224
export const CHART_H = 120
/** The grade scale: HSE grades are out of 10. */
const TOP_GRADE = 10

/**
 * A course's works as bars over a 1 px line, oldest on the left: a grade's height out of 10, a new one filled and lit,
 * an old one a thin outline with its corners cut, a work being checked a low empty box. As many as fit (the latest), at
 * most 12.
 */
export function bars(works: Work[], w = CHART_W, h = CHART_H): Bitmap {
  const b = new Bitmap(w, h)
  const shown = works.filter((x) => x.pending || x.value !== '').slice(-12)
  b.fill(0, h - 1, w, 1, DIMMED)
  if (shown.length === 0) return b
  const gap = 6
  const bar = Math.min(24, Math.floor((w - gap * (shown.length - 1)) / shown.length))
  const room = h - 6
  shown.forEach((work, i) => {
    const x = i * (bar + gap)
    const v = Number.parseFloat(work.value.replace(',', '.'))
    if (work.pending || !Number.isFinite(v)) {
      rounded(b, x, h - 2 - 12, bar, 12, DIMMED)
      return
    }
    const height = Math.max(3, Math.round((Math.min(Math.max(v, 0), TOP_GRADE) / TOP_GRADE) * room))
    if (work.new) b.fill(x, h - 2 - height, bar, height, LIT)
    else rounded(b, x, h - 2 - Math.max(height, 5), bar, Math.max(height, 5), DIMMED)
  })
  return b
}
