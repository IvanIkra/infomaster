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

export type Fetched =
  | { ok: true; items: Deadline[] }
  | { ok: false; reason: 'unauthorized' | 'offline' }

/** The key shape the server accepts (EVENHUB_KEY: 16 or more of A-Za-z0-9_-). */
export const KEY_PATTERN = /^[A-Za-z0-9_-]{16,}$/

const TIMEOUT_MS = 15_000

/** GET /evenhub/deadlines. The key travels in the query, as the server wants it, and is never logged. */
export async function fetchDeadlines(origin: string, key: string, fetcher: typeof fetch = fetch): Promise<Fetched> {
  const ctl = new AbortController()
  const timer = setTimeout(() => ctl.abort(), TIMEOUT_MS)
  try {
    const res = await fetcher(`${origin}/evenhub/deadlines?key=${encodeURIComponent(key)}`, {
      signal: ctl.signal,
      headers: { Accept: 'application/json' },
    })
    if (res.status === 401) return { ok: false, reason: 'unauthorized' }
    if (!res.ok) return { ok: false, reason: 'offline' }
    const body: unknown = await res.json()
    return { ok: true, items: parseItems(body) }
  } catch {
    return { ok: false, reason: 'offline' }
  } finally {
    clearTimeout(timer)
  }
}

export function parseItems(body: unknown): Deadline[] {
  const raw = (body as { items?: unknown })?.items
  if (!Array.isArray(raw)) throw new Error('no items')
  const str = (v: unknown) => (typeof v === 'string' ? v : '')
  return raw.map((r) => {
    const o = (r ?? {}) as Record<string, unknown>
    return {
      id: str(o.id),
      course: str(o.course),
      title: str(o.title),
      due: str(o.due),
      due_text: str(o.due_text),
      overdue: o.overdue === true,
      source: str(o.source),
      link: str(o.link),
    }
  })
}
