# Decisions

Choices made during the unattended build, one line each: the decision, then why.

## Phase 0–1: platform and skeleton
- **Host network, loopback port 8097** instead of a published port or a shared Docker network: Portal and Caddy run on the host network and proxy to `127.0.0.1:<port>`, as Focal does. Nothing listens on LAN or Tailscale interfaces. (Spec said "no host ports" and "Portal's network"; the server wins. See PLATFORM_NOTES.md §2.)
- **Go 1.26 + chi + modernc.org/sqlite + Svelte 5/Vite**, Ritual's stack: it's light (pure Go, no CGO, one binary with `go:embed`), so Bun + Hono wasn't needed. Docker builds with the cached `golang:1.26-alpine`; locally I use Ritual's project-local Go 1.27 via `env.sh` (nothing installed on the host).
- **Header trust:** `X-Portal-User` is accepted only from a loopback peer (read from the socket). Caddy strips client copies before Portal adds its own. Anything else gets 401, except `/healthz`. `REFUEL_DEV_USER` exists only for local dev.
- **Portal entry** `refuel` with `health: /healthz` and `containers: [refuel]`, so it gets a Stop/Start button and AppDown alerts. Icon `chart` (Portal has no fuel icon). `apps.yaml` already had an uncommitted `dsa` entry from someone else, so I backed the file up to `.tools/apps.yaml.before-refuel` and did **not** commit `~/platform`, to avoid committing that change under my name.
- **Accent amber** (a ritual-ui preset) instead of Ritual's violet: it reads as "fuel", and it's still the same system.
- **No Portrait/Landscape layout switch:** Refuel is a phone app. On desktop it uses the Landscape sidebar; Portrait mode, the `L` shortcut and QuoteFiller are left out.
- **No service worker:** `*.exp.lab` is HTTP, and iOS Safari only registers service workers on secure origins.
- **Container hardening:** read-only root filesystem, `/tmp` as a 64 MB tmpfs for OCR scratch files, `cap_drop: ALL`, `no-new-privileges`, uid 1000. `GOMEMLIMIT=96MiB`, `GOGC=50`. `OMP_THREAD_LIMIT=1` keeps tesseract to one thread (less RAM, steadier on a busy box).
- **Unit tests run inside `docker build`** (`go vet && go test`), so a broken mileage engine can't ship.
- **Gitea:** the remote is set to `kunchu47/refuel` like Ledger's, but there are no stored credentials, so creating the repo and pushing are manual (SUMMARY.md).

## Phase 2: core log and mileage
- **Derived numbers are never stored.** `internal/mileage.Compute` runs over a vehicle's whole live history on every read (a few hundred rows takes microseconds). Editing or deleting an old fill-up can never leave stale km/L behind.
- **Baseline per tank** uses only the tanks completed *before* it, so a tank is never compared against itself. The Home baseline (`mileage.Baseline`) uses everything so far.
- **Vehicle baseline fallback:** the mode's configured km/L, else the configured mixed value, else none.
- **Unknown-bunk partials block bunk credit** (TrueTank: `partial.stationId == null` counts as mixed).
- **Density alert uses the fill's grade when it says diesel/CNG**, otherwise the vehicle's fuel type, so a petrol car's "XP95" is still checked against the petrol range.
- **Two of litres / rate / total are enough** to save: the server derives the third. Validation errors return `{error, field}` and the form highlights that field.
- **Datetime input is IST wall-clock** (`2026-11-20T18:30`); the server stores UTC RFC 3339 and groups by IST day and month.
- **Soft delete everywhere** (`deleted_at`). Delete shows an 8 s Undo toast rather than a confirm dialog (ritual-ui), and deleted items stay in Trash for 30 days.
- **Deleting a vehicle hides it, not its fill-ups**, which come back with it on restore. If the primary vehicle is deleted, the oldest remaining one becomes primary.
- **OCR-filled fields must be confirmed:** each gets an "OK" pill (solid when high confidence, dashed with "Check" when weak). Editing a field confirms it too, and "All correct" confirms them all. Save reads "Confirm N fields" until none are left.
- **The draft lives in sessionStorage**, so a failed save, an accidental reload or an iOS tab eviction doesn't lose typed values. Network failures show a toast with **Retry**.
- **History is grouped by month in date order**, while the engine works in odometer order. Rows say "start" or "restart" for chain starts and "added to next" for partials, so a missing km/L is never a mystery.

