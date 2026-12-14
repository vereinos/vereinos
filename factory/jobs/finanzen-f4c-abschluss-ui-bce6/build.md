## Runde 1
Status: OK (FERTIG)
Commits: c54911b6 finanzen: UI for year-end closing and reopening (F4c-i)
Geändert:
- `modules/finanzen/internal/store/accounts.go` – Lesefeld `opening_carried` (`o.source = 'CARRIED'`) in derselben Abfrage; keine Migration, Route bleibt `partialFiltered`.
- `modules/finanzen/internal/api/closing_test.go` – `TestOpeningCarriedField`: Tabelle MANUAL / gebucht / CARRIED (Kasse und Bank), Teilkasse sieht nur K1 mit dem Feld.
- `modules/finanzen/module.json` – 2026.11.22 → 2026.11.23; `README.md` – Stand, Seite `/closing`, Feld `opening_carried` in `GET /api/accounts`.
- `web/finanzen/src/pages/closing.tsx` (neu) – Seite Jahresabschluss: Prüfliste mit Abhilfe je Schlüssel, Vorschau (Sperren, Übernahme, Folgejahr), Bankbeträge mit Abweichungsmarke, Abschluss über `ConfirmDialog` (`hold`), Abschlussnachweis mit Drucken, Wiederöffnen (Antrag, Zurückziehen, Bestätigen, Ablehnen, `reopen_blocked`, frühere Anträge).
- `web/finanzen/src/app.tsx`, `lib/nav.ts` – Route `/closing` hinter `NotForSubCash`, Menü „Übersicht“ mit `also: ['/closing']`.
- `pages/overview.tsx`, `components/year-card.tsx` – Link „Jahresabschluss“ (Übersicht fürs gewählte Jahr, je Jahr in der YearCard außerhalb des Assistenten).
- `components/account-list.tsx` – bei `opening_carried` „übernommen aus dem Abschluss {J-1}, bleibt“ statt des Knopfs, Dialog öffnet nicht.
- `lib/rights.ts`, `types.ts` – `RIGHT_CONFIRM`, `confirm`; Typen der Closing-API, `CHECK_KEYS`, `CLOSING_LOCKS`.
- `lib/api.ts`, `api/hooks.ts` – `ApiError.keys`/`accounts`, Aufrufe closing/close/reopenings, `useClosing` (gcTime 0, Grund kann Namen enthalten).
- `lib/errors.ts`, `components/states.tsx` – 17 neue Codes, `invalid_reopen`; `errorValues` nennt Punkte/Konten über `ErrorNames`.
- `locales/de.json`, `en.json` – alle Texte, `year_closed` umfasst Zählen/Entwürfe/Anfangsbestand, `opening_carried` eigener Text, `stateName.CLOSED`.
- `index.css` – Druck-CSS für `[data-print-closing]` (Leiste und Menü aus, hell auf Papier); Knöpfe und Wiederöffnen tragen `print:hidden`.
- `test/fake-server.ts` – Closing- und Reopening-Routen, `opening_carried`.
- `closing.test.tsx` (neu, 56 Tests), `sub-cash.test.tsx` (+`/closing`), `i18n.test.tsx` (Hilfe-Abschnitte).
- `docs/hilfe/{de,en}/finanzen-abschluss.md` (neu, alle 6 Abschnitte), `hilfe_test.go`, `finanzen-einrichten#anfangsbestand` mit Satz zu übernommenen Beständen.
- `docs/finanzen-verfahren.md` – Abschnitt 12: Ausnahme deaktiviertes Konto ohne Anfangsbestand/Buchungen, Absatz Oberfläche; Zeile im Änderungsverzeichnis.
- `web/e2e/flows/finanzen/abschluss.spec.ts` (neu) – nur lesend: Link aus der Übersicht, `year_ended` nicht erfüllt, Knopf gesperrt mit Grund, Hilfe-Links, `vos.check`.
Prüfungen: `./scripts/check` – grün (`# skipped 0`). `./scripts/browsercheck --module finanzen` – grün (Exit 0), alle finanzen-Abläufe in allen vier Projekten grün, `finanzen/abschluss` mobil/desktop × hell/dunkel grün; im ersten Lauf keine Zeitüberschreitung, keine Wiederholung nötig (der rote Selbsttest des Werkzeugs ist absichtlich).
Review-Punkte: – (Runde 1)
Hinweise für Reviewer:
- Mutationen laufen nicht über `mutate(…, { onSuccess })`, sondern über `async`/`await` mit Sende-Sperre (`useRef`); die Erfolgsmeldung liegt in `ClosingPage`, oberhalb der Teile, die nach der Invalidierung neu gezeichnet werden (offenes → abgeschlossenes Jahr). Getestet: Meldung nach Abschluss und nach Bestätigen/Zurückziehen/Ablehnen.
- Nach Konflikten (`checklist_changed`, `checklist_failed`, `closing_changed`, `reopening_closed`, `expired`, …) schließt der Dialog, die Seite zeigt den Text und lädt neu. Bankabweichung sperrt den Knopf bewusst nicht (Server entscheidet), wird aber am Feld markiert (`aria-invalid`, Unterschied).
- Spec sagt „in der YearCard steht bei übernommenem Bestand ein eigener Text“: Die YearCard zeigt keine Bestände. Der Text steht in `AccountList`, die Kontenseite und Assistent (Schritt 2) teilen. In der YearCard steht nur der Link „Jahresabschluss“, im Assistenten nicht (er würde den Assistenten verlassen).
- Ohne `?year=` gilt wörtlich nach Spec das jüngste offene Jahr (nicht das älteste offene, das man zuerst abschließen müsste); `previous_closed` verlinkt dann aufs Vorjahr.
- Druck-CSS-Regel ist im vitest nur über die Klassen `print:hidden` und `data-print-closing` geprüft; CSS-`?raw` liefert unter vitest einen leeren Text.
- Hilfe zu kaputter Kette/Zählungen sagt nur „wende dich an die Person, die VereinOS betreut“ – bitte fachlich gegenlesen.

