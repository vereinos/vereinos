## Runde 1
Status: FERTIG
Commits: 10a6b645f Add a ceiling CSP to module answers and browser_origins
Geändert:
- `core/internal/ingress/csp.go` (neu): `defaultCSP` (verschoben), `ceilingCSP`, `limitCSP` (Report-Header weg, `report-uri`/`report-to` aus der Modul-CSP, Standard ohne eigene CSP, Obergrenze per `Add`), `validCSPOrigin` als zweite Schranke gegen Einschleusen in die CSP.
- `core/internal/ingress/proxy.go`: `modifyResponse` ruft `limitCSP`; `Build` prüft Browser-Ziele und übernimmt einen Eintrag nur bei gleichen Zielen (sonst neue Obergrenze).
- `core/internal/ingress/routes.go`: `Module.BrowserOrigins` aus dem gespeicherten, zugestimmten Manifest (`Load`).
- `core/internal/manifest/browserorigins.go` (neu) + `manifest.go`: Feld `browser_origins` (oben, nicht unter `ingress`), Prüfung: 1–4, `https://<DNS-Name>[:Port]` in Kleinbuchstaben, kein Pfad/`*`/IP/`localhost`/`*.localhost`, keine Duplikate; `ValidBrowserOrigins` für Katalogantworten.
- `sdk/module.schema.json`: Feld mit Muster; Beschreibung von `egress` ergänzt.
- `core/internal/supervisor/update.go`, `jobs.go`: Zustimmungsart `browser_origins` (Mengenvergleich, Reihenfolge egal); `catalog.go`: `browser_origins` in Eintrag und `previous`.
- `core/internal/modules/jobs.go`, `manage.go`: Art in `consentKinds`/`ConsentKinds`, Felder durchgereicht und geprüft (`problem=browser_origins`).
- `modules/imkerei/module.json`: `tile.openstreetmap.org` und `nominatim.openstreetmap.org`.
- `core/cmd/vos-testcore`: Imkerei bekommt Kachel-Host und Geocoder des Testkerns als Ziele; neue Prüfseite `/obergrenze/` mit lockerer eigener CSP.
- `web/e2e`: `csp` als Liste über `headersArray()` (`report.json` `csp.module` als Liste, `report.md` mit „+“), Selbsttest „Selbsttest: Obergrenze“ (AK 6), `imkerei/lager` erwartet jetzt Modul-CSP plus Obergrenze.
- `web/app`: `browserOrigins` in Katalog und `previous`, `browserOriginChanges`, Update-Dialog (neue/wegfallende Ziele als Text), Modul-Details Zeile „Lädt im Browser von“ (installierte Version; ohne Ziele „Nur von VereinOS und vom Modul selbst“), Texte zu `egress` (de/en) laut Spec.
- Doku: `docs/ingress.md` (Abschnitt „CSP der Modul-Seiten“ mit Obergrenze, Browser-Zielen, Grenzen, `egress` erreicht auch das eigene Netz), `sdk/ingress.md`, `sdk/topbar.md`, `docs/module-anbieten.md` (Feld), `docs/supervisor.md`, `docs/supervisor-schnittstelle.md` (Zustimmungsart, Katalogfelder), `docs/hilfe/{de,en}/module.md`, `docs/browserpruefung.md`.
- Tests: Tabellentests Manifest (+ Abgleich mit dem Schema), Ingress (`TestCeilingCSP`, `TestCeilingBrowserOrigins`, `TestBuildBrowserOrigins`), `consentChanges`, Update mit/ohne Zustimmung, Katalogfelder in Supervisor und Kern, Testkern, vitest für Dialog, Details und Parser.
Prüfungen: ./scripts/check – grün. Browsercheck: `--module` chat, beitraege, spenden, finanzen Exit 0; imkerei im ersten Lauf nur `imkerei/lager` rot (Test verglich die CSP genau, angepasst), danach `--flow lager` Exit 0, die übrigen 30 Abläufe waren schon grün; `--core` Exit 0. Selbsttest „Obergrenze“ meldet `connect-src blockiert https://evil-test2345.localhost:8399/`.
Review-Punkte: – (Runde 1)
Hinweise für Reviewer:
- Keine Contract-Erhöhung: `browser_origins` gehört zu Vertrag 1 (wie beauftragt); Kerne bis 2026.12.5 kennen das Feld nicht (in `docs/module-anbieten.md` vermerkt).
- Die Modul-CSP wird nur umgeschrieben, wenn sie `report-uri`/`report-to` enthält; sonst bleibt der Wert unverändert. Eine CSP, die danach leer ist, wird durch den Standard ersetzt.
- `Build` lehnt ungültige Ziele mit Fehler ab (wie ungültige Pfade); aus der Datenbank kommen nur Ziele, die `ParseInstalled` schon geprüft hat. Der Testkern gibt bewusst `http://…`-Ziele.
- Modul-Details zeigen die Ziele der installierten Version (`previous`), außer der Supervisor konnte deren Manifest nicht lesen.
- Bestehende Imkerei-Installationen: Karte und Adresssuche bleiben bis zum Modul-Update leer (Spec, keine Migration). Ein eigener Kachel-Server per `IMKEREI_MAP_TILES` braucht ein passendes Ziel im Manifest (in `docs/ingress.md` genannt).
- Install-Assistent und Katalogkarte zeigen die Ziele nicht (Spec nennt nur Update-Dialog und Details); Kandidat für eine Folge.
- Vite-Version und Lockfile unverändert.

