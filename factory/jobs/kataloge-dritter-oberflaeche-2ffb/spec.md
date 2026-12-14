# Module #20b-iii-b – Herausgeber in der Oberfläche, Installation Dritter über den Socket
## Ziel
Die Administration kann Module aus Katalogen Dritter heute nur über die Kommandozeile installieren und sieht in der Oberfläche nicht, von wem ein Modul stammt. Danach zeigen Modulübersicht und Dialoge den Herausgeber, Kern und Supervisor binden Installation und Update an den Herausgeber, den die Person gesehen hat, und Module Dritter lassen sich nach einer deutlichen Warnung „nicht von VereinOS“ über die Oberfläche installieren. Damit ist 20b-iii fertig.

## Umfang
- **Supervisor** (`core/internal/supervisor`, nur Herausgeber-Teile; Update-/Rückweg-Code von `rueckweg-schnappschuss-0668` nicht umbauen):
  - `jobRequest` bekommt `Publisher *string` (`json:"publisher"`), Pflicht bei `install` und `update` und nur dort (`validBinding`: `vereinos` oder `validPublisher`), sonst 400 `invalid_request`.
  - `boundEntry`: Weicht `entry.publisherName()` von `*in.Publisher` ab → 409 `catalog_differs` (wie Version/Hash), Warn-Log mit `publisher`. Die Sperre „install eines Dritten über den Socket“ entfällt.
  - `servedOnSocket`: Einträge Dritter werden auch für nicht installierte Module angeboten (Auswahl bleibt bei `mergePublishers`: VereinOS hat Vorrang, mehrdeutige IDs fallen weg, installierte IDs nur vom eigenen Herausgeber). Kommentare und Usage-Text anpassen.
  - Install-Auftrag: `installOptions.publisher` aus dem Eintrag setzen, damit `state.json` den Herausgeber bekommt und `checkPublisher`/Markierung greifen. Lehnt `installFromManifest` wegen `state.json` oder `secrets/<id>/publisher` eines anderen Herausgebers ab, trägt der Fehler den Code `publisher_differs` (statt `failed`).
  - Test für `remove` bei korruptem `state.json` (Befund aus `kataloge-dritter-3c67/review-code-2.md`): ohne `--purge` Exit ≠ 0, `modules/<id>` bleibt; mit `--purge --yes` läuft es durch.
- **Kern** (`core/internal/modules`):
  - `client.go`/`jobs.go`: `CatalogModule.Publisher`; der Katalog-Parser verlangt `publisher` = `vereinos` oder Herausgeber-Muster (gleiche Regel wie `validPublisher`, eigene Kopie im Kern, da Kern-Pakete sich nicht aus `supervisor` bedienen), sonst Eintrag weg mit Problem `publisher`. `JobRequest.Publisher`, `StartJob` sendet `publisher` bei install/update. `jobCodes` + `publisher_differs`.
  - `manage.go`: `catalogJSON.publisher`; Body von `/install` und `/update` verlangt `publisher` (gleiches Muster, sonst 400 `invalid_request`). `startJob` schreibt `publisher` in die Details der Audit-Einträge für install und update (Prüfprotokoll). Keine Migration: Ausstehende Updates (`updates.go`) speichern den Herausgeber nicht, das Audit reicht.
- **Oberfläche** (`web/app/src`):
  - `lib/modules.ts`: `CatalogModule.publisher` (geprüft wie im Kern), `installModule`/`updateModule` senden `publisher`; `JOB_CODES` + `publisher_differs`.
  - `pages/admin-modules.tsx`: Karten im Katalog und installierte Module zeigen den Herausgeber („VereinOS“ bzw. Name); Module Dritter zusätzlich mit Kennzeichen „Nicht von VereinOS“.
  - `components/module-dialogs.tsx` (Installations-Zustimmung): bei Dritten oben ein Warnhinweis (Material-3-Fehler-/Warn-Container, Tokens aus `web/ui`) „Dieses Modul stammt nicht von VereinOS, sondern von <Herausgeber>. VereinOS hat es nicht geprüft …“ mit Link auf die Hilfe. `components/module-update-dialog.tsx`: Herausgeber anzeigen, bei Dritten derselbe Hinweis kurz.
  - Fehlertext für `publisher_differs` (Auftrag gescheitert) und Texte über i18n, Quelle `locales/de.json` + `en.json`.
