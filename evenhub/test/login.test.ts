import { describe, expect, it } from 'vitest'
import { codeOf, Login } from '../src/login'

/** A fetch that answers from a table and records what was asked. */
function fake(answers: Record<string, [number, unknown]>) {
  const asked: { url: string; method?: string; body?: unknown; headers?: unknown }[] = []
  const fetcher = (async (input: string, init?: RequestInit) => {
    asked.push({ url: input, method: init?.method, body: init?.body, headers: init?.headers })
    const path = new URL(input).pathname
    const [status, body] = answers[path] ?? [404, {}]
    return new Response(JSON.stringify(body), { status })
  }) as unknown as typeof fetch
  return { fetcher, asked }
}

describe('the sign-in', () => {
  const origin = 'https://example.test'

  it('turns a code into a session, in simple requests (no own header, so no preflight)', async () => {
    const { fetcher, asked } = fake({ '/evenhub/login/code': [200, { key: 'made-up-session-token-0001' }] })
    const got = await new Login(origin, 'en', fetcher).code('123456')
    expect(got).toEqual({ ok: true, value: 'made-up-session-token-0001' })
    expect(asked[0].url).toBe('https://example.test/evenhub/login/code?lang=en')
    expect(asked[0].method).toBe('POST')
    expect(asked[0].body).toBe('{"code":"123456"}')
    expect(asked[0].headers).toBeUndefined()
  })

  it('shows the server’s refusal as it is, and tells an unreachable server apart', async () => {
    const { fetcher } = fake({ '/evenhub/login/code': [400, { error: 'Wrong code.' }], '/evenhub/login/link': [503, {}] })
    const login = new Login(origin, 'en', fetcher)
    expect(await login.code('000000')).toEqual({ ok: false, message: 'Wrong code.', offline: false })
    expect(await login.link()).toEqual({ ok: false, message: '', offline: true })
    const down = new Login(origin, 'en', (async () => {
      throw new TypeError('network')
    }) as unknown as typeof fetch)
    expect(await down.send()).toEqual({ ok: false, message: '', offline: true })
  })

  it('takes only a Telegram link, and reads the wait states', async () => {
    const { fetcher } = fake({ '/evenhub/login/link': [200, { url: 'https://evil.example/x', wait: 'w' }] })
    expect((await new Login(origin, 'en', fetcher).link()).ok).toBe(false)
    const good = fake({
      '/evenhub/login/link': [200, { url: 'https://t.me/example_bot?start=g2-abc', wait: 'secret' }],
      '/evenhub/login/wait': [200, { state: 'done', key: 'made-up-session-token-0002' }],
    })
    const login = new Login(origin, 'en', good.fetcher)
    expect(await login.link()).toEqual({ ok: true, value: { url: 'https://t.me/example_bot?start=g2-abc', wait: 'secret' } })
    expect(await login.wait('secret')).toEqual({ ok: true, value: { state: 'done', key: 'made-up-session-token-0002' } })
    expect(good.asked[1].url).toBe('https://example.test/evenhub/login/wait?lang=en&wait=secret')
    for (const [body, state] of [
      [{ state: 'waiting' }, 'waiting'],
      [{ state: 'done' }, 'expired'], // done with no key is no session
      [{ state: 'odd' }, 'expired'],
    ] as const) {
      const one = fake({ '/evenhub/login/wait': [200, body] })
      expect(await new Login(origin, 'en', one.fetcher).wait('w')).toEqual({ ok: true, value: { state } })
    }
  })

  it('reads six digits out of whatever was typed or pasted', () => {
    expect(codeOf('123 456')).toBe('123456')
    expect(codeOf('123456 is the code to log in')).toBe('123456')
    expect(codeOf('12345')).toBe('')
    expect(codeOf('1234567')).toBe('')
  })
})
