import { inflateSync } from 'node:zlib'
import { describe, expect, it } from 'vitest'
import { bars, DIMMED, ICON, icon, LIT, TILE_ART_H, TILE_ART_W, tileArt, type IconName } from '../src/art'
import { Bitmap, png } from '../src/pixels'

/** Reads back what png() wrote: the size and the greys of every pixel. */
function decode(file: Uint8Array): { w: number; h: number; grey: number[] } {
  const view = new DataView(file.buffer, file.byteOffset, file.byteLength)
  expect(Array.from(file.subarray(0, 8))).toEqual([0x89, 0x50, 0x4e, 0x47, 0x0d, 0x0a, 0x1a, 0x0a])
  let at = 8
  let w = 0
  let h = 0
  const data: Uint8Array[] = []
  while (at < file.length) {
    const len = view.getUint32(at)
    const type = String.fromCharCode(...file.subarray(at + 4, at + 8))
    const body = file.subarray(at + 8, at + 8 + len)
    if (type === 'IHDR') {
      w = new DataView(body.buffer, body.byteOffset).getUint32(0)
      h = new DataView(body.buffer, body.byteOffset).getUint32(4)
      expect([body[8], body[9]]).toEqual([8, 0]) // 8-bit greyscale
    }
    if (type === 'IDAT') data.push(body)
    at += 12 + len
  }
  const raw = inflateSync(Buffer.concat(data)) // checks the zlib stream and its checksum
  const grey: number[] = []
  for (let y = 0; y < h; y++) {
    expect(raw[y * (w + 1)]).toBe(0)
    for (let x = 0; x < w; x++) grey.push(raw[y * (w + 1) + 1 + x])
  }
  return { w, h, grey }
}

describe('png', () => {
  it('writes a greyscale PNG that reads back pixel for pixel, the 16 shades spread to 0–255', () => {
    const b = new Bitmap(5, 3)
    b.dot(0, 0, 15)
    b.dot(4, 2, 1)
    const { w, h, grey } = decode(png(b))
    expect([w, h]).toEqual([5, 3])
    expect(grey[0]).toBe(255)
    expect(grey[14]).toBe(17)
    expect(grey.filter(Boolean)).toHaveLength(2)
  })

  it('splits a picture larger than one stored block', () => {
    const b = new Bitmap(288, 240)
    b.fill(0, 0, 288, 240, 9)
    const { grey } = decode(png(b))
    expect(grey).toHaveLength(288 * 240)
    expect(new Set(grey)).toEqual(new Set([153]))
  })
})

describe('the pictures', () => {
  const lit = (b: Bitmap) => Array.from(b.px).filter((v) => v === LIT).length

  it('draws every icon in its 32×32 box, at the shade asked', () => {
    for (const name of ['deadlines', 'grades', 'news', 'rooms', 'done'] as IconName[]) {
      const b = icon(name, DIMMED)
      expect([b.w, b.h]).toEqual([ICON, ICON])
      expect(new Set(b.px)).toEqual(new Set([0, DIMMED]))
    }
  })

  it('bars the selected tile down its side, and lights its icon', () => {
    const on = tileArt('news', true)
    const off = tileArt('news', false)
    expect([on.w, on.h]).toEqual([TILE_ART_W, TILE_ART_H])
    expect(on.get(0, TILE_ART_H / 2)).toBe(LIT)
    expect(off.get(0, TILE_ART_H / 2)).toBe(0)
    expect(lit(off)).toBe(0)
  })

  it('draws a course’s grades: a new one filled, an old one outlined, one being checked a low box', () => {
    const b = bars([
      { label: 'a', value: '10', new: false, pending: false },
      { label: 'b', value: '5', new: true, pending: false },
      { label: 'c', value: '', new: false, pending: true },
      { label: 'd', value: '', new: false, pending: false }, // no grade, not being checked: not drawn
    ])
    const column = (x: number) => Array.from({ length: b.h }, (_, y) => b.get(x, y))
    // three bars of 24 px with 6 between: the middle of each
    expect(column(12).filter((v) => v === LIT)).toHaveLength(0) // 10, old: an outline
    expect(column(12)[4]).toBe(DIMMED) // its top edge at the top of the scale
    expect(column(42).filter((v) => v === LIT).length).toBeGreaterThan(50) // 5, new: filled, half high
    expect(column(72).slice(0, b.h - 16).some(Boolean)).toBe(false) // being checked: low
    expect(column(102).slice(0, b.h - 2).some(Boolean)).toBe(false)
  })
})
