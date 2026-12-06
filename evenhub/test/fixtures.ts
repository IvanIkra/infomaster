import type { CourseGrades, Deadline, Home, NewsItem, Rooms } from '../src/api'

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

export const home: Home = {
  deadlines: { count: 4, overdue: 1, next: 'сегодня' },
  grades: { new: 1, latest: 'Линал 6' },
  news: { count: 2, latest: 'Пара переносится на 4-ю' },
}

export const courses: CourseGrades[] = [
  {
    title: 'Линал',
    now: '7.4',
    new: 1,
    works: [
      { label: 'ДЗ 1', value: '8', new: false, pending: false },
      { label: 'ДЗ 2', value: '6', new: true, pending: false },
      { label: 'ДЗ 3', value: '', new: false, pending: true },
    ],
  },
  { title: 'Матан', now: '', new: 0, works: [{ label: 'Листок 6', value: '9', new: false, pending: false }] },
]

export const news: NewsItem[] = [
  { id: 1, chat: 'Матан', when: '14:05', short: 'Пара переносится на 4-ю', full: 'Пара в четверг переносится на 4-ю.' },
  { id: 2, chat: 'почта', when: 'вчера', short: 'Запись на майнор', full: '' },
]

export const rooms: Rooms = {
  building: 'Корпус на вымышленной улице',
  from: '14:20',
  to: '15:20',
  items: [
    { name: 'R205', until: '16:40' },
    { name: 'S412', until: '' },
  ],
}

/** A server of the made-up data above, by path; «Done» takes a deadline off. */
export function server(overrides: Record<string, () => Response> = {}) {
  let items = [...sample]
  return async (input: RequestInfo | URL, init?: RequestInit): Promise<Response> => {
    const url = new URL(String(input))
    if (overrides[url.pathname]) return overrides[url.pathname]()
    switch (url.pathname) {
      case '/evenhub/home':
        return jsonResponse({ ...home, deadlines: { ...home.deadlines, count: items.length } })
      case '/evenhub/deadlines':
        return jsonResponse({ items })
      case '/evenhub/grades':
        return jsonResponse({ courses })
      case '/evenhub/news':
        return jsonResponse({ items: news })
      case '/evenhub/rooms':
        return jsonResponse(rooms)
      case '/evenhub/done':
        if (init?.method !== 'POST') return jsonResponse({}, 405)
        items = items.filter((d) => d.id !== url.searchParams.get('id'))
        return jsonResponse({ hidden: url.searchParams.get('id') })
    }
    return jsonResponse({}, 404)
  }
}
