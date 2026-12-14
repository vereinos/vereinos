## Runde 1
Status: FERTIG
Commits: 30cda32 Offer module updates in the overview with an old/new comparison
Geändert:
- `core/internal/supervisor/catalog.go`: `CatalogModule` um `image`, `ingress_path`, `unsupported`, `previous` (`CatalogPrevious`); `updateOffer` füllt sie aus der gespeicherten `module.json` (unlesbar: `previous` nur mit `version` aus `state.json`, kein Update).
- `core/internal/supervisor/update_job_test.go`: Tabellentest `TestCatalogUpdateFields` um nicht installiert, gleich, `permissions`/`egress`/`image` geändert, neue `database` (`unsupported: ["database"]`), unlesbares Manifest; Vergleich per `reflect.DeepEqual` inkl. `previous`.
- `core/internal/supervisor/jobs_test.go`: die Prüfung „Katalog zeigt kein Image“ ist jetzt „kein Digest (`sha256:`/`@`), kein Pfad“, weil der Image-Name laut Spec gezeigt wird.
- `core/internal/manifest/manifest.go` (+Test): `ValidImage` exportiert, damit der Kern den Image-Namen wie das Manifest prüft.
- `core/internal/modules/jobs.go`, `manage.go` (+Tests): Felder durchreichen und prüfen (Image-Format, `ingress_path` genau bei `ingress` und gültig, `unsupported` nur `database`/`ingress` je einmal und leer ohne Installation, `previous` genau bei `installed`, `previous.version` = `installed_version`, Image/Pfad/Rechte gültig); ungültige Einträge fallen wie bei den bestehenden Prüfungen mit Log-`problem` weg (das ist das bestehende „invalid“-Verhalten des Katalogs, kein `invalid_response` für die ganze Antwort).
- `core/cmd/vos-core/modules_wiring_test.go`: Fake-Supervisor liefert die neuen Felder.
- `web/app/src/lib/modules.ts` (+Test): `CatalogModule`/`CatalogPrevious`, strenge Prüfung in `toCatalog`, `updateModule` (schickt `{version, manifest_sha256, consent}`, `consent` ohne `database`), `not_newer` in `JOB_CODES`, `dismissedUpdate`/`dismissUpdate` (`localStorage` `vos.moduleUpdate.dismissed.<id>` = Version, mit try/catch).
- `web/app/src/components/module-update-dialog.tsx` (neu): Assistent mit Versionssprung, Neustart-/Sicherungshinweis, „Was sich ändert“ je Art, Erklärung bei `unsupported` (nur „Schließen“ + Hilfe), Später / Jetzt nicht / Jetzt aktualisieren bzw. Zustimmen und aktualisieren, Fehler unter den Knöpfen mit Fokus und `aria-describedby`.
- `web/app/src/components/module-dialogs.tsx`: `MANAGE_ERRORS` um `not_newer`, `not_installed`, `update_unsupported`; `ModuleMenu` mit optionalem Eintrag „Auf … aktualisieren“ und Pfeiltasten zwischen den Menüeinträgen.
- `web/app/src/pages/admin-modules.tsx`: Hinweis „Version … verfügbar“ und Knopf auf der Karte (gesperrt bei laufendem Auftrag oder `update` ≠ `''`, mit Grund), nach „Jetzt nicht“ im Menü ⋮ (Fokus geht dorthin), `update` mit `withReauth` → `track`, Katalog neu nach `catalog_differs` und nach Ende eines Update-Auftrags.
- `web/app/src/pages/admin-modules-update.test.tsx` (neu), `admin-modules*.test.tsx`: Akzeptanz 4 und Übersetzungsvollständigkeit de/en; Fixtures um die neuen Felder ergänzt.
- `web/e2e/flows/core/module-update.spec.ts` (neu), `module-aktionen.spec.ts`: neuer Ablauf; Katalog-Fixture um die neuen Felder ergänzt.
- `web/app/src/locales/{de,en}.json`: `modules.update.*`, neue `modules.errors.*`, Texte siehe unten.
- `docs/hilfe/{de,en}/module.md`: Abschnitt `{#aktualisieren}`, Absatz „Gesperrt“ angepasst.
- `docs/supervisor.md`: neue Katalogfelder, Verweise auf den Knopf statt „später“.

