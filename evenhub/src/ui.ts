import { ImageContainerProperty, ListContainerProperty, ListItemContainerProperty, TextContainerProperty } from '@evenrealities/even_hub_sdk'
import { WIDTHS } from './font-widths'

// The glasses' building blocks: 576×288, a font of one size, text brightness 0–4 (textColor) and borders. A page holds
// at most 8 text and list containers; exactly one captures the gestures.

export const W = 576
export const H = 288
/** The header's height, with the rule under it: a section's content starts below. */
export const TOP = 46

/** Text brightness: bright for what is read first, dim for what explains it. Two levels apart, or it does not show. */
export const BRIGHT = 4
export const DIM = 2

/** A list item's height in px, as the firmware draws it (simulator 0.9.5). */
export const ITEM_H = 41

const advance = new Map<number, number>()
for (let i = 0; i < WIDTHS.length; i += 2) advance.set(WIDTHS[i], WIDTHS[i + 1])
/** A glyph the two fonts lack (a symbol from the wide font): as wide as it is drawn there. */
const WIDE = 20

/** The width of a one-line text in px, as the glasses draw it (kerning aside: a pixel or two). */
export function width(s: string): number {
  let sixteenths = 0
  for (const ch of s) {
    const cp = ch.codePointAt(0) ?? 0
    sixteenths += advance.get(cp) ?? (cp >= 32 ? WIDE * 16 : 0)
  }
  return Math.round(sixteenths / 16)
}

/** The text as it is, if it fits `px`; else its longest start that does with «…». */
export function fit(s: string, px: number): string {
  if (width(s) <= px) return s
  const chars = Array.from(s)
  let n = chars.length
  while (n > 0 && width(chars.slice(0, n).join('').trimEnd() + '…') > px) n--
  return chars.slice(0, n).join('').trimEnd() + '…'
}

/** A text box that ends `right` px from the screen's right edge and is as wide as the text in it. */
export function rightBox(s: string, y: number, h: number, pad: number, right = 8): Box {
  const w = Math.min(W - 16, width(s) + 2 * pad + 4)
  return { x: W - right - w, y, w, h }
}

export interface Box {
  x: number
  y: number
  w: number
  h: number
}

export interface TextOpts {
  color?: number
  border?: number
  borderColor?: number
  radius?: number
  pad?: number
  capture?: boolean
}

export const text = (id: number, name: string, box: Box, content: string, o: TextOpts = {}) =>
  new TextContainerProperty({
    xPosition: box.x,
    yPosition: box.y,
    width: box.w,
    height: box.h,
    borderWidth: o.border ?? 0,
    borderColor: o.borderColor ?? 5,
    borderRadius: o.radius ?? 0,
    paddingLength: o.pad ?? 4,
    containerID: id,
    containerName: name,
    // A text container cannot be empty.
    content: content || ' ',
    textColor: o.color ?? BRIGHT,
    isEventCapture: o.capture ? 1 : 0,
  })

/** The lines' shade of 16: faint, they part things and do not draw the eye. */
export const LINE = 3

/** A thin line across: a container two pixels high, its border drawn. */
export const rule = (id: number, y: number, x = 12, w = W - 24) =>
  text(id, 'rule', { x, y, w, h: 2 }, ' ', { border: 1, borderColor: LINE, pad: 0 })

/** An image container: empty until its picture is sent. */
export const image = (id: number, name: string, box: Box) =>
  new ImageContainerProperty({ xPosition: box.x, yPosition: box.y, width: box.w, height: box.h, containerID: id, containerName: name })

/** Where a header's icon sits: left of its title. */
export const HEAD_ICON: Box = { x: 12, y: 5, w: 32, h: 32 }

/**
 * The header of a screen: an icon, its title bright, a short summary dim on the right, a thin rule under them. The icon
 * is a picture the screen sends after it is built.
 */
export function header(title: string, aside: string, titleColor = BRIGHT): TextContainerProperty[] {
  const right = rightBox(fit(aside, 300), 2, 38, 4, 12)
  const x = HEAD_ICON.x + HEAD_ICON.w + 6
  return [
    text(2, 'title', { x, y: 2, w: right.x - x - 4, h: 38 }, fit(title, right.x - x - 16), { color: titleColor }),
    text(3, 'aside', right, fit(aside, 300), { color: DIM }),
    rule(4, 43),
  ]
}

/**
 * The native list under a header: the firmware scrolls it and draws the selection. A short list's box is cut to its
 * items, since the firmware centres them in the box.
 */
export const list = (names: string[], box: Box = { x: 0, y: TOP + 2, w: W, h: Math.min(H - TOP - 2, names.length * ITEM_H + 12) }) =>
  new ListContainerProperty({
    xPosition: box.x,
    yPosition: box.y,
    width: box.w,
    height: box.h,
    borderWidth: 0,
    borderColor: 5,
    paddingLength: 4,
    containerID: 1,
    containerName: 'list',
    isEventCapture: 1,
    itemContainer: new ListItemContainerProperty({
      itemCount: names.length,
      itemWidth: 0,
      isItemSelectBorderEn: 1,
      itemName: names,
    }),
  })
