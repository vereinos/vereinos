## Runde 1
Status: FERTIG
Commits: 632f9b06 testcore: add Kai with -partial-rights and role abteilungskasse · 1c8d542c finanzen: sub cash box UI and role assignment (F3c-ii)
(vorher `git merge main` als Fast-Forward auf 6ee43c38: F3c-i, F4a, finanzen 2026.11.16, Testkern-Korrektur sdk/group, Ida)

Geändert:
- `modules/finanzen/internal/coredir/coredir.go` (+Test): `Roles(ctx) ([]Role{ID,Name})`, Muster `Departments`, frisch gefragt, `members` fällt beim Dekodieren weg.
- `modules/finanzen/internal/api/scope.go`, `server.go`: Route `GET /api/roles` (`finanzen.einrichten`, ohne `partial` = gesperrt für Teilkassen), Kernfehler → `503 core_unavailable`; `Directory` um `Roles` erweitert.
- `modules/finanzen/internal/api/subcash_test.go`: `TestRoles` (AK 1: nur id/name, kein `members`/sub, 401/403 auch mit Teilkasse und mit lesen+Teilkasse, 503, kein Audit, kein Log). `TestPartialTable` unverändert grün.
- `modules/finanzen/module.json`: 2026.11.17; README (Stand F3c-ii, `GET /api/roles`, Routentabelle, Abschnitt Teilkasse der Oberfläche, Kontenseite); `docs/finanzen-verfahren.md` Änderungszeile; `docs/datenschutz/finanzen.md` Zeile `role_directory` (Rollennamen gehen jetzt an die Oberfläche, ohne Inhaber).
- `web/finanzen/src/lib/rights.ts`, `types.ts`: `RIGHT_SUB_CASH`, `Me.sub_cash?`, `Permissions.subCash`/`access`; `book` auch für `subCash`, `close`/`setup` an `finanzen.lesen`.
- `app.tsx`, `components/sub-cash.tsx` (neu): Zugang mit `access`; `NotForSubCash` für `/overview` (und über `SetupOnly` für die Einrichtung) mit eigenem Text + Hilfe `finanzen-teilkasse#was-fehlt`; `SubCashUnavailable` (sub_cash fehlt, „Erneut versuchen“ lädt `/api/me`), `SubCashNone` (leer, Hinweis auf Kassenwart).
- `lib/nav.ts`: „Übersicht“ braucht `read`; „Einrichten“ weiter `setup`.
- `components/banners.tsx`, `api/hooks.ts`: `useSettings(enabled)` – `GET /api/settings` nur mit `finanzen.lesen`; `useRoles` (`gcTime: 0`, kein Retry), `useSubCash`.
- `pages/ledger.tsx`: Übersicht (Endbestand) nur mit `finanzen.lesen` – bei Teilkasse fehlt die Zeile; Hinweis-Untertitel und Hilfe `finanzen-teilkasse#kassenbuch`.
- `pages/count.tsx`: unverändert – ruft nur gefilterte Routen (Konten, Vorschau, Zählungen, Kategorien, Restore); `StatusBanners` ist über `useSettings(may.read)` gesichert.
- `components/states.tsx`: `NoAccessPage` nimmt children (Hilfe-Link); Text `error.coreUnavailable` (ErrorView, Laden) ausdrücklich als Lese-Text.
- `pages/accounts.tsx`, `components/account-list.tsx`, `components/sub-cash-dialog.tsx` (neu), `components/check.tsx` (`disabled`), `components/form-dialog.tsx` (`className` für Vollbild am Handy): Zeile „Teilkasse: …“/„keine“ (Tabelle: eigene Spalte), „Rollen zuordnen“, Dialog mit Rollen als Kontrollkästchen (max. 8), festem Hinweis, Hilfe `finanzen-einrichten#teilkassen`, unbekannte Rollen „gibt es nicht mehr“; Fehler 409/422/503 im Dialog, `GET /api/roles` 503 → Meldung mit „Noch einmal“ statt Liste, Speichern gesperrt.
- `lib/api.ts`, `lib/errors.ts`: `roles`, `subCash`, `setSubCash`; Code `too_many_roles`, `unknown_role` mit Kontext `subCash`.
- `locales/de.json`, `en.json`: alle neuen Texte de+en.
- `test/fake-server.ts`: Teilkasse nach Routentabelle F3b (gesperrt/gefiltert, 403/404 wie Server), `sub_cash` in `/api/me` (null = fehlt), `GET /api/roles`, `GET /api/sub-cash`, `PUT …/sub-cash` mit 400/409/422/503/404; `roles` jetzt `{id,name}`.
- `sub-cash.test.tsx` (neu, AK 2–7), `accounts.test.tsx` (AK 8), `i18n.test.tsx` (Hilfe-Links `finanzen-teilkasse#…`, `finanzen-einrichten#teilkassen`).
- `core/cmd/vos-testcore`: Person Kai Kassierer (Cookie `kai`), Flag `-partial-rights` (gegen `provides.rights` geprüft), Rolle `abteilungskasse` „Abteilungskasse“ mit Kai; Tests `TestKai`, `TestRunPartialRights`, `TestNewChecksRights`, `TestPersonCookie`, `TestRoleDirectory` (AK 9).
- `scripts/browsercheck`: `-partial-rights finanzen.teilkasse` für die Kasse (hinter `-group /group`, damit die bestehenden Aufruf-Prüfungen der anderen Module unverändert passen); `browsercheck_test.go` prüft es.
- `web/e2e/flows/finanzen/teilkasse.spec.ts` (neu, AK 10), `docs/browserpruefung.md` (Kai, Ablauf).
- `docs/hilfe/{de,en}/finanzen-teilkasse.md` (neu, je 27 Zeilen; Abschnitte kassenbuch, buchen, zaehlen, was-fehlt, zuordnung), Abschnitt `#teilkassen` in `finanzen-einrichten.md`, `hilfe_test.go` (AK 11).

