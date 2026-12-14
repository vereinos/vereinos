# Security-Review Runde 2
Geprüft: Commit 068cbf8 („Chat: unlock writes before answering, bound and purge event buffer“), dazu nachgeprüft in einer Scratch-Kopie (`git archive 068cbf8`) mit eigenen Proben.

## Befunde
1. [niedrig] modules/chat/internal/vos/vos.go:105-107 mit internal/store/privacy.go:255-256 – `Store.Erase` committet die Löschung und gibt danach einen Fehler zurück, wenn `Checkpoint` scheitert. Das passiert zum Beispiel, wenn Leser das WAL länger als etwa 200 ms belegen („readers kept the WAL busy“). In diesem Fall kehrt die Funktion in `InOrder` vor `Disconnect` und `Forget` zurück. Die DB ist dann leer, aber der Puffer hält Texte und Subject der Person weiter für Replays bereit, und ihre offenen Streams laufen bis zu 25 s weiter. Der Aufrufer bekommt zwar 500 und ein erneutes Erase räumt auf (idempotent), aber der Kern ruft `/vos/erase` heute noch nicht auf. Eine Wiederholung ist also nicht zugesichert. → `Disconnect` und `Forget` ausführen, sobald die Transaktion committet ist, auch wenn der Checkpoint scheitert. Dazu entweder `Erase` die `Erasure` zusammen mit dem Checkpoint-Fehler zurückgeben lassen oder `Forget`/`Disconnect` in `InOrder` vor der Fehlerprüfung bzw. per `defer` aufrufen. Den Checkpoint-Fehler weiter mit 500 melden.
2. [niedrig] modules/chat/internal/events/events.go:185-204 – Läuft die Warteschlange eines Streams über, meldet `drop` ihn sofort ab (`h.total--`, Slot frei). Die Serve-Goroutine hängt aber bis zur Write-Deadline (30 s) im blockierten `send` und hält bis zu 64 Ereignisse in `st.ch`. Ein Konto mit nicht lesenden Verbindungen öffnet sofort neue Streams. So bleiben Ereignisse außerhalb der 8-MiB-Grenze am Leben. Probe: Gruppe mit 1000 Mitgliedern, bis zu 8 hängende Streams, die nach jedem Drop sofort neu geöffnet werden. 300 `conversation.updated` (10/s × 30 s, Grenze je Subject) belegen 16 MiB Heap bei 24 Verbindungen, 600 Ereignisse (Ingress-Grenze 20/s × 30 s) 27 MiB bei 48 Verbindungen. Das bleibt unter `GOMEMLIMIT=64MiB` und wird durch die Aufrufrate begrenzt, deshalb nur niedrig. → In `drop` die Warteschlange nicht blockierend leeren (`for { select { case <-st.ch: default: return } }`, gesendet wird nur unter `h.mu`). Alternativ den Stream bis zum Ende von `Serve` mitzählen, also `h.total--` erst in `close`.

## Ohne Befund geprüft
- **Runde-1-Befund 1 (Replay gelöschter Daten) – behoben.**
  - `Forget()` leert den Puffer. `since` liefert für `seq+1 < oldest` jetzt `reset`, auch bei leerem Puffer: `oldest = h.seq+1`, wer genau auf `h.seq` steht, bleibt „known“ mit leerem Backlog.
  - `Forget` wird aufgerufen:
    - beim Bearbeiten,
    - beim Löschen (nur bei `changed`),
    - beim Erase (nach dem Commit, vor dem Publish der Platzhalter: `author` nil, `body` leer, Mitgliederlisten ohne die Person),
    - nach der Löschfrist, wenn Nachrichten oder Gespräche gelöscht wurden. Das gilt auch bei einem Fehler mitten im Lauf, denn `Purge` gibt die Teilzählung zurück.
  - Alle `Publish`- und `Forget`-Aufrufe laufen in `InOrder` (per grep geprüft).
  - Meine Probe aus Runde 1 ist jetzt `TestForget`: „SECRET-BODY“ und „alice-subject“ kommen ab `<boot>.0` nicht mehr, sondern `reset`. Dazu kommen `TestReplayAfterEditAndDelete` über die HTTP-API und der Erase-Replay in `vos_test` (ab `<boot>.0`/`<boot>.3` nur `reset`, weder Text noch Subject). Alle sind grün.
  - Das kurze Fenster zwischen Commit und `Forget` (in derselben `InOrder`-Sektion, bei der Löschfrist nach dem ganzen Lauf) und die bis zu 64 noch nicht ausgelieferten Ereignisse in Live-Warteschlangen betreffen nur Mitglieder, die den Inhalt rechtmäßig erhalten haben. Das ist vertretbar.
