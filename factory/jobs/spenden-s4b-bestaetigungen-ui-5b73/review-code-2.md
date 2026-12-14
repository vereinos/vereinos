# Code-Review Runde 2
Prüfungen: ./scripts/check – grün (eigener Lauf, "all checks passed", Web-Tests ohne Skips)

## Abgleich Nacharbeit 87b4e3e0
- code-1 Nr. 1 (Restore ohne `today`): behoben. `today` kommt jetzt aus `useMe()` im Banner und wird dem Dialog als Pflicht-Prop übergeben. Knopf und Dialog erscheinen erst, wenn `today` bekannt ist, die Jahresliste kann also nicht leer sein. Der Hook steht vor dem frühen `return`, die Hook-Reihenfolge bleibt stabil.
- ux-1 Nr. 1-4, 6, 7: Texte in `de.json`/`en.json` und in den Hilfeseiten geändert. In `hint.address_ignored`, `lock.*`, `restore.*` steht kein "Kern" und kein `core.key` mehr. `issue.liabilityPlain` steht vor dem Pflicht-Häkchen. Der R14-Wortlaut des Häkchens ist unverändert, der Test prüft die Reihenfolge und den Wortlaut weiter.
- ux-1 Nr. 5: "Anschrift ändern" führt aus Vorschau und Ausstellen zurück ins Formular. Ein Test deckt ab, dass die Eingabe erhalten bleibt und der Ablauf danach weiterläuft. Der Hinweis zum Verwerfen beim Abbrechen steht im Formular.
- ui-1 Nr. 1: `printLabel`/`revokeLabel` beginnen mit dem sichtbaren Wort (WCAG 2.5.3). Die Tests in `receipts.test.tsx` und `rights.test.tsx` sind angepasst.
- README-Textabgleich: Geändert wurden nur die Tabellenzeilen `exemption_incomplete` und `address_ignored` (de und en) sowie die Beschreibung des R14-Satzes. `i18n.test.tsx` vergleicht die Tabellen wörtlich mit den Locale-Dateien und ist grün. Die Codes `key_*` und `backup_unconfirmed` stehen in README und `error.code.*` weiterhin gleich ("Kern-Backup", `core.key`), das ist konsistent. Der Test "texts of the README for the data key" bleibt unverändert grün.
- Hilfe: beide Seiten haben 32 Zeilen (Grenze 60). Der Begriff "Zuwendungsbestätigung (kurz Bestätigung)" ist eingeführt.
- Regression: Keine. Die Änderungen an der Logik sind klein (Prop, Bedingung, ein Zurück-Knopf mit `setStep('address')`).

## Befunde
1. [niedrig] web/spenden/src/locales/de.json:83,84,103,263-267 – In `error.code.*` (Z. 442-458, durch den README-Test fixiert), in `banner.key.*` (Z. 83/84), `setupText` (Z. 103) und der Einrichtungs-Karte "Kern-Backup" (Z. 263-267) stehen weiter "Kern", "Kern-Backup" und `core.key`. Das ist laut Build bewusst (README ist die Quelle) und die Hilfe erklärt `core.key`. Bei Gelegenheit in der README und in der Oberfläche gemeinsam entschärfen, zum Beispiel in S4b-ii.
2. [niedrig] web/spenden/src/components/issue-dialog.tsx:~329 – Der Knopf "Anschrift ändern" erscheint nur, wenn `recipient` gesetzt ist. Für Spender mit bekannter Anschrift gibt es ihn bewusst nicht. Passt zur Spec, kein Handlungsbedarf.

Keine Befunde mit Schwere hoch oder mittel.

Urteil: OK
