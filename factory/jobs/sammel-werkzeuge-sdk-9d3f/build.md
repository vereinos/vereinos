## Runde 1
Status: FERTIG
Commits: d37c6ab Unify CLI help, add test core hint page, harden nav and bar
Geändert:
- `core/cmd/vos/main.go`, `members.go`, `roles.go`: Hilfe-Regel (Kommentar über `run`), `<cmd> -h|--help|help` mit Exit 0 (Hilfe auf stderr wie bei den Flag-Hilfen, oberste Ebene weiter stdout), unbekannter Befehl `vos: unknown command "<x>"` + Hilfe, Exit 2; `x` sind die ersten höchstens zwei Wörter (`members`, `module check`, `help members`). Ohne Argumente unverändert. Unterbefehl-Fehler einheitlich `unknown command "members join"`.
- `core/cmd/vos/main_test.go`: Tabellentest `TestHelpAndUnknownCommands` (AK 1 plus `logout -h`, `module --help`, `members help` …).
- `core/internal/supervisor/supervisor.go` (nur Befehlsauswahl): `--help`/`-h`/`help` oben und nach jedem Unterbefehl Exit 0 (Hilfe auf stderr, wie die bestehende), `vos-supervisor: unknown command "bakup"` + Hilfe, Exit 2; ohne Argumente unverändert.
- `core/internal/supervisor/supervisor_test.go`: Tabellentest über alle Unterbefehle × drei Hilfe-Schreibweisen, `bakup`, `help install`.
- `CONTRIBUTING.md`: neuer Abschnitt „Befehle“ mit einem Absatz zur Regel (es gab keinen Abschnitt dieses Namens).
- `core/internal/modcall/verify_test.go`: `rawNumberCases` (iat `1793016000.0`, exp `1.79301606e9`, Rohtext im signierten Payload, `valid: false`), signiert mit eigenem Schlüssel `k-raw`; neues Flag `-add` hängt fehlende dieser Fälle samt öffentlichem `k-raw` an; `TestVectors` verlangt beide Fälle; `TestRawNumbersOnlyFailForTheirText` zeigt, dass dieselben Werte als Ganzzahl gültig sind.
- `sdk/testdata/vos-call/cases.json`, `jwks.json`: nur angehängt (git diff: 29 Zeilen hinzu, 0 entfernt).
- `sdk/vosauth/vosauth_test.go`: erwartet jetzt 3 Schlüssel.
- `sdk/pflicht-endpunkte.md`: Schritt 3 (Rohtext, `JSON.parse`, Go lehnt ab), Testvektoren (drei Schlüssel, `-add`).
- `core/cmd/vos-testcore/corepage.go` (neu) + `testcore.go`: Hinweisseite für `GET /{$}`, `/konto/`, `/anmelden`, `/verwaltung/`; eigenes `html/template`, CSP wie in der Spec, `no-store`, `Vary: Accept-Language`, de/en nach Gewicht `q`, Rückfall de.
- `core/cmd/vos-testcore/corepage_test.go` (neu): AK 4 und 5 (5 Pfade × 5 Sprach-Header, `/gibtsnicht`, `/kontox`, `/anmelden/weiter`, unbekannter Modul-Host → 404), `pageLanguage`-Tabelle.
- `web/topbar/src/styles.ts`, `nav-styles.ts`: `:host`-Eigenschaften mit `!important`, `:host([hidden]) { display: none !important; }`.
- `web/topbar/src/nav.ts`: Beobachter filtert Attribut-Änderungen auf direkte Kinder; Dokument-Listener nur, solange „Mehr“ offen ist (`listenToDocument`, auch beim Zurücksetzen in `render` und in `disconnectedCallback`).
- `web/topbar/src/nav.test.ts`, `topbar.test.ts`: Regel-Tests für `!important`/`:host([hidden])`, Enkel-/Kind-Attribut, zwei `<vos-nav>` mit Listener-Zählung, Escape, Entfernen.
- `sdk/topbar.md`, `sdk/nav.md`: je ein Satz zu `!important`/`hidden`; `nav.md` außerdem der Satz, dass das Element `aria-current` nicht selbst umsetzt, und dass nur Attribute an den Links selbst zählen.
- `docs/browserpruefung.md`: Hinweis auf BuildKit mit Installationsweg je System; Hinweisseite des Testkerns in der Liste der Attrappen.
Prüfungen: ./scripts/check – grün (`.cache/check.log`, inkl. `packaging`). `./scripts/browsercheck` (Imkerei) Exit 0, `--module chat` Exit 0, `--selftest` Exit 1 mit genau axe, console, csp, overflow (Logs `.cache/bc-*.log`).
Review-Punkte: – (Runde 1)
Hinweise für Reviewer:
- Abweichung von der Spec bei den Testvektoren, auf Weisung des Auftraggebers: kein `-update` (das hätte alle Schlüssel und Fälle neu erzeugt, auf die sich Module und andere Sprachen verlassen). Die privaten Teile von `k-main`/`k-second` sind nirgends gespeichert, darum signiert ein dritter Schlüssel `k-raw` nur die zwei neuen Fälle; `jwks.json` hat jetzt drei Schlüssel. Eine fremde Umsetzung, die genau zwei Schlüssel erwartet, muss das anpassen (wie `sdk/vosauth`). `-add` prüft, dass alles vor den neuen Einträgen byteweise gleich bleibt, und bricht sonst ab.
- Hilfe nach einem Unterbefehl geht bei `vos` auf stderr (wie die schon bestehende Flag-Hilfe `vos login --help`), die oberste Hilfe weiter auf stdout; beim Supervisor alles auf stderr wie bisher.
- jsdom wertet `:host` nicht aus (geprüft), daher Regel-Tests statt berechnetem Stil für `hidden`.
- `vos-supervisor version` und der `printVersion`-Pfad in `core/cmd/vos-supervisor` sind unverändert.

