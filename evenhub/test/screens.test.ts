import { describe, expect, it } from 'vitest'
import { strings } from '../src/i18n'
import { build, MENU_REFRESH, route, type Screen } from '../src/screens'
import { sample } from './fixtures'

const ru = strings('ru')
const list: Screen = { kind: 'list', items: sample, shown: sample.length }
const detail: Screen = { kind: 'detail', items: sample, shown: sample.length, index: 1 }
const message: Screen = { kind: 'message', text: 'Сроков нет' }

describe('build', () => {
  it('puts a list up with one name per deadline and takes the input with it', () => {
    const spec = build(list, ru)
    const l = spec.listObject![0]
    expect(spec.containerTotalNum).toBe(1)
    expect(l.isEventCapture).toBe(1)
    expect(l.itemContainer!.itemCount).toBe(4)
    expect(l.itemContainer!.itemName).toHaveLength(4)
  })

  it('shows one deadline as a text that takes the input', () => {
    const t = build(detail, ru).textObject![0]
    expect(t.isEventCapture).toBe(1)
    expect(t.content).toContain('ДЗ 3')
  })

  it('carries the refresh item of the menu on every screen, since a rebuild replaces the menu', () => {
    for (const screen of [list, detail, message]) {
      expect(build(screen, ru).menuObject.menuItems).toEqual([
        expect.objectContaining({ itemName: 'Обновить', itemID: MENU_REFRESH }),
      ])
    }
  })

  it('keeps the menu label within the 32 bytes the OS allows', () => {
    for (const lang of ['ru', 'en'] as const) {
      const name = build(message, strings(lang)).menuObject.menuItems![0].itemName!
      expect(new TextEncoder().encode(name).length).toBeLessThanOrEqual(32)
    }
  })
})

describe('route', () => {
  it('opens the pressed deadline, reading the index that arrives as undefined for 0', () => {
    expect(route({ listEvent: { currentSelectItemIndex: 2 } }, list)).toEqual({ kind: 'open', index: 2 })
    expect(route({ listEvent: {} }, list)).toEqual({ kind: 'open', index: 0 })
  })

  it('leaves the «… ещё N» line of a long list alone', () => {
    const long: Screen = { kind: 'list', items: sample, shown: 3 }
    expect(route({ listEvent: { currentSelectItemIndex: 3 } }, long)).toBeNull()
  })

  it('goes back from the details by a press or a double press', () => {
    expect(route({ sysEvent: {} }, detail)).toEqual({ kind: 'back' })
    expect(route({ sysEvent: { eventType: 3 } }, detail)).toEqual({ kind: 'back' })
  })

  it('asks for the system exit dialog on a double press at the root', () => {
    expect(route({ sysEvent: { eventType: 3 } }, list)).toEqual({ kind: 'exit' })
    expect(route({ sysEvent: { eventType: 3 } }, message)).toEqual({ kind: 'exit' })
  })

  it('refreshes from the menu on any screen, and on a press of a message', () => {
    for (const screen of [list, detail, message]) {
      expect(route({ menuItemClickEvent: { itemID: MENU_REFRESH } }, screen)).toEqual({ kind: 'refresh' })
    }
    expect(route({ sysEvent: {} }, message)).toEqual({ kind: 'refresh' })
    expect(route({ menuItemClickEvent: { itemID: 9 } }, list)).toBeNull()
  })

  it('does not take a foreground event for a press', () => {
    expect(route({ sysEvent: { eventType: 4 } }, detail)).toEqual({ kind: 'foreground' })
    expect(route({ sysEvent: { eventType: 5 } }, detail)).toBeNull()
  })

  it('lets go of the listener when the system exits', () => {
    expect(route({ sysEvent: { eventType: 7 } }, list)).toEqual({ kind: 'teardown' })
    expect(route({ sysEvent: { eventType: 6 } }, list)).toEqual({ kind: 'teardown' })
  })

  it('ignores swipes of a text (the firmware scrolls it) and scroll events of a list', () => {
    expect(route({ textEvent: { eventType: 1 } }, detail)).toBeNull()
    expect(route({ listEvent: { eventType: 2, currentSelectItemIndex: 1 } }, list)).toBeNull()
  })
})
