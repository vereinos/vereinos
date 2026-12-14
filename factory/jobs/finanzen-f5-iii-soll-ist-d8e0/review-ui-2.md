# UI-Review Runde 2
Geprüft im Worktree `/home/[geschwärzt]/vereinos/.worktrees/finanzen-f5-iii-soll-ist-d8e0`, Commit 0badcd66. Befehle: `git diff 32fcca59..HEAD -- web/`, Ansicht der Bildschirmfotos aus `.cache/browsercheck/20261129T100125Z` (Worktree; Bericht 76/76 grün, kein eigener Browsercheck-Lauf).

Angesehene Fotos (alle mobil, 360 px):
- finanzen/haushalt/mobile-hell/haushaltsplan/07-ubersicht-soll-und-ist.png
- finanzen/haushalt/mobile-dunkel/haushaltsplan/06-ubersicht-soll-und-ist.png
- finanzen/uebersicht/mobile-hell und mobile-dunkel: 01-ubersicht.png, 02-ubersicht-kategorien-aufgeklappt.png

## Befunde
1. [niedrig] web/finanzen/src/pages/overview.tsx (NotPlanned) – Im Foto steht vor dem Komma in „0,00 € , nicht geplant“ noch ein sichtbarer Abstand. Im DOM ist es korrekt (Komma direkt hinter dem nowrap-Span, Test prüft das). Der Abstand kommt von der Zeichenbreite des €-Zeichens mit `tabular-nums` (auch rechts bei „10,50 €“ ist Rand nach dem €). → Optional: `tabular-nums` am Betrag im NotPlanned-Span abschalten (`normal-nums`). Kein Blocker.
2. [niedrig] Karte „kein Haushaltsplan“ (data-budget-none): Auf keinem angesehenen Foto sichtbar (01 endet oberhalb, 02 zeigt Bereiche, die Fotos „Soll und Ist“ gehören zu Jahren mit Plan). Nur am Code geprüft: Tokens `bg-surface-container`, `border-outline-variant`, `rounded-medium`, `p-4` – keine festen Farben; Outline-Button `self-start`, Hilfelink als vorhandene `HelpLink`-Komponente. Zielgröße (≥ 48 px) und Kontrast der Karte sind damit nicht am Foto belegt, folgen aber den bereits geprüften Button- und HelpLink-Mustern. → Beim nächsten Browsercheck einen Schritt mit Foto „Übersicht ohne Plan“ (mobil, hell/dunkel) ergänzen.

Behoben und bestätigt:
- Abweichungstexte („mehr eingenommen als geplant“, „weniger ausgegeben als geplant“, „Überschuss niedriger als geplant“): bei 360 px hell und dunkel sauber umbrochen; Betrag samt € bleibt zusammen (nowrap-Span), Wort bricht dahinter um, rechtsbündig, kein Überlauf. Test mit −1.234.567,89 € und langem Kategorienamen vorhanden (`break-words`, `min-w-0`).
- `aria-labelledby` der `dl` zeigt auf die Richtungsüberschrift (Einnahmen/Ausgaben/Überschuss) mit `useId`; Test prüft die Zuordnung. Richtung steht zusätzlich im Wort, nicht nur in Farbe.
- Keine Farbwertung (Test: keine text-error/warning-Klassen). Keine neuen Inline-Styles, Texte über i18n (de und en vollständig, Test auf Unterschied).

Urteil: OK
