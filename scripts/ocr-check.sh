#!/bin/sh
# Post the sample receipt to the running container's OCR and print what it read.
# Usage: scripts/ocr-check.sh [image]   (default: testdata/receipt-iocl.png)
img="${1:-$(dirname "$0")/../testdata/receipt-iocl.png}"
curl -s -H 'X-Portal-User: ocr-check' -F "image=@$img" http://127.0.0.1:8097/api/receipts |
  python3 -c 'import json,sys; d=json.load(sys.stdin); p=d["parsed"]; print("ocr", d.get("ocr_ms"), "ms, mean conf", d.get("ocr_mean_conf"), d.get("ocr_error") or ""); [print(f"  {k:13} {p[k][\"value\"]!s:22} {p[k][\"confidence\"]}") for k in ("volume_l","price_per_l","total_cost","density","filled_at","brand","fuel_grade")]; print("  triad", p["confidence"])'
