## Runde 1
Status: FERTIG
Commits: cb020695 finanzen: four eyes for changes of an account (F4d-vi) (auf main 4e47e04f gemergt, Merge-Commit davor im Branch)

**Beim Merge in 0023 umbenennen:** Die Migration heißt im Worktree vorläufig `modules/finanzen/internal/store/migrations/0022_approvals_account_change.sql`, weil 0022 F8-iii gehört und hier fehlt (der Runner verlangt lückenlose Nummern). Beim Merge nach F8-iii in `0023_approvals_account_change.sql` umbenennen. Der Migrationstest findet sie über `*_approvals_account_change.sql`, kein Test hängt an der Nummer. README und Verfahrensdoku nennen schon 0023.

Geändert:
- `store/migrations/0022_approvals_account_change.sql`: Umbau `approvals` wie 0021 (Spalten, Indizes, Trigger wörtlich), neue Aktion `ACCOUNT_CHANGE` (object_id nach CHECK von `accounts.code`, `$.code IS object_id`, `$.field` Text aus der Liste).
- `store/accountchange.go` (neu): `ActionAccountChange`, Felder, `ErrAccountChanged`, Payload mit fester Feldfolge, `RequestCreateAccount`/`RequestPatchAccount`/`RequestSubCash`/`RequestOpening` (gemeinsam `requestAccountChange`: Probelauf im SAVEPOINT über `dryRun`, dann `insertApproval`), `applyAccountChange` (Prüfwert, dann Wirkung ohne Schalter), `accountBalance` (Endbestand im jüngsten Geschäftsjahr), `Approval.AccountChange()`.
- `store/accounts.go`, `store/subcash.go`: Tx-Funktionen `patchAccount`/`setOpening`/`setSubCash` herausgezogen; die öffentlichen Wege lesen `four_eyes` in ihrer Transaktion und liefern `ErrFourEyes` (CreateAccount nach Validierung, die übrigen nach allen Prüfungen und nur bei wirksamer Änderung); `gatedPatch` für gemischten PATCH.
- `store/settings.go`: Helfer `refuseFourEyes`. `store/approvals.go`: Zweig `ACCOUNT_CHANGE` in `ConfirmApproval`.
- `api/handlers.go`, `api/scope.go`: die vier Routen antworten bei `ErrFourEyes` über `requested` mit 202; `putSubCash` holt die Rollennamen beim Kern (`roleNames`); nach bestätigter SUB_CASH geht `finanzen.scope` (`notifyScopeOf` in `confirmApproval`).
- `api/approvals.go`, `api/testdata/may_decide.json`: `mayDecide` ACCOUNT_CHANGE = `bestaetigen` oder `einrichten`. `api/server.go`: `409 account_changed`, Store-Interface. `api/records.go`: Inhalt, Zweck, Empfänger inkl. Rollennamen.
- `approvalnotice`: Text nur mit Kürzel („Eine Änderung am Konto K2 wartet …“).
- Tests: `store/accountchange_test.go` (Migration mit allen alten Aktionen in allen Zuständen, Tabellentest aller Store-Wege mit/ohne Schalter, je Feld Antrag/Prüfwert/Bestätigung, gemischter PATCH, Ablauf/Rücknahme/Ablehnung, Wettlauf `raceAccountChange` je Durchgang mit Invariante); `api/accountchange_test.go` (Tabellentest JEDER schreibenden Route auf Konten inkl. Festkasse öffnen/schließen, mit und ohne Vier-Augen; Rechte/Sichtbarkeit/Teilkasse; Benachrichtigung; Logs; export/erase/records); bestehende Tests angepasst, wo sie mit eingeschaltetem Schalter Konten direkt änderten (`withoutFourEyes`, daily: Schalter erst am Ende), `TestSchema`.
- Oberfläche: `components/four-eyes-hint.tsx` (neu), `account-dialog.tsx` (Hinweis, „Anlegen/Kassenart/Deaktivieren beantragen“, freie Felder zuerst, Bestand und Rat „Kasse schließen“ im Deaktivieren-Dialog, nicht rot), `opening-dialog.tsx`, `sub-cash-dialog.tsx`, `pages/accounts.tsx` und `pages/setup.tsx` (Wartemeldung mit Link), `pages/approvals.tsx` (Karte „Konto {code}: {Feld}“ mit „vorher → nachher“), `lib/errors.ts` (Kontext `approvalAccount`, `account`), `lib/rights.ts`, `four-eyes-card.tsx` (Zeile „Kontoänderungen“), `types.ts`, `lib/api.ts`, Fake-Server, Locales (neuer Block `accountChange`, Fehlertexte unter `error.code.*_approvalAccount`), Test `account-change.test.tsx`.
- E2E `flows/finanzen-vorjahr/freigaben.spec.ts`: Test „Kontoänderungen mit Freigabe“ (Sperren `finanzen-vorjahr-y1`, dann `FOUR_EYES`; `pageFetch`; gewollte 409 über `vos.expectAnswer`).
- Doku: `docs/finanzen-verfahren.md` Abschnitt 16 (Feldtabelle, Aktion, Routen, Oberfläche, Änderungsverzeichnis; „Bekannte Grenze“ ersetzt), `docs/datenschutz/finanzen.md`, Hilfe `finanzen-freigaben`/`-einrichten`/`-festkasse` de+en (ehrliche Liste unter `finanzen-freigaben#umfang`, „Noch nicht geschützt“ ersetzt, „Administration im Kern“ umformuliert; alle Seiten ≤ 60 Zeilen), README, `module.json` 2026.11.57.

