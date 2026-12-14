# Build: Imkerei Etappe 1a – Go-Backend, Stände und Völker

## Runde 1
Status: FERTIG
Commits: e541ae4 Imkerei: Go backend with sign-in, apiaries and hives
Geändert:
- `modules/imkerei/cmd/imkerei/main.go` – Umgebung, Store, JWKS-Cache, Sitzungen, `net/http` mit Zeitlimits, SIGTERM; `main_test.go` mit Import-Prüfung (`go/parser`, Kriterium 1)
- `modules/imkerei/internal/vosauth/` – Aufruf-Token Schritte 1–5 + `Reject` (Nachbau von `core/internal/modcall`, nicht importiert), ID-Token-Prüfung, gemeinsamer JWKS-Cache (unbekannter `kid` höchstens 1×/60 s), `CallGuard`
- `modules/imkerei/internal/session/` – `/login`, `/callback`, `POST /logout`, Sitzungen nur im Speicher (32 Byte, 60 min, max. 10 000, Sweep + Verdrängung), begonnene Anmeldungen max. 1 000 / 10 min
- `modules/imkerei/internal/store/` – SQLite (WAL, `foreign_keys`, `busy_timeout`, `secure_delete`), Migration `0001` über `PRAGMA user_version`, alle Abfragen auf `owner_sub` beschränkt, Kaskade Stand→Völker
- `modules/imkerei/internal/api/` – Routen `/`, `/api/*`, `/vos/*`, NestJS-Fehlerform, Rechte, CSRF, 64-KiB-Grenze, Log nur Methode/Routenmuster/Status/Dauer; Golden-Dateien in `testdata/`
- `modules/imkerei/internal/ui/` – Platzhalterseiten, Texte de/en als Go-Tabelle, Sprache aus `Accept-Language`, ohne Skripte
- `modules/imkerei/internal/vostest/` – Testschlüssel, JWKS, Token-Bau (nur von Tests importiert)
- `modules/imkerei/module.json` – Port 8080, `sqlite`, 64 MB / 0.5 CPU, `permissions: []`, Rechte unverändert
- `modules/imkerei/Dockerfile`, `Dockerfile.dockerignore` – `golang:1-alpine` → `scratch`, `CGO_ENABLED=0`, `-trimpath`, User 65532, `/data` 65532, `GOMEMLIMIT=32MiB`
- `modules/imkerei/NOTICE` – Herkunft Stockkarte/Hive-Pal, MIT-Copyright-Zeilen und voller MIT-Text aus `stockkarte/LICENSE`
- `modules/imkerei/README.md` – Aufbau, Umgebung, Anmeldung, API, Pflicht-Endpunkte, Datenarten (deutsch)
- `core/internal/supervisor/testdata/imkerei-postgres.json` – bisheriges Manifest eingefroren; `compose_test.go` und `modules_wiring_test.go` lesen nur noch diese Datei (sonst keine Änderung, kein Kern-Code)
- `scripts/check` – nur die gofmt-Zeile: `gofmt -l core packaging modules`

Prüfungen:
- `./scripts/check` – grün (gofmt inkl. `modules`, vet, alle Tests inkl. Kern-Tests, Manifest, shellcheck)
- Windows: `docker run … -e GOOS=windows golang:1-alpine go build ./... && go vet ./modules/...` – grün
- Kriterium 12 (manuell, Docker, danach alles entfernt): `docker build -f modules/imkerei/Dockerfile .` läuft durch (Image 20 MB). Ein Wegwerf-Kern (`vos-core` statisch gebaut, eigener Datenordner im Scratchpad, eigenes Netz, Alias `core`, nicht an 8300/8301) mit `oidc-client set` und `ingress set`; Modul mit `--read-only --user 65532 --tmpfs /tmp -v vol:/data --cap-drop ALL --security-opt no-new-privileges:true`. `vos-core module-health imkerei` → `imkerei: 200 OK in 2ms` (Modul holt den JWKS über `http://core:8080/oidc/jwks`). Ohne Token `/vos/health` → 401, `/api/me` ohne Anmeldung → 503. `docker stats` nach 60 s Leerlauf: **2,7 MiB** / 64 MiB. `docker stop` → „shutting down“, Exit 0. Neustart auf demselben Volume: Health weiter 200. Entfernt: Container, Netz, Volume, Tag und die eigenen Zwischen-Images (über ihre Build-Historie identifiziert), kein prune.

