# DSGVO-Löschung Teil b: Löschen auf Antrag, Löschprotokoll, erneut versuchen, nach Restore nachholen (#24)

## Ziel
Verlangt ein Mitglied die Löschung (Art. 17), muss der Verein heute bis zum Ablauf der Frist warten oder nur das Konto löschen. Das Mitglied selbst bleibt dabei stehen. Danach löscht die Verwaltung Mitglied und Konto sofort über Kern und Module, nach Rückfrage und frischer Bestätigung. Admins sehen das Löschprotokoll, können hängende Teile neu anstoßen, und eine Wiederherstellung des Kerns holt Löschungen nach, die seit dem Backup geschehen sind.

## Umfang
- **Löschen auf Antrag (Kern):** `members.Service.EraseNow(ctx, by, id, reason)` mit Hook `SetBeforeEraseNow(func(ctx, tx, by, memberID, reason) error)`. Das Muster ist `SetBeforeErase`. Eine Transaktion löscht die Zeile, schreibt `member.erase` mit `reason=request` und Akteur `user/<konto>`. Mitglied aktiv oder ausgetreten, beides geht.
- **Verdrahtung in `core/cmd/vos-core`:** Der Hook ruft `auth.DeleteMemberAccountTx(ctx, tx, by, memberID, reason)` (neu), `inbox.MemberErasedTx` und `erasure.EnqueueTx(member, request)` auf. Hat das Mitglied ein Konto, prüft der Kern vorher wie bei `DeleteAccount` außerhalb der Transaktion: frische Sitzung, nicht das eigene Konto (`ErrSelf`), `MayRemove`, letztes Admin-Konto (`ErrLastAdmin`). Danach folgt `RemovePrincipal`. In der Transaktion wird dann das Konto mit `account.delete reason=request` gelöscht und `EnqueueTx(account, request)` aufgerufen. Scheitert etwas in der Transaktion, bleiben Mitglied und Konto bestehen.
- **API (`core/internal/members/http.go`), Recht `core.privacy.manage`:**
  - `GET /api/v1/members/{id}/erase-preview` liefert `{"account": bool, "modules": ["imkerei", …]}`. Die Modulliste kommt aus `erasure` (neue exportierte Funktion über `modulesWithDataTx`). Namen gibt die Vorschau nicht aus.
  - `POST /api/v1/members/{id}/erase` (ohne Body) liefert `200 {"erasure": "<id>"}`. Die Fehler: ohne frische Bestätigung `403 reauth_required`; `404`; `409 self` (eigenes Mitglied/Konto); `409 last_admin`; `403 forbidden` (Rollen des Kontos, die man nicht entziehen darf, Antwort wie beim Austritt).
- **CLI:** `vos members erase <id> --yes` in `core/cmd/vos/members.go`. Ohne `--yes` endet der Befehl mit Exit 2 und einem Hinweis, was gelöscht wird. Bei `reauth_required` fragt er den TOTP-Code ab wie `roles assign`. Ausgabe: „erasure queued“. Die Hilfe in `main.go` wird ergänzt.
- **Löschprotokoll-API (`core/internal/erasure/http.go`), Recht `core.accounts.manage`** (wie der Hinweis aus Teil a):
  - `GET /api/v1/erasures?before=<seq>&limit=50` liefert `open` und `history`. `open` enthält je Löschung `id`, `target_type`, `target_id`, `reason`, `created_at` und je Teil `part`, `state` (`due|failing|waiting`), `attempts`, `last_error`, `next_attempt_at`. `history` sind die Audit-Einträge `erasure.*` über `audit.List` mit Filter, neueste zuerst, nur Aktion, Zeit, Ziel und Details. Das Subject gibt die API nie aus.
  - `POST /api/v1/erasures/retry` setzt `next_attempt_at=now` für alle offenen Teile von Modulen mit Route und für `core`. Die Pause nach dem nächsten Fehlversuch wächst weiter. Danach folgen `Kick()` und `200 {"parts": n}`. Audit `erasure.retry` mit Akteur `user/<konto>` und `parts=n`. Ein zweiter Aufruf innerhalb von 60 s liefert `429 too_soon`. Eine frische Bestätigung ist nicht nötig, denn der Aufruf löscht nichts Neues.
