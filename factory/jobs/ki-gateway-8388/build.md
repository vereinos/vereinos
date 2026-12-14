## Runde 1
Status: FERTIG
Commits: 23b12ab Add AI gateway core package with CLI setup and import.mapping
Geändert:
- `core/internal/ai/ai.go` – Service, Run/Test, Grenzen (60 s, 32/64 KiB, Semaphor 2 → ErrBusy), Fehler, ein `ai.call`-Eintrag je Aufruf
- `core/internal/ai/provider.go` – `provider`-Interface, Typ `openai` (`/chat/completions`, `temperature: 0`, `response_format: json_object`, Bearer nur mit Schlüssel), eigener Client ohne Proxy/Weiterleitungen, Adressregel in `net.Dialer.Control` und beim Setzen
- `core/internal/ai/tasks.go` – Aufgabe `import.mapping` (Überschriften pseudonymisiert, Werte nur als Form via `Shape`, strenge Antwortprüfung), interne Aufgabe `test`, `SuggestMapping`
- `core/internal/ai/settings.go` – Einrichtung laden/setzen/entfernen, Validierung (Land, Garantie, Aufgaben, URL), AES-GCM-Versiegelung (HKDF info `vereinos ai api key v1`, AAD `ai_settings`), Audit `ai.settings.set|remove`
- `core/internal/ai/record.go` – Record `ai_requests` aus der Einrichtung (processor/internal, Übermittlung bei Drittland)
- `core/internal/ai/pseudo/pseudo.go` – Pseudonymizer (E-Mail, IBAN mit Prüfziffer, Telefon, bekannte Werte), `Restore`, `ValidIBAN`
- `core/internal/ai/*_test.go`, `pseudo/pseudo_test.go` – alle Akzeptanzkriterien gegen httptest-Fakes auf 127.0.0.1, ohne Netz
- `core/internal/store/migrations/0035_ai_settings.sql` – Tabelle `ai_settings` (eine Zeile)
- `core/internal/records/records.go` (+Test) – Kern-Record `ai_requests` am Ende, Konstante `AIRecordID`
- `core/internal/ropa/ropa.go` (+Test) – optionales `Options.AI`; `build` ersetzt den Record in einer Kopie von `records.Core`
- `core/cmd/vos-core/aicmd.go` (+Test) – `vos-core ai set|show|remove|test`
- `core/cmd/vos-core/main.go`, `records_wiring.go` – Dispatch, Hilfe, `ai.Service` im Kern für das Verzeichnis
- `docs/datenschutz/ki.md` (neu), `docs/architektur.md` Abschnitt 6 (nur Ist-Stand ergänzt, Zielbild unverändert), `docs/datenschutz/verzeichnis.md`, `docs/datenschutz/pruefprotokoll.md`, `docs/cli.md`, `docs/konfiguration.md` (Ausgehende Verbindungen)
Prüfungen: ./scripts/check – grün (web übersprungen, da kein pnpm/node_modules im Worktree; keine Oberfläche geändert)
Review-Punkte: – (Runde 1)
Hinweise für Reviewer:
- Abweichungen/Entscheidungen: (1) Zusätzlich `ErrTimeout` und `ErrInvalidInput` neben den vier Fehlern der Spec; `ErrBusy` wie in der Spec. (2) Neben „http nur Loopback/privat“ sind link-lokale (169.254.0.0/16, fe80::/10), Multicast- und unspezifizierte Adressen auch für https gesperrt (Härtung gegen Metadaten-Dienste). (3) `--safeguard` ist für EU/EWR und `local` ein Fehler statt still ignoriert. (4) `set` ersetzt die ganze Einrichtung; ohne `--api-key-stdin` ist danach kein Schlüssel gesetzt. (5) Ohne Einrichtung oder bei nicht freigegebener Aufgabe gibt es keinen `ai.call`-Eintrag (es findet kein Aufruf statt); `busy`, `too_large` (Anfrage) werden dagegen protokolliert. (6) Antworten mit `null`/`""` für ein Zielfeld gelten als „keine Spalte“, nicht als ungültig. (7) Lässt sich der Prüfprotokoll-Eintrag nicht schreiben, wird das Ergebnis zurückgehalten.
- Der Record zeigt den Anbieter auch dann, wenn der Schlüssel nicht entschlüsselbar ist (die Einrichtung besteht weiter, es fließen nur keine Daten).
- Grenze der Pseudonymisierung: Eine Überschrift, die selbst ein Name ist (Datei ohne Kopfzeile), wird nicht als Name erkannt; steht in `docs/datenschutz/ki.md`. Die Werte gehen in jedem Fall nur als Form hinaus.
- Für den Akzeptanztest 1 zählt ein `dialHook` jede Verbindung; die DNS-Auflösung beim Setzen ist in Tests durch einen Stub ersetzt (`localhost`, `llm.lan`, `mixed.example`), es gibt keinen Netzzugriff.
- `records.go`/`ropa.go` nur minimal berührt (Record anhängen, `Options.AI` + Kopie); `dataexport` nimmt `ai_requests` nicht in die Auskunft auf.

