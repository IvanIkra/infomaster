// A stand-in for the infomaster server while the plugin is tried in the simulator: the same routes, made-up data,
// any key of the right shape. Dev tooling only; it is not part of the package.
//   npm run mock            (port 8787)     then, with VITE_DEV_KEY set, `npm run dev`
//   MOCK_LAN=1 npm run mock  listens on every interface, so a phone on the same network can reach it
import { createServer } from 'node:http'

const PORT = Number(process.env.PORT ?? 8787)
// Made-up data, in English as the plugin asks (a real server says dates in the language asked; titles stay as written).
const items = [
  { id: 'mock-1', course: 'Linear Algebra', title: 'Problem set 2', due: '2026-12-05', due_text: 'Sat 05.12', overdue: true, source: 'hseapp', link: '' },
  { id: 'mock-2', course: 'Linear Algebra', title: 'Problem set 3', due: '2026-12-07', due_text: 'today', overdue: false, source: 'hseapp', link: '' },
  { id: 'mock-3', course: 'Algorithms', title: 'Graph theory quiz', due: '2026-12-08', due_text: 'tomorrow', overdue: false, source: 'tg', link: '' },
  { id: 'mock-4', course: 'Probability', title: 'Essay on probability theory, first draft with worked examples', due: '2026-12-11', due_text: 'Fri 11.12', overdue: false, source: 'mail', link: '' },
  { id: 'mock-5', course: 'Calculus', title: 'Worksheet 7', due: '2026-12-14', due_text: 'Mon 14.12', overdue: false, source: 'tg', link: '' },
]
const courses = [
  { title: 'Linear Algebra', now: '7.4', new: 1, works: [
    { label: 'Problem set 1', value: '8', new: false, pending: false },
    { label: 'Problem set 2', value: '6', new: true, pending: false },
    { label: 'Midterm', value: '7.5', new: false, pending: false },
    { label: 'Problem set 3', value: '', new: false, pending: true },
  ] },
  { title: 'Algorithms', now: '8', new: 1, works: [
    { label: 'Contest 1', value: '10', new: false, pending: false },
    { label: 'Contest 2', value: '6', new: true, pending: false },
  ] },
  { title: 'Calculus', now: '', new: 0, works: [{ label: 'Worksheet 6', value: '9', new: false, pending: false }] },
]
const news = [
  { id: 1, chat: 'Calculus', when: '14:05', short: 'Thursday’s class moves to the 4th period', full: 'Thursday’s class moves to the 4th period, same room. Worksheet 7 can be handed in until Monday.' },
  { id: 2, chat: 'Linear Algebra', when: '11:30', short: 'Solutions to problem set 2 are up', full: 'Solutions to problem set 2 and the grading criteria are up. Appeals until Friday, to the assistant directly.' },
  { id: 3, chat: 'mail', when: 'yesterday', short: 'Minor enrolment is open', full: 'Minor enrolment is open until December 20, the link is in the letter.' },
]
const rooms = {
  building: 'Main building', from: '14:20', to: '15:20',
  items: [
    { name: 'R205', until: '16:40' }, { name: 'R306', until: '18:10' }, { name: 'S412', until: '' },
    { name: 'T518', until: '15:40' }, { name: 'D101', until: '17:00' },
  ],
}
const home = {
  deadlines: { count: items.length, overdue: 1, next: 'today' },
  grades: { new: 2, latest: 'Linear Algebra 6 · Algorithms 6' },
  news: { count: news.length, latest: news[0].short },
}

// The widget's four strings, in the server's shape, for trying the Even app's Widget preview before the real server is
// deployed. The lines are probes: the width in px by the server's table (go/internal/outputs/evenhub, Margin 6) is in
// brackets. Card is 320 wide (a line fits up to 314), Expanded 528 (up to 522): a line over its limit should wrap or be
// cut on the glasses, one under it should not. The Cyrillic ones show whether the font has the letters at all.
const widget = {
  card_head: 'Deadlines · 4 · ! 1',
  card_body: [
    '! Алгебра · ДЗ 3 — завтра', //                      fits
    'Linalg · HW 3 — tomorrow', //                       [219] fits
    'Линейная алгебра · ДЗ 3 — завтра', //               [337] over Card, under Expanded
    'Linear algebra · Homework 3 — tomorrow', //         [352] over Card, under Expanded
  ].join('\n'),
  exp_head: 'Deadlines · 4 · ! 1 · 14:05',
  exp_body: [
    'Linear algebra · Homework assignment 3 — tomorrow', //                      [458] fits
    'Линейная алгебра · Домашнее задание 3 — завтра', //                         [496] fits
    'Линейная алгебра · Домашнее задание 3 — завтра и ещё немного длиннее', //   [728] over
    'Алгебра · ДЗ 3 — завтра', //                                                [236] fits
  ].join('\n'),
}

createServer((req, res) => {
  const url = new URL(req.url ?? '/', 'http://localhost')
  res.setHeader('Access-Control-Allow-Origin', '*')
  res.setHeader('Access-Control-Allow-Headers', '*')
  if (req.method === 'OPTIONS') return res.writeHead(204).end()
  const key = url.searchParams.get('key') ?? ''
  console.log(req.method, url.pathname, key ? 'with a key' : 'no key')
  const json = (body) => res.writeHead(200, { 'Content-Type': 'application/json; charset=utf-8' }).end(JSON.stringify(body))
  const keyed = /^[A-Za-z0-9_-]{16,}$/.test(key)
  if (keyed && req.method === 'GET' && url.pathname === '/evenhub/deadlines') {
    json({ items })
  } else if (keyed && req.method === 'GET' && url.pathname === '/evenhub/home') {
    json(home)
  } else if (keyed && req.method === 'GET' && url.pathname === '/evenhub/grades') {
    json({ courses })
  } else if (keyed && req.method === 'GET' && url.pathname === '/evenhub/news') {
    json({ items: news })
  } else if (keyed && req.method === 'GET' && url.pathname === '/evenhub/rooms') {
    json(rooms)
  } else if (keyed && req.method === 'POST' && url.pathname === '/evenhub/done') {
    const at = items.findIndex((d) => d.id === url.searchParams.get('id'))
    if (at < 0) return res.writeHead(400, { 'Content-Type': 'application/json' }).end(JSON.stringify({ error: 'Такого срока нет' }))
    items.splice(at, 1)
    home.deadlines.count = items.length
    json({ hidden: url.searchParams.get('id') })
  } else if (url.pathname === '/evenhub/widget' && key) {
    // Any non-empty key: a preview may send the manifest's own default one.
    res.writeHead(200, { 'Content-Type': 'application/json; charset=utf-8', 'Cache-Control': 'no-store' }).end(JSON.stringify(widget))
  } else {
    res.writeHead(url.pathname.startsWith('/evenhub/') ? 401 : 404).end()
  }
}).listen(PORT, process.env.MOCK_LAN === '1' ? '0.0.0.0' : '127.0.0.1', () =>
  console.log(`mock infomaster on port ${PORT}${process.env.MOCK_LAN === '1' ? ' (all interfaces)' : ' (localhost only)'}`),
)
