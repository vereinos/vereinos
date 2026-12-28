# UX-Review Runde 2

Geprüft: Commit a1e488336 gegen die fünf Befunde aus Runde 1.

## Stand der Befunde aus Runde 1
1. [hoch] behoben. `gaeste.md` und `rollen.md` nennen in de + en „Funktion anpassen“ / „Adjust role“, wie in der Oberfläche. In Hilfe und Sprachdateien steht der alte Name nicht mehr.
2. [niedrig] behoben. **Gruppe hinzufügen**, Gruppe, **Verbinden**, „gilt sofort“ und der Weg ohne passende Gruppe (**Verwaltung → Struktur → Gruppen**) stehen in de + en.
3. [niedrig] behoben. „Klappe … den Bereich **Verein (Kern)** auf“.
4. [niedrig] behoben. „Folge dem Assistenten bis **Link erstellen** und bestätige mit deinem Passkey.“
5. [niedrig] behoben. Unter „Hinzufügen“ steht bei installierten Modulen desselben Anbieters der Name („Imkerei 2027.4.0“, am Bild bei mobiler Breite geprüft).

## Befunde
Keine neuen.

## Horst-Probe
- Einem Imker Helfer erlauben: besteht jetzt. Jeder Knopf in der Anleitung heißt wie in der Oberfläche, auch bei der Vergabe über eine Gruppe, und es steht dabei, was er ohne passende Gruppe tut.
- Helfer einladen: besteht. Der Satz zum Assistenten und zum Passkey bereitet ihn auf die Schritte vor dem Link vor.
- „Braucht eine neuere Version“: besteht. Er liest „Imkerei“ statt „imkerei“, und im Reiter „Updates“ steht der Weg zum Update einmal unter der Liste.

## Sonst geprüft
- `install.sh` beim zweiten Lauf: Ist die Einrichtung fertig, zeigt das Skript den verbrauchten Einmal-Code nicht mehr, sondern „VereinOS … ist schon installiert“ mit dem nächsten Schritt. `installation.md` und CHANGELOG sagen das verständlich.
- Keine neuen Textschlüssel; geändert ist nur der Platzhalter in de + en.
- Grundlage: Diff, Sprachdateien, Quelltext und zwei Bilder aus dem letzten Browsercheck. Oberfläche und Installer habe ich nicht selbst gestartet, Tests nicht ausgeführt.

Urteil: OK
