import type { Work } from './api'
import { Bitmap } from './pixels'

// The glasses' pictures: thin line icons, one per section, and a course's grades as bars. Two strengths only: lit for
// what is selected or new, dim for the rest, as the text beside them.

export const LIT = 15
export const DIMMED = 5

export const ICON = 32
export type IconName = 'deadlines' | 'grades' | 'news' | 'rooms' | 'done'

/** A section's icon, 32×32, in 2 px lines. */
export function icon(name: IconName, v: number): Bitmap {
  const b = new Bitmap(ICON, ICON)
  switch (name) {
    case 'deadlines': // a calendar page with a tick
      b.frame(4, 7, 24, 22, v)
      b.fill(4, 12, 24, 2, v)
      b.fill(10, 3, 2, 7, v)
      b.fill(20, 3, 2, 7, v)
      b.line(10, 20, 14, 24, v)
      b.line(14, 24, 22, 16, v)
      break
    case 'grades': // three bars, rising
      b.fill(4, 27, 24, 2, v)
      b.fill(7, 19, 4, 7, v)
      b.fill(14, 13, 4, 13, v)
      b.fill(21, 6, 4, 20, v)
      break
    case 'news': // a speech bubble with two lines in it
      b.frame(4, 5, 24, 18, v)
      b.line(9, 22, 8, 28, v)
      b.line(8, 28, 15, 22, v)
      b.fill(9, 10, 14, 2, v)
      b.fill(9, 15, 9, 2, v)
      break
    case 'rooms': // a door
      b.frame(9, 4, 14, 24, v)
      b.disc(19, 17, 1.6, v)
      b.fill(4, 27, 24, 2, v)
      break
    case 'done': // a tick in a ring
      b.ring(16, 16, 12, v)
      b.line(10, 16, 14, 20, v)
      b.line(14, 20, 22, 12, v)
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
 * A course's works as bars, oldest on the left: a grade's height out of 10, a new one lit, a work being checked a low
 * empty box. As many as fit (the latest), at most 12.
 */
export function bars(works: Work[], w = CHART_W, h = CHART_H): Bitmap {
  const b = new Bitmap(w, h)
  const shown = works.filter((x) => x.pending || x.value !== '').slice(-12)
  b.fill(0, h - 2, w, 2, DIMMED)
  if (shown.length === 0) return b
  const gap = 6
  const bar = Math.min(24, Math.floor((w - gap * (shown.length - 1)) / shown.length))
  const room = h - 6
  shown.forEach((work, i) => {
    const x = i * (bar + gap)
    const v = Number.parseFloat(work.value.replace(',', '.'))
    if (work.pending || !Number.isFinite(v)) {
      b.frame(x, h - 2 - 12, bar, 12, DIMMED)
      return
    }
    const height = Math.max(3, Math.round((Math.min(Math.max(v, 0), TOP_GRADE) / TOP_GRADE) * room))
    if (work.new) b.fill(x, h - 2 - height, bar, height, LIT)
    else b.frame(x, h - 2 - height, bar, height, DIMMED)
  })
  return b
}