- **Nach Restore nachholen:** Migration `0029_erasure_replays.sql` mit `erasure_replays(target_type, target_id, deleted_at, PRIMARY KEY(target_type, target_id))`, STRICT.
  - `vos-core backup restore` öffnet nach Schritt 4 die alte `before-restore-<zeit>/core.db` nur lesend, falls es sie gibt. Daraus übernimmt es alle Einträge `member.erase` und `account.delete` mit `at` > `created_at` des Backups in die Tabelle, schreibt `erasure.replay_queued count=N` (Ziel `backup/<datei>`) und gibt die Zahl aus.
  - Der Kern arbeitet die Tabelle beim Start ab, vor dem ersten Lauf des Workers, mit Akteur `system/erasure` und `reason=restore`:
    - Mitglied vorhanden: `EraseNow` samt Konto.
    - Konto vorhanden: Löschen wie `deleteErased`, Hook reiht ein.
    - Konto nicht mehr vorhanden: nur `EnqueueTx(account, restore)`, damit die Module löschen.
    - Mitglied nicht mehr vorhanden: nichts.
  - Ist das Konto das letzte mit `admin`, bleibt die Zeile stehen. Es gibt ein Log ohne ID und beim nächsten Start einen neuen Versuch. Eine erledigte Zeile wird gelöscht.
- **Oberfläche (`web/app`):**
  - Neuer Abschnitt „Löschen auf Antrag“ auf `member-edit.tsx`, nur mit `core.privacy.manage`, als eigene Komponente `components/member-erase-section.tsx`. Die Rückfrage nutzt die Daten aus `erase-preview`. Sie nennt, was gelöscht wird (Mitglied, Konto, Daten in den genannten Modulen), was bleibt (gesetzlich Aufzubewahrendes in Modulen, z. B. das Bestandsbuch der Imkerei, gemeldet als `retained`, später sichtbar im Protokoll; Prüfprotokoll-Einträge ohne Namen) und dass die Löschung endgültig ist. „Abbrechen“ hat den Fokus. Danach folgt `useReauth`, nach Erfolg geht es zur Mitgliederliste mit Meldung.
  - Neue Seite `pages/admin-erasures.tsx` unter `ERASURES_PATH = ${ADMIN_PATH}/loeschungen`, mit Eintrag in der Verwaltungs-Navigation (sichtbar mit `core.accounts.manage`). Sie zeigt die offenen Löschungen mit dem Zustand je Teil und den Verlauf mit `retained`-IDs. Darauf liegt der Knopf „Jetzt erneut versuchen“.
  - Der Schreibtisch-Hinweis `core.erasure` verlinkt künftig auf diese Seite.
- **Doku:** `docs/datenschutz/loeschung.md` bekommt Auslöser `request` und `restore`, die Einträge `erasure.retry` und `erasure.replay_queued`, die Grenzen werden aktualisiert und `erasure_replays` kommt ins Verzeichnis. Dazu kommen `docs/mitglieder.md` (API-Tabelle, Fehler, Abschnitt Löschen auf Antrag, „Noch nicht enthalten“), `docs/backup.md` (Kern-Restore holt nach) und eine Hilfe-Seite in `docs/hilfe/`, falls die Oberfläche dorthin verlinkt.

## Nicht im Umfang
- Kerndaten-Sammler und Auskunft (`core/internal/dataexport`): Das macht der parallele Job dsgvo-auskunft-b-681d. Dieser Job ändert dort nichts.
- Eine Vorschau je Modul, *welche* Daten bleiben: `/vos/records` kennzeichnet keine gesetzlichen Pflichten vorab, und dafür müsste sich der Vertrag ändern.
- Antrag durch das Mitglied selbst unter „Meine Daten“.
- Browserprüfung: Die Kern-Oberfläche hat keine, es genügt vitest.

