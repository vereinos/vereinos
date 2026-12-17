## Runde 1
Status: FERTIG
Commits: af7fd06c3 Add module contract 1, catalog format 2 and replacement keys
Geändert:
- `core/internal/manifest/manifest.go`: `contract` (Standard 1), `MaxContract = 1`, `ErrContractTooNew`/`ContractError` (wird geprüft, bevor andere Felder geprüft werden, auch in `ParseInstalled`), dazu `Head()` und `ValidVersion()` zum lockeren Lesen von id/version; Test `contract_test.go`.
- `sdk/module.schema.json`: `contract` als integer 1..1.
- `modules/*/module.json`: `"contract": 1`; `packaging/contract_test.go` prüft das.
- `core/internal/supervisor/catalog.go`, `jobs.go`: Ein Eintrag mit zu hohem `contract` im Paket-Katalog fällt einzeln weg (`problem=contract`). `GET /v1/catalog` liefert dazu `too_new` (id, version, publisher).
- `core/internal/supervisor/signedcatalog.go`: Format 1 wird streng gelesen wie bisher. Format 2 ignoriert unbekannte Felder und prüft `replacement_key` (darf nicht bei vereinos stehen, muss genau `ssh-ed25519 <base64>` sein und darf nicht der Signaturschlüssel sein). Einträge mit zu hohem contract werden übersprungen, wenn `id`/`version`/`digest` stimmen. `catalog import`/`show` nennen die übersprungenen Einträge und den Ersatzschlüssel.
- `core/internal/supervisor/publisher_replacement.go` (neu), `publisher_store.go`: Datei `<p>.replacement` merken, festhalten und rotieren. DELETE/POST löschen sie. `/etc`-Herausgeber rotieren nie. `replacement_fingerprint` in `GET /v1/publishers`, `rotated`/`fingerprint` in der Antwort von `POST /v1/catalogs/{p}`.
- `scripts/catalog-sign`: ein Ablehnungsgrund mit `contract` zählt wie einer mit `unknown`; Fall in `catalogsign_test.go`.
- `core/internal/modules/*`: `CatalogWithTooNew` reicht `too_new` geprüft durch. Bei `rotated` werden Fingerabdruck-UPDATE, Prüfprotokoll `module.publisher_key_rotated`, Warn-Log und die Mitteilung `key_rotated` ausgelöst; `replacement_fingerprint` erscheint in der Liste. i18n de/en im Kern.
- `web/app/src/...`: `getCatalog` liefert `{modules, tooNew}`. `TooNewList` zeigt je Eintrag „<id> <version>: Braucht eine neuere Version von VereinOS.“ (de/en), dazu ein vitest.
- Doku: `docs/supervisor-schnittstelle.md` (Format 1/2, Einzeln überspringen, `too_new`, Abschnitt „Ersatzschlüssel“, Untergrenze, `replacement_fingerprint`, Ablauf 2026.12.5 → 2026.12.6), `docs/module-anbieten.md` (`contract`, Format 2, „Schlüsselwechsel und Ende“ neu), `docs/architektur.md` §4 (Regel Vertragsnummer und Tabelle der vorgemerkten Namen), `docs/datenschutz/pruefprotokoll.md` (neue Aktion), `docs/hilfe/{de,en}/module-anbieter.md` (Abschnitt Schlüsselwechsel). Der Verweis in `docs/projektfuehrung.md` (Zeile 27, „getrennter Ersatzschlüssel … Anleitung Module anbieten“) passt jetzt und ist unverändert.
Prüfungen: ./scripts/check – grün (einschließlich `TestCatalogSign`/catalog-sign mit dem ssh-keygen des Systems, Typecheck und vitest). `./scripts/browsercheck --core` nicht gelaufen; die Oberfläche ändert sich nur um eine Textliste mit vorhandenen Token-Klassen.
Review-Punkte: – (Runde 1)
Hinweise für Reviewer:
- Keine Migration: Bei einer Rotation wird nur der Fingerabdruck in `module_publishers` per UPDATE gesetzt.
- Rückweg auf 2026.12.5 bleibt möglich: `<p>.json` behält die alte Form (Test `stored` liest es streng wie 2026.12.5), der Ersatz liegt in einer eigenen Datei ohne `.json`. Testdatei `testdata/catalog-format1-2026.12.5.json` sichert, dass Format 1 von 2026.12.5 weiter gelesen wird.
- Reihenfolge der Rotation: `<p>.json` → `.replacement` → Katalog. Ein Ersatz, der gleich dem Schlüssel ist, zählt als keiner, damit ein Absturz dazwischen genau einen gültigen Schlüssel hinterlässt. `checkCatalogKeys` läuft unter der Sperre erneut.
- Mit dem aktuellen Schlüssel signiert, aber ein anderer `replacement_key` als der gemerkte: Der ganze Katalog ist ungültig. Fehlt das Feld, bleibt der gemerkte Ersatz.
- Folge der Untergrenze 2026.11.14: Dessen `vos module validate` lehnt `contract` ab, also lässt `scripts/catalog-sign` die Repo-Module bis zum Anheben von `packaging/catalog-floor` weg („nothing to sign“). Das Anheben ist laut Spec nicht im Umfang; so steht es auch in der Doku.
- Der Kern lehnt `rotated` mit ungültigem Fingerabdruck als `ErrInvalid` ab; Einträge in `too_new` mit ungültiger ID, Version oder ungültigem Herausgeber fallen weg.
- `browser_origins` wurde bewusst nicht hinzugefügt. CLAUDE.md und `.claude/` mussten nicht geändert werden.

