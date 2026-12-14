## Runde 1
Status: FERTIG
Commits: 39e01868 finanzen: refuse reversals on a closed cash box (F3a-v)

Geändert:
- `modules/finanzen/internal/store/entries.go` – `ErrCashBoxClosed`; Prüfung in `checkReverse` nach „Storno eines Stornos“, „Übertragskorrektur“, „schon storniert“ und vor Jahr/Tag, für jede Hälfte (`kind = 'CASH' AND active = 0`); Doku-Kommentare von `ReverseEntry`/`checkReverse` angepasst.
- `modules/finanzen/internal/store/migrations/0030_entries_no_reverse_closed_cash.sql` – Trigger `entries_no_reverse_closed_cash` (BEFORE INSERT, nur `reverses_id IS NOT NULL` auf inaktiver Barkasse).
- `modules/finanzen/internal/api/server.go` – `409 cash_box_closed` neben `carry_correction`.
- `modules/finanzen/internal/store/closedcash_test.go` (neu), `cashboxclosing_test.go` (Storno der Rückbuchung jetzt nach Wiederaktivieren), `approvals_test.go` (`undoApprovals` entfernt auch den neuen Trigger, damit die alten Migrationstests zurückrollen können).
- `modules/finanzen/internal/api/closedcash_test.go` (neu) – API ohne/mit Vier-Augen.
- `web/finanzen/src/components/entry-list.tsx`, `pages/ledger.tsx` – Hinweis statt „Stornieren“ (Name, Grund, nächster Schritt, Vier-Augen-Variante, Link „Zu den Konten“ mit `finanzen.einrichten`, HelpLink mit Text).
- `web/finanzen/src/pages/closing.tsx` – `cash_counted`: geschlossene Kasse mit Satz und Link zu den Konten statt „{Kasse} zählen“.
- `web/finanzen/src/lib/errors.ts`, `locales/de.json`, `locales/en.json` – Code `cash_box_closed` (+ Kontext `approval`), Texte de/en deckungsgleich.
- `web/finanzen/src/closed-cash-box.test.tsx` (neu) – vitest.
- `web/e2e/flows/finanzen/festkasse.spec.ts` – Hinweis im Kassenbuch von K1 und 409 über `pageFetch`.
- `docs/hilfe/{de,en}/finanzen-festkasse.md` (Abschnitt `#storno`, 56 Zeilen), `docs/hilfe/hilfe_test.go` (Anker), `docs/finanzen-verfahren.md` (Abschnitte 3, 5, 11/R3-j, 16, Änderungsverzeichnis), `modules/finanzen/README.md`, `module.json` → 2026.11.74.

