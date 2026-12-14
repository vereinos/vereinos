# Modulübersicht, Teil 2: Module aus dem Katalog installieren und entfernen

## Ziel
Admins sehen unter `/verwaltung/module` den Zustand ihrer Module, müssen zum Installieren und Entfernen aber noch per SSH `vos-supervisor` aufrufen und dafür Manifestpfade kennen. Danach installieren und entfernen sie Module mit Recht und frischer Bestätigung in der Oberfläche, und zwar nur Module aus dem Katalog, der mit dem Paket ausgeliefert wird. Der Vorgang läuft im Hintergrund mit sichtbarem Status. Das Löschen der Daten verlangt das Eintippen der Modul-ID, und jeder Auftrag steht im Prüfprotokoll. Der Socket des Supervisors wird damit schreibend, aber nur in einem festen, kleinen Rahmen.

## Umfang
Annahmen: Pfade und Benutzer wie in den gemeinsamen Festlegungen (Socket `/run/vereinos-supervisor/supervisor.sock`, Gruppe `vereinos`; Supervisor als `vereinos-supervisor`). Der Supervisor importiert weiter nur `manifest` (`imports_test.go`), der Kern nie `supervisor`. Keine Migration (das Recht ist Code, `admin` hat alle Rechte implizit). Keine neue Abhängigkeit: Die Peer-Prüfung nutzt `syscall.GetsockoptUcred` (nur Linux).

**Katalog (fester Pfad, wird vom Job debian-paket-ad94 ins Paket aufgenommen):** `/usr/share/vereinos/catalog/<id>/module.json`, Ordner `0755`, Dateien `0644`, Eigentümer root. Quelle im Repository ist `modules/<id>/module.json`, sodass in der Entwicklung `--catalog modules` reicht. Den Katalog liest nur der Supervisor, und zwar bei jeder Anfrage neu (wenige kleine Dateien, also gilt nach einem Paket-Update sofort der neue Stand). Jeder Eintrag wird geprüft:
- Katalogordner, Unterordner und Datei sind echte Verzeichnisse bzw. Dateien, keine Symlinks.
- Sie gehören root oder dem eigenen Benutzer, und weder Gruppe noch andere dürfen schreiben.
- Eine Datei ist höchstens 64 KiB groß, der Katalog hat höchstens 200 Einträge.
- `manifest.Parse` ist erfolgreich, der Ordnername ist gleich `id`, und `checkDatabase` besteht.

Ungültige Einträge fallen weg und werden ohne Inhalt geloggt. Signaturen bzw. Digest-Pins kommen mit #30/#20. Bis dahin gilt `<image>:<version>` wie bei `install` heute, also gepinnt auf den gezogenen Digest.

**Supervisor (`core/internal/supervisor`: `serve.go`, neu `catalog.go`, `jobs.go`, `peercred_linux.go`/`_other.go`):**
- **Neue Optionen von `serve`:**
  - `--catalog <dir>`, Standard `/usr/share/vereinos/catalog`.
  - `--allow-rootful` und `--no-pull`: wie bei `install`, nur für die Entwicklung. Der Betreiber setzt sie beim Start, eine Anfrage kann sie nie setzen.
  - `--allow-unverified-peer`: nur außerhalb von Linux, für die Entwicklung, mit Warnung.
- **Refactoring:** `install` und `remove` werden in Funktionen geteilt, die CLI und `serve` gemeinsam nutzen (`installFromManifest(ctx, env, log, raw, opts)`, `removeModule(ctx, env, log, id, purge)`). Verhalten und Ausgaben der CLI bleiben gleich.
- **`GET /v1/catalog`** liefert `{"modules":[{id, name, version, database, egress, ingress (bool), resources, permissions, installed (bool)}]}`. Image und Pfade gibt er nie heraus.
- **`POST /v1/jobs`** nimmt `{"action":"install"|"remove","module":"<id>","purge":false,"confirm":"<id>"}` an:
  - Der Body ist JSON, höchstens 1 KiB, mit `DisallowUnknownFields`.
  - `purge` und `confirm` gibt es nur bei `remove`. Mit `purge:true` muss `confirm == module` sein, sonst `400 confirm_mismatch`.
  - `install` nur für Katalog-IDs (sonst `404 not_in_catalog`). Das Manifest kommt ausschließlich aus dem Katalog, nie aus der Anfrage.
  - Antwort `202 {"job":{…}}`. Läuft schon ein Auftrag: `409 busy`. Es läuft also immer nur ein Auftrag (Mutex in `serve`). Gegen eine gleichzeitige CLI schützt zusätzlich die vorhandene Sperrdatei; ein solcher Auftrag endet mit `locked`.
