# Gäste 4a: Modul-Vertrag „Helfer je Mitglied“ (Manifest, Helferverzeichnis, Zustimmung)

## Ziel
Ein Modul wie die Imkerei kennt heute nur das Mitgliederverzeichnis; die Helfer, die ein Mitglied im Kern angelegt hat (Gäste und Mitglieder), sieht es nicht. Danach kann ein Modul mit Zustimmung der Administration Gast-Rechte anmelden (`provides.guest_rights`) und die Paare „Gastgeber – Helfer“ seiner Nutzer über `GET /api/v1/module/helpers` lesen. Damit kann Job 5 (Imkerei) den Helfer-Dialog mit Mitgliedern und eigenen Gästen bauen. Konzept: `docs/konzept-gastkonten.md` Abschnitte 6, 7, 10, E3, E10.

## Umfang
- **Manifest** (`core/internal/manifest`, `sdk/module.schema.json`): neue Kern-Berechtigung `HelpersRead = "core.helpers.read"` in `CorePermissions`; `Provides.GuestRights []string` (`json:"guest_rights,omitempty"`). Prüfung in `Validate`: jedes Recht steht in `provides.rights`, jedes höchstens einmal, höchstens 8, und mindestens ein Recht aus `provides.rights` bleibt außerhalb (sonst könnte kein Gastgeber Gast-Rechte vermitteln, E3). `ParseInstalled`: ungültige `guest_rights` in einem gespeicherten Manifest werden verworfen (leere Liste, Warnung wie bei `role_hints`), nie das ganze Manifest.
- **„Bestätigt“ (Annahme):** Bestätigte Gast-Rechte sind die `guest_rights` des gespeicherten Client-Manifests (`oidc_clients.manifest`). Es entsteht nur durch die Installation mit Zustimmung, die Übernahme eines zugestimmten Updates (`module_update_consents` → `UpdateManifest`) oder `vos-core oidc-client set`. Neue oder erweiterte `guest_rights` ändern `provides` und brauchen damit schon heute die Zustimmung `provides` (Supervisor `sameProvides` vergleicht das ganze `Provides`). Ein Transport ändert das gespeicherte Manifest nicht. Es gibt keine neue Tabelle und keine Migration.
- **Neues Paket `core/internal/helperdir`** nach dem Vorbild `memberdir`/`roledir`: `Path = "/api/v1/module/helpers"`, nur am Rückweg (`backchannel.go`, öffentlich `404`), `moduledir.Authorize(..., manifest.HelpersRead)`, `ETag`/`304`, `Cache-Control: private, no-cache`, keine Query (`400 invalid_request`), `405` mit `Allow: GET, HEAD`. Antwort `{"helpers":[{"host","sub","name","guest"}]}`, sortiert nach (`host`, `sub`), `host`/`sub` paarweise (`Clients.Subject`), `name` = Anzeigename des Helfer-Kontos.
- **Welche Paare:** jede Zeile aus `helper_relations`, für die alle Bedingungen gelten:
  (a) Das Konto des Gastgeber-Mitglieds ist aktiv (`kind='regular'`, `disabled_at IS NULL`).
  (b) Das Helfer-Konto ist aktiv.
  (c) Das Gastgeber-Konto hat vereinsweit (`roles.HasRight`) mindestens ein Recht aus `provides.rights` des Moduls, das nicht in `guest_rights` steht.
  (d) Helfer mit `kind='guest'` stehen nur darin, wenn das gespeicherte Manifest nicht leere `guest_rights` hat. Mitglied-Helfer stehen immer darin.
  Ein Modul ohne `provides.rights` bekommt eine leere Liste. Keine Konto- oder Mitglieds-IDs, keine `note`, keine Geräte, kein Haupt-Gastgeber.
