# Refuel: summary

A fuel mileage and receipt tracker for one person, running on experimentos behind Portal.

## How to open it

- **http://refuel.exp.lab** (Tailscale on; sign in through Portal as usual). It's also a tile on the Portal dashboard.
- **On the iPhone:** open it in Safari → Share → **Add to Home Screen**. It runs full-screen in portrait, with its own icon and a status bar that matches the theme.

## What works

- **Log a fill-up** (big **+**):
  - Litres, ₹/L and total. Any two work out the third, and a live check shows whether the three agree.
  - Odometer, with a warning if it's lower than last time or more than 2,000 km higher. Full or partial, bunk, fuel grade, date and time.
  - Under More: driving mode, density, a "missed a fill-up" flag and notes.
  - Number keypad on every number field. If saving fails, the form keeps what you typed and offers Retry.
- **Receipts:**
  - Take photo (rear camera) or Choose photo. The photo is resized on the phone to 1600 px, then tesseract reads it on the server in about 0.5 s.
  - Every field read from the receipt is marked **OK** or **Check** and has to be confirmed before you can save. When the three numbers don't agree, the odd one out is fixed (decimal or digit misreads) and highlighted.
  - **Paste text** (for example from iOS Live Text) uses the same parser.
  - Receipt photos are kept at /data/receipts/YYYY/MM/. Ones never attached to a fill-up are deleted after 7 days.
- **Mileage**, following rules 1–8 from the spec (TrueTank's engine, ported and tested):
  - Full-to-full calculation. Partials are carried into the next full tank. A missed fill-up resets the chain.
  - The baseline comes from your own trimmed mean, falling back to the vehicle's expected km/L.
  - Alerts when km/L drops 10% or more, or when density is out of range.
- **Home:**
  - Last tank's km/L against your usual (gauge), average of the last 5, this month's spend against last month, litres, ₹/L and cost per km.
  - Alerts and reminders.
  - Charts for km/L per tank, ₹ per month (fuel and other expenses stacked) and ₹/L, plus **My bunks** ranked by km/L.
- **History:**
  - Grouped by month. Tap a row to see the receipt, km/L, alerts and details, then Edit or Delete (with Undo).
- **Garage:**
  - Vehicles: several allowed, one primary.
  - Expenses: service, tyres, insurance, PUC, FASTag, repairs, other.
  - Reminders appear in **Coming up** and on Home when something is due within 14 days or 500 km, or is overdue. Next-due dates fill in automatically by category.
- **Settings:**
  - Theme (dark, light, system).
  - **Import from Fuelio:** a preview first, then you choose which vehicle. Duplicates are skipped.
  - **Export Fuelio CSV** and **Export everything as JSON**.
  - **Trash:** restore within 30 days, after which items are purged automatically.
- **Housekeeping** (every 6 hours):
  - Nightly `VACUUM INTO` backup to /data/backups (14 kept), then the trash and receipt purges.
  - An ntfy notification when a reminder comes due and again if it goes overdue (once you set the token; see below).

## Numbers

- `docker stats --no-stream` after the final deploy: **refuel 14.9 MiB / 256 MiB** at rest (target under 80 MB). The cgroup peak during an OCR run was 89 MiB.
- Image size 124 MB (Alpine + tesseract English). JS bundle is 59 KB gzipped.
- Tests: mileage, stats, receipt parser (TrueTank fixtures plus a real tesseract run on `testdata/receipt-iocl.png`), OCR TSV, Fuelio round trip, reminders, and server flows (auth, fill-ups, receipts, purge, backup, import/export, ntfy dedupe). They run inside `docker build`, so a failing test blocks a deploy.

## Things Kunchu must do by hand

1. **GitHub is done:** the code is at https://github.com/Variiish06/refuel (private, remote `github`). **Gitea (optional):** No Gitea credentials are stored on the server, so the push failed. In Gitea, create the repo **kunchu47/refuel** (private, empty, like ledger), then:
   `cd ~/refuel && git push -u origin main`
2. **Turn on reminder notifications (optional).** `cp refuel.env.example refuel.env`, set `REFUEL_NTFY_TOKEN=` to the value of `NTFY_TOKEN_GENERAL` from the platform's env, then `docker compose up -d`. Without it, reminders still show in the app.
3. **Add Refuel to the restic backups (recommended).** Refuel keeps its own nightly snapshots inside the volume, but off-box backups need the `refuel-data` volume mounted into the backup container in `~/platform/compose.backup.yml`, like the other apps. I didn't change that because it goes beyond registering the app.
4. **Commit `~/platform/data/apps.yaml`.** It has my `refuel` entry and also an uncommitted `dsa` entry that was already there, which I left alone. The file as it was before Refuel is saved at `~/refuel/.tools/apps.yaml.before-refuel`.
5. Nothing to do about Portal test sessions: both sessions I created for checks have been revoked.

## Day-to-day

- **Redeploy after changes:** `cd ~/refuel && npm --prefix web run build && docker compose up -d --build` (tests run during the build).
- **Check OCR on the live container:** `scripts/ocr-check.sh [photo.jpg]`
- **Logs:** `docker logs refuel`
- **Data:** the `refuel-data` volume, holding `refuel.db`, `receipts/` and `backups/`.

## What's different from the spec (details in PLATFORM_NOTES.md and DECISIONS.md)

- Uses the host network on 127.0.0.1:8097 (same as Focal), because Portal and Caddy route to loopback ports. No ports are published.
- No service worker: *.exp.lab is plain HTTP, and iOS needs HTTPS with a trusted certificate. The app is still installable on the Home Screen.
- Go's regexp has no look-behind, so the parser checks those cases in code instead.
