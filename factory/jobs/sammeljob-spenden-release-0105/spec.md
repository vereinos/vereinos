# Spenden: Sammeljob vor dem Release

## Ziel
Vor dem ersten Release mit dem Modul Spenden sollen nur noch die Kleinkram-Punkte behoben werden, die falsche Aussagen machen, den Datenschutz betreffen oder die Bedienung blockieren (Regel des Maintainers vom 2026-12-02). Am Code treffen noch drei Punkte zu: Ein großer Jahreslauf kann die 30-s-Grenze des Servers reißen und verliert dann die Druckliste. Der Einrichtungs-Assistent bleibt in Schritt 2 ohne sichtbaren Fehler stehen. Datenschutzdoku und Verarbeitungsverzeichnis nennen für sieben Datenarten Leser, die es nicht gibt. Danach sagen Oberfläche und Doku das, was der Code tut.

## Umfang
Gesichtet: alle Spenden-Zeilen in `factory/ideen.md` (X1a, S1a–S5-i, Kleinkram-3, Vereinsname, S7-i, S7-ii) und die offenen Fehlerzeilen in `factory/backlog.md` (Stand `main` 2706686e). Für den Job zählen nur die Zeilen mit „ja“.

| Punkt | Kat. | Beleg | im Job? |
|---|---|---|---|
| Untersuchung ERR_CONTENT_LENGTH_MISMATCH / WriteTimeout gegen `POST /api/receipts/runs` (Backlog) | c | `cmd/spenden/main.go:180` WriteTimeout 30 s; die Schleife in `internal/api/runs.go:252-283` hat kein Zeitbudget (bis zu 500 Transaktionen, dazu `runSelect` mit Anschriftblöcken von je bis zu 3 s); `web/spenden/src/pages/run.tsx:190-193` bricht bei einem Netzfehler ab, und das Ausgestellte dieses Aufrufs fehlt in der Druckliste. `writeReceipt` (`receipts.go:229`) ist korrekt, der Druck hat höchstens 50 Seiten | **ja** (Zeitbudget) |
| S4b-iii: Schritt 2 direkt aufgerufen ohne Vereinsdaten | c | `web/spenden/src/pages/setup.tsx:114-124`: Jede 400 landet an `club_name`. Das Feld gibt es nur in Schritt 1. Schritt 2 (Beitragsfrage, Zeile 141) zeigt nichts an und „Weiter“ tut nichts. Den Weg dorthin bietet die Zusammenfassung (`onGo`, Zeile 281) | **ja** |
| S7-ii: `docs/datenschutz/spenden.md` „alles, was … spenden.lesen heißt“ | a | Zeile 32 und Tabellenzeilen 12–14, 19–21, 24; `internal/api/records.go:119,132,145,223,236,249,298` nennen `readers`. Es gibt aber keine lesende Route für `audit`, `imports` oder `*_by_sub` (`internal/api/server.go:211-256`, kein JSON-Feld `*_by`) | **ja** |
| Mailstatus not_configured (Backlog) | Funktion | Oberfläche und Hilfe sagen ehrlich, dass der Status fehlt (`de.json:291`, `docs/hilfe/de/spenden-mail.md`) | nein |
| S5-i Register-Frische; Kleinkram MemberKnown/Addresses-Gesamtgrenze | erledigt | `coredir.FreshFor` 30 s (README:85), `AddressesTimeout` (`coredir/addresses.go:31`) | nein |
| S1c RowError-Zeile; S2a html_sha256 ohne Nonce; S3-i i18n value_above_cost/not_money | erledigt | `importcsv.go:117-122` (Dateizeile); `store/receipts.go:149,605` (Nonce); `locales/*.json:511-512` | nein |
| S3-i memberDonation-Fehler; S3-ii „Angaben gesperrt“ | Kosmetik | `subjects.go:250`: Der einzige weitere Fehler ist ein Unmarshal-Fehler, er erscheint ehrlich als `details_unavailable`. Ausstellen ist ohne Schlüssel schon gesperrt (`issue-lock.tsx`) | nein |
| S3-ii Ersatz einer Sachbestätigung per „Jahr“ | Regel | Ersatz „offene Zuwendung oder Jahr“ ist so spezifiziert (README:13). Eine Einschränkung wäre eine buchhalterische Regel | nein |
| X1a, S1a (ZWJ/ZWNJ, 24 h), S1b, S2b, S4a, S4b-ii, restliches S4b-iii, Kleinkram-3, Vereinsname U+2028, S7-i, Rest von S7-ii, Switch→web/ui, Wortlaut „Vereinsverwaltung“, Browsercheck „vorbelegt“ | Kosmetik/Test/Release-Schritt | Texte, Gliederung der Hilfe, Tests ohne bekannten Fehler, Leistung. „nach 2026.11.14“ stimmt (Tag `v2026.11.14` ohne spenden); die konkrete Version setzt der Release | nein |