## Runde 2
Status: FERTIG
Commits: 5a4324122 Limit service workers, drop 1xx module answers, show origins on install
Geändert:
- `core/internal/ingress/csp.go`: `workerModules` (beitraege, finanzen, imkerei, spenden) mit Warum-Kommentar, einzige Stelle der Liste. `ceilingCSP` bekommt `workers` (`worker-src 'self'` oder `'none'`). Dazu `unregisterWorker` und `serveUnregisterWorker`: JS, `no-store`, `nosniff`, eigene CSP `default-src 'none'`. Das Skript leert alle Caches der Modul-Subdomain und ruft `self.registration.unregister()` auf.
- `core/internal/ingress/proxy.go`: Obergrenze je Modul mit `workerModules[md.ID]`. In `serve` geht eine Anfrage mit `Service-Worker: script` bei Modulen außerhalb der Liste nicht ans Modul: Der Proxy antwortet selbst, vor Upgrade-, Größen- und Slot-Prüfung, ohne Breaker.
- `core/internal/ingress/watch.go`: `progressWriter.WriteHeader` verwirft 1xx außer 101 und leert die Header. So kommen `103 Early Hints` des Moduls nicht mehr zum Browser. `100 Continue` erzeugt der Go-Server selbst, nicht über diesen Weg.
- `core/internal/ingress/proxy_test.go`:
  - `TestServiceWorkers` (Tabelle): eigenes Modul, fremdes Modul, Anbieter-Modul, ohne Header, anderer Headerwert. Geprüft wird, ob das Modul erreicht wird, die Antwort und `worker-src`.
  - `TestNoEarlyHints`: Der Upstream schickt 103 mit `Link` und `CSP-Report-Only`, danach 102. Der Client sieht über `httptrace.Got1xxResponse` keine 1xx und keine Header. Gegengeprobt: Ohne die Änderung scheitert der Test mit `1xx [103 102] with [Content-Security-Policy-Report-Only Link]`.
  - Chat-Erwartung jetzt `worker-src 'none'`.
- `core/cmd/vos-testcore/testcore_test.go`: Die Obergrenze des Selbsttest-Moduls hat `worker-src 'none'`, `/sw.js` mit `Service-Worker: script` liefert das Abmelde-Skript.
- `web/e2e/flows/selftest.spec.ts`: neuer Test „Selbsttest: kein Service Worker“. `navigator.serviceWorker.register('/sw.js')` wird abgelehnt (csp-Befund zu `worker-src`), und eine Anfrage mit `Service-Worker: script` bekommt das Abmelde-Skript.
- `web/app/src/components/module-browser-origins.tsx` (neu): `OriginList` für Update-Dialog und Assistent. `<code translate="no" class="font-mono">`, auf Wunsch der Datenschutz-Satz.
- `web/app/src/components/module-install-wizard.tsx`: Schritt „may“ zeigt vor der Zustimmung, wenn zutreffend, „Darf ins Internet und ins eigene Netz.“ (Globus-Symbol) und „Die Oberfläche lädt im Browser Inhalte von:“ mit Liste (nicht eingeklappt) und Datenschutz-Satz.
- `web/app/src/components/module-update-dialog.tsx`: nutzt `OriginList`. Der Datenschutz-Satz steht nur bei neuen Adressen.
- `web/app/src/components/module-detail.tsx`: Die Zeile „Lädt im Browser von“ fehlt, wenn `previous.image === ''` (kein Rückgriff auf die Katalogversion mehr). `translate="no"` und `font-mono`.
- `web/app/src/locales/{de,en}.json`:
  - neue Schlüssel `modules.update.originsPrivacy`, `modules.wizard.egress` und `modules.wizard.origins`;
  - neue Texte für `detail.no`, `update.egressOff` (de), `update.originsAdded`, `update.originsRemoved` und Transport `consent_required`.
- Tests:
  - `admin-modules-browser-origins.test.tsx` (neu): Assistent de/en mit und ohne Ziele bzw. Netzzugang; Detailseite mit Ziel und mit `image: ''`.
  - `admin-modules-update.test.tsx` und `admin-modules-tabs.test.tsx`: an die neuen Texte angepasst; `translate="no"` und Datenschutz-Satz.
