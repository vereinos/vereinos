# Import-Dienst 3b: Beispielmodul mit Import-Liste und echter Gesamtlauf

## Ziel
Wer ein eigenes Modul baut, sieht in `templates/module`, wie eine Import-Liste mit Mitgliedsfeld geht. Und der Import-Assistent ist einmal vollständig mit echtem Kern, echtem Supervisor und echtem Modul gelaufen: Bisher spielt im Browsercheck `page.route` die Antworten, in den Go-Tests ein nachgebautes Modul.

## Horst-Probe
- **Was will Horst tun?** „Meine Liste einlesen und mich darauf verlassen, dass nichts doppelt ist und Gelöschtes wirklich weg ist.“
- **Schafft er es ohne Hilfe?** Für ihn ändert sich nichts, die Bedienung bleibt die aus Job 3. Vorlage und Lauf bedient er nie.
- **Was nehmen wir ihm ab?** Das Risiko, dass er als Erster merkt, wenn Kern, Supervisor und Modul nicht zusammenpassen.

## Umfang
**1. Beispielmodul (`templates/module`), nur Standardbibliothek und SDK**
- `module.json`: `contract: 3`, Recht `beispiel.leihgaben.pflegen` (mit Namen de/en), `memory_mb` 64 (eine Anfrage darf 4 MiB haben). Weiter `permissions: []`, `egress: false`.
- Liste `loans` „Leihgaben“/„Loans“: `item_no` (Text, Pflicht, `unique`), `item` (Text, Pflicht), `borrower` (Mitglied, Pflicht, mit `number_headers`), `lent_on` (Datum). Unverfänglich und in vielen Vereinen vorhanden.
- `POST /vos/import/loans/check` und `/save` mit `ValidateImportRequest`, `ParseImportList`, `CheckColumns`. Eigene Zeilenfehler in Alltagssprache: Inventarnummer mit unerlaubten Zeichen, Leihtag in der Zukunft.
- Speicher `loans.json` nach dem Muster von `store.go`: ein Mutex, eine Datei, atomar umbenannt. Das ist die „Transaktion“; der Schlüssel der Map sichert das eindeutige Merkmal. `save` prüft unter der Sperre Recht, Zeilen und `state` neu und schreibt nach 30 Sekunden oder abgebrochener Anfrage nichts mehr. `WriteTimeout` steigt auf mehr als 30 Sekunden. Wer importiert, wird nicht gespeichert.
- Auskunft und Löschung mit `subject_kind=member`: Die Löschung entfernt die ganzen Einträge des Mitglieds. `account` bleibt wie bisher; falscher oder doppelter Wert: `400 invalid`. Neuer Eintrag in `records` mit Zweck und Löschfrist.
- **Manifest im Programm:** `go:embed` reicht nicht nach oben. Darum `manifest.go` im Ordner der Vorlage; `packaging/template_test.go` erlaubt zusätzlich nur den Import des eigenen Modulpfads der Vorlage. `Dockerfile`, `.dockerignore` und README (Schritt 2: Pfad auch im Import ändern) ziehen nach.

**2. SDK ohne neues Etikett (geklärt)**
- **Im Repository: ja.** `replace … => ../../sdk` nimmt den aktuellen Stand, `./scripts/check` baut und testet die Vorlage damit.
- **Kopie außerhalb: nicht mit `sdk/v1.202612.0`.** Dem Etikett fehlen `ParseImportList`, `conformtest.Import` und das Manifest-Feld `imports`. README, Kommentar in `go.mod` und `docs/module-anbieten.md` sagen deshalb: für Import-Listen bis zum nächsten SDK-Etikett `@main`. Diesen Weg nennt die README heute schon für Unveröffentlichtes.

