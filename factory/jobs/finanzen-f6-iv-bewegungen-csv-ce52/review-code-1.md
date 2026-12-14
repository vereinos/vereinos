# Code-Review Runde 1
Prüfungen: ./scripts/check – grün (selbst gelaufen, Exit 0, kein Zeitlimit-Fehler)

## Belege der Akzeptanzkriterien
- AK 1: `printout/reservemovescsv.go` folgt `reservescsv.go` (BOM, `;`, CRLF über `csv.Writer`, `csvText`, `csvAmount`, immer deutsch). `TestReserveMovesCSV` prüft exakte Bytes: Zuführung, Auflösung, beide Gegeneinträge mit leeren Feldern, `ja`, Zeile `;Stand;…` aus `BalanceCents`. Ohne Bewegung (leer und nil) nur der Kopf. Name, Zweck, Fundstelle, Grund und `recorded_at` kommen nicht vor (Negativliste).
- AK 2: `ReserveMovesCSVName` hat einen Tabellentest mit `/`, `"`, Leerzeichen, Umlaut, Großbuchstaben, leerer ID und einer Regex-Prüfung. Der Handler nimmt `d.ID` aus dem Store. `TestReserveMovesCSVRoute` prüft `Content-Disposition` genau und ohne Namen.
- AK 3: Route in der Routentabelle mit `RightRead` ohne `partial`. `TestReserveRights` ist erweitert: Die Leseroute läuft durch dieselben Schleifen wie `reserves.csv` (401, Teilkasse 403, ohne Recht 403, lesen 200). Zusätzlich gibt es `text/csv` und zwei Fälle mit unbekannter ID (404). `TestReserveAuditAndLogs` prüft Prüfprotokoll unverändert, Route im Log und keine Namen oder Beträge.
- AK 4: vitest prüft Knopf mit und ohne Bewegung, Aufruf von `moves.csv`, Dateiname, Meldung, nichts im `localStorage`, en, Teilkasse ohne Knopf und den Chip-Text de und en. Der Knopf liegt neben „Drucken“ (`print:hidden`, `outline`).
- AK 5: check grün. Der Builder meldet `browsercheck` 92/92 mit Fotos. Ich habe es nicht wiederholt. Hilfe de/en je 30 und 58 Zeilen (≤ 60). Version 2026.11.58 in module.json, README und Änderungsverzeichnis.
- E2E (`ruecklagen.spec.ts`): Download-Ereignis, Dateiname, Meldung und Inhalt über `pageFetch`. Kein `route.fetch`, keine Zeitlimits geändert.
- Alter Chip-Wortlaut (`git grep`): nur noch im Änderungsverzeichnis 2026.11.54, im README-Kopf F6-iii, im Backlog, in Code-Kommentaren und in `finanzen-ruecklagen.md` Z. 55 (de/en, Fließtext, siehe Befund 2). Das ist so in Ordnung.

## Bewertung der drei Abweichungen
1. Gremium „anderes Gremium“ statt „Sonstiges“: akzeptiert. Es ist dasselbe `bodyName` wie in Oberfläche, Haushaltsplan-Druck und Haushalts-CSV. Die Spec sagt „deutscher Name des festen Werts“; die Klammer „Sonstiges“ war nur eine Skizze.
2. Lesen+Teilkasse 200: akzeptiert. Die Route verhält sich exakt wie `reserves.csv` und `GET /api/reserves/{id}`. Der Spec-Satz „Teilkasse allein oder lesen+Teilkasse 403“ passt nicht zur bestehenden Routenlogik. Das ist ein Fehler der Spec, kein Fehler im Code. Der Test belegt „Teilkasse allein 403“.
3. Alter Wortlaut im Fließtext von `finanzen-ruecklagen.md` Z. 55: akzeptiert. Der Satz ist grammatisch eingebettet („nach dem Prüfvermerk eingetragen wurde“), er zitiert den Chip nicht. Der Linktext zeigt auf den unverändert benannten Anker.

## Befunde
1. [niedrig] modules/finanzen/internal/printout/reservemovescsv.go:45-52 – Bei einem Gegeneintrag mit `DecidedOn`/`DecidedBody` bleiben die Felder leer. Das ist von der Spec so verlangt, und die Daten tragen dort ohnehin nichts. Kein Handlungsbedarf.
2. [niedrig] docs/hilfe/{de,en}/finanzen-ruecklagen.md:55 – Der Fließtext hat den alten Wortlaut „nach dem Prüfvermerk eingetragen“ und der Chip nun „nach Prüfung eingetragen“. Optional angleichen, kein Muss.
3. [niedrig] web/finanzen/src/lib/reserves.ts:129 – `reserveMovesCSVName` dupliziert die Go-Regel. Die Server-ID ist immer eine UUID, daher könnte der Dateiname aus dem Header kommen. Die Spec verlangt aber den Kürzel-Dateinamen im Test, und beide Tests decken dieselben Fälle ab. Nur zur Kenntnis.

## Konflikte mit parallelen Jobs
F8-iii (.56) und F4d-vi (.57) fassen voraussichtlich `module.json`, den README-Kopf (eine sehr lange Zeile, daher Zeilenkonflikt sicher) und das Änderungsverzeichnis in `docs/finanzen-verfahren.md` an. Dazu kommt `server.go` (eine Routenzeile) und möglicherweise `locales/de.json`/`en.json` (nahe `reserve`/`reserves`). Beim Mergen von Hand lösen. Die Version muss in der Reihenfolge der Merges neu geprüft werden: .58 setzt .56 und .57 davor voraus.

Urteil: OK
