# Imkerei 2h-i: Ort eines Stands auf der Karte zeigen und wählen

## Ziel
Wer einen Stand anlegt oder bearbeitet, muss heute Breiten- und Längengrad von Hand eintippen und sieht den Ort nirgends (Befund 2026-11-02). Nach diesem Job zeigt die Stand-Seite den Ort auf einer OSM-Karte, und im Stand-Formular lässt sich der Ort auf der Karte setzen, verschieben und zoomen oder vom Gerät (GPS) übernehmen. Die Karte lädt erst nach Klick (Entscheidung 2026-11-03).

## Umfang
- **Abhängigkeit:** `leaflet` 1.9.x (BSD-2) in `web/imkerei`, fest gepinnt, ohne `react-leaflet` (eine Lieferkette weniger, wir brauchen nur Karte, Kachel-Ebene, einen Marker). Begründung im Commit. Leaflet und sein CSS werden per `import()` erst beim Klick geladen (eigener Chunk), nicht beim Start der App.
- **Umgebung** (`cmd/imkerei/main.go`, README „Umgebung“): `IMKEREI_MAP_TILES`, Standard `https://tile.openstreetmap.org/{z}/{x}/{y}.png`; `off` schaltet die Karte ab. Gültig nur mit `{z}`, `{x}`, `{y}`, ohne weitere Platzhalter (kein `{s}`), `https`, `http` nur für Loopback-IP, `localhost` und `*.localhost` (Testkern). Ungültig bricht den Start ab (Exit 1, wie `VOS_TIMEZONE`). `IMKEREI_MAP_ATTRIBUTION` optional (Klartext für einen eigenen Kachel-Host); ohne sie gilt der i18n-Text „© OpenStreetMap-Mitwirkende“ (en „© OpenStreetMap contributors“) mit Link auf `https://www.openstreetmap.org/copyright`. Die Zeile `listening` nennt den Kachel-Host (nur Origin).
- **`GET /api/me`** liefert zusätzlich `map: {tiles, attribution}` oder `map: null` (bei `off`). Die Offline-Antwort aus `meta` (`lib/offline.ts`) bekommt kein `map`: ohne Netz keine Karte.
- **CSP** (`internal/webui`): Das Modul setzt für `index.html` und jede App-Route eine eigene CSP; der Ingress übernimmt sie (`core/internal/ingress/proxy.go`). Inhalt = Standard-CSP des Ingress plus Kachel-Origin: `default-src 'self'; script-src 'self' <core>; connect-src 'self' <core>; img-src 'self' <kachel-origin>; frame-ancestors 'none'` mit `<core>` = Origin von `VOS_OIDC_ISSUER` (wie `coreUrl`). Bei `off` ohne Kachel-Origin. Kein `style-src`-Zusatz: Leaflet setzt Stile per CSSOM (`el.style`), das CSP nicht sperrt; Stil-Attribute in HTML-Strings (divIcon, Attribution) sind verboten. Kein `data:` – Bilder aus `leaflet.css` werden nicht inline gebaut (`assetsInlineLimit` bzw. eigener Marker).
- **Referrer:** Ingress setzt `no-referrer`; OSM verlangt einen Referer von Browsern. Die Kachel-Ebene setzt `referrerPolicy: 'strict-origin'` (nur der Origin der Modul-Subdomain geht mit), sonst nichts geändert.
- **Komponente** `src/components/apiary-map.tsx` (plus `lib/map.ts` für reine Funktionen: Runden auf 6 Stellen, Startausschnitt): Platzhalter-Fläche mit Knopf, nach Klick Leaflet-Karte, `isolate` wie Stockkarte (Z-Index unter Dialogen). Marker als `L.divIcon` mit SVG (Lucide `MapPin`), Farben über Klassen mit Material-Tokens in `index.css`; Leaflet-Bedienelemente per Tokens überschrieben (keine festen Farben, `no-fixed-colors.test.ts` bleibt grün). Kein `map.locate()`, kein Vorab-Laden, `maxZoom` 19, keine eigenen Cache-Header.
- **Stand-Seite** (`pages/apiary-detail.tsx`): Hat der Stand Koordinaten und ist `map` gesetzt und Netz da, steht unter den Koordinaten „Karte anzeigen“; danach Karte nur lesend mit Marker, Zoom 15. Ohne Netz oder ohne `map`: nur die Koordinaten wie heute.
- **Stand-Formular** (`pages/apiary-form.tsx`): unter den Koordinatenfeldern „Ort auf der Karte wählen“. Karte startet am Marker (Zoom 15), sonst bei den Koordinaten eines eigenen Stands mit Koordinaten (Zoom 12), sonst Deutschland (Zoom 5). Klick setzt den Marker, Marker ist ziehbar; beides schreibt gerundet in die Felder (`setValue` mit Validierung, Formular wird „geändert“). Gültige Eingabe in den Feldern verschiebt den Marker. „Meinen Standort übernehmen“ (`navigator.geolocation`, nur auf Klick, auch ohne Karte und ohne Netz nutzbar) füllt die Felder; Fehler/Ablehnung als Text unter dem Knopf. „Ort entfernen“ leert beide Felder.
- **Service Worker:** unverändert (fremde Origins fasst er schon nicht an); ein Test in `sw.test.ts` hält fest, dass Kachel-URLs `null` ergeben.
- **Verarbeitungsverzeichnis** (`internal/api/vos.go`): Eintrag `map-tiles`, `Storage: "browser"`, Zweck „Kartenanzeige des Stand-Orts auf Klick“, Empfänger „Betreiber des Kachel-Hosts (Standard: OpenStreetMap Foundation, UK) – sieht IP-Adresse, Browser, Origin der Modul-Subdomain und den Kartenausschnitt (also den ungefähren Ort des Stands)“, Löschfrist „beim Modul keine Speicherung; Browser-Cache nach dessen Regeln; beim Kachel-Host nach dessen Datenschutzerklärung“. README: neuer Abschnitt „Karte“ mit denselben Angaben und den OSM-Regeln.
- **Browserprüfung:** Der Testkern (`core/cmd/vos-testcore`) bedient den Host `tiles-test2345.localhost:8399` mit einer festen, grauen 256×256-PNG für `/{z}/{x}/{y}.png` (Standardbibliothek `image/png`, sonst 404), `scripts/browsercheck` setzt `IMKEREI_MAP_TILES=http://tiles-test2345.localhost:8399/{z}/{x}/{y}.png`. Begründung: Das Testnetz hat keinen Weg nach draußen, und automatische Abrufe beim echten OSM-Server verbietet dessen Policy („headless bots“); eine eigene Origin prüft zugleich die echte CSP mit fremdem Kachel-Host und die Umgebungsvariable. Neuer Ablauf `web/e2e/flows/imkerei/karte.spec.ts`.
- i18n de + en für alle Texte, keine Kern-Migration, keine Datenbank-Migration.

