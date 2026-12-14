# Code-Review Runde 2
Prüfungen: ./scripts/check – grün (selbst gelaufen, "all checks passed", Node 80/80, kein fremder Test gescheitert)
## Befunde
1. [niedrig] modules/finanzen/internal/inbox/fetch.go:279 (`fe.busy || ctx.Err() != nil`) – Die Bedingung gilt auch, wenn der Aufrufer abbricht (Client trennt, Dienst stoppt); das ist gewollt (`more`, kein Fehlschlag), steht im Kommentar aber nur als "own time ran out". → Optional Kommentar auf "context ended" erweitern. Kein Blocker.
2. [niedrig] modules/finanzen/internal/inbox/fetch.go:341 (`refused`) – Vorübergehende Store-Fehler (SQLITE_BUSY) zählen als `invalid`; der Builder nennt das offen. Drei in Folge nötig für die Meldung, ein Erfolg setzt zurück; die Meldung "ungültig" kann dann irreführen. → Vertretbar; bei Gelegenheit eine eigene Klasse erwägen.
3. [niedrig] modules/finanzen/internal/store/inbox.go:151 (`latestEntryDate`) – Die Grenze hängt am Abholtag: Ein Eintrag mit Datum im übernächsten Jahr blockiert die Quelle sichtbar (gewollt, in Abschnitt 17 und build.md beschrieben). Zeitzone korrekt (`retention.Today` rechnet in Europe/Berlin), Jahreswechsel unproblematisch (Grenze wandert nur nach oben; bereits gespeicherte Zeilen bleiben unberührt), testbar ohne echte Uhr (`Options.Now`, Test-Stichtag 2026-11-25, Grenzfälle 2027-12-31 ok / 2028-01-01 abgelehnt). Kein Handlungsbedarf.

Geprüft ohne Befund:
- `refused`: `errors.Is` für `ErrInboxMoved`, `ErrRestoreUnconfirmed`, danach `ctx.Err()` → `more`; alles andere → `failed(..., SourceInvalid)` mit Logzeile ohne Werte. Gilt für Seite und Reset. Test `TestFetchStoreErrors` deckt alle sechs Klassen tabellengetrieben ab, inkl. Weiterlauf danach und Cursor 3 beim Reset-Fehler.
- `head > 2^53-1` wird in `StoreInboxPage` und `ResetInboxSource` mit `ErrInvalid` abgefangen; `TestInboxFeedBounds` prüft die Grenze (2^53-1 ok, darüber nicht) für Seite und Reset.
- Leere Seite bei `cursor < head` → `invalid`, nach dem Reset-Zweig und vor dem Speichern; der alte Austritt `len(p.Entries)==0` entfällt zu Recht, die Schleife endet über `cursor >= Head`. `TestFetchHostile` "empty page below head" prüft es.
- `TestFetchManualLimits`: Die Erwartung wurde bewusst von `unavailable` auf `more`/`failures 0` geändert (Befund 1 aus Runde 1); das Zeitlimit-Fenster (≤ 800 ms) und die Grenzprüfung der Konstanten bleiben, und zusätzlich wird `failures`/`last_error` geprüft. Ein wirklich hängender Kern bleibt über `TestFetchErrors` ("hangs", volle Seitenfrist der ersten Seite) sichtbar. Keine Abschwächung.
- `TestFetchStoreRefused` (fakecore-Rohbody mit 9995-06-01: invalid, failures 1, Cursor 0, genau eine Benachrichtigung nach drei Läufen, Erholung), `TestFetchHostile`-Fälle und `TestInboxFeedBounds` (Grenzwerte je CHECK, Mehrbyte-Text, U+2028, 9995/9999, `retain_until`) sind aussagekräftig und prüfen Verhalten.
- `docs/finanzen-verfahren.md` Abschnitt 17 stimmt mit dem Code überein (Tag ≤ 31.12. des Folgejahres, Abbruch am harten Limit kein Fehlschlag, ablehnende Kasse und leere Seite unter `head` = "ungültig").
- Runde-1-Befunde 1 und 3 behoben, 2 als Vormerkung für F8-ii (Backlog-Text bitte beim Merge ergänzen), 4 vertretbar.
- Hinweis: Konflikte mit F4d-v (2026.11.51) sind nicht Teil dieses Reviews; das Manifest trägt 2026.11.52, die Versionsreihenfolge beim Nachziehen beachten.
Urteil: OK
