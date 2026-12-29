# Security-Review Runde 2

Geprüft: Commit 904054930 im Zusammenhang mit `main...HEAD`. Tests von `modcall`, `manifest`, `records`, `ropa` und `store` ohne Cache neu gelaufen: grün. Der Worktree ist sauber.

## Befunde
Keine.

## Befund aus Runde 1
1. [niedrig] Fehlertexte bei Aufrufen mit Inhalt – **behoben.** Beide Stellen, an denen ein Transportfehler entsteht (Senden und Lesen der Antwort), gehen bei `Body != nil` durch `bodyCallError`. Zurück kommen nur feste Werte, der ursprüngliche Fehler wird weder eingepackt noch geloggt. `context.Canceled` und `DeadlineExceeded` bleiben mit `errors.Is` erkennbar. `TestImportNotHTTP` prüft sechs Formen roher Antworten für `check` und `save`, jeweils Fehler und Debug-Log.

## Ohne Befund geprüft
- **Weitere Fehlertexte des Imports:** `StatusError` nennt nur die Statuszahl. Die Prüffunktionen in `sdk/vosconform` nennen Stelle und Regel, keine Werte; ein JSON-Fehler zitiert höchstens ein einzelnes Zeichen.
- **`not_sent` und `unclear`:** Die Einstufung hängt weiter nur daran, ob eine Verbindung stand, nicht am neuen Fehlertext. Ein möglicherweise gespeicherter Import wird also nicht als „nicht gesendet“ gemeldet.
- **Aufrufe ohne Inhalt:** unverändert.
- **`description` je Feld:** 1–200 Zeichen, nur de und en, ohne Steuer- und Formatzeichen (auch keine Bidi-Zeichen), in Schema und Kern gleich. Der Text stammt vom Modul; Job 3 muss ihn als reinen Text zeigen.
- **Eindeutige Namen:** nur strengere Prüfung, Zahl und Länge der Einträge sind begrenzt. Eine Spalte kann damit nach der Regel des Vertrags nicht zwei Feldern zugleich gehören.
- **Verzeichnis (`records.go`):** nennt jetzt Module mit Mitgliedern in einer Import-Liste als Empfänger des Pseudonyms und ihre Löschung. Passt zu Migration 0058.
- **Inhaltsschutz, Token, Migration, Modulgrenzen:** in Runde 2 nicht geändert, Ergebnis aus Runde 1 gilt weiter.
- **Rechte, gespeicherte und ausgehende Daten, Abhängigkeiten, `.claude/`:** keine Änderung gegenüber Runde 1.

## Für Job 2 (kein Befund hier)
- Die Zustimmung zu den Mitgliedskennungen fehlt noch und ist in `build.md` festgehalten. Sie muss vor dem ersten gesendeten Pseudonym vorliegen, auch bei schon installierten Modulen.

Urteil: OK
