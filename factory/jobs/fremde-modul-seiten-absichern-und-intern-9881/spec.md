# Fremde Modul-Seiten absichern und `egress` ehrlich benennen

## Ziel
Heute setzt der Ingress seine CSP nur, wenn ein Modul keine eigene schickt (`core/internal/ingress/proxy.go:698`). Ein fremdes Modul kann seine Oberfläche deshalb Daten an beliebige Adressen schicken lassen, auch mit `egress: false` (Prüfung Architektur 2.3). Danach setzt der Kern auf jede Modul-Antwort eine Obergrenze, die das Modul nur noch enger machen kann. Außerdem sagt die Oberfläche bei `egress: true` ehrlich, dass das Modul auch das eigene Netz erreicht (2.2).

## Umfang
1. **Obergrenze als zweiter Header** (`core/internal/ingress/proxy.go`): `modifyResponse` hängt an jede Modul-Antwort mit `h.Add` eine zweite `Content-Security-Policy` an. Der Browser erzwingt beide Policies. Die Policy des Moduls bleibt stehen und kann nur weiter einschränken. Schickt das Modul keine CSP, setzt der Kern wie heute zusätzlich `defaultCSP`, damit nichts lockerer wird. Die Obergrenze (`<kern>` = Origin von `public_url`, `<extra>` = Browser-Ziele, siehe 2):
   `default-src 'self'; script-src 'self' <kern>; style-src 'self' 'unsafe-inline'; img-src 'self' data: blob: <extra>; media-src 'self' data: blob:; font-src 'self' data:; connect-src 'self' <kern> <extra>; worker-src 'self'; frame-src 'self' blob:; manifest-src 'self'; object-src 'none'; base-uri 'self'; form-action 'self' <kern>; frame-ancestors 'none'`.
   Inline-Stile sind erlaubt, weil jedes Nachladen aus CSS über `img-src`/`font-src` läuft. So bleiben die Hash-Stile der Druckseiten gültig.
2. **Browser-Ziele im Manifest:** Das neue optionale Feld `browser_origins` steht oben im Manifest, nicht unter `ingress`, weil Updates `ingress` nie ändern dürfen. Es ist eine Liste von höchstens 4 Einträgen, jeweils `https://<DNS-Name>[:Port]`, ohne Pfad, ohne `*`, ohne IP-Adresse und ohne `localhost`. Dazu kommen `sdk/module.schema.json`, die Prüfung in `core/internal/manifest` und ein Feld `BrowserOrigins` in `ingress.Module` aus dem gespeicherten, zugestimmten Manifest. Die Imkerei trägt `https://tile.openstreetmap.org` und `https://nominatim.openstreetmap.org` ein. **Annahme:** Das Feld gehört zu Vertrag 1. Der Job wird nach `modulvertrag-1-und-katalogformat-2-4da8` gemergt und auf dessen Stand gebracht. Die Regel für `contract` und das Katalogformat bleiben bei jenem Job.
3. **Zustimmung beim Update:** `consentChanges` (`core/internal/supervisor/update.go`) meldet die neue Art `browser_origins`, wenn sich die Menge ändert. Die Art kommt in beide `consentKinds`-Listen (Supervisor `jobs.go`, Kern `modules/jobs.go`). Der Update-Dialog zeigt neue und wegfallende Ziele. Die Modul-Details zeigen unter „Technische Angaben“ eine Zeile „Lädt im Browser von“.
4. **Kein Bericht nach außen:** Der Ingress entfernt `Content-Security-Policy-Report-Only`, `Report-To`, `Reporting-Endpoints` und `NEL` aus Modul-Antworten. Aus der Modul-CSP streicht er die Anweisungen `report-uri` und `report-to`, denn Berichte unterliegen nicht der CSP und tragen Daten in `blocked-uri`. Sonst schreibt der Ingress die Modul-CSP nicht um.
5. **Testkern:** `core/cmd/vos-testcore` setzt `BrowserOrigins` der Imkerei direkt auf seinen Kachel-Host und Geocoder. `scripts/browsercheck` schreibt beide CSP-Header in `report.json` (`csp.module` als Liste).
6. **Texte zu `egress`** (`web/app/src/locales/{de,en}.json`). `egress` selbst bleibt unverändert. `modules.catalog.egress`: „Darf ins Internet und ins eigene Netz“ / „May reach the internet and your own network“. Passend dazu: `modules.detail.internet` („Netzzugang“), `.yes`, `.no`, `modules.update.egressOn`, `.egressOff` und `.nothing`. Neue Schlüssel für 3 in beiden Sprachen.
7. **Doku:** `docs/ingress.md` (Abschnitt CSP: Obergrenze, Browser-Ziele, Grenzen wie unten), `sdk/`-Beschreibung von `module.json`, `docs/hilfe/de/module.md` (Wortlaut zu `egress`), `docs/supervisor.md` (neue Zustimmungsart).

## Nicht im Umfang
- Filter oder Ziel-Listen für `egress`, Ausgangs-Tor im Kern (Prüfung 2.2, Variante B, 2027.4.0).
- Eingriffe in Seitennavigation, `Location`-Weiterleitungen und `<meta>`-Tags im HTML.
- Neue Modulversionen und Images. Die Imkerei-Version mit `browser_origins` erscheint in Phase 3 des Releases. Bis zu ihrem Update bleiben Karte und Adresssuche einer bestehenden Imkerei-Installation leer. Das wird bewusst hingenommen, keine Migration.
- `contract`-Regel, Katalogformat, Katalog-Karten außer dem einen Text.