## Phase 3: dashboard
- **"Avg of last 5" is distance-weighted** (Σkm / Σlitres over the last 5 computed tanks), not a mean of five ratios, so a short tank can't skew it. Cost/km uses the same 5 tanks.
- **Home baseline is the mixed-mode one** (`mileage.Baseline(..., "mixed")`), which falls back to all modes and then to the configured value, as each tank's baseline does.
- **Bunk ranking:** bunks with credited tanks come first, by distance-weighted km/L of the tank *after* filling there (rule 7), then the rest by number of fills. The delta is against the current overall baseline. Bunks without a full-to-full tank say "needs a full-to-full tank" instead of showing a fake number.
- **Alerts on Home** cover the last 60 days (drops and density); tapping one opens that fill-up.
- **Charts are hand-drawn SVG** (LineChart, BarChart; no uPlot, about 3 KB): a km/L line with the per-tank baseline dashed and drops as accent-2 dots, monthly spend bars with service/other expenses stacked on top, and ₹/L as a step line. Tap or hover for a tooltip.
- **The hero gauge maps the last tank to −20 % … +20 % of usual.** Copy never shames: a drop is "worth keeping an eye on", with what to check.
- **Theme:** the device's own choice (localStorage) wins. A new device adopts the one saved on the server.
- **Dev seed:** `scripts/dev-seed.py` filled a scratch database (outside the repo and the volume) with 15 fill-ups over 4 bunks, including partials, a mixed-bunk partial, a low-density reading and a drop. I checked Home, History and the charts by screenshot in dark and light, then deleted the script as the spec asks. The production volume never saw it.

## Phase 4: receipts and OCR
- **One parser for both paths:** OCR gives lines with boxes (from tesseract TSV); pasted text becomes one synthetic line per row. Both go through `receipt.Parse`, which starts with TrueTank's spatial `ReconstructRows`.
- **Tesseract TSV output instead of plain text:** it gives word boxes (so split columns are re-joined by the ported row grouping) and a mean word confidence, stored in the upload response.
- **Preprocessing in pure Go:** JPEG's Y plane as grayscale, bilinear scaling of the long side to 2400 px, then thresholding against a coarse blurred background estimate (a 40-cell grid). Global Otsu fails on phone photos with shadows, and an integral image would cost ~30 MB.
- **OCR concurrency 1** (a semaphore) with a 45 s tesseract timeout. tesseract gets PNG on stdin, so no temp files are needed (/tmp is a 64 MB tmpfs anyway).
- **The photo is always kept**, even if OCR fails, so it can still be attached. Stored at ≤1600 px. It's re-encoded if larger, if not JPEG, or if it carries EXIF, which strips GPS. Thumbnail: 480 px, q74.
- **Field confidence:** all three agreeing gives *high* for each. Otherwise read fields are *medium*, and a derived or corrected field is *low* with a note ("Not on the receipt; worked out from the other two" / "Read as 9650; corrected…"). Brand, grade, density and date are *medium* when found. The date is *low* if it's more than a day ahead or more than a year old, or has no time (noon is assumed).
- **The solver follows TrueTank's order** (rate, then volume, then total) when one misread digit could explain the mismatch. When nothing explains it, the total is flagged with V × R suggested and the receipt's own value kept.
- **OCR clean-up before parsing:** `O/o/I/l/S` become digits inside mostly-digit tokens; `₹`, `Rs.` and `INR` are dropped; stray `| ' ;` edge marks are trimmed; dates and times are removed before number search so `28/11/2026` can't become a total.
- **Density range 650–900** (spec), not TrueTank's 920.
- **The bunk is suggested from the brand** (the most recently used bunk of that brand) and flagged for confirmation. "New bunk" pre-fills the receipt's header and brand.
- **Fixture:** `testdata/receipt-iocl.png` is rendered from `receipt-iocl.html` (tilted paper, gradient light, slight blur). Tesseract in the image reads all 8 fields in ~0.6 s; `scripts/ocr-check.sh` re-runs it against the live container. `scripts/cdp-shot.mjs` takes `UPLOAD=` to drive the real photo input in headless Chromium.
- **`.dockerignore`** keeps `.tools` (545 MB of Go caches) and `node_modules` out of the build context.