- **Runde-1-Befund 2 (Puffer nur nach Anzahl) – behoben.**
  - `keep` verwirft die ältesten Ereignisse, bis Anzahl ≤ 1024 und Bytes ≤ 8 MiB sind. Ein einzelnes übergroßes Ereignis wird sofort verworfen, danach kommt `reset`.
  - `measure` zählt Daten, Typ, Empfänger samt String-Header und 128 B Verwaltung.
  - Probe mit 1000 Mitgliedern: Der Puffer bleibt bei 8,29 MB ≤ 8 MiB. `TestBufferBytes` begrenzt zusätzlich den Heap-Zuwachs. Der Rest über hängende Streams steht unter Befund 2.
- **InOrder statt Mutex über der Antwort:** Alle 9 schreibenden Handler schreiben die Antwort außerhalb der Sperre (`TestStuckClientDoesNotBlockWrites` je Route grün). Innerhalb laufen nur Store-Aufruf und Publish, `Publish` schreibt nicht in Sockets (nicht blockierendes `select`). Auch Erase läuft in `InOrder`; die Wartezeit ist durch den Checkpoint (≤ 200 ms) begrenzt. Es gibt keine Lock-Umkehr: `order` wird immer vor `mu` genommen, `mu` nie über `InOrder`.
- **Forget als Auslöser für `reset`:** Jedes Konto kann durch Bearbeiten Resets erzwingen. Zusätzliche Last entsteht höchstens durch ein Neuladen je Client und 25-s-Zyklus. Das ist schwächer als die ohnehin mögliche Ausschöpfung der Ingress-Grenze von 20/s, also keine neue Fähigkeit.
- **Gespräch weg, weil das letzte Mitglied austritt:** kein `Forget`. Abspielbar bleiben nur Ereignisse für frühere Empfänger, die den Inhalt schon hatten; ein Löschbegehren einer Person gibt es dabei nicht.
- **Export (Art. 15):**
  - `last_read_message_id` je Mitgliedschaft und `sessions` mit `created_at`/`expires_at`, ohne `token_hash`.
  - Parametrisierte Abfrage nur nach dem eigenen Subject, in derselben Read-only-Transaktion.
  - `NewExport()` liefert für ungültige Subjects leere Listen, ohne DB-Zugriff.
- **Erase und Sitzungen:** Alle Sitzungen der Person sind sofort ungültig (`main_test`: zwei Browser bekommen 401, bob weiter 200).
- **README:** Das Secret wird mit `(umask 077; …)` geschrieben (Runde-1-Befund 4 behoben). Die Abmeldung bleibt wie vereinbart für Teil 2.
- **Logs:** Keine neuen Log-Ausgaben mit Subjects oder Texten. „erase failed“ loggt nur den Fehler, und der enthält keine Werte.
- **Lieferkette:** `go.mod`/`go.sum` unverändert, keine neue Abhängigkeit.
- **Tests:** `./scripts/go-run go test -count=1 ./modules/chat/...` in der Scratch-Kopie von 068cbf8 ist grün.

Urteil: OK