## Akzeptanzkriterien
1. `POST …/erase` für ein Mitglied mit Konto und zwei Modulen (httptest): Mitglied und Konto sind weg. Es gibt `member.erase reason=request`, `account.delete reason=request` und zwei Löschungen (`member`, `account`). Beide Module bekommen `POST /vos/erase` mit dem paarweisen Subject.
2. Ohne frische Sitzung kommt `403 reauth_required`, ohne `core.privacy.manage` `403`, für das eigene Mitglied `409 self`, für das letzte Admin-Konto `409 last_admin` (Tabellentest). In allen Fällen bleiben die Daten unverändert und es entsteht kein Audit-Eintrag.
3. Scheitert `EnqueueTx` in der Transaktion (Test-Hook), bleiben Mitglied und Konto bestehen.
4. `erase-preview` nennt `account` und genau die Module aus `erasure_kept_modules` und der Ingress-Route.
5. CLI: `vos members erase <id>` ohne `--yes` endet mit Exit 2 und ohne Aufruf. Mit `--yes` und `reauth_required` folgt die TOTP-Abfrage, danach ein erneuter Versuch mit Exit 0 (Test wie `TestRolesAssignReauth`).
6. `GET /api/v1/erasures` liefert offene Teile mit `state` und den Verlauf `erasure.*`. Ein Test durchsucht die Antwort nach dem Subject und nach Namen und findet beides nicht.
7. `retry` setzt `next_attempt_at` fälliger Teile auf jetzt (feste Uhr), schreibt `erasure.retry` und weckt den Worker. Der zweite Aufruf innerhalb von 60 s liefert `429`. Teile von Modulen ohne Route bleiben unverändert.
8. Restore (`backup_test.go`): Backup anlegen, danach ein Mitglied und ein Konto löschen, Restore. Danach steht je eine Zeile in `erasure_replays`. Nach dem Start des Kerns sind beide wieder gelöscht (`reason=restore`) und die Tabelle ist leer. Fehlt `before-restore/core.db`, verläuft der Restore wie bisher.
9. vitest: Die Rückfrage zeigt Module und den Satz zu `retained`, „Abbrechen“ hat den Fokus, und erst nach dem Bestätigen kommen Reauth und der Aufruf. Ohne Recht fehlt der Abschnitt. Die Protokollseite rendert offene Teile und den Verlauf, der Knopf ruft `retry` auf und zeigt die Meldung bei `429`. Die Schlüssel sind in `de.json` und `en.json` (i18n-Test).
10. `./scripts/check` ist grün, die Migration 0029 wird angewendet.

## Sicherheit & Datenschutz
- Löschen auf Antrag ist endgültig. Deshalb gilt eigenes Recht `core.privacy.manage` (wie die Auskunft) plus frische Bestätigung, dazu die Regeln für eigenes Konto, letztes Admin-Konto und Rollenhierarchie wie bei `DeleteAccount`.
- Logs, Fehler und API-Antworten enthalten nie Namen oder Subjects. Das Protokoll zeigt nur Konto- bzw. Mitglieds-IDs, die auch im Prüfprotokoll stehen.
- `erasure_replays` enthält nur Art und ID und wird nach der Erledigung gelöscht. `before-restore/` bleibt wie bisher Aufgabe des Admins.
- Die Modulgrenze bleibt: Löschung nur über `/vos/erase`, und `retained` nur als IDs.

## Bedienung
Kein Assistent, aber eine Rückfrage mit „Abbrechen“ als Standard und danach Reauth. Alle Texte laufen über i18n (de + en), die Farben kommen aus den `web/ui`-Tokens.

## Vorbild
hitobito und OpenJVerein trennen Austritt und Löschung: Gelöscht wird erst auf ausdrückliche Bestätigung hin, mit Hinweis auf die Aufbewahrungspflicht. YunoHost `remove --purge` steht für das endgültige Löschen nach einer Sicherheitsabfrage.

## Später
- **Purge über `vos-supervisor remove --purge` an den Kern melden.** Das ist nicht klein: Der Supervisor müsste Purges dauerhaft vermerken und am Socket ausgeben, der Kern müsste sie abfragen. Bis dahin warten die Teile (der sichere Fall: Die Moduldaten sind weg, nur das Pseudonym bleibt im Kern). Der Hinweis und die neue Protokollseite zeigen das.
- **Restore eines Moduls** (`vos-supervisor backup restore`): Löschungen seit dem Backup des Moduls nachholen, z. B. `vos erasures replay --module <id> --since <zeit>` aus den `account.delete`-Einträgen. Heute ist das nur dokumentiert.
- Antrag auf Löschung durch das Mitglied selbst, Ereignis `member.erased` für Module, Vorschau „was bleibt“ je Modul.
- **#24 schließen:** Mit diesem Job sind Löschen auf Antrag, automatisches Löschen, Protokoll, Wiederholung und der Kern-Restore erledigt. #24 kann als erledigt gelten, wenn der Maintainer die beiden dokumentierten Grenzen (Purge über die CLI, Modul-Restore) als eigene Folge-Einträge akzeptiert. Sonst bleibt #24 offen bis zum Job „Modul-Restore: Löschungen nachholen“.