Prüfungen: `./scripts/check` – grün (Exit 0, `✓ all checks passed`, `# skipped 0`). Beim ersten Lauf scheiterte einmal `admin-terminal.test.tsx` („no intro“, Seite noch „Wird geladen …“) unter Last; isoliert und im zweiten/dritten Gesamtlauf grün, nicht von dieser Änderung berührt – vermutlich ein Timing-Flake.
`./scripts/browsercheck --core --flow core/module-update` – grün (Exit 0, 17/17, alle vier Varianten 360 px/Desktop × hell/dunkel; CSP, Konsole, axe ohne Befund). Hinweise ohne Fehler: Hilfelinks < 48 px hoch (bestehendes Muster), axe „color-contrast ungeprüft“ an `<code>` im Dialog (Hintergrund hinter dem Backdrop nicht bestimmbar). Bericht: `WT/.cache/browsercheck/20261112T075112Z`. `--flow core/module-aktionen` ebenfalls grün (5/5).

Texte (im e2e-Ablauf im Zusammenhang per Screenshot geprüft, geänderte/neue de-Fassung):
- `jobCodes.consent_required`: „Die neue Version ändert inzwischen anderes, als du zugestimmt hast. Es wurde nichts geändert; die installierte Version bleibt, wie sie ist. Öffne „Auf … aktualisieren“ auf der Karte noch einmal und prüfe, was sich ändert.“ (erste Fassung sagte „Öffne „Aktualisieren““ – im Screenshot verwechselbar mit dem Neu-laden-Knopf, darum korrigiert)
- `jobCodes.update_not_supported`: verweist jetzt auf den Knopf „Auf … aktualisieren“ statt „kommt später“.
- `jobCodes.not_newer` (neu), `jobCodes.update_unsupported` („eigene Oberfläche“ präzisiert).
- `errors.not_newer`, `errors.not_installed`, `errors.update_unsupported` (neu); `errors.catalog_differs` unverändert (passt im Assistenten).
- `locked.updating`/`locked.restorePending`: nennen jetzt auch „Aktualisieren“.
- `job.update`/`updated`/`updateFailed` unverändert (im Screenshot geprüft, passen).

Review-Punkte: – (Runde 1)

Hinweise für Reviewer:
- Hilfe: `module.md` darf höchstens 60 Zeilen haben (`docs/hilfe/hilfe_test.go`, Grenze wurde früher bewusst von 70 gesenkt). Darum ist `#aktualisieren` ein einziger Absatz, und im Abschnitt `#verbinden` sind drei Leerzeilen um die Code-Blöcke entfallen (in CommonMark gleiche Ausgabe). Grenze nicht angehoben.
- Bei `unsupported` bietet der Assistent laut Spec nur „Schließen“; der Hinweis bleibt daher auf der Karte stehen (kein „Jetzt nicht“). Bewusst so übernommen; ggf. UX-Frage für eine Folge.
- Fehler im Assistenten: Fokus geht auf die Fehlermeldung (Spec „Fokus dorthin“), der Bestätigungsknopf ist zusätzlich per `aria-describedby` damit verbunden.
- Bietet der Katalog nach `catalog_differs` kein Update mehr, zeigt der Assistent „Der Katalog bietet … gerade keine neuere Version an.“ mit nur „Schließen“ (zusätzlicher Text `modules.update.gone`).
- `previous.image` darf `""` sein (nur wenn die gespeicherte `module.json` unlesbar ist; dann `update_available: false`).
- Keine Kern-Migration, 0039 bleibt frei; keine neue Abhängigkeit.

## Runde 2
Status: FERTIG
Commits: 205f478 Wrap update dialog buttons, refuse duplicate permissions
Geändert:
- `web/app/src/components/module-update-dialog.tsx`: `wrapButtonClass` an allen Knöpfen (Später, Jetzt nicht, Jetzt aktualisieren/Zustimmen und aktualisieren, Schließen); bei `unsupported` zusätzlich „Jetzt nicht“ (legt die Version wie im normalen Fall pro Gerät beiseite, Fokus danach aufs Menü ⋮); Doc-Kommentar ergänzt.
- `web/app/src/pages/admin-modules-update.test.tsx`: unmögliches Update zeigt „Jetzt nicht“ und „Schließen“ (Schließen lässt den Hinweis stehen); neuer Test „Jetzt nicht“ beim unmöglichen Update (Hinweis weg, `localStorage`, Fokus aufs Menü, kein POST); neuer Test, dass alle Dialogknöpfe in beiden Fällen die Umbruchklasse tragen; Fixture des Erfolgsfalls ohne das unmögliche `database` in `consent`.
- `web/e2e/flows/core/module-update.spec.ts`: `buttonsWrapAt360` setzt bei 360 px in jeden Dialogknopf einen langen Text und prüft, dass er im Dialog bleibt und nicht überläuft (Imkerei: 3 Knöpfe, Kasse/unmöglich: 2); „Jetzt nicht“ beim unmöglichen Update nimmt den Hinweis von der Karte, Fokus aufs Menü. Gegenprobe: ohne `wrapButtonClass` scheitert die Prüfung in allen vier Varianten.
- `core/internal/manifest/manifest.go` (+Test): `Validate` lehnt doppelte `permissions` ab („permissions: … is listed twice“, wie `provides.rights`).
- `sdk/module.schema.json` (+`TestSchemaRefusesDuplicatePermission`): `permissions` mit `uniqueItems`, damit Editor-Schema und Kern übereinstimmen.
- `core/internal/oidc/clients_test.go`: Fall „sorted without repeats“ ging von doppelten Rechten aus, die `Validate` jetzt ablehnt → „sorted“ ohne Wiederholung; `TestSetClientRejects` prüft, dass ein doppeltes Recht abgelehnt wird.
- `web/app/src/lib/modules.ts` (+Test): `updateModule` schickt `consent` unverändert, Filter auf `database` entfernt (Begründung unten); Kommentar angepasst.
- `web/app/src/pages/admin-modules.tsx`: JSDoc über `ModuleActions` umgebrochen.
- `docs/hilfe/{de,en}/module.md`: beim unmöglichen Update „**Jetzt nicht** und **Schließen**“; Zeilenzahl unverändert (60).