- **Ausführung eines Auftrags:**
  - Er läuft in einer eigenen Goroutine mit `context.WithoutCancel` und einer Frist von 15 Minuten.
  - SIGTERM bricht ihn ab (Code `interrupted`). Weil `install` und `remove` wiederholbar sind, setzt ein späterer Aufruf fort.
  - Danach wird der Cache von `/v1/modules` verworfen.
- **`GET /v1/jobs`** liefert die letzten ≤ 10 Aufträge, neueste zuerst: `{id (16 Byte Zufall, hex), action, module, purge, state: running|succeeded|failed, code, started_at, finished_at}`.
  - `code` stammt aus einer festen Liste: `locked`, `docker_unavailable`, `rootful`, `pull_failed`, `update_not_supported`, `foreign_object`, `start_timeout`, `not_installed`, `interrupted`, `failed`.
  - Die Liste liegt nur im Arbeitsspeicher und ist nach einem Neustart leer.
  - Fehlertexte (mit Pfaden) gehen nur ins Log des Supervisors, nie über den Socket.
- **Peer-Prüfung** bei jeder Verbindung über `http.Server.ConnContext`:
  - Unter Linux holt `serve` `SO_PEERCRED` und lässt nur zwei Fälle zu: die eigene UID oder, wenn `--socket-group` gesetzt ist, die effektive GID gleich der Socket-Gruppe. Alles andere ergibt `403 peer_not_allowed` und eine Log-Zeile mit UID und PID.
  - Auf anderen Systemen bleiben `GET` erlaubt, während `POST` ohne `--allow-unverified-peer` mit `403 peer_unverified` endet.
- **Pfade und Methoden:** Pfade bleiben exakt (kein Bereinigen), falsche Methode `405` mit `Allow`. `WriteTimeout` bleibt 15 s, weil `POST` sofort antwortet.

**Kern:**
- **Neues Recht:** `access.ModulesManage = "core.modules.manage"` in `CoreRights` und `AdminRights`, Beschriftung in de/en, Eintrag in `docs/rollen.md`.
- **`core/internal/modules`:** Der Client bekommt `Catalog`, `StartJob` und `Jobs`. Antworten bleiben nicht vertrauenswürdig: Größe, Zeitlimit 3 s, IDs per `manifest.ValidID`, Rechte-Strings per Muster, Codes und Zustände aus festen Listen.
- **Endpunkte**, alle mit `core.modules.manage`:
  - `GET /api/v1/modules/catalog`.
  - `POST /api/v1/modules/{id}/install` (leerer Body).
  - `POST /api/v1/modules/{id}/remove` mit `{"purge":bool,"confirm":"<id>"}`.
  - `GET /api/v1/modules/jobs`.
- **Verhalten der `POST`-Endpunkte:**
  - Sie verlangen eine frische Bestätigung (`403 reauth_required`), danach prüft der Kern ID und `confirm`.
  - Ist der Supervisor aus oder nicht erreichbar: `503 supervisor_off` bzw. `supervisor_unavailable`. `409 busy` und `404 not_in_catalog` reicht der Kern durch.
- **Prüfprotokoll:** `module.install_requested` und `module.remove_requested` mit Akteur, Ziel `module/<id>` und Details `purge` und `job`. Das Ergebnis schreibt der Kern als `module.job_finished` (`result` und `code`), sobald `GET …/jobs` es zum ersten Mal sieht. Die Liste der offenen Aufträge hält er im Arbeitsspeicher, nach einem Neustart des Kerns entfällt also nur dieser Eintrag.

