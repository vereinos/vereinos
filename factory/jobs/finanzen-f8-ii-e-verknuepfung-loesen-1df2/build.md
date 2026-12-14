## Runde 1
Status: FERTIG
Commits: 32a18c66 finanzen: remove a link of the ledger inbox (F8-ii-e)
Geändert:
- `modules/finanzen/internal/store/inboxunlink.go` (neu): `unlinkWhy` (Reihenfolge newer_rev, reversed, closed_year), `proposalUnlink`, `UnlinkInbox` (eine Transaktion, `checkRestore`, NEW mit geleertem entry_id/reason/decided_at/decided_by_sub, Frist `RecordRetainUntil`, Prüfprotokoll `INBOX_DECIDED`/`UNLINKED`), `UnlinkError`, `ErrNotMatched`, `ErrNotUnlinkable`.
- `store/migrations/0026_ledger_inbox_unlink.sql` (neu): Trigger `ledger_inbox_decided` neu, einzige Ausnahme MATCHED → NEW mit geleerten Feldern, ohne höhere Revision und ohne Zeile mit `reverses = OLD.id` derselben Quelle; BOOKED bleibt fest; 0024 unverändert.
- `store/inboxdecide.go`: Feld `InboxProposal.Unlink` (`unlink`); `store/audit.go`: `UNLINKED` erlaubt.
- `api/inboxdecide.go`, `api/server.go`: `POST /api/inbox/{n}/unlink` (Lesen+Buchen, partialDeny, Body nicht gelesen), `unlinkFail` (404, 409 not_matched, 409 not_unlinkable mit why, restore_unconfirmed, sonst fail).
- `api/records.go`: Frist-Text von `ledger_inbox_decided_by` nennt das Leeren beim Lösen (de/en).
- Tests Go: `store/inboxunlink_test.go` (AK 1, 2, 3, 5, 6: Lösen, Ablehnungen inkl. SUPERSEDED-Storno, abgeschlossenes Jahr von Eintrag bzw. Buchung, Restore, verknüpftes Storno → wieder offener Storno-Vorschlag mit `InboxCandidates` = genau das Storno, Stichtag frei/fest, Wettläufe zweimal Lösen / neue Revision / Jahresabschluss, `inbox_clear` nennt die gelöste Zeile, Buchung byte-gleich und neu verknüpfbar); `TestInboxDecisionTriggers` erweitert (alle bisherigen Fälle unverändert); `TestCutoffLikeFresh` verknüpft und löst zufällig gewählte Zeilen vor dem Stichtagwechsel (72 Fälle) und vergleicht mit frisch angeschlossener Quelle; `api/inboxunlink_test.go` (API-Ablauf, Wettlauf, Export ohne Entscheidung, Log ohne Inhalte, Fehlertabelle, Records/Datenschutzdoku); Routentabelle und Restore-Test um `unlink` ergänzt.
- Oberfläche: `components/inbox-entry.tsx` Abschnitt „Verknüpfung lösen“ (nur Lesen+Buchen und MATCHED; Hinweis mit Beleg, Knopf, Rückfrage mit Hinweis am Anfang (`lead`), Knopf „Lösen“ nicht rot, „Hilfe zum Lösen“ als Text; Grund statt Knopf); `lib/inbox.ts` (`inboxApi.unlink`, Fehlercodes, Reload-Codes, `inbox.unlink.why.*`), `types.ts` (`unlink`, `UNLINK_WHY`), `test/inbox-fake.ts`, Locales de/en (Block `inbox.unlink`, `inbox.error.not_matched/not_unlinkable`).
- Texte angeglichen: `inbox.link.final`, `inbox.link.cutoff`, `inbox.cutoff.fixed`, `inbox.cutoff.intro`, `inbox.error.source_booked`, `inbox.wizard.cutoff.fixed`, `inbox.wizard.check.intro`, `inbox.reopen.beforeCutoffFixed` (de/en).
- Hilfe: `finanzen-eingangskorb-verknuepfen.md` de/en (Zeilen 9/11 ersetzt, neuer Abschnitt `{#loesen}`, 48 Zeilen), `finanzen-eingangskorb.md` de/en Abschnitt Stichtag (58 Zeilen).
- Vitest: `inbox-unlink.test.tsx` (neu), `inbox-cutoff.test.tsx` (Stichtag-Texte prüfen jetzt das neue Verhalten).
- E2E: `eingangskorb-verknuepfen.spec.ts` – Test „Verknüpfen“ löst L unter der Sperre `finanzen-inbox` und verknüpft L danach wieder mit derselben Buchung (Zustand für die Folgeschritte unverändert); Test „Geführtes Storno“ zeigt bei L (neuere Revision) den Grund statt des Knopfs und ignoriert die neue Revision von L mit „ändert nichts“. Nur `pageFetch`/UI, kein `route.fetch`, keine Zeitlimits geändert.
- Testkern `core/cmd/vos-testcore/ledger.go` (+Test): Schritt 2 liefert zusätzlich Revision 2 von L (gleicher Betrag) – nötig für AK 9 „Zeile mit neuerer Revision im Testkern“.
- Doku: `docs/finanzen-verfahren.md` Abschnitt 17 (Verknüpfen, Prüfprotokoll, API-Tabelle, Stichtag ändern, neuer Absatz „Verknüpfung lösen“, Versionstabelle), `docs/datenschutz/finanzen.md` (Audit-Details, `ledger_inbox_decided_by`, Absatz F8-ii-e), `modules/finanzen/README.md` Kopf, `module.json` 2026.11.66.