## Akzeptanzkriterien
1. Tabellentest im Ingress: Schickt ein Modul `default-src *` oder `connect-src https://evil.example`, kommen bei der Antwort zwei CSP-Header an, und der zweite ist die Obergrenze. Ohne Modul-CSP kommen `defaultCSP` und die Obergrenze an. `report-uri`/`report-to` sind aus der Modul-CSP entfernt. `Report-To`, `Reporting-Endpoints`, `NEL` und `…-Report-Only` fehlen.
2. Die Obergrenze enthält `<extra>` nur für Module mit `browser_origins`. Ein Modul ohne das Feld bekommt in `img-src`/`connect-src` keine fremde Origin.
3. Die Manifest-Prüfung lehnt `http://…`, `https://*.x.org`, `https://[geschwärzt]`, `https://localhost`, Pfade, Duplikate und mehr als 4 Einträge ab (`vos module validate`, Tabellentest). `modules/*/module.json` bleiben gültig.
4. `consentChanges` meldet `browser_origins` bei hinzugefügtem, entferntem oder geändertem Ziel, nicht bei geänderter Reihenfolge. Ein Update ohne diese Zustimmung wird abgelehnt (Test).
5. `./scripts/browsercheck --module <id>` endet für alle fünf Module mit Exit 0: Druckfenster (`blob:`), Service Worker, Karte und Geocoder der Imkerei und Dateien im Chat laufen ohne CSP-Befund. `./scripts/browsercheck --core` endet mit Exit 0.
6. Ein Browsercheck-Selbsttest oder ein Ablauf belegt: `fetch('https://evil-test2345.localhost:8399/')` aus einer Modul-Seite wird blockiert und als CSP-Befund gemeldet.
7. de und en haben die neuen und geänderten Texte. `scripts/i18ncheck` und `./scripts/check` sind grün.

## Sicherheit & Datenschutz
- Modulgrenze: Die Obergrenze setzt nur der Kern, das Modul kann sie weder ersetzen noch lockern. Browser-Ziele gelten erst nach Zustimmung der Verwaltung (Installation oder Update).
- **Was CSP nicht verhindert (in `docs/ingress.md` offen benennen):** Navigation der ganzen Seite oder `window.open` zu fremden Adressen mit Daten in der URL (`navigate-to` gibt es in keinem Browser). DNS-Vorabauflösung (`dns-prefetch`/`preconnect`) mit Daten im Hostnamen. WebRTC zu fremden STUN/TURN-Servern (die Anweisung `webrtc` wird nicht unterstützt). Daten, die eine Person selbst kopiert oder herunterlädt. Missbrauch der eigenen Kern-APIs im Rahmen der Rechte des Moduls. Die Obergrenze sperrt das stille Absenden im Hintergrund, nicht eine absichtlich böse Seite.
- Keine neuen personenbezogenen Daten, keine Löschfristen. Die Browser-Ziele der Imkerei sind schon in `docs/datenschutz/imkerei.md` und `/vos/records` beschrieben.

## Bedienung
Kein Assistent. Neue Zeilen im vorhandenen Update-Dialog und in den Modul-Details, Texte über i18n (de + en), ohne Fachbegriff „CSP“: „Die Oberfläche lädt im Browser Inhalte von: …“.

## Vorbild
Browser-Erweiterungen (Chrome Manifest V3): Der Browser erzwingt eine Mindest-CSP, die Erweiterung kann sie nur verschärfen. Neue Host-Rechte brauchen beim Update eine Zustimmung. Home Assistant zeigt Zugriffe von Add-ons vor der Installation an.

## Später
- `egress` mit Zielen oder Tor im Kern (2027.4.0). Danach den Text auf „nur diese Ziele“ ändern.
- Einen `Location`-Header zu fremden Hosts in Modul-Antworten melden oder sperren.

## Nachtrag 2026-12-17 (Runde 2, Entscheidung des Maintainers)
- **Service Worker:** Antworten, die ein Service Worker selbst baut, tragen weder die CSP des Moduls noch die Obergrenze. Darum behalten nur die Module `beitraege`, `finanzen`, `imkerei` und `spenden` `worker-src 'self'`; alle anderen bekommen in der Obergrenze `worker-src 'none'`. Für diese anderen Module beantwortet der Proxy jede Anfrage mit `Service-Worker: script` selbst, ohne das Modul zu fragen, mit einem Skript, das die Caches der Modul-Subdomain leert und den Worker abmeldet (`self.registration.unregister()`). Die Liste steht an einer Stelle im Kern mit Begründung.
- **Ehrlich benennen (`docs/ingress.md`, `sdk/ingress.md`, `docs/module-anbieten.md`):** Für die vier eigenen Module bleibt die Lücke über Service Worker bestehen; sie laufen durch Review und Signatur des Projekts. Die Ausnahme hängt an der Kennung: Wer selbst am Server ein Modul mit einer dieser Kennungen installiert, fällt auch darunter. Fremde Module dürfen vorerst keine Worker nutzen.
- **Zwischenantworten:** `1xx`-Antworten eines Moduls (etwa `103 Early Hints`) gibt der Proxy nicht an den Browser weiter, ihre Header kämen sonst ohne Obergrenze an.
- **Prüfung:** Der Browsercheck zeigt, dass die Registrierung eines Workers beim Selbsttest-Modul scheitert und die Offline-Abläufe der vier eigenen Module weiter laufen.
- **Bedienung:** Der Install-Assistent nennt im ersten Schritt Netzzugang und Browser-Ziele vor der Zustimmung, mit dem Satz, dass diese Adressen etwas über die Nutzer erfahren.