Prüfungen: `./scripts/check` – grün (Exit 0, `✓ all checks passed`, `# skipped 0`), Protokoll `WT/.cache/check-r2.log`. `vos module validate modules/*/module.json` – beide Manifeste (chat, imkerei) weiter gültig.
`./scripts/browsercheck --core --flow core/module-update` – grün (Exit 0, 17/17, vier Varianten), Bericht `WT/.cache/browsercheck/20261112T080332Z`. Hinweise wie Runde 1 (axe ungeprüft 2, Ziele < 48 px mobil 3 = Hilfelinks).

Review-Punkte:
- ui 1 [mittel] `wrapButtonClass` an allen Knöpfen: behoben, mit Unit-Test und e2e-Prüfung bei 360 px mit langem Text.
- ui 2 [niedrig] Hilfelink-Zielfläche: laut Auftrag nicht in dieser Runde (eigener Backlog-Punkt).
- ui 3 [niedrig] axe an `<code>`: laut Auftrag keine Änderung.
- security 1 [niedrig] doppelte `permissions`: behoben in `manifest.Validate` und im Schema, mit Tests.
- ux 1 [niedrig] „Jetzt nicht“ beim unmöglichen Update: behoben, mit Unit- und e2e-Test, Hilfe angepasst.
- ux 2/3 [niedrig] Hilfe-Absatz, Optik des Hinweises: laut Auftrag nicht nötig.
- code 1 [niedrig] JSDoc umgebrochen: behoben.
- code 2 [niedrig] doppelte `consent`-Filterung: vereinfacht, der Filter ist weg. Begründung: Der Supervisor (`checkChanges`) verlangt, dass `consent` genau seiner Liste `consentChanges` entspricht, und die enthält `database`. Ein herausgefilterter Eintrag hätte also nie geholfen, sondern nur zu `consent_required` geführt. Eine Änderung von `database` steht außerdem immer in `unsupported`, dann gibt es keinen Bestätigungsknopf, und der Kern lehnt `database` im Request mit `409 update_unsupported` ab.

Hinweise für Reviewer:
- Stabilität: Gespeicherte Manifeste werden an mehreren Stellen erneut mit `manifest.Parse` gelesen (OIDC-Clients, Ingress-Routen, Supervisor-Status/Backup/Katalog). Ein schon installiertes Modul mit doppeltem Recht würde nach diesem Wechsel dort als ungültig gelten. Bekannt ist keines: Beide Modul-Manifeste im Repo sind sauber, und Katalog-Manifeste stammen von VereinOS. Wie bei der früheren Prüfung auf doppelte `provides.rights` gibt es daher keine Übergangsregel.
- Die e2e-Prüfung bei 360 px ersetzt die Beschriftung kurz per DOM und stellt sie wieder her. Danach schließt der Dialog sofort, React rendert diese Knöpfe also nicht mehr neu.
- Beobachtung am Werkzeug, nicht in diesem Diff: Im ersten Lauf dieser Runde scheiterte `buttonsWrapAt360` in allen vier Varianten (Selektor `[role="dialog"]` passt nicht auf das native `<dialog>`). `./scripts/browsercheck` meldete trotzdem „grün (Exit 0)“, 4/4. Die Tabelle zählt offenbar nur die `vos.check`-Schritte, nicht fehlgeschlagene Playwright-Tests. Protokoll damals `WT/.cache/browsercheck-r2.log` (überschrieben), Gegenprobe `WT/.cache/browsercheck-neg.log` zeigt dasselbe Muster. Das wäre ein eigener Backlog-Punkt.