### Je AK: Code-Stelle und Test
1. Store: `checkReverse` (`entries.go`). Test `TestReverseClosedCashBox` (tabellengetrieben: TRANSFER_OUT-Hälfte der Rückbuchung, TRANSFER_IN-Hälfte auf dem Zielkonto, Ausgabe und Einnahme vor dem Schließen, von Hand deaktivierte Kasse; Zustand – Konten, Buchungen, Prüfprotokoll – unverändert; nach Wieder-Aktivieren geht dasselbe Storno durch). Zusatz: inaktives Girokonto storniert weiter.
2. Vier-Augen: derselbe `checkReverse` in `RequestReverse` und `reverse` (Bestätigen). Test `TestReverseClosedCashBoxFourEyes`: Antrag auf beide Hälften → `ErrCashBoxClosed`, keine Freigabe; offene Freigabe + danach geschlossene Kasse → Bestätigen `ErrCashBoxClosed`, Freigabe bleibt `PENDING`, nichts gebucht; nach Wieder-Aktivieren bestätigt.
3. Trigger: `0030_entries_no_reverse_closed_cash.sql`. Test `TestTriggerNoReverseClosedCash` (Schreiben über `insertEntry` ohne Go-Prüfung: Storno auf geschlossener Kasse scheitert, beide Hälften-Fälle; gewöhnliche Buchung auf aktiver Kasse und Storno auf inaktivem Girokonto gehen). `TestSchema` findet den Trigger über die Gesamtschema-Prüfung (Migrationsstand = latestVersion).
4. Migration: `TestMigrateToNoReverseClosedCash` – alle Migrationen vor `*_entries_no_reverse_closed_cash.sql` per Namensmuster (29 Stück, zuletzt 0029), Altdaten: Storno der Rückbuchung und einer Ausgabe nach dem Schließen (Kasse inaktiv, Bestand 5,00 €); nach 0030 Zeilen und Hashes unverändert, Kette vollständig, Trigger da, nächstes Storno dort von Go und Trigger abgelehnt. Übertragskorrektur auf inaktiver Kasse: `TestCarryCorrectionClosedCashBox`.
5. `TestReverseClosedCashBoxYearEnd`: „refused“ (heute 2026, 2025 offen, Kasse am 2.12.2025 gezählt/geschlossen, Storno → `ErrCashBoxClosed`, Abschluss geht, `cash_counted` OK, Vortrag 0); „closed with a balance“ (Altdaten wie AK 4 → `cash_counted` nennt genau die inaktive Kasse, Abschluss `checklist_failed`; Weg: wieder aktivieren, am 31.12. zählen, schließen → Abschluss geht, Vortrag 0).
6. API: `server.go`. Test `TestReverseClosedCashBoxAPI` (beide Hälften, ohne und mit Vier-Augen `409 {"error":"cash_box_closed"}`, keine Buchung, keine Freigabe).
7. Oberfläche: `entry-list.tsx`/`ledger.tsx`, `closing.tsx`, `errors.ts`. vitest `closed-cash-box.test.tsx` (18 Tests): Hinweis mit Kassenname, Link `/accounts`, HelpLink `finanzen-festkasse#storno`, kein Knopf – Karten und Tabelle, de und en; Vier-Augen-Text; ohne Einrichten kein Link; aktive Kasse behält „Stornieren“; Fehlertexte `reverse`/`approval` de+en; Dialog im Kassenbuch zeigt den Text; geführtes Storno im Eingangskorb zeigt denselben Text, Schritt 1 bleibt offen, Vorschlag `NEW`; Bestätigen unter Freigaben zeigt den Freigabe-Text, Freigabe bleibt `PENDING`; Prüfliste (de+en) mit Satz, Link, Zähl-Link nur für die offene Kasse, Abschlussknopf gesperrt; ohne Einrichten „wer das darf“; Jargon (kein „inaktiv/Sperre/Trigger“, en kein „inactive/lock/trigger“); Hilfe ≤ 60 Zeilen mit `{#storno}`. Browsercheck grün (s. u.).
8. E2E: `festkasse.spec.ts` – nach dem Schließen Kassenbuch K1 („Weitere laden“ bis die Rückbuchung da ist): Hinweis, kein „Stornieren“, beide Links; Foto; dann `pageFetch` POST reverse → 409 `cash_box_closed`, vorher `vos.expectAnswer`. Kein `route.fetch`, keine Zeitlimits angehoben, kein Vier-Augen nötig (also keine Sperre).

Prüfungen:
- `./scripts/check` – grün („✓ all checks passed“, `# skipped 0`) vor dem Commit und erneut auf dem Commit (siehe Bericht). Bei einem Einzellauf von `go test ./modules/finanzen/...` scheiterte einmal `TestFetchCutoffChanged` mit „log holds "4711"“ (Paket `internal/inbox`, nicht berührt; dieselbe Art Wackler wie der bekannte `TestFetchStorageNotified`); im vollen Check danach grün.
- `./scripts/browsercheck --module finanzen` – Exit 0, Ordner `.cache/browsercheck/20261202T100116Z`, 104/104 grün, 231 Tests, Vorjahr grün (die bekannte Lastschwäche trat nicht auf).
- Fotos (relativ zu WT): `.cache/browsercheck/20261202T100116Z/screenshots/finanzen/festkasse/mobile-hell/festkasse-offnen-zahlen-schliessen/05-ruckbuchung-nach-dem-schliessen-hinweis-statt-st.png`, dasselbe unter `mobile-dunkel/`, `desktop-hell/`, `desktop-dunkel/`.

