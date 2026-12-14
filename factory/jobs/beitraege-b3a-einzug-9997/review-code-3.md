# Code-Review Runde 3
Prüfungen: ./scripts/check – grün
## Befunde
1. [niedrig] modules/beitraege/internal/store/mandates.go:587,589 – Die Mandatsauskunft nennt weiter alle `mandate_holds` ohne Filter auf `as_holder`. Das ist gewollt (Referenz und `••••1234` mit `held: true`, keine Kontoinhaber-Daten) und im Datenschutztext so beschrieben → kein Handlungsbedarf, nur zur Kenntnis.
2. [niedrig] 0006_collections.sql:116 – 0006 ist auf main noch nicht vorhanden (letzte Migration dort 0005), die Änderung in 0006 selbst ist also kein Eingriff in eine ausgelieferte Migration. Der Nachtrag für Altdaten (`status <> 'REVOKED'`) ist schlüssig begründet und von `TestMigration0006` abgedeckt → OK.
## Bewertung
- Upsert in `EraseMember` (`?3 OR status='REVOKED'`, `ON CONFLICT … max(as_holder, excluded.as_holder)`) setzt `as_holder` nur für Kontoinhaber und senkt nie. Korrekt.
- `mandatesHeldBy` filtert auf `as_holder = 1` und wird für Export und Löschung (`retained`) gemeinsam genutzt, beides konsistent. Ein reiner Zahler eines widerrufenen Mandats sieht keine fremden Einzugsposten mehr (Befund security-2/1 behoben, `TestCollectionRevokedPayerSubjects`).
- `collectionItemsOfHolder`: `JOIN mandates` statt `LEFT JOIN` ist unkritisch, weil der `IN`-Filter ohnehin nur existierende Mandate liefert. `held = holder_member IS NOT ?1` ist richtig, da `holder_member` beim Löschen geleert wird. `HolderName` als `string` ist ohne Sonderfälle einfacher.
- Kein toter Code, keine neue Abhängigkeit, Datenschutzdokumentation und Verarbeitungsverzeichnis (`records.go`) sind nachgezogen.
Urteil: OK