**Oberfläche (`web/app`: `admin-modules.tsx`, `lib/modules.ts`, neue Dialoge):**
- **„Modul hinzufügen“** erscheint nur mit `core.modules.manage` und `supervisor: ok`. Der Dialog listet die nicht installierten Katalogmodule mit Name, Version, Speicher- und CPU-Grenze, Datenbank, „braucht Internet“ (bei `egress`) und den angefragten Kern-Rechten. Danach kommen „Installieren“, `ReauthDialog` bei `reauth_required` und eine Karte „wird installiert …“ mit Fortschrittsanzeige. Die Seite fragt `jobs` alle 2 s ab und lädt die Übersicht danach neu. Ein laufender Auftrag erscheint auch nach dem Neuladen der Seite.
- **„Entfernen“** im Kartenmenü bietet zwei Wahlknöpfe: „Daten behalten“ (Standard) und „Daten unwiderruflich löschen“. Bei der zweiten Wahl erscheint das Feld „Modul-ID zum Bestätigen eintippen: `<id>`“, und der Knopf ist erst bei exakter Eingabe aktiv. Nach dem Entfernen weist die Seite darauf hin, dass Anmeldung und Adresse im Kern eingetragen bleiben (Hilfe-Link).
- **Hinweis nach dem Installieren**, solange Teil 3 fehlt: „Installiert, aber noch nicht erreichbar. Anmeldung und Adresse richtest du derzeit auf dem Server ein (`vos-core oidc-client set`, `vos-core ingress set`). Wirksam wird beides erst nach einem Neustart des Kerns.“ Er steht auf der Karte, solange `sign_in:false` ist oder `url` fehlt, und erweitert den Hinweis aus Teil 1.
- **Fehlercodes** erscheinen in Alltagssprache (je Code ein i18n-Text).

**Doku:**
- `docs/supervisor.md`: Katalog, neue Optionen, Endpunkte, Peer-Prüfung. Den Satz „ein übernommener Kern kann nur lesen“ ersetzen.
- `docs/cli.md`: neuer Abschnitt „Server-Programm `vos-supervisor`“ mit `serve`, `start`, `stop` und Verweis.
- `docs/hilfe/{de,en}/module.md`: „Modul installieren“, „Modul entfernen“, „Nach dem Installieren“.

