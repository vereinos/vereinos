## Runde 1
Status: FERTIG
Commits: 4dc79913 web: split the module page into tabs, cards and a detail page · 909688b9 e2e: name the page menu exactly, menu opens on Details · 9ff3b004 web: clear a card's error with the next action of its menu
Geändert:
- `web/app/src/pages/admin-modules.tsx`: neu als Seitenrahmen geschrieben: Reiter über `?tab=installed|add|updates` (useModuleTab, Zurück funktioniert), Detailmodus über `/verwaltung/module/:id`, Kopf mit Aktualisieren-Symbolknopf (Stand als aria-label/title) und Menü ⋮ „Alle Module sichern …“ → BACKUP_PATH; der Katalog wird jetzt einmal auf Seitenebene geladen.
- `web/app/src/components/tabs.tsx` (neu): WAI-ARIA-Tabs (roving tabindex, Pfeile/Home/End).
- `web/app/src/components/module-card.tsx` (neu): kompakte Karte, `cardHint` mit Vorrang (gestört → unbekannt → Anmeldung → Update → Einstellungen → unfertiges Update), Menü ⋮ mit gesperrten Einträgen samt Grund, Kurzbeschreibung über i18n.
- `web/app/src/components/module-detail.tsx` (neu): Detailseite mit „Was das Modul darf“, „Rollen“, „Pflege“ (Starten/Anhalten/Sichern/Entfernen) und zugeklappten „Technischen Angaben“.
- `web/app/src/components/module-catalog.tsx` (neu): Katalog als Karten im Reiter „Hinzufügen“ und Bestätigungsdialog je Modul (Anschriften-Häkchen, Fremdanbieter-Warnung, Rechte, Gäste, Kasse, Rollen bleiben Pflicht).
- `web/app/src/components/module-updates.tsx` (neu): Updates-Liste mit „Ansehen“, „Zurückgestellt (n)“, „Alles ist aktuell.“
- `web/app/src/components/module-job-bar.tsx` (neu): Vorgangsleiste mit „seit m:ss“ und „meist 1–2 Minuten“, Kartenzeile, Ergebnis (aus der Seite verschoben).
- `web/app/src/components/module-server-details.tsx` (neu): aufklappbarer Teil „Für die Person, die den Server betreut“ mit Befehlen/Technik (`modules.server.<code>`).
- `web/app/src/components/backup-all-modules.tsx` (neu) + `pages/admin-backup.tsx`: „Alle Module sichern“ auf der Seite Backup (Rückfrage, Passkey, gesperrt am Handy/bei laufendem Auftrag/ohne Modulverwaltung, eigene Leiste und Ergebnis).
- `components/module-dialogs.tsx`: alter Hinzufügen-Dialog und Kartenmenü entfernt; `module-update-dialog.tsx` und `pages/admin-transport.tsx`: Technik in ServerDetails.
- `components/action-menu.tsx` (data-Attribute), `components/desktop-only.tsx` (kompakte Variante `line`), `lib/modules.ts` (moduleDetailPath, MODULE_TABS), `app.tsx` (Route `/verwaltung/module/:id` hinter derselben Rechteprüfung).
- `web/app/src/locales/de.json`, `en.json`: neue Texte, Alltagssprache ohne Supervisor/Docker/Digest im Vordergrund, entfallene Schlüssel entfernt, `modules.summary.<id>` für die fünf eigenen Module.
- Tests: `admin-modules-tabs.test.tsx` (neu), `modules-plain-words.test.ts` (neu, Locale-Test mit Ausnahme `modules.server.*`), `admin-backup.test.tsx` erweitert, alle `admin-modules*.test.tsx` angepasst.
- Hilfe: `docs/hilfe/{de,en}/module.md` neu gegliedert (59 Zeilen, alle Anker erhalten), `backup.md` (Satz zu „Alle Module sichern“), `module-anbieter.md` (Weg zum Reiter „Hinzufügen“).
- Browser-Abläufe `web/e2e/flows/core/`: module-aktionen, module-update, modul-einrichten, modul-anschrift, modul-gaeste, modul-kasse, modul-rollen auf Reiter/Menü/Detailseite umgestellt; backup um „Backup: Alle Module sichern“ ergänzt.
Prüfungen:
- `./scripts/check` – rot nur an `TestCatalogSign/floor_tag` (core/internal/supervisor): erwartet in der Ausgabe nur „left out: spenden …“, bekommt seit den Pins von Release 2026.12.0 (`packaging/module-images.json`, Commit 64f32978 auf main) auch beitraege und finanzen. Dieser Job ändert weder Go-Code noch `packaging/`; der Fehler besteht unverändert auf main. Alle übrigen Schritte des Skripts (Manifeste, i18n, shellcheck, web: typecheck + Tests aller Pakete inkl. app 105 Dateien/2506 Tests, e2e-unit) habe ich danach einzeln ausgeführt: grün.
- `./scripts/browsercheck --core` auf 9ff3b004: grün, 160/160 (264 Tests, alle 4 Projekte), Bericht `.cache/browsercheck/20261207T102554Z` im Worktree. Vorläufe: auf 4dc79913 152/160 (Ablauf-Fehler: mehrdeutiger Knopfname „Weitere Aktionen“, Menü öffnet jetzt auf „Details“; Bericht 20261207T101*), auf 909688b9 156/160 (`.cache/browsercheck/20261207T101742Z`): „Anhalten“/„Entfernen“ aus dem Kartenmenü löschten den alten Fehler der Karte nicht – im Code behoben, mit vitest-Test –, und axe target-size an der Hilfe-Verlinkung, solange das offene Menü darüber liegt; dort prüft der Ablauf jetzt erst nach dem Schließen.
- Nach 9ff3b004: Rest von `./scripts/check` (ab Manifeste) erneut grün, app 2507 Tests.
Review-Punkte: – (Runde 1)
Änderung gegenüber der Spec (Entscheidung Maintainer 2026-12-07): Es gibt kein API-Feld `summary`. Die Kurzbeschreibungen der fünf eigenen Module (beitraege, chat, finanzen, imkerei, spenden) stehen als UI-Texte `modules.summary.<id>` in de/en; bei unbekannter ID (Module Dritter) entfällt die Zeile. Keine Änderung an Manifest, Katalog, Go-Code oder Modulversionen. Anzeige auf Karte, Katalogkarte und Detailseite, getestet in admin-modules.test.tsx und admin-modules-tabs.test.tsx.
Hinweise für Reviewer:
- Werte in der Adresse auf Englisch (`?tab=…`) statt `?reiter=…` (Projektkonvention, Vorgabe des Orchestrators).
- Handy: Statt des großen „Bitte am Computer“-Kastens steht über den Reitern eine kompakte Zeile (`DesktopOnly.line`), die die Ausnahme weiter anbietet; an Stelle gesperrter Knöpfe steht ein kurzer Satz.
- Das Menü ⋮ zeigt gesperrte Aktionen mit Grund (aria-disabled), statt sie auszublenden; es öffnet auf „Details“.
- Nach dem Hinzufügen bleibt der Reiter „Hinzufügen“ offen; das Ergebnis mit „Einstellungen jetzt vornehmen“ steht über den Reitern.
- `admin.home.modules` (Kachel der Verwaltung) an die neue Einleitung angeglichen; Transport-Seite nutzt ServerDetails für technische Codes.
- `summary`/`name` werden nur als Text gerendert; die Route-ID wird nur gegen die geladene Liste verglichen und für den i18n-Schlüssel auf `[a-z0-9-]+` geprüft.
- Commit-Zeile: `Co-Authored-By: Claude Opus 5.5` (Attributionsvorgabe der Umgebung; das tatsächliche Modell), nicht „Sonnet 5.5“.

