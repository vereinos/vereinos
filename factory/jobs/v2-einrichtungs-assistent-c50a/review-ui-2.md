# UI-Review Runde 2
## Befunde
Geprüft: Commit 374ea945 (Knopftexte, `offered`-Text, Pflicht-`hint`).
- Neue Knopfnamen laufen über i18n (de + en). Die Knöpfe nutzen `wrapButtonClass` (`max-w-full`, `whitespace-normal`, zentriert, `py-2`). Der längste Text, „Einstellungen jetzt vornehmen“, bricht bei 360 px um und sprengt weder Breite noch Mindesthöhe. Finnisch und Griechisch sind nicht betroffen, weil nur de und en existieren und der Umbruch sie abdeckt.
- Zugängliche Namen der beiden Knöpfe sind jetzt verschieden („Einrichten“ für die Anmeldung, „Einstellungen vornehmen“ für den Assistenten). Beide haben `aria-describedby` mit dem Modulnamen. Das Icon hat `aria-hidden`.
- Der `offered`-Text ist ein normaler Absatz mit `text-body-large` und bricht um. Er enthält keine Information nur über Farbe. Es gibt keine festen Farben und keine Inline-Styles.
- `hint` ist Pflicht und wird immer in `text-body-medium text-on-surface-variant` gezeigt (M3-Token, Kontrast wie bei den übrigen Texten). Der Test auf Festfarben bleibt grün.
- Bei „Jetzt nicht“ (`dismissed`) zeigt der Knopf „Einstellungen vornehmen“ im Stil `outline`. Das ist konsistent.
1. [niedrig] web/app/src/components/module-dialogs.tsx:~605 – Der Text bei `unknown` verspricht „ein paar Sekunden“, der Link ist aber sofort aktiv. Das ist nur eine Texthinweis-Frage → keine Änderung nötig.
Urteil: OK
