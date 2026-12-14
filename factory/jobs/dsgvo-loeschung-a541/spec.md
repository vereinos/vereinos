# DSGVO-Löschung über Kern und Module (Teil a: automatisch, Warteschlange, Protokoll)

## Ziel
Wird ein Konto endgültig gelöscht (durch die Administration oder weil die Löschfrist des Mitglieds abgelaufen ist), bleiben heute seine Daten in den Modulen liegen: Der Kern ruft `/vos/erase` nie auf, und weil `sub` paarweise aus der Konto-ID entsteht, kann danach niemand mehr an diese Daten heran. Danach ruft der Kern `/vos/erase` bei allen installierten Modulen selbst auf, wiederholt das zuverlässig auch über Neustarts hinweg, protokolliert das Ergebnis je Modul und zeigt Admins, wenn eine Löschung hängt. Gelöscht gilt im Kern erst nach einem vollständigen WAL-Checkpoint.

## Umfang
- **Auslöser (Annahme):** jedes endgültige Löschen einer Zeile in `accounts`: `auth.DeleteAccount` (Administration) und `deleteErased` in `auth.PurgeExpired` (Konto eines Mitglieds, das nach Ablauf der Frist gelöscht wurde). Dazu kommt `members.PurgeExpired` (Mitglied gelöscht): Dort gibt es nur den Teil `core`, denn Module kennen nur Konten. Der Austritt allein löst nichts aus, erst die Löschung nach der Frist.
- **Neues Paket `core/internal/erasure`:**
  - `EnqueueTx(ctx, tx, target{type: account|member, id}, reason)` läuft **in derselben Transaktion** wie das Löschen (neuer Hook `auth.SetBeforeAccountDelete(func(ctx, tx, accountID, reason) error)` nach dem Muster von `members.SetBeforeErase`; für Mitglieder wird `eraseHooks` in `core/cmd/vos-core/inbox_wiring.go` ergänzt). Scheitert das Einreihen, wird nichts gelöscht.
  - Je Löschung entsteht ein Teil `core` und bei Konten zusätzlich ein Teil je Modul mit Route (`ingress.List`, gelesen in der Transaktion). Für jedes Modul wird das paarweise Subject `oidc.Subject(moduleID, accountID)` gespeichert, die Konto-ID nicht. Später installierte Module bekommen nichts, denn ein gelöschtes Konto kann sich dort nicht mehr anmelden.
  - **Worker:** eine Goroutine, startet mit dem Kern, wird nach jedem Commit sofort angestoßen und läuft sonst jede Minute. Sie arbeitet fällige Teile nacheinander ab (höchstens 50 je Lauf).
    - Teil `core`: `store.Checkpoint`.
    - Teil Modul: `POST /vos/erase?subject=…` über modcall. Erfolg heißt `200` mit gültigem `vos-erase.v1` (`vosconform.Validate`) und `module` gleich der Modul-ID. Alles andere ist ein Fehlversuch: `401`, sonstige Status, Zeitüberschreitung, ungültige Antwort, mehr als 64 KiB.
    - **Wiederholung:** Pause ab 1 min, jedes Mal verdoppelt, höchstens 6 h. Es gibt kein Aufgeben, solange das Modul eine Route hat. Nach einem Fehlversuch werden weitere Teile desselben Moduls im selben Lauf übersprungen (Circuit-Breaker).
    - Fehlt die Route des Moduls (inzwischen entfernt), ist der Teil `removed` und wird abgeschlossen.
    - Ein erledigter Teil wird sofort gelöscht, mit Subject. Danach folgt ein Checkpoint, wenn nichts mehr offen ist.
  - Fehlercodes im Speicher sind nur Klassen: `unreachable`, `timeout`, `status_4xx`, `status_5xx`, `invalid_response`, für `core` `checkpoint_busy`.
- **Migration `core/internal/store/migrations/0028_erasure.sql`** (STRICT, Zeiten als RFC 3339):
  - `erasures(id, target_type, target_id, reason, created_at)`
  - `erasure_parts(erasure_id, part, subject NULL, attempts, next_attempt_at, last_error NULL, first_failed_at NULL, PRIMARY KEY(erasure_id, part))`, wobei `part` = `core` oder die Modul-ID
  - Eine `erasures`-Zeile ohne Teile wird gelöscht.
