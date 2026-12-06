import { Api, KEY_PATTERN } from './api'
import type { Strings } from './i18n'

export interface PhoneDeps {
  t: Strings
  origin: string
  hasBridge: boolean
  hasKey: boolean
  /** Saves the key; resolves to the message to show and whether it worked. */
  save: (key: string) => Promise<{ ok: boolean; message: string }>
  /** The stored key, for the connection check. */
  load: () => Promise<string>
}

function el<K extends keyof HTMLElementTagNameMap>(
  tag: K,
  props: Partial<HTMLElementTagNameMap[K]> = {},
  ...kids: (Node | string)[]
): HTMLElementTagNameMap[K] {
  const node = Object.assign(document.createElement(tag), props)
  node.append(...kids)
  return node
}

/** The page the phone shows: the key's field and a check of the connection, the gestures, the order of setting up. */
export function mountPhone(root: HTMLElement, deps: PhoneDeps): void {
  const { t } = deps
  const p = t.phone
  const input = el('input', { type: 'password', id: 'key', autocomplete: 'off', spellcheck: false })
  input.setAttribute('autocapitalize', 'off')
  const status = el('p', { className: 'status', role: 'status' })
  const say = (text: string, bad = false, ok = false) => {
    status.textContent = text
    status.className = bad ? 'status bad' : ok ? 'status ok' : 'status'
  }
  const save = el('button', { type: 'button', className: 'primary', textContent: p.save })
  const check = el('button', { type: 'button', textContent: p.check })

  save.addEventListener('click', async () => {
    const key = input.value.trim()
    if (!KEY_PATTERN.test(key)) return say(p.badFormat, true)
    save.disabled = true
    const r = await deps.save(key)
    save.disabled = false
    say(r.message, !r.ok, r.ok)
    if (r.ok) input.value = ''
  })

  check.addEventListener('click', async () => {
    const key = input.value.trim() || (await deps.load())
    if (!key) return say(p.noKey, true)
    say(p.checking)
    const got = await new Api(deps.origin, key).deadlines()
    if (got.ok) return say(p.checkOk(got.value.length), false, true)
    say(got.reason === 'unauthorized' ? p.checkBadKey : p.checkOffline, true)
  })

  root.replaceChildren(
    el('h1', {}, p.heading),
    el('p', { className: 'lead' }, p.lead),
    ...(deps.hasBridge ? [] : [el('p', { className: 'status bad' }, p.noBridge)]),
    el(
      'section',
      { className: 'card' },
      el('h2', {}, p.keyHeading),
      el('label', { htmlFor: 'key' }, p.keyLabel),
      input,
      el('p', { className: 'hint' }, deps.hasKey ? p.savedAlready : p.keyHint),
      el('div', { className: 'row' }, save, check),
      status,
    ),
    el(
      'section',
      { className: 'card' },
      el('h2', {}, p.gesturesHeading),
      el('dl', {}, ...p.gestures.flatMap(([what, does]) => [el('dt', {}, what), el('dd', {}, does)])),
    ),
    el('section', { className: 'card' }, el('h2', {}, p.stepsHeading), el('ol', {}, ...p.steps.map((s) => el('li', {}, s)))),
  )
}
