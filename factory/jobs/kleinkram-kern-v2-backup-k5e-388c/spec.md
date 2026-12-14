# Kleinkram Kern: Einrichtungs-Assistent (V2), Backup, Mailarten (K5-ii-e)

## Ziel
Aus den Reviews von V2, Kleinkram Backup und K5-ii-e sind kleine Mängel offen. Zwei Tests schlagen gelegentlich fehl und machen `./scripts/check` und `./scripts/browsercheck --core` unzuverlässig. Dazu kommen eine fail-closed-Quelle, die den ganzen Schreibtischabschnitt kippt, ungenaue Fehlerarten, Fachjargon in Texten und Lücken zwischen Schema und Go-Prüfung. Danach laufen die Prüfungen stabil, und Texte, Schema und Verzeichnis sind sauber.

## Umfang
Reihenfolge: Erst die wackeligen Tests (1, 2), dann der Rest.
- **dataexport** (`core/internal/dataexport/export.go`, Ende des Job-Laufs): Die Ursache ist nicht „gleiche Sekunde“, denn das Prüfprotokoll sortiert nach `seq`. Der Status wird `ready` bzw. `failed` und ist damit sichtbar, bevor `dataexport.completed` geschrieben ist. Ein Download direkt danach landet deshalb vor `completed`. Behebung im Code, nicht im Test: `completed` wird geschrieben, bevor der Status sichtbar wird. Ein DB-Schreibvorgang darf dabei nicht unter `m.mu` laufen. Die Prüfung „inzwischen gelöscht“ bleibt erhalten.
- **core/gaeste-modul dunkel** (`web/e2e/flows/core/gaeste-modul.spec.ts`, `web/app/src/lib/club-wizard-context.tsx`): Die Ursache des 401 auf `/api/v1/club/wizard` finden und beheben. Vermutung: Eine Anfrage mit dem Admin-Cookie ist noch unterwegs, während der Ablauf die Cookies wechselt (`clearCookies`), oder die Rechte stehen auf `error`. Die Ursache steht in build.md. Der Ablauf darf keine Konsolenfehler erlauben (`allow.ts`), um den Fehler zu verdecken.
- **Browserprüfung provides.setup**: neuer Ablauf `web/e2e/flows/core/modul-einrichten.spec.ts` gegen den echten Kern (`--core`). Testmodul `einrichttest` nur im Ablauf, nach dem Muster von `module-aktionen.spec.ts` (Modulliste/Jobs/Install per `page.route`) und `gaeste-modul.spec.ts` (Modul-Host als Seite). Kein neues Modul unter `modules/`.
- **modsetup** (`core/internal/modsetup/desk.go`, `modsetup.go`, `core/cmd/vos-core/modsetup_wiring.go`):
  - Scheitert in der Schreibtisch-Quelle `HasRight`, gilt das wie in `modules/handler.go` `addSetup` als „ohne Recht“: keine Karte für dieses Modul, Warnung mit Modul-ID, die übrigen Karten bleiben.
  - `run` liest nicht mehr je Abruf die ganze Modulliste (Clients + Routen).
  - Annahme: Der Eintrag merkt sich das `Module` aus dem letzten Auflisten (`RefreshAll`, Schreibtisch, Modulübersicht). Nur `Refresh(id)` ohne bekannten Eintrag (nach Install) listet einmal.
- **Fehlerarten**:
  - `backupstatus.errKind`: `*net.DNSError` wird zu `unreachable`.
  - `syshealth.errKind`: Ein bloßes `syscall.Errno` gilt nicht mehr als `network`. Wie in backupstatus zählen nur `*net.OpError` und `*net.DNSError` als `network`, ECONNREFUSED bleibt `unreachable`.
- **Backup-Texte**:
  - `address_refused` in `web/app/src/locales/{de,en}.json` (Status und Test im Assistenten) und in `docs/hilfe/{de,en}/backup-ausser-haus.md`. Der Text nennt die Alternative: „Ein Tunnel auf diesen Server (127.0.0.1) wird nicht angenommen. Nimm die Adresse des Speichers im Vereinsnetz (NAS) oder per VPN.“
  - CLI-Hinweis in `core/cmd/vos-core/offsite.go` ohne „link-local or multicast“: „this server or an internal address“, Begriff „storage“ bleibt.
  - `docs/backup.md`: den Punkt „Eigener Benutzer“ in zwei oder drei Punkte teilen (Benutzer/Capability/Sichtbarkeit; Netzsperre/LXC).
  - Einrückung von `next` in de.json und en.json (Zeile ~4526) angleichen.
- **Schema** (`sdk/module.schema.json`, `core/internal/manifest/*_test.go`, `sdk/testdata/`):
  - `provides.notifications[].name` bekommt die Strenge von `provides.mail`: `additionalProperties:false`, `de`/`en` mit Label-Pattern einschließlich Cf.
  - Paritätstest Schema gegen Go für notifications wie in `mail_test.go`, mit eigenen Testdaten `sdk/testdata/notifications/`.
  - Für beide Listen zusätzlich `refused/duplicate-kind-other-name.json` als dokumentierte Ausnahme (`schemaAccepts`).
  - Das Label-Pattern steht genau einmal unter `$defs` und wird per `$ref` genutzt (vom Validator `github.com/google/jsonschema-go` unterstützt; sonst Rückfrage im Build).
- **Verzeichnis** (`core/internal/records`, `core/internal/ropa/markdown.go`, `web/app/src/lib/records.ts`, Seite der Verarbeitungstätigkeiten):
  - Die Mailarten je Modul stehen als Liste in einem neuen optionalen Feld (Annahme: `purpose_items []Text`, `omitzero`), nicht mehr angehängt an `purpose`.
  - Markdown/PDF und Oberfläche zeigen sie als Aufzählung unter dem Zweck.
