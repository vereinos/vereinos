# UI-Review Runde 2

Geprüft: Commit `3c540e12` (`web/finanzen`) und Fotos `20261201T083804Z`: `08` und `10` (mobile-hell, mobile-dunkel, desktop-hell), `07` (mobile-hell).

## Befunde
1. [erledigt] Befund 1 aus Runde 1 (Hilfe-Symbol unter dem Chip): Das Symbol steht jetzt neben dem Chip, auch wenn dieser zwei oder drei Zeilen hat (`flex-nowrap`, Chip `min-w-0 shrink whitespace-normal`, Symbol `shrink-0`). Fotos `08` mobil hell/dunkel, `10` mobil hell/dunkel und desktop-hell zeigen es. Das Symbol steht senkrecht mittig zum Chip.
2. [erledigt] Befund 3 aus Runde 1 (Chip nicht im mobilen Foto 08): Foto `08` zeigt das Chip jetzt auf dem Handy, in Hell und Dunkel.
3. [niedrig] `10` mobil (Foto): Im Karten-in-Karte-Layout bricht der Chip in drei Zeilen um („nach dem / Prüfvermerk / eingetragen“). Das ist lesbar, nichts wird abgeschnitten, aber höher als nötig. → Optional kein Handlungsbedarf, nur falls die Karte dichter werden soll: weniger Innenabstand der inneren Karte.
4. [niedrig] `10` mobil: Die Zeile „Zuführung / berichtigt“ und der Chip stehen ohne Abstand untereinander, und das Datum „01.12.2026 ·“ folgt direkt unter dem Chip. Das wirkt etwas gedrängt, ist aber kein funktionaler Fehler.

## Einzelne Punkte
- **Symbol neben dem Chip:** ja, in allen gesehenen Fotos, auch beim zweizeiligen und beim dreizeiligen Chip.
- **Nichts abgeschnitten:** ja. Der Chip-Text bricht um, die Beträge rechts bleiben ganz.
- **360 px, kein Seitenrollen:** Kein Überlauf und keine Rollleiste in Foto `07`, `08`, `10`.
- **Touch-Ziel:** Das Hilfe-Symbol hat eine Umgebung von etwa 48 px (Kreis mit Abstand, `iconOnly` aus `HelpLink`); der Code ändert nur `shrink-0`, also wird es nicht gequetscht. Foto zeigt nur das Symbol selbst, das Maß ist am Bild nicht messbar.
- **Tokens:** Der Diff enthält keine festen Farben und keine Inline-Styles. Es werden nur Klassen verwendet (`text-label-medium`, `text-on-surface-variant`, `text-title-large`). Chip hell blau mit dunklem Text, dunkel blau mit hellem Text, in beiden Themen gut lesbar.
- **Neues Label „Stand 31.12.“ (Foto `07` mobil):** Es steht klein über dem großen Betrag, rechts ausgerichtet, gut lesbar und ohne Überlauf. Der Betrag bleibt `whitespace-nowrap`. Die Beschriftung ist jetzt sichtbar statt nur `sr-only`, das hilft.
- **Hilfe-Seite:** Die neue Seite `finanzen-ruecklagen-verlauf` ist nur ein Link, keine neue Oberfläche.

Keine Befunde „hoch“ oder „mittel“.

Urteil: OK
