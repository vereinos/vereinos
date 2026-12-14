## Runde 1
Status: FERTIG
Commits: 32a2a356 finanzen: four eyes for opening and closing a cash box (F4d-viii) · a59046d9 e2e: cash box approval flow under the lock of last year

**Migration beim Merge in 0021 umbenennen:** Im Worktree liegt sie als `modules/finanzen/internal/store/migrations/0020_approvals_cash_box.sql`, weil `store.migrate` lückenlose Nummern verlangt („out of sequence“) und 0020 (F8-ii) hier fehlt. Beim Merge nach F8-ii in `0021_approvals_cash_box.sql` umbenennen; der Inhalt hängt nicht von der Nummer ab. `TestMigrateToApprovalsCashBox` findet die Migration über den Dateinamen `*_approvals_cash_box.sql`. README und Verfahrensdoku nennen schon 0021. Bringt F8-ii neue Tabellen mit, die ältere Rückbau-Tests droppen müssen (`undoApprovals`), ist das Sache von F8-ii; diese Migration legt keine neue Tabelle an.

Geändert:
- `store/migrations/0020_approvals_cash_box.sql` (neu, wird 0021): baut `approvals` wie 0018 um; neue Aktionen `OPEN_CASH_BOX` (`object_id` = Kürzel nach dem CHECK von `accounts.code`, = `$.code`) und `CLOSE_CASH_BOX` (`object_id` 36 Zeichen, = `$.account_id`); alle anderen CHECKs, Indizes und Trigger wörtlich.
- `store/festkasse.go`: `OpenFestkasse`/`CloseCashBox` lesen `four_eyes` in ihrer Transaktion → `ErrFourEyes`; Wirkung herausgezogen in `openFestkasse(tx)` und `closeCashBox(tx)`, Prüfung in `checkClosing(tx)`; neu `RequestOpenFestkasse` (Probelauf in `SAVEPOINT dry_run`, zurückgerollt), `RequestCloseCashBox` (Prüffunktion), Payload-Structs mit fester Feldfolge, `ErrCashBoxChanged`, `cashBoxState` (Prüfwert).
- `store/approvals.go`: Aktionskonstanten, zwei Zweige in `ConfirmApproval` (Close vergleicht zuerst den Prüfwert), Feld `cash_box` (Kürzel der Kasse) in `Approval`; `withAccounts` liefert Konten weiter nur für REVERSE.
- `api/festkasse.go`: beide Routen antworten bei `ErrFourEyes` `202 {"approval","notified"}` (Helfer `requested`).
- `api/approvals.go`: `mayDecide` prüft jetzt Gruppen („alle Rechte einer Gruppe“); neue Aktionen: `bestaetigen` oder `einrichten`+`buchen`.
- `api/server.go`: zwei Interface-Zeilen, eine Fehlerzeile `409 cash_box_changed`.
- `api/records.go`: `/vos/records` nennt die neuen Inhalte, Empfänger und den dauerhaften Nachweis.
- `approvalnotice/approvalnotice.go`: Texte de/en je neuer Aktion nur mit dem Kürzel (Regex wie `accounts.code`, sonst allgemeiner Text).
- `api/testdata/may_decide.json`: 16 neue Fälle, gelesen von Go und `rights.test.ts`.
- Tests: `store/cashboxapproval_test.go`, `api/cashboxapproval_test.go` (neu), `store/store_test.go` (TestSchema), `api/approvalnotify_test.go` (Marker-Test um beide Aktionen), `approvalnotice_test.go`.
- Oberfläche: `festkasse-dialog.tsx`, `close-box-dialog.tsx` (Hinweis, „… beantragen“, 202 → Wartemeldung mit `{{notice}}`), `close-box.tsx`, `pages/accounts.tsx`, `pages/ledger.tsx`, `pages/count.tsx` (Meldung mit Link „Zu den Freigaben“, keine neue/deaktivierte Kasse), `pages/approvals.tsx` (zwei Karten, Dialog mit denselben Angaben), `lib/rights.ts`, `lib/errors.ts`, `lib/api.ts`, `types.ts`, `four-eyes-card.tsx` (Zeile „Festkasse öffnen oder schließen“ in „Wer bestätigt was“), `locales/de.json`, `locales/en.json`.
- UI-Tests: `festkasse-approval.test.tsx` (neu), `approvals.test.tsx` (geänderte Texte), `test/fake-server.ts` (Vier-Augen für beide Routen, `addCount`).
- E2E: `web/e2e/flows/finanzen-vorjahr/freigaben.spec.ts` Ablauf „Festkasse mit Freigabe“.
- Doku: `docs/finanzen-verfahren.md` (Abschnitt 11, 16 mit Aktionen-/Routentabelle, Oberfläche, „Später“ ohne F4d-viii, Änderungsverzeichnis), `docs/datenschutz/finanzen.md`, Hilfe `finanzen-freigaben.md`, `finanzen-festkasse.md` (neuer Abschnitt `#vier-augen`), `finanzen-einrichten.md` (je de/en, alle ≤ 60 Zeilen), `modules/finanzen/README.md`, `module.json` 2026.11.55 (nur Version).

