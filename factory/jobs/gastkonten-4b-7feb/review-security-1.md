# Security-Review Runde 1
## Befunde
Keine.

## Ohne Befund geprüft
- `access.GuestRights`/`guestRights` (core/internal/access/access.go): Recht wirkt nur, wenn es in `m.GuestRights` und `m.Rights` steht, mit `m.ID + "."` beginnt und nicht mit `core.`; leere `m.ID` ergibt nichts. Gastgeber-Rechte nur aus `m.Rights \ m.GuestRights` mit demselben Präfixfilter. Jeder Fehler aus `Guest`, `GuestHosts` und `HasRight` ergibt `[]` plus Fehler. Bei Nicht-Gästen ist das Ergebnis `[]`. `ModuleVisible` gibt bei Gästen nur bei nicht leerer Liste und ohne Fehler `true`; im Mitgliederzweig ist `ok && err == nil` zusätzlich abgesichert.
- `roles.GuestHosts`: parametrisiertes SQL. Gast nur mit `kind='guest'` und aktiv, Gastgeber nur `regular` und aktiv. Fehler kommen nie als leere Liste zurück.
- Quelle der Gast-Rechte: `ingress.Load` und OIDC (`moduleOf(c)`) lesen das gespeicherte Manifest aus `oidc_clients`, nie den Katalog. Ungültige `guest_rights` werden beim Parsen verworfen (`dropInvalidGuestRights`, 4a).
- OIDC `authorize`: Der Gast-Zweig greift nur, wenn die Mitglieder-Sitzung `ErrUnauthenticated` liefert, und nur für `gp.Guest`. Ohne wirksames Recht oder bei Fehler kommt 403 `guest_not_allowed` ohne Weiterleitung, auch bei `prompt=none`. `redirect_uri`, PKCE und `response_type` werden vorher wie bisher geprüft. `auth_time` ist `SignedInAt` der Gast-Sitzung.
- OIDC `userClaims` (Token und UserInfo): prüft bei jedem Aufruf erneut, ob das Konto ein Gast ist, und berechnet die Gast-Rechte neu. Eine leere Liste ergibt `ErrNoAccount` (`invalid_grant` bzw. 401), ein Fehler wird nicht als „ok“ behandelt. `vos_guest` ist `omitempty`, fehlt also bei Mitgliedern. Die Tests decken den Entzug zwischen Code und Token ab.
- Kein Kern-Recht für Gäste: Die Topbar ruft `admin()` und die Zähler für Gäste gar nicht auf (auch wenn eine Rechteprüfung „ja“ sagte). `loadSession`-Sperre und `GuestRoutes` sind unverändert, die Mock-Freigabeliste ist nicht erweitert.
- `tiles`, `calendar`, `counters`, `notify` übergeben keine `GuestRights`, für Gäste bleibt das Ergebnis `false` (je Stelle getestet).
- SDK `vosauth`: Ist `vos_guest` kein Boolean, ist das Token ungültig. Ein Gast kann damit nicht als Mitglied durchgehen.
- Weiterleitung: Ziel-URLs kommen nur aus `parseTopbar` (filtert über `safeUrl` auf http(s)) und werden vor `location.replace` nochmals mit `safeUrl` geprüft. Die gespeicherte Wahl in `localStorage` ist nur eine Modul-ID, die gegen die aktuelle Liste abgeglichen wird, keine URL.
- Abmelden: `/gast/abmelden` meldet nur über den Klick auf `SignOutButton` ab (`signOut` aus dem Auth-Kontext, kein GET). Die Leiste verlinkt nur auf diese Seite.
- Leiste (`web/topbar`): Bei Gästen werden Verwaltungs-URL und Zähler auch dann ignoriert, wenn die Daten sie enthalten. Die Links in den Kern laufen über `coreLink`.
- Logs: nur Modul, Ergebnis und Fehler, keine Konto-IDs oder Namen.
- DSGVO: `vos_guest` steht in `records.go`, `docs/datenschutz/anmeldung.md` und `gaeste.md`. Der implizite Gastgeber `admin` und `localStorage` sind dokumentiert. Die Rechte werden nicht gespeichert.
- Lieferkette: keine neuen Abhängigkeiten (Go und web).
- Tests: `go test` für access, oidc, roles, topbar und sdk/vosauth grün.
Urteil: OK
