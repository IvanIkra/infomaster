// A stand-in for the infomaster server while the plugin is tried in the simulator: the same routes, made-up data,
// any key of the right shape. Dev tooling only; it is not part of the package.
//   npm run mock            (port 8787)     then, with VITE_DEV_KEY set, `npm run dev`
import { createServer } from 'node:http'

const PORT = Number(process.env.PORT ?? 8787)
const items = [
  { id: 'mock-1', course: 'LinAlg', title: 'HW 2', due: '2026-12-05', due_text: 'Sat 05.12', overdue: true, source: 'hseapp', link: '' },
  { id: 'mock-2', course: 'LinAlg', title: 'HW 3', due: '2026-12-07', due_text: 'today', overdue: false, source: 'hseapp', link: '' },
  { id: 'mock-3', course: 'Algorithms', title: 'Midterm', due: '2026-12-08', due_text: 'tomorrow', overdue: false, source: 'tg', link: '' },
  { id: 'mock-4', course: 'Probability', title: 'Essay on probability theory, first draft', due: '2026-12-11', due_text: 'Fri 11.12', overdue: false, source: 'mail', link: '' },
]

createServer((req, res) => {
  const url = new URL(req.url ?? '/', 'http://localhost')
  res.setHeader('Access-Control-Allow-Origin', '*')
  res.setHeader('Access-Control-Allow-Headers', '*')
  if (req.method === 'OPTIONS') return res.writeHead(204).end()
  const key = url.searchParams.get('key') ?? ''
  console.log(req.method, url.pathname, key ? 'with a key' : 'no key')
  if (url.pathname === '/evenhub/deadlines' && /^[A-Za-z0-9_-]{16,}$/.test(key)) {
    res.writeHead(200, { 'Content-Type': 'application/json' }).end(JSON.stringify({ items }))
  } else {
    res.writeHead(url.pathname.startsWith('/evenhub/') ? 401 : 404).end()
  }
}).listen(PORT, '127.0.0.1', () => console.log(`mock infomaster on http://127.0.0.1:${PORT}`))