## Nicht im Umfang
Übersichtskarte aller Stände, Suche nach Ort/Adresse (Geocoding), eigene Kacheln/PMTiles, Offline-Karten, Völker-Lageplan (2f), Einstellung des Kachel-Hosts in der Oberfläche des Kerns. Keine Änderung an `lib/queue.ts`, `lib/sync.ts` und den Durchsicht-Seiten (paralleler Job imkerei-bearbeiten-offline-b-bf45).

## Akzeptanzkriterien
1. Go-Tabellentest: `IMKEREI_MAP_TILES` – Standard, `off`, eigener `https`-Host, `http://tiles-test2345.localhost:8399/…` gültig; `http://example.org/…`, fehlendes `{z}`, `{s}`, kein URL → Start bricht mit Exit 1 ab.
2. Go-Test `webui`: Shell und App-Route tragen genau die CSP oben (mit und ohne Kachel-Host, `<core>` aus dem Issuer); Dateien unter `assets/` unverändert.
3. Go-Test: `GET /api/me` enthält `map` bzw. `map: null`; `/vos/records` enthält `map-tiles` mit allen Feldern de/en.
4. Vitest: Vor dem Klick auf „Karte anzeigen“ bzw. „Ort auf der Karte wählen“ wird Leaflet nicht importiert und kein `<img>` des Kachel-Hosts erzeugt.
5. Vitest: Ohne Netz (Offline-`me`) und bei `map: null` gibt es keinen Kartenknopf, die Koordinaten bleiben sichtbar.
6. Vitest: Klick auf die Karte und Ziehen des Markers schreiben auf 6 Stellen gerundete Werte in die Felder; Eingabe in die Felder verschiebt den Marker; „Ort entfernen“ leert beide; Speichern sendet die Werte wie bisher.
7. Vitest: „Meinen Standort übernehmen“ ruft `getCurrentPosition` nur auf Klick; Ablehnung zeigt den Hinweistext.
8. Vitest: Die Attribution ist sichtbar (Standardtext mit Link bzw. `IMKEREI_MAP_ATTRIBUTION` als Text, HTML darin wird nicht interpretiert).
9. `sw.test.ts`: `strategy` liefert für eine Kachel-URL `null`.
10. Browserprüfung `imkerei/karte`: Stand anlegen → „Ort auf der Karte wählen“ (bis dahin keine Anfrage an `tiles-test2345`) → Klick in die Karte setzt Koordinaten → Speichern → Stand-Seite → „Karte anzeigen“ zeigt Marker und Attribution; Kachel-Anfragen tragen `Referer` mit dem Modul-Origin; keine CSP-, Konsolen-, axe- oder Overflow-Befunde (Handy und Desktop).
11. `./scripts/check` grün.