### Entscheidungen
- Prüfliste: Der Punkt `cash_counted` bleibt rot und **blockiert den Abschluss weiter wie bisher** (Spec: nichts wird still korrigiert; der Store ist unverändert). Nur die Oberfläche ersetzt bei einer geschlossenen Kasse den Link „{Kasse} zählen“ (Sackgasse) durch den Satz „… ist geschlossen, hat aber laut Buch noch Bestand: wieder aktivieren, am 31.12.{Jahr} zählen, schließen.“ mit Link „Zu den Konten“. Test AK 5 belegt, dass genau dieser Weg den Abschluss freigibt.
- Link „Zu den Konten“ (Kassenbuch und Prüfliste) nur mit `finanzen.einrichten` – die Seite `/accounts` ist sonst gesperrt (SetupOnly). Ohne das Recht sagt der Text, wer es darf. Abweichung von der wörtlichen Spec („Link zu den Konten“), um keinen Link ins „Kein Zugriff“ zu zeigen.
- Unter Vier-Augen nennt der Hinweis im Kassenbuch, dass eine zweite Person das Wiederaktivieren bestätigt (eigener Text `reverseClosedNextFourEyes`).
- Fehlercode `cash_box_closed`, nächster Schritt „wieder aktivieren“ (vom Orchestrator gebilligt).
- Prüfliste-Foto „geschlossen, hat aber Bestand“: mit den E2E-Testdaten nicht ohne Eingriff in gemeinsame Daten möglich (bräuchte eine Kasse mit Bestand, die unter Konten deaktiviert wird; sie stünde dann in der Prüfliste aller Projekte und Abläufe des Durchgangs). Belegt per vitest (`the checklist of the closing`, de+en) und Store-Test AK 5.
- Foto des Fehlertexts: In der Oberfläche gibt es keinen Weg mehr zum 409, weil der Knopf durch den Hinweis ersetzt ist; der E2E-Ablauf prüft die 409 über `pageFetch`, die Fehlertexte im Dialog (Kassenbuch, Eingangskorb) und unter Freigaben belegt vitest.
- E2E ohne `finally`: Der Ablauf ändert nach dem Schließen nichts (die 409 bucht nichts), die Kasse bleibt im Zustand, in dem der bestehende Ablauf sie hinterlässt (geschlossen).
- Altdaten im Migrationstest: Das „alte Storno nach dem Schließen“ entsteht, indem die Kasse nur für den Moment des Stornos per SQL aktiv gesetzt wird (kein `ACCOUNT_CHANGED`), weil der neue Go-Code das Storno sonst schon vor dem Trigger ablehnt – die Zeilen sind dieselben wie unter 2026.11.71.

Review-Punkte: – (Runde 1)

Hinweise für Reviewer:
- Die Prüfung in `checkReverse` liest je Hälfte das Konto; die Reihenfolge der Fehler ist Teil der Spec (z. B. bleibt `already_reversed` vor `cash_box_closed`).
- `undoApprovals` (approvals_test.go) entfernt jetzt zuerst den Trigger von 0030, damit die Migrationstests, die auf ≤ 0012/0016 zurückrollen, 0030 erneut anwenden können.
- Der Kassenbuch-Hinweis nimmt die geschlossenen Kassen aus `GET /api/accounts` (alle Konten); für Teilkassen ohne sichtbares Gegenkonto bleibt vorrangig der bisherige Hinweis „nur der Kassenwart“.

## Runde 2
Status: FERTIG
Commits: 6d279e88 Merge main into factory/finanzen-f3a-v-storno-kassenschliessung-2c9a · 5b4e3f36 finanzen: one-line closed-box note with "Why? What next?"

### Merge mit main
- Konflikte nur in `docs/finanzen-verfahren.md`, `modules/finanzen/README.md`, `modules/finanzen/module.json`; beide Seiten behalten. Version dieses Jobs **2026.11.73** (Änderungsverzeichnis .71, .72, .73; README „Stand“ nennt F3a-v vor „Entscheiden braucht Leserecht“; kein „.74“ mehr im Baum). Abschnitt 16 „Bestätigen“: Satz von main mit `finanzen.lesen`/`read_required` plus „Kasse inzwischen geschlossen“ aus diesem Job. Migration bleibt `0030_entries_no_reverse_closed_cash.sql` (main hat keine neue).
- Tests mit einer zweiten bestätigenden Person: Der API-Test dieses Jobs (`TestReverseClosedCashBoxAPI`) bestätigt nichts (Antrag scheitert schon); die Store-Tests prüfen keine Rechte; der vitest „confirming an approval …“ läuft schon mit `RIGHT_READ` + `RIGHT_CONFIRM`. Kein Test musste geändert werden; alles grün nach dem Merge.

