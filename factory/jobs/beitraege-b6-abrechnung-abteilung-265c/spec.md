# Beiträge B6: Abrechnung je Abteilung

## Ziel
Kassenwartin und Vorstand müssen heute aus der Liste der offenen Posten von Hand zusammenzählen, was jede Abteilung an Beiträgen soll, was eingegangen ist und was offen bleibt. Danach liefert das Modul für einen Beitragszeitraum eine Abrechnung je Abteilung und Beitragsart mit Soll, Ist, offen, Rücklastschriften und Gebühren. Es gibt sie am Bildschirm, als CSV für die Buchhaltung und zum Drucken, nur mit Summen und Anzahlen.

## Umfang
- **Store** `modules/beitraege/internal/store/report.go`: `DepartmentReport(ctx, within string)`. `within` ist ein Zeitraum in einer der vier Formen von `ParsePeriod`; ausgewertet werden alle Schlüssel `(member, fee_type_id, period)` mit `period IN periodsWithin(within)`, wie bei `OpenItems`. Abteilung eines Schlüssels ist die `department_id` seines Postens mit der höchsten Revision (wie `OpenItems`). Pro Zeile (Abteilung × Beitragsart) gibt es: `members` (verschiedene Mitglieder), `charged_cents` (Soll netto inkl. Storno), `received_cents` (DEBIT, TRANSFER, CASH, OTHER), `returned_cents` und `returned_count` (RETURN als positiver Betrag, Anzahl verschiedener Einzugsposten), `refunded_cents` (REFUND), `offset_cents` (OFFSET netto), `paid_cents` (Ist = Summe aller Zahlungen), `open_cents` (Σ max(Soll−Ist, 0) je Schlüssel), `credit_cents` (Σ max(Ist−Soll, 0) je Schlüssel). Dazu kommen Summen je Abteilung und eine Gesamtsumme. `members` zählt dort jeweils verschieden, deshalb ist die Gesamtzahl der Mitglieder nicht die Summe der Abteilungen. Gerechnet wird in einer SQL-Abfrage mit `addCents`-Überlaufprüfung. Der Index `charges_period` gibt es schon, deshalb ist **keine Migration** nötig.
- **Gebühren:** Sollposten mit `fee_type_id` `rf:…` (Rücklastschriftgebühr, B3b-1) erscheinen je Abteilung als eine eigene Zeile `kind: "bank_fees"` statt einer Zeile je Einzugsposten. Da ihr `period` ein Jahr ist, erscheinen sie nur, wenn `within` ein Jahr ist. Die Oberfläche und die Hilfe weisen darauf hin.
- **API** (`internal/api/report.go`, Routen in `server.go`, alle mit `beitraege.lesen`):
  - `GET /api/department-report?within=` liefert JSON mit Zeilen, Abteilungssummen und Gesamtsumme. Die Namen von Abteilung und Beitragsart kommen live aus `Directory.FeeTypes`. Antwortet der Kern nicht und gibt es keinen Cache, ist `department_name`/`fee_type_name` gleich `null` und die Antwort trotzdem 200.
  - `GET /api/department-report/csv?within=&lang=de|en` liefert die CSV wie `printout.AuditCSV` (de: `;` und Dezimalkomma, en: `,` und Punkt, Formelschutz `csvText`). Dateiname `printout.FileName(lang, "department-report", within)`.
  - `GET /api/department-report/print?within=&lang=` liefert eine Druckseite aus `internal/printout` mit dem vorhandenen Stil (`StyleSource`, CSP-Hash bleibt gleich). Kopf: Vereinsname, Zeitraum, Stand-Datum.
- **Oberfläche** `web/beitraege/src/pages/report.tsx`, Route `/report`, in `nav.ts` `BELOW['/report'] = '/'`. Links stehen auf der Sollliste und auf `/audit`. Auf der Seite gibt es `PeriodPicker` (Vorgabe: laufendes Jahr), am Desktop eine Tabelle je Abteilung mit Zeilen je Beitragsart und Summenzeile, ab 360 px Karten je Abteilung, die Gesamtsumme, „CSV herunterladen“ (Sprache wählbar wie `/audit`) und „Drucken“ über `@vereinos/ui/lib/printout`. API-Hooks in `api/hooks.ts`, Typen in `types.ts`, Texte in `locales/de|en`.
- **Doku:** neue Hilfeseite `docs/hilfe/{de,en}/beitraege-abrechnung.md` (≤ 60 Zeilen, Anker `abrechnung`, `zeitraum`, `spalten`, `weitergabe`), registriert in `docs/hilfe/hilfe_test.go`. Dazu `modules/beitraege/README.md` („Was es kann“) und `docs/datenschutz/beitraege.md` (Absatz „Abrechnung je Abteilung“: keine neue Datenart, nur Summen). Version `beitraege` 2026.11.21.
- **Browserablauf** `web/e2e/flows/beitraege/abrechnung.spec.ts`: Sollstellung, eine Zahlung, Seite öffnen, Summen prüfen, CSV laden. `fetch` in `page.evaluate` muss den Antwort-Body lesen (`await r.text()`/`.json()`).