Prüfungen: `./scripts/check` – grün (`# skipped 0`). `./scripts/browsercheck --module finanzen` – grün (exit 0, 38 passed; nur der Selbsttest scheitert absichtlich; `sdk/group` und `sdk/nav` grün). Erster Lauf war rot: axe `label-content-name-mismatch` am Knopf „Rollen zuordnen“ (aria-label „Rollen für B1 zuordnen“ enthielt den sichtbaren Text nicht) – Label auf „Rollen zuordnen für B1“ geändert, zweiter Lauf grün.

Review-Punkte: – (Runde 1)

Hinweise für Reviewer:
- `web/ui` nicht geändert; `packaging/` nicht geändert; nichts von F4b (Migration 0009, Kassenprüfung) angefasst.
- Teilkasse = `finanzen.teilkasse` **ohne** `finanzen.lesen`. Mit `finanzen.lesen` + Teilkasse bleibt die Oberfläche wie bisher (auch `book` nur mit `finanzen.buchen`), obwohl der Server dann im Bereich auch ohne `buchen` buchen ließe – so verlangt es die Spec („bleibt alles wie heute“).
- Fail-closed: fehlt `sub_cash`, rendert die App keine Seite und lädt keine Konten; leeres `account_ids` ebenso nur der Leerzustand (beides ohne Menü).
- Die Kontenseite lädt `GET /api/roles` selbst, um Rollennamen in den Zeilen zu zeigen (ohne Kern: Kennungen); der Dialog teilt dieselbe Query (`gcTime: 0`, kein Retry). „Gibt es nicht mehr“ erscheint in der Zeile nur, wenn die Rollenliste geladen ist.
- Hilfe-Link an der Kontenseite steht einmal über der Liste (`#teilkassen`), nicht in jeder Zeile – sonst wiederholt er sich je Konto; im Dialog steht er zusätzlich.
- Browserprüfung `finanzen/teilkasse`: die vier Projekte teilen die Rolle „Abteilungskasse“, Kai sieht daher bis zu vier `S<n>`-Kassen; geprüft wird „eigene Kasse sichtbar, `K1`/`B1` nie“.
- Testkern: `vos_rights` ist jetzt immer ein Array (vorher `null` bei leerem `-rights`, etwa beim Chat).

