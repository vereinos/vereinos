# UX-Review Runde 1
## Befunde
1. [niedrig] `docs/hilfe/de/beitraege-einzug.md` (Einleitung und `#mandate`) – Der Satz „Ansehen darf, wer Beiträge ansehen darf; … Recht Lastschriften und Mandate bearbeiten“ steht zweimal fast gleich. → Im Abschnitt `#mandate` streichen. Gleiches in der englischen Seite prüfen.
2. [niedrig] `collection.tsx` / `collection.bookFrom` – Solange `/api/me` nicht geladen ist oder fehlschlägt, bleibt der Knopf gesperrt und die Zeile „Ab <Tag> möglich“ erscheint, obwohl der Tag evtl. schon da ist. → Bei fehlendem `me` nichts oder „Prüft den Tag …“ anzeigen.
3. [niedrig] `RejectDialog` – Ist man offline, ist „Zurückweisen“ ohne genannten Grund gesperrt. → Kurzen Hinweis „Du bist offline“ im Dialog ergänzen.
4. [niedrig] `collection.rejectText` / `bookText` – Die Fragesätze („… nicht ausgeführt? Dann entsteht …“) sind etwas sperrig und nutzen „Ausführungstag“/„Posten“. → Folgen als kurze Sätze oder Liste fassen, z. B. „Folgen: keine Zahlung. Die Posten sind wieder offen. Das lässt sich nicht rückgängig machen.“
5. [niedrig] `collection.rejectedHint` – Die Hinweise zu REJECTED und BOOKED stehen im Kopf-Abschnitt unter dem Prüfsummen-Text; für ältere Nutzer eher übersehbar. → Optional direkt unter den Zustand setzen.

Positiv: Pflicht-Häkchen mit Fokus, echte Checkbox mit Label, gesperrte Knöpfe nennen den Grund im Text (nicht nur `title`), Folgen stehen in beiden Dialogen, Knöpfe am Handy in voller Breite, Doppelklick-Schutz, eigener Text für `not_due` und `restore_unconfirmed`, `askSetup` nennt Rolle statt Person und verlinkt die Hilfe, alle Texte in de und en, Hilfe-Links gezielt je Dialog. Kein Assistent nötig (Spec); Zustände Restore-Sperre, fehlende Rechte und Fehler sind bedacht.

Urteil: OK
