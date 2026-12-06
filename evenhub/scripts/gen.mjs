// Writes app.json and public/widget/manifest.json from templates/ and the build inputs (see env.mjs).
// Both carry the server's address; the widget's manifest also the secret segment of the notification path, so
// neither is in git. Run by `npm run build` before Vite, and on its own as `npm run gen`.
import { mkdirSync, readFileSync, writeFileSync } from 'node:fs'
import { dirname, join } from 'node:path'
import { fileURLToPath } from 'node:url'
import { readBuildEnv, resolveBuild } from './env.mjs'

const root = join(dirname(fileURLToPath(import.meta.url)), '..')
const shared = JSON.parse(readFileSync(join(root, 'shared.json'), 'utf8'))

/** Fills `{{NAME}}` in every string of a template's JSON (values are substituted after parsing, so they need no escaping). */
export function fill(node, vars) {
  if (typeof node === 'string') {
    return node.replace(/\{\{([A-Z_]+)\}\}/g, (_, name) => {
      if (!(name in vars)) throw new Error(`template wants {{${name}}}, which is not a variable`)
      return vars[name]
    })
  }
  if (Array.isArray(node)) return node.map((n) => fill(n, vars))
  if (node && typeof node === 'object') return Object.fromEntries(Object.entries(node).map(([k, v]) => [k, fill(v, vars)]))
  return node
}

export function render(build, templates) {
  const vars = {
    ORIGIN: build.origin,
    NOTIFY_SECRET: build.secret,
    PACKAGE_ID: build.packageId,
    STORAGE_KEY: shared.storageKey,
  }
  return { app: fill(templates.app, vars), widget: fill(templates.widget, vars) }
}

function main() {
  // --dev: the LAN address of the mock server over http (npm run gen:dev); `build` and `pack` regenerate without it.
  const dev = process.argv.includes('--dev')
  const build = resolveBuild(readBuildEnv(), { dev })
  const read = (name) => JSON.parse(readFileSync(join(root, 'templates', name), 'utf8'))
  const { app, widget } = render(build, { app: read('app.template.json'), widget: read('widget-manifest.template.json') })
  mkdirSync(join(root, 'public', 'widget'), { recursive: true })
  writeFileSync(join(root, 'app.json'), JSON.stringify(app, null, 2) + '\n')
  writeFileSync(join(root, 'public', 'widget', 'manifest.json'), JSON.stringify(widget, null, 2) + '\n')
  if (dev) console.log('gen: DEV manifests (plain http): for the QR preview only, run `npm run gen` before building a package')
  console.log(build.placeholder
    ? 'gen: no EVENHUB_ORIGIN / EVENHUB_NOTIFY_SECRET in .env, built with placeholders (not for upload)'
    : `gen: app.json and widget/manifest.json for ${build.origin}`)
}

if (process.argv[1] === fileURLToPath(import.meta.url)) {
  try {
    main()
  } catch (e) {
    console.error(`gen: ${e.message}`)
    process.exit(1)
  }
}
