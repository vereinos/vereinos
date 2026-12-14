# Modul-Update über Socket und Kern-API, Aufträge an Version und Manifest-Hash gebunden (Module #20b-ii-a)

## Ziel
Ein Modul lässt sich bisher nur mit `vos-supervisor update` auf der Konsole aktualisieren. Install-Aufträge über den Socket lesen den Katalog außerdem neu und sind nicht an das Manifest gebunden, dessen Rechte die Administration gesehen hat (Befund 5 aus signierter-katalog-5643). Danach gibt es einen Update-Auftrag über Socket und Kern-API, die Modulübersicht erfährt `update_available`, und Install und Update laufen nur mit genau der gezeigten Version und dem gezeigten Manifest-Hash. Updates, die Zustimmung brauchen, und der Assistent folgen in ii-b und ii-c.

## Umfang
- **Manifest-Hash**: `manifest_sha256` = SHA-256 (hex, klein) über `entry.raw`, also genau die Bytes, die `GET /v1/catalog/{id}` als `manifest` liefert. Eine Hilfsfunktion im Supervisor (`catalog.go`), eine gleichwertige im Kern (`core/internal/modules`) über die Bytes von `CatalogManifest`.
- **Supervisor `GET /v1/catalog`** (`CatalogModule`): neue Felder `manifest_sha256`, `installed_version` (`""` ohne Installation), `update_available` (installiert, Katalogversion per `compareVersions` neuer, Pin vorhanden oder `--no-pull`), `consent` (Liste aus `consentChanges(installiert, Katalog)`, `[]` ohne Installation). Das gespeicherte Manifest liest der Supervisor wie in `updateModule`. Ist es unlesbar, kommt ein Log mit der ID, und `update_available` ist `false`.
- **Supervisor `POST /v1/jobs`**:
  - `install` verlangt jetzt `version` und `manifest_sha256`. `create` vergleicht beides mit dem Katalogeintrag und antwortet bei Abweichung synchron `409 catalog_differs`, ohne Auftrag. Installiert wird genau das schon geprüfte `entry.raw`.
  - Neue Aktion `update` (`ActionUpdate`) mit Pflichtfeldern `module`, `version` und `manifest_sha256`, sonst nichts. Zuerst eine synchrone Vorprüfung wie bei `install`. Dann eine Arbeit wie `update` ohne Flags: `lockModule`, Zustand und Marker lesen (ausstehender Update-Marker ergibt `refuseWhileUpdating`), dann `updateModule` mit `updateOptions{version, manifestSHA256, recipients: h.recipients, noPull, allowRootful}`.
  - `updateModule` prüft unter der Sperre erneut Version **und** Hash (`CodeCatalogDiffers`). Geänderte Rechte, `egress`, `ingress`, `database`, `provides` oder `image` beenden den Auftrag weiter vor dem Pull mit `CodeConsentRequired`. Der CLI-Text in `updateModule` bleibt sinngemäß gleich.
  - `timeoutOf`: Ein Update bekommt `backupAllTimeout`. Annahme: Backup und Pull eines Moduls brauchen nicht länger als ein Backup aller Module.
  - Der Transport bleibt bei `version` ohne Hash.
- **Kern** (`core/internal/modules`):
  - `JobRequest` bekommt `Version` und `ManifestSHA256`. Der Client schickt beide und bildet `409 catalog_differs` auf `ErrCatalogDiffers` ab. `ActionUpdate`, `consent_required` und `catalog_differs` kommen in die bekannten Aktionen und Codes.
  - `POST /api/v1/modules/{id}/install` verlangt den Body `{"version","manifest_sha256"}` (strikt, unbekannte Felder geben 400). `startJob` prüft den Hash der Bytes aus `CatalogManifest`, bevor `Prepare`/`Register` laufen. Der OIDC-Client bekommt also nur die Rechte des gezeigten Manifests.
  - Neu ist `POST /api/v1/modules/{id}/update` mit demselben Body, `manage(true, …)` (Recht `core.modules.manage`, frische Bestätigung) und Prüfprotokoll `module.update_requested` mit Details `via`, `version`, `manifest_sha256`. `job_started` und `job_finished` laufen wie bei den anderen Aufträgen.
  - Fehler: `409 catalog_differs`, `404 not_in_catalog`, `409 busy`.
  - `GET /api/v1/modules/catalog` reicht die vier neuen Felder durch. Keine Kern-Migration, 0038 bleibt frei.
- **Oberfläche, nur zum Mitziehen**: `web/app/src/lib/modules.ts`: `installModule(id, version, manifestSha256)`, `CatalogModule` mit den neuen Feldern, `'update'` in `JOB_ACTIONS`, neue Fehlercodes mit i18n-Text (de und en). In `admin-modules.tsx` übergeben Hinzufügen und „Einrichten“ Version und Hash des angezeigten Katalogeintrags. Ohne geladenen Katalog ist „Einrichten“ deaktiviert. Nach `catalog_differs` lädt die Seite den Katalog neu und zeigt den Hinweis aus i18n. Einen Update-Knopf gibt es noch nicht.
- **Doku**:
  - `docs/supervisor.md`: Socket-Abschnitt mit `install`/`update`-Body, neuen Katalogfeldern und Bindung.
  - `docs/installation.md`, falls dort der Install-Aufruf steht.
  - Die Kern-API-Doku dort, wo `/install` beschrieben ist.