## Festlegungen (nach Empfehlung)
- **Zeitraum = Beitragszeitraum, nicht Zahlungsdatum.** Ist umfasst alle bis heute erfassten Zahlungen auf die Posten des Zeitraums. So gilt je Zeile `charged − paid = open − credit`, und die Zahlen passen zur Liste der offenen Posten. Zahlungseingänge nach Datum (Zufluss) gehören in die Kasse/EÜR (Finanzen).
- **Mehrere Abteilungen:** Ein Mitglied hat je Zugehörigkeit eigene Sollposten mit `department_id` (Kopie bei Sollstellung). Jeder Betrag zählt deshalb genau in einer Abteilung, nichts wird doppelt summiert und nichts aufgeteilt. Das Mitglied zählt in jeder seiner Abteilungen einmal mit, in der Gesamtzahl nur einmal.
- **Ohne Abteilung:** Das kommt nicht vor, weil Sollposten nur aus Zugehörigkeiten mit Abteilung entstehen (`decodeMemberships` lehnt welche ohne ab). Gebühren erben die Abteilung (B3b-1). Eine im Kern gelöschte Abteilung bleibt mit ihrer ID in der Abrechnung, damit die Summen stimmen. Sie heißt dann „Unbekannte Abteilung (xxxxxxxx)“ mit den ersten 8 Zeichen der ID.
- **Kleine Abteilungen (1–2 Mitglieder):** Es wird nichts unterdrückt. Alle, die `beitraege.lesen` haben, sehen die offenen Posten ohnehin mit Namen, und die Buchhaltung braucht vollständige Summen. Bei `members ≤ 2` zeigen Oberfläche und Druck den Hinweis „Wenige Mitglieder: Summen lassen auf einzelne Personen schließen, vor Weitergabe prüfen“. Die CSV enthält die Spalte `members`, die Hilfe erklärt die Weitergabe.
- Es gibt keinen Eintrag ins Prüfprotokoll für CSV oder Druck, weil beide keine personenbezogenen Daten enthalten. Die Zeilen sind nach Abteilungsname, dann Beitragsart sortiert, die Gebührenzeile steht zuletzt.

## Nicht im Umfang
DATEV-Buchungsstapel, Stichtag für Ist, Auswertung nach Zahlungsdatum, Sicht für Abteilungsleitungen nur auf die eigene Abteilung (VS Teil 4b), Diagramme.

