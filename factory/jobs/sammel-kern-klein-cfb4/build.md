## Runde 1
Status: FERTIG
Commits: cfcde22 Treat help after vos-core subcommands as an argument
Geändert:
- `core/cmd/vos-core/main.go`: `isFlagHelp` (nur `-h`/`--help`) wie in `core/cmd/vos`; oberste Ebene `vos-core help` unverändert; `RecoveredHook` lässt `admin` aus, wenn `Assign` `ValidationError{principal: member_leaving}` liefert (Helfer `leavingMember`, `errors.As`), Warnung ohne Konto-ID/Name/Datum, `nil`; andere Fehler unverändert; Doc-Kommentar von `newCore` ergänzt.
- `auditverify.go`, `inboxverify.go`, `modulehealth.go`, `oidc_client.go`, `ingress.go`, `external_login.go`, `tls.go`, `configcmd.go`, `backup.go`: verstreute Listen `-h/--help/help` durch `isFlagHelp` ersetzt; `help` fällt in den bestehenden Fehlerweg (Exit 2).
- `main_test.go`: Tabellentest `TestSubcommandHelp` (alle 10 Unterbefehle × `-h`/`--help`/`help`), `TestModuleHealthHelpIsModuleID` (Exit 2, „there is no module "help"“); Liste `subcommands` auch in `TestUsageNamesEveryCommand`.
- `auditverify_test.go`: `help` vom Hilfe- in den Fehlbedienungsfall verschoben.
- `recover_test.go`: `TestRecoverWithLeavingAfterIssue` (Link ohne Admin, danach künftiger Austritt, Einlösen über die Web-API: Sitzung, kein `admin`, `auth.recover_used` ohne `role.assign`, Log ohne Konto-ID/Mitglieds-ID/Namen/Datum). Gegenprobe: ohne die Änderung 500.
- `web/app/src/components/member-form.tsx`: `hasAccount: boolean | undefined` (Pflicht-Prop, kein Default mehr); solange `undefined`, ist „Austritt zurücknehmen“ `aria-disabled` und öffnet keinen Dialog.
- `web/app/src/pages/member-edit.tsx`: `AccessSection` meldet `undefined` beim Laden, `false` bei `hidden`/`error`.
- `web/app/src/pages/member-edit.test.tsx`: hängende Konto-Abfrage → gesperrt, kein Dialog, Fokus bleibt; nach Laden mit Konto `cancelTextAccount`; 403/500 → bedienbar, neutraler Text.
- `docs/konfiguration.md`, `docs/rollen.md`, `docs/datenschutz/anmeldung.md`: Einlösen nach eingetragenem Austritt; „das Einlösen würde scheitern“ entfernt. `CONTRIBUTING.md`: Beispiel `vos-core module-health help`.
Prüfungen: ./scripts/check – grün; ./scripts/browsercheck --core – grün (32/32, Bericht .cache/browsercheck/20261109T092618Z)
Review-Punkte: – (Runde 1)
Hinweise für Reviewer:
- `factory/backlog.md` absichtlich nicht geändert (Vorgabe des Auftraggebers; Spec Umfang 4 sieht die Markierung vor – das erledigt der Merge-Schritt).
- In den `switch`-basierten Befehlen steht die Hilfe-Prüfung jetzt als `if isFlagHelp(args[0])` vor dem `switch`; Verhalten für `-h`/`--help` identisch (auch mit weiteren Argumenten wie bisher).
- Keine neuen i18n-Schlüssel, keine Migration.
