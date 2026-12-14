# KI-Vorschlag der Spaltenzuordnung im Import-Assistenten (#26 Teil c / #27)

## Ziel
Wer die Mitgliederliste importiert, muss heute jede Spalte selbst zuordnen, wenn die Überschriften nicht zu den bekannten Synonymen passen. Ist das KI-Gateway eingerichtet und `import.mapping` freigegeben, kann der Assistent auf Knopfdruck einen Vorschlag holen, der die Zuordnung nur vorbelegt. Dabei gelten die Pflicht-Bedingungen aus dem Security-Review: Ein Mensch bestätigt die Kopfzeile, bekannte Mitgliedsnamen werden pseudonymisiert.

## Umfang
- **`core/internal/ai/tasks.go`:** `MappingInput` bekommt `HeaderConfirmed bool`. In `mappingPrompt` gilt `data := !in.HeaderConfirmed || headerIsData(...)`: Ohne Bestätigung geht jede unbekannte Überschrift als `p.Whole` hinaus. Bekannte Überschriften (`clubimport.KnownHeader`) bleiben im Klartext, so erkennt der Import die Kopfzeile ohne KI. Die Prüfung bleibt auch mit Bestätigung aktiv, als zweite Absicherung.
- **`core/internal/ai/provider.go`:** Den Doc-Kommentar zu `ErrAddressRefused` neu umbrechen und sprachlich glätten, Inhalt unverändert.
- **`core/internal/members`:** neue Methode `NamesIn(ctx, texts []string) ([]string, error)`. Sie liefert Vor- und Nachnamen aller Mitglieder (auch ausgetretener), die ohne Rücksicht auf Groß-/Kleinschreibung in einem der Texte vorkommen. Annahme: Die Liste wird nur im Speicher gebildet und nur zurückgegeben, was in einer Überschrift steht. So bleiben die Zahl der Regexe in `pseudo.New` und die Datenmenge klein.
- **`core/internal/clubimport`:** Schnittstelle `Suggester` mit `Status(ctx) (SuggestStatus, error)` und `Suggest(ctx, by, header, rows, headerConfirmed, known) (Mapping, error)`. Eigene Fehler: `ErrSuggestUnavailable`, `ErrSuggestBusy`, `ErrSuggestTimeout`, `ErrSuggestFailed`. Ein direkter Import von `ai` ist nicht möglich, weil `ai` bereits `clubimport` importiert. `Register` bekommt `NamesIn`. `Options.Suggester` ist optional, ohne ihn gilt „nicht verfügbar“.
  - `GET /api/v1/club-import/suggestion` (Recht `core.members.write`) antwortet mit `{available, recipient, host, country, third_country}`. `available` ist nur wahr, wenn ein Anbieter eingerichtet ist, `import.mapping` freigegeben ist und der Schlüssel lesbar ist.
  - `POST /api/v1/club-import/members/suggestion` (multipart wie `preview`, mit den Feldern `file`, `sep` und `header_confirmed` = `true`/leer) antwortet mit `{mapping}`. Es wird nichts gespeichert. Gesendet werden höchstens `ai.SampleRows` Zeilen. `known` kommt aus `NamesIn(header)`.
  - Fehler: `ai_unavailable` 409, `ai_busy` 503, `ai_timeout` 504, `ai_failed` 502 (bei Anbieterfehler, ungültiger Antwort oder zu großer Antwort) sowie die bekannten Datei-Fehler. Logs enthalten nur Codes.
- **`core/cmd/vos-core/clubimport_wiring.go`:** Ein Adapter `aiSuggester` auf `c.ai` ruft `SuggestMapping` auf (Prüfprotokoll `ai.call` mit dem Benutzer als Akteur, wie im Gateway) und übersetzt die `ai.Err*` in die clubimport-Fehler. `Status` verwendet `ai.Service.Get` und eine neue Methode `ai.Service.Allowed(ctx, task) bool`, die `ready` und die Freigabe prüft, ohne etwas zu senden.
- **`web/app/src/pages/admin-import.tsx`, `web/app/src/lib/club-import.ts`:** Im Schritt „Zuordnung“ wird ein Bereich nur dann angezeigt, wenn `available` wahr ist. Er enthält:
  - das Kontrollkästchen „Die erste Zeile enthält Spaltenüberschriften“ (Standard: aus),
  - den Hinweis, was an wen geht,
  - den Knopf „Vorschlag holen“.
  Das Ergebnis überschreibt nur die Felder, die der Vorschlag nennt. Diese Felder sind als „Vorschlag der KI“ gekennzeichnet (AI Act), bis sie geändert werden. Bestätigt wird wie bisher über „Weiter“, die Vorschau und den Import.
- **Doku:**
  - `docs/datenschutz/ki.md`: Das Beispiel der Grenze wird `Anna-Lena;von Müller` über `Peter;Schmidt` (`aktiv`/`ruhend` haben beide die Form `a` und machen die Zeile schon zum Datensatz). Außerdem werden die Bestätigung der Kopfzeile und die Befüllung von `Known` beschrieben.
  - `docs/import.md`: Abschnitt zum KI-Vorschlag.
