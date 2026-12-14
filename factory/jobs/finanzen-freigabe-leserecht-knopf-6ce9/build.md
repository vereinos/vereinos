## Runde 1
Status: FERTIG
Commits:
- d82395d6 finanzen: deciding an approval needs finanzen.lesen
- 634f165e finanzen: page for a missing read right, red confirm only where final
- ef0921de testcore, e2e: Vera confirms without reading the books

Geändert:
- `modules/finanzen/internal/api/approvals.go` – Gruppentabelle als `deciderGroups(action)` herausgezogen, `inDeciderGroup`, `mayDecide` = `finanzen.lesen` && Gruppe (Signatur `mayDecide(action, sess) bool` **unverändert**), `refusal()` liefert `""`/`read_required`/`forbidden`, `mayAct` nutzt es; neuer Handler `waitingApprovals` (`GET /api/approvals/waiting`).
- `modules/finanzen/internal/api/server.go` – Route `GET /api/approvals/waiting` (`anyRight: approvalRights`, ohne `partial`), `GET /api/me` mit `anyRight: meRights`; Routenkommentar.
- `modules/finanzen/internal/api/ui.go` – `meRights` (lesen, buchen, bestaetigen, abschliessen, einrichten), Doku von `me`.
- `modules/finanzen/internal/api/records.go` – `approvers`, `approvalReaders` („jeweils mit finanzen.lesen“, beantragendes Konto auch ohne), Rollennamen-Satz „… mit finanzen.lesen und finanzen.bestaetigen“ (de/en).
- `modules/finanzen/internal/api/testdata/may_decide.json` – 111 Fälle: jeder frühere `true`-Fall ohne lesen jetzt `false` mit `code: read_required`, derselbe mit lesen `true`; je Aktion Teilkasse+bestaetigen, Teilkasse+lesen, lesen allein; `code` an jedem `false`-Fall.
- Go-Tests: `approvalread_test.go` (neu), `approvalactions_test.go` (`TestMayDecide` prüft auch `code` und Konsistenz), `ui_test.go` (`TestMe`), `api_test.go` (`/api/me` aus `TestRights`, Verweis auf `TestMe`), Sitzungen mit Entscheidungsrecht in `approvals_test.go`, `approvalactions_test.go`, `inboxdecide_test.go` bekommen `RightRead`.
- `modules/finanzen/module.json` – nur `version` 2026.11.71 (Diff gegen Basis: genau eine Zeile).
- `modules/finanzen/README.md` – Stand, Rechte-Tabelle, neuer Abschnitt „Entscheiden braucht Leserecht (2026.11.71)“, „jeweils mit finanzen.lesen“ bei den Aktionen, `read_required`.
- `web/finanzen/src/lib/approvals.ts` (neu) – `confirmTone(action)`.
- `web/finanzen/src/lib/rights.ts` – `mayDecide` verlangt `read`, neu `withoutRead`.
- `web/finanzen/src/pages/missing-read.tsx` (neu) – `MissingReadPage`.
- `web/finanzen/src/app.tsx` – `!may.access && may.withoutRead` → `MissingReadPage` auf jeder Route.
- `web/finanzen/src/pages/approvals.tsx` – `confirmTone` für Karte (`Button variant`) und Dialog (`tone`), Hinweiskarte `ReadNotice` für `may.setup`.
- `web/finanzen/src/lib/read-notice.ts` (neu) – Flag „Verstanden“ nur in `localStorage` (`finanzen.readNotice`), Fallback Speicher.
- `web/finanzen/src/components/four-eyes-card.tsx` – Satz unter „Wer bestätigt was“: jeweils zusammen mit dem Leserecht (sonst wäre die Liste jetzt falsch).
- `web/finanzen/src/lib/api.ts`, `api/hooks.ts`, `types.ts` – `waitingApprovals`, `useWaiting`, Typ `Waiting`.
- `web/finanzen/src/lib/errors.ts`, `locales/de.json`, `locales/en.json` – `read_required`, `missingRead.*`, `approvals.readNotice.*`, `settings.fourEyes.whoRead` (de+en deckungsgleich).
- vitest: `approval-read.test.tsx` (neu), `lib/rights.test.ts`, `no-fixed-colors.test.ts` (Speicher-Whitelist um `read-notice.ts`, genau ein Schlüssel), `sub-cash.test.tsx` (buchen ohne lesen → neue Seite; „Kein Zugriff“ jetzt mit pruefen allein), `test/fake-server.ts` (Leserecht-Regel, `read_required`, `waiting`, `/api/me` für Entscheider ohne lesen).
- Doku: `docs/finanzen-verfahren.md` Abschnitt 16 (Leserecht, bestehende Installationen, Henne-Ei-Fälle, Routentabelle, Oberfläche) und Änderungsverzeichnis `2026.11.71` mit deutlichem Hinweis und Behebung; `docs/datenschutz/finanzen.md` (Empfänger der Freigaben, Sichtbarkeit enger, `waiting`, `/api/me`); Hilfe `finanzen-vier-augen` de/en neuer Abschnitt „Wer entscheiden darf“ (`#wer-entscheidet`, 50 Zeilen), `finanzen-freigaben` de/en ein Satz mit Verweis (an einen bestehenden Punkt angehängt, bleibt bei 60 Zeilen, kein Absatz zusammengezogen, nichts gekürzt nötig).
- Testkern: `core/cmd/vos-testcore/{testcore.go,oidc.go,main.go}` neue Person Vera Vogt (Cookie `vera`, Flag `-confirm-rights`), Tests in `testcore_test.go`, `browsercheck_test.go`; `scripts/browsercheck` gibt der Kasse `-confirm-rights finanzen.bestaetigen`, allen anderen Modulen leer; `docs/browserpruefung.md`.
- E2E: `web/e2e/flows/finanzen-vorjahr/freigaben.spec.ts` (Foto Hinweiskarte + „Verstanden“; neuer Test „Freigaben ohne Leserecht“), `years.ts` (`VERA`, `signInAs` für Personen ohne Leserecht).

