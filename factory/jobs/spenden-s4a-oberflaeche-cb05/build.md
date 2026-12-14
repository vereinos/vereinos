## Runde 1
Status: FERTIG
Commits: f11ac0a3 spenden: web UI for settings, notices, donors, donations, import (S4a)
Geändert:
- `web/spenden/**` (neu): Oberfläche nach Muster `web/beitraege` (kopiert: layout, app-nav, top-bar, page, states, modal, confirm-dialog, field, form-dialog, member-picker, session/title/topbar/online/wide/format/money); neu: `lib/{api,errors,rights,limits,donors,named-donors,nav,setup,files}.ts`, Komponenten `yes-no`, `banners`, `donation-list`, `donation-dialog`, `cancel-dialog`, `donor-dialog`, `donor-picker`, `address-dialog`, `message`; Seiten `/`, `/donors`, `/donor?id=`, `/import`, `/settings`; Locales de/en; Tests `rights`, `donations`, `donors`, `import`, `settings`, `i18n`, `sw`, `no-fixed-colors`, `lib/money`, `lib/limits` mit `test/fake-server.ts` (alle genutzten Routen, Rechte wie der Server).
- `web/package.json`, `pnpm-workspace.yaml`, `pnpm-lock.yaml`: neues Workspace-Paket (nur Importer im Lockfile, keine neue Abhängigkeit).
- `modules/spenden/internal/webui/` (neu): aus beitraege kopiert, CSP ohne Style-Hashes (keine Druckseiten in S4a), Tabellentest (Shell no-store+CSP, assets immutable, /api,/vos,/login nie Shell, ui_not_built).
- `modules/spenden/internal/api/server.go`: UI unter `/`, `GET /api/me` (`spenden.lesen`: rights, coreUrl, today), `CorePublicURL`/`UI` in Config, Paketkommentar angepasst; `ui_test.go` (TestMe 401/403/genau drei Felder, TestUIShell), `api_test.go` (/api/me in TestRights), `env_test.go`, `vos_test.go` (`/` ist jetzt die UI).
- `modules/spenden/cmd/spenden/main.go`: `CorePublicURL: cfg.issuer`; `image_test.go`: prüft `/` als Shell mit CSP und npm-Pakete in LICENSE-3RD-PARTY/SBOM (wie beitraege).
- `modules/spenden/Dockerfile`, `.inputs`, `.dockerignore`: Web-Stufe, npm-Lizenzen, SBOM; Kommentar „no web UI yet“ entfernt. `module.json` 2026.11.6. `.gitignore` für `webui/static`.
- `scripts/check`: i18ncheck mit `web/spenden/src/locales`. `scripts/browsercheck`: Fall `spenden` (vier Rechte, `-members-optional`, frischer Datenschlüssel ohne Restore-Markierung) + `TestBrowsercheckSpenden`.
- `web/e2e/Dockerfile`, `.dockerignore`: Spenden-Locales; `web/e2e/flows/spenden/{steps,einrichtung,spender,zuwendung,import}` (import mit erfundener CSV je Projekt).
- `docs/hilfe/{de,en}/spenden.md` mit sechs Ankern, `hilfe_test.go` (required, Liste, UILinks ≥ 6 für web/spenden), `web/app/src/lib/help.ts` (HELP_PAGES).
- `modules/spenden/README.md` (Abschnitt „Oberfläche“, Stand, Satz zur Spaltenzuordnung korrigiert), `docs/datenschutz/spenden.md` (Absatz Oberfläche/Mitgliedernamen), `docs/browserpruefung.md` (Aufruf, Datenschlüssel, vier Abläufe).
Prüfungen: ./scripts/check – grün (web: spenden 214 Tests, e2e unit `# skipped 0`, kein „web: übersprungen“). ./scripts/browsercheck --module spenden – Exit 0, 20/20 grün (4 Abläufe + sdk/nav × 4 Projekte). `docker build -f modules/spenden/Dockerfile .` gebaut; im Image: `/` Shell mit CSP und no-store, LICENSE-3RD-PARTY und SBOM mit react-dom/`pkg:npm/react-dom@` und modernc.org/sqlite (Image-Test selbst nicht mit VOS_SPENDEN_IMAGE_TEST=1 gelaufen, nur von Hand nachgeprüft).
Review-Punkte: – (Runde 1)
Hinweise für Reviewer:
- `notify_role`: Das Feld zeigt leer, wenn der Server `vorstand` liefert (Platzhalter `vorstand`); leer wird als `null` gesendet, damit kein Rollen-Abruf beim Kern nötig ist. PUT sendet immer alle sieben Felder (`settingsInput`).
- Volle Anschrift und Importdatei laufen bewusst nicht über react-query (auch nicht `useMutation`, dessen Cache die Variablen hielte), sondern über lokalen Zustand; Tests prüfen Query- und Mutation-Cache.
- `period_to` ist im Formular Pflicht außer bei `FESTSTELLUNG_60A` (sonst später `exemption_incomplete`); Zwecke als Textfeld, ein Zweck je Zeile.
- Externe ändern: Die Straße ist maskiert, daher muss die Anschrift vollständig neu eingegeben werden (leer = Anschrift entfernen, Hinweis im Dialog).
- Fehlertexte für `in_use`/`not_found` je Kontext (`error.code.in_use_donor`, `…_exemption`); Texte der README-Tabellen wörtlich, `key_*`-Banner ergänzen den README-Text um den Satz zu Externen.
- `scripts/browsercheck`, `scripts/check`, `web/e2e/Dockerfile*`, `web/app/src/lib/help.ts`, `docs/hilfe/hilfe_test.go` minimal ergänzt (Konfliktpotenzial mit F1a).