Prüfungen: `./scripts/check` auf a59046d9 – grün („✓ all checks passed“, `# skipped 0`). `./scripts/browsercheck --module finanzen` – Exit 0, 92/92 grün, Bericht `.cache/browsercheck/20261201T082843Z`. Der erste Lauf (20261201T081933Z) war rot: (1) erwartete `409` beim Bestätigen stand als Konsolenbefund → jetzt `vos.expectAnswer`; (2) „Abschluss bereit“ und „Übertragskorrektur vormerken Y-1“ (desktop) trafen auf den eingeschalteten Schalter meines Ablaufs → der Ablauf nimmt jetzt zuerst die Sperre `finanzen-vorjahr-y1`, dann `FOUR_EYES` (wie „Abschluss mit Freigabe“).

Fotos (relativ zu WT, unter `.cache/browsercheck/20261201T082843Z/vorjahr/screenshots/finanzen-vorjahr/freigaben/<projekt>/festkasse-mit-freigabe/`, Projekte `mobile-hell`, `mobile-dunkel`, `desktop-hell`, `desktop-dunkel`):
- Festkasse-Dialog mit Hinweis und „Öffnen beantragen“: `01-festkasse-offnen-mit-vier-augen.png` (mobil hell/dunkel; bei 360 px auf den Knopf gescrollt, der Hinweis steht darüber), Meldung danach `02-festkasse-offnen-beantragt.png`
- Schließen-Dialog mit „Schließen beantragen“: `05-kasse-schliessen-mit-vier-augen.png`
- Karten auf „Freigaben“: eigener Antrag `03-freigaben-eigenes-offnen-einer-festkasse.png`; fremder Antrag mit Bestätigen `04-freigaben-festkasse-offnen.png` und `06-freigaben-kasse-schliessen.png`
- Fehler `cash_box_changed`: `07-freigaben-kasse-hat-sich-geandert.png`

Review-Punkte: – (Runde 1)

Entscheidungen (nachträglich prüfen), aus der Spec übernommen:
1. Aktionsnamen `OPEN_CASH_BOX`/`CLOSE_CASH_BOX`; Schließen gilt für jede aktive Barkasse.
2. Bezug beim Öffnen ist das Kürzel; zwischenzeitlich direkt vergebenes Kürzel → Bestätigung scheitert an `code_exists`.
3. Prüfwert nur beim Schließen (`count_id` + `amount_cents`, `409 cash_box_changed`); beim Öffnen prüft die Umbuchung bei der Bestätigung alles neu.
4. Bestätigen: `finanzen.bestaetigen` **oder** `finanzen.einrichten` **und** `finanzen.buchen`; `buchen` allein nicht; Teilkasse nie. Server (`mayDecide`) und `lib/rights.ts` erfüllen dieselbe Tabelle `may_decide.json`.
5. Notausgang wie F4d-ii (Variante a): zweites Konto mit `finanzen.bestaetigen`, Verfall nach 7 Tagen; Hilfe sagt es.
6. Buchen/Zählen während eines offenen Schließ-Antrags bleibt möglich und macht ihn ungültig (`count_stale`/`cash_box_changed`); Oberfläche rät „Antrag zurückziehen, neu zählen, neu beantragen“.
7. Migration nötig, weil SQLite den CHECK nicht ändern kann; berührt 0020 (F8-ii) nicht.