Prüfungen: ./scripts/check – grün („✓ all checks passed“, `# skipped 0`; `TestFetchStorageNotified` nicht aufgefallen). ./scripts/browsercheck --module finanzen – Exit 0, Ordner `.cache/browsercheck/20261201T171716Z`, Summe 100/100 grün, Tests: 219 bestanden (Vorjahr grün). Fotos u. a. `screenshots/finanzen/eingangskorb-verknuepfen/{mobile-hell,mobile-dunkel,…}/verknupfen/07–10-*` (Abschnitt, Rückfrage Hinweis/Knöpfe, Zustand danach) und `…/gefuhrtes-storno/01-verknupfung-losen-nicht-moglich-grund.png`.

Review-Punkte: – (Runde 1)

Entscheidungen (nachträglich prüfen), wie vorgegeben umgesetzt:
1. Lösen macht den Stichtag wieder änderbar, wenn von der Quelle nichts mehr gebucht/verknüpft ist; ein Storno nicht.
2. Ein abgeschlossenes Jahr des Eintrags oder der Buchung sperrt das Lösen (`closed_year`).
3. Verknüpftes Storno der Quelle und Zeile mit offenem Konflikt dürfen gelöst werden (Konflikt bleibt unverändert).
4. Buchungskennung nicht im Prüfprotokoll.
5. Endpunkt `unlink`, Body wird nicht gelesen. Kein Vier-Augen, kein neues Recht.

Hinweise für Reviewer:
- **Migrationsnummer beim Merge prüfen:** F4d-ix hat vorläufig ebenfalls 0026; wer zuerst mergt, behält 0026. Kein Test hängt an der Nummer (Datei über Namen, Zähltests nur bis 0019/0020).
- **Version 2026.11.66** statt der in der Spec genannten .65 (.64 = F8-iv, .65 = F4d-ix laufen vorher); beim Merge Versionstabelle/README-Kopf auf Reihenfolge prüfen.
- Abweichung vom Spec-Wortlaut: „neuere Fassung“ in `newer_rev` und `link.final` heißt „hat diesen Eintrag inzwischen geändert“, weil der bestehende Jargon-Test „Fassung“ in de.inbox und Hilfe verbietet (und „Stand“ ausgeschlossen war).
- Rückfrage: Hinweis am Anfang „Es wird nichts gelöscht und nichts gebucht.“, danach der Spec-Text mit Beleg; der Knopf ist erst aktiv, wenn die Belegnummer geladen ist.
- Abstimmungs-Hilfe aus F8-iv ist auf diesem Stand nicht vorhanden; falls sie „endgültig/nicht zurücknehmbar“ zum Verknüpfen sagt, beim Merge angleichen.
- Testkern-Änderung (L Revision 2 in Schritt 2) wirkt auf alle Projekte; der Ablauf ignoriert diese Revision, damit kein offener Vorschlag zurückbleibt.