- **SDK:** `sdk/contracts/vos-helpers.v1.json` (in `contracts.go` registriert), Abschnitt „Helferverzeichnis“ in `sdk/kern-erreichen.md` mit diesen Regeln:
  - Mehrfacheinträge eines Gasts nicht anzeigen.
  - Freigaben nur an `sub` aus dem eigenen Paar (Aufrufer = `host`).
  - Fehlt ein Paar, endet die Freigabe beim nächsten Abgleich (wie beim Mitgliederverzeichnis).
  - `vos_guest` kommt mit Job 4b.
  - Abschnitt „Gast-Rechte“ in `sdk/pflicht-endpunkte.md` bzw. neben `role_hints`: nur Rechte, die ohne Objektfreigabe eines Mitglieds keinen Zugriff geben.
  `sdk/vosconform`: prüft die Schema-Treue einer Beispielantwort und `guest_rights` ⊆ `rights`.
- **Zustimmungsdialog** (`web/app/src/components/module-dialogs.tsx`, `module-update-dialog.tsx`, `lib/modules.ts`, Locales de/en):
  - Die Berechtigung `core.helpers.read` heißt „Helfer der Nutzer sehen: wer mit wem zusammenarbeitet, auch Gäste“.
  - Bei nicht leeren `guest_rights` zeigt der Dialog einen eigenen Abschnitt „Gäste“ mit den Rechtenamen (`right_names`) und dem Hinweis „Gastgeber können Gästen diese Rechte geben, nur an Dingen, die sie selbst freigeben“.
  - Beim Update nennt die Zustimmung `provides` neu hinzugekommene Gast-Rechte einzeln („Neue Gast-Rechte: …“).
  - Die Katalog-API liefert dafür `guest_rights` für den Katalog-Eintrag und für `previous`.
- **Datenschutz-Doku:** `records.Core` Eintrag `helpers`: „später“ → Übermittlung an Module mit `core.helpers.read`, auch Beziehungen zwischen Mitgliedern. Dazu `docs/datenschutz/gaeste.md` und `docs/datenschutz/mitgliederverzeichnis.md` (Verweis).

## Nicht im Umfang
Job 4b:
- OIDC-Codes für Gäste
- berechnete Gast-Rechte in `access.ModuleVisible` und `vos_rights`
- Claim `vos_guest`
- Leiste für Gäste in Kern und `topbar.v1` mit Menü „Mein Gastzugang“
- Weiterleitung von der Warteseite ins Modul

Auch nicht hier: die Imkerei-Umstellung (Job 5), Pflege und Inaktivität (Job 6), Rechte mit Geltungsbereich (VS T4: dort gilt nur ein vereinsweites Recht).

## Akzeptanzkriterien
1. `manifest.Validate` (tabellengetrieben):
   - Lehnt ab: `guest_rights` mit einem Recht außerhalb `provides.rights`, doppelten Einträgen, mehr als 8 Einträgen und `guest_rights == provides.rights`.
   - Akzeptiert `["x.helfen"]` bei `rights: ["x.lesen","x.helfen"]`.
   - `core.helpers.read` ist als Berechtigung gültig.
2. `ParseInstalled` mit ungültigen `guest_rights` liefert das Manifest mit leeren `guest_rights` und den Hinweis auf das Feld.
3. `./scripts/go-run go run ./core/cmd/vos module validate modules/*/module.json` bleibt grün; `sdk/module.schema.json` beschreibt `guest_rights`.
4. `helperdir`-Tests:
   - Über die öffentliche Adresse antwortet der Endpunkt mit `404`.
   - Ohne bzw. mit falschem Secret: `401 invalid_client`. Ohne `core.helpers.read` im gespeicherten Manifest: `403`.
   - Zweiter Abruf mit `If-None-Match`: `304`. Query: `400`. `POST`: `405`.
5. Inhalt (Testdaten Gastgeber A mit Modulrecht, Gastgeber B ohne, Gast G, Mitglied M als Helfer von A, G Helfer von A und B):
   - Ohne `guest_rights`: nur (A, M).
   - Mit `guest_rights`: (A, M) und (A, G) mit `guest: true`, nicht (B, G).
   - Gesperrtes Helfer- oder Gastgeber-Konto: Paar fehlt.
   - Hat A nur ein Recht aus `guest_rights`: keine Paare von A.
   - Kennungen sind paarweise: dasselbe Konto hat in zwei Modulen verschiedene `sub`.
   - Sortierung stabil.
