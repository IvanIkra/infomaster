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

const build = resolveBuild({ origin: 'https://glasses.example.org', packageId: '' })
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
    expect(widget.data.request.query).toEqual({ key: { from: 'config.key' }, lang: { from: 'config.lang' } })
  })

  it('asks the server for English, a setting of its own value', () => {
    expect(widget.config.lang).toEqual({ type: 'string', source: { value: 'en' }, required: true })
  })

  it('has no notifications: the web app\'s Web Push reaches the glasses through the phone (D105)', () => {
    expect(widget).not.toHaveProperty('notify')
    expect(JSON.stringify(widget)).not.toContain('/notify')
  })

  it('maps the fields of the server\'s answer (widget.go) and binds one container to each', () => {
    const go = readFileSync(join(root, '..', 'go', 'internal', 'outputs', 'evenhub', 'widget.go'), 'utf8')
    const tags = new Set(Array.from(go.matchAll(/json:"([a-z0-9_]+)"/g), (m) => m[1]))
    // "what" is still in the answer, for a 0.3.0 build that may be installed; no container of 0.4.0 shows it
    const names = ['sum', 'exp_sum', 'when', 'course', 'titles', 'icon', 'week', 't1', 'm1', 't2', 'm2', 't3', 'm3']
    expect(Object.keys(widget.data.responseMap)).toEqual(names)
    for (const n of names) {
      expect(tags.has(n)).toBe(true)
      expect(widget.data.responseMap[n]).toBe(`$.${n}`)
      expect(widget.bindings[n]).toEqual({ from: `data.${n}` })
    }
    // every container but the rule shows a field
    for (const view of [layout.card, layout.expanded]) {
      for (const o of [...view.textObject, ...view.imageObject]) if (o.containerName !== 'rule') expect(names).toContain(o.containerName)
    }
  })

  it('has no placeholder left over', () => {
    expect(JSON.stringify([widget, app])).not.toMatch(/\{\{/)
  })
})

describe('layout', () => {
  const views = { card: layout.card, expanded: layout.expanded }

  it('lays the card out as a head row over three deadlines with room between, the expanded view over a table', () => {
    expect(layout.card.textObject.map((o: any) => o.containerName)).toEqual(['sum', 'rule', 't1', 'm1', 't2', 'm2', 't3', 'm3'])
    // a title bright over its line of when and the course, dim; a gap between one deadline and the next
    const rows = layout.card.textObject.slice(2)
    for (let i = 0; i < rows.length; i += 2) {
      expect(rows[i].textColor).toBeUndefined()
      expect(rows[i + 1].textColor).toBe(2)
      expect(rows[i + 1].yPosition).toBe(rows[i].yPosition + 28)
      if (i > 0) expect(rows[i].yPosition - (rows[i - 1].yPosition + 28)).toBeGreaterThanOrEqual(16)
    }
    expect(layout.expanded.textObject.map((o: any) => o.containerName)).toEqual(['exp_sum', 'rule', 'when', 'course', 'titles'])
    for (const view of [layout.card, layout.expanded]) expect(view.imageObject.map((o: any) => o.containerName)).toEqual(['icon', 'week'])
  })

  it('obeys the limits of the widgets skill', () => {
    for (const view of Object.values(views) as any[]) {
      expect(view.containerTotalNum).toBe(view.textObject.length + view.imageObject.length)
      expect(view.textObject.length).toBeLessThanOrEqual(8)
      expect(new Set(view.textObject.map((o: any) => o.containerID)).size).toBe(view.textObject.length)
      expect(view.imageObject.length).toBeLessThanOrEqual(4)
      for (const o of view.textObject) {
        // text in lines of 28; the rule is a border 2 px high with no text
        expect(o.containerName === 'rule' ? o.height : o.height % 28).toBe(o.containerName === 'rule' ? 2 : 0)
        expect(utf8Bytes(o.content)).toBeLessThanOrEqual(32)
      }
      for (const o of view.imageObject) {
        expect(o.width).toBeGreaterThanOrEqual(1)
        expect(o.width).toBeLessThanOrEqual(100)
        expect(o.height).toBeLessThanOrEqual(100)
      }
    }
    for (const o of layout.card.textObject) expect(o.xPosition + o.width).toBeLessThanOrEqual(352)
    for (const o of layout.expanded.textObject) expect(o.xPosition + o.width).toBeLessThanOrEqual(576)
    for (const view of Object.values(views) as any[]) for (const o of view.textObject) expect(o.yPosition + o.height).toBeLessThanOrEqual(288)
  })

  // The geometry the server cuts its lines and draws its pictures for is checked on the Go side (layout_test.go).

  it('has a fixture of made-up data in the shape of the real response, within 512 bytes a string', () => {
    for (const n of Object.keys(widget.data.responseMap)) {
      expect(typeof fixture.response[n]).toBe('string')
      expect(typeof templates.widget.defaultData.response[n]).toBe('string')
      if (n !== 'icon' && n !== 'week') expect(utf8Bytes(fixture.response[n])).toBeLessThanOrEqual(512)
    }
  })

  it('is English by default: the placeholder texts are plain ASCII, within the initial limits', () => {
    const initial = [...layout.card.textObject, ...layout.expanded.textObject].map((o: any) => o.content)
    const strings = (r: Record<string, string>) => Object.entries(r).filter(([k]) => k !== 'icon' && k !== 'week').map(([, v]) => v)
    for (const text of [...initial, ...strings(templates.widget.defaultData.response), ...strings(fixture.response)]) {
      expect(text.replace(/[·—…]/g, '-')).toMatch(/^[\x20-\x7e\n]*$/)
    }
    for (const text of initial) expect(utf8Bytes(text)).toBeLessThanOrEqual(32)
    for (const text of strings(templates.widget.defaultData.response)) expect(utf8Bytes(text)).toBeLessThanOrEqual(512)
  })
})