Eigene kleine Entscheidungen:
- Fehlertexte nicht im Kontext `approval` (der ist storno-spezifisch formuliert, z. B. `cash_negative_approval` „Das Storno …“), sondern in den Unterkontexten `approvalOpenBox`/`approvalCloseBox`; sie fallen wie `approvalOff`/`approvalClose` für alle übrigen Codes auf `approval` zurück. Alle von der Spec genannten Codes haben dort eigene Texte, keiner nennt „Storno“ (Test).
- `Approval` trägt zusätzlich `cash_box` (Kürzel), weil Benachrichtigung und Karte beim Schließen sonst nur die Konto-ID hätten; gelesen aus `accounts.code` (Daten des Vereins).
- `approval_pending` bekommt eigene Texte in den Dialogen (Kontexte `festkasse`, `close`).
- Die Karte „Wer bestätigt was“ unter Einrichten und die Einrichten-Hilfe nennen die neue Zeile, damit Hilfe und Code übereinstimmen.

Wettläufe (Tests in `store/cashboxapproval_test.go`): Bestätigen gegen Zurückziehen und zwei Bestätigungen parallel (genau eine wirkt, die andere `approval_closed`), Ablauf 7 Tage, neue Zählung/anderer Bestand → `cash_box_changed`, Buchung an späterem Tag bzw. sich aufhebende Buchungen → `count_stale`, Zielkasse später gezählt → `target_counted`, Kürzel zwischendurch vergeben → `code_exists`, Quelle zu knapp → `cash_negative`; jeweils Zustand unverändert und Freigabe PENDING. Probelauf verbraucht keine Belegnummer (nächste Buchung der Bank ist `B-2026-0001`).

Hinweise für Reviewer:
- Probelauf per `SAVEPOINT dry_run`/`ROLLBACK TO`/`RELEASE` in der Antragstransaktion (`dryRun` in `festkasse.go`); alle Zähler (Belegnummern, Kette, Prüfprotokoll) liegen in der Datenbank, nichts im Speicher.
- `CloseCashBox` validiert Tag/Ziel jetzt in `checkClosing` innerhalb der Transaktion statt davor; Fehler und Reihenfolge der bestehenden Tests unverändert.
- Merge-Konflikte erwartet in README (Kopfzeile Version), `module.json`, Änderungsverzeichnis, `server.go` (Interface), `locales/*.json` gegen F8-ii/F6-iii; alles lokal gehalten.
- Bestehende, nicht von mir eingeführte Unschärfe: „Freigaben mit zweiter Person“ schaltet Vier-Augen ohne die Sperre `finanzen-vorjahr-y1` ein und könnte theoretisch ebenso mit „Abschluss bereit“ kollidieren; in beiden Läufen nicht aufgetreten, nicht geändert.

