# Code-Review Runde 1
Prüfungen: ./scripts/check – grün (Go inkl. Tests, Manifeste, web: 65/65)

## Prüfung der Schwerpunkte
- **Grenzwerte und Regeln:** `limits.Table` entspricht der freigegebenen Tabelle (R6, R15, R7, R10, R11 für 2025–2027). Gelb ab 80 % (`basis*100 >= limit*80`, ohne Überlauf), gelb bis einschließlich Grenze, rot darüber. Die Rechtsgrundlagen stimmen mit der Spec überein. Die Tests decken die Grenzfälle ab: 39.999,99 / 40.000,00 / 50.000,00 / 50.000,01 €, 2025 mit 45.000 €, genau 80 % und genau die Grenze.
- **small_business_current:** grün unter 20.000 €, gelb ab 20.000 €. Über 25.000 € bleibt es gelb und bekommt `next_year_no_small_business`. Über 100.000 € ist es rot ohne Grund. Die Tests prüfen 25.000,00 / 25.000,01 / 100.000,00 / 100.000,01 €. Nur `taxable_turnover` zählt.
- **Rangfolge:** `off` kommt vor `no_limits`, und `no_limits` kommt vor `prior_year_missing`. Das ist vertretbar und getestet. Für 2024/2028 sind aktive Ampeln `grey`/`no_limits`.
- **Summen:** Ein Storno hat die Gegenart und mindert über `reverses_id` die Seite des Originals. `ReverseEntry` kopiert die Positionen und bucht im Jahr des Originals; die Rechnung ohne Join funktioniert also auch über Jahresgrenzen. Umbuchungen fließen nur in die Bestände und in `transfers_cents` ein. Bei einem Paarstorno bucht die Umkehrung der `TRANSFER_IN` ein `TRANSFER_OUT` mit `reverses_id`; die Summe wird abgezogen und ergibt netto 0. Aufteilungen werden je Position gruppiert. Die Gesamtsumme zählt jede Position einmal. `Kategorie` und `Kostenstelle` summieren sich zum selben Gesamtwert. Die Überlaufprüfung läuft über `checked`, und SQLites `integer overflow` wird zu `ErrOverflow`.
- **verifyChain-Refactoring:** Der Rumpf ist unverändert in `verifyChain(ctx, tx, year)` verschoben. `VerifyChain` prüft weiterhin zuerst `yearState` und behält die Fehlerabbildung bei. Das Ergebnis bei Fehler ist weiterhin `ChainResult{}`. Keine Verhaltensänderung.
- **Routen und Header:** Jahr 2000–9999 wird geprüft, ein unbekanntes Jahr ergibt 404. `no-store` und `nosniff` kommen aus der Middleware. Der Bericht setzt CSP und `Referrer-Policy: no-referrer`. Die CSV hat `attachment` und CSP `default-src 'none'`. Alles in einer Transaktion (konsistenter Stand).
- **Tests:** AK 1–12 sind durch die Tests in `store/overview_test.go`, `limits/limits_test.go`, `printout/printout_test.go` und `api/overview_test.go` abgedeckt. Die Tests prüfen Verhalten, auch Stornos über die Jahresgrenze und TAKINGS (direkt über `insertEntry`, weil F3a fehlt).

## Hinweise für Reviewer (build.md) – Bewertung
- Die Begründung zu AK 3 ist akzeptabel: `aggregate` mit `MaxInt64`-Zeilen und die Abbildung des SQLite-Fehlers sind getestet.
- Konten-, Kategorie- und Kostenstellen-Filter sowie die Semantik von `transfers_cents` sind plausibel und dokumentiert.
- Die CSV-Konten-Zeilen zeigen Zu- und Abgang statt Bestände. Das passt zu den festen Spalten.
- Sport-Ampel für 2024: `off` hat Vorrang vor `no_limits`. Die Spec lässt beides zu.

## Befunde
1. [niedrig] modules/finanzen/internal/limits/limits.go:`Lights` – Bei `small_business_current` überschreibt der Code den Zustand nach `light(...)` noch einmal. Das Muster „setzen, dann überschreiben“ ist schwer lesbar. → Optional als eigener Zweig mit Kommentar vereinfachen. Kein Muss.
2. [niedrig] modules/finanzen/internal/store/overview.go:`Overview` – Für Y−1 werden alle Summen mit `yearSums` berechnet, obwohl `Basis` und die Bericht-Vorjahresspalte genügen. Der Aufwand ist klein (zwei Abfragen) und gerechtfertigt. → Nichts zu tun.

Keine Befunde der Stufe hoch oder mittel.

Urteil: OK
