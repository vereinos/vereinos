# Sammeljob: CLI-Hilfe, Hinweisseite im Testkern, robuste Leiste und Menü

## Ziel
Kleine offene Folgen aus kern-cli-modcall-d73a, sdk-modul-menue-65b6 und sdk-leiste-volle-breite-3f3c gebündelt: Wer die Befehle `vos` und `vos-supervisor` nutzt, bekommt die gleichen Meldungen und Exit-Codes wie bei `vos-core`. Wer im Testkern auf Kern-Links der Leiste klickt, sieht eine erklärende Seite statt `404 page not found`. `<vos-topbar>` und `<vos-nav>` halten Seiten-Resets stand. Keine neuen Funktionen, keine Migration.

## Umfang
Vorab geprüft: `sdk/nav.md` nennt schon, dass die SPA nach `preventDefault()` `aria-current` umsetzt, aber nicht, dass das Element es **nicht** selbst tut – nur dieser Satz kommt dazu. Alles andere ist offen.

1. **CLI (`core/cmd/vos`, `core/internal/supervisor`)**
   - Gemeinsame Regel, festgehalten im Kommentar über `run`/`Main` und in `CONTRIBUTING.md` (Abschnitt Befehle, ein Absatz): `-h`, `--help` oder `help` als einziges Argument – auf oberster Ebene oder direkt nach einem Unterbefehl (`vos members --help`) – zeigt die Hilfe, Exit 0. Ein unbekannter Befehl meldet `<programm>: unknown command "<x>"` auf stderr, darunter die Hilfe bzw. der Hinweis auf sie, Exit 2. Der Ausgabestrom der bestehenden Hilfen (stdout/stderr) bleibt unverändert.
   - `vos`: unbekannter Befehl (`vos bakup`, `vos members`, `vos module`) meldet „unknown command“ statt nur die Hilfe; `vos members|roles -h|--help|help` mit Exit 0. Ohne Argumente bleibt es wie heute.
   - `vos-supervisor`: `--help`, `-h`, `help` mit Exit 0; unbekannter Befehl wie oben.
   - Testvektor: In `core/internal/modcall/verify_test.go` (Generator von `sdk/testdata/vos-call/cases.json`) zwei Fälle mit `valid: false`: `iat` als `1793016000.0` und `exp` in Exponentschreibweise (z. B. `1.79301606e9`), Rohtext im signierten Payload. Neu erzeugen mit `-update` (neue Schlüssel sind in Ordnung).
   - `sdk/pflicht-endpunkte.md` Schritt 3: `iat`/`exp` müssen im JSON-Text ganze Zahlen ohne Bruchteil und ohne Exponent sein; `JSON.parse` macht aus `1.0` und `1e3` Ganzzahlen, eine JavaScript-Umsetzung muss deshalb den Rohtext prüfen (Go lehnt ab).
2. **Testkern (`core/cmd/vos-testcore`, nur dort)**
   - Neue Datei `corepage.go`: Hinweisseite „Testumgebung: Hier wäre der Kern des Vereins“ mit einem Satz Erklärung und Link „Zurück zum Modul“ auf `tc.moduleURL + "/"`. Status 200, `text/html; charset=utf-8`, eigenes `html/template`, kein Skript, kein Inline-Style, eigener Header `Content-Security-Policy: default-src 'none'; base-uri 'none'; form-action 'none'; frame-ancestors 'none'`.
   - Sprache aus `Accept-Language` (de oder en, Rückfall de), `lang` am `<html>`; beide Texte im Code des Testkerns (kein i18n-Paket nötig, keine Oberfläche des Produkts).
   - Registriert im Kern-Mux nur für die Pfade, auf die die Leiste verlinkt: `GET /{$}`, `GET /konto/` (Teilbaum), `GET /anmelden`, `GET /verwaltung/` (Teilbaum). Kein Catch-all: andere unbekannte Pfade auf dem Kern-Host bleiben 404.
   - Nicht berührt: OIDC-, Topbar-, Mitglieder-, Selbsttest-, Status-, `notifications`-/`counters`-Attrappen-, Kachel- und Geocoder-Pfade; Modul-Hosts (Weiterleitung über `ingress.Proxy.Wrap`); unbekannte Modul-Hosts behalten die 404-Seite des Proxys.
