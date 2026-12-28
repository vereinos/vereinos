# Security-Review Runde 2

Geprüft: Commit a1e488336, dazu der Gesamtdiff `main...HEAD` auf Rechte, Daten und Abhängigkeiten.

- **Rechte:** keine Änderung.
- **Gespeicherte Daten:** keine Änderung.
- **Ausgehende Daten:** keine Änderung. Neu ist nur eine Anfrage von `install.sh` an den `vos-core` auf demselben Server (127.0.0.1).
- **Endpunkte:** keine neuen; genutzt wird der vorhandene öffentliche Status `/api/v1/auth/status`.
- **Abhängigkeiten:** keine neue Pflicht-Abhängigkeit. `install.sh` nutzt `curl` jetzt, wenn es da ist; ohne `curl` verhält es sich wie vorher. `Depends` des Pakets ist unverändert und nennt `curl` nicht. `get.sh` brauchte `curl` schon bisher und installiert es bei Bedarf.

## Befunde
Keine.

Befund 1 aus Runde 1 (verbrauchter Einmal-Code) ist behoben.

## Ohne Befund geprüft
- Ziel der Abfrage: `--connect-to "::127.0.0.1:<Port>"` gilt für jeden Host und Port, `--noproxy '*'` schaltet Proxys ab, `-q` die `.curlrc`; ohne `-L` folgt `curl` keiner Umleitung. Mit gesetztem `https_proxy` nachgestellt: Verbindung nur zu 127.0.0.1, keine Namensauflösung der Domain.
- `-k` beim https-Weg: vertretbar. Die Verbindung bleibt auf dem Server, die Anfrage enthält weder Code noch Cookie noch Token. Eine gefälschte Antwort könnte nur die Anzeige des Codes unterdrücken.
- https-Weg löst keine Zertifikatsbestellung aus: Der Kern bestellt nie während des TLS-Handshakes (`core/internal/certs/certs.go`).
- Eingaben: Adresse und Port kommen aus der Konfiguration, die root verwaltet, stehen in Anführungszeichen und können keine `curl`-Option werden. Die Antwort wird nur mit `grep` auf einen festen Text geprüft, nie ausgegeben oder ausgeführt.
- Zeitlimit 5 Sekunden, ein Versuch. Bei Fehler oder fehlender Antwort erscheint der Code wie bisher, nur im Terminal von root.
- Die Abfrage läuft nur, wenn VereinOS vorher installiert war, keine Konfiguration geändert wurde und ein Code im Journal steht. Sie setzt nichts und startet nichts neu (Test `TestInstallShUsedCode`).
- Statusantwort ohne Anmeldung: nur `setup_required`, `authenticated` und die öffentliche Adresse, keine Personendaten.
- Oberfläche: Modulname nur bei gleicher ID und gleichem Herausgeber; ein fremder Herausgeber bekommt den Namen nicht. Ausgabe durch React maskiert, keine neuen Aufrufe.
- Hilfe und `docs/installation.md`: Texte empfehlen keine weitergehenden Rechte; die Abfrage ist beschrieben.
- `modules/`, `.claude/`, `sdk/`, `.github/`, `core/internal/`, `packaging/build-deb`, `go.mod`/`go.sum`, `package.json` und Lockfile: im Gesamtdiff leer.
- Tests `TestInstallSh*` und `TestGetSh*` neu ausgeführt (ohne Cache): grün.

Nicht geprüft: der https-Weg an einem echten `vos-core` mit Zertifikat; er ist nur mit Stub getestet. Scheitert er dort, erscheint der verbrauchte Code wie vorher, ohne Sicherheitsfolge. `./scripts/check` und Browsercheck nicht selbst wiederholt.

Urteil: OK