## Runde 2
Status: FERTIG
Commits: 3c371875 finanzen: guide treasurers to sub cash roles (F3c-ii review)
(vorher `git merge main`: bereits aktuell)

Geändert:
- `web/finanzen/src/components/sub-cash-dialog.tsx`: `RoleSteps` – drei Schritte in Alltagssprache (Rolle in der Rollenverwaltung anlegen, Recht „Nur zugeordnete Kassen führen“ der Vereinskasse geben, Rolle der Person geben), Link „Rollenverwaltung öffnen“ auf `<coreUrl>/verwaltung/rollen` (= `ROLES_PATH` in `web/app`, neuer Tab) und Hilfe `rollen#anlegen`; Hinweis „… sonst sieht die Person die Kasse nicht“; Erklärsatz zu „gibt es nicht mehr“; „Grenze erreicht“ an gesperrten Kästchen; Leerzustand verweist auf die Schritte.
- `components/check.tsx`: optionale `note` neben dem Kästchen, per `aria-describedby` (Name des Kästchens bleibt gleich).
- `components/sub-cash.tsx`, `app.tsx`: „Kein Zugriff“ mit „Das ist so gewollt …“ und Knopf „Zum Kassenbuch“; `SubCashNone` mit Minuten-Hinweis und „Erneut prüfen“ (lädt `/api/me`); Titel „Deine Kassen lassen sich gerade nicht laden“ + „Deine Buchungen sind nicht verloren“.
- `pages/accounts.tsx`, `components/account-list.tsx`: scheitert nur `GET /api/sub-cash`, bleibt die Kontenseite bedienbar – Meldung mit „Noch einmal“, Zeile „Teilkasse: nicht geladen“, „Rollen zuordnen“ ausgeblendet (sonst würde Speichern unbekannte Zuordnungen überschreiben).
- `locales/de.json`, `en.json`: Texte de+en; Erfolgsmeldung mit „bis zu einer Minute“ und „Prüfe danach mit der Person, ob sie die Kasse sieht.“; „im Kern“ entfernt.
- `accounts.test.tsx` (doppelte Leerzeile weg; Schritte, Link, kein „Kern“, Minuten-Text, „Grenze erreicht“, leere Rollenliste, sub-cash-Fehler je Karten/Tabelle), `sub-cash.test.tsx` („Zum Kassenbuch“, „Erneut prüfen“).
- `docs/hilfe/{de,en}/finanzen-einrichten.md#teilkassen`: kurze Absätze und nummerierte Schritte (48 Zeilen); `finanzen-teilkasse.md`: Wortlaut an die Oberfläche angeglichen, „Erneut prüfen“, „Zum Kassenbuch“.
- `web/e2e/flows/finanzen/teilkasse.spec.ts`: Schritte „Zuordnungsdialog offen“ (Schritte, Link, „Speichern“ per Scroll erreichbar) und „Kai: Kein Zugriff“ (danach „Zum Kassenbuch“); `docs/browserpruefung.md`, `modules/finanzen/README.md` nachgezogen.

Prüfungen: ./scripts/check – grün (`# skipped 0`). ./scripts/browsercheck --module finanzen – grün (36/36; erster Lauf rot, weil „Speichern“ am Handy ohne Scrollen nicht im Bild war – der Dialog scrollt als Ganzes; Schritt prüft jetzt Erreichbarkeit nach Scrollen).