- Doku:
  - `docs/ingress.md`: `<worker>` in der Obergrenze, neuer Abschnitt „Service Worker“, `IMKEREI_GEOCODER`, 1xx-Regel, Ausnahme im Einleitungssatz und unter „nicht verhindert“.
  - `sdk/ingress.md` und `docs/module-anbieten.md`: Workerverbot für fremde Module, 1xx.
  - `docs/hilfe/{de,en}/module.md`: Netzzugang und Adressen im Assistenten.
  - `docs/browserpruefung.md`: fünf weitere Selbsttest-Tests.
  - `modules/imkerei/README.md`: Obergrenze und `browser_origins` bei Auslieferung, `IMKEREI_MAP_TILES`, `IMKEREI_GEOCODER`, Kachel-Host, Geocoder.
- `JOB/spec.md`: Nachtrag 2026-12-17.

Prüfungen:
- `./scripts/check`: grün.
- Browsercheck, Ausgaben selbst auf FAIL und ✘ durchgesehen:
  - imkerei, chat, beitraege, spenden, finanzen (mit Vorjahr): je Exit 0, `result: ok`. Einziges ✘ ist jeweils der absichtliche Selbsttest. „Selbsttest: kein Service Worker“ ist grün.
  - Die Offline-Abläufe der vier eigenen Module (z. B. imkerei/planung-offline, sammel-faellig ohne Netz) laufen weiter. chat registriert keinen Worker und bleibt grün.
  - `--core`: Exit 1 mit einem Fehler, `core/person-aendern` nur in desktop-dunkel (`invitation: HTTP 500`). Laut Kern-Log ein SQLite-`disk I/O error` beim Audit-Eintrag, kein Bezug zu dieser Änderung. Der Ablauf allein (`--flow core/person-aendern`) gab Exit 0, die übrigen 332 Tests waren grün.

Review-Punkte:
- Security 1 (hoch, 103 Early Hints): behoben, `progressWriter.WriteHeader`, Tabellentest `TestNoEarlyHints`.
- Security 2 (mittel) und Code 1 (hoch), Service Worker: nach Entscheidung des Maintainers behoben. Es gilt `worker-src 'none'` außer für die vier Module. Den Worker-Skript-Abruf beantwortet der Proxy mit einem Abmelde-Skript statt `403`, so werden schon registrierte Worker entfernt. Die Restlücke der vier Module ist ehrlich benannt (ingress.md, sdk/ingress.md, Spec-Nachtrag), ein Folge-Job ist damit nicht nötig.
- Security 3, Code 4, UI 3 und UX 1 (Assistent): behoben.
- Code 2: behoben (gleich Security 1).
- Code 3: behoben (`IMKEREI_GEOCODER` in ingress.md, README der Imkerei).
- UX 2: behoben, Datenschutz-Satz im Update-Dialog (bei neuen Adressen) und im Assistenten.
- UX 3, UX 4 und UI 1, UX 5, UX 6: behoben (Texte wie vorgeschlagen).
- UX 7: behoben, Zeile entfällt bei `previous.image === ''`. Der Hinweis aus Runde 1 zum Rückgriff gilt nicht mehr.
- UX 8: nur für die Versionsnotiz: „Bitte die Imkerei aktualisieren, sonst bleibt die Karte leer.“ (gilt auch für die Adresssuche).
- UI 2: behoben (`translate="no"`, `font-mono`).

Hinweise für Reviewer:
- Die Ausnahme der vier Module hängt an der Kennung, nicht an der Signatur. So steht es auch in der Doku.
- `unregisterWorker` greift nur, wenn der Browser das Worker-Skript neu abruft. Das tut er bei Navigation und Registrierung höchstens 24 h nach der letzten Prüfung. Bis dahin kann ein alter Worker eines fremden Moduls noch antworten.
- 101 bleibt beim Filter ausgenommen, Upgrades lehnt der Proxy aber ohnehin vorher ab (`wantsUpgrade`).

## Runde 3
Status: FERTIG
Commits: 161d4adb0 Label origin lists and test all four worker modules
Geändert:
- web/app/src/components/module-browser-origins.tsx: Überschrift bekommt per `useId()` eine id, die Adressliste verweist mit `aria-labelledby` darauf.
- core/internal/ingress/proxy_test.go: `TestServiceWorkers` hat Zeilen für beitraege, finanzen und spenden (Worker-Skript erreicht das Modul, `worker-src 'self'`).
Prüfungen: ./scripts/check – grün (keine FAIL-Zeilen).
Review-Punkte:
- UI 2-1 (niedrig, Liste ohne Namen): behoben.
- Code 2-1 (niedrig, nur imkerei getestet): behoben.
- Richtigstellung zu Runde 2: Offline-Abläufe im Browser hat nur die Imkerei (imkerei/planung-offline). Die Aussage „Offline-Abläufe der vier eigenen Module laufen weiter“ war zu weit; beitraege, finanzen und spenden stehen zwar in `workerModules`, haben aber keine Offline-Abläufe im Browsercheck. Für alle vier belegt jetzt `TestServiceWorkers`, dass ihr Worker-Skript durchgeht.
Hinweise für Reviewer: keine Verhaltensänderung, nur Barrierefreiheit und Testabdeckung.
