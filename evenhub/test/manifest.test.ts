import { readFileSync } from 'node:fs'
import { join } from 'node:path'
import { describe, expect, it } from 'vitest'
import { readBuildEnv, resolveBuild } from '../scripts/env.mjs'
import { render } from '../scripts/gen.mjs'
import { utf8Bytes } from '../src/format'
import shared from '../shared.json'

const root = join(__dirname, '..')
const json = (...p: string[]) => JSON.parse(readFileSync(join(root, ...p), 'utf8'))
const templates = { app: json('templates', 'app.template.json'), widget: json('templates', 'widget-manifest.template.json') }
const layout = json('public', 'widget', 'layout.json')
const fixture = json('public', 'widget', 'fixture.json')

const secret = 'S3cretSegment_ForTheNotifyPath'
const build = resolveBuild({ origin: 'https://glasses.example.org', secret, packageId: '' })
const { app, widget } = render(build, templates)

describe('widget manifest', () => {
  it('keeps the legacy fields equal to the new ones, as the upload check wants', () => {
    expect(widget.interval.seconds).toBe(widget.data.interval)
    expect(widget.data.request.url).toBe(widget.data.endpoint)
    expect(widget.data.request.method).toBe('GET')
    expect(widget.data.interval).toBe(300)
    expect(widget).not.toHaveProperty('timer')
    expect(widget).not.toHaveProperty('endpoint_notif')
  })

  it('asks for the key from the same storage name the page saves it under', () => {
    expect(widget.config.key.source.localStorage).toBe(shared.storageKey)
    expect(widget.config.key.required).toBe(true)
    expect(widget.data.request.query).toEqual({ key: { from: 'config.key' } })
  })

  it('polls notifications on its own endpoint, every 60 seconds', () => {
    expect(widget.notify).toEqual({ interval: 60, endpoint: `https://glasses.example.org/evenhub/${secret}/notify` })
  })

  it('maps the four strings of the server and binds one container to each', () => {
    const names = ['card_head', 'card_body', 'exp_head', 'exp_body']
    expect(Object.keys(widget.data.responseMap)).toEqual(names)
    for (const n of names) {
      expect(widget.data.responseMap[n]).toBe(`$.${n}`)
      expect(widget.bindings[n]).toEqual({ from: `data.${n}` })
    }
  })

  it('has no placeholder left over', () => {
    expect(JSON.stringify([widget, app])).not.toMatch(/\{\{/)
  })
})

describe('layout', () => {
  const views = { card: layout.card, expanded: layout.expanded }

  it('declares a head and a body in each view, with the server\'s names', () => {
    expect(layout.card.textObject.map((o: any) => o.containerName)).toEqual(['card_head', 'card_body'])
    expect(layout.expanded.textObject.map((o: any) => o.containerName)).toEqual(['exp_head', 'exp_body'])
  })

  it('obeys the limits of the widgets skill', () => {
    for (const view of Object.values(views) as any[]) {
      expect(view.containerTotalNum).toBe(view.textObject.length + view.imageObject.length)
      expect(view.textObject.length).toBeLessThanOrEqual(8)
      expect(new Set(view.textObject.map((o: any) => o.containerID)).size).toBe(view.textObject.length)
      for (const o of view.textObject) {
        expect(o.height % 28).toBe(0)
        expect(utf8Bytes(o.content)).toBeLessThanOrEqual(32)
      }
    }
    for (const o of layout.card.textObject) expect(o.xPosition + o.width).toBeLessThanOrEqual(352)
    for (const o of layout.expanded.textObject) expect(o.xPosition + o.width).toBeLessThanOrEqual(576)
    for (const view of Object.values(views) as any[]) for (const o of view.textObject) expect(o.yPosition + o.height).toBeLessThanOrEqual(288)
  })

  it('has the geometry the server cuts its lines for (widget.go)', () => {
    const go = readFileSync(join(root, '..', 'go', 'internal', 'outputs', 'evenhub', 'widget.go'), 'utf8')
    const num = (re: RegExp) => Number(go.match(re)?.[1])
    const [cardX, expX] = (go.match(/CardX, ExpandedX\s*=\s*(\d+), (\d+)/) ?? []).slice(1).map(Number)
    const [cardW, expW] = (go.match(/CardWidth, ExpandedWidth\s*=\s*(\d+), (\d+)/) ?? []).slice(1).map(Number)
    const line = num(/LineHeight\s*=\s*(\d+)/)
    const [cardHead, cardBody] = layout.card.textObject
    const [expHead, expBody] = layout.expanded.textObject
    expect([cardHead.xPosition, cardHead.width, cardHead.height]).toEqual([cardX, cardW, line])
    expect([cardBody.xPosition, cardBody.width, cardBody.yPosition]).toEqual([cardX, cardW, 16 + line])
    expect([expHead.xPosition, expHead.width, expHead.height]).toEqual([expX, expW, line])
    expect([expBody.xPosition, expBody.width, expBody.yPosition]).toEqual([expX, expW, 16 + line])
    expect(cardBody.height).toBe(8 * line)
    expect(expBody.height).toBe(8 * line)
  })

  it('has a fixture of made-up data in the shape of the real response, within 512 bytes a string', () => {
    for (const n of ['card_head', 'card_body', 'exp_head', 'exp_body']) {
      expect(typeof fixture.response[n]).toBe('string')
      expect(utf8Bytes(fixture.response[n])).toBeLessThanOrEqual(512)
    }
  })

  it('is English by default: the placeholder texts are plain ASCII, within the initial limits', () => {
    const initial = [...layout.card.textObject, ...layout.expanded.textObject].map((o: any) => o.content)
    for (const text of [...initial, ...Object.values(templates.widget.defaultData.response), ...Object.values(fixture.response)] as string[]) {
      expect(text.replace(/[·—…]/g, '-')).toMatch(/^[\x20-\x7e\n]*$/)
    }
    for (const text of initial) expect(utf8Bytes(text)).toBeLessThanOrEqual(32)
    for (const text of Object.values(templates.widget.defaultData.response) as string[]) expect(utf8Bytes(text)).toBeLessThanOrEqual(512)
  })
})

describe('app.json', () => {
  it('passes the fields of the CLI\'s validation', () => {
    expect(app.package_id).toMatch(/^[a-z][a-z0-9]*(\.[a-z][a-z0-9]*)+$/)
    expect(app.edition).toBe('202601')
    expect(app.name.length).toBeLessThanOrEqual(20)
    expect(app.version).toMatch(/^\d+\.\d+\.\d+$/)
    expect(app.min_sdk_version).toBe('0.0.16')
    expect(app.min_app_version).toBe('2.5.0') // widgets and notifications need Even 2.5.0; the CLI would stamp only the SDK's 2.2.10
    expect(app.permissions).toEqual([expect.objectContaining({ name: 'network', whitelist: ['https://glasses.example.org'] })])
    for (const lang of app.supported_languages) expect(['en', 'de', 'fr', 'es', 'it', 'zh', 'ja', 'ko']).toContain(lang)
  })

  it('does not carry the notification path\'s secret (it is the widget\'s manifest only)', () => {
    expect(JSON.stringify(app)).not.toContain(secret)
  })
})

describe('build inputs', () => {
  it('falls back to placeholders only when nothing is set', () => {
    expect(resolveBuild({ origin: '', secret: '', packageId: '' }).placeholder).toBe(true)
  })

  it('refuses a half-set or a wrong .env', () => {
    expect(() => resolveBuild({ origin: 'https://h.example', secret: '', packageId: '' })).toThrow(/NOTIFY_SECRET/)
    expect(() => resolveBuild({ origin: '', secret, packageId: '' })).toThrow(/ORIGIN/)
    expect(() => resolveBuild({ origin: 'http://h.example', secret, packageId: '' })).toThrow(/https/)
    // plain http is for the QR preview only (gen --dev); the release build never takes it
    expect(resolveBuild({ origin: 'http://192.168.1.5:8787', secret, packageId: '' }, { dev: true }).origin).toBe('http://192.168.1.5:8787')
    expect(() => resolveBuild({ origin: 'http://h.example/', secret, packageId: '' }, { dev: true })).toThrow(/no path/)
    expect(() => resolveBuild({ origin: 'https://h.example/', secret, packageId: '' })).toThrow(/no path/)
    expect(() => resolveBuild({ origin: 'https://h.example', secret: 'short', packageId: '' })).toThrow(/16/)
    expect(() => resolveBuild({ origin: 'https://h.example', secret, packageId: 'com.my-app.x' })).toThrow(/PACKAGE_ID/)
  })

  it('takes PUBLIC_URL when EVENHUB_ORIGIN is not set, and never reads the widget key', () => {
    const got = readBuildEnv({ PUBLIC_URL: 'https://p.example', EVENHUB_KEY: 'must-not-be-read', EVENHUB_NOTIFY_SECRET: secret }, '/nonexistent')
    expect(got).toEqual({ origin: 'https://p.example', secret, packageId: '' })
  })
})