## Runde 2
Status: FERTIG
Commits: b91ee81 Catch bare help only at the top level of vos and vos-supervisor
Geändert:
- `core/internal/supervisor/supervisor.go` – nach einem Befehl fängt `Main` nur noch `-h`/`--help` ab; das bloße `help` nur als einziges Argument; Kommentar über `Main` angepasst.
- `core/internal/supervisor/supervisor_test.go` – Tabellentest ohne `<befehl> help`, dafür `list help` → Exit 2 „unexpected argument“; neuer `TestModuleNamedHelp`: installiertes Modul mit ID `help`, `stop help`, `start help`, `remove help` (genau zwei Argumente, Verzeichnis über `VOS_SUPERVISOR_DIR`) wirken auf das Modul.
- `core/cmd/vos/main.go` – gleiche Regel für `vos`; `vos module|members|roles` ohne Unterbefehl → `vos: missing subcommand for "<x>"` mit voller Hilfe; `vos module validate` ohne Datei → `missing file for "module validate"` statt „unknown command“; Kommentar über `run` angepasst.
- `core/cmd/vos/client.go` – `usageError.withUsage` und `unknownCommand`: unbekannter (Unter-)Befehl druckt die volle Hilfe statt nur den Hinweis.
- `core/cmd/vos/members.go`, `roles.go` – unbekannter Unterbefehl über `unknownCommand`, also gleich ausführlich wie ein unbekannter Hauptbefehl.
- `core/cmd/vos/main_test.go` – Tabellentest prüft die genaue erste stderr-Zeile und ob die volle Hilfe folgt; neue Fälle `members help`, `version help`, `login help` (Exit 2), `module validate`, `members bakup x`.
- `CONTRIBUTING.md` – Abschnitt Befehle: bloßes `help` nur auf oberster Ebene, mit Begründung (Modul-ID `help`); „missing subcommand“ von `vos`.
Prüfungen: ./scripts/check – grün (Protokoll `.cache/check-r2.log`)
Review-Punkte:
- review-security-1 [mittel] `help` nach Unterbefehl: behoben wie vorgeschlagen (Variante 1), `manifest.ReservedIDs` unverändert. Abweichung von der Spec (Akzeptanz-Regel „`help` … direkt nach einem Unterbefehl“) bewusst auf Anweisung; AK 1/2 der Spec verlangen nur `--help`/`-h` nach Befehlen und bleiben erfüllt.
- review-ux-1 [niedrig] 1 „missing subcommand“: behoben. 2 unbekannter Unterbefehl gleich ausführlich: behoben (volle Hilfe direkt darunter).
- review-ux-1 [niedrig] 3, review-ui-1, review-code-1 (niedrig): laut Auftrag keine Änderung.
Hinweise für Reviewer:
- `vos-core` nimmt `help` nach Unterbefehlen weiter an (z. B. `vos-core module-health help`, `backup help`, `oidc-client help`). Bei `module-health <id>` hat das dieselbe Form wie der Befund (Modul `help` nicht prüfbar, Exit 0), allerdings nur lesend. Außerhalb dieses Jobs gelassen; Vorschlag als Folgepunkt für den Backlog.
- `vos login help` meldet jetzt `login: want 0 argument(s), got 1` mit Hinweis statt der Hilfe.
