# Finanzen F6-ii: Oberfläche Rücklagen

## Ziel
Seit F6-i führt das Modul Rücklagen nach § 62 Abs. 1 Nr. 1–3 AO nur über die API; der Kassenwart kann sie nicht anlegen oder Beschlüsse eintragen, Vorstand und Kassenprüfer sehen sie nur im Kassenbericht. Danach gibt es je Geschäftsjahr eine Seite „Rücklagen“ mit Ständen, Bewegungen und verständlichen Hinweisen. Der Kassenwart pflegt sie dort am Handy wie am Rechner, Leser sehen und drucken sie.

## Umfang
- **Seite** `web/finanzen/src/pages/reserves.tsx`, Route `/reserves?year=…` in `app.tsx` hinter `NotForSubCash`, in `lib/nav.ts` unter `also` der Übersicht. Jahr wie beim Haushaltsplan: Auswahl der eröffneten Geschäftsjahre, ohne `year` das laufende, wenn es eröffnet ist, sonst das jüngste. In `overview.tsx` ein Knopf „Rücklagen {Jahr}“ direkt nach „Haushaltsplan {Jahr}“.
- **Daten:** Typen in `types.ts` (`ReserveYear`, `ReserveInYear`, `ReserveMove`, `ReserveFigures`), Aufrufe in `api/` für die fünf Routen `GET /api/years/{year}/reserves`, `POST /api/reserves`, `DELETE /api/reserves/{id}`, `POST /api/reserves/{id}/moves`, `POST /api/reserve-moves/{id}/reverse`, Hook mit `gcTime: 0` (Freitexte). Nach jeder Änderung die Abfragen der Rücklagen und des Kassenberichts bzw. der Übersicht des Jahres neu laden. `GET /api/reserves/{id}` bleibt ungenutzt.
- **Liste** nach Art gruppiert (Reihenfolge des Servers): Name, Zweck, geplantes Jahr, Stand 1.1., Zuführungen, Auflösungen, Stand 31.12.; darunter die Bewegungen des Jahres mit Tag, Gremium, Fundstelle, Art, Betrag; ein Gegeneintrag mit Grund und Verweis auf die berichtigte Bewegung, eine berichtigte mit „berichtigt“. Unter der Liste Summen und „Endbestände aller Konten“ (`funds_cents`). Am Handy eine Karte je Rücklage (wie Positionen im Haushaltsplan), Tabellen mit festen Spaltenbreiten erst ab `xl`. Leere Liste: kurzer Text und (mit Recht) „Rücklage anlegen“. Oben ein fester Satz: „Rücklagen sind Beschlüsse, keine Buchungen; sie ändern Bestände und Überschuss nicht und sind nicht Gegenstand der Kassenprüfung. Die Kasse gibt Hinweise, sperrt deswegen nichts und berät nicht steuerlich.“
- **Dialoge** (Komponenten unter `components/`, jede Bestätigung speichert sofort): *Anlegen* mit Art (drei Optionen mit Kurzerklärung Nr. 1–3), Name (1–80), Zweck (0–500, Hinweis „keine Namen von Personen“), geplantes Jahr optional (2000–2100). *Löschen* nur bei `has_moves = false`, mit Rückfrage. *Zuführung/Auflösung* mit Jahr = Seitenjahr (nur angezeigt), Betrag (Eingabe wie im Haushaltsplan, 0,01 bis 1.000.000.000,00 €), Tag des Beschlusses (vorbelegt heute, 1.1. des Jahres bis heute), Gremium (`MEMBERS_MEETING`/`BOARD`/`OTHER`, Texte `budget.body.*` wiederverwenden), Fundstelle optional (≤ 200, „keine Namen“), Häkchen „Beschluss liegt vor, Eintrag ist endgültig“ → `confirm: true`. *Gegeneintrag* an jeder Bewegung ohne `reverses_id` und ohne `reversed_by`: Grund Pflicht (1–200), Häkchen, Erklärung „gleicher Betrag, zählt negativ, nicht rückgängig zu machen“. Grenzen werden vor dem Senden geprüft; der Server bleibt maßgeblich.
- **Hinweise:** Jahres-Hinweise (`timely_use_exempt`, `free_cap`, `replacement_cap`, `exceeds_funds`) als Banner über der Liste, `no_plan` an der Rücklage, `late_allocation` an der Bewegung; Wortlaut unter „Festlegungen“. Unbekannter Code: allgemeiner Text „Hinweis der Kasse ({{code}})“.
- **Fehler:** `reserve_negative`, `move_reversed`, `reserve_has_moves` neu in `lib/errors.ts` mit eigenem Text; `is_reversal`, `unconfirmed`, `restore_unconfirmed`, `invalid`, `not_found`, `year_not_found` vorhanden, Text prüfen. Nach `409` lädt die Liste neu.
- **Druck:** „Drucken“ mit `components/print-head.tsx` (Vereinsname), Liste, Summen, Hinweise und fester Satz; ohne Knöpfe; A4 ohne Überlauf.
- **Hilfe:** `docs/hilfe/{de,en}/finanzen-ruecklagen.md` (≤ 60 Zeilen) mit Ankern `anlegen`, `beschluss`, `gegeneintrag`, `hinweise`, `drucken`; Eintrag in `docs/hilfe/hilfe_test.go` (Anker, Zusammenfassung „Reserves“), `RESERVES_HELP` in `lib/help.ts`, Hilfe-Links an Seite, Dialogen und Hinweisen; Verweis aus `finanzen.md` und `finanzen-haushalt.md` nur, wenn die Zeilengrenze hält.
- **i18n:** alle Texte de + en in `locales/`. **Doku:** Satz zur Oberfläche in Abschnitt 15 von `docs/finanzen-verfahren.md`, Zeile im Änderungsverzeichnis, Modulversion `2026.11.48` in `modules/finanzen/module.json`.