### Akzeptanzkriterien
1. Tabellentest 8 Aktionen × Rechte: `TestDecideNeedsRead` (`approvalread_test.go`) fährt **jeden** Fall aus `may_decide.json` durch confirm, cancel, GET by ID und Liste, für alle acht Aktionen (Wrapper `actionStore` setzt die Aktion, entscheidet ohne Wirkung); Gruppe ohne lesen `403 read_required`, fremde Gruppe `403 forbidden`, nur Gruppe+lesen `200`; Teilkasse allein confirm `403`, cancel/GET `404`; eigener Antrag (nur buchen, ohne lesen) je Aktion sichtbar, `200 WITHDRAWN`, confirm `same_person`. Code: `deciderGroups`/`mayDecide`/`refusal`/`mayAct` in `approvals.go`. Dieselbe Datei liest `rights.test.ts` (ohne vorangestelltes lesen, `read_required`-Fälle werden mit lesen `true`). `TestMayDecide` prüft `want` und `code`.
   - Lücke Teilkasse+bestaetigen: `TestSubCashConfirmGap` – vor der Änderung rot (geprüft: mit der alten Regel `200 CONFIRMED`), jetzt `403 read_required`, GET `404`, Liste leer. Teilkasse **mit** lesen: confirm `403 forbidden`, cancel einer Freigabe auf eigenem Konto `403 forbidden`, außerhalb `404`, `waiting` `403`; keine Freigabe ändert sich.
