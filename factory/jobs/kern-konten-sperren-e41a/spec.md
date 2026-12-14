# Kern: Konten sperren und löschen – beim Austritt, bei Löschung des Mitglieds und durch die Administration (#42)

## Ziel
Heute behält das Konto eines ausgetretenen oder gelöschten Mitglieds Anmeldung und Rollen (docs/mitglieder.md), und die Administration kann ein Konto weder sperren noch löschen. Das verhindert den Einsatz mit echten Mitgliedern. Danach gilt: Ab dem Austrittstag ist das Konto des Mitglieds gesperrt, bei der Löschung des Mitglieds wird es gelöscht, und die Administration kann Konten sperren, entsperren und löschen. Die Rollen werden dabei mit Eintrag im Prüfprotokoll entzogen.

## Umfang
**Entscheidungen (Annahmen dieses Jobs):**
- **Gesperrt** heißt: `disabled_at` ist gesetzt **oder** das Mitglied ist ausgetreten (`left_on <= heute`, Regel wie `auth.hasLeft`). Bei gesperrten Konten lehnen Sitzungsprüfung, Anmeldung und Wiederherstellung ab. Das wirkt sofort, auch bevor der tägliche Lauf etwas aufräumt (fail closed).
- **Sperren** (dauerhaft): zuerst `RemovePrincipal` (eigene Transaktion in roles, Einträge `role.unassign`), danach in **einer** auth-Transaktion `disabled_at`/`disabled_reason` setzen, alle Sitzungen und Wiederherstellungs-Tokens des Kontos löschen und `auth.account_disable` protokollieren. Passkeys und TOTP bleiben, damit Entsperren ohne neue Einladung geht. Scheitert Schritt 2, hat das Konto keine Rollen mehr und damit kein Recht (fail closed): Antwort 500, ein erneuter Aufruf ist idempotent. `ErrLastAdmin` aus Schritt 1 ändert nichts und ergibt 409.
- **Löschen**: wie Sperren, dann `DELETE FROM accounts` (per Kaskade gehen Passkeys, TOTP, Sitzungen und Tokens mit), `auth.account_delete`, danach nach bestem Bemühen `wal_checkpoint(TRUNCATE)` (store/doc.go). Der Trigger `accounts_no_delete_with_roles` erzwingt die Reihenfolge.
- **Austritt**: Ab dem Austrittstag ist das Konto sofort gesperrt (Sitzungsprüfung). Der tägliche Lauf macht das dauerhaft: Er setzt den Grund `member_left` und entzieht die Rollen über den Akteur `system/auth`. Ein Austritt mit einem Datum in der Zukunft sperrt ab diesem Tag.
- **Löschung des Mitglieds** (Frist, später auch auf Antrag): Der Trigger in 0009 markiert das Konto in derselben Transaktion als `member_erased` und gesperrt, bevor `ON DELETE SET NULL` die Verknüpfung leert. Der Lauf löscht es direkt danach (Reihenfolge der Jobs in `purgeJobs`: members, dann accounts).
- **Letzter Admin**: Ein Austritt wird mit `409 last_admin` verweigert, solange das Konto des Mitglieds das letzte **nutzbare** Admin-Konto ist, unabhängig vom Datum (sonst würde ein Austritt mit Datum in der Zukunft den Admin später aussperren). Die Meldung sagt, dass zuerst einem anderen Konto die Rolle Administration gegeben werden muss. Bei einem Wettlauf greift fail closed: Das Konto ist trotzdem gesperrt, `adminMissing` zählt nur nutzbare Konten, also warnt der Kern beim Start, und `vos-core recover` macht ein anderes Konto zum Admin.
- **Eigenes Konto** lässt sich weder sperren noch löschen (`409 self`). So kann sich niemand per Fehlklick selbst aussperren. Das Löschen des eigenen Kontos (Art. 17) bekommt einen eigenen Ablauf (Später). Vorbild Home Assistant.
- **Recht `core.accounts.manage`** (neu in `access.CoreRights`, Admin hat es implizit) zum Sperren, Entsperren und Löschen. Zusätzlich gelten die Eskalationsregeln von `RemovePrincipal`: Wer die Rollen des Kontos nicht entziehen darf, bekommt 403, und es ändert sich nichts (z. B. ein Nicht-Admin gegenüber einem Admin-Konto). Jede Aktion braucht eine frische Bestätigung (`ReauthWindow`, wie beim Einladen).

