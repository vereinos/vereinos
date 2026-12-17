# Änderungsprotokoll

Was sich an Kern (`core/`, `web/`), Paket (`packaging/`) und SDK (`sdk/`) für Vereine, Administration und Modul-Anbieter ändert, neueste Version oben. Die Module haben je ein eigenes Protokoll in `modules/<id>/CHANGELOG.md`. Nicht hinein gehören Arbeit an Fabrik und Backlog und Änderungen nur an Tests. Gruppen: Neu, Geändert, Behoben, Sicherheit (nach [Keep a Changelog](https://keepachangelog.com/de/1.1.0/)). Sicherheitseinträge nennen keine Einzelheiten zur Ausnutzung.

## Unveröffentlicht (2026.12.6)

Einmalige Ausnahme vom Halbjahres-Zyklus: Umbau vor der Verbreitung ([Versionen](docs/versionen.md#wunschliste-und-zyklus)).

### Kern und Paket

#### Neu

- Modulvertrag mit Nummer: Ein Manifest kann `"contract": 1` tragen. Ein Modul, das einen neueren Vertrag braucht, fällt in Katalogen einzeln weg und erscheint als „Braucht eine neuere Version von VereinOS“, statt den ganzen Katalog ungültig zu machen.
- Katalogformat 2 für Anbieter: Unbekannte Felder werden übergangen, und ein Anbieter kann einen Ersatzschlüssel ankündigen. Signiert er später damit, übernimmt der Kern den neuen Schlüssel, schreibt das ins Prüfprotokoll und benachrichtigt die Modulverwaltung, auch wenn der Wechsel über die Kommandozeile kam.
- Manifest-Feld `browser_origins`: fremde Adressen, die die Oberfläche eines Moduls im Browser laden darf (etwa Kartenkacheln). Jede Änderung braucht beim Update eine Zustimmung.
- Der Installationsassistent nennt Netzzugang und Browser-Ziele eines Moduls vor der Zustimmung.
- Ersatzschlüssel für Releases: `allowed_signers` enthält einen zweiten, offline aufbewahrten Schlüssel ([Ersatzschlüssel](SECURITY.md#ersatzschlüssel)).
- Wiki mit kurzen Seiten für Vereinsleitungen (Quellen in `docs/wiki`).

#### Geändert

- Der Hinweis „Braucht Internet“ sagt jetzt, dass ein solches Modul auch das eigene Netz des Servers erreicht.
- Katalogformat 2 ist strenger: doppelte Feldnamen und Schreibvarianten bekannter Felder werden abgelehnt.
- Der Go-Modulpfad heißt `vereinos.org/vereinos`.
- Die Oberflächen der Module liegen in `modules/<id>/web`.
- Aktualisiert: Bau-Werkzeug vite 8.3.7.

#### Sicherheit

- Der Kern setzt auf jede Antwort eines Moduls eine Obergrenze der Content-Security-Policy. Ein Modul kann sie nur enger machen, seine Seiten senden keine Daten an andere Adressen als erlaubt.
- Service Worker sind nur noch für Beiträge, Finanzen, Imkerei und Spenden erlaubt; bei allen anderen Modulen meldet der Kern einen vorhandenen Worker ab. Zwischenantworten von Modulen (1xx) erreichen den Browser nicht mehr.
- Aktualisiert: react-router 7.18.7 in allen Oberflächen.

### SDK

#### Neu

- Das SDK ist ein eigenes Go-Modul `vereinos.org/vereinos/sdk` ohne Abhängigkeiten außer der Standardbibliothek. Module außerhalb des Repositorys beziehen es mit `go get vereinos.org/vereinos/sdk@main`; eigene Tags `sdk/v1.JJJJMM.N` folgen.
- Modul-Vorlage `templates/module`: kleinstes lauffähiges Modul mit Pflicht-Endpunkten und Konformitätstest, nur mit Standardbibliothek und SDK.

#### Geändert

- Das Manifest-Schema kennt `contract` und `browser_origins`.
- Die Kennungen (`$id`) der Schemas zeigen auf `https://vereinos.org/vereinos/sdk/`.

## 2026.12.5

Erste veröffentlichte Version.