## Runde 2
Status: FERTIG
Commits: 1dc8301 Send data-like headers as placeholders; restrict country local
Geändert:
- `core/internal/ai/tasks.go` – `MappingInput.Known`; `task.known` reicht bekannte Werte an `pseudo.New`; `looksLikeData`/`squeeze`: Überschrift ohne bekanntes Synonym mit Ziffern oder mit der verdichteten Form eines Beispielwerts ihrer Spalte geht als ganzer Platzhalter hinaus
- `core/internal/ai/ai.go` – `call` legt den Pseudonymizer mit den bekannten Werten der Aufgabe an
- `core/internal/ai/pseudo/pseudo.go` (+Test) – `Whole`: ein Platzhalter für den ganzen Wert, `Restore` greift weiter
- `core/internal/clubimport/clubimport.go` (+Test) – `KnownHeader` (Synonym-Prüfung für das Gateway)
- `core/internal/ai/settings.go`, `core/cmd/vos-core/aicmd.go` – `--country local` nur bei Loopback/privater Adresse (`checkPlainHost`), sonst `country=local_public_host` mit eigener Meldung
- `core/internal/ai/ai_test.go`, `settings_test.go`, `core/cmd/vos-core/aicmd_test.go` – Tests: Liste ohne Kopfzeile (`Anna;Müller;01.02.1980;aktiv`, kein Wert im Anfragekörper, Rückmapping auf „Anna“/„Müller“, 4 Pseudonyme), Tabelle der Überschriftenregel, `Known`, `local` mit öffentlicher https-Adresse/IP/gemischtem Namen abgelehnt, `local` mit privatem https-Namen erlaubt, CLI-Meldung
- `docs/datenschutz/ki.md`, `docs/cli.md` – Regel für datenähnliche Überschriften, `Known`, neue Grenze, Einschränkung von `local`
Prüfungen: ./scripts/check – grün (web übersprungen, kein pnpm/node_modules im Worktree; Protokoll .cache/check-r2.log)
Review-Punkte:
- Security 1 [mittel] Kopfzeilen im Klartext – behoben (Regel wie vorgeschlagen plus `Known []string`)
- Security 2 [niedrig] `--country local` mit öffentlichem Anbieter – behoben
- Code-Review: keine Befunde
Hinweise für Reviewer:
- Die Regel pseudonymisiert im Zweifel auch harmlose Überschriften (z. B. „Ort“ über Ortsnamen: beide `Aa`); das ist gewollt und in ki.md genannt. Bekannte Synonyme (`Vorname`, `Status` …) bleiben immer im Klartext.
- Verbleibende Grenze (ki.md): ein Name als Überschrift, der weder in `Known` steht noch die Form eines Beispielwerts hat, geht im Klartext hinaus.
- Der Test „safeguard for local“ nutzt jetzt `https://llm.lan/v1`, weil die öffentliche Beispieladresse mit `local` schon an der Land-Prüfung scheitert.
- `Known` wird nicht weiter begrenzt; jeder Wert wird über `regexp.QuoteMeta` gesucht.

## Runde 3
Status: FERTIG
Commits: 987bb17 Decide header line as a whole; keep local private at dial
Geändert:
- core/internal/ai/tasks.go – `looksLikeData` (je Spalte) ersetzt durch `headerIsData` (ganze Zeile): Datensatz, wenn keine Beispielzeilen, eine Spalte nur leere Beispielwerte hat oder eine unbekannte Überschrift Ziffern/die verdichtete Form eines Beispielwerts hat; dann gehen alle Überschriften außer `clubimport.KnownHeader` über `Whole`.
- core/internal/ai/ai.go – neue `privateOnly(r)`: `country=local` oder alles außer `https://` (Groß-/Kleinschreibung egal) verbindet nur zu Loopback/privat; `newClient` bekommt das.
- core/internal/ai/provider.go – Parameter `plainHTTP` → `privateOnly`, Kommentare zu `ErrAddressRefused`/`checkPlainHost` angepasst.
- core/internal/ai/settings.go – `checkPlainHost` für `local` nur noch, wenn das Schema nicht `http` ist (bei http prüft `baseURLCode` schon), keine doppelte DNS-Auflösung.
- core/internal/ai/ai_test.go – `TestImportMappingFirstRecord` (Anna-Lena/von Müller über 5× Peter;Schmidt, einzeilige Datei, leere Beispielspalte: kein Name im Körper, `Restore` liefert die Überschriften), `TestHeaderIsData` (Tabelle), `TestImportMappingHeaders` neu auf Zeilenentscheidung, `TestDialRefusesPublicLocal` (local + https + öffentliche Adresse → `ErrAddressRefused`), `TestPrivateOnly`.
- docs/datenschutz/ki.md – Kopfzeilen-Regel und Grenze neu beschrieben (übrig: erste Zeile ohne Ziffern, ohne leere Spalte, ohne Formgleichheit), `local` auch bei https privat beim Verbindungsaufbau; abgebrochener Satz („über Ortsnamen,“) vervollständigt.
Prüfungen: ./scripts/check – grün (Protokoll .cache/check-r3.log; web übersprungen, pnpm fehlt)
Review-Punkte:
- security-2 #1 [mittel] – behoben (ganze Kopfzeile; zusätzlich einzeilige Datei und leere Beispielspalte als Datensatz; Tests wie verlangt).
- security-2 #2 [niedrig] – behoben, strenger als vorgeschlagen: `privateOnly` = local ODER nicht `https://` (fängt auch `HTTP://` in Großbuchstaben ab); Test.
- code-2 #1 [niedrig] – behoben (keine zweite Prüfung bei local+http).
Hinweise für Reviewer: Eine echte Kopfzeile mit nur einer unbekannten Überschrift in Form eines Werts (z. B. „Ort“ über „Chemnitz“) macht jetzt alle unbekannten Überschriften zu Platzhaltern – bewusst strenger, kostet nur Zuordnungsqualität. Ebenso gilt eine Datei ohne Datenzeilen immer als Datensatz.
