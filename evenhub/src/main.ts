import { waitForEvenAppBridge, type EvenAppBridge } from '@evenrealities/even_hub_sdk'
import { Glasses } from './glasses'
import { pickLang, strings } from './i18n'
import { mountPhone } from './phone'
import { loadKey, saveKey } from './store'

const origin = __ORIGIN__
// The dev server alone may be told the language (?lang=ru): the simulator speaks the Mac's.
const asked = import.meta.env.DEV ? new URLSearchParams(location.search).get('lang') : null
const lang = asked === 'ru' || asked === 'en' ? asked : pickLang(navigator.languages)
const t = strings(lang)
const root = document.getElementById('app') as HTMLElement
document.documentElement.lang = lang

/** Outside the Even app (an ordinary browser) the bridge never comes: the page still shows, and says so. */
async function connect(): Promise<EvenAppBridge | null> {
  try {
    return await Promise.race([
      waitForEvenAppBridge(),
      new Promise<never>((_, reject) => setTimeout(() => reject(new Error('no bridge')), 5_000)),
    ])
  } catch {
    return null
  }
}

const bridge = await connect()
let glasses: Glasses | null = null

if (bridge) {
  // Dev server only (never in a build): a key to try the simulator with, when none is stored yet.
  if (import.meta.env.DEV && import.meta.env.VITE_DEV_KEY && !(await loadKey(bridge))) {
    await saveKey(bridge, import.meta.env.VITE_DEV_KEY)
  }
}

mountPhone(root, {
  t,
  origin,
  hasBridge: bridge !== null,
  hasKey: bridge ? (await loadKey(bridge)) !== '' : false,
  load: () => (bridge ? loadKey(bridge) : Promise.resolve('')),
  save: async (key) => {
    if (!bridge) return { ok: false, message: t.phone.noBridge }
    const r = await saveKey(bridge, key)
    if (r === 'ok') {
      void glasses?.refresh()
      return { ok: true, message: t.phone.saved }
    }
    return { ok: false, message: r === 'not-saved' ? t.phone.saveFailed : t.phone.readBackFailed }
  },
})

if (bridge) {
  glasses = new Glasses(bridge, { origin, t, lang, getKey: () => loadKey(bridge) })
  await glasses.start()
}
