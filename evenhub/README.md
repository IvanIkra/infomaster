# infomaster for Even Hub

The plugin of infomaster for the Even Realities G2 glasses (Even app 2.5.0 or later): a package (`.ehpk`) with

- a **dashboard widget** with the deadlines (a Card and an Expanded view; the Even app asks the server for its four
  strings every 5 minutes),
- **notifications** of new, moved and due deadlines (the Even app polls the server's queue every minute),
- a **screen on the glasses**: a list of the deadlines, a press opens one, a double press goes back (from the list:
  the system's exit dialog), «Refresh» is in the context menu,
- a **page on the phone** where the access key is typed once.

The server's side is `go/internal/outputs/evenhub` (stage 21.1); this folder is stage 21.2 (decision D98).

## Build

Needs Node 22 or later. The server's address and the secret of the notification path come from the repository's `.env`
(`EVENHUB_ORIGIN`, or `PUBLIC_URL`; `EVENHUB_NOTIFY_SECRET`; see `.env.example`). Without them the manifests are built
with placeholders, which is enough for the checks and not for installing.

```bash
npm ci
npm test            # logic of the screens, the manifests' rules, the widget's geometry against the server's
npm run build       # npm run gen (app.json, public/widget/manifest.json) + vite build + a check that no secret is in dist/
npm run pack        # build + `evenhub pack` -> infomaster.ehpk (nothing is uploaded)
```

`app.json` and `public/widget/manifest.json` are generated from `templates/` and are not in git: they hold the server's
address, and the manifest the secret of the notification path. `EVENHUB_KEY` is never read by the build: it is typed on
the phone.

## Try on the simulator

The simulator shows the screen on the glasses only (not the widget and not the notifications; those are tried in the
Even app: Widget preview, then an installed build).

```bash
npm run mock                                    # a stand-in server with made-up deadlines, port 8787
VITE_DEV_ORIGIN=http://127.0.0.1:8787 VITE_DEV_KEY=devkeydevkeydevkey1 npm run dev
npx evenhub-simulator --automation-port 9898 http://127.0.0.1:5173
```

`VITE_DEV_ORIGIN` and `VITE_DEV_KEY` work in the dev server only; a build leaves them out.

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
The notifications of the plugin are separate: the switch is in the Even app (Settings → General → Notifications →
Glasses → Sources → Plugins), and it is off while the phone forwards the web app's Web Push to the glasses.

## Files

| Path | What |
|---|---|
| `src/` | the page: `main.ts` (start), `glasses.ts` (the screens' controller), `screens.ts` (what a screen is, what a gesture means), `format.ts` (lines cut to the list's byte limit), `store.ts` (the key, saved through the SDK), `phone.ts` (the page on the phone), `api.ts`, `i18n.ts` |
| `templates/` | `app.json` and the widget's manifest with `{{ORIGIN}}`, `{{NOTIFY_SECRET}}`, `{{PACKAGE_ID}}`, `{{STORAGE_KEY}}` |
| `public/widget/layout.json`, `fixture.json` | the widget's containers (the geometry the server cuts its lines for) and made-up preview data |
| `scripts/` | `gen.mjs` (manifests), `env.mjs` (build inputs), `check-dist.mjs`, `mock-server.mjs` |
| `shared.json` | the storage name of the key, shared by the page and the widget's manifest |
