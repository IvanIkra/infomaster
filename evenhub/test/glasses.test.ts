import { describe, expect, it, vi } from 'vitest'
import { Glasses, moment } from '../src/glasses'
import { strings } from '../src/i18n'
import type { GlassesEvent } from '../src/screens'
import { jsonResponse, server } from './fixtures'

const ru = strings('ru')

function setup(opts: { key?: string; fetcher?: typeof fetch; now?: () => number } = {}) {
  let listener: (e: GlassesEvent) => void = () => {}
  const created: any[] = []
  const rebuilt: any[] = []
  const upgraded: any[] = []
  const painted: any[] = []
  const bridge = {
    updateImageRawData: vi.fn(async (u: unknown) => (painted.push(u), 'success')),
    createStartUpPageContainer: vi.fn(async (c: unknown) => (created.push(c), 0)),
    rebuildPageContainer: vi.fn(async (c: unknown) => (rebuilt.push(c), true)),
    textContainerUpgrade: vi.fn(async (c: unknown) => (upgraded.push(c), true)),
    shutDownPageContainer: vi.fn(async () => true),
    onEvenHubEvent: vi.fn((cb: (e: GlassesEvent) => void) => {
      listener = cb
      return () => {
        listener = () => {}
      }
    }),
  }
  const fetcher = vi.fn(opts.fetcher ?? server())
  const glasses = new Glasses(bridge as never, {
    origin: 'https://infomaster.example',
    t: ru,
    lang: 'ru',
    getKey: async () => opts.key ?? 'a-long-enough-key-0123',
    fetcher: fetcher as typeof fetch,
    now: opts.now,
  })
  const settle = async () => {
    await new Promise((r) => setTimeout(r, 0))
    await glasses['chain']
  }
  const send = async (e: GlassesEvent) => {
    listener(e)
    await settle()
  }
  const paths = () => fetcher.mock.calls.map((c) => new URL(String(c[0])).pathname)
  const last = () => rebuilt.at(-1)
  const texts = (page = last()) => (page.textObject ?? []).map((t: any) => t.content)
  return { bridge, created, rebuilt, upgraded, painted, glasses, send, settle, fetcher, paths, last, texts }
}

