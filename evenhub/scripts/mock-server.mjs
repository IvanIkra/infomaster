// A stand-in for the infomaster server while the plugin is tried in the simulator: the same routes, made-up data,
// any key of the right shape. Dev tooling only; it is not part of the package.
//   npm run mock            (port 8787)     then, with VITE_DEV_KEY set, `npm run dev`
//   MOCK_LAN=1 npm run mock  listens on every interface, so a phone on the same network can reach it
import { readFileSync } from 'node:fs'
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

// The widget's answer: the fixture's (public/widget/fixture.json), the same made-up table the dev page draws.
const widget = JSON.parse(readFileSync(new URL('../public/widget/fixture.json', import.meta.url), 'utf8')).response

// The sign-in (D108), faked: the code is 123456; a link is "started in the bot" 8 seconds after it is made.
const SESSION = 'mock-session-token-0123456789'
let linkMade = 0
const login = (req, url, json, refuse) => {
  if (url.pathname === '/evenhub/login/send') return json({ sent: true })
  if (url.pathname === '/evenhub/login/code') {
    let body = ''
    req.on('data', (c) => (body += c))
    req.on('end', () => {
      const code = (() => { try { return JSON.parse(body).code } catch { return '' } })()
      code === '123456' ? json({ key: SESSION }) : refuse(400, 'Wrong code.')
    })
    return true
  }
  if (url.pathname === '/evenhub/login/link') {
    linkMade = Date.now()
    return json({ url: 'https://t.me/example_bot?start=g2-mocklink', wait: 'mock-wait' })
  }
  if (url.pathname === '/evenhub/login/wait') {
    if (url.searchParams.get('wait') !== 'mock-wait' || !linkMade) return json({ state: 'expired' })
    return json(Date.now() - linkMade > 8000 ? { state: 'done', key: SESSION } : { state: 'waiting' })
  }
  return false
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
  const refuse = (status, error) => res.writeHead(status, { 'Content-Type': 'application/json' }).end(JSON.stringify({ error }))
  if (url.pathname.startsWith('/evenhub/login/') && login(req, url, json, refuse)) return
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