Prüfungen: `./scripts/check` auf dem committeten Stand – grün („✓ all checks passed“, `# skipped 0`). `./scripts/browsercheck --module finanzen` – Exit 0 (92/92 grün, Bericht `.cache/browsercheck/20261201T094448Z`).

Fotos (relativ zu WT, je `mobile-hell` und `mobile-dunkel`):
- `.cache/browsercheck/20261201T094448Z/vorjahr/screenshots/finanzen-vorjahr/freigaben/{mobile-hell,mobile-dunkel}/kontoanderungen-mit-freigabe/05-konto-anlegen-mit-vier-augen.png` – Konto anlegen, Dialoganfang mit Hinweis
- `…/01-deaktivieren-beantragen.png` – Deaktivieren beantragen (Hinweis direkt unter dem Titel, Bestand, Knopf nicht rot)
- `…/03-freigaben-kontoanderung-einer-anderen-person.png` – Karte fremder Antrag („ja → nein“, Bestand)
- `…/02-freigaben-eigene-kontoanderung.png` – Karte eigener Antrag („ja → nein“, Zurückziehen)
- `…/04-freigaben-konto-hat-sich-geandert.png` – Fehler `account_changed`

Entscheidungen (nachträglich prüfen) – wie vorgegeben umgesetzt:
1. Freigabepflichtig bei eingeschaltetem Vier-Augen: Konto anlegen (jede Art), Deaktivieren (immer, jeder Bestand), Kassenart, Teilkassen-Zuordnung, Anfangsbestand von Hand. Frei: Reaktivieren, Name, `default_area`, `iban_last4`. `code`/`kind` unverändert unveränderlich; Festkasse bleibt OPEN_CASH_BOX/CLOSE_CASH_BOX.
2. Eine Aktion `ACCOUNT_CHANGE`, `object_id` = Kürzel, je Konto höchstens ein offener Antrag (`409 approval_pending`).
3. Payload `{"action","code","account_id","field","year","before","after","balance_cents"}`, ungenutzt `null`; SUB_CASH mit Rollen `{role_id,name}` (Namen vom Kern beim Antrag).
4. Prüfwert `before` (ACTIVE zusätzlich `balance_cents`), sonst `409 account_changed`, Freigabe bleibt PENDING.
5. Bestätigen `bestaetigen` oder `einrichten`; Teilkasse sieht ACCOUNT_CHANGE nie.
6. Gemischter PATCH → `400 invalid` (Store: Feld `patch`); Oberfläche schickt freie Felder zuerst. Änderung ohne Wirkung bleibt ohne Antrag.
7. Deaktivieren mit Bestand erlaubt; Dialog und Karte zeigen den Bestand, Rat „Kasse schließen“ (Karte nur bei Barkasse).
8. Rollen werden beim Bestätigen nicht erneut beim Kern geprüft.
9. Nach bestätigter SUB_CASH geht `finanzen.scope` wie bisher.
10. Migration vorläufig 0022 → beim Merge 0023; finanzen 2026.11.57.