**3. Gesamtlauf `scripts/gesamtlauf` (nur Docker, ein Befehl)**
- **Warum neu:** `browsercheck --core` hat keinen Supervisor, `browsercheck --module` nur den Testkern, und die Integrationstests des Supervisors haben keinen Kern (über `scripts/go-run` werden sie ohne Docker-CLI übersprungen). Wiederverwendet werden das Kern-Image (`Dockerfile.browsercheck`), das Playwright-Image, `web/e2e/src/core.ts` (virtueller Passkey) und das Vorgehen beim Einmal-Code.
- **Aufbau:** `scripts/go-run` baut `vos-supervisor` statisch. Er läuft auf dem PC als aufrufender Benutzer: `serve --allow-rootful --no-pull`, Socket, `--dir` und Katalog in einem eigenen Temp-Ordner (`0700`). Der unveränderte `vos-core` läuft im Container mit derselben Benutzer-ID (so lässt ihn die Prüfung des Sockets zu), mit dem Socket-Ordner unter demselben Pfad und `VOS_SUPERVISOR_SOCKET`, in einem internen Netz ohne Internet.
- **Modul-Image:** aus dem `Dockerfile` der Vorlage in einer Temp-Kopie mit `sdk/` daneben; angepasst werden dort nur `replace` und das Mitkopieren von `sdk`. Der Kern installiert es über seine normale API aus dem Temp-Katalog.
- **Ablauf:** eigene Playwright-Konfiguration und `web/e2e/flows/gesamtlauf/`, eine Ansicht, ohne `page.route`. Die Abläufe von `browsercheck` bleiben gleich.
- **Schutz des Rechners:** Gibt es schon Container, Netz oder Volume von `vos-beispiel`/`vos-mod-beispiel` oder läuft ein zweiter Gesamtlauf, endet das Skript mit Exit 2 und ändert nichts. Dasselbe gilt, wenn ein Container mit dem Label `org.vereinos.role=terminal` läuft: `serve` entfernt beim Start jedes ihm unbekannte Web-Terminal auf demselben Docker, also auch das einer anderen Installation. Es löscht nur Namen, die es selbst angelegt hat, nie per `prune` oder breitem Filter. Am Ende, auch nach Fehler oder Strg+C: `remove beispiel --purge --yes`, Kern, Runner, Netz, Temp-Ordner, Modul-Image und neu entstandene Relay- und Terminal-Images des Supervisors entfernen, Supervisor nur über die eigene PID beenden. Kern- und Runner-Image bleiben als Cache wie beim Browsercheck.
- **Ergebnis:** `.cache/gesamtlauf/<zeit>/report.md`, je Schritt „belegt“ oder „nicht belegt“ mit Anzahlen, ohne Namen, Nummern, Kennungen oder Einmal-Code. Exit 0 grün, 1 Befund, 2 Aufbau gescheitert. Rohe Logs nur im Temp-Ordner.

**4. Doku:** in `sdk/pflicht-endpunkte.md` nur „Seine Oberfläche folgt.“ ersetzen durch „Seine Oberfläche steht unter Verwaltung → Import.“ Dieselbe veraltete Aussage in `docs/architektur.md`; „Beispielmodul“ aus „Später“ in `docs/import.md`; README der Vorlage; Abschnitt zum Gesamtlauf in `docs/browserpruefung.md`; `CHANGELOG.md`.

## Nicht im Umfang
Jede andere Änderung unter `sdk/`, Kern-Code, Kern-Oberfläche, `.claude/`; Oberfläche oder Anmeldung für das Beispielmodul; SQLite in der Vorlage (neue Abhängigkeit); Gesamtlauf in `./scripts/check` oder auf GitHub; SDK-Etikett, Veröffentlichung, Release. Findet der Lauf einen Fehler im Kern, wird er gemeldet, nicht still mitgebaut.