## Phase 5: iPhone polish
- **Status bar:** `black-translucent` in dark (content runs under the status bar, padded by `safe-area-inset-top`), `default` in light, set before first paint. Translucent bars always draw white text, which can't be read on the light theme. iOS reads this meta only at launch, so switching theme takes effect on the next open.
- **Keyboard:** while an input has focus on a phone, `html.kb-open` hides the fixed tab bar (iOS would float it above the keyboard) and the Save bar drops to the bottom edge.
- **Inputs are 16 px** (iOS zooms the page on focus below that). Numbers use `inputmode="decimal"` (odometer included, so decimals and commas both work) and `enterkeyhint`. Commas, spaces and ₹ are stripped by `parseNum`.
- **Back from the Home Screen app:** there's no browser chrome, so Edit has a Cancel button (`history.back()` returns to the open History sheet).
- **Fresh data on return:** coming back to the app after 2+ minutes re-mounts the current page, which reloads its data. Add is excluded, and its draft is in sessionStorage anyway.
- **Receipt buttons** are three equal icon tiles (Take photo · Choose photo · Paste text) so they fit 360 px. "Take photo" uses `capture="environment"`, which opens the rear camera directly.
- **Checked at 360 / 390 / 1440 px:** no horizontal overflow, in dark and light. JS bundle is 52 KB gzipped (ritual-ui budget: 150 KB).
- `touch-action: manipulation` (no double-tap-zoom delay), no tap highlight, no long-press callout on nav and buttons.

## Phase 6: expenses, reminders, import/export, trash, notifications
- **Reminders** are derived on read (`internal/reminder`, pure + tested): the newest expense per vehicle+category with a `next_due_date`/`next_due_km` is due when ≤ 14 days or ≤ 500 km remain, or overdue. Logging the next service automatically supersedes the old one's reminder. Current km = max(last fill-up odometer, any expense odometer). Sorted by urgency, with 500 km treated as 14 days.
- **The expense form pre-fills "Remind me next" by category** (service +12 months / +10,000 km, insurance +12 months, PUC +6 months, tyres +40,000 km) until the user edits it, so reminders happen without extra typing.
- **ntfy:** checked in the 6-hourly housekeeping. One message when a reminder enters the window and one more when it becomes overdue, deduped through a `notified:<expense>` setting holding state + due values (so changing the due date re-arms it). Topic `general` on the existing ntfy with a publish token from `refuel.env`, which is **off until the token is set** (manual step). Click opens /garage.
- **Fuelio import is two-step:** `dry_run` returns counts, dates and the target; the user confirms. The target defaults to a vehicle whose name matches the CSV, else "New vehicle '<CSV name>'" when other vehicles exist, else the current one. Duplicates (same odometer ±0.5 km and litres ±0.01) are skipped, so re-importing is safe. Rows without a price get TrueTank's ₹102/L and are counted in the preview. "(Fuelio)" and the city are added to notes. Imports run in one transaction.
- **Fuelio export** follows TrueTank's layout (`## Vehicle` / `## Log`, quoted, newest first, l/100km computed from Refuel's km/L), so it round-trips through our own parser (tested) and into Fuelio.
- **JSON export** holds all live rows plus derived km/L per fill-up. Receipt images aren't inlined (size); their paths are listed, and the files are in the volume. `notified:*` bookkeeping is left out.
- **Trash UI** in Settings, with a days-left count, restore per item, and auto-purge at 30 days (Phase 4 housekeeping). Deletes elsewhere also offer an 8 s Undo toast.
- **Monitoring:** the Portal tile is registered via apps.yaml with `health: /healthz` and `containers: [refuel]`, so Portal's dashboard shows uptime and state (verified: "Refuel · up"). The Docker healthcheck runs the binary's own `healthcheck` subcommand (no curl in the image). No extra exporter: the platform's alerting already watches container health.
- **Memory:** 15 MiB at rest; peak 89 MiB (cgroup) during an OCR run (tesseract child at 2400 px). Limit 256m.
