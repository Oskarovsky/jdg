# JDG cashflow

**„Czy mogę to kupić?”** dla jednoosobowej działalności — cashflow, rezerwa na PIT/ZUS/VAT, terminy i uproszczony szacunek podatku.

Stack: **Go · chi · SQLite · HTML** (jak Radarowiec).

> To narzędzie zarządcze, nie księgowość ani doradztwo podatkowe. Kwoty ZUS ustawiasz ręcznie; szacunek PIT to uproszczenie (ryczałt / liniowy 19% / skala).

## Szybki start

```bash
cd ~/Developer/Projects/jdg
go run ./cmd/jdg
```

Otwórz http://127.0.0.1:8089  

Demo: `demo@jdg.pl` / `demo`

## MVP (jest)

- Profil JDG: forma opodatkowania, stawka ryczałtu, VAT tak/nie, ZUS mc, bufor
- Operacje: przychody i koszty (netto + VAT, kategoria, NKUP)
- Dashboard: saldo, **wolna gotówka**, PIT do odłożenia, ZUS, VAT
- **Czy mogę to kupić?** — check względem wolnej gotówki
- Terminy: ZUS 20., zaliczki PIT, VAT 25. (+ odhaczanie)
- Rejestr zapłaconych zaliczek/składek
- Seed demo z przykładowymi fakturami

## Jak liczona jest „wolna gotówka”

```
saldo (przychody − koszty − zapłacone PIT/ZUS/VAT)
− PIT pozostały (YTD)
− VAT pozostały
− ZUS (1 mc)
− bufor bezpieczeństwa
= wolna gotówka
```

## Env

| Zmienna | Domyślnie |
|---------|-----------|
| `ADDR` | `:8089` |
| `DB_PATH` | `data/jdg.db` |
| `SESSION_SECRET` | dev secret |
| `SECURE_COOKIES` | `0` |

## Deploy (slyk VPS)

DNS: `jdg.slyk.pl` **A** → `91.205.75.145`

```bash
./deploy/deploy-to-vps.sh
```

Serwis: `jdg.service` · port `127.0.0.1:8089` · nginx + certbot.

## Dalej

- Import CSV / wyciągu bankowego
- Przypomnienia e-mail/push przed terminami
- Lepszy model składki zdrowotnej (zamiast kwoty stałej)
- Eksport do księgowego (JPK-light / PDF)
