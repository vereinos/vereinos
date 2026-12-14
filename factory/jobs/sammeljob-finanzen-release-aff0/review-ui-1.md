# UI-Review Runde 1

Geprüft: `git diff main...HEAD` (f670d10d). Oberflächenrelevant sind `web/finanzen/src/lib/share.ts` (Zeile "Anteil" in der Ampelkarte) und `modules/finanzen/internal/printout/overview.go` (Zelle "Anteil" im Druck). Vorhandener Browserbericht genutzt, kein neuer Lauf: `.cache/browsercheck/sammeljob-aff0-f670d10d/report.md` ist grün (Exit 0, 108/108 Abläufe, 360 px und Desktop, hell und dunkel). axe meldet dort 127 ungeprüfte Hinweise, keinen Fehler. Gesichtet wurden die Screenshots der Übersicht `mobile-hell` und `desktop-dunkel` (`01-ubersicht.png`). Der Fall mit negativer Grundlage wurde in den Screenshots nicht gesehen; er ist durch den neuen Test in `web/finanzen/src/overview.test.tsx` und laut Diff in `overview_test.go` abgedeckt (Tests hier nicht selbst ausgeführt).

- Material 3: keine neuen Klassen, Farben, Stile oder Komponenten. Die Zeile entfällt über die bestehende Bedingung `share !== null` (`web/finanzen/src/pages/overview.tsx`).
- Responsiv, Hell/Dunkel, Sprachen: eine Zeile weniger in der `<dl>`, kein neuer Text, kein neuer i18n-Schlüssel.
- Barrierefreiheit: Zustand (als Wort), Grundlage mit Vorzeichen, Grenze und Rechtsgrundlage bleiben sichtbar. Begriff und Wert der Zeile entfallen gemeinsam, es bleibt kein leeres Label. Im Druck bleibt nur die Zelle leer, die Spaltenstruktur bleibt erhalten.
- PWA: nicht berührt.

## Befunde
1. [niedrig] `docs/hilfe/de/finanzen-auswertung.md` – Die Hilfe nennt "den Anteil (abgerundet)", ohne zu sagen, dass er bei negativer Grundlage fehlt. Der Satz ist nicht falsch, und die Spec schließt Hilfeänderungen aus → bei der nächsten Überarbeitung der Hilfe ergänzen, jetzt keine Änderung nötig.

Urteil: OK
