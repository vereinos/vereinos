# Änderungsprotokoll Beiträge

Was sich am Modul für Vereine und Administration ändert, neueste Version oben. Nicht hinein gehören Änderungen nur an Tests. Gruppen: Neu, Geändert, Behoben, Sicherheit (nach [Keep a Changelog](https://keepachangelog.com/de/1.1.0/)). Änderungen am Kern stehen im [Änderungsprotokoll des Kerns](../../CHANGELOG.md).

## Unveröffentlicht (2026.12.6)

Erscheint mit dem Kern 2026.12.6. Das Manifest nennt zurzeit die Version 2026.12.0, weil sich die Bau-Eingaben geändert haben; sie kann bis zum Release noch steigen.

### Geändert

- Das Manifest trägt `"contract": 1` (Modulvertrag 1).
- Die Oberfläche liegt in `modules/beitraege/web`, der Go-Code nutzt den Modulpfad `vereinos.org/vereinos` und das SDK als eigenes Go-Modul.
- Aktualisiert: Bau-Werkzeug vite 8.3.7.

### Sicherheit

- Aktualisiert: react-router 7.18.7.

## 2026.11.25

Erste veröffentlichte Version: im ersten Release von VereinOS (Kern 2026.12.5).
