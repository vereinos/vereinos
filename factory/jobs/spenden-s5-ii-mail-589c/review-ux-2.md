# UX-Review Runde 2

Geprüft: Commit 1fb69a09, Texte de (`settings.memberMail.*`, `mine.unavailable`), Hilfe `spenden-mail`, `switch.tsx`, Screenshot `einrichtung/desktop-dunkel/03-vereinsdaten-ausgefullt.png` (Schalter aus). Der Mobil-Screenshot zeigt nur den oberen Formularteil, den Schalter dort habe ich nicht gesichtet; Bauweise (Zeile min. 48 px, Spur 52x32) spricht für 360 px.

## Behobene Befunde aus Runde 1
- Mittel 1 (Mailversand muss eingerichtet sein): behoben. `requires` am Schalter, Abschnitt „Voraussetzung“ in der Hilfe, zwei Hilfe-Links sichtbar.
- Mittel 2 (kein Stand): behoben. Ehrlich gesagt, dass einzelne Mails nicht angezeigt werden; Zähler mit Erklärung von „übergeben“ und „entfallen“; „fehlgeschlagen“ verweist auf die Administration. Reicht für Vorstände.
- Mittel 3 (Zustimmung): behoben, eigener Abschnitt in der Hilfe, Text klar („ohne Schalter verschickt das Modul nichts“).
- Mittel 4 (/mine 503): behoben, ohne „Kern“, Wiederholen bleibt.
- Schalter-Befund: behoben. Er ist als Schalter erkennbar (Spur, Daumen), steht links vor dem Text, der Zustand ist nicht nur über Farbe erkennbar (Daumen wandert und wächst, Häkchen), Fokusring über Token, Zeile mindestens 48 px. Aus-Zustand im dunklen Screenshot kontrastreich genug. „Wirkt erst nach Speichern“ steht im Hinweis und in der Hilfe.
- Niedrig 5, 6, 7, 8: erledigt bzw. wie vereinbart (Rücksprung bekannt).

## Befunde
1. [niedrig] Hinweise am Schalter – Vier Absätze plus zwei Links wirken auf dem Handy lang; „Hilfe zur E-Mail“ und „Hilfe zum E-Mail-Versand“ klingen fast gleich → Links klarer benennen, z. B. „Hilfe zu dieser Einstellung“ und „E-Mail-Versand einrichten (Administration)“.
2. [niedrig] Zähler – Sie zählen alles seit Beginn; „fehlgeschlagen“ nennt keinen Handlungsweg außer „Administration“ (ausreichend). Ohne Zahl > 0 erscheint nichts, daher kein Leerzustand nötig → kein Handlungsbedarf, nur Hinweis.
3. [niedrig] `mine.unavailable` – „kann deine Angaben gerade nicht prüfen“ ist etwas technisch → „Deine Spenden lassen sich gerade nicht laden. Versuch es gleich noch einmal.“

Alle Texte laufen über i18n (de/en). Mittlere Befunde und Schalter-Befund sind behoben.

Urteil: OK
