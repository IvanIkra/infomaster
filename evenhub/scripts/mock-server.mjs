// A stand-in for the infomaster server while the plugin is tried in the simulator: the same routes, made-up data,
// any key of the right shape. Dev tooling only; it is not part of the package.
//   npm run mock            (port 8787)     then, with VITE_DEV_KEY set, `npm run dev`
//   MOCK_LAN=1 npm run mock  listens on every interface, so a phone on the same network can reach it
import { createServer } from 'node:http'

const PORT = Number(process.env.PORT ?? 8787)
const items = [
  { id: 'mock-1', course: 'LinAlg', title: 'HW 2', due: '2026-12-05', due_text: 'Sat 05.12', overdue: true, source: 'hseapp', link: '' },
  { id: 'mock-2', course: 'LinAlg', title: 'HW 3', due: '2026-12-07', due_text: 'today', overdue: false, source: 'hseapp', link: '' },
  { id: 'mock-3', course: 'Algorithms', title: 'Midterm', due: '2026-12-08', due_text: 'tomorrow', overdue: false, source: 'tg', link: '' },
  { id: 'mock-4', course: 'Probability', title: 'Essay on probability theory, first draft', due: '2026-12-11', due_text: 'Fri 11.12', overdue: false, source: 'mail', link: '' },
]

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
  if (url.pathname === '/evenhub/deadlines' && /^[A-Za-z0-9_-]{16,}$/.test(key)) {
    res.writeHead(200, { 'Content-Type': 'application/json' }).end(JSON.stringify({ items }))
  } else if (url.pathname === '/evenhub/widget' && key) {
    // Any non-empty key: a preview may send the manifest's own default one.
    res.writeHead(200, { 'Content-Type': 'application/json; charset=utf-8', 'Cache-Control': 'no-store' }).end(JSON.stringify(widget))
  } else {
    res.writeHead(url.pathname.startsWith('/evenhub/') ? 401 : 404).end()
  }
}).listen(PORT, process.env.MOCK_LAN === '1' ? '0.0.0.0' : '127.0.0.1', () =>
  console.log(`mock infomaster on port ${PORT}${process.env.MOCK_LAN === '1' ? ' (all interfaces)' : ' (localhost only)'}`),
)
