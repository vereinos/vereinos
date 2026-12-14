# UI-Review Runde 1

## Befunde
Keine.

Begründung:
- Die neue Änderungstabelle (`ChangeTable` in `web/app/src/pages/admin-import.tsx`) übernimmt exakt das bestehende Muster der Fehlertabelle: gleiche `scrollClass`/`cellClass`-Konstanten, gleiche Token-Klassen (`bg-surface-container-low`, `text-on-surface-variant`, `border-outline-variant`, `text-title-small`/`text-body-medium`), kein eigenes Bauteil, keine festen Farbwerte oder Inline-Styles (geprüft per Diff-Grep, keine Treffer für `style=`, Hex-Farben, `rgb(`).
- Responsiv: Im Browsercheck-Bericht (`.cache/browsercheck/20261110T100416Z`, Exit 0, 44/44 grün) ist der neue Schritt „Vorschau mit Änderungen“ bei 360 px (mobile-hell/-dunkel) und Desktop enthalten; die Tabelle (4 schmale Spalten: Zeile, Feld, Bisher, Neu) passt bei 360 px ohne Umbruch der Seite, der Scroll-Container (`max-w-full overflow-x-auto`, `tabIndex={0}`, `role="region"`) sorgt bei breiterem Inhalt (z. B. lange Werte, andere Schriften) für horizontales Scrollen nur der Tabelle statt einer Seiten-Scrollrolle; Zellen mit Werten nutzen zusätzlich `wrap-anywhere`.
- Hell/Dunkel: beide Themen im Bericht grün, Screenshots (`05-vorschau-anderungen.png`, mobil hell/dunkel, Desktop hell) zeigen ausreichenden Kontrast über Tokens.
- Barrierefreiheit: Tabelle hat `aria-labelledby` auf die Überschrift, Scroll-Region ist per Tastatur fokussierbar (`tabIndex={0}`) mit sichtbarem Fokusring (`focus-visible:outline-*` in `scrollClass`); leere Werte werden nicht nur durch leere Zelle, sondern durch Text „(leer)“ dargestellt (keine Information nur über Leerraum/Farbe); neues Feld „ID“ in der Zuordnung hat `aria-describedby` auf den Hinweistext; Bestätigungsdialog zeigt die Zahlen zusätzlich als Text (`detail`-Absatz), nicht nur in der Liste davor.
- PWA: keine externen Schriften/CDNs im Diff, nur vorhandene i18n- und UI-Bausteine verwendet.
- Sprachen: Alle neuen Strings sind in `de.json` und `en.json` vorhanden; durch `wrap-anywhere` und den horizontal scrollbaren Container sind auch lange Übersetzungen oder andere Schriftsysteme in den Werten unkritisch für das Layout.

Urteil: OK