3. **SDK `:host` (`web/topbar/src/styles.ts`, `nav-styles.ts`)**: `display`, `position`, `top`, `z-index`, `height` der Leiste und `display` des Menüs mit `!important`, wie schon `margin-left`. Dazu `:host([hidden]) { display: none !important; }` in beiden, damit `hidden` am Element weiter wirkt. Kommentar knapp, `sdk/topbar.md`/`sdk/nav.md` je ein Satz.
4. **`<vos-nav>` (`web/topbar/src/nav.ts`)**
   - Beobachter: Attributänderungen zählen nur, wenn das Ziel ein direktes Kind ist (Filter im Callback); Kinder, Text in Kindern (`subtree` für `childList`/`characterData`) wie heute.
   - Dokumentweite `keydown`/`pointerdown`-Listener nur, solange das eigene „Mehr“ offen ist (beim Öffnen anmelden, beim Schließen und in `disconnectedCallback` abmelden). Mehrere `<vos-nav>` stören sich so nicht.
   - `docs/browserpruefung.md`: Hinweis, dass `./scripts/browsercheck` BuildKit (`docker buildx`) braucht, mit dem Installationsweg je System; kein Umbau des Skripts.

## Nicht im Umfang
- Kein Kern-Paket außer `core/internal/supervisor` (nur Befehlsauswahl) und `core/internal/modcall` (nur Testcode) wird geändert; keine Änderung an `core/internal/ingress`, `topbar`, `webui`.
- Keine neue Hilfe-Bibliothek, kein Umbau bestehender Unterbefehl-Hilfen von `vos-core`.
- Kein Rückfall auf den alten Docker-Builder.

## Akzeptanzkriterien
1. Tabellentest `core/cmd/vos`: `bakup`, `members`, `module` → Exit 2, stderr enthält `unknown command`; `help`, `-h`, `--help`, `members --help`, `roles -h`, `login --help` → Exit 0.
2. Tabellentest `core/internal/supervisor`: `--help`, `-h`, `help` und `<jeder Unterbefehl> --help` → Exit 0; `bakup` → Exit 2 mit `unknown command "bakup"`.
3. `go test ./core/internal/modcall` (Vektoren) und `./sdk/...` grün; `cases.json` enthält die beiden neuen Fälle mit `valid: false`, die Go-Referenz lehnt sie ab.
4. Testkern-Test: `GET` auf Kern-Host `/`, `/konto/sicherheit`, `/konto/meine-daten`, `/anmelden`, `/verwaltung/loeschungen` → 200, HTML mit Link auf die Modul-URL, kein `<script`, CSP-Header gesetzt; mit `Accept-Language: en` englischer Text und `lang="en"`.
5. Testkern-Test: `/gibtsnicht` auf dem Kern-Host → 404; unbekannter Modul-Host → 404; bestehende Tests für OIDC, Topbar, Mitglieder, Attrappen, Selbsttest, Kacheln, Geocoder unverändert grün.
6. `packaging/packaging_test.go` grün (Testkern nicht im Release/`.deb`).
7. Vitest: `STYLES` und `NAV_STYLES` enthalten die genannten Eigenschaften mit `!important` und `:host([hidden])`; ein Test mit `hidden` am Element bleibt unsichtbar (berechneter Stil oder Regel-Test).
8. Vitest `nav.test.ts`: Attributänderung an einem Enkel (`<a><span title>`) löst kein Neuzeichnen aus, an einem Kind schon; zwei `<vos-nav>`: ohne offenes „Mehr“ keine Dokument-Listener, Escape schließt nur das offene; nach Entfernen keine Listener mehr.
9. `./scripts/check` grün; `./scripts/browsercheck` (Imkerei), `--module chat` grün; `--selftest` findet genau seine bekannten Befunde.

## Sicherheit & Datenschutz
- Hinweisseite zeigt keine personenbezogenen Daten, liest nur `Accept-Language`, schreibt nichts in Logs. Strenge CSP, keine Skripte.
- Testkern bleibt außerhalb von Release und `.deb`; Modulgrenzen unverändert (Testkern nutzt nur bestehende Kern-Pakete lesend).
- Neue Testvektoren enthalten nur öffentliche Schlüssel (`jwks.json`), wie bisher.

## Vorbild
Hilfe-Konvention wie bei `git`/`go`: `-h` an jeder Stelle, unbekannter Befehl mit Exit 2 – übernimmt die schon bei `vos-core` gelebte Regel.

## Später
- Kontrast der Aktiv-Pille von `<vos-nav>` bei künftigen Themes prüfen (Folge aus sdk-modul-menue-65b6).
- `./scripts/browsercheck` ohne BuildKit (Rückfall auf den alten Builder), falls der Hinweis nicht reicht.
- Gemeinsames Hilfe-Paket für alle drei Befehle, falls die Regel weiter auseinanderläuft.