**Dateien:**
- `core/internal/store/migrations/0009_account_disable.sql`: `accounts.disabled_at TEXT` (RFC 3339 UTC, NULL = aktiv), `accounts.disabled_reason TEXT` CHECK in (`admin`,`member_left`,`member_erased`), beide NULL oder beide gesetzt (CHECK oder Trigger). Trigger:
  - `role_assignments_need_enabled_account`: BEFORE INSERT, verweigert Rollen für gesperrte Konten (deckt REPLACE ab).
  - `members_erase_disables_account`: BEFORE DELETE ON members.
  - `members_no_replace` und `accounts_no_replace`: BEFORE INSERT bei schon vorhandener id, damit REPLACE weder die Markierung umgeht noch eine Sperre still aufhebt.
  - Kommentare nach der Konvention.
- `core/internal/auth`:
  - `Account`/`ListAccounts` bekommen `DisabledAt`, `DisabledReason` und das berechnete `Disabled`.
  - `session()` filtert per JOIN auf accounts und members.
  - `LoginFinish` lehnt gesperrte Konten **nach** erfolgreicher Prüfung des Passkeys mit `403 account_disabled` ab (die Person hat den Besitz bewiesen, das verrät nichts); protokolliert wird `auth.login_failed reason=account_disabled`.
  - Wiederherstellung: Ausstellen und Einlösen verweigern gesperrte Konten.
  - Neu `DisableAccount`, `EnableAccount` und `DeleteAccount(ctx, sess, id)` mit frischer Bestätigung sowie `SweepAccounts(ctx)` für den Lauf.
  - `Options.RemoveRoles func(ctx, by audit.Actor, accountID) error`: ohne Hook verweigern Sperren und Löschen (fail closed). Dazu `ErrLastAdmin`, `ErrSelf` und `ErrMemberLeft` (vorhanden).
- `http_accounts.go`:
  - `POST /api/v1/accounts/{id}/disable` → 200 mit dem Konto, `POST …/{id}/enable` → 200, `DELETE …/{id}` → 204.
  - Fehler: `403 reauth_required|forbidden`, `404 not_found`, `409 self|last_admin|member_left` (Letzteres beim Entsperren eines ausgetretenen Mitglieds).
  - Rechtswahl vor dem Parsen: Pfade unter `/invites` → `core.accounts.invite`, andere schreibende Aufrufe → `core.accounts.manage`.
  - `GET` liefert zusätzlich (additiv) je Konto `status` (`active|disabled`), `disabled_at` und `disabled_reason` sowie oben `may_manage` (Authorize auf manage).
- `core/internal/members`: `ErrLastAdmin` und ein optionaler `LeaveGuard func(ctx, memberID) error`, den `Leave` vor seiner Transaktion fragt; Fehler des Guards verwerfen den Austritt. HTTP: `409 last_admin`.
- `core/cmd/vos-core/main.go`:
  - `RemoveRoles` verdrahten (übersetzt `roles.ErrLastAdmin` und `access.ErrForbidden`).
  - `LeaveGuard` verdrahten.
  - `adminMissing` zählt nur nutzbare Konten.
  - Job „accounts“ nach „members“ in `purgeJobs`.
  - `recover` lehnt gesperrte Konten mit einer klaren Meldung ab und zeigt in der Kontenliste den Status.
- Oberfläche:
  - neu `web/app/src/components/account-actions.tsx`: Status-Chip „gesperrt“ mit Grund, Schaltflächen und Rückfragen.
  - `lib/accounts.ts`: Felder und Aufrufe.
  - `accounts.tsx`: nur einhängen.
  - `sign-in.tsx`: Meldung bei `account_disabled`.
  - `member-edit.tsx`: Meldung bei `409 last_admin`.
  - i18n unter `accounts.manage.*` (de + en).
- Doku:
  - `docs/mitglieder.md`: Abschnitte Konto/Einladung und API-Fehler.
  - `docs/datenschutz/anmeldung.md`: Speicherdauer, Löschung, API.
  - `docs/datenschutz/pruefprotokoll.md`: neue Aktionen.
  - `docs/rollen.md`: neue Zeile in der Rechtetabelle. Der Rollen-Job fügt dort einen eigenen Abschnitt an.