- Keine Migration nötig: Es wird nichts gespeichert, die Bestätigung der Kopfzeile gehört nicht zum `WizardState`.

## Nicht im Umfang
Automatischer Vorschlag ohne Knopfdruck, XLSX, CLI `vos import members`, KI für andere Datenarten, Dubletten- oder Plausibilitätsprüfung per KI, eigenes Recht „KI nutzen“.

## Akzeptanzkriterien
1. `mappingPrompt` mit `HeaderConfirmed=false` und der Kopfzeile `Mitgliedsname;Eintritt` sendet `Mitgliedsname` als `⟨P1⟩` und `Eintritt` im Klartext (Tabellentest).
2. Mit `HeaderConfirmed=true` und `Anna-Lena;von Müller` über `Peter;Schmidt` gehen beide Überschriften als Platzhalter hinaus, wenn sie in `Known` stehen. Ohne `Known` gehen sie im Klartext hinaus (dokumentierte Grenze, Test).
3. Mit `HeaderConfirmed=true` und einer Kopfzeile mit Datum (`Anna;01.02.1980`) wird trotzdem alles pseudonymisiert (`headerIsData` greift weiter).
4. `members.NamesIn` liefert nur Namen, die in den übergebenen Texten vorkommen. Bei 0 Mitgliedern oder ohne Treffer liefert es eine leere Liste (Test).
5. Der Suggest-Endpunkt antwortet ohne Gateway, ohne Freigabe von `import.mapping` oder ohne `Suggester` mit 409 `ai_unavailable`. Ein Testanbieter (httptest) erhält dabei keine Anfrage.
6. Mit einem Testanbieter liefert der Endpunkt `{mapping}` mit zurückgemappten Überschriften. Genau ein Audit-Eintrag `ai.call` mit dem Benutzer als Akteur entsteht. `import_wizard` und `members` bleiben unverändert.
7. Zeitüberschreitung, Fehlerstatus, ungültige Antwort und `ErrBusy` ergeben 504, 502, 502 und 503 mit dem jeweiligen Code. Die Antwort und das Log enthalten weder Überschriften noch Werte.
8. Ohne `core.members.write` antworten beide Endpunkte mit 403, ohne Anmeldung mit 401.
9. Oberfläche (vitest): Ohne `available` gibt es weder Knopf noch Hinweis. Ohne Knopfdruck findet kein Aufruf statt. Der Vorschlag belegt nur vor und ist als KI-Vorschlag markiert. Ein Fehler zeigt einen übersetzten Text und lässt die Zuordnung unverändert. Während des Aufrufs ist der Knopf gesperrt.
10. `./scripts/check` ist grün, und `./scripts/browsercheck --core` meldet für `/verwaltung/import` keine neuen Befunde.

## Sicherheit & Datenschutz
- Recht `core.members.write` (wie beim Import). Die Einrichtung bleibt bei `core.ai.manage`. Eine frische Sitzung ist nicht nötig, weil nichts gespeichert wird und die Pseudonymisierung Pflicht ist. Der Import selbst verlangt sie weiter.
- Es gehen nur Formen der Werte und pseudonymisierte Überschriften hinaus. Ohne menschliche Bestätigung wird jede unbekannte Überschrift zum Platzhalter. Mitgliedsnamen dienen nur im Speicher als `Known` und werden nie gesendet, geloggt oder gespeichert.
- Das Prüfprotokoll ist der bestehende Eintrag `ai.call` (nur Zahlen). Der Vorschlag wird nicht gespeichert, daher gibt es keine neue Löschfrist.
- Grenzen: `ai.CallTimeout`, `MaxParallel` und die Dateigrenzen von clubimport gelten unverändert. Module haben keinen Zugriff.

## Bedienung
Der KI-Bereich steht im bestehenden Assistenten, der „Später“ und „Jetzt nicht“ schon hat. Alle Texte laufen über i18n (de und en). Dazu gehören das Kontrollkästchen, der Knopf, der Hinweis („Es werden nur Spaltenüberschriften und die Form von höchstens 5 Beispielwerten an {{recipient}} ({{host}}, {{country}}) gesendet, keine Werte; Namen werden ersetzt.“), die Kennzeichnung „Vorschlag der KI“ und die Fehlertexte für die vier Fehlercodes. Im Hilfetext wird erklärt, dass die Bestätigung der Kopfzeile mehr Überschriften lesbar macht.

## Vorbild
Home Assistant Assist: KI ist optional und wird ausdrücklich ausgelöst, ohne KI funktioniert alles manuell. hitobito/OpenJVerein: Die Zuordnung beim Import bestätigt immer der Mensch.

## Später
KI-Vorschlag beim XLSX-Import und in `vos import members`, ein eigenes Recht „KI nutzen“, KI für weitere Import-Datenarten.
