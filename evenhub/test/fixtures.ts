import type { Deadline } from '../src/api'

// Made-up data, like the server's own example.
export const sample: Deadline[] = [
  { id: 'a1', course: 'Линал', title: 'ДЗ 2', due: '2026-12-05', due_text: 'сб 05.12', overdue: true, source: 'hseapp', link: '' },
  { id: 'a2', course: 'Линал', title: 'ДЗ 3', due: '2026-12-07', due_text: 'сегодня', overdue: false, source: 'hseapp', link: '' },
  { id: 'a3', course: 'Алгоритмы', title: 'Контрольная', due: '2026-12-08', due_text: 'завтра', overdue: false, source: 'tg', link: '' },
  {
    id: 'a4',
    course: 'Теорвер',
    title: 'Эссе по теории вероятностей, первая редакция с примерами',
    due: '2026-12-11',
    due_text: 'пт 11.12',
    overdue: false,
    source: 'mail',
    link: '',
  },
]

export const jsonResponse = (body: unknown, status = 200): Response =>
  new Response(JSON.stringify(body), { status, headers: { 'Content-Type': 'application/json' } })