Review-Punkte: – (Runde 1)

Hinweise für Reviewer:
- Statt einer Funktion `RequestAccountChange(field, …)` gibt es vier typisierte `Request*`-Methoden über einen gemeinsamen `requestAccountChange`; Probelauf und Bestätigung nutzen dieselbe `applyAccountChange` (Prüfwert + Wirkung).
- Die API nennt bei `400 invalid` wie überall kein Feld; „Feld `patch`“ steht im Store-Fehler (`invalid("patch")`) und ist im Store-Test geprüft.
- Läuft zwischen sofortigem Weg (`ErrFourEyes`) und Antrag eine fremde Änderung, so dass nichts mehr zu beantragen ist, antwortet der Antrag `409 account_changed`.
- `mayDecide` mit `teilkasse` + `einrichten` ist wie bei FOUR_EYES_OFF `true` (die Sitzung hat `einrichten`); eine reine Teilkasse sieht und entscheidet nie.
- Überschneidung mit F8-iii klein gehalten: neue Texte im eigenen Block `accountChange` bzw. `error.code.*`, keine Änderung an `app.tsx`, `lib/nav.ts`, `inbox.*`, `internal/inbox`; README/`module.json` nur Stand-Zeile und Version.
- Neue kleine Sichtbarkeit: Rollennamen einer Teilkasse für `bestaetigen` (in `/vos/records` und `docs/datenschutz/finanzen.md` beschrieben); Benachrichtigung nur mit Kürzel, Logs ohne Payload (Test).

## Merge mit main
Merge-Commit 2e2f192b (main 45ba2ae1, F6-iv, finanzen 2026.11.56). Konflikte nur textlich: `modules/finanzen/module.json` (Version → **2026.11.58**; .57 gehört F8-iii), README Stand-Zeile (F4d-vi mit 2026.11.58) und Seitenliste (Zeilen von F6-iv übernommen: „nach Prüfung eingetragen“, Knopf „Bewegungen als CSV“; Zeile `/approvals` aus F4d-vi), Änderungsverzeichnis in `docs/finanzen-verfahren.md` (Zeile F6-iv 2026.11.56, danach F4d-vi 2026.11.58). main hat noch keine `0022_*`: Migration bleibt vorläufig `0022_approvals_account_change.sql` – **beim Merge in 0023 umbenennen** (README und Verfahrensdoku nennen schon 0023, kein Test hängt an der Nummer). `./scripts/check` danach im Lauf unten grün.

