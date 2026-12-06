// The server's routes for the plugin (go/internal/outputs/evenhub). Every one takes the key in the query; the strings
// come ready to show, in the language asked for (else the server's app's).

export interface Deadline {
  id: string
  course: string
  title: string
  due: string
  due_text: string
  overdue: boolean
  source: string
  link: string
}

/** The main screen's tiles, counted by the server. */
export interface Home {
  deadlines: { count: number; overdue: number; next: string }
  grades: { new: number; latest: string }
  news: { count: number; latest: string }
}

export interface Work {
  label: string
  value: string
  new: boolean
  pending: boolean
}

export interface CourseGrades {
  title: string
  /** The course's grade now, as its gradebook counts it; '' when none is counted. */
  now: string
  new: number
  works: Work[]
}

export interface NewsItem {
  id: number
  chat: string
  when: string
  short: string
  full: string
}

export interface Room {
  name: string
  until: string
}

export interface Rooms {
  building: string
  from: string
  to: string
  items: Room[]
}

export type Failure = { ok: false; reason: 'unauthorized' | 'offline' | 'refused'; message?: string }
export type Fetched<T> = { ok: true; value: T } | Failure

/** The key shape the server accepts (EVENHUB_KEY: 16 or more of A-Za-z0-9_-). */
export const KEY_PATTERN = /^[A-Za-z0-9_-]{16,}$/

const TIMEOUT_MS = 15_000

export class Api {
  constructor(
    private origin: string,
    private key: string,
    // a bare fetch kept as a field would be called on this object, which a browser refuses (Illegal invocation)
    private fetcher: typeof fetch = (input, init) => fetch(input, init),
    private lang = '',
  ) {}

  deadlines = () => this.call('GET', '/evenhub/deadlines', {}, parseItems)
  home = () => this.call('GET', '/evenhub/home', {}, parseHome)
  grades = () => this.call('GET', '/evenhub/grades', {}, (b) => array(b, 'courses').map(parseCourse))
  news = () => this.call('GET', '/evenhub/news', {}, (b) => array(b, 'items').map(parseNews))
  rooms = () => this.call('GET', '/evenhub/rooms', {}, parseRooms)

  /**
   * Hides a deadline as handed in (journaled on the server, undone in the web app). A simple request, no body and no
   * own header, so the page's browser asks no preflight.
   */
  done = (id: string) => this.call('POST', '/evenhub/done', { id }, () => true)

  /** The key travels in the query, as the server wants it, and is never logged. */
  private async call<T>(
    method: string,
    path: string,
    params: Record<string, string>,
    parse: (body: unknown) => T,
  ): Promise<Fetched<T>> {
    const query = new URLSearchParams({ key: this.key, ...(this.lang ? { lang: this.lang } : {}), ...params })
    const ctl = new AbortController()
    const timer = setTimeout(() => ctl.abort(), TIMEOUT_MS)
    try {
      const res = await this.fetcher(`${this.origin}${path}?${query}`, {
        method,
        signal: ctl.signal,
        headers: { Accept: 'application/json' },
      })
      if (res.status === 401) return { ok: false, reason: 'unauthorized' }
      if (res.status === 400) {
        const body = obj(await res.json().catch(() => ({})))
        return { ok: false, reason: 'refused', message: str(body.error) || undefined }
      }
      if (!res.ok) return { ok: false, reason: 'offline' }
      return { ok: true, value: parse(await res.json()) }
    } catch {
      return { ok: false, reason: 'offline' }
    } finally {
      clearTimeout(timer)
    }
  }
}

const str = (v: unknown) => (typeof v === 'string' ? v : '')
const num = (v: unknown) => (typeof v === 'number' && Number.isFinite(v) ? v : 0)
const obj = (v: unknown) => (v && typeof v === 'object' ? (v as Record<string, unknown>) : {})

function array(body: unknown, field: string): Record<string, unknown>[] {
  const raw = obj(body)[field]
  if (!Array.isArray(raw)) throw new Error(`no ${field}`)
  return raw.map(obj)
}

export function parseItems(body: unknown): Deadline[] {
  return array(body, 'items').map((o) => ({
    id: str(o.id),
    course: str(o.course),
    title: str(o.title),
    due: str(o.due),
    due_text: str(o.due_text),
    overdue: o.overdue === true,
    source: str(o.source),
    link: str(o.link),
  }))
}

export function parseHome(body: unknown): Home {
  const o = obj(body)
  const d = obj(o.deadlines)
  const g = obj(o.grades)
  const n = obj(o.news)
  return {
    deadlines: { count: num(d.count), overdue: num(d.overdue), next: str(d.next) },
    grades: { new: num(g.new), latest: str(g.latest) },
    news: { count: num(n.count), latest: str(n.latest) },
  }
}

function parseCourse(o: Record<string, unknown>): CourseGrades {
  const works = Array.isArray(o.works) ? o.works.map(obj) : []
  return {
    title: str(o.title),
    now: str(o.now),
    new: num(o.new),
    works: works.map((w) => ({ label: str(w.label), value: str(w.value), new: w.new === true, pending: w.pending === true })),
  }
}

function parseNews(o: Record<string, unknown>): NewsItem {
  return { id: num(o.id), chat: str(o.chat), when: str(o.when), short: str(o.short), full: str(o.full) }
}

export function parseRooms(body: unknown): Rooms {
  const o = obj(body)
  return {
    building: str(o.building),
    from: str(o.from),
    to: str(o.to),
    items: array(body, 'items').map((r) => ({ name: str(r.name), until: str(r.until) })),
  }
}
