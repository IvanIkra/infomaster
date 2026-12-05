import { describe, expect, it, vi } from 'vitest'
import { Glasses } from '../src/glasses'
import { strings } from '../src/i18n'
import type { GlassesEvent } from '../src/screens'
import { jsonResponse, sample } from './fixtures'

const ru = strings('ru')

function setup(opts: { key?: string; fetcher?: typeof fetch; now?: () => number } = {}) {
  let listener: (e: GlassesEvent) => void = () => {}
  const created: unknown[] = []
  const rebuilt: any[] = []
  const bridge = {
    createStartUpPageContainer: vi.fn(async (c: unknown) => (created.push(c), 0)),
    rebuildPageContainer: vi.fn(async (c: unknown) => (rebuilt.push(c), true)),
    shutDownPageContainer: vi.fn(async () => true),
    onEvenHubEvent: vi.fn((cb: (e: GlassesEvent) => void) => {
      listener = cb
      return () => {
        listener = () => {}
      }
    }),
  }
  const fetcher = opts.fetcher ?? vi.fn(async () => jsonResponse({ items: sample }))
  const glasses = new Glasses(bridge as never, {
    origin: 'https://infomaster.example',
    t: ru,
    getKey: async () => opts.key ?? 'a-long-enough-key-0123',
    fetcher: fetcher as typeof fetch,
    now: opts.now,
  })
  const send = async (e: GlassesEvent) => {
    listener(e)
    await new Promise((r) => setTimeout(r, 0))
    await glasses['chain']
  }
  return { bridge, created, rebuilt, glasses, send, fetcher: fetcher as ReturnType<typeof vi.fn> }
}

describe('Glasses', () => {
  it('creates the page once, then shows the list by a rebuild', async () => {
    const { bridge, created, rebuilt, glasses } = setup()
    await glasses.start()
    expect(created).toHaveLength(1)
    expect(bridge.createStartUpPageContainer).toHaveBeenCalledTimes(1)
    expect(rebuilt).toHaveLength(1)
    expect(rebuilt[0].listObject[0].itemContainer.itemName).toHaveLength(4)
  })

  it('asks the server with the stored key', async () => {
    const { glasses, fetcher } = setup({ key: 'k-0123456789abcdef' })
    await glasses.start()
    expect(fetcher.mock.calls[0][0]).toBe('https://infomaster.example/evenhub/deadlines?key=k-0123456789abcdef')
  })

  it('opens a deadline on a press, goes back on a double press, and exits from the list by the system dialog', async () => {
    const { bridge, rebuilt, glasses, send } = setup()
    await glasses.start()
    await send({ listEvent: { currentSelectItemIndex: 1 } })
    expect(rebuilt.at(-1).textObject[0].content).toContain('ДЗ 3')
    await send({ sysEvent: { eventType: 3 } })
    expect(rebuilt.at(-1).listObject).toBeDefined()
    expect(bridge.shutDownPageContainer).not.toHaveBeenCalled()
    await send({ sysEvent: { eventType: 3 } })
    expect(bridge.shutDownPageContainer).toHaveBeenCalledWith(1)
  })

  it('keeps the menu on every rebuild', async () => {
    const { rebuilt, glasses, send } = setup()
    await glasses.start()
    await send({ listEvent: { currentSelectItemIndex: 0 } })
    await send({ sysEvent: {} })
    expect(rebuilt).toHaveLength(3)
    for (const page of rebuilt) expect(page.menuObject.menuItems[0].itemName).toBe('Обновить')
  })

  it('fetches again on «Refresh»', async () => {
    const { glasses, send, fetcher } = setup()
    await glasses.start()
    await send({ menuItemClickEvent: { itemID: 1 } })
    expect(fetcher).toHaveBeenCalledTimes(2)
  })

  it('says so when there is no key, and does not ask the server', async () => {
    const { rebuilt, glasses, fetcher } = setup({ key: '' })
    await glasses.start()
    expect(fetcher).not.toHaveBeenCalled()
    expect(rebuilt[0].textObject[0].content).toBe(ru.needKey)
  })

  it('says so when the server refuses the key or is out of reach', async () => {
    const refused = setup({ fetcher: (async () => jsonResponse({}, 401)) as unknown as typeof fetch })
    await refused.glasses.start()
    expect(refused.rebuilt[0].textObject[0].content).toBe(ru.badKey)

    const down = setup({ fetcher: (async () => Promise.reject(new Error('net'))) as unknown as typeof fetch })
    await down.glasses.start()
    expect(down.rebuilt[0].textObject[0].content).toBe(ru.offline)
  })

  it('shows «no deadlines» for an empty list', async () => {
    const { rebuilt, glasses } = setup({ fetcher: (async () => jsonResponse({ items: [] })) as unknown as typeof fetch })
    await glasses.start()
    expect(rebuilt[0].textObject[0].content).toBe(ru.noDeadlines)
  })

  it('refreshes on coming back to the foreground only when the data is stale', async () => {
    let now = 1_000_000
    const { glasses, send, fetcher } = setup({ now: () => now })
    await glasses.start()
    now += 30_000
    await send({ sysEvent: { eventType: 4 } })
    expect(fetcher).toHaveBeenCalledTimes(1)
    now += 60_000
    await send({ sysEvent: { eventType: 4 } })
    expect(fetcher).toHaveBeenCalledTimes(2)
  })
})
