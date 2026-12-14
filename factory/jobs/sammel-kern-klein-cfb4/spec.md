# Sammeljob Kern: `help` nach Unterbefehlen, Folgen aus austritt-folgen-ab6a

## Ziel
Betreiber stoßen bei `vos-core` auf eine andere Hilfe-Regel als bei `vos` und `vos-supervisor`: `vos-core module-health help` zeigt die Hilfe, statt das Modul `help` zu prüfen. Vorstände sehen beim schnellen Klick auf „Austritt zurücknehmen“ eine Rückfrage ohne den Satz zum Konto. Eine Wiederherstellung per `vos-core recover` scheitert beim Einlösen, wenn inzwischen ein Austritt eingetragen wurde. Danach gilt dieselbe Hilfe-Regel in allen drei Programmen, die Rückfrage ist vollständig, und die Wiederherstellung gelingt auch dann (nur ohne `admin`).

## Umfang
1. **CLI `vos-core`** (`core/cmd/vos-core/`): Nach einem Unterbefehl zeigen nur `-h` und `--help` die Hilfe. Das bloße `help` ist dort ein gewöhnliches Argument. Betroffen sind die Prüfungen in `modulehealth.go`, `auditverify.go`, `inboxverify.go`, `configcmd.go`, `external_login.go`, `ingress.go`, `backup.go`, `oidc_client.go` und `tls.go`. Ein kleiner Helfer (etwa `isFlagHelp(arg string) bool` in `main.go`, wie in `core/cmd/vos`) ersetzt die verstreuten Listen. Auf oberster Ebene bleibt `vos-core help` unverändert.
   - Folge: `vos-core module-health help` prüft das Modul `help` (unbekanntes Modul: Exit 2 laut bestehender Regel). Bei `audit|inbox|tls|config|backup|oidc-client|ingress|external-login help` wird `help` zum unbekannten Unterbefehl, mit dem bestehenden Fehlerweg und Exit 2. Bei `recover` gilt das schon heute; im Test absichern.
   - Tabellentest in `main_test.go` (bzw. neben den Unterbefehlen): je Unterbefehl `-h`/`--help` → Exit 0, `help` → nicht die Hilfe mit Exit 0.
2. **Oberfläche Mitglied bearbeiten** (`web/app/src/pages/member-edit.tsx`, `web/app/src/components/member-form.tsx`): `AccessSection` meldet `hasAccount` als `boolean | undefined`. Der Wert ist `undefined`, solange die Konten- und Einladungsabfrage lädt. `hidden` und `error` gelten als bekannt und melden `false`, die Rückfrage hat dann den neutralen Text. Solange der Wert `undefined` ist, bleibt der Knopf „Austritt zurücknehmen“ `aria-disabled`, und ein Klick öffnet keine Rückfrage. Neue Texte gibt es nicht.
3. **Wiederherstellung beim Einlösen** (`core/cmd/vos-core/main.go`, `RecoveredHook`): Ein Austritt kann zwischen Ausstellen und Einlösen des Links eingetragen werden. Dann schlägt `rolesSvc.Assign(…, admin)` mit `roles.ValidationError{principal: member_leaving}` fehl (`errors.As`). Der Hook vergibt `admin` in diesem Fall nicht und gibt `nil` zurück: Die Person ist mit dem neuen Passkey angemeldet. Dazu kommt eine slog-Warnung ohne Konto-ID, Name und Datum, etwa „recovered an account, but it cannot become admin: its member has a leaving date; run `vos-core recover --account <id>` for another account“. Andere Fehler bleiben Fehler wie bisher. Die Prüfung beim Ausstellen (`leavingHint`/`leftHint`) bleibt unverändert.
4. **Doku:** `CONTRIBUTING.md` „Befehle“ erhält gegebenenfalls `vos-core module-health help` als Beispiel. `docs/rollen.md` bzw. `docs/datenschutz/anmeldung.md` bekommen einen Satz zum Einlösen nach eingetragenem Austritt. `factory/backlog.md` wird mit dem Job markiert (Zeilen „CLI: `vos-core` nimmt `help`…“ und „Mitglieder: Folgen aus austritt-folgen-ab6a“, Letztere nur teilweise, Rest siehe „Später“).
- Annahme: Es ist keine Migration nötig. Die Datenbank-Trigger (0026) bleiben, wie sie sind.

