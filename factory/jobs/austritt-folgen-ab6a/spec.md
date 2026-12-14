# Austritt zurücknehmen, recover-Hinweis, member_left_on

## Ziel
Ein eingetragener Austritt lässt sich heute nicht zurücknehmen: Wer sich beim Datum vertan hat oder eine Kündigung zurückzieht, bekommt keine Rolle mehr (`member_leaving`). Ohne Hinweis stellt `vos-core recover` außerdem einen Link aus, der beim Einlösen scheitert, wenn ohne Administration ein Konto mit Austrittsdatum `admin` werden soll. Die Konten-Seite merkt das Problem erst nach dem Absenden. Danach lässt sich ein künftiger Austritt geprüft zurücknehmen, `recover` erklärt den Fall, und die Oberfläche deaktiviert „Rolle vergeben“ schon vorher.

## Umfang
**Austritt zurücknehmen (Kern)**
- `members.Service.CancelLeave(ctx, by, id)` und `DELETE /api/v1/members/{id}/leave` (Recht `core.members.write`, wie alle schreibenden Mitglieder-Aufrufe; keine frische Bestätigung, so wie beim Eintragen). Antwort `200` mit dem Mitglied (`left_on: null`).
- Reihenfolge wie bei `Leave`: Akteur prüfen → ID-Format (`404`) → **derselbe Leave-Guard** (`s.leaveGuard`, gesetzt über `SetLeaveGuard`) → Transaktion: Mitglied lesen (`404`). Ohne Datum: keine Änderung, kein Eintrag, `200`. Bei `left_on <= heute` (Serverzeitzone, wie `Status`): neuer Fehler `ErrAlreadyLeft` → `409 {"error":"member_left"}`. Sonst `left_on = NULL`, `updated_at`, Prüfprotokoll `member.leave_cancel` (Ziel `member/<id>`, ohne Details, kein Datum).
- Annahme: Zurückgenommen wird nur ein **künftiger** Austritt. Ab dem Austrittstag ist das Konto endgültig gesperrt (`member_left`); den Austritt dann zurückzunehmen, ließe ein aktives Mitglied mit dauerhaft gesperrtem Konto zurück.
- Der Hook `afterLeave` läuft nicht. Wiring bleibt unverändert, `main.go` wird **nicht** angefasst, weil `CancelLeave` den vorhandenen Guard nutzt. Kommentare an `SetLeaveGuard`/`leaveGuard` (`leave.go`) nennen auch das Zurücknehmen.
- **Keine Migration:** Der Trigger aus 0026 lässt Rollen wieder zu, sobald `left_on` NULL ist. 0027 wird nicht reserviert.

**recover-Hinweis (Kern)**
- `auth.Account` bekommt `MemberLeftOn string` ("" ohne Datum). `ListAccounts` (`auth/recover.go`) füllt es ebenso wie `Accounts` (liest von `members` weiter nur `left_on`).
- `runRecover`: Ist `noAdmin` und hat das gewählte (aktive) Konto ein Austrittsdatum, endet der Befehl mit Exit-Code 1, **ohne** Link und ohne `auth.recover_issued`. Auf stderr steht nur die Konto-Kennung, kein Name und kein Datum, etwa: „account X belongs to a member with a leaving date, so it cannot become admin, and no account is admin now. Choose another account with --account <id>, or have someone with core.members.write undo the leaving first.“ Ist schon ein Konto `admin`, ändert sich nichts.
- `printAccounts`: STATUS `leaving` für aktive Konten mit Austrittsdatum.

**member_left_on (Kern + Oberfläche)**
- `adminAccountJSON.member_left_on`: `"JJJJ-MM-TT"` oder `null`, in jeder Konto-Antwort (Liste, `lock`, `unlock`), auch bei vergangenem Datum. Annahme: Konten mit Austritt, Sperren und Entsperren laden das Datum mit (z. B. `LEFT JOIN members` in der gemeinsamen Abfrage).
- `web/app/src/lib/accounts.ts`: `memberLeftOn: string | null`. In `components/account-roles.tsx` ist „Rolle vergeben“ bei aktiven Konten mit `memberLeftOn` `aria-disabled`. Darunter steht der Hinweis `roles.account.leaving` mit dem formatierten Datum (per `aria-describedby`). Chips und „Entziehen“ bleiben.
- `lib/members.ts`: `cancelLeave(id)`. `components/member-form.tsx` `LeaveSection` und `pages/member-edit.tsx`: Knopf „Austritt zurücknehmen“, nur wenn `leftOn` gesetzt und `status === 'active'`, mit Rückfrage.
- Doku: `docs/rollen.md`, `docs/mitglieder.md` (API, Prüfprotokoll, Fehler, „Noch nicht enthalten“), `docs/konfiguration.md` (Zugang wiederherstellen), `docs/datenschutz/anmeldung.md` (Feld `member_left_on`). Locale `de`/`en` nur ergänzen.

## Nicht im Umfang
Zurücknehmen eines Austritts, der schon wirksam ist. Änderungen an `RecoveredHook` in `main.go`. CLI `vos` für das Zurücknehmen. Entsperr-Dialog vorab an `memberLeftOn` anpassen. supervisor, backchannel, modules, modcall.

