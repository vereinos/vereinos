## Runde 1
Status: FERTIG
Commits:
- 2365c8f Add golden tests for the access report and the test mail
- d45e757 Move core texts of test mail and access report to locale files

Geändert:
- `core/internal/dataexport/report_golden_test.go`, `testdata/report-{full,noaccount}-{de,en}.golden.html` (Commit 1): Golden-Test für `renderReport` mit allen Abschnitten, Abschnitts-/Modul-/Datei-Status, Konto/kein Konto, Modul mit Fehlercode, v1/v2/fehlendem Verzeichnis, unbekannten Enum-Werten, Kontaktadresse, `<` in Vereinsname/Person/Dateiname; `records.Core` wird im Test durch ein festes Doc ersetzt, damit Textänderungen an Kern-Verarbeitungen (z. B. durch ki-gateway) die Golden-Dateien nicht berühren.
- `core/internal/mail/send_golden_test.go`, `testdata/testmail-{de,en}.golden.eml` (Commit 1): ganze Test-Mail über `SendTest` und den Fake-SMTP-Server mit fester Zeit, Message-ID maskiert; `fr` und `""` gegen die de-Datei. In Commit 2 nur um `TestTestMailTextsExist` ergänzt.
- `core/internal/i18n/translate.go`: Übersetzer (`T`, `Lookup`, `Plural`, `Has`), `//go:embed locales/*.json`, Laden beim Paket-Start, kaputte Datei → `panic`; Rückfall lang → en → de, leere Texte zählen als fehlend; `{{name}}` in einem Durchgang ersetzt (Werte werden nicht erneut gefüllt), unbekannte bleiben stehen; Plural-Tabelle de/en, sonst `other`.
- `core/internal/i18n/translate_test.go`: AK 2 und 4 tabellengetrieben gegen einen Test-Katalog aus `fstest.MapFS`, dazu Ladefehler, ein Locale je `Codes`, de/en mit gleichen Schlüsseln.
- `core/internal/i18n/locales/*.json`: 25 Dateien; de/en aus den alten Maps erzeugt (80 Bericht-Schlüssel + 2 Mail-Schlüssel), Rest `{}`.
- `core/internal/dataexport/report.go`: `texts` entfernt; `t`/`enumText` über `i18n` mit Namensraum `dataexport.`; `tf` → `tv` (Paare Name/Wert, `{{club}}`, `{{address}}`); `file.files_incomplete.core` → `file.files_incomplete_core`.
- `core/internal/dataexport/report_texts_test.go`: AK 3 (Literal-Schlüssel per Regex aus `report.go`, dazu Abschnitte aus `sectionRecords`, Status aus `rank`/`Part*`, Zähler, Kategorien, Garantien) und Escaping der Platzhalterwerte.
- `core/internal/mail/send.go`: `testTexts` entfernt, `SendTest` nimmt `i18n.T`, `lang` außer `en` → `de`.
- `scripts/check`: i18ncheck auch für `core/internal/i18n/locales`.
- `CONTRIBUTING.md` („Übersetzen“: Ordner, Rückfall des Kerns, Prüfbefehl, Weblate-Komponente `core`), `docs/architektur.md` (Sprachen: ein Satz zum Kern-Ordner).

Prüfungen: ./scripts/check – grün (inkl. web). `i18ncheck core/internal/i18n/locales`: de 100 %, 23 × 0 % (en ist Basis). Golden-Dateien seit Commit 1 unverändert (`git diff 2365c8f -- '*/testdata/*'` leer).

Review-Punkte: – (Runde 1)

Hinweise für Reviewer:
- Commit 1 wurde vor dem Umbau erzeugt; danach habe ich ihn nur per `--amend` um `gofmt` am Testcode ergänzt, nie die Golden-Dateien.
- `Plural` bestimmt die Form aus der angefragten Sprache (pl → immer `other`) und sucht `key_<form>`, dann `key_other` mit der Rückfallkette – so verlangt es AK 4 („pl → _other aus en“), auch für n = 1.
- `Has` ist neu exportiert (ohne Rückfall), damit AK 3 in den Paketen `dataexport` und `mail` je Sprache prüfen kann.
- `enumText` nutzt jetzt die Rückfallkette; da der Bericht nur in de/en erzeugt wird und beide vollständig sind, ändert das nichts.
- AK 6: `grep -P '[äöüß]|\b(the|and|your|Diese|Ihre|Daten)\b'` ohne Kommentarzeilen findet in `send.go` und `report.go` nichts.
- Nicht angefasst: `records.go`, `clubexport`, `core/cmd/vos`, `factory/backlog.md`.

## Runde 2
Status: FERTIG
Commits:
- d69052f Pick the plural form from the language that has the text

Geändert:
- `core/internal/i18n/translate.go`: `plural` geht die Kette lang → en → de durch und nimmt die erste Sprache mit `key_other`; deren CLDR-Regel wählt die Form, fehlt die Form dort, gilt deren `key_other` (wie `web/topbar/src/i18n.ts`). `pluralForm` kennt zusätzlich `fr` (0 und 1 → `one`), damit der Fall „Sprache mit eigenen Formen“ eine Regel hat, die sich von en unterscheidet. Doc-Kommentar von `Plural` angepasst.
- `core/internal/i18n/translate_test.go`: `TestPlural` als benannte Untertests; pl/xx ohne eigene Texte → en-Text mit en-Form (`pl`, 1 → „1 item“); fr mit eigenen Texten → fr-Form (0 und 1 → `_one`); de mit `things_other` ohne `things_one` → eigenes `_other` statt en-`_one`; fr ohne Schlüssel → en-Form.

Prüfungen: ./scripts/check – grün (Protokoll `.cache/check-r2.log`). Golden-Dateien unverändert (`git diff 2365c8f -- '*/testdata/*'` leer).

Review-Punkte:
- review-code-1 [mittel] Pluralform nach angefragter statt liefernder Sprache: behoben wie vom Orchestrator entschieden.
- review-security-1: keine Befunde.

Abweichung von spec.md AK 4: Die Spec verlangt „`pl` ohne eigene Formen → `_other` aus `en`“. Jetzt liefert `pl` den `en`-Text mit `en`-Grammatik, also für n = 1 `_one` („1 item“), für n ≠ 1 `_other`. Grund: Entscheidung des Orchestrators nach review-code-1, gleiches Verhalten wie `web/topbar`; die wörtliche AK hätte „1 items“ ausgeliefert.

Hinweise für Reviewer:
- Eine Sprache gilt als „liefernd“, sobald sie `key_other` hat; eine Sprache mit nur `key_one` wird übersprungen (wie in `web/topbar`).
- Die `fr`-Regel ist die einzige neue Pluralregel; weitere Sprachen bleiben bei `other`, bis sie Texte bekommen.
