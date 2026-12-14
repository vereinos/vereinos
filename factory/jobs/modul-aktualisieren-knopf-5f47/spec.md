# Modul aktualisieren in der Modulübersicht, Assistent mit Vergleich alt/neu (Module #20b-ii-c)

## Ziel
Seit 20b-ii-a/b können Kern und Supervisor ein Modul-Update mit Zustimmung ausführen (`POST /api/v1/modules/{id}/update`), aber die Administration hat dafür keinen Knopf. Danach zeigt die Karte eines Moduls ein verfügbares Update. Ein kurzer Assistent erklärt in Alltagsbegriffen, was sich ändert, holt die frische Bestätigung ein und zeigt Fortschritt und Ergebnis. Updates, die nicht gehen (Datenbank, Oberfläche kommt/geht), erklärt er vorher, statt sie scheitern zu lassen.

## Umfang
- **Katalog um die alten Werte ergänzen** (nötig für „alt → neu“, heute liefert der Katalog nur die neuen Werte und die Arten der Änderung):
  - Supervisor `GET /v1/catalog` (`core/internal/supervisor/catalog.go`, `CatalogModule`): neue Felder `image` (Image-Name ohne Digest), `ingress_path` (`""` ohne Oberfläche), `unsupported` (Ergebnis von `unsupportedChanges`, `[]` ohne Installation) und `previous` (`null` ohne Installation, sonst `{version, image, egress, ingress_path, permissions}` aus der gespeicherten `module.json`, wie schon für `consent` gelesen).
  - Kern (`core/internal/modules/jobs.go`, `manage.go`): Felder durchreichen und prüfen (`previous` genau dann gesetzt, wenn `installed`; `unsupported` nur Werte `database`/`ingress`). `provides` bleibt ohne Detail (nur „ändert sich“).
- **Web-Bibliothek** `web/app/src/lib/modules.ts`: `CatalogModule` mit `image`, `ingressPath`, `unsupported`, `previous`. `updateModule(id, version, manifestSha256, consent)` → `POST …/update` mit `{version, manifest_sha256, consent}` (`consent` = genau `entry.consent` ohne `database`). `not_newer` in `JOB_CODES`. In `MANAGE_ERRORS` (`module-dialogs.tsx`) zusätzlich `not_newer`, `not_installed`, `update_unsupported` mit Text unter `modules.errors.*`.
- **Karte** (`admin-modules.tsx`, `ModuleActions`): Bei `entry.updateAvailable` steht auf der Karte „Version {{version}} verfügbar“ und der Knopf **„Auf {{version}} aktualisieren“**. Annahme: nicht nur „Aktualisieren“, weil die Seite schon einen Knopf „Aktualisieren“ (Neu laden, `refresh`) hat. Gesperrt wie die anderen Aufträge (laufender Auftrag, `update` ≠ `''`, Supervisor nicht `ok`, ohne `core.modules.manage` unsichtbar).
- **Assistent** `ModuleUpdateDialog` (neu, `web/app/src/components/module-update-dialog.tsx`), Muster: Installations-Zustimmung in `module-dialogs.tsx` (Fehlerort, Fokus), Bestätigung über `useReauth`.
  - Kopf: Name, „Version alt → neu“; Hinweis, dass das Modul kurz neu startet und Module mit Datenbank vorher gesichert werden.
  - Abschnitt „Was sich ändert“ nur bei nicht leerem `consent`, je Art ein Eintrag in Alltagsbegriffen: `permissions` → „bekommt neu“ / „verliert“ mit Texten aus `permissionLabelKey` (unbekannte als `<code>`); `egress` → „darf künftig ins Internet“ bzw. „darf nicht mehr ins Internet“; `ingress` → „Adresse der eigenen Oberfläche: alt → neu“ (bei gleichem Pfad: „interne Verbindung zur Oberfläche ändert sich“); `provides` → „ändert, was es VereinOS anbietet (eigene Rechte, Benachrichtigungen, Kacheln, Zähler, Exporte)“; `image` → „Programm kommt aus einer anderen Quelle“ mit altem und neuem Image-Namen als `<code>`. Ohne `consent`: „Rechte und Internetzugang bleiben gleich.“
  - Bei nicht leerem `unsupported`: Erklärung (eigener i18n-Text je Art), kein Bestätigungsknopf, nur „Schließen“ und Hilfelink.
  - Knöpfe: **„Jetzt aktualisieren“** (bei `consent` Text „Zustimmen und aktualisieren“), **„Später“** (schließt, Hinweis und Knopf bleiben auf der Karte), **„Jetzt nicht“** (schließt; der Hinweis „Version … verfügbar“ verschwindet für genau diese Version auf diesem Gerät, `localStorage` `vos.moduleUpdate.dismissed.<id>` = Version; der Knopf wandert ins Menü ⋮ der Karte, dort jederzeit wieder startbar). Annahme: keine Erinnerung auf dem Schreibtisch (bräuchte eine Desk-Quelle, siehe Später).
  - Ablauf wie `setUp`: `withReauth(updateModule …)` → `track(job)` → bestehende `JobProgress`/`JobOutcome` mit Texten für `action: 'update'`. Nach dem Ende des Auftrags lädt die Seite auch den Katalog neu. `catalog_differs` lädt den Katalog neu, der Assistent zeigt den Fehler und die neuen Angaben. Fehler synchron im Assistenten unter den Knöpfen, Fokus dorthin; Abbruch der Bestätigung lässt den Assistenten offen.