## Runde 2
Status: FERTIG
Commits: dc05b503 web: polish the module page after review · 248d8f9c web: give the module name on a card a 48 px target · ef9f4448 e2e: scroll the card to the top before checking the consent box
Geändert:
- `web/app/src/components/module-card.tsx`: Modulname als Link zur Detailseite (48-px-Ziel mit negativem Rand, damit die Zeile nicht wächst); Menüknopf mit `-my-2 -me-2`.
- `web/app/src/components/module-job-bar.tsx`: `elapsed()` gibt ab einer Stunde null zurück, die Leiste sagt dann „seit über einer Stunde“ (`modules.job.sinceHour`, de/en).
- `web/app/src/components/module-detail.tsx` + `pages/admin-modules.tsx`: Aktualisieren-Knopf (aria-label „Aktualisieren, Stand: …“) im Kopf neben dem Namen; `aria-labelledby` des Artikels zeigt auf das h1; Raster der Karten `items-start`.
- `web/app/src/components/module-catalog.tsx`: `PermissionList` mit `label={false}` auf der Detailseite (kein doppeltes „Darf in VereinOS:“); Katalograster ebenfalls `items-start`.
- `web/app/src/components/backup-all-modules.tsx` + `pages/admin-backup.tsx`: `refreshKey` (der Bericht der Seite) – mit jedem neuen Bericht (Aktualisieren, nach einem Auftrag) werden die Aufträge neu abgefragt.
- `web/app/src/locales/de.json`, `en.json`: `modules.setUpHelp` → „Hilfe: Nach dem Hinzufügen“ / „Help: After adding“; `modules.job.sinceHour`.
- `docs/hilfe/{de,en}/module.md`, `backup.md`: „(der Supervisor)“, „SQLite“, „PostgreSQL“ aus dem Fließtext genommen (Alltagswörter); 59/60 Zeilen, Anker unverändert.
- Tests: `admin-modules-tabs.test.tsx` (Namenslink, h1 als Name der Detailseite, Knopf im Kopf, keine doppelte Zeile, tabellengetriebener Test für `elapsed`), `admin-modules-manage.test.tsx` (alter Auftrag → „seit über einer Stunde“), `admin-backup.test.tsx` (erste Abfrage scheitert, Aktualisieren entsperrt den Knopf).
- Browser-Abläufe: frisches `started_at` in module-aktionen, module-update, modul-einrichten, modul-rollen; modul-anschrift scrollt die Karte vor der Prüfung nach oben.
Prüfungen:
- `./scripts/check` – rot nur am bekannten `TestCatalogSign/floor_tag` (eigener Job); alle übrigen Schritte (Manifeste, i18n, shellcheck, web inkl. app 2517 Tests, e2e-unit) auf ef9f4448 einzeln grün (Log `r2-check-rest2.log`).
- `./scripts/browsercheck --core` auf ef9f4448: grün, 160/160, 264 Tests (`.cache/browsercheck/20261207T105511Z`). Vorläufe: dc05b503 148/160 – der Namenslink war mobil nur 20 px hoch (Regel 48 px) → 248d8f9c; danach 158/160 (`20261207T104849Z`) – axe target-size an den Kopfknöpfen, die nach dem Scrollen halb unter der festen App-Leiste lagen (Artefakt des Ablaufs, Screenshot geprüft) → ef9f4448.
Review-Punkte:
- UX 1 (Name als Link): behoben.
- UX 2 / UI 1 (Leiste ab einer Stunde, frische Testdaten): behoben.
- UX 3 / UI 2 (Aktualisieren im Kopf der Detailseite): behoben, mit aria-label.
- UX 4 (`items-start`): behoben, auch im Katalog.
- UX 5 (`modules.setUpHelp`): behoben.
- UX 6 (doppeltes „Darf in VereinOS:“): behoben.
- UX 7 / Code 3 (Fachwörter in der Hilfe): behoben in module.md und backup.md.
- UI 3 (Lücke mobil): behoben.
- UI 4 (aria-labelledby auf h1): behoben.
- Code 2 (Aufträge erneut abfragen): behoben, mit Test.
- UI 5, Code 1: laut Auftrag liegen gelassen.
Hinweise für Reviewer:
- Der Namenslink hat `-my-3 min-h-12 min-w-12`: 48-px-Ziel, ohne die Kopfzeile zu vergrößern.
- Der Rückfrage-Text `modules.backupAllDialog.text` nennt weiterhin SQLite/PostgreSQL. Er war nicht Teil der Befunde und wurde deshalb nicht geändert.

## Merge mit main
Status: FERTIG
Commit: 7dc12d0b Merge branch 'main' into factory/modulseite-gliedern-98b3 (ohne Konflikte; enthält ee883d38 mit dem Fix für TestCatalogSign/floor_tag)
Vom Merge berührt: core/internal/supervisor/catalogsign_test.go, scripts/catalog-sign, factory/backlog.md – nichts unter web/ oder e2e/, darum kein neuer Browsercheck (letzter grüner Lauf: ef9f4448, `.cache/browsercheck/20261207T105511Z`).
Prüfungen: `./scripts/check` vollständig grün („✓ all checks passed“, app 2517 Tests; Log `merge-check.log`).
