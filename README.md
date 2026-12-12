# Refuel

A fuel mileage and receipt tracker for one person, built to be used from an iPhone Home Screen. It runs as a single small container (Go + SQLite + tesseract, about 15 MiB at rest) behind Portal on a home server.

- Log fill-ups by hand, from a receipt photo (OCR), or from pasted text. Every field read from a receipt is confirmed before it's saved.
- Full-to-full km/L with partial and missed fill-up handling, your own baseline, drop and fuel-density alerts.
- Dashboard with km/L, spend and ₹/L charts, plus a ranking of your fuel bunks.
- Expenses and service/insurance/PUC reminders (optional ntfy notifications).
- Fuelio CSV import/export, a full JSON export, and a 30-day trash.

See `SUMMARY.md` for how to run and deploy it, `PLATFORM_NOTES.md` for how it fits the server, and `DECISIONS.md` for design choices.

## Stack

Go 1.26 (chi, modernc.org/sqlite) · Svelte 5 + Vite + TypeScript · tesseract-ocr · Docker.

## Credits

Refuel is inspired by **[TrueTank](https://github.com/OnlyNandan/TrueTank)** by **Nandan Reddy S ([@OnlyNandan](https://github.com/OnlyNandan))**, an offline-first Android OCR mileage tracker with a Fuel Quality Index and an Indian OMC station network.

Refuel's core logic is a Go port of TrueTank's ideas and algorithms, and its test fixtures are reused from TrueTank's tests:

| Refuel | From TrueTank |
|---|---|
| `internal/mileage` | `MileageEngine`, `FqiEngine.computeTrimmedMean`, `AnomalyEngine` (density ranges, 10% drop alert) |
| `internal/receipt` | `ReceiptParser` (row reconstruction, label matching, the volume × rate = total check and digit-misread recovery) |
| `internal/fuelio` | `FuelioCsvCodec` |

Thank you, Nandan, for the thoughtful work on Indian fuel receipts and mileage maths.
