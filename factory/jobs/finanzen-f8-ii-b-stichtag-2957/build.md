## Runde 1
Status: FERTIG
Commits: 1d8cf604 finanzen: change a source's cutoff, take back an ignore · 5de387f1 finanzen: reopen sends JSON, help beside the cutoff hint
Basis: main 82a6e8e2 (F8-iii) per `git merge main` (fast-forward).

**Achtung beim Merge: Migration `modules/finanzen/internal/store/migrations/0023_ledger_sources_cutoff.sql` in `0024_ledger_sources_cutoff.sql` umbenennen**, sobald F4d-vi (0023) auf main ist. Tests finden die Datei über den Namen (`*_ledger_sources_cutoff.sql`), README und Verfahrensdoku nennen schon 0024. Version 2026.11.59 (.58 = F4d-vi); bei Konflikten in `module.json`/README-Kopf/Änderungsverzeichnis beide Zeilen behalten.

Geändert:
- `store/migrations/0023_ledger_sources_cutoff.sql` – Trigger `ledger_sources_fixed` neu: `cutoff_on` nur ohne `BOOKED`/`MATCHED`-Zeile der Quelle, übrige Regeln wörtlich.
- `store/inboxcutoff.go` (neu) – `ChangeCutoff` (Restore-Sperre, Bereich, `ErrSourceBooked` gleich streng wie Trigger, Trigger-Abbruch → `ErrSourceBooked`, Preview per Rollback, Cursor 0 + `reset_at`, `INBOX_SOURCE/CUTOFF`), `classify` (Neueinstufung wie das Abholen in Ankunftsreihenfolge `n`), `ReopenInbox`/`reopenWhy`/`proposalReopen` (`not_ignored`, `not_reopenable` mit `why`, `decided_by_sub`/Konfliktentscheidung geleert, `INBOX_DECIDED/REOPENED`).
- `store/inbox.go`, `inboxdecide.go`, `audit.go` – `cutoff_fixed` je Quelle, `reopen` am Vorschlag, neue Audit-Details.
- `api/inbox.go`, `inboxdecide.go`, `server.go` – Routen `POST /api/inbox/sources/{module}/cutoff` und `POST /api/inbox/{n}/reopen` (Lesen+Buchen, Teilkasse 403), Fehlercodes.
- `api/records.go`, `docs/datenschutz/finanzen.md` – Leeren von `decided_by_sub` beim Zurücknehmen, Stichtag-Änderung nur im Prüfprotokoll.
- `docs/finanzen-verfahren.md` (Abschnitt 17, Routen, Änderungsverzeichnis), `modules/finanzen/README.md`, `module.json` (2026.11.59).
- Oberfläche: `components/inbox-cutoff.tsx` (neu: Datum → Vorschau-Rückfrage mit Zahlen → Ergebnis), `inbox-sources.tsx` (Knopf bzw. Satz „fest, weil …“), `pages/inbox.tsx` (Meldung, `#quelle-<modul>`), `inbox-entry.tsx` (Zurücknehmen mit Rückfrage, Hinweis „vor dem Stichtag“, `why`; Ignorieren-Hinweis an den Dialoganfang), `lib/inbox.ts`, `lib/api.ts` (`why` am `ApiError`), `types.ts`, Locales de+en (`inbox.cutoff.*`, `inbox.reopen.*`, neue Fehlercodes, ersetzte „derzeit nicht“-Texte).
- Hilfe de+en: `#stichtag-aendern` (58 Zeilen), `#zuruecknehmen` (54 Zeilen); `docs/hilfe/hilfe_test.go`.
- `core/cmd/vos-testcore/ledger.go` (+Test) – dritte erfundene Quelle `ehrenamt` (zwei Einträge, wird nie gebucht) für die Browserprüfung.
- `web/e2e/flows/finanzen/eingangskorb.spec.ts` – Stichtag ändern (später/früher) unter Sperre `finanzen-inbox`, fester Stichtag, „vor dem Stichtag“, Zurücknehmen.