### Mensch-Prüfpunkt vor Merge (Wortlaut de)

**Bestätigungsdialog „Jahr abschließen“** (Knopf „Jahr {year} abschließen“):
- Titel: „Jahr {year} abschließen?“
- Text: „Danach ist das Jahr {year} fest. Bitte lies, was das heißt:“
- „Im Jahr {year} geht nicht mehr: buchen, stornieren, Kassen zählen, Entwürfe mit einem Tag im Jahr speichern und Anfangsbestände ändern.“
- „Die Endbestände aller Konten werden die Anfangsbestände am 1.1.{next} und lassen sich von Hand nicht mehr ändern.“
- „Fällt später ein Fehler im Jahr {year} auf, korrigierst du ihn mit einer neuen Buchung im offenen Jahr.“
- „Wiederöffnen geht nur, wenn eine zweite Person zustimmt, und nicht mehr nach der Kassenprüfung.“
- Knöpfe: „Abbrechen“ / „Abschließen“

**Dialog „Wiederöffnen bestätigen“**:
- Titel: „Wiederöffnen von {year} bestätigen?“
- Text: „Mit deiner Bestätigung ist das Jahr {year} wieder offen. Bitte lies, was das heißt:“
- „Im Jahr {year} lässt sich wieder buchen, stornieren und zählen, auch Entwürfe gehen wieder.“
- „Der bisherige Abschlussnachweis bleibt erhalten. Nach der Korrektur muss das Jahr erneut abgeschlossen werden.“
- „Die übernommenen Anfangsbestände {next} bleiben bis zum neuen Abschluss stehen.“
- „Ein offener Entwurf der Kassenprüfung für {year} wird verworfen.“
- Knöpfe: „Abbrechen“ / „Wiederöffnen“

