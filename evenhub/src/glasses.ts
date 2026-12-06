import { CreateStartUpPageContainer, ImageRawDataUpdate, RebuildPageContainer, type EvenAppBridge } from '@evenrealities/even_hub_sdk'
import { Api, type Failure, type Fetched, type Home } from './api'
import { bars, DIMMED, icon, LIT, tileArt } from './art'
import { shownOf, tileText } from './format'
import type { Lang, Strings } from './i18n'
import { png } from './pixels'
import { build, route, SECTIONS, TILE_ICON_ID, TILE_ID, type GlassesEvent, type Picture, type Screen, type Section } from './screens'
import { BRIGHT, DIM } from './ui'

const CALL_TIMEOUT_MS = 8_000
const STALE_MS = 60_000
const CLOCK_MS = 15_000
/** How long «Marked» stays before the list comes back. */
const DONE_MS = 2_500

export interface GlassesDeps {
  origin: string
  t: Strings
  lang: Lang
  /** The stored key, '' when there is none. */
  getKey: () => Promise<string>
  fetcher?: typeof fetch
  now?: () => number
}

/** The date and the time on the main screen, in Moscow, as the server counts its days. */
export function moment(ms: number, lang: Lang): { date: string; clock: string } {
  const at = new Date(ms)
  const date = new Intl.DateTimeFormat(lang, { weekday: 'long', day: 'numeric', month: 'long', timeZone: 'Europe/Moscow' }).format(at)
  const clock = new Intl.DateTimeFormat(lang, { hour: '2-digit', minute: '2-digit', hourCycle: 'h23', timeZone: 'Europe/Moscow' }).format(at)
  return { date: date.charAt(0).toUpperCase() + date.slice(1), clock }
}

/** The glasses' screens: the main one with four tiles, a list for each, and one thing of a list. */
export class Glasses {
  private screen: Screen
  private home: Home | null = null
  private selected = 0
  private created = false
  /** When the screen's data was loaded, and the main screen's counts: a section's load does not freshen those. */
  private lastLoad = 0
  private homeAt = 0
  private chain: Promise<unknown> = Promise.resolve()
  private unsubscribe: (() => void) | null = null
  private ticker: ReturnType<typeof setInterval> | null = null

  constructor(
    private bridge: EvenAppBridge,
    private deps: GlassesDeps,
  ) {
    this.screen = this.homeScreen()
  }

  private now = () => (this.deps.now ?? Date.now)()

  /** Puts the first page up (once: every later screen is a rebuild), starts listening, loads the main screen. */
  async start(): Promise<void> {
    await this.enqueue(() => this.show(this.screen))
    this.unsubscribe = this.bridge.onEvenHubEvent((e) => this.onEvent(e as GlassesEvent))
    this.ticker = setInterval(() => void this.tick(), CLOCK_MS)
    await this.refresh()
  }

  /** Loads again what the screen shows: the main screen's counts, or the section's list. */
  refresh(): Promise<void> {
    return this.enqueue(async () => {
      const section = this.sectionOf(this.screen)
      this.screen = section ? await this.load(section) : await this.loadHome()
      await this.show(this.screen)
    })
  }

  private sectionOf(screen: Screen): Section | null {
    switch (screen.kind) {
      case 'home':
        return null
      case 'message':
        return screen.from === 'home' ? null : screen.from
      case 'deadlines':
      case 'deadline':
      case 'confirm':
        return 'deadlines'
      case 'grades':
      case 'course':
        return 'grades'
      case 'news':
      case 'article':
        return 'news'
      case 'rooms':
        return 'rooms'
    }
  }

  private async api(): Promise<Api | Failure> {
    const key = await this.deps.getKey()
    if (!key) return { ok: false, reason: 'unauthorized', message: this.deps.t.needKey }
    return new Api(this.deps.origin, key, this.deps.fetcher, this.deps.lang)
  }

  private failed(f: Failure, from: Section | 'home'): Screen {
    const { t } = this.deps
    const text = f.message ?? (f.reason === 'unauthorized' ? t.badKey : t.offline)
    return { kind: 'message', text, from }
  }

  private homeScreen(): Screen {
    return { kind: 'home', home: this.home, selected: this.selected, ...moment(this.now(), this.deps.lang) }
  }