## Nicht im Umfang
Jede Backend-Änderung, Migration, neue Route oder neues Recht; Gesamtansicht aller Jahre einer Rücklage (`GET /api/reserves/{id}`); Rücklagen in Jahresübersicht-Druck und CSV; Berechnung von Höchstgrenzen; Vermerk an Bewegungen nach dem Prüfvermerk.

## Nicht in diesem Job
Im Backend fehlt für diese Oberfläche nichts: Die Jahresliste liefert Stände, Bewegungen, Hinweise, `has_moves`, `reversed_by` und `funds_cents`; ein Gegeneintrag zu einer Bewegung eines früheren Jahres geht über die Liste jenes Jahres.

## Akzeptanzkriterien
1. Die Übersicht zeigt Lesern „Rücklagen {Jahr}“; der Knopf führt zu `/reserves?year={Jahr}`, die Jahresauswahl wechselt das Jahr in der URL, ohne `year` gilt die Regel aus „Umfang“ (Vitest).
2. Die Liste zeigt je Rücklage Art, Name, Zweck, geplantes Jahr, Stand 1.1., Zuführungen, Auflösungen, Stand 31.12. und die Bewegungen des Jahres, dazu Summen und Endbestände der Konten; Beträge mit `format.ts` (Vitest mit Beispieldaten).
3. Alle sechs Hinweis-Codes und die neuen Fehlercodes haben einen Text in de und en; ein Test bricht, wenn ein Code aus `HINT_CODES` oder `ERROR_CODES` in einer Sprache fehlt; `exceeds_funds` nennt beide Summen.
4. Anlegen: Mit gültigen Angaben steht die Rücklage nach Bestätigen in der Liste; Name leer oder > 80 Zeichen, Zweck > 500, Jahr außerhalb 2000–2100 lassen sich nicht senden (Vitest).
5. Löschen erscheint nur ohne Bewegung, fragt nach und entfernt die Rücklage; bei `409 reserve_has_moves` zeigt die Seite den Text und lädt neu (Vitest).
6. Zuführung/Auflösung senden `year`, `kind`, `amount_cents`, `decided_on`, `decided_body`, `decided_ref` (nur wenn ausgefüllt) und `confirm: true`; ohne Häkchen ist „Eintragen“ gesperrt; ein Tag vor dem 1.1. oder nach heute ist nicht wählbar (Vitest auf den Request-Body).
7. `409 reserve_negative` bei Auflösung oder Gegeneintrag zeigt einen Text, der sagt, dass der Stand am Ende eines Jahres unter 0 fiele und nichts gespeichert ist (Vitest).
8. Gegeneintrag wird nur an Bewegungen ohne `reverses_id`/`reversed_by` angeboten, verlangt Grund und Häkchen, sendet `{confirm: true, reason}`; danach ist die Bewegung „berichtigt“ und der Stand angepasst; `move_reversed`/`is_reversal` zeigen ihren Text (Vitest).
9. Rechte: Mit nur `finanzen.lesen` gibt es keine Knöpfe zum Anlegen, Löschen, Eintragen oder Berichtigen, Drucken schon; eine reine Teilkasse erreicht `/reserves` nicht und sieht keinen Eintrag dorthin (Vitest wie `rights.test.tsx`, E2E-Schritt in `teilkasse-lesen.spec.ts`).
10. Drucken zeigt Vereinsname, Jahr, Liste, Summen, Hinweise und den festen Satz ohne Bedienelemente; am Bildschirm bei 360 px kein seitlicher Überlauf außerhalb gekennzeichneter Rahmen.
11. Hilfeseiten de/en existieren mit ≤ 60 Zeilen und den fünf Ankern; `go test ./docs/hilfe/...` grün; jeder Hilfe-Link der Seite zeigt auf einen vorhandenen Anker.
12. Neuer Ablauf `web/e2e/flows/finanzen/ruecklagen.spec.ts`: anlegen, zuführen, Hinweis `free_cap` sichtbar, Gegeneintrag, zweite Rücklage löschen, als Leser ohne Knöpfe; `./scripts/browsercheck` für `/reserves` (360 px/Desktop, hell/dunkel, CSP, Konsole, axe) und `./scripts/check` grün; Modulversion 2026.11.48.

