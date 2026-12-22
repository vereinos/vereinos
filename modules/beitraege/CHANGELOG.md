# Änderungsprotokoll Beiträge

Was sich am Modul für Vereine und Administration ändert, neueste Version oben. Nicht hinein gehören Änderungen nur an Tests. Gruppen: Neu, Geändert, Behoben, Sicherheit (nach [Keep a Changelog](https://keepachangelog.com/de/1.1.0/)). Änderungen am Kern stehen im [Änderungsprotokoll des Kerns](../../CHANGELOG.md).

## 2026.12.1

Erscheint mit dem Umsteige-Release des Kerns (Nummer beim Erscheinen) und braucht einen Kern, der Vertrag 2 kennt.

### Geändert

- Das Modul nennt den Offline-Betrieb jetzt selbst in seinem Manifest (`"contract": 2`, `"capabilities": ["offline"]`), statt auf der festen Namensliste des Kerns zu stehen. Wer es aus dem Katalog des Projekts hatte, behält den Offline-Betrieb ohne Rückfrage. Zurück auf VereinOS 2026.12.6 geht nur, wenn das Modul vorher in der Modulansicht auf 2026.12.0 zurückgesetzt wird; dabei gehen alle Einträge seit dem Update verloren (Notausgang, siehe [Installation](../../docs/installation.md), Abschnitt „Zurück auf 2026.12.6 nach dem Modul-Update“).

## 2026.12.0

Erscheint mit dem Kern 2026.12.6.

### Geändert

- Das Manifest trägt `"contract": 1` (Modulvertrag 1).
- Die Oberfläche liegt in `modules/beitraege/web`, der Go-Code nutzt den Modulpfad `vereinos.org/vereinos` und das SDK als eigenes Go-Modul.
- Aktualisiert: Bau-Werkzeug vite 8.3.7.

### Sicherheit

- Aktualisiert: react-router 7.18.7.

## 2026.11.25

Erste veröffentlichte Version: im ersten Release von VereinOS (Kern 2026.12.5).
