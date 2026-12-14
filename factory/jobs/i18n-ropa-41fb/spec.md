# i18n Teil c-ii-b: Verarbeitungsverzeichnis-Texte aus den Kern-Locale-Dateien

## Ziel
Die festen Texte des Verarbeitungsverzeichnisses (Überschriften und Beschriftungen in `ropa/markdown.go`, Maßnahmen des Kerns in `ropa/toms.go`) stehen heute als Go-Literale und lassen sich nicht über Weblate übersetzen. Nach diesem Job kommen sie über den Kern-Übersetzer `core/internal/i18n` (gebaut in c-ii-a) aus `core/internal/i18n/locales/{de,en}.json`. Markdown und JSON des Verzeichnisses bleiben byteweise gleich.

## Umfang
- **Commit 1 – nur Golden-Tests, kein Produktivcode:** `core/internal/ropa/register_golden_test.go` mit `testdata/register-{de,en}.golden.md` und `testdata/register-{de,en}.golden.json`.
  - Festes `Register` je Sprache, gerendert mit `Markdown` bzw. `json.Marshal`. `records.Core` wird wie in `dataexport/report_golden_test.go` durch ein festes `records.Doc` ersetzt (und per `t.Cleanup` zurückgesetzt), damit Textänderungen an Kern-Verarbeitungen die Golden-Dateien nicht berühren. `TOMs` ist die echte Paketvariable `toms`.
  - Die Daten decken ab: alle drei Fehlerstatus (`unreachable`, `invalid`, `too_large`), Modul in v1 und in v2 (mit und ohne eigene Maßnahmen), alle 5 Empfängerkategorien und alle 4 Garantien aus `vos-records.v2`, ein unbekannter Enum-Wert, keine/eine/mehrere Drittlandübermittlungen, ein Teil ohne Verarbeitungen, Verantwortlicher vollständig mit DSB und unvollständig mit `dpo_appointed=false` (zwei Register oder zwei Fälle je Sprache – Annahme: je Sprache ein Register „voll“ in `.md`/`.json` und ein zweites „leer“ nur als `.md`, Dateien `register-empty-{de,en}.golden.md`), `<`, `|`, `#` in Modul- und Vereinsnamen.
  - Erzeugen über `-update`-Flag oder Umgebungsvariable; danach werden die Golden-Dateien **nicht** mehr geändert.
- **Commit 2 – Umbau:**
  - `de.json`/`en.json` bekommen den Namensraum `ropa` (verschachtelt). Schlüssel = heutige `labels`-Schlüssel, mit diesen Umbenennungen wegen Konflikten beim Verschachteln: Überschrift `toms` → `ropa.toms_title`; `cat:<v>` → `ropa.enum.category.<v>`; `sg:<v>` → `ropa.enum.safeguard.<v>`; Status → `ropa.status.<v>`. Maßnahmen des Kerns unter `ropa.core_toms.<name>` mit `transport`, `signin`, `rights`, `audit`, `backup`, `containers`, `retention`, `help`; im letzten steht `{{help}}` statt des eingesetzten `HelpPath`.
  - `markdown.go`: `labels` entfällt. Ein kleiner Helfer `l(lang, key)` ruft `i18n.T(lang, "ropa."+key, nil)`; `label()` nutzt `i18n.Lookup` und gibt bei unbekanntem Wert wie heute `escape(v)` zurück. Die Signaturen von `section`/`categories`/`transfers` dürfen statt `map[string]string` die Sprache nehmen. `r.Lang` außerhalb von `Languages` → `Languages[0]` wie heute.
  - `toms.go`: `toms` bleibt `[]records.Text` (JSON-Vertrag `{"de","en"}` unverändert), wird aber beim Paketstart aus einer festen Schlüsselliste über `i18n.T("de", …)`/`i18n.T("en", …)` mit `{{help}}` = `HelpPath` gebaut. `HelpPath` bleibt Konstante.
  - Bestehende Tests, die `labels` lesen (`TestLabelsInBothLanguages`, `TestLabelsOfTheEnums`, `TestMarkdownCore` u. a.), werden auf `i18n.Has`/den Helfer umgestellt; ihre Aussage bleibt.
- `ropa.Languages` bleibt `de`, `en`; das Verzeichnis wird weiter nur in diesen beiden Sprachen erzeugt.

## Nicht im Umfang
- `records.go`/`records.Text` der Kern-Verarbeitungen, `ai/record.go`, `oidc/errorpage.go`, `ingress/page.go` (c-ii-c).
- Verzeichnis in weiteren Sprachen bzw. Vereinssprache; Datumsformat bleibt im Code.
- Pakete `roles`, `members`, `leave` (paralleler Job immer-ein-admin-848f) – nicht anfassen.
- Keine Migration, keine neue API, keine Änderung an `web/`.

## Akzeptanzkriterien
1. Commit 1 enthält nur Testcode und `testdata/`; der Golden-Test ist auf diesem Commit grün. `git diff <commit1> -- core/internal/ropa/testdata` ist am Ende leer, und der Golden-Test ist nach dem Umbau grün (Markdown de/en, JSON de/en byte-gleich).
2. `markdown.go` und `toms.go` enthalten keine deutschen oder englischen Fließtexte mehr außer Kommentaren, dem Datumsformat und `blank` (Prüfung per `grep` auf Umlaute bzw. typische Wörter ohne Kommentarzeilen).
3. Go-Test: jeder Schlüssel, den `markdown.go` und `toms.go` verwenden – feste Beschriftungen, alle `ropa.status.*` für die Fehlerstatus, alle Enum-Werte aus `sdk/contracts/vos-records.v2.json`, alle `ropa.core_toms.*` – existiert per `i18n.Has` in `de` und `en`.
4. Go-Test: kein Eintrag in `toms` enthält nach dem Bau noch `{{`; der letzte enthält `HelpPath` in beiden Sprachen.
5. `TestMarkdownEscapesModuleTexts` und `TestMarkdownEscapesControllerLines` bleiben unverändert grün.
6. `go run ./scripts/i18ncheck core/internal/i18n/locales` grün (de 100 %); `./scripts/check` grün.

## Sicherheit & Datenschutz
- Keine neuen personenbezogenen Daten, keine neue Verarbeitung; Verzeichnisinhalt und Löschfristen unverändert (AK 1 belegt das).
- Beschriftungen werden wie heute nicht escapt, Maßnahmen-Texte wie heute mit `escape`. Übersetzungen kommen nur per Pull Request aus Weblate; ein Übersetzer könnte damit Markdown in die Beschriftungen bringen – das ist das gleiche Vertrauensniveau wie heute beim Code und wird durch Review abgedeckt. `i18ncheck` verhindert fremde Platzhalter.
- Paket `i18n` bleibt kernintern; Module liefern ihre Texte weiter selbst über `vos-records`.

## Vorbild
Wie c-ii-a (Home Assistant: Backend-Texte als JSON je Sprache, Rückfall auf Englisch); Format i18next JSON v4 wie `web/`.

## Später
- **c-ii-c:** `records.go` (Kern-Verarbeitungen) als Locale-Schlüssel, `oidc/errorpage.go`, `ingress/page.go` mit `Accept-Language`.
- Verzeichnis in der Vereinssprache (dann `Languages` = `i18n.Codes` und `records.Text` mit Rückfall).
- **c-ii-d:** Mails und Auskunftsbericht in der Kontosprache.