## Runde 2
Status: FERTIG
Commits: d5d09baad Detect key rotations from state and tighten catalog format 2
Geändert:
- `core/internal/modules/publishers.go`: Neues `syncKey` vergleicht nach jedem Abrufversuch (ok, `not_newer`, Fehler, keine Antwort) den Fingerabdruck aus `GET /v1/publishers` (nur `source: browser`) mit `module_publishers.fingerprint`. Eine Abweichung geht an `keyRotated`, das jetzt nur bei einer echten Abweichung handelt; das ist idempotent, also genau einmal. `rotated` der Antwort zählt nur noch, wenn der Supervisor nicht erreichbar ist. Tests `TestFetchKeyRotatedFromState` (verlorene Antwort, CLI-Import mit folgendem `not_newer`, CLI-Import bei nicht erreichbarem Anbieter, Antwort ohne `rotated`) und `TestFetchKeyNotRotated` (Herausgeber aus `/etc`, dem Supervisor unbekannt).
- `core/internal/supervisor/publisher_replacement.go`, `publisher_store.go`: `<p>.replacement` hat jetzt zwei Zeilen: Ersatzschlüssel und den Schlüssel, für den er angekündigt wurde. Die Datei zählt nur, solange dieser in `<p>.json` steht; das deckt einen Rest von 2026.12.5 und einen abgebrochenen Wechsel ab. Ein Wechselkatalog, der den abgelösten Schlüssel als neuen Ersatz nennt, wird abgelehnt (`replacement_key is the key replaced`). Tests: neuer Schritt in `TestReplacementKey`, neuer Test `TestReplacementKeyStale`.
- `core/internal/supervisor/signedcatalog.go`: Format 2 liest oben und in jedem Eintrag zuerst die Feldnamen (`checkNames2`/`objectFields`). Doppelte Namen und bekannte Namen in anderer Schreibweise machen den Katalog ungültig. `mergePublishers` hat ein neues Argument `reserved`. Tests: 5 neue Fälle in `TestCatalogFormat2`.
- `core/internal/supervisor/catalog.go`: `too_new` von Dritten folgt dem Vorrang: Der Eintrag fehlt, wenn VereinOS die ID anbietet (auch nur als `too_new`) oder ein anderer Herausgeber sie installiert hat. IDs, die vereinos nur als `too_new` anbietet, bleiben reserviert. Test `TestTooNewPublisherRule`.
- `scripts/catalog-sign`: Das Muster ist auf `*"needs a newer VereinOS"*` eingeengt. Neuer Testfall „broken contract“, der mit „refused by the core“ endet.
- `web/app/src/components/module-catalog.tsx`, Locales: Die Zeile nennt bei Dritten den Herausgeber (`tooNewFrom`), die Liste folgt dem Herkunftsfilter, darunter steht einmal ein Hinweis auf „Verwaltung → System“ (`tooNewHint`). Bei nicht leerer Liste lautet der Leer-Satz „Zurzeit gibt es kein weiteres Modul zum Hinzufügen.“ (`emptyTooNew`). vitest von 4 auf 7 Tests erweitert.
- `core/internal/i18n/locales/{de,en}.json`: Der Text der Mitteilung `key_rotated` ist so umformuliert, wie im UX-Befund 3 vorgeschlagen.
- Doku:
  - `module-anbieten.md`: Absatz zum ungültigen Eintrag umgestellt; Regel zu den Feldnamen; neuer Ersatzschlüssel nach dem Wechsel.
  - `supervisor-schnittstelle.md`: Vorrang für `too_new` und reservierte IDs; Feldnamen; Bindung von `.replacement`; Ablehnung des abgelösten Schlüssels; zustandsbasierte Erkennung im Kern; Rückweg auf 2026.12.5 nach Modul-Updates.
  - `pruefprotokoll.md`: Auslöser der Aktion angepasst.
  - Hilfe de/en: Halbsatz zu Anbietern auf dem Server.