## Akzeptanzkriterien
1. `GET /api/department-report?within=2027` liefert je Abteilung × Beitragsart die Felder aus „Umfang“ sowie Abteilungs- und Gesamtsummen. Ein tabellengetriebener Store-Test deckt ab: Sollstellung, Überweisung, bar, Lastschrift gebucht, Rücklastschrift, Erstattung, Verrechnung über zwei Abteilungen, Storno, Korrektur (Revision 2) und Guthaben.
2. Für jede Zeile und jede Summe gilt `charged − paid = open − credit`. Die Summe von `open_cents` ist gleich der Summe der offenen Beträge aus `OpenItems` mit gleichem `within` (Test).
3. Ein Mitglied in zwei Abteilungen zählt in beiden Abteilungen bei `members` einmal mit, in der Gesamtsumme einmal. Seine Beträge erscheinen jeweils nur in der Abteilung ihres Postens (Test).
4. Rücklastschriften: Nach einer Rückbuchung über zwei Posten derselben Abteilung ist `returned_count` = 1 und `returned_cents` = Summe der beiden RETURN-Beträge. Die Gebühr steht in der Zeile `bank_fees` derselben Abteilung, nicht in der Beitragsart. Bei `within=2027-H1` fehlt die Gebührenzeile (Test).
5. `within` mit `2027`, `2027-H2`, `2027-Q3` und `2027-03` liefert jeweils die Schlüssel aus `periodsWithin`. Ein ungültiger Wert ergibt 400 `invalid` mit Feld `within`. Ein Zeitraum ohne Posten ergibt 200 mit leeren Zeilen und Nullsummen.
6. Rechte-Tabellentest: Alle drei Routen antworten ohne `beitraege.lesen` mit 403, mit `beitraege.lesen` allein mit 200. Es gibt keine neuen Rechte und `permissions` im Manifest bleibt unverändert.
7. Die Antworten (JSON, CSV, Druck) enthalten weder Mitglieds-Pseudonyme noch Namen, IBAN oder Mandatsreferenzen. Ein Test prüft das mit bekannten Testwerten.
8. Die CSV hat in de `;` und Dezimalkomma, in en `,` und Punkt, eine Kopfzeile aus i18n des printout-Pakets und eine Spalte `members`. Ein Abteilungsname, der mit `=`/`+`/`-`/`@` beginnt, wird entschärft. Die Gesamtzeile steht zuletzt (Golden-Test de und en).
9. Antwortet der Kern nicht und ist der Cache leer, liefert der Bericht trotzdem 200 mit `department_name: null`. Oberfläche, CSV und Druck zeigen dann „Unbekannte Abteilung (xxxxxxxx)“ (Test).
10. Die Seite `/report` zeigt nach Wahl des Zeitraums die Tabelle bzw. bei 360 px Karten, den Hinweis bei ≤ 2 Mitgliedern und bei Halbjahr/Quartal/Monat den Satz zu Gebühren. CSV-Download und Drucken funktionieren. Vitest prüft Laden, Fehler, leere Abrechnung und den Hinweis. `./scripts/browsercheck` ist für `/report` grün (360 px/Desktop, hell/dunkel, axe, CSP).
11. Alle Texte stehen in de und en (i18n-Test grün). Die Hilfeseite hat höchstens 60 Zeilen und ist in `hilfe_test.go` registriert. README und `docs/datenschutz/beitraege.md` sind ergänzt.
12. Der Browserablauf `abrechnung.spec.ts` läuft grün, `./scripts/check` ist grün.

## Sicherheit & Datenschutz
- Lesen nur mit `beitraege.lesen`. Es gibt keine neue Kern-Berechtigung und kein neues Recht, nichts in `guest_rights`.
- Es entsteht keine neue Datenart und nichts wird gespeichert, deshalb bleiben `/vos/records`, Export und Erase unverändert. Der Bericht rechnet aus Sollposten und Zahlungen, deren Fristen (8 Jahre, R6) schon gelten. Gelöschte bzw. gesperrte Posten fallen nach dem Fristlauf automatisch heraus.
- Es gibt nur Summen und Anzahlen, keine Pseudonyme in der Antwort. Das Risiko bei kleinen Abteilungen ist unter „Festlegungen“ bewertet. Logs enthalten nur Methode, Route, Status und Dauer.
- Druck und CSV werden auf dem Server erzeugt, und es gibt keine Datei im Volume. Die CSP bleibt unverändert, weil derselbe Stil-Hash gilt.

## Bedienung
Es gibt keinen Assistenten, die Seite ist eine reine Auswertung. Alle Texte kommen über i18n (de + en). Es gelten Material-3-Tokens und keine festen Farben. Beträge werden mit `Intl.NumberFormat` in der Sprache der Oberfläche angezeigt. Bei leerem Zeitraum steht dort „Für diesen Zeitraum gibt es keine Sollposten“ mit Link zur Sollstellung (nur mit `beitraege.verwalten`).

## Vorbild
OpenJVerein (Auswertung Beiträge je Beitragsgruppe): Wir übernehmen die Gliederung nach Gruppe mit Soll/Ist/offen. CSV und Druck folgen den eigenen Mustern (`/audit`, Vorabankündigungsliste).

## Später
- **B6-iii DATEV:** Buchungsstapel (EXTF) der Abrechnung je Abteilung nach Muster Imkerei 3e-iii (`modules/imkerei/internal/datev`), Konten „bitte prüfen“, mit Mensch-Prüfpunkt R10. Erst danach ein gemeinsames Paket unter `sdk/` (E8).
- Stichtag für Ist (`paid_on ≤ Stichtag`) für den Jahresabschluss.
- Sicht nur auf die eigene Abteilung für Abteilungsleitungen (VS Teil 4b).

## Entscheidungen für den Maintainer
- **R10 nach B6-iii verschieben?** Laut Konzept (Abschnitt 7) soll R10 (Umsatzsteuer, Zuwendungen, DATEV-Konten) vor dem Merge von B6 geprüft werden. B6 ohne DATEV macht aber keine steuerliche Aussage und schlägt keine Konten vor, es zeigt nur Summen. Empfehlung: R10 an B6-iii (DATEV) binden und im Konzept entsprechend nachtragen. **Der Bau kann sofort beginnen.** Bleibt R10 an B6, blockiert es nur den Merge, nicht den Bau.