- **Schnittstelle zu web-rollen-verwalten-094c:**
  - Das Recht `core.accounts.manage` erscheint dort zunächst als Kennung.
  - Eine Rolle für ein gesperrtes Konto zu vergeben scheitert am Trigger (roles antwortet heute 500). `account-roles.tsx` sollte bei `status=disabled` deshalb kein „Vergeben“ anbieten.

## Nicht im Umfang
- Änderungen am Paket roles.
- Das eigene Konto löschen.
- Mitglied auf Antrag sofort löschen.
- Ein Ereignis `account.disabled` für Module/OIDC.
- CLI-Befehle `vos account …`.
- Rollen beim Entsperren wiederherstellen (bewusst nicht: Die Administration vergibt sie neu).

## Akzeptanzkriterien
1. Store-Test: 0009 läuft auf einer leeren und auf einer befüllten Datenbank (0008). Eine Rolle für ein gesperrtes Konto wird abgelehnt, auch per REPLACE. `REPLACE INTO members` und `REPLACE INTO accounts` mit vorhandener id werden abgelehnt. `DELETE FROM members` markiert das Konto als `member_erased` und gesperrt, und `member_id` ist NULL.
2. Admin sperrt ein fremdes Konto: 200. Danach sind Sitzungen und Wiederherstellungs-Tokens des Kontos weg, Rollen hat es keine mehr. Im Protokoll stehen je Rolle `role.unassign` und `auth.account_disable reason=admin` (Akteur `user/<admin>`). Das alte Cookie bekommt auf `/api/v1/members` 401, und `/api/v1/auth/status` meldet „nicht angemeldet“.
3. Ohne frische Bestätigung kommt `403 reauth_required`. Ohne `core.accounts.manage` kommt `403 forbidden`. Für das eigene Konto kommt `409 self`, für ein unbekanntes `404`. In keinem dieser Fälle ändert sich etwas (tabellengetriebener HTTP-Test, auch für enable und delete).
4. Ein Nicht-Admin mit `core.accounts.manage` und `core.roles.write` will ein Admin-Konto sperren: 403, Rollen und Status bleiben unverändert.
5. Anmeldung mit dem Passkey eines gesperrten Kontos: `403 account_disabled`, keine Sitzung, Protokoll `auth.login_failed reason=account_disabled`. Die Oberfläche zeigt den Hinweis aus i18n (vitest).
6. Entsperren: 200, Anmeldung wieder möglich, ohne Rollen, Protokoll `auth.account_enable`. Entsperren bei ausgetretenem Mitglied ergibt `409 member_left`.
7. Löschen: 204. Konto, Passkeys, TOTP, Sitzungen und Tokens sind weg, `auth.account_delete reason=admin` steht im Protokoll, und das Mitglied lässt sich danach wieder einladen.
8. Austritt mit Datum heute: Die laufende Sitzung des Kontos bekommt sofort 401. Nach `SweepAccounts` gilt `disabled_reason=member_left`, die Rollen sind entzogen (Akteur `system/auth`) und die Sitzungen gelöscht. Austritt in der Zukunft: Die Sitzung gilt bis zum Vortag und wird ab dem Austrittstag abgelehnt (Test mit eingesetzter Uhr).
9. Austritt eines Mitglieds, dessen Konto das letzte nutzbare Admin-Konto ist: `409 last_admin` für jedes Datum, nichts gespeichert, kein Protokolleintrag. Mit einem zweiten Admin-Konto gibt es 200 (Verdrahtungstest in `wiring_test.go`).
10. Der Löschlauf erfasst ein Mitglied mit Konto: Im selben Durchlauf von `purgeJobs` wird das Konto gelöscht, Protokoll `auth.account_delete reason=member_erased`. Logs enthalten nur Anzahlen und bei Fehlern die pseudonyme Konto-ID, keine Namen.
11. `vos-core recover` verweigert ein gesperrtes Konto (Exit 1, Hinweis auf stderr). Ein Link, der vor der Sperre ausgestellt wurde, ergibt beim Einlösen `401 invalid_token`. `adminMissing` ist wahr, wenn das einzige Admin-Konto gesperrt ist oder sein Mitglied ausgetreten ist.
12. `GET /api/v1/accounts` enthält `status`, `disabled_at`, `disabled_reason` und `may_manage`. Die bestehenden Felder sind unverändert.
13. vitest für `account-actions.tsx`:
    - Status-Chip mit Grund.
    - Sperren/Entsperren/Löschen je nach Zustand.
    - Keine Aktionen beim eigenen Konto und bei `may_manage=false`.
    - Rückfrage vor jeder Aktion.
    - `403 reauth_required` öffnet die Bestätigung und wiederholt einmal.
    - Meldungen für `self`, `last_admin`, `member_left`, `forbidden` und `404` (lädt die Liste neu).
    - Alle Texte in de und en (bestehender i18n-Test), keine festen Farben.