## Akzeptanzkriterien
1. Die Tests der Vorlage bestehen `conformtest.Import` (mit `Raw`) und `conformtest.Run` mit `MemberSubject`, `UnknownMemberSubject`, `RequireRecordsV2`.
2. Tests: Löschen eines Mitglieds lässt fremde Einträge stehen und übersteht einen Neustart; gescheitertes Speichern ändert nichts; nach Fristablauf wird nichts geschrieben; Logs enthalten nach Prüfen, Speichern und Löschen weder Zellen noch Subject, Pseudonym oder `state`.
3. `vos module validate templates/module/module.json` und `packaging` sind grün; ein fremder Import in der Vorlage fällt weiter durch.
4. `scripts/gesamtlauf` belegt in dieser Reihenfolge, die Bedienung im Browser, den Bestand direkt im Volume des Moduls:
   - **Zustimmen:** vorher ist die Liste gesperrt und das Modul leer; danach geht es weiter.
   - **Einlesen:** 3 Zeilen, 2 Mitglieder, eine Zuordnung per Nummer; danach genau 3 Einträge.
   - **Dieselbe Datei noch einmal:** Vorschau „0 neu, 3 vorhanden“, kein Knopf „Einlesen“, der Bestand ist bytegleich. (Doppeltes Speichern trotz Knopf prüft `conformtest.Import`.)
   - **Zurücknehmen:** Die Liste ist wieder gesperrt, eine Vorschau mit Zuordnung ergibt `409 consent_missing`, der Bestand bleibt.
   - **Mitglied löschen (auf Antrag):** trotz zurückgenommener Zustimmung ist die Löschung im Löschprotokoll abgeschlossen; das Pseudonym und die Einträge des Mitglieds kommen im ganzen Volume nicht mehr vor, die des anderen sind unverändert.
5. Der Lauf belegt: Im Volume standen nie Name oder Mitgliedsnummer, auch keine nicht zugeordnete Spalte. Gegenprobe: Der Gegenstand wird dort gefunden, die Suche sieht also etwas. Grenze: Das Volume zeigt, was das Modul gespeichert hat; was über die Leitung geht, sichern die Go-Tests aus Job 2 (`TestOneWayToModule`).
6. In den Logs von Kern, Supervisor, Modul und Relay stehen weder Namen, Nummern, Gegenstände noch Pseudonyme. Kein Log ist leer oder fehlt, sonst gilt der Punkt als nicht belegt.
7. Zweimal hintereinander grün. Danach gibt es keinen Container, kein Netz und kein Volume des Laufs mehr; alle vorher vorhandenen haben dieselbe ID und denselben Zustand. Ein Abbruch mittendrin räumt ebenso auf, ein vorhandenes Volume `vos-mod-beispiel-data` oder ein fremdes Web-Terminal führt zu Exit 2 und bleibt.
8. `git diff main -- sdk` zeigt genau den einen Satz. `./scripts/check` ist grün, ebenso `./scripts/browsercheck --core --flow import-liste`, weil sich das Runner-Image ändert.

## Sicherheit & Datenschutz
- **Kern:** kein neues Recht, keine neue Art gespeicherter oder ausgehender Daten, keine Migration, keine neue Abhängigkeit. Neu ist nur ein Recht im Beispielmodul, das nie veröffentlicht wird.
- **Beispielmodul:** speichert Pseudonym, Inventarnummer, Gegenstand und Leihtag, bis das Mitglied gelöscht wird. Es kennt weder Name noch Mitgliedsnummer.
- **Lauf:** nur erfundene, unverwechselbare Personen. `--allow-rootful` gilt nur für diesen Entwicklungslauf. Der Docker-Socket geht in keinen Container.

## Vorbild
YunoHost prüft Pakete, indem es sie wirklich installiert, benutzt und entfernt. Im eigenen Code: `scripts/browsercheck` (Aufräumen, Bericht) und `TestIntegrationRelay` (echter Supervisor).

## Später
- **Neues SDK-Etikett** mit dem Import, nur mit eigenem Ja des Maintainers. Empfehlung: zusammen mit dem nächsten Release; dann `@main` in README, `go.mod` und `docs/module-anbieten.md` durch das Etikett ersetzen. Bis dahin arbeiten fremde Entwickler für Import-Listen mit einem unveröffentlichten Stand.
- Auskunft über ein Mitglied im Gesamtlauf (hier prüft sie `conformtest.Run`), Gesamtlauf auf GitHub, weitere Module im Gesamtlauf.
