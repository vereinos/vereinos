# Änderungsprotokoll Chat

Was sich am Modul für Vereine und Administration ändert, neueste Version oben. Nicht hinein gehören Änderungen nur an Tests. Gruppen: Neu, Geändert, Behoben, Sicherheit (nach [Keep a Changelog](https://keepachangelog.com/de/1.1.0/)). Änderungen am Kern stehen im [Änderungsprotokoll des Kerns](../../CHANGELOG.md).

## 2026.12.1

Erscheint mit dem Umsteige-Release des Kerns (Nummer beim Erscheinen).

### Geändert

- Für Vereine ändert sich nichts. Technisch: Das Modul nutzt den neuen Stand des SDK und liest bei Aufrufen des Kerns einen Inhalt nur noch, wenn das Aufruf-Token ihn schützt. Es bleibt bei Vertrag 1.

## 2026.12.0

Erscheint mit dem Kern 2026.12.6.

### Geändert

- Das Manifest trägt `"contract": 1` (Modulvertrag 1).
- Die Oberfläche liegt in `modules/chat/web`, der Go-Code nutzt den Modulpfad `vereinos.org/vereinos` und das SDK als eigenes Go-Modul.
- Aktualisiert: Bau-Werkzeug vite 8.3.7.

### Sicherheit

- Aktualisiert: react-router 7.18.7.

## 2026.11.11

Erste veröffentlichte Version: im ersten Release von VereinOS (Kern 2026.12.5).