## Runde 2
Status: FERTIG
Commits: 2e2f192b Merge branch 'main' into factory/finanzen-f4d-vi-konten-32ee · 6eae8849 finanzen: four eyes for reactivating an account (F4d-vi round 2)
Geändert:
- `store/accounts.go`: `gatedPatch` zählt jede Änderung von `active` (auch `false → true`) als `ACTIVE`; Reaktivieren mit Kassenart oder freiem Feld ist damit `invalid("patch")`.
- `store/accountchange.go`: `RequestPatchAccount` schreibt vorher/nachher in der Richtung der Änderung; neues Payload-Feld `open_balances` (Endbestand je **offenem** Geschäftsjahr, nur bei `ACTIVE`, sonst `null`) neben `balance_cents` (jüngstes Jahr, für Dialog/Karte); `applyAccountChange` prüft `a.Active == before` und beide Bestandsangaben, `balancesOf`/`yearEndBalance` ersetzen `accountBalance`; Formprüfung erzwingt `open_balances` genau bei `ACTIVE`.
- `store/accountchange_test.go`: Tabelle aller Store-Wege um Reaktivieren (Barkasse, offene Ladenkasse, Girokonto) und „inaktiv an inaktivem Konto“ (ohne Wirkung) ergänzt (Feld `prep`); `TestAccountChangeMixed` mit drei Reaktivieren-Fällen; `TestApprovalDeactivate` mit zwei offenen Jahren (unverändert → wirkt; Buchung im älteren offenen Jahr → `ErrAccountChanged`, Freigabe bleibt PENDING); neu `TestApprovalReactivate` (Festkasse geschlossen, Antrag, Umbuchung bleibt `ErrAccountInactive`, Bestätigung reaktiviert mit alter Kassenart im Namen der anfragenden Person; anderes Reaktivieren dazwischen → `ErrAccountChanged`). `approvals_test.go`: `withoutFourEyes` stellt den vorigen Schalterwert wieder her (nötig für die Vorbereitung bei Schalter aus).
- `api/accountchange_test.go`: Routentabelle: Reaktivieren (offene Ladenkasse, Girokonto) → 202 `ACTIVE`, „Reaktivieren + Kassenart“ und „Reaktivieren + Name“ → 400, „inaktiv an inaktivem Konto“ ohne Wirkung; neu `TestReactivateClosedCashBox` (genau der Ablauf aus dem Review: Festkasse mit Freigabe geschlossen → `PATCH {"active":true}` 202 mit Freigabe, Konto inaktiv, `POST /api/entries` Umbuchung → `409 account_inactive`, zweiter Antrag `approval_pending`, eigene Bestätigung `same_person`, Bestätigung durch zweite Person reaktiviert mit `OPEN_TILL`).
- `approvalnotice`: Text der Kontoänderung „…, die Bestätigen oder Einrichten darf.“ / „… who may confirm or set up.“ (Recht, keine Person), Tests.
- `api/records.go`, `docs/datenschutz/finanzen.md`: Reaktivieren und die Bestände je offenem Jahr genannt; Text der Benachrichtigung.
- Oberfläche: `four-eyes-hint.tsx` (auf `secondary-container`, damit der Kasten im Dialog absetzt; bei 360 px schmalere Symbolspalte `gap-2 px-3`); `confirm-dialog.tsx` neues Prop `lead` (zwischen Titel und Text); `account-dialog.tsx` Deaktivieren **und** Reaktivieren mit `FourEyesHint` als `lead`, „Aktivieren beantragen“, Titel „Wieder aktivieren von {code} beantragen?“, Wartemeldung `requested.REACTIVATE`; zweistufiges Senden: scheitert nur der Antrag, merkt sich der Dialog das gespeicherte Konto (`saved`), zeigt „Name, Bereich und IBAN-Ziffern von {code} sind gespeichert. Nur die Kassenart ist nicht beantragt – den Grund siehst du unten.“ über dem Fehler und rechnet weiter vom gespeicherten Stand (Knopf dann „Kassenart beantragen“, erneutes Senden schickt nur `cash_mode`); `pages/approvals.tsx` Karte „Konto {code}: Wieder aktivieren“ mit „Aktiv nein → ja“ und eigenem „Bestätigt wird“-Text, Rat „Kasse schließen“ nur beim Deaktivieren; `pages/setup.tsx` Satz `accountChange.setupGoOn` unter der Wartemeldung im Schritt Konten; `types.ts`, Fake-Server (beide Richtungen, `open_balances`).
- Locales de+en: `requested.*` mit „…, die Bestätigen oder Einrichten darf“; neue Schlüssel `hint.reactivate`, `request.reactivate`, `reactivateTitle`, `requested.REACTIVATE`, `card.field/what.REACTIVATE`, `savedNotRequested`, `setupGoOn`; `request.saveAndRequest` gekürzt auf „Speichern, Kassenart beantragen“; Einleitung Freigaben (`approvals.subtitle`) und `approvals.off`, `fourEyesOff.what/confirmText`, `settings.fourEyes.offDone` nennen Kontoänderungen; `settings.fourEyes.onText` empfiehlt, erst Konten und Anfangsbestände einzurichten (keine Sperre).
- vitest `account-change.test.tsx`: Hinweis im Deaktivieren-Dialog als `FourEyesHint` direkt unter dem Titel; neu „Aktivieren beantragen“; neu Fehler im zweiten Schritt (`approval_pending`, Text, gespeicherter Stand, Folgesenden nur `cash_mode`); Assistent: Satz zum Weitermachen und **„Weiter“ führt bei offenem Antrag zu Schritt 3** (keine Sackgasse; „Weiter“ blockiert nie, `go(step + 1)` hängt an keinem Antrag); Karte Reaktivieren. `approvals.test.tsx`: geänderter Text.
- Hilfe: `finanzen-freigaben` (de/en, je 58 Zeilen) in kurze Aufzählungen (Beantragen, Entscheiden), Tipp zur Reihenfolge; neue Seite `finanzen-vier-augen` (de/en, 24 Zeilen) „Was steht unter Vier-Augen?“ mit `#umfang` (sechs Kontoänderungen als Unterliste, Reaktivieren auch einer geschlossenen Kasse), `#reihenfolge` (erst einrichten, dann einschalten; Assistent geht weiter) und `#eine-person` (verschoben); Links in `finanzen-einrichten` und `finanzen-festkasse` umgestellt; `finanzen-einrichten#vier-augen` Reihenfolge und Reaktivieren; `finanzen-festkasse#vier-augen` „auch eine geschlossene Kasse wieder zu aktivieren“; `hilfe_test.go` Seitenliste.
- Doku: Verfahrensdoku Abschnitt 16 (Kurzfassung „sechs Kontoänderungen“, Tabellenzeile `active: false → true` = Freigabe, Satz „Lücke … ist geschlossen“ und Reaktivieren-Satz so gefasst, wie der Code wirkt, `open_balances`, gemischter PATCH, Änderungsverzeichnis); README (Stand, Tabelle, Inhalt, Nachricht).
- E2E `freigaben.spec.ts`: im bestehenden Test zusätzlich Foto „Konto anlegen mit Vier-Augen, Knöpfe“; neuer Test „Kontodialoge mit Vier-Augen“ (Sperren wie gehabt `finanzen-vorjahr-y1`, dann `FOUR_EYES`; Konten über die API vor dem Einschalten; jeder Dialog Anfang mit Hinweis + Ende mit Knöpfen, dann Abbrechen; Reaktivieren wird beantragt, Karte fotografiert, `fourEyesOff` zieht zurück). Zeitlimit 240 s wie die Nachbartests, kein `route.fetch`.

