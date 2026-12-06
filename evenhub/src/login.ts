// The sign-in through the bot (the server's login.go, D108): a code the bot sends, or a link that opens the bot, where
// pressing Start signs the plugin in. Either gives a session token, saved as the key: the widget reads it from there.
// Every request is a simple one (no own header, the body text/plain), so the page's browser asks no preflight.

export type LoginResult<T> = { ok: true; value: T } | { ok: false; message: string; offline: boolean }

export interface Link {
  url: string
  wait: string
}

export type WaitState = { state: 'waiting' } | { state: 'done'; key: string } | { state: 'expired' }

const TIMEOUT_MS = 15_000

export class Login {
  constructor(
    private origin: string,
    private lang = 'en',
    // a bare fetch kept as a field would be called on this object, which a browser refuses (Illegal invocation)
    private fetcher: typeof fetch = (input, init) => fetch(input, init),
  ) {}

  /** Has the bot send the owner a code. */
  send = () => this.call('POST', '/evenhub/login/send', {}, undefined, () => true)

  /** The code for a session: its token. */
  code = (code: string) =>
    this.call('POST', '/evenhub/login/code', {}, JSON.stringify({ code }), (b) => {
      const key = field(b, 'key')
      if (!key) throw new Error('no key')
      return key
    })

  /** A new link to the bot and the secret to wait on it with. */
  link = () =>
    this.call('POST', '/evenhub/login/link', {}, undefined, (b): Link => {
      const url = field(b, 'url')
      const wait = field(b, 'wait')
      if (!url.startsWith('https://t.me/') || !wait) throw new Error('no link')
      return { url, wait }
    })

  /** Whether the owner pressed Start in the bot yet. */
  wait = (wait: string) =>
    this.call('GET', '/evenhub/login/wait', { wait }, undefined, (b): WaitState => {
      const state = field(b, 'state')
      if (state === 'done' && field(b, 'key')) return { state, key: field(b, 'key') }
      return state === 'waiting' ? { state } : { state: 'expired' }
    })

  private async call<T>(
    method: string,
    path: string,
    params: Record<string, string>,
    body: string | undefined,
    parse: (body: unknown) => T,
  ): Promise<LoginResult<T>> {
    const query = new URLSearchParams({ lang: this.lang, ...params })
    const ctl = new AbortController()
    const timer = setTimeout(() => ctl.abort(), TIMEOUT_MS)
    try {
      const res = await this.fetcher(`${this.origin}${path}?${query}`, { method, body, signal: ctl.signal })
      const json: unknown = await res.json().catch(() => ({}))
      if (!res.ok) return { ok: false, message: field(json, 'error'), offline: res.status >= 500 && !field(json, 'error') }
      return { ok: true, value: parse(json) }
    } catch {
      return { ok: false, message: '', offline: true }
    } finally {
      clearTimeout(timer)
    }
  }
}

function field(body: unknown, name: string): string {
  const v = body && typeof body === 'object' ? (body as Record<string, unknown>)[name] : undefined
  return typeof v === 'string' ? v : ''
}

/** Six digits, whatever the owner typed around them (spaces, a pasted message). */
export function codeOf(typed: string): string {
  const digits = typed.replace(/\D/g, '')
  return digits.length === 6 ? digits : ''
}