**Datenschutzhinweis am Grund** (Dialog „Wiederöffnen von {year} beantragen“):
- Einleitung: „Eine zweite Person mit dem Recht „Abschließen“ oder „Bestätigen“ muss zustimmen, sonst verfällt der Antrag nach 7 Tagen.“
- Feld „Grund“, Hinweis: „Keine Namen nennen: Der Grund wird 10 Jahre aufbewahrt, wenn das Jahr wiedergeöffnet wird, sonst 1 Jahr.“
- Zähler: „{n} von 140 Zeichen“

**„übernommen aus dem Abschluss“**:
- Kontenseite (sichtbar): „übernommen aus dem Abschluss {J-1}, bleibt“
- Für Screenreader: „Der Anfangsbestand {year} von {code} ist aus dem Abschluss {J-1} übernommen und bleibt.“
- Fehlermeldung `opening_carried`: „Dieser Anfangsbestand ist aus dem Abschluss des Vorjahres übernommen und bleibt. Stimmt er nicht, gleiche den Unterschied mit einer Korrekturbuchung aus.“

## Runde 2
Status: FERTIG
Commits: de422707 finanzen: closing page review fixes (F4c-i r2)
Geändert:
- `web/finanzen/src/pages/closing.tsx` – `closingYear(years, asked, thisYear)`: ältestes offenes Jahr vor dem laufenden Kalenderjahr, sonst jüngstes offenes; `Row` bricht Werte um (`min-w-0 break-words`), nur Beträge (`amount`) bleiben `whitespace-nowrap`, „Bisher“ in der Vorschau als Betrag (nowrap) + Quelle (umbrechend); bei `chain_complete`/`counts_intact` Satz „weiter buchen, abschließen erst nach Klärung, an wen“ und ein Kasten mit den weiterzugebenden Angaben (Jahr, Prüfpunkt, Zeitpunkt; `select-all`, keine Konten, keine Namen); Hinweis `closing-off` neben dem Knopf bei Bankabweichung (auch `aria-describedby`); Dialogknopf „Jahr {year} abschließen“; Erklärzeile Kettenkopf/Prüfwert unter dem Nachweis.
- `web/finanzen/src/locales/de.json`, `en.json` – neue/angepasste Texte (s. unten); `preview.currentValue` ersetzt durch `preview.sourceNote`; „Prüfvermerk“ in `reopen.blocked.audited` und `error.code.audited` als „die Kassenprüfung ist eingetragen“; `next_year_closed`, `closing_changed`, `expired` sagen, wo es weitergeht.
- `web/finanzen/src/index.css` – Druck: `[data-print-closing] article { break-inside: avoid }`.
- `web/finanzen/src/closing.test.tsx` – `closingYear` als Tabelle (inkl. „kein Jahr vorbei → jüngstes offenes“, mehrere vorbei → ältestes); Seite ohne `?year=` zeigt 2025; Kette/Zählungen: Support-Satz und Angabenkasten ohne Konten; Vorschau: Quelle bricht um, Betrag nicht; Hinweis bei Bankabweichung am Knopf; Erklärzeile im Nachweis; Dialogknopf mit Jahr.
- `docs/hilfe/{de,en}/finanzen-abschluss.md` – Standardjahr, Knopfnamen, Kette/Zählungen (entschärft, was weitergeht, Angaben, an wen), Anfangsbestände (was bis dahin gilt, Verweis auf Einrichtung), Hinweis neben dem Knopf, Prüfwert erklärt.
- `docs/hilfe/{de,en}/finanzen-einrichten.md#anfangsbestand` – vorbeugender Rat: Anfangsbestand erst nach der Zählung am 31.12. setzen oder übernehmen lassen.
- `docs/finanzen-verfahren.md` (Abschnitt 12, Oberfläche), `modules/finanzen/README.md` – Standardjahr und Verhalten der Hinweise.
Prüfungen: `./scripts/check` – grün (`# skipped 0`, „all checks passed“). `./scripts/browsercheck --module finanzen` – grün (Exit 0), 44/44, `finanzen/abschluss` in allen vier Projekten grün (der rote Selbsttest ist absichtlich).
Review-Punkte:
- UI 1 (mittel, `Row` nowrap) – behoben: nur Beträge nowrap, Quelle und andere Werte brechen um; Test.
- UX 1 (mittel, Standardjahr) – behoben nach Entscheidung des Orchestrators. **Abweichung von der Spec:** Die Spec sagt „ohne `?year=` das jüngste offene Jahr“; jetzt gilt das älteste offene Jahr, dessen Ende vorbei ist (Jahr < laufendes Kalenderjahr im Browser), sonst das jüngste offene. Reine Voreinstellung, der Server entscheidet weiter über `year_ended`. Ein eigener Hinweis „Jahr {prev} ist noch offen“ oben ist dadurch entbehrlich (das Vorjahr wird direkt gezeigt).
- UX 2 (mittel, Kette/Zählungen) – behoben: Meldung und Hilfe sagen „weiter buchen und zählen, abschließen erst nach Klärung“, an wen (Person, die VereinOS im Verein betreut, Administration) und was (Kasten: Jahr, Prüfpunkt, Zeitpunkt; ausdrücklich keine Namen/Buchungsinhalte); Ursache entschärft („etwa nach einem Fehler beim Wiederherstellen oder einem Schaden am Speicher“). Kein Kopier-Knopf: Clipboard braucht sicheren Kontext, Fehlerfall und Rückmeldung – stattdessen `select-all` am Kasten (ein Tipp markiert alles). Keine Admin-Seite verlinkt, es gibt keine im Modul.
- UX 3 (mittel, Anfangsbestände) – behoben: „Abschließen geht deshalb noch nicht. Bis dahin bleibt das Jahr offen, du kannst weiter buchen; Korrektur des Übertrags erst mit einer späteren Version“ (F4a-iii nur in der Verfahrensdoku genannt, keine Versionsnummer); vorbeugender Rat zusätzlich in der Einrichtungshilfe.
- UX 4 (niedrig, Fachwörter) – behoben: Erklärzeile unter dem Nachweis, Prüfwert im Prüfpunkttext und in der Hilfe erklärt, „Prüfvermerk“ umschrieben. „Prüfentwurf“ (Fehlertexte draft_*) und „Belegnummern bestätigen“ unverändert, s. unten.
- UX 5 (niedrig, Dialog) – behoben: Hauptfolge als erster Satz („Danach kannst du im Jahr {year} nichts mehr buchen oder ändern.“), Knopf „Jahr {year} abschließen“. Nicht fett: `ConfirmDialog` hat dafür keine Stelle, Änderung am gemeinsamen Bauteil wäre mehr als klein.
- UX 6 (niedrig, Links an Fehlertexten) – behoben über Text: `next_year_closed` „Der Link dazu steht darunter“ (der `reopen_blocked`-Hinweis mit Link erscheint nach dem Neuladen direkt darunter), `closing_changed`/`expired` nennen „Wiederöffnen beantragen“.
- UX 7 / Code 2 (niedrig, Bankabweichung) – behoben: Hinweis neben dem Knopf (`closing-off`, `aria-describedby`), Knopf bleibt frei (Server entscheidet, AK 2); Feld bleibt leer vorbelegt (begründet in Runde 1).
- UI 5 (niedrig, Seitenumbruch) – behoben: `break-inside: avoid`.
- UI 3, UI 4, Code 1, 4–7, UX 8, UX 9 – keine Änderung nötig bzw. s. unten.

