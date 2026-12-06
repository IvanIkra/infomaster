// What the package is built from: the repository's .env (or the process environment, which wins). Only the three
// names below are read; EVENHUB_KEY, the key of the widget's data, is never touched: it is typed on the phone.
import { existsSync, readFileSync } from 'node:fs'
import { dirname, join } from 'node:path'
import { fileURLToPath } from 'node:url'

const root = join(dirname(fileURLToPath(import.meta.url)), '..')

export const PLACEHOLDER_ORIGIN = 'https://infomaster.example'
export const PLACEHOLDER_SECRET = 'placeholder-notify-secret'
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

/** The three build inputs; `fromFile` is false when there is no .env and the placeholders stand in (CI). */
export function readBuildEnv(env = process.env, envFile = join(root, '..', '.env')) {
  const file = existsSync(envFile) ? parseDotenv(readFileSync(envFile, 'utf8')) : {}
  const pick = (name) => (env[name] ?? '').trim() || (file[name] ?? '').trim()
  const origin = pick('EVENHUB_ORIGIN') || pick('PUBLIC_URL')
  const secret = pick('EVENHUB_NOTIFY_SECRET')
  const packageId = pick('EVENHUB_PACKAGE_ID')
  return { origin, secret, packageId }
}

/** Checks the inputs and fills in the placeholders for a build with no .env; a half-set .env is an error. */
export function resolveBuild(input, { dev = false } = {}) {
  const { origin, secret, packageId } = input
  if (!origin && !secret) {
    return {
      origin: PLACEHOLDER_ORIGIN,
      secret: PLACEHOLDER_SECRET,
      packageId: packageId || DEFAULT_PACKAGE_ID,
      placeholder: true,
    }
  }
  if (!origin) throw new Error('EVENHUB_ORIGIN (or PUBLIC_URL) is not set, while EVENHUB_NOTIFY_SECRET is')
  if (!secret) throw new Error('EVENHUB_NOTIFY_SECRET is not set, while EVENHUB_ORIGIN is')
  // `dev` (gen.mjs --dev, never `npm run build`/`pack`): a plain http address on the LAN, to try the widget by QR.
  if (!(dev ? /^https?:\/\/[a-z0-9.-]+(:\d+)?$/i : /^https:\/\/[a-z0-9.-]+(:\d+)?$/i).test(origin)) {
    throw new Error('EVENHUB_ORIGIN must be https://host with no path and no trailing slash (release packages need HTTPS)')
  }
  if (!/^[A-Za-z0-9_-]{16,}$/.test(secret)) {
    throw new Error('EVENHUB_NOTIFY_SECRET must be 16 or more of A-Za-z0-9_-, as the server wants it')
  }
  const id = packageId || DEFAULT_PACKAGE_ID
  if (!/^[a-z][a-z0-9]*(\.[a-z][a-z0-9]*)+$/.test(id)) {
    throw new Error('EVENHUB_PACKAGE_ID must be lowercase letters and digits in 2 or more dot-separated parts, no hyphens')
  }
  return { origin, secret, packageId: id, placeholder: false }
}
