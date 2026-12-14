# Austritt nur, wenn man die Rollen des Kontos entziehen darf

## Ziel
Wer nur `core.members.write` hat, kann heute über `POST /api/v1/members/{id}/leave` das Konto eines Admins sperren lassen (der Kern sperrt nach dem Austritt als System und überspringt damit `core.accounts.manage`, die frische Bestätigung und die Regeln gegen Rechteausweitung). Danach wird ein Austritt abgelehnt, wenn der Akteur die Rollen des Kontos des Mitglieds nicht selbst entziehen dürfte, nach genau den Regeln von `roles.RemovePrincipal`.

## Umfang
- **members** (`core/internal/members`): neuer Hook `SetLeaveGuard(func(ctx context.Context, by audit.Actor, memberID string) error)`, gesetzt wie `SetAfterLeave`. `Leave` ruft ihn nach Datums- und ID-Prüfung und **vor** der Transaktion auf, bei jedem Aufruf (auch beim Ersetzen eines Datums). Fehler → nichts gespeichert, kein `member.leave`, kein `afterLeave`; Rückgabe mit `%w`. `handler.fail` bildet `access.ErrForbidden` auf `403 {"error":"forbidden"}` ab. Ohne Hook verhält sich `Leave` wie bisher. members importiert weiter weder auth noch roles.
- **auth**: neue Methode `(*Service).AccountOfMember(ctx, memberID) (Account, error)` (liest `accounts` über den eindeutigen Index `accounts_member`, füllt `LockedRoles`; `ErrNotFound`, wenn das Mitglied kein Konto hat).
- **vos-core** (`core/cmd/vos-core/leave.go`, neu): `leaveGuard(a *auth.Service, r *roles.Service)` liefert den Hook, `newCore` verdrahtet ihn direkt neben `SetAfterLeave`. Ablauf:
  1. kein Konto → erlaubt;
  2. `by` ist System oder das Konto selbst → erlaubt;
  3. `r.MayRemove(ctx, by, acc.ID)`: `access.ErrForbidden` → ablehnen; `roles.ErrLastAdmin` → **erlaubt** (Variante A: das letzte Admin-Konto bleibt beim Sperrlauf ohnehin aktiv; `mayRemove` prüft die Eskalation vor `keepAnAdmin`, ErrLastAdmin heißt also „Eskalation bestanden“); andere Fehler → durchreichen (500);
  4. ist das Konto von der Administration gesperrt (`DisabledAdmin`), zusätzlich `r.MayAssign(ctx, by, acc.LockedRoles)`: Der Austritt verwirft die gemerkten Rollen (`markLeft`) und macht die Sperre endgültig, das darf nur, wer diese Rollen selbst verwalten darf (gleiche Regel `grants.mayManage`).
- **Paket roles bleibt unverändert.** Begründung: `roles.Service.MayRemove` (exportiert, ändert nichts) und `MayAssign` gibt es schon; sie wenden `grants.mayManage` an (System/eigenes Konto frei, `admin` darf alles, sonst `core.roles.write` plus alle Rechte jeder Rolle, `admin` und eingebaute Rollen nie). Ein eigenes `roles.MayRemovePrincipal` wäre doppelt; die Nachbildung über `RolesOf`/`HasRight` aus der Referenz (`ref-leave.go.txt`) entfällt.
- **Oberfläche** (`web/app/src/pages/member-edit.tsx`): `leave()` zeigt bei `403` mit Code `forbidden` den neuen Text `members.leave.forbidden` statt `members.form.forbidden` (de + en). Test in vitest.
- **CLI** (`core/cmd/vos/members.go`): `vos members leave` gibt bei `403 forbidden` aus: „not allowed: leaving needs core.members.write, and the member's account must not hold roles you may not withdraw yourself (an admin account only by an administrator)“; Exit-Code wie bei anderen API-Fehlern. Test in `core/cmd/vos/main_test.go`.
- **Doku**: `docs/mitglieder.md` (Endpunkt-Tabelle: `403 forbidden`; Abschnitt Konto und Einladung) und `docs/rollen.md` (Absatz zu `core.accounts.manage`/`RemovePrincipal`: gilt auch für den Austritt).
- Annahme: Der Fehlercode bleibt `forbidden` (kein eigener Code wie `account_roles`), damit eine Person ohne Rollenrechte nicht erfährt, dass das Konto privilegierte Rollen hat.
- Geprüft, ohne Änderung: Befund 2 der alten Review (zwei künftige Admin-Austritte sperren die Verwaltung aus) tritt mit Variante A nicht auf. `LockLeftMembers` sperrt über `RemovePrincipal`, `keepAnAdmin` lässt das letzte Konto mit `admin` stehen (`account.lock_skipped`), und die Sitzungsprüfung fragt nur `disabled_at`. Es kommt nur ein Regressionstest dazu (AK 7). Keine Migration.

