# infomaster for Even Hub

The plugin of infomaster for the Even Realities G2 glasses (Even app 2.5.0 or later): a package (`.ehpk`) with

- a **dashboard widget** with the deadlines (D107, D109; an icon, a summary and the week ahead as bars over the next
  three deadlines in the Card, over a table of dates and what is due in the Expanded view; the Even app asks the
  server every 5 minutes),
- **screens on the glasses** (D106), in English: a main screen with the date, a clock and four tiles (Deadlines,
  Grades, News, Rooms), each with a line icon; a swipe moves the selection between tiles, a press opens a section, a double press goes one level up (from the
  main screen: the system's exit dialog). A section is a header over the firmware's list, one thing of it a card; a
  deadline's card has «Done» in the context menu (asked once more, journaled on the server, undone in the web app),
  every screen has «Refresh»,
- a **page on the phone** in the Even app's own look (D109) where the plugin signs in through the infomaster bot
  (D108): «Sign in with Telegram» opens the bot, Start signs the plugin in; or a code from the bot. The server's key
  (`EVENHUB_KEY`) can still be typed instead.

The server's side is `go/internal/outputs/evenhub` (stage 21.1); this folder is stage 21.2 (decision D98).

## Build

Needs Node 22 or later. The server's address comes from the repository's `.env`
(`EVENHUB_ORIGIN`, or `PUBLIC_URL`; see `.env.example`). Without it the manifests are built
with placeholders, which is enough for the checks and not for installing.

```bash
npm ci
npm test            # logic of the screens, the manifests' rules, the widget's geometry against the server's
npm run build       # npm run gen (app.json, public/widget/manifest.json) + vite build + a check that no secret is in dist/
npm run pack        # build + `evenhub pack` -> infomaster.ehpk (nothing is uploaded)
```

`app.json` and `public/widget/manifest.json` are generated from `templates/` and are not in git: they hold the server's
address. `EVENHUB_KEY` is never read by the build: the page signs in, or the key is typed on the phone.

## Try on the simulator

The simulator shows the screen on the glasses only (not the widget; it is tried in the
Even app: Widget preview, then an installed build).

```bash
npm run mock                                    # a stand-in server with made-up deadlines, port 8787
VITE_DEV_ORIGIN=http://127.0.0.1:8787 VITE_DEV_KEY=devkeydevkeydevkey1 npm run dev
npx evenhub-simulator --automation-port 9898 'http://127.0.0.1:5173/'
```

The mock signs in with the code `123456`, and a sign-in link is «started in the bot» 8 seconds after it is made.
`VITE_DEV_ORIGIN`, `VITE_DEV_KEY`, `?lang=ru` (the Russian strings) and `?widget=card` or `?widget=expanded` (the
widget's layout with the fixture's data, drawn as a page: the simulator does not show widgets) work in the dev server
only; a build leaves them out.

### Try the widget in the Even app before the server is deployed

The mock also serves `/evenhub/widget` (made-up lines, including long English and Cyrillic ones to compare widths).
Phone and Mac on one network:

```bash
MOCK_LAN=1 npm run mock                                       # listens on every interface
EVENHUB_ORIGIN=http://<lan-ip>:8787 npm run gen:dev           # plain-http manifests, for this preview only
VITE_DEV_ORIGIN=http://<lan-ip>:8787 npx vite --host          # the page and widget/manifest.json on :5173
npx evenhub qr --url http://<lan-ip>:5173/                    # scan in Even Hub → profile → Developer hub → Widget preview
```

`gen:dev` is the only place plain http is accepted; `npm run build` and `npm run pack` regenerate the manifests (https
only), so run `npm run gen` or `pack` after the preview.

## Upload and install

`icon.png` is the app's icon (24×24, every lit pixel `#F4F4F4`, lit pixels in 2×2 blocks: the CLI checks it locally). The
first upload creates the app, and its package id never changes afterwards (`EVENHUB_PACKAGE_ID` in `.env`):

```bash
npm run pack
npx evenhub login          # the password is typed by hand
npx evenhub create infomaster.ehpk --name infomaster --tagline "<up to 50 characters>" --description "<…>" --icon icon.png
```

A build that was never promoted is Private: only its developer sees it, in the Even app's developer section. Later
versions: raise `version` in `templates/app.template.json` and `npx evenhub upload infomaster.ehpk -m "<changelog>"`.
The plugin has no notifications of its own (D105): the web app's Web Push reaches the glasses through the phone's
notification forwarding.

## Files

| Path | What |
|---|---|
| `src/` | the page: `main.ts` (start), `glasses.ts` (the screens' controller), `screens.ts` (what a screen is, what a gesture means), `ui.ts` (containers, the header, text widths), `art.ts` (the icons and the grade bars), `pixels.ts` (a bitmap and its PNG), `format.ts` (the lines: cut to the list's byte limit, to a tile's width), `font-widths.ts` (generated: the glasses' font widths), `store.ts` (the key, saved through the SDK), `phone.ts` (the page on the phone), `api.ts`, `i18n.ts` |
| `templates/` | `app.json` and the widget's manifest with `{{ORIGIN}}`, `{{PACKAGE_ID}}`, `{{STORAGE_KEY}}` |
| `public/widget/layout.json`, `fixture.json` | the widget's containers (the geometry the server cuts its lines for) and made-up preview data |
| `scripts/` | `gen.mjs` (manifests), `env.mjs` (build inputs), `check-dist.mjs`, `mock-server.mjs` (every route, made-up data), `gen-font.mjs` (`src/font-widths.ts` from the server's table; run it when that table changes) |
| `public/pretext.LICENSE` | the MIT notice of the font widths, shipped with the package |
| `shared.json` | the storage name of the key, shared by the page and the widget's manifest |
