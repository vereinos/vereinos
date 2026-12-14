# UX-Review Runde 2

Geprüft: `attachments-panel.tsx`, Locales de (Block `attachments`), Schlüssel in en vorhanden, Build-Bericht Runde 2.

## Befunde
Behoben aus Runde 1:
1. [hoch, behoben] Schutztext: Alltagssprache mit Grund (Gesetz) und Frist aus `RECORD_HOLD_YEARS`; Schloss mit sichtbarer Beschriftung und Tooltip; `error.protected` gleich formuliert. Dass der Beleg „nicht von selbst verschwindet“, ist als Begründung nachvollziehbar.
2. [mittel, behoben] Hinweis vor dem Hochladen am Arzneimittel (`medicineHint`) und Rückfrage „Beleg … anhängen?“ mit „Anhängen“/„Abbrechen“.
3. [mittel, behoben] Große Fotos werden verkleinert, Status „Foto wird vorbereitet …“; scheitert es, steht ein Tipp (niedrigere Auflösung, PDF verkleinern) da.
4. [mittel, behoben] `storage` („die Person, die VereinOS betreut“) und `quota` (andere Buchungen, geschützte nicht löschbar).
5. [behoben] Anzahl „Belege (n)“, dezenter ohne Belege.
6. [behoben] Live-Region für „vorbereitet“ und „Beleg angehängt.“, Knöpfe während der Vorbereitung gesperrt.
7. [behoben] Löschknopf mit Text „Löschen“, Dialogtext „Der Beleg wird endgültig gelöscht.“
8. [behoben] 403 blendet das Panel aus.

Neu:
9. [niedrig] `attachments.protectedText` – „gehören zum Bestandsbuch“ bleibt ein Fachwort, ist aber nur noch Nebensatz und im Tierarzneimittel-Umfeld geläufig → optional „zum Arzneimittel-Nachweis“ o. Ä.
10. [niedrig] Charge (`lot-detail.tsx`) – Belege dort ohne Anzahl (laut Build bewusst) → bei Gelegenheit nachziehen.

Urteil: OK