Review-Punkte:
- UX 1 (Weg zur Rolle, Link, kein „Kern“): behoben.
- UX 2 (Grund der Empfehlung, Prüfen nach dem Speichern): behoben.
- UX 3 (Minute + „Erneut prüfen“, Zeithinweis im Dialog): behoben.
- UX 4 („so gewollt“, „Zum Kassenbuch“): behoben.
- UX 5 / Code 3 (Titel entschärft, Hilfe angeglichen): behoben.
- UX 6 / UI 1 („gibt es nicht mehr“ erklärt, „Grenze erreicht“): behoben.
- UX 7 (Hilfe in Schritte): behoben.
- UI 2 (Dialog am Handy belegt): Screenshot-Schritt „Zuordnungsdialog offen“ ergänzt.
- UI 3: Kein-Zugriff-Seite jetzt als Screenshot „Kai: Kein Zugriff“.
- Code 2 (Kontenseite nicht blockieren): behoben.
- Code 4 (Leerzeilen): behoben.
- Code 1 (lesen + Teilkasse ohne buchen sieht kein „Buchen“): **offen**, nicht übernommen – mehr als eine kleine Rechte-Änderung: `book` müsste je Konto gelten (Buchen-Seite mit nur eigenen Konten in der Auswahl und als Gegenkonto, Storno-/Zählen-Knopf je Konto im Kassenbuch, Entwürfe gefiltert), während Lesen vereinsweit bleibt. Vorschlag für den Backlog: „Teilkasse mit finanzen.lesen: Buchen/Storno/Zählen für `sub_cash.account_ids`“.

Offene niedrige Punkte: nur Code 1 (siehe oben).

Hinweise für Reviewer:
- Link zur Rollenverwaltung: `/verwaltung/rollen` ist der aktuelle `ROLES_PATH` des Kerns; der alte Pfad `/rollen` leitet ebenfalls dorthin. Ist `coreUrl` ungültig, fehlt nur der Link (wie bei `HelpLink`).
- Dialog am Handy ist durch die Schritte länger; er scrollt als Ganzes, „Speichern“ steht am Ende (kein fester Fuß).

## Merge mit main
Status: FERTIG
Commits: f4865504 Merge branch 'main' into factory/finanzen-f3c-ii-teilkassen-ui-766b
Konflikte (main brachte F4b: Kassenprüfung, finanzen 2026.11.18, Migration 0009, sechs Audit-Routen):
- `modules/finanzen/module.json`: Version 2026.11.19.
- `modules/finanzen/internal/api/server.go`: nur der Kommentar über `routes()` kollidierte – beide Seiten zusammengeführt (Prüfseite/Entwürfe `finanzen.pruefen`, „departments and roles“). Die Routenliste fügte Git selbst zusammen: Audit-Routen und `GET /api/roles` ohne `partial`, also für Teilkassen gesperrt. `TestPartialTable` und `TestSubCashEmptyScope` laufen über alle Routen und decken die neuen ab (grün).
- `modules/finanzen/README.md`: Stand-Zeile 2026.11.19 mit F3c-ii und F4b; Teilkassen-Tabelle mit Audit-Routen (main) und `GET /api/roles` (Branch).
- `docs/finanzen-verfahren.md`: beide Änderungszeilen, F4b (2026.11.18) vor F3c-ii (jetzt 2026.11.19).
- `docs/datenschutz/finanzen.md`: `audit_log`-Zeile von main (AUDIT_DRAFT/AUDIT_SIGNED), `role_directory`-Zeile vom Branch (`GET /api/roles`).
Geprüft: Die Oberfläche ruft keine Audit-/Abschluss-Route auf (kein Treffer in `web/finanzen/src`); das neue Feld `audit` in `GET …/overview` ignoriert der TypeScript-Typ, die Übersicht fragt eine reine Teilkasse ohnehin nicht (`useOverview` nur mit `may.read`).
Prüfungen: ./scripts/check – grün (# skipped 0); ./scripts/browsercheck --module finanzen – grün, 36/36 (Bericht .cache/browsercheck/20261126T152024Z).
