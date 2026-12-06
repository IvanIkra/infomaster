import { describe, expect, it } from 'vitest'
import { strings } from '../src/i18n'
import { build, MENU_DONE, MENU_REFRESH, route, type Screen } from '../src/screens'
import { courses, home, news, rooms, sample } from './fixtures'

const ru = strings('ru')
const main: Screen = { kind: 'home', home, selected: 1, date: 'Понедельник, 7 декабря', clock: '14:20' }
const deadlines: Screen = { kind: 'deadlines', items: sample, shown: sample.length }
const deadline: Screen = { kind: 'deadline', items: sample, shown: sample.length, index: 1 }
const confirm: Screen = { ...deadline, kind: 'confirm' }
const grades: Screen = { kind: 'grades', courses, shown: courses.length }
const course: Screen = { kind: 'course', courses, shown: courses.length, index: 0 }
const newsList: Screen = { kind: 'news', items: news, shown: news.length }
const article: Screen = { kind: 'article', items: news, shown: news.length, index: 0 }
const roomList: Screen = { kind: 'rooms', rooms, shown: rooms.items.length }
const message: Screen = { kind: 'message', text: 'Сроков нет', from: 'deadlines' }
const all = [main, deadlines, deadline, confirm, grades, course, newsList, article, roomList, message]

const captures = (screen: Screen) => {
  const spec = build(screen, ru)
  return [...(spec.listObject ?? []), ...(spec.textObject ?? [])].filter((c) => c.isEventCapture === 1)
}
/** The text that takes the input on a screen of one thing. */
const body = (screen: Screen) => build(screen, ru).textObject!.find((t) => t.isEventCapture === 1)!.content

describe('build', () => {
  it('keeps every page within the limits: 8 text and list containers, 4 images, one that takes the input', () => {
    for (const screen of all) {
      const spec = build(screen, ru)
      const texts = [...(spec.listObject ?? []), ...(spec.textObject ?? [])]
      const images = spec.imageObject ?? []
      const containers = [...texts, ...images]
      expect(containers.length).toBe(spec.containerTotalNum)
      expect(texts.length).toBeLessThanOrEqual(8)
      expect(images.length).toBeLessThanOrEqual(4)
      for (const img of images) {
        expect(img.width!).toBeGreaterThanOrEqual(20)
        expect(img.width!).toBeLessThanOrEqual(288)
        expect(img.height!).toBeGreaterThanOrEqual(20)
        expect(img.height!).toBeLessThanOrEqual(144)
      }
      // every picture goes to a container of the page, and every image container gets one
      expect(spec.pictures.map((p) => [p.id, p.name]).sort()).toEqual(images.map((i) => [i.containerID, i.containerName]).sort())
      expect(captures(screen)).toHaveLength(1)
      const names = containers.map((c) => c.containerName!)
      expect(new Set(names).size).toBe(names.length)
      expect(new Set(containers.map((c) => c.containerID)).size).toBe(names.length)
      for (const n of names) expect(n.length).toBeLessThanOrEqual(16)
      for (const c of containers) {
        expect(c.xPosition! + c.width!).toBeLessThanOrEqual(576)
        expect(c.yPosition! + c.height!).toBeLessThanOrEqual(288)
      }
      for (const t of spec.textObject ?? []) expect(Array.from(t.content ?? '').length).toBeLessThanOrEqual(1000)
    }
  })

  it('lays the main screen out as a header and four tiles, the selected one lit, its picture barred', () => {
    const spec = build(main, ru)
    const byName = Object.fromEntries(spec.textObject!.map((t) => [t.containerName, t]))
    // the gestures go to an empty container, so a swipe has no text of its own to scroll
    expect(byName.input.isEventCapture).toBe(1)
    expect(byName.input.content!.trim()).toBe('')
    expect(spec.textObject![0].containerName).toBe('input')
    expect(byName.date.isEventCapture).toBe(0)
    expect(byName.date.content).toBe('Понедельник, 7 декабря')
    expect(byName.clock.content).toBe('14:20')
    expect(byName.tile1.content!.startsWith('Оценки')).toBe(true)
    expect(byName.tile0.content!.startsWith('Сроки')).toBe(true)
    expect(byName.tile1.textColor).toBeGreaterThan(byName.tile0.textColor!)
    expect(spec.pictures.map((p) => p.art)).toEqual([
      { kind: 'tile', icon: 'deadlines', lit: false },
      { kind: 'tile', icon: 'grades', lit: true },
      { kind: 'tile', icon: 'news', lit: false },
      { kind: 'tile', icon: 'rooms', lit: false },
    ])
  })

  it('puts a section under its header, and a short list right under it', () => {
    const spec = build(deadlines, ru)
    expect(spec.textObject!.find((t) => t.containerName === 'title')!.content).toBe('Сроки')
    expect(spec.textObject!.find((t) => t.containerName === 'aside')!.content).toBe('4 открыто · 1 просрочено')
    expect(spec.pictures).toEqual([{ id: 30, name: 'icon', art: { kind: 'icon', icon: 'deadlines', lit: true } }])
    const l = spec.listObject![0]
    expect(l.itemContainer!.itemName).toHaveLength(4)
    expect(l.height!).toBeLessThan(288 - 46)
  })

  it('shows a deadline with its date and offers «Done» in the menu', () => {
    const spec = build(deadline, ru)
    expect(body(deadline)).toBe('ДЗ 3')
    expect(spec.textObject!.map((t) => t.content)).toContain('Срок: сегодня · 07.12')
    expect(spec.menuObject.menuItems!.map((m) => m.itemID)).toEqual([MENU_DONE, MENU_REFRESH])
    expect(build(confirm, ru).menuObject.menuItems).toEqual([])
  })

  it('shows a course’s works with their bars, a news item’s text, the free rooms', () => {
    expect(body(course)).toContain('ДЗ 2 — 6  · новая')
    expect(build(course, ru).pictures.map((p) => p.art.kind)).toEqual(['icon', 'bars'])
    expect(body(article)).toBe(news[0].full)
    const r = build(roomList, ru)
    expect(r.textObject!.find((t) => t.containerName === 'aside')!.content).toBe('14:20–15:20')
    expect(r.listObject![0].itemContainer!.itemName).toEqual(['R205 — до 16:40', 'S412 — до конца дня'])
  })

  it('keeps menu labels within the 32 bytes the OS allows', () => {
    for (const lang of ['ru', 'en'] as const) {
      for (const item of build(deadline, strings(lang)).menuObject.menuItems!) {
        expect(new TextEncoder().encode(item.itemName!).length).toBeLessThanOrEqual(32)
      }
    }
  })
})

