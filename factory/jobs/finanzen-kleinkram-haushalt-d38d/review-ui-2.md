# UI-Review Runde 2
Geprüft: Diff `2ac72aff..abc00734` (web/), build.md „Runde 2“, Fotos `06-…-bei-90.png` hell und dunkel.

## Befunde
1. [niedrig] web/finanzen/src/pages/budget.tsx:~832 – Zwischen 840 und 1279 px stehen „Ändern“ und „Entfernen“ untereinander (Zeile ca. 120 px hoch, Knöpfe verschieden breit). Das ist vertretbar: Bedienelemente bleiben ≥ 48 px, nichts läuft über, die Kategorie bekommt Platz. → Nichts zu tun; optional beide Knöpfe gleich breit.
2. [niedrig] web/e2e/flows/finanzen-vorjahr/haushalt.spec.ts:~224 – Der Test misst nur bei 900 px (Kategoriezelle ≥ 300 px). Bei 840 px bleiben rechnerisch rund 290 px Zellbreite (Inhalt ca. 728 px minus 112 + 160 + 160 px). → Grenze ist knapp, aber ausreichend, weil lange Namen umbrechen und „deaktiviert“ inline mitläuft. Optional zweite Messung bei 840 px mit niedrigerer Schwelle (z. B. ≥ 260 px).

## Bewertung
- Foto hell und dunkel bei 900 px: Der lange Name steht in zwei Zeilen, „deaktiviert“ als Kennzeichen mit Text (nicht nur Farbe) direkt dahinter, kein Element ragt aus seiner Zelle, kein seitliches Scrollen. Kontraste in beiden Themen unauffällig, Tokens statt fester Farben. Die Kopfleiste mitten im Bild ist ein Artefakt der Ganzseitenaufnahme.
- Ab 1280 px (`xl`) unverändert, `print:`-Klassen unverändert.
- Der erste Runde-1-Befund (mittel) ist behoben.
- Grenze 840 px: Spalten 112 + 160 + 160 px lassen der Kategorie auf dem engsten Desktop rund 290 px; das genügt für zweizeilige Namen. Darunter greift die Kartenansicht.

Urteil: OK