Tests: Migration mit Bestandszeilen (gebuchte/verknüpfte Quellen bleiben fest, Trigger-Pfad über `setCutoff`), später/früher tabellengetrieben, Eigenschaftstest `TestCutoffLikeFresh` (60 Zufalls-Feeds mit Revisionen, Stornos, Personen-Ignorieren gegen frisch angeschlossene Quelle; per Mutation geprüft, dass er anschlägt), Preview ohne Änderung, Fehlercodes ohne Seiteneffekt, Uhr-Test (gelöschter Eintrag kommt als NEW), Wettläufe (Stichtag ↔ Buchung, Abholen ↔ Stichtag mit `more`, Zurücknehmen ↔ Zurücknehmen, Zurücknehmen ↔ neue Revision), API-Routentabelle/Rechte, Fehlercode-Tabellen, Export/Records/Doku, Logs ohne Inhalte, vitest (`inbox-cutoff.test.tsx`, Jargon-Test um „Cursor“ und Hilfe erweitert).

Prüfungen: `./scripts/check` – grün („✓ all checks passed“, `# skipped 0`) auf 5de387f1. `./scripts/browsercheck --module finanzen` – Exit 0, 96/96 grün (Bericht `.cache/browsercheck/20261201T133243Z`).

Fotos (relativ zu WT, je `mobile-hell` und `mobile-dunkel` unter `.cache/browsercheck/20261201T133243Z/screenshots/finanzen/eingangskorb/<projekt>/eingangskorb/`):
- Stichtag-ändern-Dialog Anfang: `06-stichtag-andern-spater-hinweis.png`, `09-stichtag-andern-fruher-hinweis.png`; Knöpfe: `07-…-spater-knopfe.png`, `10-…-fruher-knopfe.png`
- Rückfrage mit Zahlen: `08-ruckfrage-stichtag-spater-mit-zahlen.png` („2 offene Vorschläge verschwinden …“), `11-ruckfrage-stichtag-fruher-mit-zahlen.png` („2 ältere Einträge werden wieder vorgeschlagen“)
- Quellenkarte mit festem Stichtag: `17-quelle-mit-festem-stichtag.png`
- Ignorierter Eintrag mit „Zurücknehmen“: `22-ignorierter-vorschlag-mit-zurucknehmen.png`, Rückfrage `23-zurucknehmen-ruckfrage.png`
- Eintrag „vor dem Stichtag“ mit Hinweis: `21-vorschlag-vor-dem-stichtag-mit-hinweis.png`

Review-Punkte: – (Runde 1)

Entscheidungen (nachträglich prüfen), wie in der Spec festgelegt umgesetzt:
1. Gebucht/verknüpft zählt auch nach Storno (Zeile bleibt `BOOKED`; Trigger und Store prüfen dasselbe).
2. Cursor bei jeder Änderung auf 0 (`reset_at`), gleiche Einträge ändern beim Neulesen nichts.
3. Nur vom Abholen entschiedene Zeilen (`NEW`, `IGNORED/before_cutoff`) werden neu eingestuft; Personen-Entscheidungen und `SUPERSEDED` bleiben.
4. Zurücknehmen ohne eigene Frist, für jede Person mit Buchen, nicht für `before_cutoff`, ohne Hash.
5. `decided_by_sub` beim Zurücknehmen geleert, Person nur im Prüfprotokoll.
6. Zurückgenommenes `IGNORED/conflict` öffnet den Konflikt wieder.
7. „Quelle trennen“ nicht enthalten (F8-ii-d).

