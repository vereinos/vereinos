# UI-Review Runde 1
## Befunde
1. [niedrig] web/spenden/src/components/proof-list.tsx:54 – Die Nachweisliste ist auf 360 px immer eine Tabelle in `overflow-x-auto`. Sie rollt dort innerhalb ihres Containers, nicht auf Seitenebene. Die Nummernliste nutzt dagegen mit `useWide()` Karten. → Bei Gelegenheit auch hier Karten unter der Breitengrenze nehmen. Das blockiert nicht.
2. [niedrig] web/spenden/src/pages/numbers.tsx:78 – `max-w-48` für das Jahresfeld ist ein fester Wert und kein Token. Er ist unkritisch (Breite, keine Farbe). → Nur beobachten.
3. [niedrig] Druckansicht – Die Druckausgabe (Nummernliste, Blöcke zu 50, Nachweis, Zweitschrift) kommt als serverseitig erzeugtes HTML im eigenen Fenster über `openPrintout`. Die Oberfläche hat keine eigenen `print:`-Regeln, die waren auch nicht nötig. Ein gesperrtes Pop-up hat einen eigenen Hinweis (`PrintError`). Der E2E-Test prüft den Inhalt beider Drucke. Kein Mangel.

## Geprüft, ohne Befund
- Material 3: In `run.tsx`, `numbers.tsx`, `proof-dialog.tsx` und `proof-list.tsx` gibt es keine Inline-Styles und keine festen Farben. Es werden nur Tokens (`text-error`, `bg-surface-container-low`, `border-outline-variant`, `rounded-medium`, `text-title-medium`) und die UI-Komponenten verwendet (Button, Alert, Badge, Field, Select, PageHeader).
- Responsiv: Die Nummernliste wechselt per `useWide()` zwischen Tabelle und Karten. Checkboxen liegen in Zeilen mit `min-h-12`, Links in `proof-list` haben `min-h-12`. browsercheck spenden 28/28 (Ablauf `jahreslauf`, mobile und Desktop) und beitraege 40/40 sind laut Bericht in `.cache/browsercheck/` grün (Exit 0, inklusive Overflow-, Target-Größen- und axe-Prüfung).
- Hell/Dunkel: In beiden Themen grün, axe fand keine Kontrastverstöße. Lückenhinweise nutzen zusätzlich zur Farbe `text-error` einen Text („ungeklärt“ bzw. erklärt), also nicht nur Farbe.
- Barrierefreiheit: Abschnitte haben `aria-labelledby`. Das Aufklappformular hat `aria-expanded` und `aria-controls`. Pflichtfelder haben `aria-invalid` und `aria-describedby`. Der Lauffortschritt steht in `role="status" aria-live="polite"`. Die kaputte Kette ist `role="alert"`. Icons sind `aria-hidden`. Der Fokus geht auf die Schritt-Überschrift. Der Zweitschrift-Knopf trägt ein `aria-label` mit Datum und Name.
- PWA/offline: Aktionen sind bei `!online` deaktiviert. Es gibt keine externen Schriften oder CDNs. Die Lauf-Vorschau mit Namen bleibt nur im Seitenzustand, nicht im Cache.
- Sprachen: Alle Texte laufen über i18n (de/en). Zahlen und Nummern haben `whitespace-nowrap tabular-nums`, Fließtexte brechen um (`flex-wrap`). Logische Eigenschaften (`text-start/end`, `ms-8`) sind gesetzt.

Urteil: OK
