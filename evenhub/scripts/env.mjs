// What the package is built from: the repository's .env (or the process environment, which wins). Only the two
// names below are read; EVENHUB_KEY, the key of the widget's data, is never touched: it is typed on the phone, and
// EVENHUB_NOTIFY_SECRET of the plugin's old notifications (D97, gone with D105) is not read either.
import { existsSync, readFileSync } from 'node:fs'
import { dirname, join } from 'node:path'
import { fileURLToPath } from 'node:url'

const root = join(dirname(fileURLToPath(import.meta.url)), '..')

export const PLACEHOLDER_ORIGIN = 'https://infomaster.example'
export const DEFAULT_PACKAGE_ID = 'com.infomaster.deadlines'

function parseDotenv(text) {
  const out = {}
  for (const raw of text.split(/\r?\n/)) {
    const line = raw.trim()
    if (!line || line.startsWith('#')) continue
    const eq = line.indexOf('=')
    if (eq < 1) continue
    let value = line.slice(eq + 1).trim()
    if (/^(["']).*\1$/.test(value)) value = value.slice(1, -1)
    out[line.slice(0, eq).trim()] = value
  }
  return out
}

/** The build inputs; `fromFile` is false when there is no .env and the placeholders stand in (CI). */
export function readBuildEnv(env = process.env, envFile = join(root, '..', '.env')) {
  const file = existsSync(envFile) ? parseDotenv(readFileSync(envFile, 'utf8')) : {}
  const pick = (name) => (env[name] ?? '').trim() || (file[name] ?? '').trim()
  const origin = pick('EVENHUB_ORIGIN') || pick('PUBLIC_URL')
  const packageId = pick('EVENHUB_PACKAGE_ID')
  return { origin, packageId }
}

/** Checks the inputs and fills in the placeholders for a build with no .env; a half-set .env is an error. */
export function resolveBuild(input, { dev = false } = {}) {
  const { origin, packageId } = input
  if (!origin) {
    return {
      origin: PLACEHOLDER_ORIGIN,
      packageId: packageId || DEFAULT_PACKAGE_ID,
      placeholder: true,
    }
  }
  // `dev` (gen.mjs --dev, never `npm run build`/`pack`): a plain http address on the LAN, to try the widget by QR.
  if (!(dev ? /^https?:\/\/[a-z0-9.-]+(:\d+)?$/i : /^https:\/\/[a-z0-9.-]+(:\d+)?$/i).test(origin)) {
    throw new Error('EVENHUB_ORIGIN must be https://host with no path and no trailing slash (release packages need HTTPS)')
  }
  const id = packageId || DEFAULT_PACKAGE_ID
  if (!/^[a-z][a-z0-9]*(\.[a-z][a-z0-9]*)+$/.test(id)) {
    throw new Error('EVENHUB_PACKAGE_ID must be lowercase letters and digits in 2 or more dot-separated parts, no hyphens')
  }
  return { origin, packageId: id, placeholder: false }
}