## Nicht im Umfang
- Zustimmung der Administration zu geänderten Rechten, `egress`, `ingress`, `provides` oder `database` (ii-b), Assistent und Hilfe (ii-c).
- `update` als Terminal-Befehl, Kataloge Dritter (#20b-iii), Kern-Update per apt.

## Akzeptanzkriterien
1. Tabellentest Supervisor `GET /v1/catalog`: Für installiert und älter, installiert und gleich, nicht installiert sowie neuere Version mit geänderten `permissions` stimmen `update_available`, `installed_version` und `consent`. `manifest_sha256` ist gleich dem SHA-256 des Bodys von `GET /v1/catalog/{id}`.
2. Diese Socket-Install-Aufträge geben `400` bzw. `409 catalog_differs` und starten keinen Auftrag (Fake-Docker ohne Aufruf): ohne `version`/Hash, mit falschem Hash, mit falscher Version. Mit passenden Werten läuft der Auftrag wie bisher.
3. Test Unterschieben: Liegt zwischen Katalogabruf und Auftrag ein neu importierter signierter Katalog mit neuerer Version und anderen Rechten, gibt `install` mit dem alten Hash `409 catalog_differs`. `update` gibt dann ebenfalls `catalog_differs`, synchron oder als Code des Auftrags, wenn der Import nach `create` kam.
4. Socket-`update` mit Fake-Docker:
   - Eine neuere Version, die nur Ressourcen ändert, endet `succeeded`, mit Backup bei Datenbank-Modulen und `<image>@<digest>`.
   - Geänderte `permissions` enden `failed` mit `consent_required` und ohne Pull.
   - Ein ausstehender Update-Marker wird abgelehnt.
   - Ein laufender Auftrag ergibt `409 busy`.
5. Kern-Handler-Tests:
   - `/update` und `/install` ohne frische Bestätigung geben 401/403 wie `/install` heute, ohne `core.modules.manage` gibt es 403.
   - Ein falscher Body gibt 400.
   - Ein Hash, der nicht zu `CatalogManifest` passt, gibt `409 catalog_differs`, ohne `Prepare` und ohne Aufruf des Supervisors.
   - Ein Erfolg schreibt `module.update_requested` und `job_started`, das Ende `job_finished` mit dem Code.
6. Web-Tests (vitest): `installModule` schickt Version und Hash. Ein Auftrag mit `action: 'update'` wird gelesen. `catalog_differs` lädt den Katalog neu und zeigt den übersetzten Hinweis. `admin-modules-manage.test.tsx` bleibt grün.
7. `./scripts/check` ist grün.

## Sicherheit & Datenschutz
- Bindung: Zustimmung (heute die Rechteanzeige beim Installieren) und Ausführung beziehen sich auf dieselben Manifest-Bytes. Der Kern prüft vor `Register`, der Supervisor bei `create` und beim Update noch einmal unter der Modulsperre. Ein Import dazwischen führt zum Abbruch, nie zu einer anderen Version. Der Hash ist nur Bindung, kein Vertrauensanker. Die Echtheit sichern weiter Paket bzw. Signatur.
- Ein Update ändert ohne ii-b keine Rechte, kein Netz und keine Datenbank (`consent_required`). Der Pin kommt weiter nur aus Paket oder signiertem Katalog. Der Socket ist nur für den Kern erreichbar (SO_PEERCRED).
- Rechte: `core.modules.manage` mit frischer Bestätigung. Prüfprotokoll mit Konto als Akteur (Art. 15), keine weiteren personenbezogenen Daten. Logs enthalten nur ID, Version, Hash und Code.
- Modulgrenzen: nur Supervisor, `core/internal/modules`, `web/app`. Kein Modul ändert sich.

## Vorbild
Home Assistant Supervisor: Add-on-Update nur auf die angezeigte Version (`version` im Update-Aufruf). YunoHost: Upgrade zeigt Änderungen der Rechte vor der Bestätigung (dafür liefert `consent` die Daten).

## Später
- **ii-b Zustimmung:**
  - Der Kern speichert die Zustimmung für (Modul, Version, `manifest_sha256`) und braucht dafür ggf. Migration 0038.
  - Der Update-Auftrag erlaubt `consentChanges` nur mit passender Zustimmung. Dazu gleicht der Kern OIDC-Client und Upstream ab (`Provisioner.Register` mit neuem Manifest), und der Supervisor passt `egress` und `ingress` in compose.json an.
  - `database` wird zunächst abgelehnt bzw. braucht eine Migration.
  - Prüfprotokoll `module.update_consented`.
- **ii-c Oberfläche:**
  - Knopf „Aktualisieren“ bei `update_available`.
  - Assistent in `admin-modules.tsx` mit Vergleich alt/neu, „Später“/„Jetzt nicht“ und frischer Bestätigung, Fortschritt wie bei Install.
  - Hilfe `docs/hilfe/{de,en}/module.md` (Abschnitt Aktualisieren), browsercheck.
- `update` als Terminal-Befehl mit Bestätigung je Aktion. Transport bindet zusätzlich Hash/Digest.
