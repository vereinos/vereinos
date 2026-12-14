# Chat Teil 3c – Suche in den eigenen Gesprächen

## Ziel
Wer im Chat eine ältere Absprache sucht („Wann war nochmal der Arbeitseinsatz?“), muss heute durch den Verlauf scrollen. Danach findet man über ein Suchfeld Nachrichten in allen Gesprächen, in denen man Mitglied ist, und springt direkt zur Fundstelle – ohne dass gelöschte oder abgelaufene Texte über den Suchindex weiterleben.

## Umfang
- **Keine neue Abhängigkeit:** `modernc.org/sqlite` v1.61.0 ist mit `SQLITE_ENABLE_FTS5` übersetzt (geprüft in `lib/sqlite_linux_{amd64,arm64}.go`). Keine Kern-Migration.
- **Migration `modules/chat/internal/store/migrations/0004_search.sql`:**
  - `messages_fts` als FTS5-Tabelle mit externem Inhalt: `fts5(body, content='messages', content_rowid='id', tokenize='unicode61 remove_diacritics 2')`. Der Text liegt nur in `messages`; der Index enthält nur Tokens (abgeleitete Kopie).
  - `INSERT INTO messages_fts(messages_fts, rank) VALUES('secure-delete', 1)`, damit gelöschte Einträge sofort aus den Index-Seiten verschwinden (zusammen mit `secure_delete(1)` der Datenbank).
  - Trigger `AFTER INSERT`, `AFTER DELETE`, `AFTER UPDATE OF body` auf `messages` halten den Index synchron (Lösch-Kommando mit altem Text, Einfügen nur bei nicht leerem Text). Damit decken Löschen durch die Person (`body = ''`), Bearbeiten, `/vos/erase` (`UPDATE … body = ''`), Löschfrist (`DELETE`) und Kaskaden über `conversations` den Index ab, ohne dass Go-Code daran denken muss.
  - Rückfüllung bestehender Nachrichten: `INSERT INTO messages_fts(messages_fts) VALUES('rebuild')`.
- **Store `internal/store/search.go`:** `Search(ctx, subject, q string, before int64, limit int) ([]Hit, error)`. SQL: `messages_fts MATCH ?` verbunden mit `messages` und `members` (`members.subject = ?`), `deleted_at IS NULL`, `ORDER BY rowid DESC`, Seitenweise über `rowid < before` (Keyset, keine Gesamtzahl). Treffer: `message_id`, `conversation_id`, `author_subject`, `created_at`, `snippet`.
  - Die Eingabe wird nie als FTS5-Syntax durchgereicht: in Wörter (Unicode-Buchstaben/Ziffern) zerlegen, jedes als `"wort"*` quoten, mit Leerzeichen (UND) verbinden. Höchstens 8 Wörter, Eingabe 2–200 Zeichen, sonst `400 {"error":"bad_query"}`.
  - `snippet(messages_fts, 0, U+E000, U+E001, '…', 12)`; die Marker sind Zeichen aus der Private Use Area, die Oberfläche macht daraus `<mark>`.
  - Zeitlimit 2 s über den Kontext; bei Überschreitung `503 {"error":"search_timeout"}`.
- **API:** `GET /api/v1/search?q=…&before=<message id>&limit=<n>` (lesend, Sitzung nötig), Standard 20, höchstens 50. Antwort `{"hits":[…],"next_before":<id>|null}`.
- **Pflicht-Endpunkte:** `/vos/records` bekommt den Eintrag `messages.search` (Storage `messages_fts`, Zweck Suche in eigenen Gesprächen, Empfänger Mitglieder des Gesprächs, Frist und `retention_days` wie `messages`, „abgeleitet aus Nachrichten, verschwindet mit ihnen“). `/vos/export` bleibt inhaltlich gleich (der Index enthält nur, was als Nachricht schon exportiert wird); ein Test sichert das ab. `/vos/erase` braucht keinen eigenen Schritt (Trigger), der bestehende WAL-Checkpoint bleibt.
- **Oberfläche `web/chat`:**
  - Suchknopf (Lupe) im Kopf der Gesprächsliste und Route `/suche?q=`. Das Suchfeld ersetzt den Listenkopf; Abfrage 300 ms nach der letzten Eingabe oder bei Enter, ab 2 Zeichen; laufende Anfrage wird bei neuer Eingabe abgebrochen (`AbortController`).
  - Trefferliste anstelle der Gesprächsliste: Gesprächsname, Name der Autorin/des Autors (aus dem Verzeichnis, sonst „Name nicht verfügbar“), Datum über die Locale, Auszug mit hervorgehobenen Wörtern (nur als Text plus `<mark>`, kein HTML aus dem Server). „Weitere Treffer laden“ mit `next_before`.
  - Zustände: leer („Suche in deinen Gesprächen“), lädt, keine Treffer („Keine Nachrichten gefunden“), Fehler/Zeitlimit mit „Erneut versuchen“, zu kurze Eingabe.
  - **Sprung zur Nachricht:** Klick öffnet `/c/:id?m=<message id>`. Der Verlauf lädt dafür `before=m+1` und `after=m` (je 25, bestehende API), scrollt zur Nachricht und hebt sie kurz hervor. In diesem Modus lädt Scrollen nach unten neuere Nachrichten nach; ein Knopf „Zu den neuesten“ lädt die neueste Seite. Live-Ereignisse fügen neue Nachrichten erst an, wenn der Verlauf bis zur neuesten reicht.
  - Tastatur: `/` (außerhalb von Eingabefeldern) und `Strg/Cmd+K` öffnen die Suche; Escape leert, zweites Escape schließt; Pfeil runter springt vom Feld zum ersten Treffer, Pfeil hoch/runter zwischen Treffern; Treffer sind Links (Enter öffnet). Eine Liveregion meldet „N Treffer“ bzw. „Keine Treffer“.
  - Alle Texte in `web/chat/src/locales/de.json` und `en.json`; Farben nur aus Material-3-Tokens.