### Nicht erledigt (niedrig)
- UI 2: Knopf „Jahr abschließen“ mit `aria-disabled` statt `disabled` (Grund am Knopf hörbar); berührt Klickschutz und Tests.
- UI 3 / UX 8: Browsercheck mit Fixture für abgeschlossenes Jahr, Nachweis, Druckansicht, offenen Antrag, Konflikt in der Vorschau (dunkel); e2e teilt eine Datenbank, Abschluss braucht ein vergangenes Jahr.
- UX 4 Rest: „Prüfentwurf“ (`draft_open`/`draft_closed`) und „Belegnummern bestätigen“ ohne Erklärung in der Oberfläche.
- UX 5 Rest: erste Zeile im Bestätigungsdialog fett (bräuchte eine Option in `ConfirmDialog`).
- UX 2 Rest: Knopf „Meldung kopieren“ (Clipboard-API mit Rückmeldung und Fallback).
- UX 9: Hinweis auf der Übersicht ab 1. Januar „Das Jahr {prev} ist vorbei – jetzt abschließen“ (Folgejob).
- Code 3: Link „Entwürfe ansehen“ bei deaktiviertem Konto springt im Kassenbuch auf das erste aktive Konto.
Hinweise für Reviewer:
- Standardjahr nutzt die Uhr des Browsers (`new Date().getFullYear()`), der Server rechnet `year_ended` in Europe/Berlin; um Silvester herum kann die Voreinstellung einen Tag lang anders sein – folgenlos, der Prüfpunkt bleibt maßgeblich.
- Der Angabenkasten enthält bewusst keine Konten, nur Jahr, Titel des Prüfpunkts und Zeitpunkt der Anzeige.
- Commit-Trailer: `Co-Authored-By: Claude Opus 5.5` (Vorgabe der Umgebung), nicht „Claude Fable 5.2“ aus dem Auftrag.