- **CLI-Kurzhilfe** `core/cmd/vos/main.go` (rundmail): Halbsatz „with --yes read the text from a file, not -“.

## Nicht im Umfang
K5-ii-f (Select in Modulen, Vorlagen mit Host/Port, Mailarten im Installationsdialog, Abbestellung je Mailart). Keine Migration. Keine Änderung unter `modules/` (B2b läuft parallel), keine Modulversion, kein `module-images.json`. Kein Audit-Folgeeintrag für Offsite. Kein neuer Assistent.

## Akzeptanzkriterien
1. `go test -race -count=200 -run TestOnePerPersonAndExpiry ./core/internal/dataexport` ist grün. Ein neuer Test hält das Schreiben von `dataexport.completed` an (Fake-Audit mit Sperre) und zeigt: `Get` meldet bis dahin nicht `ready`.
2. Zwei vollständige Läufe `./scripts/browsercheck --core` hintereinander: `core/gaeste-modul` ist in allen vier Projekten grün. Die Ursache steht in build.md, `allow.ts` erlaubt keinen neuen 401.
3. `./scripts/browsercheck --core --flow core/modul-einrichten` ist grün in allen vier Projekten (360 px/Desktop, hell/dunkel, CSP, Konsole, axe). Geprüft werden:
   - die Karte „Testmodul einrichten“ unter „Offene Assistenten“ mit Fortschritt,
   - der Knopf in der Modulübersicht,
   - „Jetzt einrichten“ nach erfolgreicher Installation, mit `href` auf die Modul-Adresse plus `setup.path`,
   - ohne Recht (`allowed:false`): kein Knopf und kein Link.
4. Go-Test der Schreibtisch-Quelle: Ein RightChecker scheitert für Modul A. Die Quelle liefert dann ohne Fehler die Karte von B und keine von A. Das Log enthält nur die Modul-ID.
5. Ein Go-Test mit zählendem `Modules`-Fake belegt: `Status`/`Refresh` eines Moduls, das vorher in der Liste stand, rufen `Modules` im Abruf nicht auf. `RefreshAll` ruft es genau einmal auf. Bestehende modsetup-Tests bleiben grün, auch mit `-race`.
6. Tabellentests für errKind:
   - backupstatus: `*net.DNSError` ergibt `unreachable`.
   - syshealth: `syscall.EIO` ergibt `failed`, `ECONNREFUSED` ergibt `unreachable`, `*net.OpError` und `*net.DNSError` ergeben `network`.
7. Die Backup-Texte (UI de/en, Hilfe de/en, CLI) erfüllen den Umfang:
   - Ein Test sichert, dass der CLI-Hinweis weder „link-local“ noch „multicast“ enthält.
   - `docs/backup.md` hat den Punkt geteilt.
   - Der Diff von de/en.json an `next` ist reine Einrückung.
8. Schema notifications: Der Paritätstest läuft über alle Dateien unter `sdk/testdata/notifications/`, mit Cf-Zeichen im Namen, zusätzlichem Sprachschlüssel und gleichem `kind` mit anderem Namen. Schema und Go stimmen bis auf die dokumentierten Ausnahmen überein. `vos module validate modules/*/module.json` bleibt grün.
9. Im Schema steht das Label-Pattern genau einmal (Test zählt). Ein Test prüft die Cf-Klasse des Patterns gegen `unicode.Cf` der BMP.
10. Verzeichnis:
    - `WithMailKinds` lässt `purpose` unverändert und füllt die Liste (Go-Test).
    - Der Markdown-Golden-Test zeigt eine Aufzählung.
    - vitest der Verzeichnisseite: eine `<ul>` mit einem Eintrag je Modul.
    - Ohne Mailmodule fehlt das Feld.
11. Die Kurzhilfe von `vos` enthält den Halbsatz zu `--yes` und Datei statt `-` (Test auf die Usage-Ausgabe).
12. `./scripts/check` ist grün. `git diff main --stat` zeigt nichts unter `modules/` und keine neue Migration.

## Sicherheit & Datenschutz
- Keine neue Datenart, keine Migration, nichts je Person.
- Desk-Quelle: Ein Rechtefehler blendet nur die Karte dieses Moduls aus (fail closed je Modul). Die Warnung enthält nur die Modul-ID, keine Konto-ID.
- Der Modul-Cache wechselt keinen Host: Die URL kommt weiter aus `URLs()` des Kerns und dem geprüften `setup.path`.
- Fehlerarten sind feste Codes ohne Adresse oder Host im Log.
- Das Schema bleibt Editorhilfe, maßgeblich ist `core/internal/manifest`. Die Verschärfung lehnt nichts ab, was Go annimmt.
- dataexport: Die Reihenfolge im Prüfprotokoll entspricht danach dem echten Ablauf, auch in Produktion.
- Das Testmodul existiert nur im Browser-Ablauf.

## Bedienung
Kein neuer Dialog. Alle neuen und geänderten Texte über i18n (de + en, Kern-Locales bzw. `web/app/src/locales`). Die Liste der Mailarten nutzt Material-3-Tokens und ist auf 360 px ohne horizontales Scrollen lesbar.

## Später
- Eine echte Antwort von `/vos/setup` in der Browserprüfung (Stub-Modul hinter der Route), sodass auch der Cache im Browser geprüft wird.
- Hinweis in den Release-Notes, dass SSH-Tunnel auf 127.0.0.1 für die Kopie außer Haus nicht mehr gehen.