2. `TestDecideWithoutRead`: buchen ohne lesen – Liste nur eigener, fremder `404`, confirm/cancel fremd `403 read_required` (bleibt PENDING), eigener `200 WITHDRAWN`; mit lesen confirm `200`; Grund nie im Log. Teilkassen-Tests unverändert grün.
3. `TestWaitingApprovals`: abgelaufen (Uhr +8 Tage), abgelehnt, nicht entscheidbar zählen nicht; Zählung je Sitzung (bestaetigen, buchen mit eigenem, einrichten, abschliessen leer, lesen+bestaetigen, kasse); exakte Schlüssel `{mine, waiting}` und je Eintrag `{action, count}`; keine IDs, `sub-`, Grund, Konto im Body; Teilkasse, lesen allein, pruefen `403`.
4. `TestMe`: buchen/bestaetigen/abschliessen/einrichten allein `200`, pruefen allein und ohne Recht `403`; Schlüssel exakt `approval_notice, clubName, coreUrl, four_eyes, rights, today`; keine Konto-ID/-Name; Teilkasse unverändert (`TestMeFourEyes`, `TestSubCashExpiry`).
5. vitest `approval-read.test.tsx`: `confirmTone` je Aktion; Komponententest je Aktion (8): Karte und Dialog haben denselben Ton (rot nur REVERSE/CLOSE_YEAR), Ablehnen bleibt normal.
6. vitest: `bestaetigen` allein auf `/approvals`, `/`, `/settings` → `MissingReadPage` mit „2 Stornos, 1 Jahresabschluss“, Rechtname aus Manifest (Test vergleicht de/en mit `module.json`), „Das vergibt, wer im Verein Rollen verwalten darf.“, kein Bestätigen/Ablehnen/Zurückziehen, „Zum Schreibtisch“ = `coreUrl`; nur `waiting` wird abgerufen; direkter confirm `403 read_required`; eigene Anträge; `waiting` fehlgeschlagen → nur der Satz; Englisch. E2E „Freigaben ohne Leserecht“ (Vera) mit `pageFetch` und `vos.expectAnswer`, Sperren `finanzen-vorjahr-y1` dann `FOUR_EYES`, keine Zeitlimits angehoben (240 s wie die Nachbartests), kein `route.fetch`.
7. Hinweiskarte: vitest (erscheint mit einrichten, nach „Verstanden“ auch nach neuem Rendern weg, nicht ohne einrichten, kein „Später“); E2E-Foto. Texte de+en; Browsercheck grün (s. u.); nur Tokens (`no-fixed-colors.test.ts` grün).
8. `TestApprovalReadersNeedRead` (records und Datenschutzdoku nennen `finanzen.lesen`), `TestRecordsDocumented` grün; Hilfe ≤ 60 Zeilen (50/50, 60/60); Änderungsverzeichnis `2026.11.71`; `./scripts/check` grün.

Prüfungen:
- `./scripts/check` auf dem committeten Endstand (ef0921de): „✓ all checks passed“, `# skipped 0`. (Ein früherer Lauf vor dem letzten Commit war rot nur durch `sub-cash.test.tsx` „buchen ohne lesen → Kein Zugriff“ – gewollte Verhaltensänderung, Test angepasst.)
- `./scripts/browsercheck --module finanzen`:
  - Lauf 1 `.cache/browsercheck/20261202T090840Z`: Exit 1, Abläufe grün, Vorjahr 19/20 (Tests 230 bestanden, 1 gescheitert): `finanzen-vorjahr/pruefung` mobile-dunkel „Abstimmung festhalten Y-2“ – „the reconciliation stayed busy“ (Zeitverhalten unter Last, nicht von dieser Änderung berührt). Einmal wiederholt.
  - Lauf 2 `.cache/browsercheck/20261202T091851Z`: **Exit 0**, Summe 100/100 grün, 231 Tests bestanden.
  - Fotos (Lauf 2, relativ zu WT), je `mobile-hell` und `mobile-dunkel`:
    - `.cache/browsercheck/20261202T091851Z/vorjahr/screenshots/finanzen-vorjahr/freigaben/<projekt>/freigaben-ohne-leserecht/01-freigaben-dialog-mit-normalem-knopf.png` (Ausschalten, normaler Knopf)
    - `…/freigaben-ohne-leserecht/02-freigaben-dialog-mit-rotem-knopf-storno.png`
    - `…/freigaben-ohne-leserecht/03-freigaben-ohne-leserecht.png` (Vera, MissingReadPage)
    - `…/freigaben-mit-zweiter-person/05-freigaben-hinweis-leserecht-fur-einrichtende.png`
- Weil `core/cmd/vos-testcore` sich ändert:
  - `./scripts/browsercheck --module spenden` – `.cache/browsercheck/20261202T093042Z`, Exit 0, Summe 48/48 grün, 52 Tests bestanden.
  - `./scripts/browsercheck --module beitraege` – `.cache/browsercheck/20261202T093210Z`, Exit 0, Summe 56/56 grün, 60 Tests bestanden.

