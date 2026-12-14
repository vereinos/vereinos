# Code-Review Runde 1
Prüfungen: ./scripts/check – grün

## Befunde

1. [niedrig] `modules/imkerei/internal/store/feeding.go:428-471` – `resolveFeeding` setzt `a.Feeding = &f` schon vor dem Auflösen und schreibt am Ende `f = DeriveFeeding(f)` statt `*a.Feeding = DeriveFeeding(f)` bzw. `return` von `f`. Das ist korrekt (Zuweisung an die bestehende Variable `f` ändert über den Zeiger `a.Feeding` denselben Speicher), aber auf den ersten Blick täuschend – ein Leser erwartet, dass `f = ...` ohne erneutes `a.Feeding = &f` wirkungslos bliebe. Ein kurzer Kommentar an der Zeile oder `*a.Feeding = DeriveFeeding(f)` statt der Doppel-Indirektion würde das robuster gegen künftige Refactorings machen (z. B. falls jemand `f` vor dem `return` noch mal neu deklariert). Kein Funktionsfehler, nur Lesbarkeit/Stabilität bei künftigen Änderungen.
2. [niedrig] `modules/imkerei/README.md` – „Stand: Etappe 1c-ii-e“ nach „Stand: Etappe 1d-i“ wirkt zunächst wie ein Rückschritt in der Reihenfolge; der Text erklärt das zwar explizit („1c-ii-e … dieser Stand, nach 1d-i umgesetzt“), aber der Abschnitt „Etappen“ nennt am Ende weiterhin 1d-ii als nächsten Schritt, was beim schnellen Lesen verwirren kann. Keine Änderung nötig, nur als Hinweis für den nächsten Job.

## Geprüfte Punkte (ohne Befund)

- `resolveFeeding` läuft innerhalb der Transaktion (`CreateAction`, `UpdateAction`, `insertInspectionActions` übergeben `tx`); UUID-Treffer sucht auch archivierte Sorten der Halterin, Label-Treffer nur nicht archivierte, eingebaute IDs gehen vor. Reihenfolge der Fälle entspricht der Spec.
- Kopie und Client-Vorrang: `applyFeedType` überschreibt `FeedTypeID`/`FeedType` immer mit der Sorte, übernimmt `Density`/`SugarContent` nur wenn der Client sie nicht selbst gesendet hat; `DeriveFeeding` danach korrekt angewandt. Tests (`TestFeedingCopy`, `TestFeedingCustom`) decken Rechnen (2600/1820), Label-Suche mit Trim/Case, Archiv-nur-per-ID, Client-Dichte-Vorrang und feste Sorte ohne `amountG` ab.
- `sameFeeding`: rein (kein DB-Zugriff), vergleicht bei gleicher UUID ohne Kopien/abgeleitete Werte, außer der Client sendet `density`/`sugarContent` selbst; bei eingebauten Sorten zählt der Freitext weiter. `TestSameFeeding` und `TestFeedingPatchSameList` (inkl. PATCH nach Sortenänderung und mit client-seitiger Dichte) decken das ab; AC 7 ist durch `TestFeedingPatchSameList` konkret geprüft (ID und Verfasser bleiben stehen).
- Migration `0009_feed_types.sql`: `STRICT`-Tabelle mit den geforderten CHECKs, kein FK auf `feeding_actions.feed_type_id` (bewusst, da eingebaute IDs). `TestMigration0009` baut eine vollständige 1d-i-Datenbank (22 Tabellen) auf, prüft `user_version` 9, dass alle Zeilen unverändert bleiben, und dass eine alte Fütterung nach einer Änderung weiterhin ihre eingebaute Sorte (`FONDANT`, Zucker 77) behält.
- Rollen/Rechte: `keeperFor` vereinheitlicht Futtersorten und Behandlungsmittel (Mittel der Halterin jetzt korrekt nur ab `EDITOR`, vorher auch für `VIEWER` – das war eine zusätzliche, von der Spec verlangte Korrektur und ist mit `TestRoleMatrix`, `TestFeedTypeSharing` und angepassten Treatment-Tests abgedeckt).
- `/vos/export`, `/vos/erase`, `/vos/records`: `feedTypes` im Export, Erase löscht eigene Sorten ohne fremde Fütterungen zu berühren (`TestFeedTypeSharing` prüft Erase von Helfer und Halterin getrennt), `user_feed_types` als eigener Records-Eintrag, `feeding_actions`-Text nennt die Kopie.
- Keine neuen Abhängigkeiten, keine Kern-Importe, `module.json` unverändert; Fehlertexte nennen nie Werte (`TestFeedTypeRules`, `TestFeedTypeSharing` prüfen das explizit für IDs).
- Tabellengetriebene Tests neben dem Code, Namen sprechen für sich, keine toten Codepfade gefunden (alte eingebaute-Sorten-Logik und `DeriveFeeding` wie geplant von `api/feeding.go` nach `store/feeding.go` gewandert, keine Dopplung).
- `./scripts/check` (gofmt, vet, Go-Tests ganzer Workspace, Modul-Manifeste, shellcheck, Web-Typecheck/Vitest) läuft grün durch; kein lokales Go vorhanden, daher kein `-race`-Lauf in dieser Runde durchgeführt (Build-Bericht berichtet dafür grün in `golang:1`).

Urteil: OK
