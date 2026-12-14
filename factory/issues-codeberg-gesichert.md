# Offene Wünsche aus dem früheren Codeberg-Tracker

Gesichert am 2026-12-14 vor dem Wegfall des Codeberg-Repos. Sie gehören bei Bedarf als Issues auf GitHub angelegt.

## Kalender: eigene Termine und Monatsansicht (früher Codeberg #51)

Der Kalender zeigt nur Termine, die Module melden, und nur als Wochenliste. Gewünscht: Termine anlegen, bearbeiten, löschen (für Person, Rolle, später Gruppe) und eine klassische Monatsansicht. Vorschlag: Modul „Termine“ im Katalog plus Monats-/Wochenraster im Kern.

Gefunden beim VM-Test am 2026-11-16 (Release 2026.11.0, lokale Debian-13-VM).

## Systemlandschaft Test/Produktion mit Transportaufträgen (SAP-Muster) (früher Codeberg #52)

Entscheidung Maintainer 2026-11-16: Änderungen, Anpassungen und Module laufen immer über ein Testsystem: Erstellen, Testen, protokollierte Freigabe, Transport in die Produktion.

Vorschlag (Konzept folgt):
1. `install.sh` richtet Produktion und Test ein (zweite getrennte Instanz unter `test.<domain>`, wahlweise eigener Server); ohne Test nur nach ausdrücklicher Entscheidung.
2. Gekoppelte Produktion ist gegen direkte Änderungen gesperrt (Module, Rollen, Einstellungen); Notfall-Änderung nur admin, mit Grund, befristet, protokolliert, muss zurück in den Test.
3. Transportaufträge statt Datei-Upload (fällt damit auch die 1-MiB-Grenze): Kopplung über Schlüssel, Produktion holt freigegebene Aufträge, Vier-Augen optional, automatisches Backup und Rückweg.
4. Rückweg Produktion → Test: Systemkopie der Konfiguration (Knopf/monatlich) und Abgleich nach jedem Transport; echte Mitgliedsdaten nicht standardmäßig (Testdaten/Pseudonyme).
5. Umschalter Produktion | Test in der oberen Leiste, Testsystem dauerhaft markiert; Anmeldung am Test über die Produktion (OIDC).

Gefunden beim VM-Test am 2026-11-16 (Release 2026.11.0, lokale Debian-13-VM).