Review-Punkte: – (Runde 1)

Entscheidungen:
- `mayDecide`-Signatur unverändert (`mayDecide(action string, sess *session.Session) bool`); der parallele Job (Eingangskorb, `mayDecide(ActionReverse, sess)`) bekommt die Lese-Bedingung automatisch. `deciderGroups(action)` ohne `sess` (die Spec schrieb `deciderGroups(action, sess)`; die Tabelle hängt nicht von der Sitzung ab), dazu `inDeciderGroup(action, sess)` und `refusal(action, sess)`.
- `read_required` nur, wenn die Gruppe passt und nur lesen fehlt (`refusal`); in Logs steht wie bisher nur Route/Status.
- Teilkasse mit lesen und bestaetigen ist eine volle Vorstandssitzung (Routen ganz offen) und entscheidet – wie vor der Änderung; „Teilkasse entscheidet nie“ gilt für die Teilkasse allein und Teilkasse+lesen (getestet). Eine Teilkasse sieht wie bisher (F3b) Stornos/Zählungen auf ihren Konten.
- Gezielt nicht ergänzt: Zurückziehen eigener Anträge ohne Leserecht hat in der Oberfläche keinen Knopf (die Seite zeigt für Personen ohne Leserecht nichts aus der Kasse); `MissingReadPage` nennt die eigene Anzahl und dass der Antrag sonst nach 7 Tagen abläuft. Der Server erlaubt das Zurückziehen weiter.
- `/api/me` ohne lesen behält `four_eyes` und `approval_notice` (Spec erlaubt sie, keine Kassendaten); Schlüssel per Test festgeschrieben.
- Bremsen von `waiting`: das Modul hat für keine `/api`-Route einen eigenen Begrenzer; `waiting` läuft durch denselben `api`-Wrapper wie alle anderen (Sitzung, Recht, gleiche Behandlung), Antwort nur Zahlen aus einer Abfrage.
- Hinweiskarte: Flag nur im Browser (`localStorage`, Schlüssel `finanzen.readNotice`), keine Serverdaten; Link „Rollen verwalten“ öffnet die Rollenverwaltung des Systems (wie im Teilkassen-Dialog).
- Titel bei 0 wartenden Anträgen: „Gerade wartet keine Freigabe auf dich“ statt „Freigaben warten auf dich“, damit der Titel nicht lügt; bei fehlgeschlagenem `waiting` der Spec-Titel mit Satz.
- Testkern: neue Person Vera (wenig Aufwand, gleiches Muster wie Ole), damit AK 6 auch per Foto belegt ist.

Hinweise für Reviewer:
- `TestDecideNeedsRead` nutzt den Store-Wrapper `actionStore` (Aktion umgeschrieben, Entscheidung ohne Wirkung): geprüft wird die Pforte; die Wirkungen bestätigen die bestehenden Aktionstests mit lesen.
- Bestehende Tests mussten Entscheidern `RightRead` geben – das ist die beabsichtigte Verschärfung.
- Settings-Karte „Wer bestätigt was“ hat einen neuen Satz (Leserecht), sonst wäre die Liste nach dem Update falsch.

## Runde 2
Status: FERTIG
Commits:
- 672d2f74 Merge main into factory/finanzen-freigabe-leserecht-knopf-6ce9
- eb3a6497 finanzen: help says own request needs the read right to withdraw
- 3a96b6f5 finanzen: second person in inbox approval_id test reads the books

