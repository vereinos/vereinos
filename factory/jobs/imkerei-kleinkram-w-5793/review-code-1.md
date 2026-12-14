# Code-Review Runde 1
Prüfungen: ./scripts/check – grün
## Befunde
1. [niedrig] web/imkerei/src/components/hive-moves.tsx:~80 – "Rückgängig" nutzt `aria-disabled` und zusätzlich `disabled` (offline); das ist gewollt und begründet, der Doppelklick-Schutz steckt aber nur im onClick. → Kein Handlungsbedarf, nur beachten, falls der Button später andere Varianten bekommt.
2. [niedrig] web/imkerei/src/pages/inspection-form.tsx (InspectionCreatePage) – Beim Neuladen der Seite öffnet sich der Aktionsdialog erneut (State bleibt wegen `from`); im Build dokumentiert. → Akzeptabel.
3. [niedrig] web/imkerei/src/components/hive-moves.tsx (`useMoveUndo.error`) – Der Fehler bleibt sichtbar, bis erneut geklickt wird; unkritisch, da der Eintrag bei Erfolg verschwindet. → Kein Handlungsbedarf.

Die Akzeptanzkriterien sind durch Änderungen und Tests abgedeckt (Hilfeseite und Hilfetest, Aktionsdialog, Kodierung der IDs, Kontrast-Test, Entfernen-Knopf, 409-Gründe, Rückgängig ohne Dialog, Karten und Tabelle, Umsetzen-Link mit canEdit-Prüfung, Version und Pins). `web/ui` ist unverändert, Go-Code nur im Test angepasst (Manifest-Version). Browsercheck-Läufe laut build.md grün; nicht erneut ausgeführt.

Urteil: OK