  private async loadHome(): Promise<Screen> {
    const api = await this.api()
    if (!(api instanceof Api)) return this.failed(api, 'home')
    const got = await api.home()
    if (!got.ok) return this.failed(got, 'home')
    this.home = got.value
    this.lastLoad = this.homeAt = this.now()
    return this.homeScreen()
  }

  private async load(section: Section): Promise<Screen> {
    const { t } = this.deps
    const api = await this.api()
    if (!(api instanceof Api)) return this.failed(api, section)
    const empty = (text: string): Screen => ({ kind: 'message', text, from: section })
    const fail = (got: Fetched<unknown>) => (got.ok ? null : this.failed(got, section))
    this.lastLoad = this.now()
    switch (section) {
      case 'deadlines': {
        const got = await api.deadlines()
        if (!got.ok) return fail(got)!
        return got.value.length ? { kind: 'deadlines', items: got.value, shown: shownOf(got.value.length) } : empty(t.noDeadlines)
      }
      case 'grades': {
        const got = await api.grades()
        if (!got.ok) return fail(got)!
        return got.value.length ? { kind: 'grades', courses: got.value, shown: shownOf(got.value.length) } : empty(t.noGrades)
      }
      case 'news': {
        const got = await api.news()
        if (!got.ok) return fail(got)!
        return got.value.length ? { kind: 'news', items: got.value, shown: shownOf(got.value.length) } : empty(t.noNews)
      }
      case 'rooms': {
        const got = await api.rooms()
        if (!got.ok) return fail(got)!
        return got.value.items.length ? { kind: 'rooms', rooms: got.value, shown: shownOf(got.value.items.length) } : empty(t.noRooms)
      }
    }
  }

  private onEvent(event: GlassesEvent): void {
    const intent = route(event, this.screen)
    if (!intent) return
    switch (intent.kind) {
      case 'move':
        void this.enqueue(() => this.move(intent.by))
        break
      case 'open':
        void this.enqueue(async () => {
          const s = this.screen
          if (s.kind === 'home') {
            this.selected = intent.index
            this.screen = await this.load(SECTIONS[intent.index])
          } else if (s.kind === 'deadlines') this.screen = { ...s, kind: 'deadline', index: intent.index }
          else if (s.kind === 'grades') this.screen = { ...s, kind: 'course', index: intent.index }
          else if (s.kind === 'news') this.screen = { ...s, kind: 'article', index: intent.index }
          else return
          await this.show(this.screen)
        })
        break
      case 'back':
        void this.enqueue(async () => {
          const s = this.screen
          if (s.kind === 'deadline') this.screen = { kind: 'deadlines', items: s.items, shown: s.shown }
          else if (s.kind === 'confirm') this.screen = { ...s, kind: 'deadline' }
          else if (s.kind === 'course') this.screen = { kind: 'grades', courses: s.courses, shown: s.shown }
          else if (s.kind === 'article') this.screen = { kind: 'news', items: s.items, shown: s.shown }
          else this.screen = this.now() - this.homeAt > STALE_MS || !this.home ? await this.loadHome() : this.homeScreen()
          await this.show(this.screen)
        })
        break
      case 'ask-done':
        void this.enqueue(async () => {
          if (this.screen.kind !== 'deadline') return
          this.screen = { ...this.screen, kind: 'confirm' }
          await this.show(this.screen)
        })
        break
      case 'done':
        void this.enqueue(() => this.markDone())
        break
      case 'refresh':
        void this.refresh()
        break
      case 'exit':
        // The system's own confirmation: nothing is cleaned up here, since the user may cancel it.
        void this.enqueue(() => this.call(this.bridge.shutDownPageContainer(1)))
        break
      case 'foreground':
        // Do not pull what is being read from under the reader: only a list or the main screen is brought up to date.
        if (this.now() - this.lastLoad > STALE_MS && ['home', 'deadlines', 'grades', 'news', 'rooms', 'message'].includes(this.screen.kind)) {
          void this.refresh()
        }
        break
      case 'teardown':
        this.unsubscribe?.()
        this.unsubscribe = null
        if (this.ticker) clearInterval(this.ticker)
        this.ticker = null
        break
    }
  }