## Sicherheit & Datenschutz
- Rechte unverändert: Karte auf der Stand-Seite für alle, die den Stand sehen; Ort setzen nur im Formular (`imkerei.staende.schreiben`, Rolle ab `EDITOR` wie heute).
- Der Kachel-Host erfährt IP, Browser, Modul-Origin und den Ausschnitt (= ungefährer Ort eines Stands, oft nahe der Wohnung). Deshalb nur nach Klick, nie automatisch, nie im Hintergrund, kein Vorab-Laden; Hinweis direkt am Knopf („Lädt Kartenbilder von <Host>“). Das Modul selbst bleibt bei `"egress": false`: Kacheln holt der Browser, nicht der Container.
- Geolocation nur auf Klick; der Wert landet nur in den Feldern, nicht in Logs, nicht im Browser-Speicher.
- Keine neuen Daten auf dem Gerät (keine Kacheln im Service-Worker-Cache, keine Koordinaten in Schnappschüssen).
- Attribution-Text aus der Umgebung wird escaped (Leaflet setzt sie per `innerHTML`).

## Bedienung
Kein Assistent. Knöpfe „Karte anzeigen“, „Ort auf der Karte wählen“, „Meinen Standort übernehmen“, „Ort entfernen“; Hinweis „Lädt Kartenbilder von {{host}}. Der Dienst sieht dabei Ihre IP-Adresse und den Kartenausschnitt.“ Karte mit Tastatur bedienbar (Leaflet-Zoom, Pfeiltasten); die Koordinatenfelder bleiben die barrierefreie Eingabe. Alle Texte über i18n (de + en), Farben nur über Tokens.

## Vorbild
Stockkarte `apps/frontend/src/components/common/map-picker.tsx` (Klick setzt Marker, `isolate` gegen Z-Index-Konflikte). Nicht übernommen: `react-leaflet`, automatisches `map.locate()`, `{s}`-Subdomains, PNG-Standardmarker.

## Später
- **2h-ii Übersichtskarte:** alle Stände mit Koordinaten auf der Stand-Liste (Umschalter Liste/Karte, Marker verlinkt den Stand), gleiche Komponente.
- **2h-iii Suche nach Ort/Adresse – Abwägung zur Freigabe:** (a) Nominatim direkt aus dem Browser (`connect-src` für den Host, `IMKEREI_GEOCODER_URL`, Standard `off`): Nominatim sieht IP und Suchbegriff; Policy verlangt höchstens 1 Anfrage/s, keine Autovervollständigung, Namensnennung – also nur auf Knopf „Suchen“. (b) Über das Modul (`egress: true`): verbirgt die IP der Person, aber das Modul bekommt Internet und alle Suchen laufen unter einer Kennung, Drosselung für den ganzen Verein. (c) Eigener Ortsindex (z. B. Gemeinden aus OSM/GeoNames, einige MB im Image): kein Drittanbieter, aber nur Orte, keine Adressen. Empfehlung: (c) für Gemeinden als Standard, (a) optional hinter Klick; Entscheidung durch den Maintainer.
- Kachel-Host und Geocoder in der Modul-Einstellung des Kerns statt nur per Umgebung.
