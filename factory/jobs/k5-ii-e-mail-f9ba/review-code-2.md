# Code-Review Runde 2
Prüfungen: ./scripts/check – grün (selbst ausgeführt, "all checks passed")
## Befunde
1. [niedrig] sdk/module.schema.json (provides.mail.*.name) – Die Cf-Liste der BMP stimmt mit `unicode.Cf` überein (gegen die Unicode-Kategorie geprüft: 43 Zeichen, alle enthalten). Das Pattern ist dreifach wiederholt (de/en, drei Klassen) und schwer zu pflegen. → Kein Handlungsbedarf; bei einer neuen Unicode-Version die Liste im Paritätstest absichern (optional).
2. [niedrig] core/internal/manifest/mail_test.go – `schemaAccepts` dokumentiert die zwei nicht ausdrückbaren Fälle sauber, Kommentar und Schema-Beschreibung nennen sie. Die Dateizahl (11) ist hart codiert, dient aber als Schutz vor vergessenen Testdaten. → Keine Änderung.
3. [niedrig] web/e2e/flows/core/posteingang.spec.ts – Der Ablauf stellt nichts zu und endet mit „Jetzt nicht“. Er deckt AK 11 für `core/posteingang` ab. → Keine Änderung.
4. [niedrig] core/cmd/vos/mail.go – Unbekannter `mailbox`-Wert ergibt eine eigene Meldung (Exit 1), `password_missing` und `not_configured` laufen über `mailError`. Tests ergänzt, Meldungen enthalten weder Betreff noch Text. → Keine Änderung.
5. [niedrig] Hinweis build.md: `provides.notifications` hat dieselbe Schema-Lücke; außerhalb des Jobs, als Backlog-Punkt vertretbar.
## Bewertung
- Gesamtstand gegen main: Spec-Punkte (CLI, Manifest Schema und Go, kind in Modulmail, Migration, Auskunft/Verzeichnis, Select auf acht Seiten ohne Änderung unter `web/ui`, Doku de/en) sind umgesetzt und getestet. Die Befunde aus Runde 1 sind abgearbeitet beziehungsweise begründet (Code 1 nachvollziehbar: `null` in `json.Unmarshal` ist ein No-op).
- Keine unnötigen Abstraktionen, keine neuen Abhängigkeiten, keine Ressourcen- oder Stabilitätsprobleme im Nacharbeits-Commit.
Urteil: OK