## Sicherheit & Datenschutz
Der Server entscheidet über Rechte; die Oberfläche blendet nur aus (`close` für Schreiben, `read` für Lesen, `subCash` ohne Zugang). Name, Zweck, Fundstelle und Grund sind Freitexte, die Namen enthalten können: keine Ablage in `localStorage`/Service-Worker-Cache, `gcTime: 0`, nie in `console` oder Fehlermeldungen; Dialoge weisen auf „keine Namen“ hin. Keine neue Datenart, keine neue Löschfrist (Abschnitt 15 gilt). Keine fremden Module, nur `/api` des eigenen Moduls.

## Bedienung
Keine Assistenten, daher kein „Später“/„Jetzt nicht“; Dialoge haben „Abbrechen“ und geben den Fokus an den auslösenden Knopf zurück (`lib/return-focus.ts`). Material-3-Tokens aus `web/ui`, keine festen Farben; Hinweise als Hinweis-Banner, nicht als Fehler. Alle Texte über i18n. Offline sind Schreibknöpfe gesperrt wie im Haushaltsplan.

## Vorbild
Eigener Haushaltsplan (F5-ii): Beschluss-Dialog mit Tag/Gremium/Fundstelle, Karten am Handy, Druck mit `print-head`. Storno-Dialog (`reverse-dialog.tsx`) für den Gegeneintrag mit Pflicht-Grund. OpenJVerein führt Rücklagen als eigene Liste mit Zuführung/Auflösung – wir übernehmen die Trennung von Buchungen.

## Festlegungen (nach Empfehlung)
- Wortlaut Hinweise (de; en sinngemäß): `timely_use_exempt` „Die Einnahmen {Jahr} liegen unter der Grenze des § 55 Abs. 1 Nr. 5 Satz 4 AO (Ampel ‚Zeitnahe Mittelverwendung‘). Dann besteht keine Pflicht zur zeitnahen Mittelverwendung; Rücklagen sind hier Planung des Vereins.“ – `free_cap` „{Jahr} gibt es eine Zuführung an eine freie Rücklage. Die Höchstgrenze (ein Drittel des Überschusses der Vermögensverwaltung und 10 % der übrigen zeitnah zu verwendenden Mittel) und eine Nachholung in den zwei folgenden Jahren klärt eure Steuerberatung; die Kasse rechnet sie nicht.“ – `replacement_cap` „{Jahr} gibt es eine Zuführung an eine Wiederbeschaffungsrücklage. Die Höhe richtet sich nach der Abschreibung des Gegenstands; das klärt eure Steuerberatung.“ – `exceeds_funds` „Die Rücklagen zum 31.12. ({reserves}) sind höher als die Endbestände aller Konten zusammen ({funds}).“ – `no_plan` „Kein Jahr der Verwendung eingetragen.“ (neutral, ohne Rechtsaussage) – `late_allocation` „Beschlossen nach dem 31.12.{Jahr+2}. Nach § 62 Abs. 2 AO wird eine Rücklage bis zum Ende des zweiten folgenden Jahres gebildet; bitte mit der Steuerberatung klären.“ Begründung: deckt sich mit der Tabelle in Abschnitt 15, keine weitergehende Aussage.
- „Auflösung“ wird nur angeboten, wenn Stand 31.12. > 0; spätere Jahre prüft der Server (`reserve_negative`).
- Der Druck zeigt Zweck, Fundstelle und Grund wie der Bildschirm (Arbeitsliste für Vorstand und Prüfer); der Kassenbericht bleibt ohne sie.
- Menüpunkt: kein eigener Eintrag in der Navigation; Erreichbarkeit über die Übersicht wie beim Haushaltsplan.

## Entscheidungen für den Maintainer
Keine. Die Hinweistexte bleiben innerhalb der Tabelle in Abschnitt 15 und R8-b bis R8-e; der Bau kann beginnen.

## Später
- Backlog-Zeile: „Finanzen F6-iii: Rücklagen über alle Jahre – Ansicht einer Rücklage mit allen Bewegungen über `GET /api/reserves/{id}`, Vermerk an Bewegungen nach dem Prüfvermerk des Jahres, Rücklagen in Jahresübersicht-Druck und CSV – nach F6-ii (≤ 10 AK).“