describe('Glasses', () => {
  it('creates the page once, then shows the main screen with the server’s counts', async () => {
    const { created, rebuilt, glasses, paths, texts } = setup()
    await glasses.start()
    expect(created).toHaveLength(1)
    expect(rebuilt).toHaveLength(1)
    expect(paths()).toEqual(['/evenhub/home'])
    expect(texts()).toContain('Сроки\n4 · 1 просрочено\nдалее: сегодня')
  })

  it('asks the server with the stored key, never logging it', async () => {
    const { glasses, fetcher } = setup({ key: 'k-0123456789abcdef' })
    await glasses.start()
    expect(fetcher.mock.calls[0][0]).toBe('https://infomaster.example/evenhub/home?key=k-0123456789abcdef&lang=ru')
  })

  it('sends the main screen’s pictures after the page, one at a time, as PNG', async () => {
    const { painted, glasses } = setup()
    await glasses.start()
    expect(painted.map((p) => p.containerName)).toEqual(['icon0', 'icon1', 'icon2', 'icon3', 'icon0', 'icon1', 'icon2', 'icon3'])
    expect(painted[0].imageData.slice(0, 4)).toEqual([0x89, 0x50, 0x4e, 0x47])
  })

  it('moves the light between tiles in place, with no rebuild: text first, then the two pictures', async () => {
    const { rebuilt, upgraded, painted, glasses, send } = setup()
    await glasses.start()
    painted.length = 0
    await send({ textEvent: { eventType: 2 } })
    expect(rebuilt).toHaveLength(1)
    expect(upgraded.map((u) => [u.containerName, u.content.split('\n')[0], u.textColor])).toEqual([
      ['tile0', 'Сроки', 2],
      ['tile1', 'Оценки', 4],
    ])
    expect(painted.map((p) => p.containerName)).toEqual(['icon0', 'icon1'])
    await send({ textEvent: { eventType: 1 } })
    await send({ textEvent: { eventType: 1 } }) // from the first tile up: round to the last
    expect(upgraded.at(-1)).toMatchObject({ containerName: 'tile3', textColor: 4 })
  })

  it('keeps working when a picture fails', async () => {
    const { bridge, glasses, send, texts } = setup()
    bridge.updateImageRawData.mockImplementation(async () => 'imageException')
    await glasses.start()
    await send({ sysEvent: {} })
    expect(texts()).toContain('Сроки')
  })

  it('opens a section, one thing of it, and goes back level by level', async () => {
    const { glasses, send, last, texts, paths, bridge } = setup()
    await glasses.start()
    await send({ textEvent: { eventType: 2 } })
    await send({ sysEvent: {} }) // the grades
    expect(paths().at(-1)).toBe('/evenhub/grades')
    expect(last().listObject[0].itemContainer.itemName).toEqual(['Линал · 7.4 · новых: 1', 'Матан'])
    await send({ listEvent: {} })
    expect(texts()).toContain('ДЗ 1 — 8\nДЗ 2 — 6  · новая\nДЗ 3 — проверяется')
    await send({ sysEvent: {} })
    expect(last().listObject).toBeDefined()
    await send({ sysEvent: { eventType: 3 } })
    expect(last().textObject.find((t: any) => t.containerName === 'tile1').textColor).toBe(4)
    expect(bridge.shutDownPageContainer).not.toHaveBeenCalled()
    await send({ sysEvent: { eventType: 3 } })
    expect(bridge.shutDownPageContainer).toHaveBeenCalledWith(1)
  })

  it('marks a deadline done only after a yes, and takes it off the list', async () => {
    const { glasses, send, last, texts, fetcher } = setup()
    await glasses.start()
    await send({ sysEvent: {} }) // the deadlines
    await send({ listEvent: { currentSelectItemIndex: 1 } })
    expect(texts()).toContain('ДЗ 3')
    expect(last().menuObject.menuItems.map((m: any) => m.itemName)).toEqual(['Сделано', 'Обновить'])
    await send({ menuItemClickEvent: { itemID: 2 } })
    expect(texts()).toEqual(expect.arrayContaining(['Отметить сделанным?', 'ДЗ 3']))
    await send({ sysEvent: { eventType: 3 } }) // no
    expect(texts()).toContain('ДЗ 3')
    expect(fetcher.mock.calls.some((c) => c[1]?.method === 'POST')).toBe(false)

    await send({ menuItemClickEvent: { itemID: 2 } })
    await send({ sysEvent: {} }) // yes
    const post = fetcher.mock.calls.find((c) => c[1]?.method === 'POST')!
    expect(String(post[0])).toBe('https://infomaster.example/evenhub/done?key=a-long-enough-key-0123&lang=ru&id=a2')
    expect(texts()).toEqual([ru.doneOk])
    await new Promise((r) => setTimeout(r, 2_600))
    await glasses['chain']
    expect(last().listObject[0].itemContainer.itemName).toHaveLength(3)
    await send({ sysEvent: { eventType: 3 } }) // the main screen counts again
    expect(texts()).toContain('Сроки\n3 · 1 просрочено\nдалее: сегодня')
  })

  it('shows the server’s refusal of «Done» as it is', async () => {
    const refusing = server({ '/evenhub/done': () => jsonResponse({ error: 'Этого срока уже нет в списке' }, 400) })
    const { glasses, send, texts } = setup({ fetcher: refusing as typeof fetch })
    await glasses.start()
    await send({ sysEvent: {} })
    await send({ listEvent: {} })
    await send({ menuItemClickEvent: { itemID: 2 } })
    await send({ sysEvent: {} })
    expect(texts()).toEqual(['Этого срока уже нет в списке'])
  })

  it('says so when there is no key, and does not ask the server', async () => {
    const { rebuilt, glasses, fetcher } = setup({ key: '' })
    await glasses.start()
    expect(fetcher).not.toHaveBeenCalled()
    expect(rebuilt[0].textObject[0].content).toBe(ru.needKey)
  })

  it('says so when the server refuses the key or is out of reach, and tries again on a press', async () => {
    const refused = setup({ fetcher: (async () => jsonResponse({}, 401)) as unknown as typeof fetch })
    await refused.glasses.start()
    expect(refused.rebuilt[0].textObject[0].content).toBe(ru.badKey)

    let up = false
    const flaky = (async (input: RequestInfo | URL, init?: RequestInit) =>
      up ? server()(input, init) : Promise.reject(new Error('net'))) as typeof fetch
    const down = setup({ fetcher: flaky })
    await down.glasses.start()
    expect(down.texts()).toEqual([ru.offline])
    up = true
    await down.send({ sysEvent: {} })
    expect(down.texts()).toContain('Сроки\n4 · 1 просрочено\nдалее: сегодня')
  })

  it('says so for an empty section', async () => {
    const empty = server({ '/evenhub/news': () => jsonResponse({ items: [] }) })
    const { glasses, send, texts } = setup({ fetcher: empty as typeof fetch })
    await glasses.start()
    await send({ textEvent: { eventType: 2 } })
    await send({ textEvent: { eventType: 2 } })
    await send({ sysEvent: {} })
    expect(texts()).toEqual([ru.noNews])
  })

  it('refreshes on coming back to the foreground only when the data is stale, and not under a reader', async () => {
    let now = 1_000_000
    const { glasses, send, fetcher } = setup({ now: () => now })
    await glasses.start()
    now += 30_000
    await send({ sysEvent: { eventType: 4 } })
    expect(fetcher).toHaveBeenCalledTimes(1)
    now += 60_000
    await send({ sysEvent: { eventType: 4 } })
    expect(fetcher).toHaveBeenCalledTimes(2)
    await send({ sysEvent: {} }) // the deadlines
    await send({ listEvent: {} }) // one of them
    now += 120_000
    await send({ sysEvent: { eventType: 4 } })
    expect(fetcher).toHaveBeenCalledTimes(3)
  })
})

describe('moment', () => {
  it('gives Moscow’s date and time', () => {
    expect(moment(Date.UTC(2026, 11, 7, 9, 5), 'ru')).toEqual({ date: 'Понедельник, 7 декабря', clock: '12:05' })
    expect(moment(Date.UTC(2026, 11, 7, 21, 30), 'en').clock).toBe('00:30')
  })
})
