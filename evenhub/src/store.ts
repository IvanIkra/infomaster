import type { EvenAppBridge } from '@evenrealities/even_hub_sdk'
import shared from '../shared.json'

/** The name the key is stored under; the widget's manifest reads the same one (templates/ via shared.json). */
export const STORAGE_KEY: string = shared.storageKey

export type SaveResult = 'ok' | 'not-saved' | 'read-back-failed'

export async function loadKey(bridge: Pick<EvenAppBridge, 'getLocalStorage'>): Promise<string> {
  try {
    return ((await bridge.getLocalStorage(STORAGE_KEY)) ?? '').trim()
  } catch {
    return ''
  }
}

/** Saves through the SDK's bridge (not window.localStorage: the widget reads the app's own store) and reads it back. */
export async function saveKey(bridge: Pick<EvenAppBridge, 'setLocalStorage' | 'getLocalStorage'>, key: string): Promise<SaveResult> {
  let ok = false
  try {
    ok = await bridge.setLocalStorage(STORAGE_KEY, key)
  } catch {
    ok = false
  }
  if (!ok) return 'not-saved'
  return (await loadKey(bridge)) === key ? 'ok' : 'read-back-failed'
}
