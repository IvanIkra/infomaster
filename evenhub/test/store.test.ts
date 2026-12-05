import { describe, expect, it } from 'vitest'
import shared from '../shared.json'
import { loadKey, saveKey, STORAGE_KEY } from '../src/store'

function bridge(opts: { set?: boolean; throws?: boolean; readBack?: string } = {}) {
  const store = new Map<string, string>()
  return {
    store,
    setLocalStorage: async (k: string, v: string) => {
      if (opts.throws) throw new Error('ble')
      if (opts.set === false) return false
      store.set(k, v)
      return true
    },
    getLocalStorage: async (k: string) => (opts.readBack !== undefined ? opts.readBack : (store.get(k) ?? '')),
  }
}

describe('key storage', () => {
  it('saves under the name the widget\'s manifest reads, and reads it back', async () => {
    const b = bridge()
    expect(await saveKey(b, 'a-long-enough-key-0123')).toBe('ok')
    expect(b.store.get(shared.storageKey)).toBe('a-long-enough-key-0123')
    expect(STORAGE_KEY).toBe(shared.storageKey)
    expect(await loadKey(b)).toBe('a-long-enough-key-0123')
  })

  it('checks the result of setLocalStorage', async () => {
    expect(await saveKey(bridge({ set: false }), 'a-long-enough-key-0123')).toBe('not-saved')
    expect(await saveKey(bridge({ throws: true }), 'a-long-enough-key-0123')).toBe('not-saved')
  })

  it('does not trust a write it cannot read back', async () => {
    expect(await saveKey(bridge({ readBack: '' }), 'a-long-enough-key-0123')).toBe('read-back-failed')
  })

  it('has no key before one is saved', async () => {
    expect(await loadKey(bridge())).toBe('')
  })
})
