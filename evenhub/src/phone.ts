import { Api, KEY_PATTERN } from './api'
import type { Strings } from './i18n'
import { codeOf, Login, type Link } from './login'
import { iconSvg, type PhoneIcon } from './phone-icons'

export interface PhoneDeps {
  t: Strings
  origin: string
  lang: string
  hasBridge: boolean
  hasKey: boolean
  /** Saves the key (a session's token or EVENHUB_KEY; '' signs out); the message to show and whether it worked. */
  save: (key: string) => Promise<{ ok: boolean; message: string }>
  /** The stored key, for the connection check. */
  load: () => Promise<string>
  fetcher?: typeof fetch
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

function icon(name: PhoneIcon): HTMLSpanElement {
  const span = el('span', { className: 'icon' })
  span.innerHTML = iconSvg(name) // our own markup, drawn in code
  return span
}

/** A row of a card as the Even app's settings have them: an icon, the label (a dim line under it), a chevron. */
function row<K extends 'a' | 'button' | 'div'>(tag: K, name: PhoneIcon, label: string, opts: { sub?: string; chevron?: boolean; className?: string } = {}) {
  const node = el(tag, { className: `row ${opts.className ?? ''}`.trim() } as Partial<HTMLElementTagNameMap[K]>)
  if (node instanceof HTMLButtonElement) node.type = 'button'
  const text = el('span', { className: 'label' }, label)
  if (opts.sub) text.append(el('span', { className: 'sub' }, opts.sub))
  node.append(icon(name), text)
  if (opts.chevron) node.append(el('span', { className: 'chevron' }))
  return node as HTMLElementTagNameMap[K]
}

const POLL_MS = 2_000
/** A link lives 10 minutes on the server; one older than this is replaced before it is offered again. */
const LINK_STALE_MS = 9 * 60_000

type Note = HTMLParagraphElement
function say(note: Note, text: string, kind: '' | 'bad' | 'ok' = '') {
  note.textContent = text
  note.className = `note ${kind}`.trim()
}

/**
 * The page the phone shows, as the Even app's own screens look (dark, cards a shade lighter than the page, rows of
 * thin pixel icons with a chevron, small grey section names). Signed out, it offers Telegram (a link that opens the
 * bot) and a code from the bot; signed in, a check and signing out. Below, the gestures, the widget, the server's key.
 */
export function mountPhone(root: HTMLElement, deps: PhoneDeps): { stop: () => void } {
  const { t } = deps
  const p = t.phone
  const login = new Login(deps.origin, deps.lang, deps.fetcher)
  let signedIn = deps.hasKey
  let link: Link | null = null
  let linkBorn = 0
  let polling = 0
  let stopped = false

  const state = el('section', { className: 'card status' })
  const actionsLabel = el('h2', {}, p.signInHeading)
  const actions = el('section', { className: 'card' })
  const note = () => el('p', { className: 'note', role: 'status' })

  function showState(on: boolean, said = '') {
    const line = note()
    if (said) say(line, said, 'ok')
    else say(line, p.lead)
    state.replaceChildren(el('div', { className: 'state' }, el('span', { className: on ? 'square on' : 'square' }), el('span', {}, on ? p.signedIn : p.signedOut)), line)
    return line
  }

  // --- signed in -------------------------------------------------------------------------------------------
  function showSignedIn(said = '') {
    const line = showState(true, said)
    const check = row('button', 'check', p.check, { chevron: true })
    const out = row('button', 'signout', p.signOut, { className: 'danger' })
    check.addEventListener('click', async () => {
      say(line, p.checking)
      const got = await new Api(deps.origin, await deps.load(), deps.fetcher).deadlines()
      if (got.ok) say(line, p.checkOk(got.value.length), 'ok')
      else say(line, got.reason === 'unauthorized' ? p.checkBadKey : p.checkOffline, 'bad')
    })
    out.addEventListener('click', async () => {
      const r = await deps.save('')
      if (!r.ok) return say(line, r.message, 'bad')
      signedIn = false
      showSignedOut()
    })
    actionsLabel.textContent = p.accountHeading
    actions.replaceChildren(check, out)
  }

  async function keep(key: string, how: string): Promise<boolean> {
    const r = await deps.save(key)
    if (!r.ok) return false
    signedIn = true
    stopPolling()
    showSignedIn(how)
    return true
  }

  // --- signed out: Telegram ----------------------------------------------------------------------------------
  const telegram = row('a', 'telegram', p.withTelegram, { sub: p.telegramHint, chevron: true, className: 'disabled' })
  telegram.target = '_blank'
  telegram.rel = 'noopener'
  const linkNote = note()
  const copy = el('button', { type: 'button', className: 'link', textContent: p.copyLink })
  const linkLine = el('div', { className: 'note-line', hidden: true }, linkNote, copy)

  async function freshLink(): Promise<void> {
    telegram.removeAttribute('href')
    telegram.classList.add('disabled')
    const got = await login.link()
    if (!got.ok) {
      link = null
      linkLine.hidden = false
      copy.hidden = true
      return say(linkNote, got.message || p.checkOffline, 'bad')
    }
    copy.hidden = false
    link = got.value
    linkBorn = Date.now()
    telegram.href = link.url
    telegram.classList.remove('disabled')
  }

  telegram.addEventListener('click', (e) => {
    if (!link) return e.preventDefault()
    linkLine.hidden = false // the link to copy, should this view not open Telegram
    say(linkNote, p.waiting)
    startPolling()
  })
  copy.addEventListener('click', async () => {
    if (!link) return
    try {
      await navigator.clipboard.writeText(link.url)
      say(linkNote, p.copied)
    } catch {
      say(linkNote, link.url) // no clipboard in this view: the link, to copy by hand
    }
    startPolling()
  })

  async function poll(): Promise<void> {
    if (!link || signedIn || stopped) return
    const got = await login.wait(link.wait)
    if (!got.ok || signedIn) return
    if (got.value.state === 'done') {
      if (!(await keep(got.value.key, p.signedInTelegram))) say(linkNote, p.saveFailed, 'bad')
    } else if (got.value.state === 'expired') {
      stopPolling()
      say(linkNote, p.linkExpired)
      await freshLink()
    }
  }
  function startPolling() {
    if (!polling) polling = window.setInterval(() => void poll(), POLL_MS)
  }
  function stopPolling() {
    window.clearInterval(polling)
    polling = 0
  }
  // Coming back from Telegram the page may have slept: ask at once; a link left too long is replaced.
  const onVisible = () => {
    if (document.visibilityState !== 'visible' || signedIn || stopped) return
    if (polling) void poll()
    else if (link && Date.now() - linkBorn > LINK_STALE_MS) void freshLink()
  }
  document.addEventListener('visibilitychange', onVisible)
  window.addEventListener('focus', onVisible)

  // --- signed out: a code ------------------------------------------------------------------------------------
  const sendCode = row('button', 'code', p.sendCode, { sub: p.codeHint, chevron: true })
  const codeInput = el('input', { type: 'text', inputMode: 'numeric', autocomplete: 'one-time-code', placeholder: '000000', className: 'code' })
  codeInput.setAttribute('aria-label', p.codeLabel)
  const enter = el('button', { type: 'button', className: 'button', textContent: p.signIn })
  const codeNote = note()
  const codeBox = el('div', { className: 'panel', hidden: true }, codeInput, enter)

  sendCode.addEventListener('click', async () => {
    sendCode.disabled = true
    const got = await login.send()
    sendCode.disabled = false
    if (!got.ok) return say(codeNote, got.message || p.checkOffline, 'bad')
    codeBox.hidden = false
    say(codeNote, p.codeSent)
    codeInput.focus()
  })
  enter.addEventListener('click', async () => {
    const code = codeOf(codeInput.value)
    if (!code) return say(codeNote, p.codeShape, 'bad')
    enter.disabled = true
    const got = await login.code(code)
    enter.disabled = false
    if (!got.ok) return say(codeNote, got.message || p.checkOffline, 'bad')
    if (!(await keep(got.value, p.signedInCode))) say(codeNote, p.saveFailed, 'bad')
  })
  codeInput.addEventListener('keydown', (e) => {
    if (e.key === 'Enter') enter.click()
  })

  function showSignedOut() {
    showState(false)
    codeBox.hidden = true
    codeInput.value = ''
    say(codeNote, '')
    say(linkNote, '')
    linkLine.hidden = true
    actionsLabel.textContent = p.signInHeading
    actions.replaceChildren(telegram, linkLine, sendCode, codeBox, codeNote)
    void freshLink()
  }

  // --- the server's key, for a setup without the bot ---------------------------------------------------------
  const keyRow = row('button', 'key', p.keyHeading, { sub: p.keyHint, chevron: true })
  const keyInput = el('input', { type: 'password', autocomplete: 'off', spellcheck: false })
  keyInput.setAttribute('autocapitalize', 'off')
  keyInput.setAttribute('aria-label', p.keyLabel)
  const keyNote = note()
  const saveKey = el('button', { type: 'button', className: 'button', textContent: p.save })
  const keyBox = el('div', { className: 'panel', hidden: true }, keyInput, saveKey)
  keyRow.addEventListener('click', () => {
    keyBox.hidden = !keyBox.hidden
    keyRow.classList.toggle('open', !keyBox.hidden)
  })
  saveKey.addEventListener('click', async () => {
    const key = keyInput.value.trim()
    if (!KEY_PATTERN.test(key)) return say(keyNote, p.badFormat, 'bad')
    if (await keep(key, p.saved)) {
      keyInput.value = ''
      keyBox.hidden = true
      say(keyNote, '')
    } else say(keyNote, p.saveFailed, 'bad')
  })

  const gestureIcons: PhoneIcon[] = ['swipe', 'press', 'double', 'menu']
  const gestures = el('section', { className: 'card' }, ...p.gestures.map(([what, does], i) => row('div', gestureIcons[i], what, { sub: does })))

  const top = el('header', {}, icon('glasses'), el('h1', {}, p.heading))
  root.replaceChildren(
    top,
    ...(deps.hasBridge ? [] : [el('p', { className: 'banner' }, p.noBridge)]),
    state,
    actionsLabel,
    actions,
    el('h2', {}, p.gesturesHeading),
    gestures,
    el('h2', {}, p.widgetHeading),
    el('section', { className: 'card' }, row('div', 'widget', p.widgetName, { sub: p.widgetText })),
    el('h2', {}, p.moreHeading),
    el('section', { className: 'card' }, keyRow, keyBox, keyNote),
  )
  if (signedIn) showSignedIn()
  else showSignedOut()

  return {
    stop: () => {
      stopped = true
      stopPolling()
      document.removeEventListener('visibilitychange', onVisible)
      window.removeEventListener('focus', onVisible)
    },
  }
}
