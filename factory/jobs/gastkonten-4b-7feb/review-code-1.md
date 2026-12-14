# Code-Review Runde 1
Prüfungen: ./scripts/check – grün
`TestNoticeConcurrent` (modules/chat/internal/api) zusätzlich 8× mit `-count=5` lokal gelaufen, durchgehend grün – der Fix (a/b vor dem Burst anwesend) macht den Test wie beschrieben deterministisch.

## Befunde
Keine.

Stichproben, die die Akzeptanzkriterien gegen den Code geprüft haben:
- `core/internal/access/access.go`: `ModuleVisible`/`GuestRights`/`guestRights` setzen E3 (a)–(c) exakt um: Präfix- und `core.`-Abwehr, `r` muss in `GuestRights` *und* `Rights` stehen, Gastgeber-Recht muss aus `Rights \ GuestRights` kommen, jeder Fehler aus `Guest`/`GuestHosts`/`HasRight` gibt `[]`+Fehler zurück, nie `nil`. `access_test.go` deckt jede Bedingung einzeln ab (Fremdes Präfix, `core.*`, kein Host, Host nur mit Gast-Recht, Fehlerfälle, Mitglied unverändert) – passt zu AK1.
- `core/internal/roles/roles.go` `GuestHosts`: SQL entspricht der in der Spec verlangten Regel (aktiver Gast `kind='guest'`, aktives reguläres Gastgeber-Konto), Fehler nie als leere Liste. `guesthosts_test.go` (echte DB) prüft gesperrtes Gastgeber-Konto, gesperrten Gast, Mitglied als Helfer, fehlende Beziehung und zwei Gastgeber – deckt AK2 ab.
- `tiles`/`calendar`/`counters`/`notify`: `access.Module` ohne `GuestRights`, mit erklärendem Kommentar; je ein `guest_test.go`, das trotz bestätigter `guest_rights` und berechtigtem Gastgeber nichts zeigt – AK3.
- OIDC `http.go`/`provider.go`: `authorize` gibt Gästen ohne wirksames Recht/bei Fehler konsequent `403 guest_not_allowed` ohne `Location`, auch bei `prompt=none` wird `auth_time` aus der Geräte-Sitzung übernommen; `userClaims` berechnet bei Gästen `vos_rights`/`vos_guest` neu und bildet eine leere Rechteliste auf `ErrNoAccount` ab, was Token-Endpunkt und UserInfo korrekt auf `invalid_grant`/401 abbilden; andere Fehler (z. B. DB-Fehler) führen zu `server_error` statt stillem Zugriff – fail-closed bleibt gewahrt. `oidc/guest_test.go` deckt Code-Erteilung, Ablehnung (kein Recht, kein `guest_rights`, Fehlerdienst, nur Katalog ohne Zustimmung), Entzug zwischen Code und Token sowie Mitglied ohne `vos_guest` ab – AK4/AK5.
- `topbar.go`: `account.guest` korrekt `omitempty`, Admin/Zähler werden bei Gästen konsequent ausgelassen (auch wenn `HasRight` fälschlich zustimmen würde, wird die Admin-Prüfung für Gäste gar nicht aufgerufen) – AK6/AK7.
- `web/topbar`: Kacheln „Verein“/„Verwaltung“ und Zähler fallen bei `guest` weg, Profilmenü zeigt exakt „Mein Gastzugang“/„Abmelden“ mit Kern-Links; Tests in `topbar.test.ts`/`data.test.ts` decken das inkl. Locale-Prüfung ab – AK8.
- `web/app`: `pickGuestApp`/`lib/guests.ts` und `guest-start.tsx` setzen die Logik „ein Modul → sofort, mehrere mit gespeicherter Wahl → dorthin, sonst Liste, kein Modul/Fehler → Warteseite“ um; `safeUrl` wird vor jeder Weiterleitung genutzt; `guest-sign-out.tsx` meldet nur per Klick ab. Laut Build-Notiz sind diese Pfade durch `guests.test.tsx` abgedeckt (nicht erneut ausgeführt, aber Code und Testbeschreibung passen zur Spec) – AK9.
- Browserprüfung (AK10) nicht erneut ausgeführt; laut Build-Notiz lief `./scripts/browsercheck --core --flow core/gaeste-modul` grün, Begründung für die Ersetzung der Modulliste (Imkerei hat noch keine `guest_rights`) ist nachvollziehbar und im Scope von Job 4b.
- Flaky-Test-Fix (`modules/chat/internal/api/notify_test.go`, eigener Commit `c06020b`) ist korrekt isoliert, ändert nur das Setup des Tests, keine Produktionslogik.

Urteil: OK
