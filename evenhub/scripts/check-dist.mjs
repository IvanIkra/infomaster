// After the build: nothing secret may be in the page's own files. The widget's manifest legitimately carries the
// notification path's secret (the Even app polls it); the code and the app.json must not.
import { readdirSync, readFileSync, statSync } from 'node:fs'
import { dirname, join, relative } from 'node:path'
import { fileURLToPath } from 'node:url'
import { readBuildEnv } from './env.mjs'

const root = join(dirname(fileURLToPath(import.meta.url)), '..')
const dist = join(root, 'dist')
const { secret } = readBuildEnv()
const needles = [secret, process.env.EVENHUB_KEY, process.env.VITE_DEV_KEY].filter((v) => v && v.length >= 8)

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
  if (rel === join('widget', 'manifest.json')) continue
  const text = readFileSync(file, 'utf8')
  for (const needle of needles) {
    if (text.includes(needle)) {
      console.error(`check-dist: a secret is in dist/${rel}`)
      bad++
    }
  }
}
if (bad) process.exit(1)
console.log('check-dist: no secret in the page\'s files')