## Runde 2
Status: FERTIG
Commits:
- 40b40a42 Merge branch 'main' into factory/finanzen-f4d-viii-festkasse-80c2 (F8-ii; Migration umbenannt in `0021_approvals_cash_box.sql`, Inhalt unverändert)
- 530189bf finanzen: check every race pass of cash box approvals
- a54d76b2 finanzen: address the deciding person, close dialog texts, help
- 8a7895fa e2e: dialog start photo, lock order of the older approvals flow
Geändert:
- Merge: `module.json` bleibt 2026.11.55; README-Kopfzeile F4d-viii vor F8-ii, beide Einträge vollständig; Änderungsverzeichnis Verfahrensdoku .53 (F8-ii) vor .55 (F4d-viii). 0019/0020 von main fassen `approvals` nicht an (kein Trigger, keine Abfrage in den Migrationen), der Umbau in 0021 kollidiert also nicht; Store- und Migrationstests nach der Umbenennung grün.
- `store/cashboxapproval_test.go`: Wettlauf als `raceCashBoxApproval`, je Durchgang frische Datenbank (frisches Kürzel F9, frische Kasse F1), Startsignal per Kanal, 3 Runden je Aktion × (Zurückziehen | zweite Bestätigung); je Durchgang: genau ein Sieger, Endzustand passt zum Sieger, CONFIRMED → genau eine Wirkung, WITHDRAWN → keine. Kein `return` mehr.
- `store/approvals.go`: Kommentar, warum `cashBoxState` vor `checkClosing` läuft.
- `locales/{de,en}.json`: `*_approvalCloseBox` (`cash_box_changed`, `not_counted`, `count_stale`, `count_new_year`, `target_counted`, dazu `year_closed`, `invalid`) und `invalid_approvalOpenBox` sprechen die zweite Person an („Lehne den Antrag ab oder bitte die beantragende Person, ihn zurückzuziehen, neu zu zählen und neu zu beantragen.“); der allgemeine `cash_box_changed` ebenso. Eigene Karte (`mineText`) und Wartemeldung behalten den Rat an die beantragende Person. `closeBox.fourEyes` gekürzt (8 statt 11 Zeilen bei 360 px) mit „Wird vorher auf ihr gebucht oder neu gezählt, gilt der Antrag nicht mehr.“; neue `closeBox.text*Approval` („Nach der Bestätigung wird …“). Karte Öffnen: „eine neue Barkasse, in der am Ende nur gezählt wird“ (Wortlaut wie Dialogeinleitung).
- `close-box-dialog.tsx`: bei Vier-Augen Texte nach der Bestätigung, Knopf „Schließen beantragen“ `tone="default"`; sofortiges Schließen bleibt destructive.
- `pages/approvals.tsx`: „Name der Kasse“ als `Row` (mit `wrap`) wie die übrigen Zeilen.
- Tests: `festkasse-approval.test.tsx` (neuer Text, nicht rot, Hinweis), `festkasse.test.tsx` (ohne Vier-Augen rot).
- Hilfe `finanzen-festkasse.md#vier-augen` (de+en, 42 Zeilen): Aufzählung zwei Personen / vor Ort mit eigenem Gerät, Antrag vor dem Fest / zweite Person fehlt → Administration im Kern, Link auf `finanzen-freigaben#eine-person` / bis zur Bestätigung mit Adressaten / noch nicht geschützt: Konten direkt anlegen oder deaktivieren (eigener Schritt, ohne Termin). `finanzen-freigaben.md` (48 Zeilen): Rat mit Adressat.
- README (Festkasse-API) und Verfahrensdoku Abschnitt 16: „Bekannte Grenze (F4d-viii)“ zu `POST /api/accounts` und `PATCH … active:false` (F4d-vi im Backlog).
- E2E `freigaben.spec.ts`: neues Foto Dialoganfang (scrollTop 0, Hinweis `toBeInViewport`); Einrückung `closeIt`; „Freigaben mit zweiter Person“ nimmt jetzt `finanzen-vorjahr-y1`, dann `FOUR_EYES`. Zeitlimits unverändert, kein `route.fetch`.
Prüfungen: ./scripts/check – grün („✓ all checks passed“, `# skipped 0`) auf dem committeten Stand; ./scripts/browsercheck --module finanzen – Exit 0, 92/92, 195 Tests (`.cache/browsercheck/20261201T085048Z`).
Fotos (relativ zu WT, Ordner `.cache/browsercheck/20261201T085048Z/vorjahr/screenshots/finanzen-vorjahr/freigaben/<mobile-hell|mobile-dunkel>/festkasse-mit-freigabe/`):
- Dialoganfang Öffnen: `01-festkasse-offnen-anfang-mit-vier-augen.png` (Hinweis bei 360 px vollständig und lesbar, keine Änderung nötig)
- Schließen-Dialog: `06-kasse-schliessen-mit-vier-augen.png`
- Fehler `cash_box_changed`: `08-freigaben-kasse-hat-sich-geandert.png`
(Die übrigen Fotos des Ablaufs sind um eins weitergezählt.)
Review-Punkte:
- Code 1 (mittel, Wettlauf): behoben. Code 2 (Einrückung): behoben. Code 3 (Kommentar Reihenfolge): behoben. Ältere Sperrreihenfolge „Freigaben mit zweiter Person“: behoben.
- UI 1 (mittel, Foto Dialoganfang): behoben. UI 2 (Hinweis kürzen): behoben. UI 3 (Knopf rot): behoben. UI 5 (Namenszeile): behoben.
- UX 1 (mittel, Adressat der Fehlertexte, Hilfe): behoben. UX 2 (Präsens, Ungültig-Hinweis vorab, Knopf): behoben. UX 5 (Ladenkasse, Namenszeile): behoben. UX 6 (Hilfe Festtag): behoben. UX 3 (Hinweis vor den Knöpfen): nicht übernommen – der Knopf heißt „Öffnen beantragen“, der Hinweis steht am Dialoganfang gut lesbar (neues Foto); eine Wiederholung verlängerte den ohnehin langen Dialog. UX 4 (wer bestätigen darf in der Wartemeldung): siehe „Offen für später“.
- Security 1 (Konten direkt anlegen/deaktivieren): als ehrliche Grenze in Hilfe, README und Verfahrensdoku; Umsetzung bleibt F4d-vi. Security 2: siehe „Offen für später“.
Offen für später:
- Beim Bestätigen prüfen, ob die anfragende Person ihre Rechte (`einrichten` + `buchen`) noch hat; offene Anträge bei Rechteentzug zurückziehen (Security 2, gilt auch für REVERSE/CLOSE_YEAR).
- Wer bestätigen darf, auch in der Wartemeldung nach dem Antrag nennen (UX 4).
Hinweise für Reviewer: F6-iii (2026.11.54) wird vor diesem Job erwartet – dann erneut kleiner Textkonflikt in `module.json`, README-Kopfzeile und Änderungsverzeichnis. Die Migrationsumbenennung steckt im Merge-Commit.

