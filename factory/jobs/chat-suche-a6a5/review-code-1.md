# Code-Review Runde 1
Prüfungen: ./scripts/check – nicht ausgeführt (laut Auftrag); gemäß build.md grün, inkl. `go test -race`, i18ncheck, Web-Typecheck/-Tests und `./scripts/browsercheck --module chat` (12/12, keine axe-/CSP-Befunde). `gofmt`/`go vet` konnten in dieser Sitzung nicht lokal nachvollzogen werden (kein Go im Umfeld).

## Befunde
1. [niedrig] `modules/chat/internal/store/search.go:64` – `words = words[:min(len(words), MaxWords)]` nimmt bei mehr als 8 Wörtern stillschweigend nur die ersten 8 statt `400`. Spec ließ das zwar offen und build.md begründet es nachvollziehbar (Zwischenablage-Text soll nicht scheitern) – sauber dokumentiert, kein Änderungsbedarf, nur zur Kenntnis.
2. [niedrig] `modules/chat/internal/store/migrations/0004_search.sql:38` – Rückfüllung per `INSERT … SELECT … WHERE body <> ''` statt `'rebuild'`, mit nachvollziehbarer Begründung in build.md (sonst Karteileichen in `messages_fts_docsize` durch die „nur nicht-leerer Text"-Regel der Trigger). Konsequenz (kein `integrity-check` mit Inhaltsvergleich) ist erkannt und durch `MATCH`-Zählungen in AK 3 kompensiert. Akzeptabel.
3. [niedrig] `modules/chat/internal/store/migrations/0004_search.sql:18` – `columnsize = 0` weicht von der Spec ab, mit Messwerten belegt (58 % vs. 74 % Index-Zuwachs) und sachlich begründet (Relevanz-Sortierung ist „Später“ und bliebe mit `columnsize=0` nur langsamer möglich). Kein Problem für den heutigen Umfang.

Keine Befunde mit hoher oder mittlerer Schwere gefunden. Stichprobenprüfung:
- **Korrektheit:** Migration/Trigger decken Insert/Update/Delete/Kaskaden ab (AK 1–3), Eingabe wird nie als FTS5-Syntax durchgereicht (`MatchQuery` quotet jedes Wort), Zeitlimit über Kontext mit Vorrang von `ctx.Err()` vor dem Treiberfehler (`searchError`). API prüft `limit`/`before` robust, begrenzt `limit` auf 50, liefert `next_before` korrekt über „einer mehr als verlangt“.
- **Tests:** Umfangreiche tabellengetriebene Tests für Migration/Trigger/Kaskaden (`search_test.go`, 533 Zeilen), API-Tests für alle Statuscodes/Grenzen/Paginierung/Fremdzugriff, Log-Test mit Puffer für AK 6, Ressourcentest mit Messwerten für AK 7, Vitest für UI-Zustände/Tastatur/Snippet-Escaping. `race`/`norace`-Build-Tags behandeln die Zeitmessung unter `-race` korrekt (nur Logging statt Hard-Fail).
- **Stabilität:** DB-Fehler werden ohne Treibertext geloggt (verhindert versehentliches Leaken von Suchbegriffen über Fehlermeldungen); Suchtimeout führt zu `503`, kein Panic; Store-Fehler sind über `%w` eingepackt.
- **Ressourcen:** Keyset-Pagination (`rowid < before`), kein Zählen der Gesamttreffer, kein Polling in der Oberfläche; `AbortController` bricht veraltete Anfragen ab.
- **Konventionen:** Englische Kommentare/Identifier, deutsche Doku, Material-3-Tokens in `search.tsx`, i18n für alle Texte (de/en), keine neue Abhängigkeit, keine Kern-Änderung.
- **Datenschutz:** `/vos/records`-Eintrag `messages.search` mit korrekter `retention_days`, Suchbegriffe werden nicht geloggt (Test) und nicht in `sessionStorage` abgelegt (laut build.md).

Urteil: OK