Prüfungen: `./scripts/check` auf 6eae8849 – grün („✓ all checks passed“, `# skipped 0`). `./scripts/browsercheck --module finanzen` – Exit 0, 92/92 grün, 203 Tests bestanden (Bericht `.cache/browsercheck/20261201T101900Z`). Keine fremden Zeitlimit-Fehler. Im ersten Lauf von `check` scheiterte nur mein eigener alter Text-Test in `approvals.test.tsx` (angepasst).

Fotos (relativ zu WT, je `mobile-hell` und `mobile-dunkel`, ebenso `desktop-hell`/`desktop-dunkel`), Ordner `.cache/browsercheck/20261201T101900Z/vorjahr/screenshots/finanzen-vorjahr/freigaben/<projekt>/`:
- `kontodialoge-mit-vier-augen/01-kassenart-beantragen-anfang.png`, `02-kassenart-beantragen-knopfe.png` (Knopf „Speichern, Kassenart beantragen“ einzeilig bei 360 px)
- `kontodialoge-mit-vier-augen/03-anfangsbestand-beantragen-anfang.png`, `04-anfangsbestand-beantragen-knopfe.png`
- `kontodialoge-mit-vier-augen/05-rollen-zuordnen-beantragen-anfang.png`, `06-rollen-zuordnen-beantragen-knopfe.png`
- `kontodialoge-mit-vier-augen/07-deaktivieren-beantragen-anfang.png`, `08-deaktivieren-beantragen-knopfe.png`
- `kontodialoge-mit-vier-augen/09-wieder-aktivieren-beantragen-anfang.png`, `10-wieder-aktivieren-beantragen-knopfe.png`
- `kontodialoge-mit-vier-augen/11-freigaben-wieder-aktivieren.png` (Karte „Aktiv nein → ja“)
- `kontoanderungen-mit-freigabe/05-konto-anlegen-mit-vier-augen.png` (Anfang) und neu `06-konto-anlegen-mit-vier-augen-knopfe.png` (Knöpfe nach Scrollen erreichbar); die übrigen Fotos dieses Tests verschieben sich um eins.
Jedes „Knöpfe“-Foto entsteht erst, nachdem der Test geprüft hat, dass Antragsknopf und „Abbrechen“ im Dialog und im Bild liegen (`reachable`, `toBeInViewport`).

