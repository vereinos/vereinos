# Code-Review Runde 2
Prüfungen: ./scripts/check – grün
## Befunde
1. [niedrig] core/internal/store/store.go:ReadTx – `ReadOnly: true` erzwingt in SQLite kein Nur-Lesen (nur der BEGIN-Modus ändert sich); ein versehentliches Schreiben in `fn` würde erst beim Commit/Lock auffallen. → Akzeptabel, im Kommentar und in build.md bereits benannt; optional `PRAGMA query_only` nur falls später mehr Aufrufer entstehen.
2. [niedrig] core/internal/transport/structure.go:addReach – der Cache gilt nur für Gruppen-Schritte; `role_update` zählt weiter mit `ReachIn` je Schritt. Kein Fehler, nur eine kleine ungenutzte Einsparung. → Keine Änderung nötig.
## Geprüft
- Reach-Cache: Eintrag wird bei neuer Regel (`group_update` mit `Rule`) verworfen; bei `group_create` ist vorher kein Eintrag möglich. Korrekt.
- `ReachOfMembers` zählt jetzt ein Set von Konten, identisch zu `reachOf`; Test gegen `ReachIn` vorhanden.
- `planned` nutzt `ReadTx`, Rollback immer, `errRollback` entfernt; Struktur und Reichweite aus einem Snapshot; `release` plant weiter im Schreib-Tx neu. Test: wartet nicht auf Schreiber, sieht nichts Unbestätigtes.
- `mayReadStructure` für plan und apply (inkl. Hinweise auf `departments.`/`groups.`) fordert `core.groups.read`; Tests für 403 vorhanden. `roles_forbidden` mit `rights` nur bei Struktur-Rechten, sonst leer (kein Leck bei Eskalationsregeln).
- CLI-Texte und Goldens konsistent mit der Spec (Struktur-Schritte noch nicht per CLI anwendbar), Doku in docs/stand.md angepasst. Keine neue Abhängigkeit, kein Panic über Paketgrenzen.
Urteil: OK