Geändert:
- Merge mit main (Finanzen .70 Kennung der Storno-Freigabe, .71 F8-ii-d Quelle trennen mit Migration 0029): Konflikte nur in `docs/finanzen-verfahren.md` (Änderungsverzeichnis: .70, .71 von main, dann .72 dieses Jobs) und `modules/finanzen/README.md` (Stand-Zeile: dieser Job vor F8-ii-d und der Kleinkorrektur, beide Seiten vollständig). `module.json` mischte automatisch; Version jetzt 2026.11.72, ebenso alle Verweise dieses Jobs (Hilfe „Seit Version“, Datenschutzdoku, README-Abschnitt samt Anker `#entscheiden-braucht-leserecht-20261172`, Verfahrensdoku, Kommentare in `scripts/browsercheck`, e2e, `read-notice.ts`, `approvals.tsx`, `approval-read.test.tsx`).
- `docs/hilfe/{de,en}/finanzen-vier-augen.md`: Satz zum Zurückziehen ohne Leserecht an die Oberfläche angeglichen (im selben Punkt, weiter 50 Zeilen).
- `docs/finanzen-verfahren.md` (Abschnitt 16 **Leserecht**, **Oberfläche (2026.11.72)**, Änderungsverzeichnis) und `modules/finanzen/README.md` (Abschnitt „Entscheiden braucht Leserecht“): Server erlaubt das Zurückziehen weiter (`200 WITHDRAWN`), die Oberfläche bietet es ohne `finanzen.lesen` nicht an, der Antrag läuft nach 7 Tagen ab. Der falsche Halbsatz „ohne Zurückziehen hinge er fest“ ist raus.
- `ui.go`, `web/finanzen/src/lib/api.ts`, `types.ts`: verrutschte Doc-Kommentare wieder an `me`/`meRights`, `confirmApproval`/`waitingApprovals`, `Approval`/`Waiting`.
- `inboxdecide_test.go` (`TestInboxReverseApprovalID` von main): die bestätigende zweite Person (`sub-zweite`) bekommt `RightRead` dazu – sie hatte nur `finanzen.bestaetigen` und bekam nach dem Merge `403 read_required` (der einzige rote Test nach dem Merge). Die Tabelle des Tests bleibt unverändert: alle Sitzungen, die `GET /api/inbox/{n}` erreichen, haben `lesen` (die Route verlangt es), `lesen teilkasse` hat kein Entscheidungsrecht, Teilkasse allein `403`; die zusätzliche Lese-Bedingung in `mayDecide` ändert für diese Sitzungen also kein `approval_id`. Fake-Server: `inbox-fake.ts` nutzt schon `permissionsOf(rights).mayDecide(ACTION_REVERSE)` aus `lib/rights.ts`, das seit Runde 1 `read` verlangt – keine Änderung nötig.
- Nicht geändert: `missingRead.mine_*` (sagen nur „läuft nach 7 Tagen ab“, kein Versprechen zum Zurückziehen, passt zur neuen Hilfe); `docs/datenschutz/finanzen.md` sagt nichts zum Zurückziehen ohne Leserecht. Hilfe-Test bindet den Wortlaut nicht.

Prüfungen (Endstand 3a96b6f5):
- `./scripts/check` – grün: „✓ all checks passed“, `# skipped 0`, keine wackligen Tests aufgefallen. (Erster Lauf auf dem Merge rot nur durch `TestInboxReverseApprovalID`, s. o.)
- `./scripts/browsercheck --module finanzen` – `.cache/browsercheck/20261202T094748Z`, Exit 0, Summe 104/104 grün, 235 Tests bestanden (Abläufe und Vorjahr grün, kein „stayed busy“).
- `./scripts/browsercheck --module spenden` – `.cache/browsercheck/20261202T095835Z`, Exit 0, 48/48, 52 Tests.
- `./scripts/browsercheck --module beitraege` – `.cache/browsercheck/20261202T100042Z`, Exit 0, 56/56, 60 Tests.

Review-Punkte:
- UX 1 / Code 1 [mittel] Hilfe zum Zurückziehen: behoben (Hilfe de/en angeglichen, kein neuer Knopf; Verfahrensdoku und README nennen Server-Verhalten und dass die Oberfläche es nicht anbietet).
- Code 2 [niedrig] verrutschte Doc-Kommentare: behoben.
- UX 2, 3 [niedrig, nur genannt]: kein Änderungswunsch, unverändert.
- UX 4 [niedrig] doppelte Folge im Ausschalten-Dialog: nicht Teil dieser Änderung (Text eines anderen Features), nicht übernommen, um den Umfang zu halten; Kandidat für einen Kleinfix.
- Security, UI: OK, keine Befunde.

Hinweise für Reviewer:
- Merge-Commit enthält die Konfliktlösung und das Hochzählen auf 2026.11.72; die inhaltlichen Runde-2-Änderungen stehen in eb3a6497 und 3a96b6f5.
