# UI-Review Runde 2
Geprüft: Commit eb08ac37 (`files.ts`, `de.json`, `en.json`, Tests) und die Browserprüfungen `r2-run1..3` (je 40/40, Exit 0, 360 px/Desktop, hell/dunkel, axe und CSP ohne Fehler).

## Befunde
1. [niedrig] web/beitraege/src/locales/de.json (collection.downloaded) – Der Löschhinweis hängt als dritter Satz in derselben Statuszeile. Das ist ausreichend, weil die Meldung eine Statusregion ist und mit dem Text umbricht. Bei Finnisch gibt es keine Übersetzung in der Quelle (nur de und en), also kein Layoutrisiko in dieser Runde. → Kein Handlungsbedarf.
2. [niedrig] web/beitraege/src/lib/files.ts – Das blockierte Pop-up wirft jetzt `PopupBlockedError`, bevor der POST läuft. Die vorhandene Meldung („Pop-ups …“) bleibt erhalten und ist als Text sichtbar, nicht nur über Farbe. Der Test deckt Formular und Auskunft ab. → Kein Handlungsbedarf.
3. [niedrig] Der Hinweis von Runde 1 (Spalte „Unterschrift“ erst ab 1024 px) bleibt bewusst offen. Er ist eine Layoutfrage, kein Fehler. → Optional später.

Es gibt keine neuen festen Farben, Inline-Styles, externen Ressourcen oder neuen Komponenten. Die Änderungen sind Texte und Logik. `compareHash` ist jetzt in der Du-Form, passend zum übrigen Text.

Urteil: OK