  /**
   * A swipe on the main screen: the light moves to the next tile without a rebuild (a rebuild flickers). The text
   * first, at once; then the two icons, which take a picture's trip each.
   */
  private async move(by: 1 | -1): Promise<void> {
    if (this.screen.kind !== 'home') return
    const was = this.selected
    this.selected = (was + by + SECTIONS.length) % SECTIONS.length
    this.screen = { ...this.screen, selected: this.selected }
    const both = [was, this.selected]
    for (const i of both) {
      await this.upgrade(TILE_ID + i, `tile${i}`, tileText(i, this.home, this.deps.t), i === this.selected ? BRIGHT : DIM)
    }
    for (const i of both) {
      await this.paint({ id: TILE_ICON_ID + i, name: `icon${i}`, art: { kind: 'tile', icon: SECTIONS[i], lit: i === this.selected } })
    }
  }

  private async markDone(): Promise<void> {
    const s = this.screen
    if (s.kind !== 'confirm') return
    const api = await this.api()
    if (!(api instanceof Api)) {
      this.screen = this.failed(api, 'deadlines')
      return this.show(this.screen)
    }
    const got = await api.done(s.items[s.index].id)
    if (!got.ok) {
      this.screen = this.failed(got, 'deadlines')
      return this.show(this.screen)
    }
    this.homeAt = 0 // the main screen's counts are old now
    const shown: Screen = { kind: 'message', text: this.deps.t.doneOk, from: 'deadlines', icon: 'done' }
    this.screen = shown
    await this.show(shown)
    setTimeout(() => {
      // Back to the list, unless the user has gone somewhere already.
      if (this.screen === shown) void this.refresh()
    }, DONE_MS)
  }

  /** The clock on the main screen, kept in place with no rebuild. */
  private tick(): Promise<void> {
    return this.enqueue(async () => {
      if (this.screen.kind !== 'home') return
      const m = moment(this.now(), this.deps.lang)
      if (m.clock !== this.screen.clock) await this.upgrade(3, 'clock', m.clock)
      if (m.date !== this.screen.date) await this.upgrade(2, 'date', m.date)
      this.screen = { ...this.screen, ...m }
    })
  }

  private async upgrade(containerID: number, containerName: string, content: string, textColor?: number): Promise<void> {
    const ok = await this.call(
      this.bridge.textContainerUpgrade({ containerID, containerName, content, contentOffset: 0, contentLength: 0, textColor } as never),
    )
    if (!ok) throw new Error(`textContainerUpgrade ${containerName} failed`)
  }

  private async show(screen: Screen): Promise<void> {
    const { pictures, ...spec } = build(screen, this.deps.t)
    if (!this.created) {
      const result = await this.call(this.bridge.createStartUpPageContainer(new CreateStartUpPageContainer(spec)))
      if (result !== 0) throw new Error(`createStartUpPageContainer: ${result}`)
      this.created = true
    } else {
      const ok = await this.call(this.bridge.rebuildPageContainer(new RebuildPageContainer(spec)))
      if (!ok) throw new Error('rebuildPageContainer failed')
    }
    // An image container starts empty; pictures go one at a time, never two at once.
    for (const p of pictures) await this.paint(p)
  }

  /** Draws a picture and sends it; a picture that fails leaves its box empty, and the screen works on. */
  private async paint(p: Picture): Promise<void> {
    const a = p.art
    const bitmap = a.kind === 'icon' ? icon(a.icon, a.lit ? LIT : DIMMED) : a.kind === 'tile' ? tileArt(a.icon, a.lit) : bars(a.works)
    const update = new ImageRawDataUpdate({ containerID: p.id, containerName: p.name, imageData: Array.from(png(bitmap)) })
    const result = await this.call(this.bridge.updateImageRawData(update)).catch((e: unknown) => String(e))
    if (result !== 'success') console.warn(`glasses: picture ${p.name}: ${String(result)}`)
  }

  /** A single flaky hop can hang a bridge call for ~30 s: none is awaited for longer than this. */
  private async call<T>(p: Promise<T>): Promise<T> {
    let timer: ReturnType<typeof setTimeout> | undefined
    const timeout = new Promise<never>((_, reject) => {
      timer = setTimeout(() => reject(new Error('bridge call timed out')), CALL_TIMEOUT_MS)
    })
    try {
      return await Promise.race([p, timeout])
    } finally {
      clearTimeout(timer)
    }
  }

  /** Bridge calls go one at a time: concurrent renders can crash the link. */
  private enqueue(job: () => Promise<unknown>): Promise<void> {
    const run = this.chain.then(job).catch((e) => console.error('glasses:', e instanceof Error ? e.message : e))
    this.chain = run
    return run as Promise<void>
  }
}
