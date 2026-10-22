# Konfiguration des Kerns

`vos-core` liest seine Einstellungen beim Start aus einer JSON-Datei und aus Umgebungsvariablen mit dem Präfix `VOS_`. Die Konfiguration wird vollständig geprüft, bevor der Server startet. Ist etwas ungültig, startet der Kern nicht – auch nicht teilweise – und nennt jeden Fehler mit Schlüssel, Wert und Quelle.

## Einstellungen

| Schlüssel (Datei) | Variable        | Standard            | Prüfung                                                        |
|-------------------|-----------------|---------------------|----------------------------------------------------------------|
| `addr`            | `VOS_ADDR`      | `127.0.0.1:8300`    | `host:port`, Port 1–65535; Host darf leer sein (`:8300` = alle Schnittstellen) |
| `data_dir`        | `VOS_DATA_DIR`  | `/var/lib/vereinos` | nicht leer (Existenz und Rechte werden hier nicht geprüft)     |
| `log_level`       | `VOS_LOG_LEVEL` | `info`              | `debug`, `info`, `warn` oder `error`                           |

Der Standard für `addr` lauscht nur lokal. Wer den Kern im Netz erreichbar machen will, muss das ausdrücklich einstellen.

## Konfigurationsdatei

- Pfad: `VOS_CONFIG`, sonst `/etc/vereinos/core.json`.
- Fehlt die Standarddatei, gelten Standardwerte und Umgebung (praktisch für die Entwicklung).
- Fehlt eine per `VOS_CONFIG` angegebene Datei, ist das ein Fehler.
- Die Datei enthält genau ein JSON-Objekt. Unbekannte Schlüssel, weitere Daten nach dem Objekt und Dateien über 1 MiB werden abgelehnt. Syntaxfehler nennen Zeile und Spalte.
- Auf Linux und macOS darf die Datei nicht für alle schreibbar sein (`chmod o-w`). Empfohlen: Besitzer `root`, Modus `0644`.
- Ein Schlüssel mit `null` gilt als nicht gesetzt.

Beispiel `/etc/vereinos/core.json`:

```json
{
  "addr": "127.0.0.1:8300",
  "data_dir": "/var/lib/vereinos",
  "log_level": "info"
}
```

## Vorrang

Standardwert < Datei < Umgebungsvariable. Eine gesetzte, aber leere Variable (`VOS_ADDR=`) gilt als nicht gesetzt.

Unbekannte `VOS_*`-Variablen (z. B. der Tippfehler `VOS_ADRR`) sind kein Fehler: Der Kern protokolliert beim Start eine Warnung mit ihren Namen (nie mit Werten). Das Präfix dürfen später auch andere Werkzeuge nutzen.

Beim Start protokolliert der Kern `addr`, `data_dir`, `log_level` und die genutzte Konfigurationsdatei (`none`, wenn keine gelesen wurde).

## Fehlermeldungen und Exit-Codes

Bei ungültiger Konfiguration erscheinen alle Fehler auf einmal auf stderr, je Fehler eine Zeile:

```
$ VOS_ADDR=8300 VOS_LOG_LEVEL=verbose vos-core
vos-core: invalid configuration:
  - addr: "8300" is not host:port (from VOS_ADDR)
  - log_level: "verbose" is not one of debug, info, warn, error (from VOS_LOG_LEVEL)
```

| Exit-Code | Bedeutung                                                    |
|-----------|--------------------------------------------------------------|
| 0         | regulär beendet (z. B. nach SIGTERM)                         |
| 1         | Laufzeitfehler, z. B. Adresse bereits belegt                 |
| 2         | ungültige Konfiguration, Server wurde nicht gestartet        |

Hinweis: `go run` meldet den Exit-Code des Programms als `exit status 2` und beendet sich selbst mit 1. Das gebaute Programm liefert 2.
