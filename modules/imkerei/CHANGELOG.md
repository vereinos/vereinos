# Änderungsprotokoll Imkerei

Was sich am Modul für Vereine und Administration ändert, neueste Version oben. Nicht hinein gehören Änderungen nur an Tests. Gruppen: Neu, Geändert, Behoben, Sicherheit (nach [Keep a Changelog](https://keepachangelog.com/de/1.1.0/)). Änderungen am Kern stehen im [Änderungsprotokoll des Kerns](../../CHANGELOG.md).

## 2026.12.1

Erscheint mit dem Umsteige-Release des Kerns (Nummer beim Erscheinen) und braucht einen Kern, der Vertrag 2 kennt.

### Geändert

- Das Modul nennt den Offline-Betrieb jetzt selbst in seinem Manifest (`"contract": 2`, `"capabilities": ["offline"]`), statt auf der festen Namensliste des Kerns zu stehen. Wer es aus dem Katalog des Projekts hatte, behält den Offline-Betrieb ohne Rückfrage. Zurück auf VereinOS 2026.12.6 geht nur, wenn das Modul vorher in der Modulansicht auf 2026.12.0 zurückgesetzt wird; dabei gehen alle Einträge seit dem Update verloren (Notausgang, siehe [Installation](../../docs/installation.md), Abschnitt „Zurück auf 2026.12.6 nach dem Modul-Update“).

## 2026.12.0

Erscheint mit dem Kern 2026.12.6.

### Neu

- Das Manifest nennt Kachel-Server und Adresssuche von OpenStreetMap in `browser_origins`. Ab Kern 2026.12.6 erlaubt der Kern fremde Adressen nur noch daraus. **Nach dem Update von VereinOS bleiben Karte und Adresssuche deshalb leer, bis die Imkerei aktualisiert ist.** Dieses Update kommt nicht von selbst: Die Verwaltung stimmt unter Verwaltung → Module den Browser-Zielen zu.

### Geändert

- Das Manifest trägt `"contract": 1` (Modulvertrag 1).
- Die Oberfläche liegt in `modules/imkerei/web`, der Go-Code nutzt den Modulpfad `vereinos.org/vereinos` und das SDK als eigenes Go-Modul.
- Aktualisiert: Bau-Werkzeug vite 8.3.7.

### Behoben

- Die Formulare lösen keine Meldung der Content-Security-Policy mehr aus (zod ohne erzeugten Code).

### Sicherheit

- Aktualisiert: react-router 7.18.7 und zod 4.6.7.

## 2026.11.22

Erste veröffentlichte Version: im ersten Release von VereinOS (Kern 2026.12.5).