Abdeckung der Kriterien:
1. `cmd/imkerei/main_test.go` `TestImports`; gofmt-Zeile in `scripts/check`.
2. `vosauth_test.go` `TestVectors` (alle 44 Fälle aus `sdk/testdata/vos-call`, festes `now` je Fall).
3. `api/vos_test.go` `TestVosRejects` mit `failingStore` (jeder Zugriff → `t.Error`): ohne Token, ID-Token, falscher `vos_path`, falsche Methode, nicht geroutete Methode, fremder Schlüssel, fremdes Modul, unbekannter Pfad; Body und alle drei Header exakt.
4. `TestVosExportErase`, `TestVosRecords` (jede Tabelle aus `sqlite_schema` muss als `storage` in `/vos/records` stehen, alle Texte de+en).
5. `api/signin_test.go` `TestLoginRedirect`, `TestSignIn`, `TestSignInFails` (falscher `state`, ohne Cookie, falsches `iss` in der Antwort und im Token, falsches `aud`, `nonce`, abgelaufen, `alg` HS256/none, `typ` eines Aufruf-Tokens), `TestSignInOnce`; der Fake-Kern prüft Basic-Auth, `redirect_uri` und PKCE.
6. `TestRights`. 7. `TestOwnership` (alles 404, auch Anlegen in fremdem Stand, Verschieben eines Volks in fremden Stand, `x-apiary-id` fremd). 8. `TestGolden` (+ `testdata/*.json`), `TestValidation`, `TestHiveLifecycle`. 9. `TestCSRF`. 10. `api/log_test.go` (fängt auch `slog.Default`). 11. `store_test.go` `TestMigrations`.

Review-Punkte: – (Runde 1)

Hinweise für Reviewer:
- **Abweichung Cookie-Name:** Über `https://` heißt das Cookie wie verlangt `__Host-imkerei` (mit `Secure`). Über `http://` (lokal, `*.localhost`) heißt es `imkerei`: Browser verwerfen ein `__Host-`-Cookie ohne `Secure`, und die Spec verlangt `Secure` nur bei https. Gleiches für das Anmelde-Cookie `__Host-imkerei-login`/`imkerei-login`.
- **`/vos/*` ohne `VOS_OIDC_ISSUER`:** Ohne Aussteller (bzw. ohne `VOS_CORE_URL`) lässt sich kein Aufruf-Token prüfen; dann antwortet `/vos/*` immer mit 401 (Warnung beim Start). „Funktioniert trotzdem“ gilt also, sobald Issuer und Kern-URL da sind, auch ohne Client-ID/Secret (so im Docker-Test).
- **`GET /api/me` braucht `imkerei.staende.lesen`**, weil Kriterium 6 „jeder `GET /api/*`“ sagt. Falls die Oberfläche in Etappe 2 `/api/me` auch ohne Recht braucht (um „keine Berechtigung“ zu zeigen), ist das eine Zeile in `api/server.go`.
- **Antwortformen:** Ein `hiveJSON` für Liste, Einzelabruf, PATCH und DELETE (Obermenge der drei Stockkarte-Schemas, leere Felder wie verlangt). `POST /api/hives` antwortet wie Stockkarte nur `{"id","status"}` (201). `DELETE /api/apiaries/{id}` liefert den gelöschten Stand (Stockkarte: rohes Prisma-Objekt). `settings` eines Stands kommt immer mit `inspectionType` (Standard `data_driven`).
- **PATCH-Semantik:** nur gesendete Felder; `null` leert optionale Felder. Stockkarte setzt `installationDate` bei jedem PATCH ohne Datum auf `null` – diesen Fehler übernehme ich nicht. `settings` ersetzt wie in Stockkarte das ganze Objekt (fehlende Unterwerte bekommen die zod-Standardwerte).
- `featurePhotoId` ist nur als `null` erlaubt, `boxes` nur leer (sonst 400 „not supported yet“) – so laufen Anfragen der Stockkarte-Oberfläche durch, ohne still Daten zu verlieren.
- `/vos/records`: Feldnamen `id`, `storage`, `purpose`, `data_categories`, `data_subjects`, `legal_basis`, `retention`, `recipients` (je `de`/`en`) – das SDK legt sie noch nicht fest; zusätzlich ein Eintrag für die Sitzungen im Speicher.
- `/vos/export` und `/vos/erase` ohne oder mit mehrfachem `subject` → 400 (erst nach gültigem Token).
- `Dockerfile.dockerignore` wirkt nur mit BuildKit; der hiesige Legacy-Builder schickt den ganzen Kontext, baut aber genauso.
- Die gofmt-Zeile in `scripts/check` ist exakt `gofmt -l core packaging modules`; der Chat-Job sollte dieselbe Zeile setzen, dann gibt es keinen Konflikt.
- `internal/vostest` ist ein normales Paket (nicht `_test.go`), damit `vosauth`-, `api`-Tests es teilen; `cmd/imkerei` importiert es nicht.

Status: OK