Hinweise für Reviewer:
- **Neueinstufung als Nachspielen statt Einzelregeln:** `classify` spielt alle Zeilen der Quelle in der Reihenfolge `n` durch die Abholregeln (ohne Buchung, die es dann nicht geben kann) und schreibt nur bei `NEW`/`IGNORED/before_cutoff`. Das deckt die Spec-Regeln ab und macht AK 3 exakt wahr. Zwei Abweichungen vom Spec-Wortlaut, beide nötig für „gleich wie frisch angeschlossen“: (a) „Storno vor dem Eintrag“ im Feed – frisch angeschlossen bleiben beide `NEW` (Regel 5 greift nur bei bekanntem Eintrag); das Nachspielen ergibt dasselbe, der Spec-Satz „selbst Storno einer bekannten id → reversed“ hätte beide aufgehoben. (b) Eine ältere `IGNORED/before_cutoff`-Revision mit Tag vor dem neuen Stichtag wird `SUPERSEDED/new_rev`, wenn ihre neuere Revision wieder `NEW` wird (wie beim Abholen; Frist dadurch 10 statt 1 Jahr). Beim **späteren** Stichtag bleibt eine `SUPERSEDED`-Zeile, wo eine frische Quelle `IGNORED/before_cutoff` hätte (Spec: SUPERSEDED bleibt) – beides nicht offen; der Eigenschaftstest lässt genau diese Abweichung zu.
- Reihenfolge der Prüfungen in `ChangeCutoff`: Restore → Quelle (404) → Bereich → `source_booked` → gleicher Stichtag (nichts). Ein gleicher Stichtag an einer gebuchten Quelle antwortet also `source_booked`.
- `POST /api/inbox/{n}/reopen`: Spec sagt „ohne Body“; das Modul verlangt bei jedem POST `Content-Type: application/json` (sonst 415), daher sendet die Oberfläche `{}`; der Inhalt wird nicht gelesen (README so beschrieben).
- Ein laufendes Abholen merkt den Wechsel nur, wenn der alte Cursor > 0 war; bei Cursor 0 speichert die Seite ohnehin unter dem neuen Stichtag (Einstufung liest den Stichtag in derselben Transaktion).
- Browserprüfung: Der Spec-Ablauf „Stichtag von `spenden` früher, Eintrag zwei Jahre zurück erscheint unter Offen“ ist nicht durchführbar – der Eintrag liegt vor jedem offenen Jahr (Stichtag ≥ 1.1. des frühesten offenen Jahres), und die Buchung eines Projekts fixiert den Stichtag von `spenden` für die anderen. Deshalb bietet der Testkern die Quelle `ehrenamt` an (nie gebucht); jedes Projekt setzt unter der Sperre deren Stichtag auf den 31.12. und zurück auf den 1.1. (deterministische Zahlen). `spenden` liefert danach das Foto „fester Stichtag“ und den Hinweis am Altbestand.
- `cutoff_fixed`-Satz wird auch Lesenden gezeigt; der Knopf nur mit Buchen. „Stichtag ändern“ ist während eines Abholens gesperrt (wie die anderen Knöpfe der Karte).
- Rückfragen in Ton `default` (nichts geht verloren, zurücknehmbar).

## Merge mit main
`git merge main` (08cc87a7, F4d-vi) als 89cdb922. Konflikte: `module.json` (Version jetzt **2026.11.60**; .59 ist für F8-v vorgesehen), README-Kopf (Eintrag F8-ii-b vor F4d-vi, beide behalten; Zeile `/inbox` von hier, Zeile `/approvals` von main), Änderungsverzeichnis der Verfahrensdoku (F4d-vi 2026.11.58 vor F8-ii-b 2026.11.60). Migration `0023_ledger_sources_cutoff.sql` → `0024_ledger_sources_cutoff.sql` umbenannt, Inhalt unverändert. `TestMigrateToSourcesCutoff` wählt „alles vor `*_ledger_sources_cutoff.sql`“ per Name aus dem sortierten Glob (keine feste Nummer); grün mit 0023_approvals_account_change davor. Kommentar des Tests entsprechend angepasst.

