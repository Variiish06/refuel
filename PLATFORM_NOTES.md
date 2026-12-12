# Platform notes (Phase 0, 12 Dec 2026)

What I found on `experimentos` before writing any Refuel code, and where it differs from the build spec.

## 1. How Portal registers an app

- **One YAML entry** in `~/platform/data/apps.yaml` (`id`, `name`, `description`, `icon`, `upstream`, optional `auth`, `health`, `containers`). Portal re-reads it within 30 s: no restart, no Docker labels, no code.
- The entry does everything: routes `http://<id>.exp.lab`, puts the Portal login in front, adds a dashboard tile, health-checks every 30 s, and feeds the AppDown alert.
- **DNS**: CoreDNS answers every `*.exp.lab` name with the Tailscale IP (wildcard), and Tailscale Split DNS sends `*.exp.lab` there. A new name needs no DNS change.
- `apps.yaml` already had one **uncommitted** change when I arrived (a `dsa` entry). I left it alone, did not commit it, and copied the file to `~/refuel/.tools/apps.yaml.before-refuel` before adding Refuel.

## 2. Reverse proxy and network

- **Caddy 2** (`caddy:2-alpine`) with `network_mode: host`, bound only to the Tailscale IP and the LAN IP on port 80. Caddy's config names no apps: for every `*.exp.lab` request it calls Portal's `forward_auth` (`/auth/verify` on `127.0.0.1:7080`), which answers with `X-Portal-Upstream: host:port`.
- **There is no shared Docker network for apps.** Portal and Caddy both use the host network, and `upstream` is a `127.0.0.1:<port>` address. `platform_internal` exists, but only ntfy uses it.
- **Spec difference:** the spec says "no host ports" and "join Portal's network". Portal's network is the host network. Refuel therefore runs with `network_mode: host` and listens on **`127.0.0.1:8097`** only, the same as Focal (which also uses host networking). Nothing is published with `ports:`, and nothing listens on the LAN or Tailscale interfaces.

## 3. Signed-in user header

- Caddy first **strips** any client-sent `X-Portal-User` / `X-Portal-Upstream`. Then, on a 2xx from `/auth/verify`, it copies Portal's `X-Portal-User` onto the request (`caddy/Caddyfile`). Portal sets it to the configured single user (`PORTAL_USER`) in `portal/internal/server/auth_handlers.go`.
- Caddy also removes the `portal_session` cookie before proxying.
- **Ritual does not read the header.** It predates Portal and has its own passcode cookie. Focal doesn't read it either. Refuel is the first app to rely on it.
- **How Refuel trusts the header:** the request must come from a loopback peer (Caddy on the host network, read from the socket and never from a header), and `X-Portal-User` must be non-empty. Otherwise the answer is 401. `/healthz` is exempt. Because the app listens only on `127.0.0.1`, only local processes can reach it at all.

## 4. HTTPS

- **`*.exp.lab` is plain HTTP.** Caddy has `auto_https off`, and the README has an "Adding HTTPS later" section. Traffic is encrypted by WireGuard inside Tailscale.
- `tailscale serve` exposes `https://experimentos.tail169e70.ts.net` → `127.0.0.1:8480`, which is unrelated to Portal.
- **Consequence:** iOS Safari allows service workers only in a secure context, so **no service worker and no offline queue** (spec rule). The Add screen instead keeps the form values and offers Retry on a failed save. The Home Screen web app (manifest + `apple-touch-icon`) still works over HTTP.

## 5. Ritual, Focal and the UI skill

| App | Where | Stack | Runs as | Git remote |
|---|---|---|---|---|
| Ritual | `~/apps/ritual` | Go 1.27 (chi, modernc.org/sqlite, `go:embed` of `web/dist`) + Svelte 5 / Vite / TS, `@lucide/svelte`, hand-drawn SVG charts | systemd **user** service on `*:8090` | GitHub |
| Focal | `~/focal` | Python (uvicorn) + vanilla web | Docker, host network, `:8787` | GitHub |
| Ledger | `~/apps/ledger` | Node 22 + Vite | Docker, `8095:8095` | **Gitea** (`kunchu47/ledger`) |

- The UI skill **`ritual-ui`** exists at `~/.claude/skills/ritual-ui` (tokens.css, base.css, Inter font, Svelte components). Refuel uses it, as the spec asks. (A saved preference says to use it only on explicit request; this spec is that request.)
- **Backend choice:** Ritual's Go + modernc SQLite stack is light (idle RSS < 60 MB), so Refuel uses the same stack instead of Bun + Hono.

## 6. Backups, monitoring, notifications

- **Monitoring:** VictoriaMetrics + vmalert + Alertmanager. Any app in `apps.yaml` is health-checked and covered by the `AppDown` alert automatically. Setting `containers: [refuel]` also gives it a Stop/Start button and `ContainerDown` coverage via node/docker metrics. **Hooked in by registration alone.**
- **Notifications:** ntfy with one publish-only token per topic (`system`, `backups`, `focal`, `ritual`, `dalal`, `general`). Adding a `refuel` topic would mean editing `compose.notify.yml` and restarting ntfy, which is more than "registering an app". Refuel instead posts reminders to the **`general`** topic if `REFUEL_NTFY_TOKEN` is set in `refuel.env` (not done automatically: a token is a secret, so copying it is a manual step). ntfy is at `http://127.0.0.1:2586`, which Refuel reaches because it runs on the host network.
- **Backups:** restic in the `backup` container. It bind-mounts each app's data folder (`~/focal/data`, `~/apps/ritual/data`, `~/apps/ledger/data` in `compose.backup.yml`) and copies SQLite with `.backup`. Refuel's data is in the named volume `refuel-data` (spec). Hooking it in means one extra mount line in `compose.backup.yml` plus a backup container restart. That is beyond app registration, so it is a **manual step** in SUMMARY.md. Refuel also writes its own nightly `VACUUM INTO` copy inside the volume (`/data/backups`, 14 kept), like Ritual.

## 7. RAM before Refuel

`free -m`: 7701 total, 1664 used, 755 free, **6036 available**, swap 113 of 4095 used.

`docker stats --no-stream`:

```
gitea 146M · victoriametrics 91M · focal 59M · backup 54M · filing-sentinel 51M · ledger 44M
alertmanager 28M · ntfy 22M · portal 20M · vmalert 15M · caddy 14M · coredns 11M
node-exporter 11M · docker-proxy 8M · docker-proxy-backup 4M
```

There is plenty of headroom, so the 256 MB limit and the 80 MB at-rest target are easy.

## Other differences from the spec

- **Gitea:** Ledger keeps its code in Gitea, so Refuel gets a local git repo with `origin` pointing at `http://localhost:3000/kunchu47/refuel.git`. There are no stored Gitea credentials (`git ls-remote` on Ledger asks for a username), so creating the repo and the first push are manual steps (SUMMARY.md).
- **TrueTank's ReceiptParser** groups ML Kit boxes into rows. Tesseract with `--psm 6` already outputs rows, so the port keeps the row-joining step as a line clean-up. The bounding-box grouping is ported too (for TSV input), and the tests use TrueTank's boxed fixtures.
- **Go regexp has no look-behind:** TrueTank's `(?<!/)` in the volume label (so `RS/L` doesn't match `L`) is done with a manual check.