## Runde 2
Status: FERTIG
Commits: 2a2b36a3 finanzen: lead on from a link that cannot be removed; d685ee1e finanzen: align the help of a refused unlink with its link. Merge mit main vorab: „Bereits aktuell“ (main 3f613611 war schon enthalten). Version bleibt 2026.11.66, Migration bleibt `0026_ledger_inbox_unlink.sql`.
Geändert:
- `store/inboxunlink.go`, `store/inboxdecide.go`: neues Feld `InboxProposal.unlink_next` (`n`, `state`) – bei `newer_rev` die höchste Revision der Kennung, bei `reversed` die höchste Revision ihres Stornos –, damit die Seite zum Nachfolger führen kann; sonst `null`.
- `store/inboxunlink_test.go`: `TestUnlinkRefused` prüft `unlink_next` je Fall (neuere Revision, Storno, ersetztes Storno → dessen Rev. 2, alle anderen `nil`); `store/inboxcutoff_test.go`: `TestCutoffLikeFresh` bricht mit Fatal ab, wenn kein Fall eine Verknüpfung gelöst hat.
- `components/inbox-entry.tsx`: `UnlinkWhyNote` – Grund + nächster Schritt; bei `newer_rev`/`reversed` Link „Zum neuen Eintrag“/„Zum Storno-Vorschlag“ auf `/inbox/<n>` (Text unterscheidet „steht unter Offen“ und „schon entschieden“), Hilfe je Grund (`#geaendert`, `#storno`, `finanzen-abschluss#wiederoeffnen`); `closed_year`: was das heißt, Korrektur von Hand im laufenden Jahr, Wiederöffnen vor der Kassenprüfung mit zweiter Person. Knopf „Verknüpfung lösen“ nur noch grau, solange der Beleg lädt oder offline (dann Satz „Ohne Netz …“); lädt der Beleg nicht, Hinweis und Rückfrage ohne Belegnummer (`hintPlain`, `askPlain`). Hinweis im Dialog als Absatz statt Alert (gleiche Einrückung wie der Fließtext); „Hilfe zum Lösen“ im Abschnitt verschwindet, solange der Dialog offen ist.
- `components/inbox-sources.tsx`: Quellenkarte bei festem Stichtag: „… weil etwas gebucht ist. Auch eine stornierte Buchung zählt dabei mit.“ oder – nur Verknüpfungen (`counts.BOOKED` = 0) – „… weil etwas verknüpft ist. Löst du die letzte Verknüpfung, lässt er sich wieder ändern, außer die Quelle hat einen verknüpften Eintrag storniert.“
- Locales de/en: Stichtag einheitlich – Regel „Der Stichtag lässt sich ändern, solange von der Quelle nichts gebucht oder verknüpft ist.“, Ausnahme „Eine stornierte Buchung zählt weiter mit: Dann steht er fest.“ (en „The cutoff can be changed as long as nothing from the source is booked or linked.“ / „A reversed booking still counts: then it stays fixed.“) in Assistent Schritt Stichtag und Prüfen, Stichtag-Dialog; nur die Regel (plus Link „Stichtag prüfen oder ändern“) in Buchen-Formular und Verknüpfen-Rückfrage (`link.cutoff`) sowie in `reopen.beforeCutoff`; Begründung statt Regel in Quellenkarte, `reopen.beforeCutoffFixed`, `error.source_booked`. Keine „Solange … Solange“-Paare mehr. Neue Schlüssel `inbox.unlink.{hintPlain,askPlain,offline,next.*,to.*,helpWhy.*}`, `inbox.cutoff.fixedLinked`.
- Hilfe `finanzen-eingangskorb-verknuepfen` de/en: Zeile 9 vereinfacht („erinnert sie daran, dass sich ihr Stichtag nur bis dahin ändern lässt“); Abschnitt `#loesen` mit Regel+Ausnahme, Verweis „weiter unten“ mit Ankern `#geaendert`/`#storno`, eigener Absatz zum abgeschlossenen Jahr (50 Zeilen). `finanzen-eingangskorb` de/en Abschnitt Stichtag mit Regel+Ausnahme und „nur verknüpft → wieder änderbar nach dem Lösen der letzten Verknüpfung“ (58 Zeilen). Keine Absätze zusammengezogen.
- `docs/finanzen-verfahren.md`: `unlink_next` im Absatz „Verknüpfung lösen“.
- Vitest: `inbox-unlink.test.tsx` je Grund (newer_rev/reversed mit offenem und entschiedenem Nachfolger, closed_year) Text, Link-Ziel, Hilfe-Ziel, Klick lädt den Nachfolger; Knopf ohne Beleg, offline-Hinweis, nur eine Hilfe bei offenem Dialog, Hilfe-Anker statt „oben“. `inbox-cutoff.test.tsx`: Wortlaut-Gleichheit Regel/Ausnahme in allen Stellen de/en und Hilfe, keine Altvarianten; Quellenkarte gebucht vs. nur verknüpft.
- E2E `eingangskorb-verknuepfen.spec.ts` (Geführtes Storno): Grund mit nächstem Schritt, Hilfe `#geaendert`, Link zum neuen Eintrag öffnet dessen Seite mit den Schritten „changed“, dann zurück. Kein `route.fetch`, keine Zeitlimits geändert.
Prüfungen (auf d685ee1e, nacheinander):
- ./scripts/check – grün („✓ all checks passed“, `# skipped 0`; wacklige Tests nicht aufgefallen).
- ./scripts/browsercheck --module finanzen – Exit 0, `.cache/browsercheck/20261201T181853Z`, Summe 100/100 grün, 219 Tests bestanden.
- ./scripts/browsercheck --module spenden – Exit 0, `.cache/browsercheck/20261201T182656Z`, Summe 48/48 grün, 52 Tests bestanden.
- ./scripts/browsercheck --module beitraege – Exit 0, `.cache/browsercheck/20261201T182823Z`, Summe 56/56 grün, 60 Tests bestanden.
Review-Punkte:
- UX 1 (mittel, Grund ohne nächsten Schritt): behoben (Satz + Link zum Nachfolger bzw. Korrektur/Wiederöffnen; vitest je Grund).
- UX 2 (mittel, „Schritte oben“): behoben (Anker `#geaendert`/`#storno`, „weiter unten“; Zeile 9 vereinfacht).
- UX 3 (mittel, Stichtag-Wortlaut): behoben mit dem vorgegebenen Wortlaut. Die vom Review vorgeschlagene Kurzform „Löst du die Verknüpfung wieder, ist er änderbar – nach einem Storno nicht“ nicht übernommen; Vorgabe des Orchestrators (nur Regel + Link) gilt.
- UX 4 (niedrig, Link von der Buchung zum Vorschlag): Offen für später – es gibt keine vorhandene Angabe, um von einer Buchung (von Hand gebucht, ohne `ledger_ref`) die verknüpfte Zeile zu finden; `GET /api/inbox` filtert nicht nach `entry_id`.
- UX 5 / Code 2 (niedrig, toter Knopf): behoben (offline-Satz; ohne Beleg bedienbar).
- UX 6 (niedrig, closed_year): behoben (Geschäftsjahr „des Eintrags oder der Buchung“, Hilfe `#wiederoeffnen`).
- UX 7 (niedrig, Zeile 9): vereinfacht; Zeile 11 bewusst nicht mit Zeile 9 zusammengezogen (Vorgabe: keine zusammengezogenen Absätze).
- UI 1 (Einrückung Dialoghinweis): behoben (Absatz `text-body-large` statt Alert, `data-inbox-unlink-lead` bleibt).
- UI 2 (Touch-Ziel Hilfelink): geprüft – `HelpLink` hat `min-h-12` (48 px) für alle Varianten, keine Änderung nötig.
- UI 3 (Hilfe doppelt): behoben (Abschnitts-Hilfe ausgeblendet, solange der Dialog offen ist).
- Code 1 (`unlinked == 0`): behoben (Fatal).
- Code 3 (Migrationsnummer): unverändert 0026 laut Vorgabe; beim Merge prüfen.
- Security 1: Offen für später (s. u.).
Offen für später:
- Liste „verknüpft statt gebucht“ für die Kassenprüfung, inklusive gelöster Verknüpfungen mit Buchungskennung (Security-Befund 1).
- In der Buchung im Kassenbuch ein Hinweis „Verknüpft mit Vorschlag …“ mit Link (UX 4) – braucht eine Abfrage der Zeile nach `entry_id`.
Fotos (relativ zu WT, Ordner `.cache/browsercheck/20261201T181853Z/screenshots/finanzen/`):
- Grund mit nächstem Schritt: `eingangskorb-verknuepfen/mobile-hell/gefuhrtes-storno/01-verknupfung-losen-nicht-moglich-grund-mit-nachst.png`, dito `mobile-dunkel`.
- Quellenkarte mit festem Stichtag (neuer Wortlaut, gebucht): `eingangskorb/mobile-hell/eingangskorb/22-quelle-mit-festem-stichtag.png`, dito `mobile-dunkel`.
- Assistent Schritt Stichtag: `eingangskorb/mobile-hell/eingangskorb/03-assistent-schritt-stichtag.png` und `04-assistent-schritt-stichtag-mit-knopfen.png`, dito `mobile-dunkel`.
- Rückfrage mit angeglichenem Hinweis: `eingangskorb-verknuepfen/mobile-hell/verknupfen/08-verknupfung-losen-ruckfrage-hinweis.png`.
Hinweise für Reviewer:
- Neues API-Feld `unlink_next` (nur Nummer und Zustand, kein Personenbezug); der Link führt auch zu einem schon entschiedenen Nachfolger (Text sagt dann „schon entschieden“).
- Die Quellenkarte unterscheidet über `counts.BOOKED`; der Sonderfall „nur verknüpft, aber ein verknüpfter Eintrag storniert“ ist im Text als Ausnahme genannt, nicht eigens erkannt.
- Der Zustand „nur verknüpft“ der Quellenkarte erscheint im Browsercheck nicht als Foto (spenden ist gebucht); abgedeckt durch vitest.