- **Doku:** `modules/chat/README.md` (Stand Teil 3c, Abschnitt Suche), `docs/datenschutz/chat.md` (Suchindex). Modulversion `2026.11.1`; keine neue Berechtigung, also kein Neuinstallieren.

## Nicht im Umfang
Suche in Dateinamen und Dateiinhalten, Suche nach Personen oder Gruppennamen, Filter (Gespräch, Person, Zeitraum), Sortierung nach Relevanz, Gesamtzahl der Treffer, Suchverlauf (nichts wird gespeichert), Wortstämme/Sprachen-Tokenizer.

## Akzeptanzkriterien
1. Migration 0004 läuft auf einer Datenbank mit Bestandsnachrichten; danach findet `Search` diese Nachrichten (Go-Test).
2. `Search` liefert nur Nachrichten aus Gesprächen, in denen `subject` aktuell Mitglied ist; nach Entfernen aus einer Gruppe keine Treffer mehr daraus (Go-Test).
3. Nach Bearbeiten findet der alte Text nichts mehr, der neue schon; nach Löschen durch die Person, nach `Store.Erase` und nach `Store.Purge` (Löschfrist, auch Kaskade über ein gelöschtes Gespräch) findet der Text nichts mehr und `SELECT count(*) FROM messages_fts WHERE messages_fts MATCH …` ist 0 (tabellengetriebener Go-Test).
4. Eingaben mit FTS5-Syntax (`"`, `*`, `NEAR`, `OR`, `body:`, `(`, `-`) führen nie zu einem SQL-Fehler, sondern werden als Wörter gesucht; „Muller“ findet „Müller“, „arbeit“ findet „Arbeitseinsatz“ (Go-Test).
5. API: `q` unter 2 oder über 200 Zeichen ergibt `400 bad_query`; ohne Sitzung `401`; `limit` über 50 wird auf 50 begrenzt; Seiten über `next_before` überschneiden sich nicht und sind vollständig (Go-Test).
6. Der Suchbegriff erscheint in keinem Log (Test mit Log-Puffer).
7. Ressourcen: Test mit 20 000 Nachrichten in 50 Gesprächen – eine Abfrage mit 20 Treffern dauert unter 50 ms, die Datenbank wächst durch den Index um höchstens 60 % der Textgröße (Benchmark/Test, Werte im README).
8. `/vos/records` enthält `messages.search` mit derselben `retention_days` wie `messages` und besteht `sdk/vosconform`.
9. Oberfläche (vitest): Leer-, Lade-, Kein-Treffer- und Fehlerzustand; `<mark>` nur um Marker, Server-Text erscheint nie als HTML; Klick auf Treffer navigiert zu `/c/:id?m=`; der Verlauf zeigt die Nachricht hervorgehoben; Tastaturwege aus „Umfang“; alle Texte in de und en (`scripts/i18ncheck`).
10. `./scripts/check` grün; `./scripts/browsercheck` ohne neue axe- oder CSP-Fehler bei 360 px und Desktop, hell und dunkel.

## Sicherheit & Datenschutz
- Recht: nur angemeldete Konten, Filter über `members` im SQL selbst (nicht nachträglich in Go). Dieselbe Regel wie der Verlauf: Mitglieder sehen die ganze Historie ihrer Gespräche.
- Der Index ist eine abgeleitete Kopie der Nachrichtentexte (Tokens), gleiche Löschfrist wie `messages`; Löschungen wirken über Trigger in derselben Transaktion, `secure-delete` von FTS5 und `secure_delete(1)` der Datenbank überschreiben die Reste.
- Suchbegriffe werden weder gespeichert noch geloggt, auch nicht in `sessionStorage`; `q` steht nur in der URL der eigenen Seite.
- Keine Daten anderer Module, kein Kern-Zugriff, keine KI.

## Bedienung
Kein Assistent nötig (eine einzelne Funktion, kein Prozess). Leerzustand erklärt in einem Satz, was durchsucht wird („Nur Gespräche, in denen du bist. Gelöschte Nachrichten werden nicht gefunden.“). Alle Texte über i18n (de + en).

## Vorbild
SQLite-Dokumentation „External Content Tables“ mit Triggern (Abschnitt 4.4.3 der FTS5-Doku); Matrix/Element: Suche nur in eigenen Räumen, Sprung zur Nachricht mit Kontext.

## Später
Suche innerhalb eines Gesprächs (Filter `conversation_id`), Filter nach Person und Zeitraum, Dateinamen, Relevanz-Sortierung, periodisches `optimize` des Index, falls Messungen es nahelegen.