## Nicht im Umfang
- Austrittsdaten, die vor diesem Fix von Nicht-Admins eingetragen wurden, werden nicht nachgeprüft (Hinweis in der Doku: Prüfprotokoll `member.leave` sichten).
- Prüfung in derselben Transaktion wie das Speichern: Ein Wettlauf (Rolle wird zwischen Prüfung und Speichern vergeben) bleibt möglich. Das ist hinnehmbar, weil die Rolle dann jemand vergeben hat, der sie verwalten darf.
- Austritt zurücknehmen, `PATCH joined_on` und Befunde 3/4 der alten Review (gehören zu `DeleteAccount`/`Unlock`, eigener Job falls offen).

## Akzeptanzkriterien
1. members-Unit-Test (tabellengetrieben): Gibt der Guard einen Fehler zurück, liefert `Leave` diesen Fehler (`errors.Is`), `left_on` bleibt unverändert (neu und beim Ersetzen), es gibt keinen `member.leave`-Eintrag und `afterLeave` läuft nicht. Der Guard bekommt Akteur und Mitglieds-ID. Ohne Guard verhält sich `Leave` wie bisher.
2. Handler-Test: Gibt der Guard `access.ErrForbidden` zurück, antwortet `POST …/leave` mit `403` und `{"error":"forbidden"}`. Andere Guard-Fehler ergeben `500 internal`, ohne Interna.
3. Verdrahtungstest (`core/cmd/vos-core`, echte Dienste): Ein Konto mit einer Rolle, die nur `core.members.read/write` hat, trägt den Austritt eines Admin-Mitglieds ein (heute, künftig, rückdatiert). Ergebnis jeweils `403`, `left_on` leer, kein `member.leave`, das Admin-Konto bleibt aktiv und behält `admin`. Hat das Mitglied schon ein Datum, ergibt Ersetzen ebenfalls `403` und das alte Datum bleibt.
4. Verdrahtungstest, erlaubte Fälle → `200`: Mitglied ohne Konto; Konto ohne Rollen; eigenes Mitglied des Akteurs; Akteur `admin`; Akteur mit `core.roles.write` und allen Rechten der eigenen Rolle `kasse` des Ziels; Admin trägt den Austritt des letzten Admin-Kontos ein (Variante A, Konto bleibt nach dem Lauf aktiv).
5. Verdrahtungstest: Ein Nicht-Admin mit `core.roles.write` trägt den Austritt eines Kontos mit `admin` ein → `403`. Ein von der Administration gesperrtes Konto mit gemerkter Rolle `admin`: Ein Nicht-Admin mit `core.members.write` bekommt `403`, die gemerkten Rollen bleiben.
6. Bestehender `TestLeaveLocksAccount` bleibt grün (Austritt durch Admin sperrt weiter sofort).
7. Regressionstest Variante A: Zwei Admin-Konten, beide Austritte nacheinander zum selben künftigen Datum (eingetragen von einem Admin). Nach `LockLeftMembers` an diesem Tag bleibt genau ein Konto mit `admin` aktiv, und es gibt `account.lock_skipped reason=last_admin`.
8. CLI-Test: `vos members leave <id> --on …` mit `403 forbidden` gibt den Text aus dem Umfang aus und endet mit dem Fehler-Exit-Code.
9. vitest: Die Austrittsseite zeigt bei `403 forbidden` den Text `members.leave.forbidden`. Der Schlüssel ist in `de.json` und `en.json` vorhanden.
10. `./scripts/check` grün.

## Sicherheit & Datenschutz
- Gleiche Eskalationsregeln wie beim Sperren über die Konten-API: Wer nicht `admin` hat, kann kein Admin-Konto mehr über den Austritt sperren. `core.members.write` allein sperrt nur Konten ohne Rollen (und das eigene).
- Fail closed: Lässt sich das Konto oder seine Rollen nicht lesen, gibt es `500` und nichts wird gespeichert.
- Keine neuen personenbezogenen Daten, keine neue Löschfrist. Logs enthalten höchstens die Mitglieds-ID (wie bisher in `fail`), keine Rollen- oder Kontodetails. Abgelehnte Austritte erzeugen keinen Protokolleintrag (wie andere `403`).
- Modulgrenzen: members kennt nur den Hook; auth und roles werden nur in `main.go` zusammengeführt.

## Bedienung
Kein Assistent. Neuer i18n-Schlüssel `members.leave.forbidden`:
- de: „Austritt nicht gespeichert: Das Konto dieser Person hat Rollen, die du nicht entziehen darfst, zum Beispiel die Administration. Bitte eine Person mit Administration, den Austritt einzutragen.“
- en: „Leaving not saved: this person's account holds roles you may not withdraw, such as administration. Ask an administrator to record the leaving.“

Die Eingabe bleibt erhalten. Die Meldung erscheint im vorhandenen `aria-live`-Bereich der `LeaveSection`.

## Vorbild
hitobito: Wer eine Person mit Rollen in einer Gruppe bearbeitet, braucht Rechte auf diese Rollen. Wir übernehmen das Prinzip „Statusänderung einer Person nur mit Rechten auf ihre Rollen“, umgesetzt über die vorhandenen Regeln von `RemovePrincipal`.

## Später
- Oberfläche: Den Austritts-Knopf vorab deaktivieren und begründen, wenn das Konto Rollen hat, die man nicht entziehen darf. Dafür braucht die Mitglieder-API ein Feld wie `may_leave`.