describe('app.json', () => {
  it('passes the fields of the CLI\'s validation', () => {
    expect(app.package_id).toMatch(/^[a-z][a-z0-9]*(\.[a-z][a-z0-9]*)+$/)
    expect(app.edition).toBe('202601')
    expect(app.name.length).toBeLessThanOrEqual(20)
    expect(app.version).toMatch(/^\d+\.\d+\.\d+$/)
    expect(app.min_sdk_version).toBe('0.0.16')
    expect(app.min_app_version).toBe('2.5.0') // widgets need Even 2.5.0; the CLI would stamp only the SDK's 2.2.10
    expect(app.permissions).toEqual([expect.objectContaining({ name: 'network', whitelist: ['https://glasses.example.org'] })])
    for (const lang of app.supported_languages) expect(['en', 'de', 'fr', 'es', 'it', 'zh', 'ja', 'ko']).toContain(lang)
  })

})

describe('build inputs', () => {
  it('falls back to placeholders only when nothing is set', () => {
    expect(resolveBuild({ origin: '', packageId: '' }).placeholder).toBe(true)
  })

  it('refuses a half-set or a wrong .env', () => {
    expect(() => resolveBuild({ origin: 'http://h.example', packageId: '' })).toThrow(/https/)
    // plain http is for the QR preview only (gen --dev); the release build never takes it
    expect(resolveBuild({ origin: 'http://192.168.1.5:8787', packageId: '' }, { dev: true }).origin).toBe('http://192.168.1.5:8787')
    expect(() => resolveBuild({ origin: 'http://h.example/', packageId: '' }, { dev: true })).toThrow(/no path/)
    expect(() => resolveBuild({ origin: 'https://h.example/', packageId: '' })).toThrow(/no path/)
    expect(() => resolveBuild({ origin: 'https://h.example', packageId: 'com.my-app.x' })).toThrow(/PACKAGE_ID/)
  })

  it('takes PUBLIC_URL when EVENHUB_ORIGIN is not set, and never reads the widget key', () => {
    const got = readBuildEnv({ PUBLIC_URL: 'https://p.example', EVENHUB_KEY: 'must-not-be-read', EVENHUB_NOTIFY_SECRET: 'a-leftover-0123456789' }, '/nonexistent')
    expect(got).toEqual({ origin: 'https://p.example', packageId: '' })
  })
})