- **Texte gegenlesen** (de + en, `locales/*.json`): `modules.jobCodes.consent_required` (nicht mehr „geht hier noch nicht“, sondern: Änderungen passten nicht mehr zur Zustimmung, Assistent erneut öffnen), `update_not_supported` (auf den neuen Knopf verweisen statt „kommt später“), `update_unsupported`, `not_newer`, `catalog_differs`, Ergebnis-/Fortschrittstexte für `update`. Der Builder prüft jeden dieser Texte im e2e-Ablauf im Zusammenhang (Screenshot im browsercheck-Bericht) und nennt Änderungen in `build.md`.
- **Hilfe** `docs/hilfe/{de,en}/module.md`: neuer Abschnitt `{#aktualisieren}` (Knopf, was der Vergleich bedeutet, Sicherung vorher, Rollback, „Später“/„Jetzt nicht“, nicht mögliche Updates); Absatz „Gesperrt“ anpassen. Hilfelink im Assistenten.
- **Doku** `docs/supervisor.md`: neue Katalogfelder.
- Keine Kern-Migration; die reservierte **0039 bleibt frei**.

## Nicht im Umfang
- `update` als Terminal-Befehl mit Bestätigung je Aktion (braucht Applet, Bestätigungsart mit Zustimmung im Terminal-Dialog; zu groß).
- Bindung des Transports an Hash/Digest. Erinnerung auf dem Schreibtisch. Updates mit Datenbank-/Oberflächenwechsel. Kern-Update per apt.

## Akzeptanzkriterien
1. Supervisor-Tabellentest `GET /v1/catalog`: nicht installiert (`previous: null`, `unsupported: []`), installiert ohne Änderung, mit geänderten `permissions`/`egress`/`image`, mit neuer `database` (`unsupported: ["database"]`). `previous` enthält die Werte der gespeicherten `module.json`.
2. Kern-Test: Felder werden durchgereicht; `previous` bei nicht installiertem Eintrag (oder fehlend bei installiertem) bzw. unbekannter `unsupported`-Wert ergibt `invalid_response` wie bei den bestehenden Prüfungen.
3. Vitest `modules.ts`: `updateModule` schickt genau `{version, manifest_sha256, consent}`; `toCatalog` liest die neuen Felder und lehnt Ungültiges ab; `not_newer` wird als Job-Code gelesen.
4. Vitest Seite/Assistent: Knopf nur bei `updateAvailable` und Recht; gesperrt bei laufendem Auftrag oder `update` ≠ `''`. Vergleich zeigt hinzukommende und wegfallende Rechte, Internetzugang, Image alt/neu. Bei `unsupported` kein Bestätigungsknopf. „Später“ lässt den Hinweis stehen, „Jetzt nicht“ blendet ihn für die Version aus und der Menüeintrag startet den Assistenten wieder; eine neuere Version zeigt den Hinweis erneut. Abbruch der Reauth lässt den Assistenten offen; `409 not_newer`/`catalog_differs`/`busy` zeigen ihren Text im Assistenten, `catalog_differs` lädt den Katalog neu.
5. e2e `web/e2e/flows/core/module-update.spec.ts` (page.route wie `module-aktionen.spec.ts`): Update mit Zustimmung bis `succeeded` (POST-Body geprüft, Fortschritt, Ergebnis, Katalog neu geladen); Auftrag `failed` mit `consent_required` und mit `not_newer` zeigt den übersetzten Text; unmögliches Update zeigt die Erklärung. `./scripts/browsercheck --core --flow core/module-update` ist grün (360 px/Desktop, hell/dunkel, CSP, Konsole, axe).
6. `./scripts/check` ist grün; `module-aktionen.spec.ts` und `admin-modules-manage.test.tsx` bleiben grün.

## Sicherheit & Datenschutz
- Rechte: unverändert `core.modules.manage` mit frischer Bestätigung im selben Aufruf (Kern `manage(true, …)`); die Oberfläche blendet nur aus, prüfen tut der Kern.
- Bindung: Die Oberfläche schickt genau Version, `manifest_sha256` und `consent` des angezeigten Eintrags; der Vergleich stammt aus denselben Katalogdaten. Abweichungen enden mit `catalog_differs`/`consent_required`, nie in einer anderen Version.
- Personenbezug: keine neuen Daten. `localStorage` enthält nur Modul-ID und Version. Prüfprotokoll wie in ii-b (`module.update_requested`, `module.update_consented`).
- Modulgrenzen: nur `core/internal/supervisor`, `core/internal/modules`, `web/app`, `web/e2e`, Doku. Kein Modul ändert sich. Image-Namen werden nur als Text (`<code>`), nie als Link gezeigt.

## Bedienung
- Assistent als Dialog mit „Später“ und „Jetzt nicht“ (siehe Umfang), alle Texte über i18n (de + en), Material-3-Tokens, Internetzugang mit demselben Symbol wie beim Installieren. Bei 360 px untereinander, Knöpfe umbrechend (`wrapButtonClass`).
- Fokus: beim Öffnen auf die Überschrift, Fehler unter den Knöpfen mit `aria-describedby`, nach Start auf den Fortschritt (wie `track`).

## Vorbild
Home Assistant: Add-on-Update-Dialog mit Versionssprung und Hinweis auf Sicherung vorher. YunoHost: Upgrade listet neue/entzogene Berechtigungen vor der Bestätigung. Wir übernehmen: Vergleich vor dem Knopf, Sicherung automatisch, Zustimmung nur für die gezeigte Version.

## Später
- `update` als Terminal-Befehl mit Bestätigung je Aktion (auch mit Zustimmung).
- Transport bindet zusätzlich Hash/Digest.
- Erinnerung „Modul-Update verfügbar“ auf dem Schreibtisch (Desk-Quelle, serverseitig gemerktes „Jetzt nicht“).
- Detailvergleich für `provides` (welche Rechte, Kacheln, Zähler genau).