## Nicht im Umfang
- Ausweg ohne Admin, wenn jedes aktive Konto ein Austrittsdatum hat (siehe „Später“).
- Einen schon wirksamen Austritt korrigieren (siehe „Später“).
- Hilfe-Ausgabe auf stdout statt stderr vereinheitlichen; andere niedrige Befunde aus austritt-folgen-ab6a (`roles.account.leaving` ohne Knopf, Import-Reihenfolge).

## Akzeptanzkriterien
1. `vos-core module-health help` zeigt nicht die Hilfe mit Exit 0. Es behandelt `help` als Modul-ID (Test: Ausgabe nennt unbekanntes Modul, Exit ≠ 0).
2. `vos-core module-health --help` und `-h` zeigen die Hilfe mit Exit 0. Dasselbe gilt für jeden anderen Unterbefehl mit Hilfe (Tabellentest).
3. `vos-core <unterbefehl> help` endet für jeden Unterbefehl aus `coreUsage` außer `version`/`help` nicht mit Exit 0 und Hilfe (Tabellentest).
4. `vos-core help`, `-h` und `--help` verhalten sich unverändert (bestehender Test bleibt grün).
5. vitest: Solange die Konten-Abfrage hängt, ist „Austritt zurücknehmen“ `aria-disabled`, und ein Klick öffnet keinen Dialog. Nach Laden mit Konto enthält die Rückfrage `members.leave.cancelTextAccount`. Ohne Recht (`hidden`) oder bei Fehler ist der Knopf bedienbar, und der Text ist neutral.
6. Go-Test (Wiring): `recover` stellt den Link ohne Admin aus, danach wird für das Mitglied ein künftiger Austritt eingetragen, dann wird der Link eingelöst. `RecoverFinish` gelingt mit Sitzung, das Konto hat kein `admin`, und das Prüfprotokoll enthält `auth.recover_used`, aber kein `role.assign`. Die Logausgabe enthält weder Konto-ID noch Name noch Datum.
7. Ohne Austritt wird das Konto beim Einlösen wie bisher `admin` (bestehender Test grün).
8. `./scripts/check` ist grün.

## Sicherheit & Datenschutz
- Die Rechte bleiben unverändert: Der Hook vergibt bei Austritt nichts, er lässt nur einen Schritt aus. Trigger 0026 und `Assign` bleiben die Sperre. Es gibt keinen neuen Weg zu `admin`.
- Das Log nennt beim übersprungenen `admin` keine personenbezogenen Daten und keine Konto-ID (wie die bestehende Push-Warnung im Hook).
- Die CLI-Änderung macht `help` als Modul-ID wieder ansprechbar. Es entstehen keine neuen Rechte, `module-health` prüft den Aufrufer weiterhin wie bisher.
- Die Oberfläche lädt keine zusätzlichen Daten. `hasAccount` bleibt nur mit `core.accounts.read` wahr.

## Bedienung
- Es gibt keinen Assistenten. Der Knopf „Austritt zurücknehmen“ ist während des kurzen Ladens nur gesperrt (`aria-disabled`, kein Fokusverlust). Es gibt keine neuen i18n-Schlüssel.

## Vorbild
- Die eigene Regel aus `core/cmd/vos` und `core/cmd/vos-supervisor` (`isFlagHelp`, Job sammel-werkzeuge-sdk-9d3f), siehe CONTRIBUTING.md „Befehle“.

## Später
- **Ausweg ohne Admin bei lauter Austritten:** Kein Konto hat `admin`, jedes aktive Konto hat ein Austrittsdatum, und niemand hat `core.members.write` mit ausreichenden Rollenrechten. Vorschlag: `vos-core recover --cancel-leave --account <id>` nimmt einen künftigen Austritt als Betreiber zurück (Prüfprotokoll `member.leave_cancel`, Akteur `system/operator`) und stellt danach den Link aus. Dafür ist eine Sicherheitsentscheidung nötig: Der Betreiber umgeht dabei die Leave-Guard-Prüfung. Bei schon wirksamem Austritt bleibt nur ein neues Konto per CLI-Einladung.
- **Wirksamen Austritt korrigieren:** Ab dem Austrittstag ist das Konto endgültig gesperrt und `CancelLeave` liefert `409 member_left`. Eine Korrektur braucht einen geführten Weg (Austritt entfernen, Konto löschen und neu einladen) oder ein geändertes Datenmodell. Das ist eine eigene Spec.
- Entsperr-Dialog: gemerkte Rollen bei `memberLeftOn` vorab abwählen; `vos members cancel-leave`.