Review-Punkte:
- Security 1 (mittel, Reaktivieren): behoben nach Entscheidung des Orchestrators – Reaktivieren aller Konten unter Freigabe (`ACTIVE`, `false → true`), keine Migration; Prüfwert: Konto weiterhin inaktiv und Bestände unverändert; Tests Store/API inkl. Ablauf aus dem Review; Oberfläche, Hilfe, README, Verfahrensdoku angepasst; `may_decide.json`/`rights.ts` unverändert.
- Security 2 (niedrig, gemischter PATCH mit Reaktivieren): behoben (`400`, Store- und API-Test).
- Security 3 (niedrig, Prüfwert nur jüngstes Jahr): behoben mit `open_balances` je offenem Jahr; Test mit zwei offenen Jahren (2026 und 2027) und Buchung im älteren zwischen Antrag und Bestätigung → `account_changed`.
- UI 1/2 (mittel, Fotos): behoben, siehe Fotos (jeder Antragsdialog Anfang + Knöpfe, hell/dunkel bei 360 px).
- UI 3 (niedrig): behoben, Deaktivieren und Reaktivieren nutzen `FourEyesHint`.
- UI 4 (niedrig): behoben, Symbolspalte bei 360 px schmaler, Kasten auf `secondary-container` hebt sich vom Dialog ab.
- UX 1 (mittel, Reihenfolge): behoben – Hilfe `finanzen-vier-augen#reihenfolge`, Tipp in `finanzen-freigaben`, `finanzen-einrichten#vier-augen`, Text beim Einschalten; keine Sperre.
- UX 2 (mittel, Einleitung Freigaben): behoben (de+en).
- UX 3 (mittel, wer bestätigt): behoben in allen `requested.*` und der Benachrichtigung, ohne Personennamen.
- UX 4 (mittel, Assistent): behoben – Satz zum Weitermachen; vitest belegt, dass „Weiter“ bei offenem Antrag zu Schritt 3 führt.
- UX 5 (niedrig, langer Knopf): gekürzt auf „Speichern, Kassenart beantragen“, Foto 02 zeigt ihn einzeilig.
- UX 6 (niedrig): Text „du kannst es später wieder aktivieren“ bleibt richtig; mit Vier-Augen sagt der Reaktivieren-Dialog jetzt selbst, dass es eine zweite Person braucht.
- UX 7 (niedrig, Fotos SUB_CASH/OPENING): Antragsdialoge fotografiert; Karten SUB_CASH/OPENING weiterhin nur per vitest (würde weitere Anmeldewechsel im E2E kosten).
- UX 8 (niedrig, rote Fläche): nicht geändert – konsistent mit den anderen Freigabefehlern, wie das Review selbst sagt.
- UX 9/10 (niedrig, Hilfe): behoben (Unterliste, kurze Aufzählungen, alle Seiten ≤ 60 Zeilen, eigene Seite für den Umfang).
- Code 1 (niedrig, zweistufiges Senden): behoben mit Meldung, gespeichertem Stand und vitest.
- Code 2 (niedrig, Zeitlimit): kein Handlungsbedarf, neuer Test nutzt dasselbe 240 s wie die Datei.
- Code 3 (niedrig, doppelte Rollenabfrage): nicht geändert (optional, nur beim Antrag, wenige Aufrufe).

