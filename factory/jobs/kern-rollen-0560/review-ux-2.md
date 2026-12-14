# UX-Review Runde 2

Diff gegenüber Runde 1 (Commit `9fa1f32` → `2ab2a49`): neue Datenbank-Trigger gegen `REPLACE`/`UPDATE`-Umgehungen in `0004_roles.sql`, eine Konvention dazu in `store/doc.go`, `role.unassign` beim Löschen einer Rolle in `roles.go`, dazugehörige Tests und Ergänzungen in `docs/rollen.md`. Weiterhin keine Oberfläche und kein CLI (explizit „Nicht im Umfang“). Betrachtet als „Oberfläche“ dieser Runde weiterhin `docs/rollen.md` als Grundlage für spätere Formulare, i18n und das `vos role …`-CLI; die Trigger/Service-Änderungen selbst enthalten keinen Text für Menschen.

## Prüfung der Befunde aus Runde 1

1. **Fehlertabelle** (vormals [mittel]) – erledigt. `docs/rollen.md` nennt jetzt alle fünf fehlenden Fälle (`401 unauthenticated`, `400 invalid_body`, `413 too_large`, `415 unsupported_media_type`, `500 internal`), zusätzlich eine neue Tabelle der Feldcodes (`required`, `invalid`, `reserved`, `too_long`, `invalid_chars`, `unknown_right`) analog zu `docs/mitglieder.md`. Wortlaut und Statuscodes stimmen mit `docs/mitglieder.md` überein.
2. **Rechte-Bezeichnungen** (vormals [niedrig]) – erledigt wie vorgeschlagen. Der Abschnitt „Rechtekatalog“ enthält jetzt den Hinweis „Bekannte Lücke: keine Bezeichnungen für Menschen“ mit Begründung und zwei möglichen Lösungsrichtungen (i18n-Schlüssel je Recht oder Anzeigenamen-Feld im Manifest). Das war als Doku-Hinweis vorgeschlagen (kein Code-Umfang in diesem Job), passt.
3. **Principal-ID-Format** (vormals [niedrig]) – erledigt. Neuer Absatz „Personen“ nennt das Format (`^[A-Za-z0-9._-]{1,64}$`) und den Fehlercode `fields.principal = invalid`.

## Befunde

Keine neuen Befunde. Die restlichen Änderungen dieser Runde (DB-Trigger gegen `REPLACE`/`UPDATE`-Umgehungen, `role.unassign` mit `reason: role_deleted`, interne Testdateien) sind Absicherung und Protokollierung ohne eigenen Text für Endnutzer; die zugehörige Doku-Ergänzung in `docs/rollen.md` (Prüfprotokoll-Tabelle, Verarbeitungsverzeichnis „Schutz“) ist knapp, korrekt und konsistent mit dem übrigen Dokument.

## Positiv zu nennen
- Alle drei Befunde aus Runde 1 wurden exakt wie vorgeschlagen behoben, inklusive Konsistenzprüfung gegen `docs/mitglieder.md`.
- Neuer Abschnitt „Reihenfolge der Prüfungen“ macht die beiden bewussten Ausnahmen (403 vor 409 `exists` beim Anlegen, damit niemand ohne Recht erfährt, welche Kennungen vergeben sind; `unknown_right` erst nach Rollensuche) nachvollziehbar – nützlich für spätere Fehlermeldungstexte in Formularen.
- Die neue Protokollzeile `role.unassign` mit `reason: role_deleted` beim Löschen einer Rolle ist für eine künftige Auskunft nach Art. 15 DSGVO transparenter als vorher (zeigt auch das Ende einer Zuweisung).

Urteil: OK
