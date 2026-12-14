## Runde 1
Status: FERTIG
Commits: 4696234 vos stand plan: offline transport plan from two stands
Geändert:
- `core/internal/stand/plan.go`: neue reine Funktion `Plan(target, current) Result` (nur Standardbibliothek, nutzt `normalize`/`Diff`/`namePattern` des Pakets) mit `Steps`/`Blockers`/`Notes`, eigener Kalenderversion-Parser (`releasePattern` wie `scripts/release`: `20YY.M.N`, Monat 1–12, keine führenden Nullen, N ≤ 9 Stellen), `IsRelease`/`IsID` für die CLI.
- `core/internal/stand/plan_test.go`: tabellengetrieben, 21 Fälle (Reihenfolge, nur Modul-Updates, nur in Produktion, alle fünf Hindernisse, Shell-/Steuerzeichen in Version und Rollenname, führende Nullen, `modules: null` je Seite, Determinismus, Eingaben unverändert) und `TestIsRelease`.
- `core/cmd/vos/stand.go`: `vos stand plan <ziel> <ist>` offline wie `diff`; nummerierte Schritte mit Befehlen, `blocked:`, `note:`; `exitStatus` (1 Plan, 3 Hindernisse); `readStand` nennt jetzt den Befehl (`stand diff`/`stand plan`) in der Meldung.
- `core/cmd/vos/main.go`: nur Hilfe-Text (plan-Zeile, `--url`-Absatz, Exit-Codes) und ein `case errors.As(err, &es)` in `exitCode` – bewusst minimal wegen des parallelen Jobs an `describe`/Fehlermeldungen.
- `core/cmd/vos/stand_test.go` + `testdata/stand-plan.golden`, `testdata/stand-plan-blocked.golden`: Golden-Ausgabe (Plan mit Exit 1, umgekehrt blockiert mit Exit 3) und Tabelle der Exit-Codes inkl. jedes Hindernisses über die CLI, Shell-Zeichen in der Version, Steuerzeichen/`; rm -rf /` im Rollennamen, nie `vos-supervisor remove`.
- `docs/stand.md` Abschnitt „Transport planen“ (Begriff, Reihenfolge mit Rückweg je Schritt, Hindernisse, Exit-Codes, sichere Ausgabe), `docs/cli.md` Zeile + Exit-Code 3, `docs/architektur.md` Abschnitt 8 Ist-Stand.
Prüfungen: ./scripts/check – grün (inkl. web nach `pnpm install --frozen-lockfile`; im ersten Lauf schlug `web/app/src/pages/admin-terminal.test.tsx` einmal per Zeitlimit unter Last fehl, einzeln 3/3 grün, zweiter Gesamtlauf grün; Datei nicht angefasst). Protokoll: WT/.cache/check.log
Review-Punkte: – (Runde 1)
Hinweise für Reviewer:
- Zusätzlicher sechster Grund `invalid_id` (nicht in der Spec): `Plan` ist öffentlich und prüft IDs/Schlüssel selbst, damit seine Zusage „nur gültige IDs in Befehlen“ auch für Stände gilt, die nicht über `Decode` kamen. Aus Dateien tritt er nie auf. Zusätzlich prüft `stepLines` in der CLI vor jeder Befehlszeile noch einmal `IsID`/`IsRelease`.
- `modules_unknown` blockiert, sobald eine Seite `null` hat (je Seite ein Eintrag); `[]` ist nicht unbekannt.
- Neuere Kernversion mit anderem Schema ist kein Hindernis (Schema folgt der Version); `schema_differs` nur bei gleicher Version.
- `digest_differs` nur bei gleicher Version; ein Update mit anderem Digest ist normal.
- Hinweise bleiben auch bei Hindernissen sichtbar; Schritte nicht. Notizen sind nach Pfad sortiert (`config.*`, `modules.*`, `roles.*`), mehrere Rechte-Änderungen einer Rolle ergeben eine Notiz.
- Der `verify`-Schritt nennt `vos stand show --out` nur im Text, nicht als Befehl mit Dateinamen, damit kein vom Nutzer übergebener Pfad in eine Befehlszeile gerät; als Befehl steht nur `vos-supervisor list`. Die Kopfzeile nennt die Dateinamen roh wie bei `diff`.
- `sudo apt install vereinos=<version>` folgt der Spec, obwohl `docs/installation.md` Updates heute über die geladene `.deb` beschreibt; der Rückweg-Text in `docs/stand.md` verweist auf das Kern-Backup.

## Runde 2
Status: FERTIG
Commits: e3d9177 vos stand plan: install the core from a checked .deb
Geändert:
- `core/cmd/vos/stand.go` (`stepLines`): `core_update` gibt kein `sudo apt install vereinos=<version>` mehr aus. Die Beschreibung nennt das echte Vorgehen (signiertes `vereinos_<version>_<arch>.deb` mit `SHA256SUMS` und `SHA256SUMS.sig` laden, mit `ssh-keygen -Y verify` und `sha256sum -c` prüfen wie in `docs/installation.md#update`), als Befehl folgt `sudo apt-get install ./vereinos_<version>_<arch>.deb`. Im Dateinamen steht nur die geprüfte Version. Die Architektur wird nicht geraten, sondern bleibt der Platzhalter `<arch>`, sodass ein ungeändertes Kopieren in der Shell fehlschlägt und nichts installiert. Der `verify`-Text nennt jetzt drei nummerierte Handlungen: Stand neu speichern, Plan erneut prüfen, Liste kontrollieren.
- `core/cmd/vos/stand_test.go`: Der Golden-Test prüft, dass `apt install vereinos=` nie in der Ausgabe steht. Der Fall „module update without core“ prüft `apt-get`/`vereinos_` statt `apt install`.
- `core/cmd/vos/testdata/stand-plan.golden`: neu erzeugt.
- `docs/stand.md`: Das Beispiel entspricht dem Golden. In der Tabelle steht bei `core_update`, dass es noch kein APT-Repository gibt, mit Verweis auf [Update](installation.md#update), dem Befehl und der Erklärung zu `<arch>`. Bei `verify` stehen drei Handlungen und warum nur der letzte Befehl fertig dasteht. Beim Rückweg von `module_install` steht „von Hand …; der Plan selbst gibt nie `remove` aus“ (Code-Review, niedrig 2).
Prüfungen: ./scripts/check – grün (Protokoll WT/.cache/check-r2.log)
Review-Punkte:
- UX 1 (hoch, APT-Befehl): behoben, wie oben beschrieben.
- UX 2 (niedrig, verify als Handlungen): behoben, die Handlungen sind nummeriert 1) bis 3).
- Code 1 (niedrig, Fehlerpfad in `stepLines`): bewusst nicht geändert. Der Fall tritt laut Vertrag von `Plan` nie auf, und das Review verlangt keine Änderung.
- Code 2 (niedrig, `remove` als Rückweg in der Doku): Der Text stellt jetzt klar, dass das ein Schritt von Hand ist und nicht Teil des Plans.
Hinweise für Reviewer: Die `core_update`-Beschreibung ist eine lange Zeile, so wie `verify`. Das kurze Verfahren steht dort, der vollständige, getestete Block steht nur in `docs/installation.md`, damit es keine zweite Fassung gibt, die von ihm abweicht. `docs/architektur.md:139` („`apt install vereinos` aus dem Projekt-Repository“) beschreibt das Zielbild und stammt nicht aus diesem Job. Ich habe die Zeile nicht angefasst.
