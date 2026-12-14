# UX-Review Runde 1

Geprüft: Diff `main...HEAD` (`web/finanzen/src/lib/share.ts`, `modules/finanzen/internal/printout/overview.go`, Tests, README, Verfahrensdoku), `LightCard` in `web/finanzen/src/pages/overview.tsx`, Druckvorlage, Hilfe `finanzen-auswertung` (de und en). Nicht im Browser nachgestellt.

Die Anzeige bleibt verständlich: Die Karte zeigt weiter Zustand als Wort, die benannte Grundlage mit negativem Betrag, Grenze und Rechtsgrundlage. Nur die Zeile "Anteil" entfällt, das ist besser als ein "-1 %". Im Druck bleibt die Zelle leer, wie bisher schon bei Ampeln ohne Anteil; Grundlage und Grenze stehen daneben. Kein neuer Text, keine CLI, kein Assistent und keine neuen Zustände oder Rechte betroffen.

## Befunde
1. [niedrig] `docs/hilfe/de/finanzen-auswertung.md` Zeile 23 und `docs/hilfe/en/finanzen-auswertung.md` Zeile 23 – "dazu die Grundlage, die Grenze, den Anteil (abgerundet)" nennt die Ausnahme nicht. Wer eine Karte mit negativer Grundlage ohne "Anteil" sieht, findet dort keine Erklärung. Der Satz führt zu keiner falschen Zahl oder Handlung (Ausnahmen gibt es auch bei "Grau" und "greift nicht") → bei nächster Gelegenheit ergänzen: "den Anteil (abgerundet; ist die Grundlage negativ, entfällt er)", en "the share (rounded down; left out if the basis is negative)". Kein Änderungswunsch für diesen Job.

Urteil: OK