- **`store.Checkpoint(ctx) error`** in `core/internal/store`: `PRAGMA wal_checkpoint(TRUNCATE)`, bei `busy≠0` kommt `ErrCheckpointBusy`. Die bestehenden Checkpoints in `members.PurgeExpired` und `auth.checkpoint` entfallen dort; das übernimmt der Teil `core` des Workers. Bei `busy≠0` bleibt der Teil `core` offen und wird mit Pause wiederholt. Für diese Löschungen gilt also: `busy≠0` = Löschung gescheitert. Die anderen Aufrufer (audit, inbox, external) nutzen den Helfer, ihr Verhalten bleibt.
- **modcall nur ergänzen:** `Erase(ctx, module, upstream, subject) (*Response, error)`, dazu Konstanten `ErasePath`, `MaxEraseBody = 64 << 10`. Das Subject wird mit `url.QueryEscape` eingesetzt. `Do` bleibt unverändert.
- **Protokoll (audit):** Einträge mit Ziel `account` bzw. `member` und dessen ID, Akteur `system/erasure`:
  - `erasure.start`: `reason`, `modules=<Anzahl>`
  - `erasure.part`: `part=<id>`, `result=erased|failed|removed`, bei Modulen `retained=<ids, kommagetrennt>`. `failed` wird nur beim ersten Fehlversuch eines Teils geschrieben, mit `error=<Klasse>`, nicht bei jeder Wiederholung.
  - `erasure.done`, sobald alle Teile abgeschlossen sind.
- **Hinweis für Admins:** Schreibtisch-Quelle `core.erasure` (Abschnitt `new`), nur für Konten mit `core.accounts.manage`. Ein Eintrag erscheint, sobald ein Teil seit mehr als 1 h offen ist und mindestens einmal gescheitert ist. Titel und Text de/en mit Anzahl der Löschungen und Modul-IDs, Link auf `/verwaltung/module` (`MODULES_PATH`).
- **Oberfläche:** Die Rückfrage „Konto löschen“ unter Konten (`ACCOUNTS_PATH`) bekommt einen Satz (i18n de/en): Daten des Kontos in den Modulen werden mitgelöscht, außer was gesetzlich aufbewahrt werden muss.
- **Doku:** neu `docs/datenschutz/loeschung.md` (Ablauf, Wiederholung, Protokoll, Grenzen). `docs/mitglieder.md` (Abschnitt „Wie wird gelöscht?“, Liste „Noch nicht enthalten“) und `docs/datenschutz/anmeldung.md` werden angepasst.

## Nicht im Umfang
- Sofortiges Löschen eines Mitglieds auf Antrag (Art. 17) vor Ablauf der Frist, also Endpunkt, CLI und Oberfläche. Das ist Teil b.
- Eine Seite mit dem Löschprotokoll, ein Knopf „Jetzt erneut versuchen“, CLI `vos erasures`.
- Daten im Browser (Offline-Warteschlange der Imkerei), Backups (eigene Frist, docs/backup.md).
- Änderungen an Modulen: Imkerei und Chat erfüllen `vos-erase.v1` bereits.

