# UI-Review Runde 2
Geprüft: Diff 67445a3e (web/), Screenshots .cache/browsercheck/20261127T103740Z (mobil/Desktop, hell/dunkel).

## Befunde
1. [erledigt] Befund 1/mittel (Fokus nach „Kasse schließen“) – Message nimmt den Fokus (tabIndex -1, nur bei focus && text), Link „Zum Kassenbuch“ im Meldungstext; im Kassenbuch bleibt der Fokus auf der Meldung, weil der Knopf entfällt; beim Abbrechen kehrt der Fokus auf den Knopf zurück. Passt.
2. [niedrig] web/finanzen/src/components/message.tsx – Fokussierte Meldung hat `outline-none`; Fokus ist nicht sichtbar. Für ein programmatisch fokussiertes, nicht tabbares Element vertretbar → optional kurzer Ring (focus-visible) oder so belassen.
3. [niedrig] web/finanzen/src/components/festkasse-dialog.tsx – „Weitere Angaben“ ist als details/summary mit Chevron (dreht bei offen), Mindesthöhe 48 px, sichtbarer Fokusring, Tokens; offen/zu erkennbar, Auswahl als Radio-Knöpfe, lange Namen brechen bei 360 px um. Die Zusammenfassung nennt den aktuellen Bereich, auch zugeklappt (gut). Leichte Doppelung: Legende „Bereich“ direkt unter der Zusammenfassung → kann bleiben.
4. [niedrig] Screenshot desktop-hell, Konten-Tabelle – Spalte „Rollen zuordnen“ wird rechts abgeschnitten (Tabelle breiter als der Inhalt). Nicht Teil dieser Änderung (Zeilenaktionen bestehen schon) → in den Backlog, kein Blocker.
5. [niedrig] close-box.tsx – Abschnittsüberschrift und Knopf heißen beide „Kasse schließen“; unkritisch, Abschnitt ist per aria-labelledby benannt.

## Geprüft ohne Befund
- Tokens: nur Klassen aus web/ui (text-title-medium, on-surface-variant, rounded-medium, outline-variant), keine festen Farben, keine Inline-Styles; Button-Komponente wiederverwendet.
- 360 px: Dialoge und Abschnitt brechen um, Knöpfe ≥ 48 px, keine horizontale Rolle; Desktop-Dialog/Abschnitt mit max-w-xl.
- Hell/Dunkel: Text und Knöpfe in beiden Themen gut lesbar (Screenshots), roter „Schließen“-Knopf mit hellem Text kontrastreich; Erfolg nicht nur über Farbe (Haken-Symbol und Text).
- Offline: Knopf disabled mit aria-describedby auf die Erklärung, die sichtbar steht. Ohne passende Zählung Satz plus Link statt toter Knopf. Hinweis bei nur einem Recht als normaler Text.
- Tastatur/Rollen: role=status polite, Dialoge mit Titel, Hilfelinks mit Label; keine externen Schriften/CDNs.
- Sprachen: Wrapping per min-w-0/flex-col; kein festes Breitenlayout, lange Texte (de/fi) und CJK brechen nicht aus.

Urteil: OK
