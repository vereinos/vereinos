# UI-Review Runde 2
Geprüft: Diff be1052ec und c0c2deab (`web/finanzen`), Code von `confirm-dialog.tsx`. Fotos unter `.cache/browsercheck/20261201T155421Z/screenshots/finanzen/` (alle 360 px):
- neu, hell: `eingangskorb-verknuepfen/mobile-hell/verknupfen/01-…` und `02-…` (Bestätigung vor der ersten Verknüpfung, 01 oben, 02 nach unten gescrollt); `…/gefuhrtes-storno/06-…` und `07-…`
- neu, dunkel: `mobile-dunkel/verknupfen/01-…` und `02-…`; `mobile-dunkel/gefuhrtes-storno/06-…`
- bestehende Dialoge: `eingangskorb/mobile-hell/eingangskorb/23-buchen-mogliche-doppelbuchung`, `24-ignorieren-ohne-vorauswahl`, `08-ruckfrage-stichtag-spater-mit-zahlen`; Vorjahr `vorjahr/screenshots/finanzen-vorjahr/freigaben/mobile-hell/kontodialoge-mit-vier-augen/02-kassenart-beantragen-knopfe`

## Befunde
1. [niedrig] confirm-dialog.tsx:87 – Der Verlauf ist ein `before:`-Element mit `from-surface-container-high` und `to-transparent` (nur Tokens, kein fester Wert), also in Hell und Dunkel automatisch passend. Belege: verknupfen/01 hell und dunkel – die Zeile „Text“ der Buchungskarte blendet zu den Knöpfen hin aus, das zeigt „hier geht es weiter“. In 02 (ganz unten) liegt die Karte voll sichtbar, Knöpfe frei, nichts verdeckt. Beobachtung, kein Mangel: Der Verlauf steht immer im Markup; er hat nur Wirkung, wo Inhalt unter die Knopfzeile reicht. Folge `transparent` bei Dunkel: Verlauf zieht leicht ins Graue (to-transparent statt to-surface-container-high/0), im Foto nicht störend.
2. [niedrig] Dialoge ohne Scrollen (23, 24, 08, Vorjahr 02) sehen aus wie vorher: Abstand Inhalt zu Knopfzeile unverändert (`-bottom-6 -mb-6 pb-6` hebt sich auf), kein sichtbarer Verlauf, kein Versatz. Knöpfe weiter ca. 96 px hoch im 2x-Foto, also ≥ 48 px; „Abbrechen“ und Primärknopf umbrechen wie zuvor (23, 08: Hilfesymbol links, Abbrechen rechts, Primärknopf in zweiter Zeile). Bei 24 ist „Ignorieren“ bis zur Wahl blass (disabled), wie bisher. Hinweis: Die Knopfzeile hat jetzt `bg-surface-container-high` – gleiche Fläche wie der Dialog, kein Farbsprung.
3. [niedrig] Schritt-Chip: „Schritt 2 [offen]“ (gefuhrtes-storno/06 hell und dunkel) liest sich klar, Chip hat Text, kein Farbhinweis allein; Kontrast Text auf `surface-container-highest` in Hell und Dunkel gut lesbar.
4. [niedrig] Kartenknopf „Mit Beleg K1-2026-0014 verknüpfen“ bricht bei 360 px in zwei Zeilen um (06/07, hell und dunkel), bleibt in der Karte, keine horizontale Rolle; Höhe wächst mit, Ziel > 48 px. Zweizeiliger Pillenknopf wirkt etwas gedrungen, aber lesbar.
5. [niedrig] Erklärtext in Schritt 2 („Das Storno im Kassenbuch (Beleg K1-2026-0014) hebt die erste Buchung auf …“): bricht in „K1-/2026-0014“ am Bindestrich um (06). Nur Schönheit; optional `text-wrap: pretty` oder geschütztes Trennzeichen (U+2011) für Belegnummern.

## Belege zu den Prüfpunkten
- Tokens: Verlauf, Knopfzeile und Chip nur über Token-Klassen (`bg-surface-container-high`, `from-surface-container-high`, `bg-surface-container-highest`); keine Inline-Styles, keine festen Farben.
- Responsiv: 360 px ohne seitliche Rolle in allen genannten Fotos; Knöpfe ≥ 48 px.
- Hell/Dunkel: beide Themen geprüft (Dialoge verknupfen/01 und 02, Storno 06), Primärknopf mit Kontrast, Links grün bzw. hellgrün lesbar.
- Barrierefreiheit: Verlauf `pointer-events-none`, rein dekorativ, kein Einfluss auf Fokus; `autoFocus` auf „Abbrechen“ unverändert; bei sticky-Knopfzeile bleibt der fokussierte Knopf sichtbar. Zustand als Text im Chip (nicht nur Farbe).
- PWA: keine externen Schriften oder CDNs im Diff; Knöpfe bleiben `!online` deaktiviert.
- Sprachen: Umbrüche (`flex-wrap`, `break-words`) halten; längere Übersetzungen (Finnisch) scrollen jetzt mit sichtbarem Verlauf und festen Knöpfen – das behebt Befund 1 aus Runde 1.

Urteil: OK
