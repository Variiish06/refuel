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
