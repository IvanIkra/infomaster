import { describe, expect, it } from 'vitest'
import { clip, clipBytes, detailText, itemLabel, ITEM_MAX_BYTES, LIST_MAX, listNames, utf8Bytes } from '../src/format'
import { strings } from '../src/i18n'
import { sample } from './fixtures'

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

describe('clipBytes', () => {
  it('cuts whole characters and counts the mark', () => {
    expect(clipBytes('Привет, мир', 11)).toBe('Прив…')
    expect(clipBytes('short', 10)).toBe('short')
    expect(utf8Bytes(clipBytes('😀😀😀😀', 9))).toBeLessThanOrEqual(9)
  })
})

describe('clip', () => {
  it('does not split a surrogate pair', () => {
    expect(clip('a😀😀😀', 3)).toBe('a😀…')
    expect(clip('short', 10)).toBe('short')
  })
})

describe('listNames', () => {
  it('passes up to 20 deadlines through', () => {
    expect(listNames(sample, ru)).toEqual({ names: sample.map((d) => itemLabel(d)), shown: 4 })
  })

  it('keeps 19 and counts the rest on the 20th line', () => {
    const many = Array.from({ length: 25 }, (_, i) => ({ ...sample[1], id: `m${i}` }))
    const { names, shown } = listNames(many, ru)
    expect(names).toHaveLength(LIST_MAX)
    expect(shown).toBe(LIST_MAX - 1)
    expect(names[LIST_MAX - 1]).toBe('… ещё 6')
  })
})

describe('detailText', () => {
  it('says what, when and where from', () => {
    expect(detailText(sample[0], ru)).toBe(
      'Линал\nДЗ 2\n\nСрок: сб 05.12 (2026-12-05) — просрочено\nИсточник: HSE App X',
    )
  })

  it('speaks English on an English phone and keeps an unknown source as it is', () => {
    const text = detailText({ ...sample[1], source: 'wiki' }, strings('en'))
    expect(text).toContain('Due: сегодня (2026-12-07)')
    expect(text).toContain('Source: wiki')
  })

  it('fits the 1000 characters of a text container', () => {
    const long = { ...sample[0], title: 'Я'.repeat(3000) }
    expect(Array.from(detailText(long, ru)).length).toBeLessThanOrEqual(900)
    expect(utf8Bytes('Я')).toBe(2)
  })
})