- **Hilfe:** `docs/hilfe/{de,en}/module.md` ist bei 60 Zeilen. Neue Seite `docs/hilfe/{de,en}/module-anbieter.md` (Herausgeber, was „nicht von VereinOS“ heißt, Vertrauen über `/etc/vereinos/allowed_signers`, Herausgeberwechsel nur über `remove --purge`), Eintrag in `HELP_PAGES` (`web/app/src/lib/help.ts`), in `module.md` höchstens ein Verweis (Grenze einhalten).
- **Doku:** `docs/supervisor.md` (Feld `publisher` im Auftrag, Socket installiert Dritte, Restrisiko „übernommener Kern“ Z. ~161, Satz „der Kern kennt diesen Code erst mit 20b-iii-b“ entfernen), `docs/datenschutz/pruefprotokoll.md` (Detail `publisher`).

## Nicht im Umfang
- `vos-supervisor catalog remove`, Katalog Dritter per URL, Anbieter über die Oberfläche eintragen (Vertrauen bleibt root-eigene Datei unter `/etc`).
- `publisher` im Auftrag `transport` (Updates prüft der Supervisor bereits mit `publisher_differs`).
- Herausgeber in der Datenbank des Kerns; Änderungen am Update-/Rückweg-Ablauf und an `packaging/`.

## Akzeptanzkriterien
1. Supervisor-Test: `POST /v1/jobs` install/update ohne `publisher` oder mit ungültigem Wert → 400 `invalid_request`; `publisher` bei `start`/`remove` → 400.
2. Supervisor-Test: install mit `publisher` ≠ Herausgeber des Eintrags → 409 `catalog_differs`, kein Pull.
3. Supervisor-Test: install eines nicht installierten Moduls von `acme` über den Socket mit passender Bindung läuft; `state.json` hat `publisher: "acme"`. `GET /v1/catalog` listet den Eintrag mit `publisher: "acme"`.
4. Supervisor-Test: Markierung `secrets/<id>/publisher` = `beta`, Install von `acme` über den Socket → Auftrag `failed` mit Code `publisher_differs`.
5. Supervisor-Test: korruptes `state.json`, `remove` ohne `--purge` scheitert, `modules/<id>` bleibt; mit `--purge --yes` erfolgreich.
6. Kern-Tests: Katalogeintrag mit fehlendem/ungültigem `publisher` fällt weg; `/install` und `/update` ohne `publisher` → 400; mit `publisher` geht er an den Supervisor und steht in den Audit-Details der Einträge `ActionInstallRequested`/`ActionUpdateRequested`; Job mit Code `publisher_differs` wird angenommen.
7. vitest: Katalogkarte zeigt Herausgeber; Installationsdialog eines Moduls von `acme` zeigt den Hinweis „Nicht von VereinOS“ mit Namen, eines von `vereinos` nicht; Request-Body enthält `publisher`; `publisher_differs` hat einen Text (de/en).
8. `docs/hilfe` Test grün (≤ 60 Zeilen je Seite, de/en gleiche Anker); `./scripts/check` grün; `./scripts/browsercheck` für den Dialog ohne neue Befunde.

## Sicherheit & Datenschutz
- Vertrauen in Dritte kommt weiter nur aus der root-eigenen `allowed_signers`-Datei und importierten, signierten Katalogen; der Kern kann weder Herausgeber hinzufügen noch einen anderen Herausgeber erzwingen (Supervisor prüft die Bindung selbst). Neues Restrisiko dokumentieren: Ein übernommener Kern kann jetzt auch Module eingetragener Dritter installieren, mit den Rechten aus deren signiertem Manifest.
- Herausgeberwechsel bei behaltenen Daten bleibt ausgeschlossen (Markierung, `publisher_differs`).
- `publisher` ist kein personenbezogenes Datum; im Audit wie `version`. Recht: `modules.manage` wie bisher. Kein Herausgebername als Pfad.

## Bedienung
- Kein neuer Assistent; bestehender Zustimmungsdialog mit „Abbrechen“. Der Hinweis für Dritte steht vor den Rechten, ist nicht wegklickbar und nutzt Rolle/Farbe aus den Tokens (kein reines Farbsignal, Text + Symbol). Alle Texte über i18n (de + en).

## Vorbild
YunoHost warnt vor Apps außerhalb des offiziellen Katalogs deutlich im Installationsschritt; Home Assistant/HACS kennzeichnet benutzerdefinierte Integrationen als „nicht von Home Assistant geprüft“. Übernommen: Warnung genau im Zustimmungsschritt, Herausgeber sichtbar an der Karte.

## Später
- Anbieter verwalten in der Oberfläche (nur lesend: eingetragene Herausgeber und Katalogstand), `catalog remove`, Katalog per URL.
