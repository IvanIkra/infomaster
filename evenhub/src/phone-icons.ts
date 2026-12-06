import { Bitmap } from './pixels'

// The phone page's icons in the Even app's manner: thin outlines on a coarse pixel grid, the diagonals in steps. Drawn
// in the coordinates of a 24 grid onto a 16 grid (so a pixel is 1.5 px of the page at 24 px) and given as SVG squares.

export type PhoneIcon =
  | 'glasses'
  | 'telegram'
  | 'code'
  | 'check'
  | 'signout'
  | 'swipe'
  | 'press'
  | 'double'
  | 'menu'
  | 'widget'
  | 'key'

const S = 16
const K = S / 24
const T = 1.1

function draw(name: PhoneIcon): Bitmap {
  const grid = new Bitmap(S, S)
  const at = (v: number) => Math.round(v * K)
  // the drawing's coordinates are of a 24 grid
  const b = {
    line: (x0: number, y0: number, x1: number, y1: number, v: number, t: number) => grid.line(at(x0), at(y0), at(x1), at(y1), v, t),
    frame: (x: number, y: number, w: number, h: number, v: number, t: number) => grid.frame(at(x), at(y), at(x + w) - at(x), at(y + h) - at(y), v, t),
    fill: (x: number, y: number, w: number, h: number, v: number) => grid.fill(at(x), at(y), Math.max(1, at(w)), Math.max(1, at(h)), v),
    ring: (cx: number, cy: number, r: number, v: number, t: number) => grid.ring(cx * K, cy * K, r * K, v, t),
    disc: (cx: number, cy: number, r: number, v: number) => grid.disc(cx * K, cy * K, r * K, v),
  }
  const ln = (x0: number, y0: number, x1: number, y1: number) => b.line(x0, y0, x1, y1, 1, 1)
  const box = (x: number, y: number, w: number, h: number) => b.frame(x, y, w, h, 1, 1)
  switch (name) {
    case 'glasses':
      b.ring(6.5, 13.5, 5, 1, T)
      b.ring(17.5, 13.5, 5, 1, T)
      ln(11, 12, 13, 12)
      break
    case 'telegram': // a paper plane: its outline and the fold
      ln(2, 11, 21, 3)
      ln(21, 3, 16, 21)
      ln(16, 21, 10, 15)
      ln(10, 15, 2, 11)
      ln(10, 15, 21, 3)
      break
    case 'code': // a speech bubble with three dots
      box(3, 4, 18, 13)
      ln(7, 17, 6, 20)
      ln(6, 20, 10, 17)
      b.fill(7, 10, 2, 2, 1)
      b.fill(11, 10, 2, 2, 1)
      b.fill(15, 10, 2, 2, 1)
      break
    case 'check': // bars rising
      box(3, 15, 3, 5)
      box(8, 11, 3, 9)
      box(13, 7, 3, 13)
      box(18, 3, 3, 17)
      break
    case 'signout': // a door and an arrow out of it
      ln(13, 3, 4, 3)
      ln(4, 3, 4, 20)
      ln(4, 20, 13, 20)
      ln(13, 3, 13, 7)
      ln(13, 16, 13, 20)
      ln(9, 12, 21, 12)
      ln(18, 9, 21, 12)
      ln(18, 15, 21, 12)
      break
    case 'swipe':
      ln(3, 12, 20, 12)
      ln(6, 9, 3, 12)
      ln(6, 15, 3, 12)
      ln(17, 9, 20, 12)
      ln(17, 15, 20, 12)
      break
    case 'press':
      b.ring(12, 12, 8, 1, T)
      b.disc(12, 12, 2.6, 1)
      break
    case 'double':
      b.ring(8, 12, 5, 1, T)
      b.ring(16, 12, 5, 1, T)
      break
    case 'menu':
      ln(4, 6, 19, 6)
      ln(4, 12, 19, 12)
      ln(4, 18, 19, 18)
      break
    case 'widget': // the dashboard: a frame with a head line and two rows
      box(3, 4, 18, 16)
      ln(3, 8, 20, 8)
      ln(6, 12, 13, 12)
      ln(6, 16, 17, 16)
      break
    case 'key':
      b.ring(8, 12, 4, 1, T)
      ln(12, 12, 21, 12)
      ln(18, 12, 18, 15)
      ln(21, 12, 21, 15)
      break
  }
  return grid
}

const cache = new Map<PhoneIcon, string>()

/** The icon as SVG markup: one square a lit pixel, in the text's colour. */
export function iconSvg(name: PhoneIcon): string {
  let svg = cache.get(name)
  if (!svg) {
    const b = draw(name)
    let d = ''
    for (let y = 0; y < S; y++) for (let x = 0; x < S; x++) if (b.get(x, y)) d += `M${x} ${y}h1v1h-1z`
    svg = `<svg viewBox="0 0 ${S} ${S}" width="24" height="24" aria-hidden="true" shape-rendering="crispEdges"><path fill="currentColor" d="${d}"/></svg>`
    cache.set(name, svg)
  }
  return svg
}

export const PHONE_ICONS: PhoneIcon[] = ['glasses', 'telegram', 'code', 'check', 'signout', 'swipe', 'press', 'double', 'menu', 'widget', 'key']
