# i18n Teil c-ii-a: Übersetzer im Kern, Test-Mail und Auskunftsbericht aus JSON

## Ziel
Die Go-Texte des Kerns stehen heute als Maps im Code (`mail/send.go`, `dataexport/report.go`, …) und lassen sich nicht über Weblate übersetzen. Nach diesem Job gibt es im Kern einen kleinen Übersetzer für i18next JSON v4 wie in `web/`, und die ersten zwei Textquellen (Test-Mail, Auskunftsbericht) kommen aus `core/internal/i18n/locales/<code>.json`. Die Ausgaben bleiben byteweise gleich; nur die Quelle der Texte wandert.

## Umfang
- **Locale-Dateien:** `core/internal/i18n/locales/<code>.json` für alle 25 `i18n.Codes`, verschachteltes i18next JSON v4. `de.json` und `en.json` vollständig, die übrigen 23 als `{}`. Eingebunden per `//go:embed locales/*.json`. Namensräume: `mail.test.subject`, `mail.test.body`, `dataexport.<schlüssel>` (die heutigen Schlüssel aus `texts`, Punkte werden zu Verschachtelung).
- **Schlüsselkonflikt:** `file.files_incomplete` und `file.files_incomplete.core` gehen verschachtelt nicht zusammen. **Annahme:** der zweite heißt künftig `dataexport.file.files_incomplete_core`; das Template wird angepasst.
- **Übersetzer in `core/internal/i18n`** (nur Standardbibliothek):
  - `T(lang, key string, vars map[string]string) string` – Rückfall `lang` → `en` → `de`; fehlt der Schlüssel überall, kommt der Schlüssel zurück (und ein Test schlägt fehl, siehe AK 3).
  - `Lookup(lang, key string) (string, bool)` mit derselben Rückfallkette, aber `false` statt Schlüssel, wenn nichts gefunden wird, damit `enumText` weiter „Wert selbst, wenn unbekannt“ kann.
  - `Plural(lang, key string, n int, vars)` – wählt `key_<form>` nach CLDR; feste Tabelle mindestens für `de`/`en` (`one` bei n == 1, sonst `other`), andere Sprachen fallen auf `other` zurück. `{{count}}` wird gesetzt. Heute noch ohne Aufrufer, aber getestet.
  - Platzhalter `{{name}}` (ohne Leerzeichen, wie `scripts/i18ncheck`); unbekannte Platzhalter bleiben stehen. Kein HTML-Escaping im Übersetzer – das macht weiter `html/template` an der Aufrufstelle.
  - Laden einmal beim Start (`sync.Once` oder Paket-`init`); kaputte eingebettete Datei → `panic` (Build-Fehler, kein Laufzeitfall).
- **`mail/send.go`:** `testTexts` entfällt; `SendTest` holt Betreff und Text über `i18n.T`. Verhalten bei `lang`: wie heute nur `de`/`en`, alles andere → `de` (der Rückfall auf `de` bleibt hier bewusst, weil die Oberfläche `lang` heute so schickt).
- **`dataexport/report.go`:** `texts` entfällt; Template-Funktionen `t`, `tf`, `label`/`enumText` nutzen `i18n`. `tf` mit `%s` wird zu Platzhaltern (`contactText` → `{{club}}`, `contactAddress` → `{{address}}`); `tf` heißt dann `tv` und nimmt Paare Name/Wert. Der Bericht wird weiter genau in `de` und `en` erzeugt (`collect.go` unverändert). Das Datumsformat in `date` bleibt im Code.
- **`scripts/check`:** `i18ncheck` bekommt zusätzlich `core/internal/i18n/locales`.
- **`CONTRIBUTING.md`, Abschnitt „Übersetzen“:** Ordner aufnehmen; Weblate-Komponente `core` (Dateimaske `core/internal/i18n/locales/*.json`, Basis `en.json`, Vorlage `en.json`) in die Tabelle. `docs/architektur.md` Abschnitt Sprachen: ein Satz zum Kern-Ordner.