## Merge mit main
Status: FERTIG
Commits: eb674200 Merge branch 'main' into factory/finanzen-f8-ii-e-verknuepfung-loesen-1df2 (main 21409283 mit F8-iv 2026.11.64 und F4d-ix 2026.11.65)
Konflikte und Lösung (beide Seiten behalten):
- `modules/finanzen/module.json`: Version bleibt 2026.11.66.
- `modules/finanzen/README.md` Zeile 3: Stand 2026.11.66, Reihenfolge F8-ii-e, F4d-ix, F8-iv, dann der bisherige Rest; übrige Abschnitte von main automatisch übernommen.
- `docs/finanzen-verfahren.md`: Endpunkt-Tabelle mit beiden Zeilen (`…/unlink` und `…/audit/reconciliation`); Absatz „Verknüpfung lösen“ dieses Jobs plus „Später“ in der Fassung von main; Änderungsverzeichnis .64, .65, .66.
- `docs/datenschutz/finanzen.md` (`audit_log`-Zeile): Änderungen beider Seiten wortweise zusammengeführt (`UNLINKED`/Lösen und `SETTING_CHANGE`/`NOTIFY_ROLE`).
- Locales, `types.ts`, Testkern, API automatisch gemergt; de/en deckungsgleich, JSON gültig.
Migration: `0026_ledger_inbox_unlink.sql` → `0027_ledger_inbox_unlink.sql` (`git mv`, Inhalt unverändert; 0026 ist jetzt `0026_approvals_setting_change.sql` von F4d-ix, berührt `ledger_inbox` nicht). Nummer nachgezogen in `store/inboxdecide_test.go` (Zeilen 19, 79), README Zeile 3, `docs/finanzen-verfahren.md` (Abschnitt 17 zweimal, Änderungsverzeichnis .66). Übrige Treffer von `git grep 0026` gehören zu F4d-ix oder zum Kern (Kern-Migration 0026).
Review-Punkte: Code-2 niedrig 1 (`unlink_next` im README) behoben – Halbsatz im F8-ii-e-Eintrag der README. Code 3 (Migrationsnummer) damit erledigt.
Prüfungen auf eb674200:
- ./scripts/check – grün („✓ all checks passed“, `# skipped 0`); wacklige Tests (`TestFetchStorageNotified`, `receipts.test.tsx`) nicht aufgefallen.
- ./scripts/browsercheck --module finanzen – Exit 0, `.cache/browsercheck/20261202T072227Z`, Summe 100/100 grün, 223 Tests bestanden.
- ./scripts/browsercheck --module spenden – Exit 0, `.cache/browsercheck/20261202T073010Z`, Summe 48/48 grün, 52 Tests bestanden.
- ./scripts/browsercheck --module beitraege – Exit 0, `.cache/browsercheck/20261202T073123Z`, Summe 56/56 grün, 60 Tests bestanden.