## Akzeptanzkriterien
1. `DeleteAccount` eines Kontos bei zwei Modulen mit Route (httptest): Beide bekommen genau einen `POST /vos/erase?subject=<paarweises Subject>` mit gültigem Aufruf-Token (`modcall.Verify`). Danach sind `erasure_parts` und `erasures` leer, und es gibt die Einträge `erasure.start`, zwei `erasure.part result=erased` (bei einem Modul mit `retained=medicine_record_holds`) sowie `erasure.done`.
2. Scheitert das Einreihen im Hook (Test-Fehler), bleibt das Konto bestehen, und es gibt weder `account.delete` noch `erasure.*`.
3. Antwortet ein Modul mit `500`, Zeitüberschreitung oder ungültigem JSON (Feld zu viel, falsches `module`, mehr als 64 KiB), bleibt der Teil offen: `attempts` erhöht, `next_attempt_at` rückt um 1, 2, 4 … min vor (gedeckelt bei 6 h, Test mit fester Uhr). Es gibt genau einen Eintrag `result=failed`. Das andere Modul wird trotzdem erledigt.
4. **Neustart-fest:** Kern mit offenem Teil schließen, neu öffnen (gleiche Datei), Modul jetzt erreichbar: Der Worker erledigt den Teil ohne neuen Auslöser.
5. Modul-Route nach dem Einreihen entfernt: Der Teil endet mit `result=removed` und es gibt keinen Aufruf.
6. `auth.PurgeExpired` löscht das gesperrte Konto eines gelöschten Mitglieds und reiht es mit `reason=member_erased` ein. `members.PurgeExpired` reiht für jedes gelöschte Mitglied eine Löschung nur mit Teil `core` ein.
7. **Checkpoint:** Ein Test hält einen Lesezugriff offen, sodass `busy≠0` gilt. Dann bleibt der Teil `core` offen, und es gibt `erasure.part part=core result=failed error=checkpoint_busy`. Nach Freigabe gilt `result=erased`. `store.Checkpoint` liefert bei `busy≠0` `ErrCheckpointBusy` (Tabellentest).
8. Weder Logs noch Fehler noch Audit enthalten Subject, Namen oder den Request-Target. Ein Test durchsucht dazu die Log-Ausgabe und die Audit-Details nach dem Subject.
9. Schreibtisch: Bei einem Teil, der seit mehr als 1 h offen ist und `attempts ≥ 1` hat, liefert `core.erasure` einen Eintrag für ein Konto mit `core.accounts.manage`. Für ein Konto ohne dieses Recht und ohne solche Teile liefert die Quelle nichts.
10. Oberfläche: vitest prüft den neuen Satz in der Rückfrage. Schlüssel gibt es in `de.json` und `en.json` (bestehender i18n-Test).
11. `./scripts/check` ist grün, die Migration 0028 wird angewendet, `go test -race ./core/internal/erasure/...` ist grün.

## Sicherheit & Datenschutz
- Das Subject (paarweises Pseudonym) liegt nur so lange in `erasure_parts`, bis der Teil erledigt ist. Danach werden die Zeilen gelöscht (`secure_delete`, Checkpoint). Konto-IDs stehen nur im Prüfprotokoll, wie heute bei `account.delete` (Frist des Prüfprotokolls).
- Modulaufrufe laufen nur über modcall (Aufruf-Token, Zeitlimits, keine Weiterleitungen, kein Proxy), nie mit Cookies. Ein Modul kann den Kern weder blockieren noch zum Absturz bringen: Es gibt einen einzigen Worker, Zeitlimit 30 s, einen Circuit-Breaker je Modul, und eine Panik im Worker wird abgefangen und geloggt.
- Die Modulgrenze bleibt: Der Kern liest keine Modul-Datenbank, Löschung nur über `/vos/erase`. `retained` wird nur als IDs aus `/vos/records` protokolliert.
- Den Hinweis sehen nur Konten mit `core.accounts.manage`. Er nennt Modul-IDs und Anzahlen, keine Personen.
- `erasure.*` kommt in den Abschnitt Prüfprotokoll von `docs/datenschutz/loeschung.md`. Das Verarbeitungsverzeichnis des Kerns bekommt die Warteschlange: Zweck Löschnachweis/Durchsetzung, Frist bis zur Erledigung.

## Bedienung
Es gibt keinen Assistenten. Hinweis auf dem Schreibtisch und der Satz in der Rückfrage laufen über i18n (de + en, Backend-Text des Schreibtischs als `Text{de,en}`). Alle Farben kommen aus den `web/ui`-Tokens.

## Vorbild
- YunoHost `remove --purge`: Löschung läuft über einen festen Vertrag je Paket, ohne fremde Datenbanken.
- Home Assistant Supervisor: ein gestörtes Add-on hält den Rest nicht auf (Circuit-Breaker, „gestört“ statt Fehler).

## Später
- **Teil b, damit #24 vollständig ist:** sofortige Löschung eines Mitglieds auf Antrag (Art. 17) mit eigenem Recht oder `core.members.write` plus reauth, Regel für das letzte Admin-Konto, CLI `vos members erase`, Rückfrage in der Oberfläche. Sie nutzt `erasure.EnqueueTx` aus Teil a.
- Seite „Löschprotokoll“ je Person und Knopf „Jetzt erneut versuchen“. Ereignis `member.erased` für Module.
- Nach dem Restore eines Backups offene Löschungen seit dem Backup-Zeitpunkt nachholen.