## Nicht im Umfang
- `ropa/markdown.go`, `ropa/toms.go`, `records.go` (`records.Text`), `oidc/errorpage.go`, `ingress/page.go`, `notify` – siehe „Später“.
- Auskunftsbericht in weiteren Sprachen als de/en, Test-Mail in Kontosprache statt `?lang`.
- `records.Text{De, En}` als Datentyp: bleibt, weil Module ihr Verzeichnis über `vos-records` mit `de`/`en` liefern (Vertrag, nicht UI-Text).
- Keine Migration, keine neue API.

## Akzeptanzkriterien
1. **Golden-Test vorher/nachher:** Vor dem Umbau wird ein Test geschrieben, der `renderReport` für `de` und `en` mit festen Daten (alle Status, alle `file.*`, Konto/kein Konto, Modul mit Fehler, Kontaktadresse) und `buildMessage`/Test-Mail-Text für `de`/`en` gegen Dateien in `testdata/` vergleicht. Die Golden-Dateien werden im ersten Commit erzeugt und danach **nicht** geändert; nach dem Umbau ist der Test grün.
2. Go-Test (tabellengetrieben) `i18n.T`: Treffer in `de`; Schlüssel nur in `en` bei `lang=fr` → en-Text; nur in `de` → de-Text; unbekannter Schlüssel → Schlüssel; Platzhalter ersetzt, unbekannter bleibt `{{x}}`; unbekannte Sprache `xx` → `en`.
3. Go-Test: jeder Schlüssel, den `report.go` und `send.go` verwenden (auch die per `printf` gebildeten aus den bekannten Status-/Abschnittslisten), existiert in `de.json` und `en.json`.
4. Go-Test `Plural`: `de`/`en` mit 0, 1, 2 → `_other`, `_one`, `_other`; `pl` ohne eigene Formen → `_other` aus `en`.
5. `go run ./scripts/i18ncheck core/internal/i18n/locales` ist grün (de 100 %, en 100 %, 23 × 0 %); `./scripts/check` ist grün.
6. `grep` findet in `mail/send.go` und `dataexport/report.go` keine deutschen oder englischen Fließtexte mehr außer Kommentaren und dem Datumsformat.

## Sicherheit & Datenschutz
- Keine neuen personenbezogenen Daten, keine neue Verarbeitung; Verzeichnis und Löschfristen unverändert.
- Platzhalterwerte (Vereinsname, Kontaktadresse) werden weiter von `html/template` escapt; der Übersetzer gibt Rohtext zurück. Ein Test aus `TestReportEscapesModuleTexts` sichert das ab (ggf. um einen Vereinsnamen mit `<` ergänzen).
- Übersetzungen sind Daten aus Weblate (Lieferkette): sie gelangen nur per Pull Request ins Repo; `i18ncheck` verhindert fremde Platzhalter. HTML in Übersetzungen wird escapt, nicht ausgeführt.
- Paket `i18n` bleibt kernintern (`core/internal`); Module bringen eigene Texte mit.

## Vorbild
Home Assistant: Backend-Texte als JSON je Sprache (`translations/<lang>.json`), Platzhalter `{name}`, Rückfall auf Englisch, gepflegt über eine Übersetzungsplattform. Übernommen: Texte als Daten statt Code, eine Datei je Sprache, Rückfallkette. Format wie in unserem `web/` (i18next JSON v4), damit Weblate eine Konfiguration für alles hat.

## Später
- **c-ii-b:** `ropa/markdown.go` und `ropa/toms.go` (`labels`) auf den Übersetzer; Verzeichnis in Vereinssprache.
- **c-ii-c:** Texte in `records.go` (Kern-Verarbeitungen) als Locale-Schlüssel statt `records.Text`-Literale; `oidc/errorpage.go`, `ingress/page.go` mit Sprache aus `Accept-Language`.
- **c-ii-d:** Test-Mail und künftige Mails in `accounts.language` (Rückfall Vereinssprache), Auskunftsbericht zusätzlich in der Kontosprache, wenn diese weder de noch en ist.
- `notify/settings.go`: enthält nur Modulnamen aus Manifesten (`de`/`en`-Rückfall), kein eigener Text – mit „Modul-Namen im Manifest für alle Sprachen“ zusammen angehen.
