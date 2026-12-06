// After the build: no key may be in the package's files (the widget's key is typed on the phone, never built in).
import { readdirSync, readFileSync, statSync } from 'node:fs'
import { dirname, join, relative } from 'node:path'
import { fileURLToPath } from 'node:url'

const root = join(dirname(fileURLToPath(import.meta.url)), '..')
const dist = join(root, 'dist')
const needles = [process.env.EVENHUB_KEY, process.env.VITE_DEV_KEY].filter((v) => v && v.length >= 8)

function* walk(dir) {
  for (const name of readdirSync(dir)) {
    const p = join(dir, name)
    if (statSync(p).isDirectory()) yield* walk(p)
    else yield p
  }
}

let bad = 0
for (const file of walk(dist)) {
  const rel = relative(dist, file)
  const text = readFileSync(file, 'utf8')
  for (const needle of needles) {
    if (text.includes(needle)) {
      console.error(`check-dist: a key is in dist/${rel}`)
      bad++
    }
  }
}
if (bad) process.exit(1)
console.log('check-dist: no key in the package\'s files')
