// Pictures for the glasses' image containers: a bitmap of 16 shades (0 off, 15 brightest), drawn with a few shapes and
// sent as a greyscale PNG, which the Even app turns into the glasses' 4-bit image.

export class Bitmap {
  readonly px: Uint8Array

  constructor(
    readonly w: number,
    readonly h: number,
  ) {
    this.px = new Uint8Array(w * h)
  }

  get(x: number, y: number): number {
    return x >= 0 && y >= 0 && x < this.w && y < this.h ? this.px[y * this.w + x] : 0
  }

  /** Lights a pixel; a brighter shape drawn over a dimmer one wins, never the other way. */
  dot(x: number, y: number, v: number): void {
    x = Math.round(x)
    y = Math.round(y)
    if (x < 0 || y < 0 || x >= this.w || y >= this.h) return
    const i = y * this.w + x
    if (v > this.px[i]) this.px[i] = v
  }

  fill(x: number, y: number, w: number, h: number, v: number): void {
    for (let j = y; j < y + h; j++) for (let i = x; i < x + w; i++) this.dot(i, j, v)
  }

  /** The outline of a box, `t` px thick, inside the box. */
  frame(x: number, y: number, w: number, h: number, v: number, t = 2): void {
    this.fill(x, y, w, t, v)
    this.fill(x, y + h - t, w, t, v)
    this.fill(x, y, t, h, v)
    this.fill(x + w - t, y, t, h, v)
  }

  /** A line `t` px thick between two points (a square pen stepped along it); 1 px thick, one pixel a step (Bresenham). */
  line(x0: number, y0: number, x1: number, y1: number, v: number, t = 2): void {
    if (t === 1) return this.thin(Math.round(x0), Math.round(y0), Math.round(x1), Math.round(y1), v)
    const steps = Math.max(1, Math.ceil(Math.max(Math.abs(x1 - x0), Math.abs(y1 - y0)) * 2))
    for (let s = 0; s <= steps; s++) {
      const x = x0 + ((x1 - x0) * s) / steps
      const y = y0 + ((y1 - y0) * s) / steps
      this.fill(Math.round(x - (t - 1) / 2), Math.round(y - (t - 1) / 2), t, t, v)
    }
  }

  private thin(x0: number, y0: number, x1: number, y1: number, v: number): void {
    const dx = Math.abs(x1 - x0)
    const dy = -Math.abs(y1 - y0)
    const sx = x0 < x1 ? 1 : -1
    const sy = y0 < y1 ? 1 : -1
    let err = dx + dy
    for (;;) {
      this.dot(x0, y0, v)
      if (x0 === x1 && y0 === y1) return
      const e2 = 2 * err
      if (e2 >= dy) {
        err += dy
        x0 += sx
      }
      if (e2 <= dx) {
        err += dx
        y0 += sy
      }
    }
  }

  /** A ring of radius r (to the middle of its stroke), `t` px thick. */
  ring(cx: number, cy: number, r: number, v: number, t = 2): void {
    for (let y = Math.floor(cy - r - t); y <= cy + r + t; y++) {
      for (let x = Math.floor(cx - r - t); x <= cx + r + t; x++) {
        const d = Math.hypot(x + 0.5 - cx, y + 0.5 - cy)
        if (Math.abs(d - r) <= t / 2) this.dot(x, y, v)
      }
    }
  }

  /** Copies another bitmap in at (x, y), every lit pixel at the shade v. */
  stamp(b: Bitmap, x: number, y: number, v: number): void {
    for (let j = 0; j < b.h; j++) for (let i = 0; i < b.w; i++) if (b.get(i, j)) this.dot(x + i, y + j, v)
  }

  disc(cx: number, cy: number, r: number, v: number): void {
    for (let y = Math.floor(cy - r); y <= cy + r; y++) {
      for (let x = Math.floor(cx - r); x <= cx + r; x++) if (Math.hypot(x + 0.5 - cx, y + 0.5 - cy) <= r) this.dot(x, y, v)
    }
  }
}

// --- PNG: 8-bit greyscale, the image data stored without compression (a picture here is a few kilobytes at most).

const CRC = (() => {
  const table = new Uint32Array(256)
  for (let n = 0; n < 256; n++) {
    let c = n
    for (let k = 0; k < 8; k++) c = c & 1 ? 0xedb88320 ^ (c >>> 1) : c >>> 1
    table[n] = c >>> 0
  }
  return table
})()

function crc32(bytes: Uint8Array): number {
  let c = 0xffffffff
  for (const b of bytes) c = CRC[(c ^ b) & 0xff] ^ (c >>> 8)
  return (c ^ 0xffffffff) >>> 0
}

function adler32(bytes: Uint8Array): number {
  let a = 1
  let b = 0
  for (const x of bytes) {
    a = (a + x) % 65521
    b = (b + a) % 65521
  }
  return ((b << 16) | a) >>> 0
}

class Writer {
  private parts: number[] = []
  byte(...b: number[]) {
    this.parts.push(...b.map((x) => x & 0xff))
  }
  u32(v: number) {
    this.byte(v >>> 24, v >>> 16, v >>> 8, v)
  }
  bytes(b: Uint8Array) {
    for (const x of b) this.parts.push(x)
  }
  done = () => Uint8Array.from(this.parts)
}

function chunk(out: Writer, type: string, data: Uint8Array): void {
  const body = new Uint8Array(4 + data.length)
  for (let i = 0; i < 4; i++) body[i] = type.charCodeAt(i)
  body.set(data, 4)
  out.u32(data.length)
  out.bytes(body)
  out.u32(crc32(body))
}

/** The bitmap as a PNG file: each shade v becomes the grey v·17, so 15 is white and 0 black. */
export function png(b: Bitmap): Uint8Array {
  const raw = new Uint8Array((b.w + 1) * b.h)
  for (let y = 0; y < b.h; y++) {
    raw[y * (b.w + 1)] = 0 // no filter
    for (let x = 0; x < b.w; x++) raw[y * (b.w + 1) + 1 + x] = b.px[y * b.w + x] * 17
  }
  const z = new Writer()
  z.byte(0x78, 0x01)
  for (let at = 0; at < raw.length || at === 0; at += 65535) {
    const part = raw.subarray(at, Math.min(raw.length, at + 65535))
    const last = at + 65535 >= raw.length
    z.byte(last ? 1 : 0, part.length, part.length >>> 8, ~part.length, ~part.length >>> 8)
    z.bytes(part)
    if (last) break
  }
  z.u32(adler32(raw))

  const head = new Writer()
  head.u32(b.w)
  head.u32(b.h)
  head.byte(8, 0, 0, 0, 0) // 8 bits, greyscale, deflate, no filter set, no interlace

  const out = new Writer()
  out.byte(0x89, 0x50, 0x4e, 0x47, 0x0d, 0x0a, 0x1a, 0x0a)
  chunk(out, 'IHDR', head.done())
  chunk(out, 'IDAT', z.done())
  chunk(out, 'IEND', new Uint8Array())
  return out.done()
}