## Runde 2
Status: FERTIG
Commits: 39141aec spenden: clearer setup texts, hints at R11 questions, review fixes
Geändert:
- `web/spenden/src/components/yes-no.tsx`: optionaler Hinweis unter der Frage (per aria-describedby).
- `components/donation-dialog.tsx`, `pages/import.tsx`: Hinweise unter beiden R11-Fragen schon vor dem Speichern (Teil-Gegenleistung ist „Ja“, Folge „keine Zuwendungsbestätigung“).
- `pages/settings.tsx`: Hinweis zur Folge der fee_clause-Frage und Link „Hilfe zu dieser Frage“ auf `#mitgliedsbeitrag`; `notify_role` steht jetzt am Ende mit „Normalerweise leer lassen – dann geht die Erinnerung an den Vorstand“; das Backup-Häkchen hält seinen Zustand bis zur Antwort.
- `locales/{de,en}.json`: Backup-Häkchen in Alltagssprache („Die Sicherung des Kerns (samt Schlüsseldatei) ist eingerichtet“, Hinweis auf die Administration und dass es nicht zurückgeht; core.key nur noch in der Hilfe), Fallback `in_use`, Storno-Texte „Für eine Korrektur … neu erfassen“, Hinweis zum Veranlagungszeitraum, Vorlage/Excel-Hinweis, „Einrichtung unvollständig“ über gefüllter Liste.
- `api/hooks.ts`, `components/donor-dialog.tsx`: `useChange(…, { forget: true })` = `gcTime: 0` für Anlegen/Ändern Externer.
- `pages/import.tsx`: Zähler verwirft veraltete Base64-Ergebnisse; Eingabefeld wird bei neuer Wahl nicht geleert; Vorlage `public/vorlage-spenden.csv` (erfundene Daten) zum Download; Spaltentabelle unter 840 px als Karten; Fokusring am Dateifeld; Vorschautabelle in `overflow-x-auto`.
- `pages/donors.tsx`: Tabelle in `overflow-x-auto`, `break-words` bei Name und Ort. `pages/donations.tsx`: Hinweis „Einrichtung unvollständig“ auch bei gefüllter Liste.
- Tests: Hinweise an den Fragen und Hilfe-Link (`settings`, `donations`), Mutation-Cache ohne Anschrift (`state.variables`, `donors`), Wettlauf beim Dateiwählen und Vorlage (`import`), angepasste Texte (`i18n`). Beide neuen Tests scheitern ohne die Korrektur (gegengeprüft).
- `docs/hilfe/{de,en}/spenden.md`: neuer Abschnitt `#mitgliedsbeitrag`, Erklärung Häkchen/core.key, notify_role, Begriffe der Bescheide, Vorlage/Excel; `hilfe_test.go` verlangt den neuen Anker. README: Texte des Backup-Häkchens angepasst.
Prüfungen: ./scripts/check – grün (inkl. Web, `# skipped 0`, kein „web: übersprungen“). ./scripts/browsercheck --module spenden – Exit 0, 20/20 grün. Image-Test `VOS_SPENDEN_IMAGE_TEST=1 go test -run TestImage ./modules/spenden/cmd/spenden` – PASS (im Go-Image mit Docker-Socket, docker-cli-buildx, Host-Netz).
Review-Punkte:
- ux 1 (fee_clause erklären, Hilfe-Link): behoben.
- ux 2 (Hinweis unter R11-Fragen vor dem Speichern): behoben, auch beim Import.
- ux 3 (Backup-Häkchen verständlich): behoben; die README-Texte für S4b sind entsprechend nachgezogen.
- ux 4 (notify_role): Hinweis ergänzt, Feld ans Ende gestellt.
- ux 5 (Fachbegriffe Bescheide): Feldhinweis und Hilfesätze ergänzt.
- ux 6 (Vorlage): Vorlage zum Herunterladen und Excel-Satz ergänzt.
- ux 7 (Fehlertexte kürzen): begründet nicht übernommen – die Spec verlangt die Code-Texte wörtlich aus der README-Tabelle; eine Kürzung müsste dort beginnen.
- ux 8 (Fallback in_use): behoben.
- ux 9 (Zahlart vorbelegen): nicht übernommen – optional, eine Vorgabe würde falsche Zahlarten begünstigen.
- ux 10 (nach Storno neu erfassen): behoben (Dialog und Meldung).
- ux 11 (Einrichtung offen bei gefüllter Liste): behoben (Hinweis über der Liste).
- security 1 (Anschrift im Mutation-Cache): behoben, Test auf `state.variables`.
- code 1 (veraltete Base64-Ergebnisse): behoben mit Test. code 2 (Image-Test): gelaufen, PASS. code 3 (notify_role `vorstand` → null): in der Hilfe erwähnt.
- ui 1–3, 5 (Karten, overflow, break-words, Fokusring): behoben. ui 4: keine Änderung nötig (laut Review).
Hinweise für Reviewer: Die R11-Fragen selbst und die Notice-Texte sind unverändert wörtlich; die neuen Hinweise stehen darunter. Die Vorlage nutzt die deutschen Kopfzeilen und eine erfundene Mitgliedsnummer 1001.