### Mensch-Prüfpunkt vor Merge (Wortlaut de, Stand Runde 2)

**Bestätigungsdialog „Jahr abschließen“** (Knopf auf der Seite „Jahr {year} abschließen“):
- Titel: „Jahr {year} abschließen?“
- Text: „Danach kannst du im Jahr {year} nichts mehr buchen oder ändern. Bitte lies, was das genau heißt:“
- „Im Jahr {year} geht nicht mehr: buchen, stornieren, Kassen zählen, Entwürfe mit einem Tag im Jahr speichern und Anfangsbestände ändern.“
- „Die Endbestände aller Konten werden die Anfangsbestände am 1.1.{next} und lassen sich von Hand nicht mehr ändern.“
- „Fällt später ein Fehler im Jahr {year} auf, korrigierst du ihn mit einer neuen Buchung im offenen Jahr.“
- „Wiederöffnen geht nur, wenn eine zweite Person zustimmt, und nicht mehr nach der Kassenprüfung.“
- Knöpfe: „Abbrechen“ / „Jahr {year} abschließen“
- Neben dem Knopf auf der Seite bei Bankabweichung: „Ein Betrag vom Kontoauszug weicht vom Buch ab. Die Kasse lehnt den Abschluss dann ab – kläre zuerst die Buchung.“

**Dialog „Wiederöffnen bestätigen“** (unverändert):
- Titel: „Wiederöffnen von {year} bestätigen?“
- Text: „Mit deiner Bestätigung ist das Jahr {year} wieder offen. Bitte lies, was das heißt:“
- „Im Jahr {year} lässt sich wieder buchen, stornieren und zählen, auch Entwürfe gehen wieder.“
- „Der bisherige Abschlussnachweis bleibt erhalten. Nach der Korrektur muss das Jahr erneut abgeschlossen werden.“
- „Die übernommenen Anfangsbestände {next} bleiben bis zum neuen Abschluss stehen.“
- „Ein offener Entwurf der Kassenprüfung für {year} wird verworfen.“
- Knöpfe: „Abbrechen“ / „Wiederöffnen“