Gebaut wird:
- **Zeitbudget des Jahreslaufs** (`modules/spenden/internal/api/runs.go`): Die Paketvariable `runBudget` (20 s, in Tests absenkbar wie `runLimit`) gilt ab Beginn der Anfrage. Ist das Budget vor dem nächsten Spender erschöpft, endet die Ausstellschleife. `remaining` zählt dann auch die geprüften, aber nicht ausgestellten Spender (`len(list) − Index des ersten nicht bearbeiteten`, `donors[i]` entspricht `list[i]`). `stopped` bleibt leer, die Oberfläche ruft wie bisher von selbst weiter. `runSelect` prüft das Budget vor jedem weiteren Anschriftblock. Im Log steht zusätzlich nur `budget_hit`.
- **Assistent** (`web/spenden/src/pages/setup.tsx`): Eine 400 von `PUT /api/settings` zeigt in Schritt 1 den Fehler am Feld aus `field` der Antwort (Rückfall `club_name`). In jedem anderen Schritt erscheint ein sichtbarer Fehler mit Knopf „Zu den Vereinsdaten“ (geht zu Schritt 1). Neue Texte in de und en.
- **Doku/Verzeichnis**: Für `settings_updated_by`, `exemptions_created_by`, `audit`, `donors_created_by`, `donations_created_by`, `imports` und `receipts_issued_by` nennen `records.go` und `docs/datenschutz/spenden.md` als Empfänger: im Verein niemand über das Modul, Auskunft über `/vos/export`. Den Satz in Zeile 32 („alles, was … heißt“) ersetzt eine Aufzählung dessen, was `spenden.lesen` über die Routen wirklich sieht. Die Liste im selben Absatz bleibt inhaltlich gleich.
- Version `spenden` 2026.11.19 → **2026.11.20**. Keine Migration, Manifest sonst unverändert (keine Zustimmung beim Update), README-Abschnitte zu Jahreslauf und Datenschutz nachziehen.

## Nicht im Umfang
Alle Zeilen mit „nein“. Außerdem nicht: S6 und Ehrenamt, das Sachspenden-Muster 034123 (prüft der Maintainer), eine Leseroute für das Prüfprotokoll, `SetWriteDeadline` je Route, Änderungen an WriteTimeout, Kern oder `sdk/`.

## Akzeptanzkriterien
1. Go-Test: Mit `runBudget` im Test fast null und drei ausstellbaren Spendern stellt `POST /api/receipts/runs` höchstens einen aus. Die Antwort hat `remaining` = Zahl der nicht ausgestellten, offenen Spender, kein `stopped`, Status 200.
2. Go-Test: Weitere Aufrufe mit normalem Budget stellen die übrigen aus, ohne Doppel und ohne Nummernlücke. Die Summe aus `issued` aller Aufrufe entspricht einem Lauf ohne Budget.
3. Go-Test: Ist das Budget erschöpft, bevor `runSelect` alle Blöcke geprüft hat, fragt es keinen weiteren Anschriftblock beim Kern an (Fake-Kern zählt die Anfragen), und `remaining` stimmt.
4. Go-Test: Ohne Budgetgrenze bleibt das Verhalten der bestehenden Lauf-Tests unverändert (alle grün, `runLimit` 500 gilt weiter).
5. Vitest: Assistent mit `?step=2` und leeren Vereinsdaten. „Weiter“ mit 400 `invalid` zeigt einen sichtbaren Fehler (role `alert` bzw. ChangeError) mit Knopf „Zu den Vereinsdaten“. Der Knopf führt zu Schritt 1.
6. Vitest: In Schritt 1 erscheint eine 400 mit `field: "tax_office"` am Feld Finanzamt (`aria-invalid`, Fokus) und nicht am Vereinsnamen.
7. i18n-Test grün: Neue Schlüssel gibt es in de und en, keine festen Texte.
8. Go-Test (`TestRecordsDocumented` oder neu): Die sieben genannten Datenarten tragen in `/vos/records` keine Empfänger mit `spenden.lesen`. Die Doku-Tabelle nennt für sie dasselbe.
9. `docs/datenschutz/spenden.md` enthält den Halbsatz „alles, was in der Tabelle oben „Konten mit `spenden.lesen`“ heißt“ nicht mehr. `TestRolesDocumented` ist angepasst und grün.
10. `module.json` und README tragen 2026.11.20, `./scripts/check` ist grün, `./scripts/browsercheck` für spenden (Einrichtung, Jahreslauf) ist ohne neue Befunde.

## Sicherheit & Datenschutz
Keine neuen Rechte, Routen, Daten oder Fristen. Das Zeitbudget beendet nur früher. Was ausgestellt ist, bleibt (je Spender eine Transaktion), und es gibt keinen Teilzustand. Das Log enthält weiter nur Anzahlen und Laufzeit. Die Verzeichnis-Änderung beschreibt den Ist-Zustand und erweitert keinen Zugriff. Modulgrenze unverändert (nur Kern-API).

## Bedienung
Assistent: Der Fehler in Schritt 2–4 nennt die Ursache („Erst die Vereinsdaten vollständig ausfüllen“) und bietet den Weg dorthin. „Später“ und „Jetzt nicht“ bleiben. Jahreslauf: Für Nutzer ändert sich nichts außer, dass große Läufe in mehreren Aufrufen laufen (der bestehende Zähler „Aufruf n“).

## Später
- Jahreslauf-Vorschau: Ist der Kern nicht erreichbar, erscheinen alle Mitglieder als „Anschrift fehlt“, ohne Hinweis auf die Ursache (`runs.go:63-70`, 100–110). Das ist nicht in den Quellen gelistet, deshalb in `factory/ideen.md` aufnehmen.
- Prüfprotokoll für Kassenprüfer lesbar machen (Zweck „Kassenprüfung“ in `records.go:145`) – Entscheidung Maintainer.
- Übrige Kosmetik-Zeilen bleiben in `factory/ideen.md`.
