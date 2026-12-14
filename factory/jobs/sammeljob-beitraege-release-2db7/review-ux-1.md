# UX-Review Runde 1

Geprüft: Diff `web/beitraege` und `docs/hilfe`, `return-dialog.tsx`, Fotos `02-rucklastschrift-gebuhr-mit-mitgliederauswahl.png` (360 px, hell und dunkel).

In Ordnung:
- Wem die Gebühr belastet wird, ist klar: „Wer trägt die Gebühr?“ mit Namen und ohne Vorauswahl, bei einem Mitglied „Die Gebühr trägt {Name}.“. „Buchen“ bleibt ohne Wahl gesperrt, mit Begründung.
- Die Bedienblockade ist behoben: Die Auswahl kommt aus dem Posten, ein Ausfall von `/api/mandates` stört nicht mehr. Die Gebühr ist optional, mit leerem Feld lässt sich immer ohne sie buchen.
- Die Hilfe de und en sagt dasselbe, auch den Fall „zahlt heute nicht mehr über das Mandat“. Die vier entfallenen Texte sind in beiden Sprachen gelöscht.
- 360 px, hell und dunkel: Radioknöpfe groß genug, nichts abgeschnitten, was die Auswahl betrifft.

## Befunde
1. [niedrig] `web/beitraege/src/components/return-dialog.tsx`, `nameOfMember` – Solange `/api/members` lädt oder wenn der Abruf scheitert, stehen Pseudonyme statt Namen an den Radioknöpfen, ohne Hinweis und ohne „Noch einmal versuchen“; die nicht umkehrbare Buchung bleibt möglich. Der Rückfall stand so schon auf `main`, ist also nicht durch diesen Job entstanden und tritt nur im Fehlerfall auf. → Später: beim Laden „Wird geladen“, im Fehlerfall Hinweis mit Wiederholen, und Buchen mit Gebühr bei mehreren Mitgliedern erst mit Namen.
2. [niedrig] `return-dialog.tsx`, Reihenfolge der Auswahl – Sortiert nach Pseudonym, für Menschen also zufällig (Foto: „Mia Quitte“ vor „Ida Apfel“). Bei den wenigen Mitgliedern eines Postens verwirrt das kaum, und nichts ist vorausgewählt. → Später nach Namen sortieren (`localeCompare`, wie in `pages/charge-run.tsx`).
3. [niedrig] `return-dialog.tsx`, gelöschte Mitglieder – Die Auswahl kommt jetzt aus dem Posten und kann daher auch inzwischen gelöschte Mitglieder enthalten. Zwei davon hießen beide „gelöschtes Mitglied“, und der Satz „Die Gebühr trägt gelöschtes Mitglied.“ liest sich holprig. Seltener Randfall. → Später eigenen Satz bzw. unterscheidbare Beschriftung.
4. [niedrig] `return-dialog.tsx`, Posten ohne Mitglied – „Wähle, wer die Gebühr trägt.“ erschiene ohne Auswahl. Laut Build praktisch nicht erreichbar, und mit leerem Gebührenfeld geht das Buchen weiter, also keine Sackgasse. → Keine Änderung in diesem Job.

Urteil: OK