14. `./scripts/check` ist grün. `git diff --stat main -- core/internal/roles` ist leer.

## Sicherheit & Datenschutz
- Fail closed an jeder Stelle: Die Sitzungsprüfung entscheidet allein anhand der Datenbank. Wenn eine Bereinigung fehlschlägt, bleibt das Konto gesperrt beziehungsweise ohne Rollen. Rollen entzieht immer `RemovePrincipal` mit Protokolleintrag, nie eine Kaskade.
- Protokolleinträge nennen nur pseudonyme Konto-IDs (Ziel `principal/<id>`) und den Grund, nie Namen. Nach der Löschung des Kontos sind sie praktisch anonym und folgen der Frist des Prüfprotokolls.
- Neue Datenarten: Sperrzeitpunkt und Grund, Zweck Zugangskontrolle, gespeichert bis zur Löschung des Kontos. Ein gesperrtes Konto (Anzeigename, öffentliche Passkey-Schlüssel) wird spätestens mit dem Mitglied gelöscht (`member_retention_years`).
- Modulgrenzen: members importiert weder auth noch roles. auth liest von members nur `id` und `left_on` (wie bei den Einladungen), roles bleibt unverändert, `main.go` verdrahtet alles.
- `core.accounts.manage` steht in `docs/rollen.md` als „nur für die Administration empfohlen“, weil es anderen den Zugang nimmt.

## Bedienung
Kein Assistent, es sind Einzelaktionen. Jede Aktion fragt im `Dialog` nach, Standardfokus auf „Abbrechen“. Die Rückfrage nennt die Folgen:
- Sperren: sofort überall abgemeldet, alle Rollen entzogen, beim Entsperren nicht zurück.
- Löschen: endgültig; das Mitglied kann neu eingeladen werden.

Danach eine Meldung über `aria-live`. Die Bestätigung läuft über `useReauth`. Die Aktionen sind per Tastatur bedienbar und haben `aria-label` mit dem Anzeigenamen. Das Layout nutzt Material-3-Tokens.

## Vorbild
Home Assistant, Benutzerverwaltung: Schalter „aktiv“ statt Löschen als erste Wahl; das eigene Konto und das des Owners lassen sich nicht deaktivieren oder löschen. Wir übernehmen „Sperren vor Löschen“ und den Selbstschutz. Beim Entsperren gibt es bei uns zusätzlich keine Rollen zurück.

## Später
- Eigenes Konto löschen (Art. 17).
- Mitglied auf Antrag sofort löschen (nutzt den Trigger aus 0009).
- Ereignis `member.left`, damit die Rollen sofort statt im täglichen Lauf entzogen werden.
- roles meldet bei gesperrtem Konto `409 account_disabled` statt 500.
- Bezeichnung `roles.right.core_accounts_manage`.
- `vos account disable|enable|delete` in der CLI.
- `vos-core recover --enable`.
- Sitzungen in Modulen beenden (OIDC-Logout), sobald OIDC da ist.

## Offene Fragen
1. **Konto beim Austritt sperren oder sofort löschen?** Gebaut wird mit dem Vorschlag: sperren und erst mit dem Mitglied löschen. So lässt sich ein versehentlich eingetragener Austritt ohne neue Einladung korrigieren, und es bleiben wenige Daten (Anzeigename, öffentliche Schlüssel) mit derselben Frist wie das Mitglied. Alternative für mehr Datensparsamkeit: Löschen 30 Tage nach dem Austrittstag im täglichen Lauf. Das wäre eine Zeile in `SweepAccounts` plus Doku.