## Akzeptanzkriterien
1. members-Unit-Test (tabellengetrieben, `CancelLeave`): Ein künftiges Datum wird `""`, und genau ein Eintrag `member.leave_cancel` ohne Details entsteht. Ohne Datum: unverändert, kein Eintrag. Mit `heute` oder vergangenem Datum: `ErrAlreadyLeft`, unverändert, kein Eintrag. Ungültige oder unbekannte ID: `ErrNotFound`. Der Guard bekommt Akteur und Mitglieds-ID. Gibt er einen Fehler zurück, liefert `CancelLeave` diesen Fehler (`errors.Is`), ohne Änderung und ohne Eintrag. `afterLeave` läuft nie.
2. Handler-Test: `DELETE …/leave` → `200` mit `left_on: null`. Nur `core.members.read` → `403`. Guard `access.ErrForbidden` → `403 forbidden`. `ErrAlreadyLeft` → `409 member_left`. Unbekannt → `404`. Andere Guard-Fehler → `500 internal` ohne Interna.
3. Verdrahtungstest (`leave_wiring_test.go`, echte Dienste): Der Admin trägt für ein Mitglied mit `admin`-Konto einen künftigen Austritt ein. Ein Akteur mit nur `core.members.read/write` bekommt beim Zurücknehmen `403`, Datum und Protokoll bleiben unverändert. Der Admin bekommt `200`. Danach ergibt `PUT /api/v1/roles/{r}/principals/{konto}` `204` statt `400 member_leaving`. Ein Konto ohne Rollen: `core.members.write` genügt. Bei einem Austritt mit Datum heute: `409`, das Konto bleibt gesperrt.
4. auth-Test `GET /api/v1/accounts`: `member_left_on` ist `null` ohne Mitglied und ohne Datum und sonst das Datum (künftig wie vergangen). Antworten von `lock`/`unlock` tragen das Feld.
5. recover-Test (`core/cmd/vos-core`): Kein Konto hat `admin` und das gewählte Konto hat ein Austrittsdatum. Ergebnis: Exit-Code 1, stdout leer, stderr nennt die Konto-Kennung, aber nicht Anzeigename oder Datum. Es gibt kein Token in `recovery_tokens` und keinen `auth.recover_issued`. Mit vorhandenem Admin wird der Link wie bisher ausgestellt. Die Kontoliste zeigt `leaving`.
6. Oberflächentest `account-roles.test.tsx`: Bei einem aktiven Konto mit `memberLeftOn` ist „Rolle vergeben“ `aria-disabled`, ein Klick öffnet keinen Dialog und der Hinweis nennt das Datum. Ohne `memberLeftOn` bleibt alles wie bisher. Bei gesperrten Konten erscheint nur der bisherige Hinweis.
7. Oberflächentest `member-edit.test.tsx`: Bei künftigem Austritt erscheint „Austritt zurücknehmen“. Die Rückfrage hat den Fokus auf „Abbrechen“. Bestätigen sendet `DELETE …/leave`, zeigt eine Meldung und leert das Datum. Bei `403` erscheint der Text zu fehlenden Rechten, bei `409 member_left` ein Text, dann lädt das Mitglied neu. Bei `status: 'left'` gibt es keinen Knopf.
8. `lib`-Tests: `member_left_on` wird zu `memberLeftOn`, `cancelLeave` ruft `DELETE`. Alle neuen Texte stehen in `de` und `en`. `./scripts/check` ist grün.

## Sicherheit & Datenschutz
- Zurücknehmen verhindert, dass Rollen enden. Deshalb gilt die Prüfung des Eintragens: Nur wer jede Rolle des Kontos entziehen dürfte, darf zurücknehmen, sonst `403 forbidden`, ohne zu verraten, ob Rollen bestehen. Die Ausnahme für das eigene Konto bleibt: Wer seinen eigenen Austritt zurücknimmt, hätte ihn heute schon per `POST …/leave` mit einem späteren Datum ersetzen können. Das Prüfprotokoll zeigt es.
- `docs/rollen.md` neu: Die Prüfung beim Eintragen gilt für die Rechte der Rollen **zum Zeitpunkt des Eintragens**. Bekommt eine Rolle später mehr Rechte, entzieht der Kern sie am Austrittstag trotzdem ohne neue Prüfung. Den Satz „ihn zurückzunehmen ist noch nicht möglich“ ersetzen.
- `member_left_on` ist personenbezogen. Es erhält nur, wer `core.accounts.read` hat, nur für Konten mit Mitglied, mit `no-store`. Es wird nicht gespeichert und nicht geloggt. Im Verarbeitungsverzeichnis Konten steht es als angezeigtes Feld; die Frist folgt dem Mitglied.
- Weder in Logs noch auf der Ausgabe von `recover` erscheinen Namen oder Daten. Im Prüfprotokoll steht kein Datum.

## Bedienung
Kein Assistent. Die Rückfrage hat den Fokus auf „Abbrechen“ und nennt die Folge: „Der Austritt zum <Datum> wird gelöscht. Das Konto bleibt aktiv und kann wieder Rollen bekommen.“ Alle Texte laufen über i18n (`members.leave.cancel*`, `roles.account.leaving`), mit Material-3-Tokens.

## Vorbild
hitobito: Ein Rollenende in der Zukunft lässt sich bis zum Stichtag ändern, danach ist es Geschichte. Wir übernehmen „nur bis zum Stichtag“.

## Später
- `RecoveredHook` (`main.go`): Wird zwischen Ausstellen und Einlösen ein Austritt eingetragen, `admin` mit Warnung überspringen statt die Wiederherstellung scheitern zu lassen.
- Ausweg, wenn kein Admin existiert und jedes aktive Konto ein Austrittsdatum hat und niemand `core.members.write` hat (z. B. `vos-core recover --cancel-leave`).
- Wirksamen Austritt korrigieren (Konto löschen und neu einladen, geführt).
- Entsperr-Dialog: gemerkte Rollen bei `memberLeftOn` vorab abwählen und deaktivieren. `vos`-CLI `members cancel-leave`.
