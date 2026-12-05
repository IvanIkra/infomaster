import { CreateStartUpPageContainer, RebuildPageContainer, type EvenAppBridge } from '@evenrealities/even_hub_sdk'
import { fetchDeadlines, type Deadline, type Fetched } from './api'
import { listNames } from './format'
import type { Strings } from './i18n'
import { build, route, type GlassesEvent, type Screen } from './screens'

const CALL_TIMEOUT_MS = 8_000
const STALE_MS = 60_000

export interface GlassesDeps {
  origin: string
  t: Strings
  /** The stored key, '' when there is none. */
  getKey: () => Promise<string>
  fetcher?: typeof fetch
  now?: () => number
}

/** The glasses' screens: a list of deadlines, one deadline's details, and a text for what is wrong. */
export class Glasses {
  private screen: Screen
  private items: Deadline[] = []
  private created = false
  private lastLoad = 0
  private chain: Promise<unknown> = Promise.resolve()
  private unsubscribe: (() => void) | null = null

  constructor(
    private bridge: EvenAppBridge,
    private deps: GlassesDeps,
  ) {
    this.screen = { kind: 'message', text: deps.t.loading }
  }

  /** Puts the first page up (once: every later screen is a rebuild), starts listening, loads the deadlines. */
  async start(): Promise<void> {
    await this.enqueue(() => this.show(this.screen))
    this.unsubscribe = this.bridge.onEvenHubEvent((e) => this.onEvent(e as GlassesEvent))
    await this.refresh()
  }

  refresh(): Promise<void> {
    return this.enqueue(async () => {
      this.screen = await this.load()
      await this.show(this.screen)
    })
  }

  private async load(): Promise<Screen> {
    const { t } = this.deps
    const key = await this.deps.getKey()
    if (!key) return { kind: 'message', text: t.needKey }
    const got: Fetched = await fetchDeadlines(this.deps.origin, key, this.deps.fetcher)
    if (!got.ok) return { kind: 'message', text: got.reason === 'unauthorized' ? t.badKey : t.offline }
    this.items = got.items
    this.lastLoad = (this.deps.now ?? Date.now)()
    return this.listScreen()
  }

  private listScreen(): Screen {
    if (this.items.length === 0) return { kind: 'message', text: this.deps.t.noDeadlines }
    return { kind: 'list', items: this.items, shown: listNames(this.items, this.deps.t).shown }
  }

  private onEvent(event: GlassesEvent): void {
    const intent = route(event, this.screen)
    if (!intent) return
    switch (intent.kind) {
      case 'open':
        void this.enqueue(async () => {
          if (this.screen.kind !== 'list') return
          this.screen = { kind: 'detail', items: this.screen.items, shown: this.screen.shown, index: intent.index }
          await this.show(this.screen)
        })
        break
      case 'back':
        void this.enqueue(async () => {
          this.screen = this.listScreen()
          await this.show(this.screen)
        })
        break
      case 'refresh':
        void this.refresh()
        break
      case 'exit':
        // The system's own confirmation: nothing is cleaned up here, since the user may cancel it.
        void this.enqueue(() => this.call(this.bridge.shutDownPageContainer(1)))
        break
      case 'foreground':
        if (this.screen.kind === 'detail') {
          // Do not pull the details from under the reader: bring the data up to date for the way back.
          void this.enqueue(async () => {
            if ((this.deps.now ?? Date.now)() - this.lastLoad > STALE_MS) await this.load()
          })
        } else if ((this.deps.now ?? Date.now)() - this.lastLoad > STALE_MS) {
          void this.refresh()
        }
        break
      case 'teardown':
        this.unsubscribe?.()
        this.unsubscribe = null
        break
    }
  }

  private async show(screen: Screen): Promise<void> {
    const spec = build(screen, this.deps.t)
    if (!this.created) {
      const result = await this.call(this.bridge.createStartUpPageContainer(new CreateStartUpPageContainer(spec)))
      if (result !== 0) throw new Error(`createStartUpPageContainer: ${result}`)
      this.created = true
    } else {
      const ok = await this.call(this.bridge.rebuildPageContainer(new RebuildPageContainer(spec)))
      if (!ok) throw new Error('rebuildPageContainer failed')
    }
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