Hinweise für Reviewer:
- Neues Payload-Feld `open_balances` hängt am Ende der festen Feldfolge; noch nicht veröffentlicht, daher keine alten Anträge. Abgeschlossene Jahre zählen nicht mit (dort ist nichts mehr buchbar); ändert sich die Menge der offenen Jahre (Abschluss), ergibt das ebenfalls `account_changed` – strenger, nicht lockerer.
- Beim Reaktivieren bleibt `balance_cents` im Inhalt (Karte zeigt den Bestand); der Prüfwert ist „inaktiv + gleiche Bestände“.
- `withoutFourEyes` im Store-Test stellt jetzt den vorigen Wert her statt immer 1; alle bisherigen Aufrufer laufen mit eingeschaltetem Schalter, ihr Verhalten ist gleich.
- `ConfirmDialog.lead` ist ein neues optionales Prop; die anderen 15 Aufrufer sind unverändert.
- Neue Hilfeseite `finanzen-vier-augen`: `#umfang` und `#eine-person` sind von `finanzen-freigaben` dorthin gewandert; alle Verweise sind umgestellt, `TestContent` prüft die Link-Ziele.

## Merge mit main (2)
Status: FERTIG
Commits: 5cbc7756 Merge branch 'main' into factory/finanzen-f4d-vi-konten-32ee · 28af519c finanzen: reactivation wording and help for last year's event box
Geändert:
- Migration `0022_approvals_account_change.sql` → `0023_approvals_account_change.sql` (Inhalt unverändert; main hat `0022_ledger_sources_storage.sql`, berührt nur `ledger_sources`); README und Verfahrensdoku nannten schon 0023, der Store-Test sucht `*_approvals_account_change.sql`.
- Konflikte: `module.json` (bleibt 2026.11.58), `modules/finanzen/README.md` (Stand 2026.11.58 mit F4d-vi, F8-iii, F6-iv, F4d-viii …; Routenliste mit `/inbox` und unserer `/approvals`-Zeile), `docs/finanzen-verfahren.md` (Änderungsverzeichnis .56 F6-iv, .57 F8-iii, .58 F4d-vi), `docs/hilfe/hilfe_test.go` (Eingangskorb-Seiten und `finanzen-vier-augen` alphabetisch), Locales de/en (Blöcke `accountChange` und `inbox` nebeneinander; gültig, deckungsgleich mit 1966 Schlüsseln, keine doppelten Schlüssel), `confirm-dialog.tsx` (`lead` zwischen Titel und Text, `extra` links in der Knopfzeile).
- Texte: Hilfe `finanzen-festkasse#naechstes-fest` (de/en) mit drei Schritten zum Wiederaktivieren der Vorjahres-Festkasse und Halbsatz, warum nicht „Festkasse öffnen“ (je 46 Zeilen); Deaktivieren-Dialog mit Vier-Augen neuer Schlüssel `accounts.deactivateTextFourEyes` („… – mit Vier-Augen braucht auch das eine zweite Person“), ohne Vier-Augen unverändert; Knopf „Wieder aktivieren beantragen“ / „Request to reactivate“ passend zu Titel und Karte; `finanzen-freigaben` de/en nachgezogen; Verarbeitungsverzeichnis (Zweck `approvals`) und README (`PATCH /api/accounts/{id}`) nennen das Reaktivieren.
- Tests: vitest (`account-change.test.tsx`, `accounts.test.tsx`) prüfen Ergänzung mit und Fehlen ohne Vier-Augen sowie den Knopftext; E2E `freigaben.spec.ts` prüft den Satz im Deaktivieren-Dialog.
Prüfungen: ./scripts/check – grün („✓ all checks passed“, `# skipped 0`); ./scripts/browsercheck --module finanzen – Exit 0 (Abläufe 136 s, Vorjahr 212 s; `.cache/browsercheck/20261201T125950Z`).
Fotos (mobile-hell, unter `.cache/browsercheck/20261201T125950Z/vorjahr/screenshots/finanzen-vorjahr/freigaben/mobile-hell/kontodialoge-mit-vier-augen/`):
- `10-wieder-aktivieren-beantragen-knopfe.png`: Titel „Wieder aktivieren von H0 beantragen?“ und Knopf „Wieder aktivieren beantragen“ gleich benannt, Vier-Augen-Hinweis direkt unter dem Titel sichtbar.
- `08-deaktivieren-beantragen-knopfe.png`: Text endet mit „du kannst es später wieder aktivieren – mit Vier-Augen braucht auch das eine zweite Person.“, darunter Bestand und Knopf „Deaktivieren beantragen“.
Hinweise für Reviewer: fachlich nichts geändert; Merge ohne Anpassung am Go-Code nötig.