## Merge mit main (2)
Status: FERTIG
Commits: 9e6fd022 Merge branch 'main' into factory/finanzen-f4d-viii-festkasse-80c2
Geändert: `modules/finanzen/module.json` – Version bleibt 2026.11.55 (main: .54 ohne Migration, hier Migration 0021); `docs/finanzen-verfahren.md` – Änderungsverzeichnis .53 (F8-ii), .54 (F6-iii), .55 (F4d-viii) in dieser Reihenfolge; `modules/finanzen/README.md` – Stand 2026.11.55 mit F4d-viii vor F6-iii vor F8-ii, Routenliste: `/reserves` in der Fassung von main (Verlauf, Kennzeichen, CSV), neue Zeile `/reserves/<id>` von main, danach `/approvals` in der Fassung dieses Branches (Karten `OPEN_CASH_BOX`/`CLOSE_CASH_BOX`).
Ohne Textkonflikt geprüft: Locales de/en gültiges JSON, ohne doppelte Schlüssel, je 1646 Schlüssel und deckungsgleich; Hilfe-Test enthält `finanzen-ruecklagen-verlauf`; Routen-, `/vos/records`- und Hilfe-Tests laufen in `./scripts/check` grün mit.
Prüfungen: ./scripts/check – grün („✓ all checks passed“, `# skipped 0`); ./scripts/browsercheck --module finanzen – Exit 0 (Abläufe grün 138 s, Vorjahr grün 228 s, Bericht .cache/browsercheck/20261201T090740Z), beides auf dem committeten Merge-Stand.
Review-Punkte: keine; fachlich nichts geändert.
Hinweise für Reviewer: kein fremder Test an einem Zeitlimit gescheitert, keine Wiederholung nötig.