## Nicht im Umfang
- Start und Stopp in der Oberfläche.
- Updates und Versionswechsel (#20).
- Signaturprüfung des Katalogs (#30).
- Automatisches Anlegen von Modul-Adresse und OIDC-Client sowie Nachladen von Ingress und Rechte-Katalog ohne Neustart (Teil 3).
- Backup vor dem Löschen der Daten (#17).
- Installation aus fremden Quellen oder per hochgeladenem Manifest.
- Logs eines Moduls in der Oberfläche.
- `vos modules …` in der CLI.
- systemd-Units (Job debian-paket-ad94).

## Akzeptanzkriterien
1. **Katalog:** Der Katalogtest mit `t.TempDir()` liefert nur die gültigen Einträge. Er prüft diese Fälle: Symlink, Datei mit `0666`, Ordnername ≠ `id`, ungültiges Manifest, Datei > 64 KiB. `installed` stimmt.
2. **`POST /v1/jobs`** über einen echten Socket mit Fake-Docker:
   - `install` einer Katalog-ID → `202`, danach zeigt `GET /v1/jobs` `succeeded`, und `state.json` existiert.
   - Eine unbekannte ID → `404 not_in_catalog`.
   - Felder `manifest` oder `image` im Body → `400`.
   - Body > 1 KiB → `400`/`413`.
3. **Ein Auftrag zur Zeit:** Ein zweiter `POST` während eines laufenden Auftrags ergibt `409 busy`. Eine vorhandene Sperrdatei führt zu einem Auftrag `failed` mit `code: locked`.
4. **Daten löschen:** `remove` mit `purge:true` und falschem `confirm` ergibt `400 confirm_mismatch`, und Fake-Docker sieht keinen Aufruf. Ohne `purge` bleibt das Volume. Die CLI-Tests von `install` und `remove` bleiben grün.
5. **Peer-Prüfung:** Ein Tabellentest der Entscheidungsfunktion deckt eigene UID, passende GID, fremde UID/GID und kein `--socket-group` ab. Unter Linux lehnt ein Integrationstest ohne passende Credentials `POST` mit `403` ab, sofern sich ein zweiter Benutzer simulieren lässt. Sonst testet er die Entscheidungsfunktion mit den echten Credentials des eigenen Prozesses.
6. **Fehlertexte:** Die Antworten von `GET /v1/jobs` enthalten nie Pfade oder Fehlertexte. Ein Test erzwingt einen Docker-Fehler mit einem Pfad und prüft die Antwort.
7. **Kern, Rechte:** Ohne `core.modules.manage` → `403`. Ohne frische Bestätigung → `403 reauth_required`. Supervisor aus → `503 supervisor_off`. Ein kaputter oder übergroßer Supervisor führt nie zu einem Panic. Das Recht erscheint im Rechte-Katalog.
8. **Prüfprotokoll:** `install_requested` bzw. `remove_requested` mit `purge` wird geschrieben. `job_finished` steht genau einmal da, auch bei mehreren Abrufen.
9. **Oberfläche (vitest):**
   - „Modul hinzufügen“ fehlt ohne Recht und bei `off`.
   - Der Löschknopf ist erst bei exakter ID aktiv, „Daten behalten“ ist vorgewählt.
   - `reauth_required` öffnet den Bestätigungsdialog.
   - Ein laufender Auftrag zeigt den Fortschritt, ein Fehlercode einen Alltagstext.
   - Der Neustart-Hinweis steht bei `sign_in:false`.
   - `no-fixed-colors`, i18n-Test und Hilfe-Links sind grün.
10. **Manuell** mit Docker Desktop und `serve --catalog modules --allow-rootful --no-pull --allow-unverified-peer` (unter Linux ohne die letzte Option): Testmodul in der Oberfläche installieren → „läuft“. Danach mit Daten entfernen → weg, Volume gelöscht, Einträge im Prüfprotokoll vorhanden.
11. `./scripts/check` ist grün.

## Sicherheit & Datenschutz
- **Wer den Socket erreicht:** nur der Supervisor-Benutzer und die Gruppe `vereinos` (Dateirechte `0660`). Zusätzlich prüft `SO_PEERCRED` den verbundenen Prozess, das schützt auch bei falsch gesetzten Rechten. Module erreichen den Socket nicht (kein Mount, kein Host-Netz).
- **Was ein übernommener Kern tun kann** (Restrisiko, dokumentiert):
  - Er kann nur Katalogmodule installieren (signiertes Paket, root-eigene Dateien), Module entfernen und deren Daten löschen.
  - Er kann keine Images, Manifeste, Pfade, Compose-Optionen, `--allow-rootful` oder `--no-pull` vorgeben.
  - Gegen das Löschen der Daten hilft erst das Backup (#17).
- **Begrenzung:**
  - Es läuft immer nur ein Auftrag, Docker-Aufrufe haben Zeitlimits, und der Body ist höchstens 1 KiB groß.
  - Im Kern sind frische Bestätigung und eigenes Recht nötig, das wirkt als natürliche Ratenbremse.
  - Die Origin-Prüfung des Kerns bleibt.
- **Prüfprotokoll** enthält: Akteur, Modul-ID, `purge`, Auftrags-ID und Ergebnis-Code.
- **Personenbezogene Daten** liegen auf dem Socket keine. Gelöschte Moduldaten sind personenbezogen und werden nur nach Eintippen der ID gelöscht. Die Löschfristen innerhalb der Module bleiben Sache von `/vos/erase`.
- **Logs** enthalten nur Modul-ID, Aktion, `purge`, Auftrags-ID und Fehlerart. Die Auftragsliste liegt nur im Arbeitsspeicher, ohne Löschfrist.

## Bedienung
- Hier gibt es keinen Assistenten, sondern Bestätigungsdialoge mit „Abbrechen“. Die Regel „Später“/„Jetzt nicht“ entfällt.
- Der Löschdialog nutzt einen Fehler-Container (Material-3-Token `error`), Text und Symbol, nicht nur Farbe.
- Fortschritt mit `role="progressbar"` und Live-Region für den Abschluss. WCAG 2.2 AA.
- Alle Texte über i18n (de + en). Hilfe-Links zeigen auf `module.md`.

## Vorbild
- **YunoHost:** `app install` nur aus dem Katalog, `remove` mit `--purge`, Protokoll je Vorgang.
- **Home Assistant Supervisor:** Store mit festen Add-on-Quellen; die Installation läuft als Job, dessen Status Core abfragt.

## Später
- Start und Stopp in der Oberfläche (gleicher Auftragsmechanismus, `action: start|stop`).
- Teil 3: Modul-Adresse und OIDC-Client bei der Installation anlegen, ohne Neustart nachladen.
- Signierte Katalogeinträge mit Digest-Pin (#30), Updates aus dem Katalog (#20).
- Automatisches Backup vor dem Löschen der Daten (#17).
- Peer-Prüfung unter macOS (`LOCAL_PEERCRED`, bräuchte `golang.org/x/sys` direkt).
- Auftragsverlauf persistent machen.