describe('route', () => {
  it('walks the tiles by swipes and opens the selected one by a press', () => {
    expect(route({ textEvent: { eventType: 2 } }, main)).toEqual({ kind: 'move', by: 1 })
    expect(route({ textEvent: { eventType: 1 } }, main)).toEqual({ kind: 'move', by: -1 })
    expect(route({ sysEvent: {} }, main)).toEqual({ kind: 'open', index: 1 })
    expect(route({ sysEvent: { eventType: 3 } }, main)).toEqual({ kind: 'exit' })
  })

  it('opens the pressed item of a list, reading the index that arrives as undefined for 0', () => {
    for (const screen of [deadlines, grades, newsList]) {
      expect(route({ listEvent: { currentSelectItemIndex: 1 } }, screen)).toEqual({ kind: 'open', index: 1 })
      expect(route({ listEvent: {} }, screen)).toEqual({ kind: 'open', index: 0 })
    }
    expect(route({ listEvent: { currentSelectItemIndex: 0 } }, roomList)).toBeNull()
  })

  it('leaves the «… ещё N» line of a long list alone', () => {
    const long: Screen = { kind: 'deadlines', items: sample, shown: 3 }
    expect(route({ listEvent: { currentSelectItemIndex: 3 } }, long)).toBeNull()
  })

  it('goes back by a double press anywhere below the main screen, and by a press from one thing', () => {
    for (const screen of all.filter((s) => s.kind !== 'home')) {
      expect(route({ sysEvent: { eventType: 3 } }, screen)).toEqual({ kind: 'back' })
    }
    for (const screen of [deadline, course, article]) expect(route({ sysEvent: {} }, screen)).toEqual({ kind: 'back' })
  })

  it('asks before «Done», and takes a press of the question for yes', () => {
    expect(route({ menuItemClickEvent: { itemID: MENU_DONE } }, deadline)).toEqual({ kind: 'ask-done' })
    expect(route({ menuItemClickEvent: { itemID: MENU_DONE } }, deadlines)).toBeNull()
    expect(route({ sysEvent: {} }, confirm)).toEqual({ kind: 'done' })
  })

  it('refreshes from the menu, and on a press of a message', () => {
    expect(route({ menuItemClickEvent: { itemID: MENU_REFRESH } }, grades)).toEqual({ kind: 'refresh' })
    expect(route({ sysEvent: {} }, message)).toEqual({ kind: 'refresh' })
    expect(route({ menuItemClickEvent: { itemID: 9 } }, deadlines)).toBeNull()
  })

  it('ignores swipes of a text below the main screen (the firmware scrolls it) and scroll events of a list', () => {
    expect(route({ textEvent: { eventType: 1 } }, article)).toBeNull()
    expect(route({ listEvent: { eventType: 2, currentSelectItemIndex: 1 } }, deadlines)).toBeNull()
  })

  it('takes the system’s events for what they are', () => {
    expect(route({ sysEvent: { eventType: 4 } }, deadline)).toEqual({ kind: 'foreground' })
    expect(route({ sysEvent: { eventType: 5 } }, deadline)).toBeNull()
    expect(route({ sysEvent: { eventType: 7 } }, main)).toEqual({ kind: 'teardown' })
    expect(route({ sysEvent: { eventType: 6 } }, main)).toEqual({ kind: 'teardown' })
  })
})