6. Die Antwort enthält keine Konto- oder Mitglieds-ID, keine `note` und keine Gerätedaten (Test prüft die JSON-Schlüssel gegen `vos-helpers.v1`). Logs enthalten nur Modul, Anzahl und Status.
7. Bestätigung: Ein Update, das `guest_rights` erweitert, meldet im Supervisor-Vergleich die Zustimmung `provides`. Bis zur Übernahme liefert `helperdir` die Gäste nach den alten gespeicherten `guest_rights`. Test: gespeichertes Manifest ohne `guest_rights`, Katalog mit `guest_rights` → keine Gast-Einträge.
8. Oberfläche (vitest):
   - Der Installationsdialog zeigt den Abschnitt „Gäste“ mit Rechtenamen und den Text zu `core.helpers.read`.
   - Der Update-Dialog listet neue Gast-Rechte unter `provides`.
   - Ohne `guest_rights` fehlt der Abschnitt.
   - Alle Texte in de und en.
9. `sdk/vosconform` prüft eine Beispielantwort gegen `vos-helpers.v1`; Testdatei unter `sdk/testdata`.
10. `./scripts/check` ist grün; `./scripts/browsercheck --core` hat keine neuen Befunde im Modul-Dialog.

## Sicherheit & Datenschutz
- Eigene Berechtigung mit Zustimmung bei Installation und Update. Ohne sie gibt es kein Helferverzeichnis.
- Das Modul sieht nur Paare von Gastgebern, die im Modul mit einem Nicht-Gast-Recht arbeiten. Gäste sieht es nur bei bestätigten `guest_rights`. Damit gibt ein kompromittiertes Modul keinen vereinsweiten Beziehungsgraphen preis.
- Paarweise Kennungen, nur Anzeigename und `guest`. Beziehungen zwischen Mitgliedern sind ein neues Datum über Mitglieder; Dialog und Verzeichnis nennen es.
- Der Kern speichert nichts Neues und schreibt keinen Prüfprotokoll-Eintrag je Abruf; die Erteilung steht in `oidc.client_set` (`permissions`).
- Löschfristen bleiben die der Beziehung, die das Modul nach dem Abgleich (Job 5: 30 Tage `missing_since`) übernimmt.
- Fail-closed: Ein ungültiges gespeichertes `guest_rights` zählt als leer. Ein Fehler bei `HasRight` führt zu `500`, nie zu einer ungefilterten Liste.
- Modulgrenze: Module erreichen die Daten nur über `sdk/`-Vertrag und Rückweg.

## Bedienung
Kein Assistent. Der bestehende Installations- und Update-Dialog bekommt den Abschnitt „Gäste“ und den Berechtigungstext, mit Material-3-Tokens und Texten über i18n (de, en), 360 px zuerst.

## Vorbild
- Intern `memberdir`/`roledir` (Rückweg, ETag, paarweise `sub`).
- YunoHost: Jede App meldet ihre Rechte an, und die Administration entscheidet bei der Installation, ob die Gruppe „visitors“ sie bekommt. Wir übernehmen das Prinzip: Gast-Zugang gibt es nur, wenn die Administration ihn für die App ausdrücklich bestätigt hat.

## Später
- **Job 4b:**
  - `access.ModuleVisible` mit berechneten Gast-Rechten (Modul aktiv, bestätigte `guest_rights`, Gastgeber mit vereinsweitem Nicht-Gast-Recht).
  - OIDC-Code für Gäste statt `guest_not_allowed`.
  - `vos_rights` für Gäste nur aus `guest_rights`.
  - `vos_guest: true` in ID-Token und UserInfo, auch in `claims_supported`.
  - Leiste im Kern für Gäste.
  - `topbar.v1`: Eintrag für das Gast-Menü „Abmelden“/„Mein Gastzugang“ in `web/topbar`.
  - Weiterleitung von `guest-start.tsx` ins Modul (eins → dorthin, mehrere → zuletzt genutztes).
- Job 5: Imkerei mit `core.helpers.read`, `imkerei.helfen` in `guest_rights`, Helfer-Dialog mit „Meine Helfer“ vor den Mitgliedern.
