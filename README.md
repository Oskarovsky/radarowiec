# Radarowiec

Watchdog **dryfu cen zakupu** na fakturach (KSeF-ready później).  
Baseline = mediana ceny jednostkowej z N dni → alert przy `+X%` i `+Y zł`.

Stack: **Go · chi · SQLite · HTML** (DNA PingAir + TheBill).

## Szybki start

```bash
cd ~/Developer/Projects/radarowiec
go run ./cmd/radarowiec
```

Otwórz http://127.0.0.1:8088  

Demo: `demo@radarowiec.pl` / `demo`

## MVP (jest)

- Landing + auth (sesja HMAC)
- Seed demo z celowym dryfem cen (4 dostawców, ~90 dni)
- Dashboard: otwarte alerty, inflacja dostawców
- Alerty (resolve), dostawcy (ignore), faktury
- Import CSV pozycji zakupu → fingerprint produktu → baseline → alerty
- Reguły: próg %, próg zł, okno dni, webhook URL (zapis)
- Raport CSV „inflacja 7 dni”
- Audit log w DB

## CSV

```
supplier_nip,supplier_name,invoice_number,issue_date,name,unit,ean,qty,unit_price,net_amount
```

## Dalej (po walidacji)

- Token KSeF read-only (FA(3) purchase ingest)
- Digest e-mail / Slack z webhooka
- Cenniki kontraktowe (upload) w UI
- Billing PLN (Przelewy24)
- Multi-user

## Deploy (slyk VPS)

DNS: `radarowiec.slyk.pl` **A** → `91.205.75.145`

```bash
./deploy/deploy-to-vps.sh
```

Serwis: `radarowiec.service` · port `127.0.0.1:8088` · nginx + certbot.

## Env

| Zmienna | Domyślnie |
|---------|-----------|
| `ADDR` | `:8088` (prod: `127.0.0.1:8088`) |
| `DB_PATH` | `data/radarowiec.db` |
| `SESSION_SECRET` | dev secret |
| `SECURE_COOKIES` | `0` (prod: `1`) |