Geändert (Runde 2):
- `web/finanzen/src/components/entry-list.tsx` – neue `ClosedBoxNote`: eine Zeile plus Knopf „Warum? Wie weiter?“ (`aria-expanded`, `aria-controls`, Button `min-h-12`), aufgeklappt Grund, nächster Schritt, „Zu den Konten“ nur mit Einrichten-Recht, sonst „Frag den Vorstand oder die Kasse.“, Hilfe mit Text. Gilt in Karten und Tabelle und an beiden Hälften einer Umbuchung.
- `web/finanzen/src/locales/{de,en}.json` – `reverseClosed` gekürzt, neu `reverseClosedWhy(+Label)`, `reverseClosedReason`, `reverseClosedAsk`, `error.code.cash_box_closed_inbox`; `reverseClosedNextFourEyes` nennt beide Freigaben und das Leserecht.
- `web/finanzen/src/lib/errors.ts`, `components/reverse-dialog.tsx`, `components/inbox-steps.tsx` – Kontext `inbox` nur für `cash_box_closed` im geführten Storno des Eingangskorbs (andere Codes behalten den Kontext `reverse`).
- `web/finanzen/src/pages/closing.tsx` – Prüfliste ohne Einrichten-Recht: `closedWho` + „Frag den Vorstand oder die Kasse.“
- `docs/hilfe/{de,en}/finanzen-festkasse.md` – Schritt 1: „(dort als „deaktiviert“ gekennzeichnet)“, zweite Person braucht auch das Leserecht (Link `finanzen-vier-augen#wer-entscheidet`); Schritt 2: unter Vier-Augen auch das Storno, also zwei Freigaben. Weiter 56 Zeilen, keine Absätze zusammengezogen.
- `web/finanzen/src/closed-cash-box.test.tsx` – vitest für zugeklappt/aufgeklappt/wieder zu (Karten + Tabelle, de + en), Vier-Augen-Text de + en (beide Freigaben, Leserecht = Wortlaut aus `settings.fourEyes.whoRead`), ohne Einrichten mit „Frag …“ (de + en), `setUpOther` endet mit demselben Satz, Eingangskorb-Fehler `cash_box_closed_inbox`, Prüfliste mit „Frag …“, Hilfe (deaktiviert, beide Freigaben, Leserecht, Link); Jargon-Test um die neuen Texte erweitert.
- `web/e2e/flows/finanzen/festkasse.spec.ts` – Hinweis zugeklappt (Foto), Knopf klicken, aufgeklappt mit Links (Foto).

Prüfungen:
- `./scripts/check` auf 5b4e3f36 – grün („✓ all checks passed“, `# skipped 0`), kein Wackler.
- `./scripts/browsercheck --module finanzen` – 1. Lauf `.cache/browsercheck/20261202T103534Z` Exit 1 (96/104): `finanzen/eingangskorb` Timeout bei `waitForResponse` (Last), danach stand der Stichtag von Ehrenamt auf 31.12.2026, daher fand `eingangskorb-verknuepfen` keinen Vorschlag – Folgefehler, kein Code dieses Jobs. Wiederholt: `.cache/browsercheck/20261202T104944Z` Exit 0, 104/104 grün, 235 Tests, Vorjahr grün (Lastschwäche der Abstimmung trat nicht auf).
- Fotos (relativ zu WT, Ordner 20261202T104944Z): `screenshots/finanzen/festkasse/{mobile-hell,mobile-dunkel,desktop-hell,desktop-dunkel}/festkasse-offnen-zahlen-schliessen/05-ruckbuchung-nach-dem-schliessen-hinweis-zugeklap.png` und `06-…-hinweis-aufgekla.png`.

Review-Punkte:
- UX 1 (mittel) Hinweis kürzen – behoben (eine Zeile + Aufklapper, Tabellenzeile wieder niedrig).
- UX 2 (mittel) Vier-Augen vollständig – behoben (Hilfe Schritt 1 und 2, `reverseClosedNextFourEyes`, Leserecht seit 2026.11.72).
- UX 3 (niedrig) „deaktiviert“ in Schritt 1 – behoben.
- UX 4 (niedrig) Eingangskorb-Fehler „Vorschlag bleibt offen“ – behoben (`cash_box_closed_inbox`).
- UX 5 (niedrig) „Frag den Vorstand oder die Kasse.“ – behoben (Kassenbuch und Prüfliste; eigener Schlüssel `ledger.reverseClosedAsk`, ein Test hält ihn gleich mit dem Schluss von `setUpOther`).
- UI 1/2 (niedrig, „kein Eingriff nötig“) – UI 2 durch UX 1 erledigt; UI 1 unverändert (HelpLink hat `min-h-12`).

Hinweise für Reviewer:
- Der Vier-Augen-Text sagt „je eine zweite Person“ (nicht „kann“): Unter Vier-Augen braucht jedes Storno und jedes Wieder-Aktivieren eine Freigabe, und der Text erscheint nur bei eingeschaltetem Prinzip.
- Neue Wortlaute de/en stehen in den Locale-Dateien unter `ledger.reverseClosed*` und `error.code.cash_box_closed_inbox`.
