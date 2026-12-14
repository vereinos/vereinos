# Code-Review Runde 1
Prüfungen: ./scripts/check – nicht ausgeführt (laut Auftrag für diese Runde); build.md meldet grün, inkl. ./scripts/browsercheck --core (32/32).

## Befunde
Keine.

Stichproben, die ich geprüft habe:
- `isFlagHelp` ersetzt konsistent alle verstreuten `-h`/`--help`/`help`-Listen in `auditverify.go`, `inboxverify.go`, `modulehealth.go`, `configcmd.go`, `backup.go`, `external_login.go`, `ingress.go`, `oidc_client.go`, `tls.go`. Oberste Ebene (`vos-core help`) bleibt unverändert (`main.go`). `slices`-Import in `modulehealth.go` bleibt genutzt (andere Stellen), kein toter Code.
- `TestSubcommandHelp` (main_test.go) deckt alle 10 Unterbefehle × `-h`/`--help`/`help` tabellengetrieben ab (AK 2, 3); `TestModuleHealthHelpIsModuleID` deckt AK 1 (unbekanntes Modul „help“, Exit 2) gezielt ab; bestehender Test für `vos-core help`/`-h`/`--help` unverändert (AK 4).
- `leavingMember` nutzt `errors.As` auf `*roles.ValidationError` mit `Fields["principal"] == roles.CodeMemberLeaving` – passend zum bestehenden Fehlerweg von `Assign` (`roles.go:469`). `RecoveredHook` lässt bei diesem Fehler `admin` aus und gibt `nil` zurück, andere Fehler bleiben Fehler. Log-Warnung enthält keine Konto-ID, keinen Namen, kein Datum (per Test geprüft).
- `TestRecoverWithLeavingAfterIssue` deckt AK 6 vollständig ab: Link ohne Admin ausstellen, danach Austritt eintragen, Einlösen über die Web-API gelingt (Sitzung gesetzt), kein `admin` (HasRight roles.write = false, adminMissing = true), Prüfprotokoll zeigt `auth.recover_used` ohne `role.assign`, Log ohne die aufgelisteten personenbezogenen Werte. Bestehender Test für den Fall ohne Austritt (AK 7) unverändert grün laut build.md.
- Oberfläche: `AccessSection` meldet `undefined` während des Ladens, `false` bei `hidden`/`error`, sonst das tatsächliche Ergebnis; `LeaveSection`/`CancelLeaveDialog` sperren den Knopf nur bei `undefined` (oder `busy`), kein Klick öffnet dann den Dialog. Test `member-edit.test.tsx` deckt den Ladefall (Knopf gesperrt, kein Dialog, Fokus bleibt auf dem Knopf), den Erfolgsfall (`cancelTextAccount`) und die neutralen Fälle (403/500) ab – entspricht AK 5. Keine neuen i18n-Schlüssel, `hasAccount`-Prop wurde zu Pflicht ohne Default, einziger Aufrufer übergibt den Wert korrekt.
- Doku (`CONTRIBUTING.md`, `docs/konfiguration.md`, `docs/rollen.md`, `docs/datenschutz/anmeldung.md`) wurde stimmig ergänzt, ohne neue Widersprüche zum bisherigen Text.
- `factory/backlog.md` absichtlich unverändert gelassen (laut Build-Notiz Vorgabe des Auftraggebers) – aus Review-Sicht unkritisch, da Umfang 4 der Spec das dem Merge-Schritt zuweist; keine Blockade für dieses Urteil.

Urteil: OK
