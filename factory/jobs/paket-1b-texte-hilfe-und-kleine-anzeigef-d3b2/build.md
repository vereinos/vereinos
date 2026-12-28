## Runde 1
Status: FERTIG
Commits: 8182d6939 Clearer texts, help pages and a short ending for updates

Geändert:
- `web/app/src/components/module-catalog.tsx`, `module-capabilities.tsx`, `module-updates.tsx`, `lib/modules.ts`, `pages/admin-modules.tsx`: Link zur Hilfe „Ein einzelner Server“; Reiter „Updates“ nennt neuere Versionen installierter Module, die erst ein neueres VereinOS brauchen
- `pages/admin-club.tsx`: Kachel heißt nach der Einrichtung „Angaben zum Verein ändern“, Ziel unverändert
- `pages/admin-terminal.tsx`, `lib/help.ts`: Link zur Terminal-Hilfe, zwei neue Hilfeseiten eingetragen
- `locales/de.json`, `en.json`: neue Texte, „Weitere Zugänge“ sagt, woher Gäste kommen, „Das Hinzufügen dauert …“
- `docs/hilfe/{de,en}`: neu `imkerei-helfer.md`, `terminal.md`; Abschnitte in `kern-update.md`, `gaeste.md`; Verweise in `module.md`, `module-faehigkeiten.md`, `rollen.md`, `imkerei.md`
- `packaging/install.sh`, `get.sh`: kurzes Ende beim Update, nur Ausgabe
- `core/cmd/vos/import.go`, `docs/import.md`: Hinweis, dass E-Mail eingeschaltet sein muss
- `docs/installation.md` (kurzer Update-Weg), `docs/abnahme-debian-vm.md` (`vos version`), `docs/verein.md`, `docs/projektfuehrung.md` und `factory/README.md` (Horst-Probe), `docs/browserpruefung.md`, `CHANGELOG.md`
- Tests: neben dem Code, dazu der Browserablauf `web/e2e/flows/core/hinweise.spec.ts`

Prüfungen:
- `./scripts/check`: grün, auf dem Inhalt des Commits
- `./scripts/browsercheck --core`, Lauf 1: rot (Exit 2), 391 bestanden, 2 gescheitert, 4 nicht gelaufen. Beide Fehler (`person-aendern`, `person-einrichten`, desktop-dunkel) sind HTTP 500 mit SQLite „disk I/O error (6410)“ im Kern-Log. Der Lauf hatte einen Stand kurz vor dem Commit; parallel lief zeitweise `./scripts/check`.
- `./scripts/browsercheck --core`, Lauf 2 auf dem Commit: grün (Exit 0), 397 bestanden, 232/232 Abläufe, kein „disk I/O error“
- `git diff github/main --stat -- modules .claude sdk`: leer

Review-Punkte: keine (Runde 1)

Hinweise für Reviewer:
- `install.sh`: Kurz endet nur ein Lauf mit vorher installiertem Paket, ohne geänderte Konfiguration und ohne Einmal-Code. `core_get public_url` dient dort nur der Anzeige. Dieselbe schon gesetzte Adresse mit `--domain` gilt nicht als neu.
- `install.sh`, über die Spec hinaus: Der Hinweis „Port … Ohne Internetadresse macht das nichts“ entfällt, wenn schon eine https-Adresse gesetzt ist. Er wäre beim Update mit `--yes` hinter nginx falsch.
- Läuft `vos-core` nach dem Update nicht, bleibt der Exit-Code 0 wie bisher („Exit-Codes unverändert“).
- Reiter „Updates“: Module ohne Herausgeber (von Hand installiert) bekommen keinen Satz.
- Kachel: „Von selbst wird nichts neu angelegt“ statt „nichts“, weil der Schritt „Du im Verein“ auf Wunsch ein Mitglied anlegt.
- Hilfe `kern-update`: Der Link führt zur deutschen Installationsanleitung auf GitHub; die englische Seite sagt das dazu.
- Bilder in `bilder/`: Desktop und 360 px, die Kachel auch dunkel. Sie stammen aus Lauf 2.

## Runde 2
Status: FERTIG
Commits: a1e488336 Installer: no used one-time code; help and hints as reviewed

Geändert:
- `packaging/install.sh`: steht beim Update oder erneuten Lauf ein Einmal-Code im Journal, fragt das Skript den laufenden `vos-core` auf demselben Server (öffentlicher Status der Anmeldeseite, nur Loopback), ob die Einrichtung fertig ist; einen verbrauchten Code zeigt es nicht mehr
- `packaging/installsh_test.go`: `TestInstallShUsedCode`, `curl` als Stub
- `docs/hilfe/{de,en}/gaeste.md`, `rollen.md`, `imkerei-helfer.md`: echte Knopfnamen und fehlende Schritte
- `module-catalog.tsx`, `admin-modules.tsx`, `locales/*.json`: installierte Module mit Namen statt Kennung
- `module-updates.tsx`: Link „So aktualisierst du VereinOS“ einmal unter der Liste
- `docs/installation.md`, `CHANGELOG.md`: verbrauchter Einmal-Code; Tests und Browserablauf `hinweise` angepasst

Prüfungen:
- `./scripts/check` auf a1e488336: grün
- `./scripts/browsercheck --core` auf a1e488336, nacheinander, nie parallel zu `check`:
  - Lauf 1 und 2: rot (Exit 2), je 391 bestanden, 1 gescheitert, 4 nicht gelaufen. Beide Male `person-aendern` (desktop-dunkel) mit HTTP 500, im Kern-Log „audit: append: disk I/O error (6410)“
  - Lauf 3: grün (Exit 0), 396 bestanden, 232/232 Abläufe
- `modules/`, `.claude/`, `sdk/`: nicht berührt

Review-Punkte:
- Code 1, UX 1 („Rechte bearbeiten“ gibt es nicht): behoben, „Funktion anpassen“ / „Adjust role“, auch in `rollen.md`
- Code 2, Security 1 (alter Einmal-Code): behoben, ohne Neustart und ohne Konfiguration. Test: verbrauchter Code im Journal (de, en, hinter nginx, ohne Domain), Einrichtung noch offen, keine Antwort
- Code 3 (doppelter Satz in `#verwaltung`): behoben
- Code 4 (Importliste): behoben
- UX 2, 3, 4 (Gruppe und Verbinden, Bereich aufklappen, Assistent bis Link erstellen): behoben
- UX 5, UI 1 (Kennung statt Name): behoben, nur bei gleichem Herausgeber
- UI 2 (Link mehrfach): behoben

Hinweise für Reviewer:
- `setup_done` nutzt `curl -k` mit `--connect-to` auf 127.0.0.1: Die Anfrage verlässt den Server nicht, das Ergebnis steuert nur die Anzeige. Fehlt `curl` oder kommt keine Antwort, steht der Code wie bisher da.
- Am echten `vos-core` (tls off, Domain als `public_url`) kam die Antwort `"setup_required":true`. Der Fall `false` und der Weg über https sind nur mit Stub geprüft.
- Zum Datenbankfehler (Paket 3): 6410 ist nach der Zählung von SQLite `SQLITE_IOERR_GETTEMPPATH`, also kein beschreibbarer Ordner für temporäre Dateien. Das passt zu `--read-only` ohne `/tmp` im Browsercheck. Hier nicht geändert.
- Bilder in `bilder/` stammen aus Lauf 3.
