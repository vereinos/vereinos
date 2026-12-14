## Runde 1
Status: FERTIG
Commits: 20cfd14 Search messages in own conversations and jump to them
Geändert:
- `modules/chat/internal/store/migrations/0004_search.sql` – FTS5-Tabelle `messages_fts` (externer Inhalt, `unicode61 remove_diacritics 2`, `columnsize=0`), `secure-delete`, Trigger nach INSERT/DELETE/UPDATE OF body (nur nicht leerer Text), Rückfüllung.
- `modules/chat/internal/store/search.go` – `MatchQuery` (Wörter → `"wort"*`, 2–200 Zeichen, höchstens 8 Wörter) und `Search` (Join mit `messages` und `members` im SQL, Keyset über `rowid < before`, `snippet()` mit U+E000/U+E001, Kontextende → `ctx.Err()`).
- `modules/chat/internal/store/search_test.go`, `race_test.go`, `norace_test.go` – AK 1–4, 7; Zeitgrenze unter `-race` nur geloggt.
- `modules/chat/internal/store/store.go`, `store_test.go` – Paketdoku und Migrationszahl 4.
- `modules/chat/internal/api/search.go`, `api.go`, `search_test.go` – `GET /api/v1/search` (Standard 20, höchstens 50, `next_before` über limit+1, `400 bad_query`, `400 invalid_query` für kaputtes `limit`/`before`, `503 search_timeout` nach `Options.SearchTimeout` = 2 s, Fehler ohne Treibertext geloggt); AK 5, 6.
- `modules/chat/internal/vos/records.go`, `vos_test.go` – Eintrag `messages.search`; Test, dass der Export genau die bisherigen Teile hat; AK 8.
- `modules/chat/module.json`, `Dockerfile`, `README.md` – Version 2026.11.1; README Stand 3c, Abschnitt Suche mit Messwerten, API-Zeile, Weg `/suche`, Grenzen (dabei `vos-records.v1` → `v2` in der Tabelle korrigiert).
- `docs/datenschutz/chat.md` – Suchindex als Datenart, Abschnitt Suche, Löschung, Empfängerkategorien, Restrisiko Sicherungen.
- `web/chat/src/lib/api.ts`, `lib/snippet.ts` (+Test) – `api.search` mit `AbortSignal`, `messagesBefore`/`messagesAfter` mit `limit`, Zerlegen des Auszugs in Text/Markierung.
- `web/chat/src/components/search.tsx` – Suchfeld statt Listenkopf, 300 ms/Enter, Abbruch laufender Anfragen, Zustände, „Weitere Treffer laden“, Tastatur, Liveregion.
- `web/chat/src/app.tsx`, `components/conversation-list.tsx` – Route `/suche`, Lupe, `/` und Strg/Cmd+K.
- `web/chat/src/lib/chat.ts`, `components/conversation-view.tsx`, `components/composer.tsx` – Verlauf um eine Nachricht (`loadAround`, `hasNewer`, `loadNewer`), Hervorhebung 2,5 s mit Fokus, „Zu den neuesten“, Live-Nachrichten/Lesezeiger erst am neuesten Ende; Composer nimmt beim Sprung den Fokus nicht.
- `web/chat/src/locales/de.json`, `en.json` – Texte `search.*`, `history.latest`, `history.loadingNewer`.
- `web/chat/src/search.test.tsx`, `test/helpers.tsx` – AK 9 (vitest); Helfer liefert jetzt auch `location.search`.
- `web/e2e/flows/chat/suche.spec.ts` – Browserablauf Suche: senden, suchen, Treffer per Tastatur öffnen, Sprung, `/`, keine Treffer, Escape.
Prüfungen:
- `./scripts/check` – grün (inkl. i18ncheck, Web-Typecheck und -Tests).
- `go test -race -count=1 ./modules/chat/...` in `golang:1` mit `CGO_ENABLED=1` – grün (Protokoll `.cache/race.log`).
- `./scripts/browsercheck --module chat` – grün, 12/12 (grundablauf, suche, sdk/nav × 4 Projekte), keine axe-/CSP-/Konsolenbefunde (`.cache/browsercheck/r2/`). Der erste Lauf (r1) fand einen echten Fehler: Der Composer nahm der angesprungenen Nachricht den Fokus, wenn der Verlauf schon geladen war – behoben, vitest ergänzt.
- `docker build -f modules/chat/Dockerfile` – grün, Image 19 MB.
Review-Punkte: – (Runde 1)
Messwerte AK 7 (TestSearchResources; 20 000 Nachrichten, 3–15 Wörter, 50 Gespräche, eine Transaktion je Nachricht, 130 häufige + 5 000 seltene Wörter, jedes fünfte Wort selten):
- Abfrage mit 20 Treffern: Median 0,16–0,27 ms je nach Begriff („arbeitseinsatz“, „schlüssel halle“, „der“, „sa“), langsamster Einzelwert ~1,7 ms → Kriterium 50 ms bleibt, weit unterschritten.
- Index-Zuwachs (Differenz der Dateigröße nach VACUUM gegenüber derselben DB ohne 0004): Text 1,23 MB, Index 0,72 MB = **58 %**. Mit den Optionen exakt laut Spec (ohne `columnsize=0`) wären es **74 %** – über der Grenze. Nur häufige Wörter: 65 % ohne / 48 % mit `columnsize=0`; lauter verschiedene Zufallswörter (Worst Case): 75 % mit `columnsize=0`.
- Entscheidung: Kriterium 60 % beibehalten, dafür `columnsize=0` ergänzt (die Größen je Zeile braucht nur `bm25`, sortiert wird nach Zeit; Relevanz-Sortierung ist „Später“ und ginge mit `columnsize=0` weiterhin, nur langsamer). Werte im README.
Abweichungen von der Spec (begründet):
- `columnsize=0` in der FTS5-Definition (siehe Messwerte).
- Rückfüllung mit `INSERT … SELECT … WHERE body <> ''` statt `'rebuild'`: `rebuild` nähme auch leere Texte (gelöschte, nur Anhang) auf; deren späteres Löschen überspringt der Trigger (`WHEN old.body <> ''`), es blieben Zeilen in `messages_fts_docsize` zurück. Folge der Regel „nur nicht leerer Text“: Das FTS5-`integrity-check` mit `rank=1` (Vergleich mit der Inhaltstabelle) meldet bei leeren Zeilen in `messages` immer „malformed“, auch ohne jeden Fehler; die Tests nutzen deshalb `integrity-check` ohne Inhaltsvergleich (prüft den Index in sich) plus die `MATCH`-Zählungen aus AK 3.
- Mehr als 8 Wörter: Die ersten 8 zählen, kein 400 (die Spec ließ das offen; ein Satz aus der Zwischenablage soll nicht scheitern).
- Eingabe ohne Wort (z. B. „?!“): `400 bad_query`; die Oberfläche zeigt dafür den Zustand „zu kurz“.
Kaskaden-Annahme: geprüft – SQLite löst die Trigger auf `messages` auch bei `ON DELETE CASCADE` aus (Testfälle „purge of the conversation (cascade)“ und „last member leaves (cascade)“ in `TestSearchIndexFollows`); kein explizites Löschen nötig.
Hinweise für Reviewer:
- Treffer kommen per `JOIN members` im SQL; wer zurückkommt, findet wie beim Lesen den ganzen Verlauf (Test).
- `TestSearchEraseLeavesNoTokens` sucht nach Erase byteweise in DB und WAL nach einem Wort aus dem Index.
- Bei DB-Fehlern loggt die Suche nur „search failed“ ohne `err`, weil der Fehlertext des Treibers die Abfrage zitieren kann.
- Text mit U+E000/U+E001 in einer Nachricht wird im Auszug als `<mark>` dargestellt (nie HTML) – in README/Grenzen vermerkt.
- Oberfläche: Bei einer stillen Sitzungserneuerung geht `q` verloren (Route ohne Query in `sessionStorage`, gewollt: keine Suchbegriffe im Web Storage).
- Neue Abhängigkeit: keine. Keine Kern-Änderung, keine neue Berechtigung.
