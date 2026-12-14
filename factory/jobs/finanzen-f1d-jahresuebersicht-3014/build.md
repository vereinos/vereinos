## Runde 1
Status: FERTIG
Commits: 81e2512c finanzen: year overview, traffic lights, draft cash report, CSV (F1d)
Geändert:
- `modules/finanzen/internal/store/overview.go` (neu): `Overview(ctx, year)` in einer Transaktion: Bestände je Konto (SQL `GROUP BY account_id`), EÜR je (Bereich, Kategorie, Kostenstelle) per SQL `GROUP BY`, in Go mit geprüfter Addition zu Bereich/Kategorie/Kostenstelle/Gesamt verdichtet (`ErrOverflow`; SQLites `integer overflow` von `sum()` wird ebenfalls `ErrOverflow`), `transfers_cents`, Kettenkopf, Vorjahressummen (`Prior`, nur intern) und Einstellungen für die Ampeln.
- `modules/finanzen/internal/store/chain.go`: `VerifyChain` in `verifyChain(ctx, tx, year)` ausgelagert, damit die Übersicht Kette und Summen aus einer Transaktion liest; Verhalten unverändert.
- `modules/finanzen/internal/limits/limits.go` (neu): Tabelle `Table` 2025–2027 (WGB, Sport, KU Vorjahr/laufend, zeitnahe Mittelverwendung, § 23a) mit Quellenangabe im Paketkommentar, Rechtsgrundlagen als Konstanten, `Lights(year, sums, settings, prior)`.
- `modules/finanzen/internal/printout/report.go`, `report.css`, `csv.go` (neu): Kassenbericht (html/template, Deutsch, „Entwurf“, CSP mit Style-Hash `StyleSource`/`CSP`), CSV mit BOM, `;`, CRLF, Dezimalkomma und `csvText` (kopiert aus beitraege).
- `modules/finanzen/internal/api/overview.go` (neu): die drei Routen samt Headern; `server.go` nur +4 Zeilen (Interface-Methode `Overview`, drei Routen), damit F2a-i konfliktarm bleibt.
- Tests: `store/overview_test.go` (AK 1, 3, 4), `limits/limits_test.go` (AK 5–9), `printout/printout_test.go` (AK 4, 10, 11), `api/overview_test.go` (AK 2, 4, 10, 11, 12).
- `modules/finanzen/module.json`: Version 2026.11.5.
- `docs/finanzen-verfahren.md`: neuer Abschnitt 10 „Jahresübersicht und Kassenbericht“ (Zuflussprinzip, Stornos, Umbuchungen, Bestände, Ampel-Tabelle mit R6/R7/R10/R15, Kassenbericht als Entwurf mit R11/R12, CSV), Rollenzeile, Änderungsverzeichnis.
- `modules/finanzen/README.md`: nur ein neuer Unterabschnitt „Jahresübersicht und Kassenbericht (F1d)“ vor „Entwürfe“ (Kopfzeile/Stand und Rechte-Tabelle nicht angefasst, wegen F2a-i).
Prüfungen: ./scripts/check – grün (inkl. web nach `pnpm install` im Worktree; `# skipped 0`)
Review-Punkte: – (Runde 1)
Hinweise für Reviewer:
- **Grenzwerte (R6, R7, R10, R11, R15)** stehen ausschließlich in `internal/limits/limits.go` (`Table`); der Bericht holt den § 23a-Wert von dort (`printout.VATNote`). Änderungen dort brechen bewusst `TestTable`/`TestVATNote`, die die freigegebenen Zahlen festschreiben.
- **Storno-Semantik:** ohne Join aufs Original – ein Storno hat die Gegenart, also mindert `OUT` mit `reverses_id` die Einnahmen und `IN` mit `reverses_id` die Ausgaben. Funktioniert damit auch jahresübergreifend. Weil `ReverseEntry` heute nur im Jahr des Originals storniert, legt der Test die Vorjahres-Stornos und die Tageslosung (`TAKINGS`, kommt erst mit F3a) direkt über `insertEntry` an.
- **`transfers_cents`** = Summe der `TRANSFER_OUT` minus die der stornierten Umbuchungen (Storno eines Paares erzeugt wieder ein `TRANSFER_OUT`).
- **Ampel-Reihenfolge:** `off` geht vor `grey/no_limits` (eine nicht greifende Ampel bleibt aus, auch 2024/2028); `no_limits` vor `prior_year_missing`. `small_business_current`: grün < 80 % der Vorjahresgrenze (20.000 €), gelb ab 20.000 € bis 100.000 €, ab > 25.000 € mit `reason: next_year_no_small_business`, rot > 100.000 €; `limit_cents` ist dabei die Grenze des laufenden Jahres (100.000 €). `reason` ist sonst nur bei `grey` gesetzt; die roten Hinweistexte („Steuerberatung hinzuziehen“ usw.) übersetzt F2b je Schlüssel und Zustand.
- **AK 3 (Überlauf):** Mit `MaxEntryCents` je Buchung ist ein echter int64-Überlauf über die Datenbank praktisch nicht erzeugbar; getestet wird deshalb `aggregate` mit mehreren `MaxInt64`/`MinInt64`-Zeilen (und ein Fall mit mehreren `MaxEntryCents`, der korrekt rechnet) sowie die Abbildung von SQLites `integer overflow` auf `ErrOverflow`. Die Route antwortet dann `500 internal` (Log ohne Beträge).
- **Konten in der Übersicht:** aktive Konten plus solche mit Anfangsbestand oder Buchungen im Jahr; ein deaktiviertes Konto ohne beides fällt weg.
- **Kostenstellen:** nur solche mit Positionen, nach Name, die Zeile `null` zuletzt und nur, wenn es Positionen ohne Kostenstelle gibt. Kategorien ebenso nur mit Positionen.
- **CSV:** Abschnitt `Konto` hat in „Einnahmen/Ausgaben/Überschuss“ Zu- und Abgänge des Kontos (inkl. Umbuchungen) und deren Differenz; Anfangs-/Endbestand stehen nicht in der CSV (feste Spalten der Spec). `\tD` als Name ist über die API nicht anlegbar (Namen ohne Steuerzeichen), der Formelschutz wird daher in `printout` direkt geprüft.
- `Referrer-Policy: no-referrer` setzt der Bericht-Handler über das `same-origin` der Middleware.
