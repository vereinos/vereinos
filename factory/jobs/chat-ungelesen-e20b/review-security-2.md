# Security-Review Runde 2
## Befunde
1. [niedrig] docs/datenschutz/chat.md:61 (ebenso meine Formulierung in Runde 1) – „Messbar wäre das nur bei der ersten Nachricht je Gespräch und 10 Minuten“ stimmt so nicht. Die Sperre gilt je Mitglied, denn `notified_at` liegt in `members` und `ClaimNotices` filtert je Zeile. Ein Beispiel: b wird um t0 benachrichtigt. c ist um t0 anwesend und geht um t0+2 min. Dann aktualisiert eine Nachricht um t0+3 min wieder eine Zeile, und es gibt ein zweites Messfenster im selben Gespräch innerhalb von 10 Minuten. An der Einschätzung ändert das nichts: je Mitglied höchstens eine messbare Nachricht alle 10 Minuten, Mikrosekunden gegen Netzrauschen im Millisekundenbereich. → Beim nächsten Anfassen umformulieren, etwa in „je Mitglied höchstens bei einer Nachricht alle 10 Minuten“. Das blockiert nicht.

## Ohne Befund geprüft
- **Restrisiko Antwortzeit (Befund aus Runde 1), Dokumentation und Begründung reichen:**
  - `docs/datenschutz/chat.md:33` behauptet nicht mehr, die Antwortzeit verrate nichts. Dort steht jetzt „kaum“, mit Verweis auf „Grenzen“.
  - Der neue Grenzen-Eintrag nennt die Ursachen: den zusätzlichen WAL-Eintrag, den seltenen Checkpoint und den Zufallsschlüssel je Empfänger. Er nennt auch die Größenordnung und stellt klar, dass der Unterschied nicht ganz verschwindet. Das entspricht dem Muster der übrigen Restrisiken im Verzeichnis.
  - Die README (Abschnitt „Wann“) ist konsistent.
  - Die Begründung gegen eine Verlagerung in die Arbeiter trägt:
    - Die Zusicherung „POST wartet nie auf den Kern“ gilt weiter.
    - Der Unterschied liegt im Mikrosekundenbereich, und nur Gesprächsmitglieder können ihn messen.
    - Der Umbau hätte die Verwurf-Semantik geändert, die AC 8 und 9 festlegen.
  - Das ist eine dokumentierte, verhältnismäßige Abwägung.
- **Nachladen mit `?after=` (`web/chat/src/lib/chat.ts` `wake`/`refreshHistory`, `api.ts` `messagesAfter`):**
  - Serverseitig gibt es nichts Neues. `GET …/messages?after=` gab es schon (`api.go:568`).
  - `store.Messages` prüft `membership` in einer Lesetransaktion, bevor es abfragt, und filtert auf `conversation_id`. Ein Nicht-Mitglied bekommt 404, es gibt kein IDOR.
  - `after` muss eine ganze Zahl ≥ 0 sein, sonst gibt es 400. `after` zusammen mit `before` ergibt ebenfalls 400. `limit` ist durch `MaxPage` begrenzt, und alle Werte werden gebunden.
  - Im Client stammen `id` aus der Route-Regex `^\/c\/(\d+)$` und `after` aus Nachrichten-IDs. Beide sind Zahlen, eine Pfad- oder Query-Injection ist nicht möglich.
  - Die Zahl der Anfragen ist auf ⌈geladen/50⌉+1 begrenzt, und nachgeladen wird nur der offene Verlauf. Das geschieht einmal je Sichtbarwerden nach 60 s Schlaf. Die Schleife endet bei weniger als `PAGE` Treffern oder wenn die Seiten aufgebraucht sind. Es gibt keine Endlosschleife, und die Last ist nicht verstärkbar.
  - Fehlerpfade:
    - `401` geht wie bisher in die stille Erneuerung.
    - Bei `404`, etwa nach Entfernen aus dem Gespräch, vergisst `forget` das Gespräch samt Verlauf.
    - Andere Fehler und ein Rückstand von mehr als einer Seite führen zu `setHistory(null)` und `loadHistory`, wie beim Ereignis `reset`.
  - Kein Restbestand an Daten nach Entfernen, Löschfrist oder Löschung:
    - Der Verlauf wird durch die Serverantwort ersetzt, und nur die Nachrichten mit `id > newest` aus dem neuen Stream bleiben. Was nach der Löschfrist oder nach Art. 17 hart gelöscht ist, verschwindet also auch im Client.
    - Gelöschte Nachrichten kommen mit `deleted_at` an.
    - Andere zwischengespeicherte Verläufe werden verworfen.
  - Im Browser-Speicher landet nichts Neues: kein `sessionStorage` und kein `localStorage` für Nachrichten.
- **Sichtbare Fehlermeldung beim Stummschalten** (`conversation-view.tsx`): Sie zeigt nur den festen Text `errors.generic` über i18n. Weder Statuscodes noch Interna noch Serverantwort gelangen in die Oberfläche.
- **`privacy.go`:** Nur der Kommentar ist neu umbrochen. Keine Änderung an der Logik.
- **Merge `1e7cc70`:** Er löst keine Konflikte auf und bringt nur `main` herein. Gegenüber `main` gibt es keine neuen Go- oder npm-Abhängigkeiten und keine Änderungen an `core/`, `sdk/` oder Manifest-Rechten.
- **Tests:**
  - `./scripts/go-run go test ./modules/chat/...` ist grün.
  - `vitest run src/mute.test.tsx` ist grün (8 Tests), darunter das Nachladen an Ort und Stelle und der Rückfall auf die neueste Seite.

Urteil: OK
