## Runde 1
Status: FERTIG
Commits: 097fa05e beitraege: account by department (B6) with CSV and printout · ab2e819a e2e: show the department of the account by department at 360 px
Geändert:
- `modules/beitraege/internal/store/report.go` (neu): `DepartmentReport(ctx, within)` – eine SQL-Abfrage liefert je Schlüssel (Mitglied, Beitragsart, Zeitraum in `periodsWithin`) Soll, Eingänge, RETURN, REFUND, OFFSET, Ist und die Einzugsposten der RETURNs; Abteilung = höchste Revision (wie `OpenItems`). Go summiert mit `addCents`/`subCents` je Zeile, Abteilung und gesamt; `members` und `returned_count` als Mengen (je Ebene verschieden gezählt); `rf:…` → eine Zeile `kind: "bank_fees"` je Abteilung. `Label(deps, feeTypes)` setzt Namen und sortiert (Abteilungsname, unbekannte nach ID; Beitragsart; Gebührenzeile zuletzt). Ungültiges `within` → `invalid("within")`. Keine Migration.
- `modules/beitraege/internal/store/report_test.go` (neu): tabellengetriebener Test über bookedFamily + eigene Posten: Sollstellung, Überweisung, bar, Lastschrift gebucht, Rücklastschrift über zwei Posten derselben Abteilung (returned_count 1, 180,00 €), Gebühr in `bank_fees`, Erstattung, Verrechnung über zwei Abteilungen, Storno, Korrektur (Rev. 2, Zahlung auf Rev. 1), Guthaben, Mitglied A in zwei Abteilungen (in jeder 1×, gesamt 1×); `charged − paid = open − credit` und `received − returned − refunded + offset = paid` für jede Zeile/Summe; Abgleich Summe open/credit mit `OpenItems` (open+credit) für 2027, H1, H2, Q3, 03, 2026, 2028; `within`-Formen inkl. Gebührenzeile nur im Jahr, leerer Zeitraum = Nullsummen; ungültige Werte; `Label` mit gelöschter Abteilung; Überlauf.
- `modules/beitraege/internal/printout/report.go` (+Test, neu): `DepartmentReportCSV` (Kopf aus Katalog, `;`/`,` bzw. `,`/`.`, `csvText`, Spalte Mitglieder, „Summe“ je Abteilung, „Gesamt“ zuletzt) und `DepartmentReportPage` (Stil `print.css` unverändert → CSP-Hash gleich; Kopf Verein/Zeitraum/Stand; je Abteilung Tabelle Soll/Ist/Offen/Guthaben + Tabelle „Woraus sich das Ist zusammensetzt“; Hinweis bei ≤ 2 Mitgliedern; Satz zu Gebühren unter einem Jahr). „Unbekannte Abteilung/Beitragsart (8 Zeichen)“. Golden-Strings de/en inkl. `=Kegeln` → `'=Kegeln`. `lists.go`: `FileName(lang, "department-report", within)`.
- `modules/beitraege/internal/api/report.go` (+Test, neu), `server.go`: drei GET-Routen mit `beitraege.lesen`; Namen live aus `Directory.FeeTypes`, bei Fehler/ohne Verzeichnis `null` und trotzdem 200 (Warn-Log nur mit Route); Club-Name für den Druck aus `Directory.ClubName`. Ungültig: `400 {"error":"invalid","field":"within"|"lang"}`. Log: nur Anzahl der Abteilungen.
- `api_test.go`: Rollentabelle um `reportRoleCases` (403 ohne Recht, 200 mit `beitraege.lesen` allein).
- `web/beitraege/src/pages/report.tsx` (neu), `app.tsx`, `lib/nav.ts` (`BELOW['/report'] = '/'`), `api/hooks.ts`, `lib/api.ts`, `types.ts`, `locales/de|en.json` (`report.*`), `pages/charges.tsx` und `pages/audit.tsx` (Link „Abrechnung je Abteilung“), `test/fake-server.ts`, `report.test.tsx` (Tabelle/Karten, Hinweis, Zeitraumwahl, Vorgabejahr, leer mit/ohne Sollstellungs-Link, Fehler + erneut, Links, CSV einmal mit Sprache, Druck ohne opener).
- `web/e2e/flows/beitraege/abrechnung.spec.ts` (neu, `steps.ts` nur importiert): Tennis-Monatssatz 2028-0(n+1) je Projekt, Sollstellung, eine Zahlung 10 €, Seite über Sollliste-Link, Zeitraum per Auswahl, Summen 4/40/10/30, CSV per Knopf (Dateiname) und per `fetch` in `page.evaluate` mit `await r.text()`, Druckfenster.
- `docs/hilfe/{de,en}/beitraege-abrechnung.md` (je 34 Zeilen, Anker abrechnung/zeitraum/spalten/weitergabe), `docs/hilfe/hilfe_test.go` registriert; `docs/datenschutz/beitraege.md` Absatz „Abrechnung je Abteilung“; `modules/beitraege/README.md`; `module.json` 2026.11.21.
Prüfungen: ./scripts/check – grün („✓ all checks passed“, „# skipped 0“). ./scripts/browsercheck --module beitraege – Exit 0, 52/52 grün (beitraege/abrechnung in allen vier Ansichten), Ordner `.cache/browsercheck/20261130T111249Z` im WT. Fotos selbst angesehen: `screenshots/beitraege/abrechnung/{mobile-hell,mobile-dunkel,desktop-hell,desktop-dunkel}/abrechnung/02-abrechnung-je-abteilung.png`, `03-abrechnung-abteilung-tennis.png` (Karte bei 360 px), `04-abrechnung-druck.png`.
Review-Punkte: – (Runde 1)
Hinweise für Reviewer:
- `refunded_cents` ist wie `returned_cents` positiv; `paid = received − returned − refunded + offset` (im Test geprüft).
- R10 nach Festlegung an B6-iii gebunden: keine Konten, keine steuerliche Aussage.
- Sortierung nach Namen braucht die Namen des Kerns; ohne Kern wird nach ID sortiert.
- Der Hinweis bei kleinen Abteilungen hängt an der Abteilungssumme (`total.members ≤ 2`), nicht an einzelnen Zeilen.
- Ein Ablauf-Foto mit dem Hinweis „Wenige Mitglieder“ gibt es nicht (im E2E hat Tennis 4 Mitglieder); vitest und Printout-Test decken ihn ab.

## Runde 2
Status: FERTIG
Commits: 7d773877 Merge branch 'main' into factory/beitraege-b6-abrechnung-abteilung-265c · 12e98b59 beitraege: clearer account by department (B6 review round 2)
Geändert:
- Merge mit main: Konflikt nur in `docs/hilfe/hilfe_test.go` (Liste der Hilfeseiten), aufgelöst mit beiden Seiten (`finanzen-ruecklagen` aus main, `beitraege-abrechnung` von hier).
- `web/beitraege/src/pages/report.tsx`: Satz „Es zählen die Beiträge für diesen Zeitraum, egal wann das Geld eingegangen ist …“ unter der Zeitraumwahl; Intro in Alltagssprache; über den Abteilungen eine Kurzerklärung Soll/Ist/Offen/Guthaben mit Hilfe-Link `#spalten`; Karten: bei einer Beitragsart nur eine Karte ohne Summe, Zeilen als „Beitragsart: …“ (Titel klein, abgesetzt von der Abteilung), Nullbeträge ausgeblendet (Soll, Ist, Offen bleiben); „Wenige Mitglieder“ auch je Zeile (Markierung + Hinweis „in markierten Zeilen“), Hinweis mit Link `#weitergabe`; Tabelle erst ab 1200 px, erste Spalte `sticky`, Summenzeile mit `bg-surface-container`, `border-t-2`, fett; `dt` mit `break-words`, Raster `grid-cols-[1fr_auto]`.
- `web/beitraege/src/lib/wide.ts`: `useWide(px)` mit Vorgabe 840, damit die Seite eine eigene Schwelle hat.
- `web/beitraege/src/locales/{de,en}.json`: neue Texte `report.byPeriod/columns/columnsHelp/smallRows/smallRow/smallHelp/feeTypeOf`, `report.intro` neu.
- `modules/beitraege/internal/printout/report.go` (+Test): Intro in Alltagssprache mit Begriffen in Klammern, Satz zum Beitragszeitraum, eigener Druckhinweis mit „du“ (gemeinsames `HowToPrint` mit „Sie“ bleibt für Mandats- und Mitgliederdrucke), Zeilen mit ≤ 2 Mitgliedern markiert „(Wenige Mitglieder)“ mit Hinweis „in markierten Zeilen“. Druck-Test (Golden-Ausschnitte) bewusst erneuert. `print.css` unverändert.
- `modules/beitraege/internal/store/report.go` (+Test): `collection_item_id IS NOT NULL` im FILTER; `TestDepartmentReportReturnWithoutItem` (Trigger im Test entfernt) – Betrag zählt, Anzahl 0; scheitert ohne die Änderung.
- `web/beitraege/src/report.test.tsx`: Hinweise je Abteilung/Zeile mit Link `#weitergabe`, Spalten-Link, Satz zum Zeitraum, Karten ohne doppelte Summe, Nullzeilen weg, Gesamt mit allen 9 Angaben, Markierung in der Tabelle.
- `web/e2e/flows/beitraege/abrechnung.spec.ts` (Ablauf dieses Jobs, `steps.ts` unverändert): Satz zum Zeitraum sichtbar; Desktop-Projekte zusätzlich bei 900 px (Karte, „Offen“/„Ist“ im Bild, keine Tabelle) mit Foto; neuer Test „Abrechnung, wenige Mitglieder“ mit `page.route` (Fußball mit Gebührenzeile von 1 Mitglied, Schach mit 2 Mitgliedern), prüft Hinweise, Markierung und Link, mit Foto.
- `docs/hilfe/{de,en}/beitraege-abrechnung.md`: Einstieg mit Menübezeichnung („im Menü **Einzug**, dort der Knopf **Kassenprüfung**“), Tabelle/Karte nach Bildschirmbreite, Karte ohne Nullbeträge; `#weitergabe` nennt die Spalte Mitglieder und die Markierung.
- `docs/datenschutz/beitraege.md`: Personenbezug bei Abteilungen/Zeilen mit 1–2 Mitgliedern benannt; kein Prüfprotokoll, weil dieselben Beträge mit `beitraege.lesen` ohnehin mit Namen sichtbar sind und die Prüfer-CSV auch nicht protokolliert wird.
Prüfungen: ./scripts/check – grün („✓ all checks passed“, „# skipped 0“) auf 12e98b59. ./scripts/browsercheck --module beitraege – Exit 0, 52/52 grün, 56 Tests bestanden, Ordner `.cache/browsercheck/20261130T115315Z` im WT. Fotos selbst angesehen (relativ zu `screenshots/beitraege/abrechnung/`):
  - 360 px, Karte mit einer Beitragsart: `mobile-hell/abrechnung/03-abrechnung-abteilung-tennis.png` (auch mobile-dunkel)
  - 900 px: `desktop-hell/abrechnung/04-abrechnung-bei-900-px.png` (auch desktop-dunkel)
  - Hinweis „Wenige Mitglieder“: `mobile-hell/abrechnung-wenige-mitglieder/02-abrechnung-hinweis-wenige-mitglieder.png`, `desktop-hell/abrechnung-wenige-mitglieder/02-…png` (Tabelle mit markierter Gebührenzeile)
  - Druck mit „du“ und Zeitraum-Satz: `desktop-hell/abrechnung/05-abrechnung-druck.png`
Review-Punkte:
- UX 1 (Zeitraum statt Zahlungsdatum): behoben, Seite und Druck, de/en.
- UX 2 + 4 (Karte doppelt, Nullzeilen): behoben; nur in den Karten, die Gesamtsumme zeigt weiter alle Angaben.
- UX 3 (Begriffe): behoben, Intro + Kurzerklärung mit Link `#spalten`.
- UX 5 / UI 4 (Selects mobil): nicht geändert – `PeriodPicker` ist gemeinsam mit der Sollliste; der neue Satz macht den Kopf eher länger. Bewusst belassen.
- UX 6 / UI 3 (Anrede Druck; Druck am Handy scrollt): Anrede behoben (eigener Hinweistext). Tabellen am Handy: nicht geändert, weil `print.css` (CSP-Hash) laut Auftrag unberührt bleibt.
- UX 7 / Security 1 (Hinweis je Zeile, Link): behoben, Seite und Druck; CSV unverändert (Spalte Mitglieder, Hilfe sagt, sie zu prüfen).
- UX 8 (Menübezeichnung): geprüft, „Einzug“ ist der Menüpunkt, „Kassenprüfung“ der Knopf; Hilfetext entsprechend präzisiert.
- Security 2: behoben in `docs/datenschutz/beitraege.md`.
- UI 1, 2, 5: behoben (1200 px + sticky Spalte, Summenzeile, `dt`). UI 6: Foto-Eigenheit, nichts zu tun.
- Code 1: behoben mit Test. Code 2 (O(Abteilungen × Zeilen)): nicht geändert, Performance-Kleinigkeit ohne Text-/Doku-Bezug. Code 3: kein Handlungsbedarf laut Review.
Hinweise für Reviewer:
- Ist eine ganze Abteilung klein, bekommen ihre Zeilen keine eigene Markierung (Hinweis oben gilt für alle); sonst markierte Zeilen + Hinweis „in markierten Zeilen“.
- Zwischen 840 und 1199 px zeigt nur diese Seite Karten statt Tabelle; die übrigen Seiten bleiben bei 840 px.
- Das Foto „wenige Mitglieder“ beruht auf einer per `page.route` vorgegebenen Antwort; die echten Rechenwege decken Go- und vitest-Tests ab.
- Version bleibt beitraege 2026.11.21.
