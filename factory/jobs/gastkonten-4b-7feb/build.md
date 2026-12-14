## Runde 1
Status: FERTIG
Commits: c06020b chat: make TestNoticeConcurrent deterministic · 8113ba1 Guests in modules: effective guest rights, OIDC, top bar
Geändert:
- `core/internal/access/access.go`: Typ `Module{ID, Rights, GuestRights}`, `ModuleVisible` mit neuer Signatur (Gast ⇔ `GuestRights` nicht leer), neu `GuestRights` (E3 a–c, Präfix-/`core.`-Abwehr, sortiert, nie `nil`, jeder Fehler → `[]` + Fehler); `ModuleViewer.GuestHosts`. Sonst nichts an `access` geändert.
- `core/internal/roles/roles.go`: `GuestHosts` (helper_relations, Gast aktiv `kind='guest'`, Gastgeber-Konto `regular` und aktiv; Fehler nie als leere Liste).
- `core/internal/{tiles,calendar,counters,notify}`: `access.Module` ohne `GuestRights`, mit Kommentar warum.
- `core/internal/topbar/topbar.go`: `Module.GuestRights`, `account.guest` (omitempty), für Gäste weder `admin` noch Zähler (auch wenn eine Rechteprüfung ja sagte).
- `core/internal/ingress/routes.go`, `core/cmd/vos-core/main.go`: `GuestRights` aus dem gespeicherten Manifest (oidc_clients) bis in die Leiste.
- `core/internal/oidc/{http,provider}.go`: Gast mit wirksamem Recht bekommt Code für sein Konto (`auth_time` = Geräte-Sitzung, auch `prompt=none`); sonst/bei Fehler 403 `guest_not_allowed`. `userClaims` prüft Gäste neu (`vos_rights` = Gast-Rechte, `vos_guest: true`, leer → wie gesperrt). Discovery nennt `vos_guest`. Logs nur Modul/Ergebnis/Fehler.
- `core/cmd/vos-testcore`: nur `vos_guest` in `claims_supported` (+ Test) und eine Zeile `GuestHosts` am Fake `personRights`, damit es kompiliert.
- `sdk/vosauth`: `Identity.Guest` aus `vos_guest` (kein Bool → Token ungültig); `vosauthtest.WithGuest`.
- `sdk/contracts/topbar.v1.json`: `account.guest` (`boolean`, `const: true`); Schema-Prüfer im Test kennt `const`.
- `web/topbar`: Gast → kein „Verein“/„Verwaltung“, keine Zähler, Menü „Mein Gastzugang“ (`/gast/zugang`) und „Abmelden“ (`/gast/abmelden`); Texte de/en, übrige Locales bleiben leer (bisheriges Verfahren).
- `web/app`: `lib/guests.ts` (`listGuestApps` über `parseTopbar`, `loadLastApp`/`saveLastApp` in localStorage je Konto, `pickGuestApp`), `lib/reload.ts` `replacePage`, `components/guest-apps.tsx` (Liste „Deine Apps“), `pages/guest-start.tsx` (Weiterleitung/Auswahl/Warteseite), `pages/guest-access.tsx` (Abschnitt „Deine Apps“), neue Seite `pages/guest-sign-out.tsx` + Route; Texte de/en.
- `web/e2e/flows/core/gaeste-modul.spec.ts`: neue Browserprüfung.
- Doku: `docs/module-anmeldung.md` (Abschnitt „Gäste (`vos_guest`)“ mit Modulregel), `sdk/kern-erreichen.md`, `sdk/pflicht-endpunkte.md`, `sdk/topbar.md`, `docs/datenschutz/anmeldung.md` (`vos_guest`), `docs/datenschutz/gaeste.md` (Abschnitt „Gast-Rechte in Modulen“, Gastgeber `admin`, localStorage), `docs/browserpruefung.md`; `core/internal/records/records.go` nennt `vos_guest`.
- `modules/chat/internal/api/notify_test.go`: `TestNoticeConcurrent` war auf main flaky (bei mir ~4 von 5 Läufen rot, unabhängig von dieser Änderung); a und b melden jetzt vor dem Burst Anwesenheit. Eigener Commit, falls er separat gehen soll.

Prüfungen: ./scripts/check – grün (`# skipped 0`, „all checks passed“). `./scripts/browsercheck --core --flow core/gaeste-modul` – grün, 4/4 Projekte, Exit 0 (nur die bekannten „axe ungeprüft“-Hinweise der Leiste).

Review-Punkte: – (Runde 1)

Hinweise für Reviewer:
- Akzeptanzkriterien → Tests: 1 `access_test.go` (`TestGuestRights`, `TestModuleVisibleMember`); 2 `roles/guesthosts_test.go` (echte DB); 3 je `guest_test.go` in tiles/calendar/counters/notify (Setup gibt nachweislich ein Gast-Recht, Stelle zeigt trotzdem nichts); 4/5 `oidc/guest_test.go` (inkl. „nur im Katalog“, Fehler im Rechte-Dienst, Entzug zwischen Code und Token → `invalid_grant`, danach UserInfo 401, Mitglied ohne `vos_guest`); 6 `roles/guesthosts_test.go` `TestGuestHoldsNoCoreRight` + topbar `TestGuestBar` (Fake gibt dem Gast `core.members.read`, trotzdem kein `admin`); 7 `topbar_test.go` (Schema-Prüfung beider Antworten); 8 `web/topbar/src/topbar.test.ts` „guest“ + `data.test.ts`; 9 `web/app/src/guests.test.tsx` „into the module“ und „/gast/abmelden“ (Mock-Freigabeliste unverändert, `GET /api/v1/topbar` stand schon drin).
- Browserprüfung (AK 10) spielt die Modulseite: `--core` hat keinen Supervisor und hinter der Route kein Modul. Echt sind Gast (Einladung + Annahme gegen den Kern), Weiterleitung von `/gast/start`, die Kern-Antwort von `/api/v1/topbar` (inkl. `account.guest`) und das Leisten-Skript; ersetzt wird nur `modules` durch ein Testmodul. Grund: Die Imkerei hat noch keine `guest_rights` (kommt mit Job 5); danach kann der Ablauf die echte Modulliste nehmen. Der Schritt „Admin bestätigt Gast-Rechte“ ist im Ablauf `core/modul-gaeste` (4a) abgedeckt. Weil Chromium von einer von Playwright gelieferten Seite keine Anfragen an localhost zulässt (Private Network Access), liefert der Modul-Host Skript und Leistendaten selbst (vom Kern geholt).
- Ein Gast für alle vier Projekte (Sperre `guest-module`): Das Tageslimit von 10 Gast-Links je Mitglied ist mit `core/gaeste` + `core/gaeste-messenger` schon zu 8 belegt. Deshalb klickt der Ablauf „Abmelden“ nicht (würde die geteilte Sitzung beenden); dass erst der Klick abmeldet, prüft vitest.
- `/gast/start`: Während die Apps laden oder weitergeleitet wird, heißt die Seite „Deine Apps“ mit Status „Deine Apps werden geöffnet …“; erst ohne Modul/bei Fehler kommt „Noch nichts freigegeben“. Ziel-URLs nur aus `parseTopbar` (http(s)) und vor `location.replace` nochmals `safeUrl`.
- Wirksame Gast-Rechte werden je Modul berechnet (Topbar: N Module → je ein `GuestHosts`-Aufruf plus `HasRight`); bei üblichen Modulzahlen unkritisch, kein Cache (Spec: nie speichern).