## Runde 2
Status: FERTIG
Commits: 89cdb922 Merge branch 'main' into factory/finanzen-f8-ii-b-stichtag-2957 · 7ea129e2 finanzen: warn before the first booking fixes the cutoff · ecd07048 finanzen: labelled help under a fixed cutoff hint, README
Geändert:
- `web/finanzen/src/components/inbox-entry.tsx` – Hinweis vor der ersten Buchung im Buchen-Formular (nur bei `cutoff_fixed: false`, Alert ohne Sperre/Rückfrage, Link „Stichtag prüfen oder ändern“ auf `/inbox#quelle-<modul>`); „schon entschieden“ bei IGNORED weg, wo die Zurücknehmen-/Stichtag-/Grund-Anzeige folgt, sonst „Dieser Vorschlag ist ignoriert.“; Hilfe im Hinweis „vor dem Stichtag“ unter dem Text in der Link-Zeile (bei festem Stichtag allein mit Beschriftung).
- `components/inbox-cutoff.tsx`, `pages/inbox.tsx` – Satz zu früher/später im Dialog; Ergebnismeldung endet mit „wann neu gelesen wird“ und trägt Knopf „Jetzt abholen“ (holt nur diese Quelle ab, `fetchNow(module)`, ohne Umbau).
- Locales de+en – `cutoff.fixed`, `reopen.beforeCutoffFixed`, `wizard.cutoff.fixed`, `wizard.check.intro` mit Storno-Satz; `cutoff.again` (täglich von selbst, sofort mit „Jetzt abholen“), `cutoff.doneFetch`, `cutoff.effect`, `book.firstBooking`, `book.checkCutoff`, `entry.block.ignored`; `error.not_reopenable` nennt die möglichen Gründe (mit `why` zeigt die Seite ohnehin den genauen Text `reopen.why.*`).
- Hilfe de+en `finanzen-eingangskorb.md` – „Stichtag“ und „Stichtag ändern“ zu einem Abschnitt `#stichtag` zusammengeführt (je 59 Zeilen, Absätze getrennt, Storno-Satz, wann neu gelesen wird); alle Links von `#stichtag-aendern` auf `#stichtag` (Oberfläche, E2E, `-entscheiden.md`, `hilfe_test.go`).
- `store/inbox.go`, `store/inboxcutoff.go` – Querverweis-Kommentare `storeEntry` ↔ `classify`, `TestCutoffLikeFresh` hält beide gleich.
- `store/inboxcutoff_test.go` – Eigenschaftstest zieht `to ≠ from` (alle 60 Läufe prüfen); Ausnahme nur bei `to > from`, gleiche Zeile, Tag < `to`, `SUPERSEDED/new_rev` oder `SUPERSEDED/reversed` gegen `IGNORED/before_cutoff` (Zähler im Log: new_rev 10, reversed 30).
- `docs/finanzen-verfahren.md` Abschnitt 17 – Halbsatz zur Ausnahme „SUPERSEDED bleibt bei späterem Stichtag“.
- `web/finanzen/src/inbox-cutoff.test.tsx` – Testtitel ohne „derzeit nicht“; neue Tests: Storno-Satz de/en, „Jetzt abholen“ in Rückfrage/Ergebnis, Knopf holt die Quelle ab, Satz früher/später im Dialog, Hinweis vor der ersten Buchung (mit Link, Buchen nicht gesperrt) und ohne bei festem Stichtag, IGNORED ohne „schon entschieden“, Lesende sehen „ist ignoriert“, Hilfe ohne `#stichtag-aendern`.
- `web/e2e/flows/finanzen/eingangskorb.spec.ts` – AK 10: unter der Sperre `finanzen-inbox` nach „später“ Liste `ehrenamt`: unter Offen keine, unter Ignoriert beide mit „vor dem Stichtag“; nach „früher“ beide unter Offen und auf der Seite eines Eintrags der Hinweis vor der ersten Buchung. Wartet auf die Listen-Antwort per `waitForResponse`, kein `route.fetch`, keine angehobenen Zeitlimits.
- `modules/finanzen/README.md` – Oberfläche um Hinweis, Storno-Satz und „Jetzt abholen“ ergänzt.
Prüfungen: `./scripts/check` – grün („✓ all checks passed“, `# fail 0`, `# skipped 0`) auf ecd07048. `./scripts/browsercheck --module finanzen` – Exit 0, 96/96 grün (Bericht `.cache/browsercheck/20261201T140641Z`).
Fotos (relativ zu WT, je `mobile-hell` und `mobile-dunkel` unter `.cache/browsercheck/20261201T140641Z/screenshots/finanzen/eingangskorb/<projekt>/eingangskorb/`):
- Eintragsseite mit Warnung vor der ersten Buchung: `16-vorschlag-mit-hinweis-vor-der-ersten-buchung.png`
- Quellenkarte mit festem Stichtag samt Storno-Satz: `22-quelle-mit-festem-stichtag.png`
- Rückfrage mit „wann neu gelesen“: `08-ruckfrage-stichtag-spater-mit-zahlen.png`, `13-ruckfrage-stichtag-fruher-mit-zahlen.png`
- Ergebnismeldung mit „Jetzt abholen“: `09-stichtag-spater-geandert-mit-jetzt-abholen.png`, `14-stichtag-fruher-geandert-mit-jetzt-abholen.png`
- Liste der Quelle nach „später“ (Ignoriert): `10-ehrenamt-nach-stichtag-spater-unter-ignoriert.png`; nach „früher“ (Offen): `15-ehrenamt-nach-stichtag-fruher-unter-offen.png`
- Hinweis „vor dem Stichtag“ (Hilfe nicht mehr neben dem Text): `26-vorschlag-vor-dem-stichtag-mit-hinweis.png`
Review-Punkte:
- Code 1 (mittel, E2E AK 10): behoben.
- Code 2 (Querverweis classify/storeEntry): behoben. Code 3 (Eigenschaftstest): behoben. Code 4 (Halbsatz Abschnitt 17): behoben. Code 5/6: nur zur Kenntnis, nichts zu tun. Migrationsnummer/Konflikte: siehe „Merge mit main“.
- UX 1 (Warnung vor der ersten Buchung): behoben beim Buchen. „Verknüpfen“ hat in der Oberfläche noch keinen Knopf (nur `POST /api/inbox/{n}/match`), daher dort nichts anzuzeigen; kommt der Knopf, gehört der Hinweis dazu.
- UX 2 (Storno-Satz Karte/Assistent/Hinweis vor dem Stichtag): behoben. UX 3 (wann neu gelesen, „Jetzt abholen“): behoben, Knopf in der Ergebnismeldung. Die „30 Sekunden“ aus dem Review-Vorschlag nicht in die Rückfrage übernommen (steht in der Hilfe unter Abholen; die Rückfrage bleibt kurz).
- UX 4 (Satz früher/später im Dialog): behoben. UX 5: nichts zu tun. UX 6 (`not_reopenable` mit Grund): behoben; mit `why` zeigt die Seite schon den genauen Grund, die Rückfalltext nennt jetzt die drei möglichen. `source_booked` erklärt schon, kein „von Hand buchen“ ergänzt (die Lage ist dort eine andere: es fehlt nichts). UX 7 („schon entschieden“ über Zurücknehmen): behoben. UX 8 (Hilfe zusammenführen): behoben.
- UI 2 (Hilfe-Symbol engt Text ein): behoben. UI 1/3: kein Handlungsbedarf.
Hinweise für Reviewer:
- Der Hinweis vor der ersten Buchung hängt an `source.cutoff_fixed` aus `GET /api/inbox/sources`; solange die Quellen nicht geladen sind, erscheint er nicht (lieber kein als ein falscher Hinweis).
- Im E2E bucht jedes Projekt `spenden`; ob dort beim ersten Projekt der Hinweis steht, hängt von der Reihenfolge ab, darum prüft der Ablauf ihn nur an `ehrenamt` (nie gebucht).
- Anker `#stichtag-aendern` gibt es nicht mehr; alle Verweise zeigen auf `#stichtag`.