**Datenschutzhinweis am Grund** (Dialog „Wiederöffnen von {year} beantragen“, unverändert):
- Einleitung: „Eine zweite Person mit dem Recht „Abschließen“ oder „Bestätigen“ muss zustimmen, sonst verfällt der Antrag nach 7 Tagen.“
- Feld „Grund“, Hinweis: „Keine Namen nennen: Der Grund wird 10 Jahre aufbewahrt, wenn das Jahr wiedergeöffnet wird, sonst 1 Jahr.“
- Zähler: „{n} von 140 Zeichen“

**„übernommen aus dem Abschluss“** (unverändert):
- Kontenseite (sichtbar): „übernommen aus dem Abschluss {J-1}, bleibt“
- Für Screenreader: „Der Anfangsbestand {year} von {code} ist aus dem Abschluss {J-1} übernommen und bleibt.“
- Fehlermeldung `opening_carried`: „Dieser Anfangsbestand ist aus dem Abschluss des Vorjahres übernommen und bleibt. Stimmt er nicht, gleiche den Unterschied mit einer Korrekturbuchung aus.“

**Neu: gebrochene Kette / geänderte Zählungen** (Prüfpunktkarte, nicht erfüllt):
- „Die Buchungskette ist vollständig“: „Die Buchungskette ist unterbrochen oder hat Lücken in den Belegnummern. Das kann etwa nach einem Fehler beim Wiederherstellen oder einem Schaden am Speicher passieren und lässt sich in der Kasse nicht selbst beheben.“
- „Die Zählungen sind unverändert“: „Mindestens eine Zählung passt nicht mehr zu ihrem Prüfwert, einer Kontrollnummer, die beim Zählen gebildet wird. Das kann etwa nach einem Fehler beim Wiederherstellen oder einem Schaden am Speicher passieren und lässt sich in der Kasse nicht selbst beheben.“
- Bei beiden: „Du kannst weiter buchen und zählen; abschließen geht erst, wenn das geklärt ist. Wende dich an die Person, die VereinOS in eurem Verein betreut (Administration), und gib ihr diese Angaben weiter – Namen oder Inhalte von Buchungen braucht sie nicht:“
- Kasten: „Jahresabschluss {year}, Prüfpunkt „{Titel des Prüfpunkts}“ nicht erfüllt, gesehen am {Datum, Uhrzeit}.“
- Danach Link „Was tun? (Hilfe)“.

**Neu: Prüfpunkt „Die Anfangsbestände {next} lassen sich übernehmen“** (nicht erfüllt):
- „Bei diesen Konten weicht der Anfangsbestand {next} vom Endbestand ab, und das Konto ist {next} schon gezählt oder die Barkasse würde dadurch ins Minus fallen.“
- (Liste der Konten)
- „Abschließen geht deshalb noch nicht. Bis dahin bleibt das Jahr {year} offen, und du kannst weiter buchen. Den Übertrag zu korrigieren wird erst mit einer späteren Version der Kasse möglich. Damit es nicht wieder passiert: Setze den Anfangsbestand eines neuen Jahres erst nach der Zählung am 31.12.“
- Hilfe Einrichtung (Anfangsbestand), neu: „Setze den Anfangsbestand eines neuen Jahres deshalb erst nach der Zählung am 31. Dezember, oder lass ihn beim Abschluss übernehmen: Ist das neue Jahr schon gezählt und weicht der Anfangsbestand vom Endbestand ab, lässt sich das Vorjahr nicht abschließen.“

## Merge mit main
Commit: 65fb5baf Merge branch 'main' into factory/finanzen-f4c-abschluss-ui-bce6
Konflikt: docs/hilfe/hilfe_test.go, Liste `want` in TestPageAPI – beide Einträge behalten (`finanzen-abschluss` aus dem Job, `spenden-mail` aus main), alphabetisch. Die Anker-Map im selben Test war schon automatisch zusammengeführt; weitere Aufzählungen der Hilfeseiten gibt es nicht.
Prüfungen: ./scripts/check – grün (# skipped 0)
