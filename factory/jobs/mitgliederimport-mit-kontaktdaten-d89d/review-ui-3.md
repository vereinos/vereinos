# UI-Review Runde 3

Geprüft wurde nur das Geänderte (`git diff aa9ef8bea..HEAD -- web`).

## Befund aus Runde 2
1. Unterschiede doppelter Zeilen nicht mit den Auswahlknöpfen verknüpft: behoben. Liste und Absatz „same“ haben eine id, das `fieldset` verweist mit `aria-describedby` darauf (`questions-step.tsx`); ein Test in `admin-import.test.tsx` sichert die Verknüpfung für den Fall mit Liste. Mit einem Vorleseprogramm habe ich es nicht ausprobiert.

## Befunde
Keine.

## Ohne Befund
- Neue Zeilenliste zu nicht übernommenen Kontaktdaten: in Vorschau und Ergebnis gut lesbar, lange Namen brechen um (`wrap-anywhere`), Zeile ohne Namen und Hinweis bei gekürzter Liste sind bedacht (desktop/08, 09, 14; 360px/16, 23). Die Kürzung selbst zeigt keines der Bilder, sie ist nur durch den Test belegt.
- Fehlerabschnitt: erst „Zurück“, dann die Datei; Reihenfolge klar, „Zurück“ ist hervorgehoben (desktop/08).
- Ergebnisseite: Satz, Liste, „So ergänzt du sie“, Schritte und Knöpfe sauber gegliedert; bei 360 px keine abgeschnittenen Inhalte, Knöpfe groß genug.
- Nur Design-Tokens, keine festen Farbwerte, Inline-Styles oder externen Quellen im Diff. Neue Texte in de und en über i18n.
- Dunkles Thema: die angesehenen Bilder zeigen nur das helle; den Browsercheck habe ich nicht selbst ausgeführt.

Urteil: OK
