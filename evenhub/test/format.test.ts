import { describe, expect, it } from 'vitest'
import {
  clip,
  clipBytes,
  courseLabel,
  courseText,
  dueLine,
  itemLabel,
  ITEM_MAX_BYTES,
  LIST_MAX,
  listOf,
  newsLabel,
  roomLabel,
  shownOf,
  TILE_PX,
  tileText,
  utf8Bytes,
} from '../src/format'
import { strings } from '../src/i18n'
import { fit, rightBox, W, width } from '../src/ui'
import { courses, home, news, rooms, sample } from './fixtures'

const ru = strings('ru')

describe('itemLabel', () => {
  it('writes the overdue mark, the course, the title and the date', () => {
    expect(itemLabel(sample[0])).toBe('! Линал · ДЗ 2 — сб 05.12')
    expect(itemLabel(sample[1])).toBe('Линал · ДЗ 3 — сегодня')
  })

  it('cuts the middle, never the date', () => {
    const label = itemLabel(sample[3])
    expect(utf8Bytes(label)).toBeLessThanOrEqual(ITEM_MAX_BYTES)
    expect(label.endsWith(' — пт 11.12')).toBe(true)
    expect(label).toContain('…')
  })

  it('stays under the 63 bytes the simulator enforces, even for a long Cyrillic course', () => {
    const d = { ...sample[0], course: 'Х'.repeat(200), title: 'Ы'.repeat(200) }
    expect(utf8Bytes(itemLabel(d))).toBeLessThanOrEqual(ITEM_MAX_BYTES)
    expect(itemLabel(d).endsWith(' — сб 05.12')).toBe(true)
  })

  it('keeps a long date whole when nothing else fits', () => {
    const d = { ...sample[0], due_text: 'очень длинная дата срока которая сама шире строки списка' }
    expect(utf8Bytes(itemLabel(d))).toBeLessThanOrEqual(ITEM_MAX_BYTES)
  })

  it('has no stray separators when the course or the date is missing', () => {
    expect(itemLabel({ ...sample[1], course: '' })).toBe('ДЗ 3 — сегодня')
    expect(itemLabel({ ...sample[1], due_text: '' })).toBe('Линал · ДЗ 3')
  })
})

describe('clipBytes and clip', () => {
  it('cut whole characters and count the mark', () => {
    expect(clipBytes('Привет, мир', 11)).toBe('Прив…')
    expect(clipBytes('short', 10)).toBe('short')
    expect(utf8Bytes(clipBytes('😀😀😀😀', 9))).toBeLessThanOrEqual(9)
    expect(clip('a😀😀😀', 3)).toBe('a😀…')
    expect(clip('short', 10)).toBe('short')
  })
})

describe('listOf', () => {
  it('passes up to 20 items through, each cut to the byte limit and on one line', () => {
    const names = listOf([{ t: 'a\nb' }, { t: 'Я'.repeat(80) }], 2, (x) => x.t, ru)
    expect(names[0]).toBe('a b')
    expect(utf8Bytes(names[1])).toBeLessThanOrEqual(ITEM_MAX_BYTES)
  })

  it('keeps 19 and counts the rest on the 20th line', () => {
    const many = Array.from({ length: 25 }, (_, i) => i)
    const shown = shownOf(many.length)
    const names = listOf(many, shown, String, ru)
    expect(shown).toBe(LIST_MAX - 1)
    expect(names).toHaveLength(LIST_MAX)
    expect(names[LIST_MAX - 1]).toBe('… ещё 6')
    expect(shownOf(20)).toBe(20)
  })

  it('never hands the firmware an empty name', () => {
    expect(listOf([''], 1, (x) => x, ru)).toEqual(['—'])
  })
})

describe('the sections’ lines', () => {
  it('say when a deadline is due, and loudly when it is overdue', () => {
    expect(dueLine(sample[1], ru)).toBe('Срок: сегодня · 07.12')
    expect(dueLine(sample[0], ru)).toBe('ПРОСРОЧЕНО · сб 05.12')
    expect(dueLine({ ...sample[1], due_text: '' }, ru)).toBe('Срок: 07.12')
  })

  it('give a course its grade now and its new ones, and list its works', () => {
    expect(courseLabel(courses[0], ru)).toBe('Линал · итог 7.4 · ● 1')
    expect(courseLabel(courses[1], ru)).toBe('Матан')
    expect(courseText(courses[0], ru)).toBe('ДЗ 1 — 8\n● ДЗ 2 — 6\nДЗ 3 — проверяется')
    expect(courseText({ ...courses[0], works: [] }, ru)).toBe(ru.noGrades)
  })

  it('say when and where a news item is from', () => {
    expect(newsLabel(news[0])).toBe('14:05 · Матан: Пара переносится на 4-ю')
    expect(newsLabel({ ...news[1], short: '', full: 'Только полный текст' })).toBe('вчера · почта: Только полный текст')
  })

  it('say until when a room stays free', () => {
    expect(roomLabel(rooms.items[0], ru)).toBe('R205 — до 16:40')
    expect(roomLabel(rooms.items[1], ru)).toBe('S412 — до конца дня')
  })
})

describe('tileText', () => {
  it('marks the selected tile and fits every line in the frame', () => {
    expect(tileText(0, home, ru, true)).toBe('▶ СРОКИ\n4 · 1 просрочено\nближайший сегодня')
    expect(tileText(1, home, ru, false)).toBe('ОЦЕНКИ\nновых: 1\nЛинал 6')
    expect(tileText(3, home, ru, false)).toBe('АУДИТОРИИ\nсвободные сейчас\nтам, где ваша пара')
    const long = { ...home, news: { count: 1, latest: 'Очень длинная новость о переносе всех пар на следующую неделю' } }
    for (const line of tileText(2, long, ru, false).split('\n')) expect(width(line)).toBeLessThanOrEqual(TILE_PX)
  })

  it('shows the names alone before the counts come', () => {
    expect(tileText(2, null, ru, false)).toBe('НОВОСТИ')
  })
})

describe('width', () => {
  it('measures as the glasses draw: a wide symbol is wider than a letter', () => {
    expect(width('')).toBe(0)
    expect(width('ab')).toBeGreaterThan(width('a'))
    expect(width('●')).toBeGreaterThan(width('o'))
    expect(fit('Очень длинная строка текста', 80).endsWith('…')).toBe(true)
    expect(width(fit('Очень длинная строка текста', 80))).toBeLessThanOrEqual(80)
    expect(fit('коротко', 200)).toBe('коротко')
  })

  it('puts a box against the right edge', () => {
    const box = rightBox('14:20', 2, 38, 4)
    expect(box.x + box.w).toBe(W - 8)
    expect(box.w).toBeGreaterThan(width('14:20'))
  })
})