Prüfungen:
- `./scripts/check` grün.
- `./scripts/browsercheck --core` rot: 331 bestanden, 2 fehlgeschlagen, beide `core/kalender` (desktop-hell, desktop-dunkel). Ein zweiter Lauf nur mit `--flow kalender` (20:08 UTC) scheitert in allen vier Projekten an derselben Stelle. Fehler: „Versammlung …“ ist nach „Termin anlegen“ in der Monatsansicht nicht als Knopf sichtbar; die Tagesliste zeigt „Am Mittwoch, 16. Dezember steht nichts an.“, obwohl das Raster den Termin zeigt.
  - Ursache liegt außerhalb dieses Jobs und hängt von der Uhrzeit ab: Der Dialog legt als Standard heute 19:00–21:00 Ortszeit an (`web/app/src/components/club-event-dialog.tsx:45`). Am Abend, wenn der Termin schon begonnen hat, fehlt er in der Tagesliste.
  - Dieser Job ändert keinen Kalender-Code. Im ersten Lauf bestanden die mobilen Projekte, die früher am Abend liefen. Das Code-Review von Runde 1 hatte tagsüber 333 bestanden.
Review-Punkte:
- Security 1 / Code 1 (mittel, Erkennung über den Zustand): behoben.
- UX 1 (Absatz umstellen): behoben.
- UX 2 (was tun, Leer-Satz): behoben. Der in der Spec festgelegte Zeilentext für VereinOS bleibt unverändert.
- Security niedrig 2 (abgelöster Schlüssel als Ersatz): behoben, mit Testschritt und Satz in `module-anbieten.md`.
- Security niedrig 3 (doppelte Namen, Schreibweise): behoben für Format 2. Format 1 bleibt unverändert, weil es das Format von 2026.12.5 ist.
- Security niedrig 4 / UI niedrig 2 (Vorrang, Herausgeber nennen, Filter): behoben.
- Code niedrig 2 (`.replacement` an den Schlüssel binden): behoben.
- Code niedrig 3 (Rückweg 2026.12.5): dokumentiert.
- Code niedrig 4 (zu neue ID von vereinos reserviert): behoben.
- Code niedrig 5 (kaputte `.replacement` nur im Log sichtbar): auf Wunsch des Koordinators nicht bearbeitet, kommt in den Backlog.
- Code niedrig 6 (Muster in `catalog-sign`): behoben.
- UI niedrig 1 (Leer-Satz): behoben.
- UX niedrig 3 (Text der Mitteilung) und 4 (Halbsatz in der Hilfe): behoben.
Hinweise für Reviewer:
- `syncKey` fragt bei jedem Abruf zusätzlich `GET /v1/publishers` ab, einmal je Abo und Stunde. Ist der Supervisor dafür nicht erreichbar, zählt der Fingerabdruck aus `rotated`. Da `keyRotated` jetzt mit dem gespeicherten Wert vergleicht, entstehen keine doppelten Einträge.
- Eine Datei `.replacement` im einzeiligen Format aus Runde 1 gilt jetzt als unbrauchbar. Das ist unkritisch, weil Runde 1 nie veröffentlicht wurde.
- Die Prüfung der Feldnamen gilt nur für die oberste Ebene und die Einträge von Format 2. Das Manifest prüft wie bisher `manifest.Parse`.