## Runde 2
Status: FERTIG
Commits: 01e11b0 Imkerei: end sessions on erase, unlock JWKS loads, pin build image (vorher `git merge main --no-edit`: bereits aktuell, Merge-Commit 1fb8be3 aus Runde 1)
Geändert:
- `modules/imkerei/internal/session/session.go` – neue Methode `Manager.DropSubject(sub)`, entfernt unter `m.mu` alle Sitzungen mit `Sub == sub`.
- `modules/imkerei/internal/api/vos.go` – `erase` ruft `DropSubject` vor `Store.Erase` auf (wenn `Sessions != nil`); Löschfrist der Sitzungen in `/vos/records` nennt jetzt auch die Löschung beim Austritt (de/en).
- `modules/imkerei/internal/vosauth/jwks.go` – `Cache.Key` hält den Mutex nicht mehr während des JWKS-Abrufs: Zustand `loading` (Kanal, singleflight-artig mit Standardbibliothek). Bekannte `kid` werden während eines Ladens sofort beantwortet, Aufrufer mit unbekanntem `kid` warten auf das eine laufende Laden (oder brechen bei eigenem Kontext-Ende mit `nil` ab). Das Laden läuft mit `context.WithoutCancel`, damit der erste Aufrufer beim Abbruch nicht das Laden für alle anderen abbricht; die 10-s-Grenze in `load` bleibt. Drosselung (1×/60 s, auch nach Fehlern) unverändert.
- `modules/imkerei/Dockerfile` – `FROM golang:1-alpine@sha256:d530cf60…fba4` (Digest per `docker image inspect` vom lokal vorhandenen Image, Go 1.27.3, nichts gezogen); Kommentar, wie man aktualisiert.
- `modules/imkerei/README.md` – Erase beendet Sitzungen; Löschfrist Sitzungen; Hinweis auf festgeschriebenes Build-Image.
- Tests: `session_test.go` `TestDropSubject` (nur Sitzungen des Subjects weg, andere bleiben, unbekanntes/leeres Subject harmlos); `vos_test.go` `TestVosExportErase` prüft nach Erase: altes Cookie bekommt bei `GET /api/me` und `POST /api/apiaries` `401`, danach ist Annas Export weiter leer, Bernds Sitzung gilt weiter; `log_test.go`: das `DELETE` läuft jetzt vor dem Erase, nach dem Erase muss dieselbe Sitzung `401` bekommen; `vosauth_test.go` `TestCacheConcurrent` (Laden blockiert am Fake-Kern: bekanntes `k1` antwortet trotzdem sofort, Aufrufer mit abgebrochenem Kontext kehrt sofort mit `nil` zurück, 9 parallele Aufrufer mit `k2` – darunter der erste, dessen Kontext mitten im Laden abgebrochen wird – bekommen alle `k2`, insgesamt genau 2 Ladevorgänge). Mit dem alten Code hängt der Test am bekannten `k1` (5-s-Grenze).
Prüfungen: ./scripts/check – grün; zusätzlich `go test -count=3 ./modules/imkerei/...` grün. `-race` nicht möglich (golang:1-alpine ohne cgo/gcc, kein lokales Go).
Review-Punkte:
- Security 1 (Sitzungen überleben Erase) – behoben wie vorgeschlagen, mit Test.
- Security 2 (Lizenzhinweise der gelinkten Go-Module) – laut Auftrag nicht in diesem Job, kommt projektweit im SBOM-Job.
- Security 3 (Build-Image ohne Digest) – im `Dockerfile` behoben. `scripts/go-run` bleibt beim Tag: projektweites Werkzeug außerhalb dieses Moduls, gehört zum SBOM-/Lieferketten-Job.
- Code 1 (Mutex während JWKS-Abruf) – behoben, mit Test für parallele Prüfungen.
- Code 2 (Doppelung mit Chat-Modul) – nur zur Kenntnis, kein Handlungsbedarf (wie im Review).
Hinweise für Reviewer:
- Restfenster bei Erase: Eine Anfrage, die ihre Sitzung schon vor `DropSubject` nachgeschlagen hat und gerade schreibt, kann noch nach `Store.Erase` einfügen (Millisekunden). Ein erneuter Erase-Aufruf des Kerns räumt das ab; vollständig schließen ließe es sich nur mit einer Sperre je Subject über Sitzung und Schreibzugriff – für Etappe 1a unverhältnismäßig.
- Eine neue Anmeldung nach dem Erase ist weiter möglich, wenn der Kern noch einen Code ausstellt; das zu verhindern ist Sache des Kerns (Konto/Mitgliedschaft beendet).
- Der Digest ist der Index-Digest (Multi-Arch) aus `RepoDigests` (Descriptor `application/vnd.oci.image.index.v1+json` geprüft); Builds für arm64 lösen ihn also ebenfalls auf.

Status: OK
