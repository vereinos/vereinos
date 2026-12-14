# UX-Review Runde 2
Geprüft: Commit ad9e3c12 (Locales de/en, ledger.tsx, reverse-dialog.tsx, draft-list), Build „Runde 2“, Hilfeanker.

## Befunde
1. [niedrig] Leerer Zustand – Text, Hilfelink „Wie wird die Kasse eingerichtet?“ und Anker `#kassenbuch` (existiert in docs/hilfe/de/finanzen.md) sind wie vorgeschlagen umgesetzt. Der Merkposten „folgt“ muss mit F2a-ii raus (Text, Hilfe, README); steht im Build. → Im Backlog bei F2a-ii eintragen.
2. [niedrig] Restore-Dialog – Der Satz „Die Werte sind der Vorschlag; ändere nur, was du auf Papier höher gefunden hast.“ ist in de/en da. Die Karten unter 840 px mit sichtbarem Feld-Label sind für das Handy eine Verbesserung. Kein Handlungsbedarf.
3. [niedrig] Storno – `reverse.dayLastOfYear` erscheint als Hinweis unter dem Datumsfeld, nur wenn das Jahr vorbei ist, mit Jahreszahl. de/en deckungsgleich. Erledigt.
4. [niedrig] `cash_negative` – Der Hinweis auf eine fehlende frühere Einnahme ist ergänzt, de/en deckungsgleich. Erledigt.
5. [niedrig] `restore.askClose` – „meist die Rolle „Kassenwart““ ergänzt, de/en. Erledigt.
6. [niedrig] „Fortsetzen“ bei Sperre zeigt per `aria-describedby` auf die Sperrnotiz (`lockId`). Erledigt.

## Gut gelöst
- Bei leerer Kasse gibt es keinen „Buchen“-Knopf, der in eine Sackgasse führt.
- Alle neuen Texte laufen über i18n, in de und en.

Urteil: OK
