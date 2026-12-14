# Code-Review Runde 2
Prüfungen: ./scripts/check – grün (Exit 0; app: 111 Testdateien, 2697 Tests grün, darunter `admin-modules-origin.test.tsx`)

Geprüft: `git diff 9f8f1bce..HEAD` (c4900a0b).

- `module-origin-filter.tsx`: Ein Klick auf das schon gewählte „Alle“ ruft `onSelect` nicht mehr auf. Die Änderung ist minimal und hat keinen Nebeneffekt auf die Herkunfts-Chips. Der neue Test prüft das Verhalten: Nach acme → Alle → Alle führt Zurück direkt zu `?tab=add&from=acme`, also gibt es keinen doppelten Eintrag in der Historie.
- `docs/module-anbieten.md`:
  - BuildKit 0.13 ist richtig: Mit v0.13 kam die Exporter-Option `rewrite-timestamp` hinzu, die der `buildx`-Befehl in Zeile 51 verwendet.
  - Der Link `supervisor-schnittstelle.md#herausgeber-im-browser-eintragen` funktioniert. Der Abschnitt „Abruf durch den Kern“ (Zeile 228) nennt tatsächlich 512 Zeichen und 30 s, der Verweis stimmt also. Die verbleibenden Stichpunkte (https, private Netze, 3 Weiterleitungen, Kennung, keine Cookies) passen dazu.
  - `../sdk/pflicht-endpunkte.md` existiert und beschreibt in `/vos/records` `purpose` und `retention`/`retention_days`. Die Aussage „Zweck und Löschfrist über `/vos/records`“ ist korrekt.
  - Die Clone-Adresse ist dieselbe wie in `README.md:24`.
  - Abschnitt zum Schlüssel: Verlust und Diebstahl sind schlüssig getrennt. Die Aussage „installiert wird nur mit Zustimmung im Verein“ passt zum Update-Ablauf.
- `docs/hilfe/de/module-anbieter.md`: Die unpersönliche Form passt zum „ihr/euer“ im übrigen Absatz.

## Befunde
1. [niedrig] docs/module-anbieten.md:13 – Für „nie in Logs“ und „pseudonymisieren vor KI“ verweist der Text nur allgemein auf `architektur.md`, nicht auf einen bestimmten Abschnitt. → Optional einen Anker ergänzen, falls es in `architektur.md` einen Abschnitt zu Datensparsamkeit gibt.

Urteil: OK
