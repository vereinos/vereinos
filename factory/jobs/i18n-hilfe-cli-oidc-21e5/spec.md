# i18n c-iii: Hilfe übersetzbar, `vos account language`, OIDC `locale`, Kontosprache im Testkern

## Ziel
Die eingebaute Hilfe gibt es nur auf Deutsch und Englisch. Wer seine Sprache am Konto einstellt, merkt davon nichts in der Kommandozeile und nichts in Modulen, die keine obere Leiste haben. Nach diesem Job lassen sich die Hilfeseiten über Codeberg Translate übersetzen, sie fallen pro Seite auf Englisch zurück, die Kontosprache lässt sich per `vos` lesen und setzen, und Module bekommen sie als OIDC-Angabe `locale`. Die Browserprüfung prüft das Umschalten auf die Kontosprache im Testkern. Danach kann Issue #12 geschlossen werden; was noch fehlt, steht unter „Später“.

## Umfang
1. **Hilfe (`docs/hilfe`)**
   - Ordner je Sprache: `docs/hilfe/<code>/<seite>.md`. Quelle bleiben `de/` und `en/`. Weitere Sprachen haben keine Platzhalterdateien (Git speichert keine leeren Ordner), Weblate legt sie aus der Vorlage `en/` an. `go:embed` nimmt `*/*.md`.
   - `hilfe.Languages` enthält alle 25 Codes in der Reihenfolge von `i18n.Codes`. `docs/hilfe` darf `core/internal` nicht importieren, deshalb vergleicht ein Test in `core/cmd/vos-core` (`help_wiring_test.go`) die Liste mit `i18n.Codes`.
   - `GET /api/v1/hilfe[/{id}]?lang=<code>` nimmt jeden dieser Codes. Fehlt eine Seite in der Sprache, gilt `en`, dann `de`. Das gilt je Seite und in der Liste je Eintrag. `Page.lang` nennt die Sprache, die tatsächlich ausgeliefert wird. Unbekannte Codes liefern weiter `400 invalid_lang`, ohne `lang` gilt `de`.
   - Prüfung übersetzter Seiten (Go-Test in `docs/hilfe`, läuft in `./scripts/check`): Ordnername ist ein gültiger Code. Jede Datei gibt es auch in `en/`. Die `##`-IDs stimmen in Menge und Reihenfolge mit `en` überein. Es gibt kein Raw-HTML (goldmark lässt es ohnehin weg, der Test schlägt früh an) und keine Bilder. Jedes Linkziel kommt auch in der `en`-Seite vor.
   - Oberfläche `web/app`: `lib/help.ts` und `pages/help.tsx` fragen mit `i18n.language` statt `sourceLanguage(...)` an. Das `lang`-Attribut des Artikels kommt wie bisher aus der Antwort.
   - `CONTRIBUTING.md`, „Übersetzen“: Weblate-Komponenten für die Hilfe im Format „Markdown file“ (`markdown`, ab Weblate 5.0). Eine Komponente je Seite, angelegt über das Add-on „Component discovery“ mit der Maske `docs/hilfe/(?P<language>[^/]+)/(?P<component>[^/]+)\.md` und Vorlage `docs/hilfe/en/<component>.md`. Dazu der Sprachfilter wie bei den JSON-Komponenten (`de` nicht in Weblate). Die Regel „Übersetzungen nie als HTML“ wird ergänzt: Hilfe-Markdown wird ohne Raw-HTML gerendert, der Test oben prüft Überschriften und Links. `docs/architektur.md`, Abschnitt Sprachen: ein Satz zur Hilfe.
2. **CLI `vos account language`** (neue Datei `core/cmd/vos/account.go` mit Test). `main.go` bekommt nur einen Eintrag in Usage, Befehlsliste und `switch`.
   - `vos account language`: gibt die Kontosprache aus, ohne Wahl `none`. Mit `--json` kommt die Antwort des Kerns.
   - `vos account language <code>` setzt die Sprache, `vos account language --clear` entfernt die Wahl. Ein ungültiger Code wird lokal mit `i18n.Valid` geprüft und endet mit Exit 2 und der Liste der Codes. Beides geht über `GET`/`PUT /api/v1/me/language` mit der gespeicherten Sitzung, ohne frische Bestätigung (persönliche Einstellung, wie im Browser).
3. **OIDC `locale`** (`core/internal/oidc`)
   - `oidc.Account` bekommt `Language`. `claims` erhält `Locale string \`json:"locale,omitempty"\``, im ID-Token und in UserInfo, nur wenn `accounts.language` gesetzt ist. `claims_supported` nennt `locale`. Die Verdrahtung in `vos-core/main.go` liest `acc.Language`.
   - `sdk/vosauth`: `Identity.Locale` ist optional. Erlaubt ist nur ein String bis 35 Zeichen im Muster `^[a-z]{2,3}(-[A-Za-z0-9]{1,8})*$`, sonst bleibt das Feld leer. Ein falscher Wert macht das Token nicht ungültig. `vosauthtest` kann `locale` setzen.
   - Doku: `docs/module-anmeldung.md` erklärt, wann `locale` fehlt und dass Module dann auf Browser bzw. Englisch zurückfallen. `docs/datenschutz/anmeldung.md` nennt die Kontosprache als übermittelte Angabe.
4. **Kontosprache im Testkern** (`core/cmd/vos-testcore`, `web/e2e`)
   - Der Testkern liest die Sprache der Testperson aus dem Cookie `vos-testcore-language`. Es wird nur ein Wert aus `i18n.Codes` übernommen, sonst gibt es keine Sprache. Der Wert landet in `/api/v1/topbar` (`account.language`) und im ID-Token (`locale`). Der Testkern bekommt also einen Zustand je Browserkontext statt eines geteilten Zustands, damit die 4 parallelen Worker sich nicht stören.
   - `web/e2e/src/i18n.ts`: `texts(pkg, lang = 'de')`.
   - Neuer Ablauf `web/e2e/flows/chat/sprache.spec.ts`: Browser `de-DE`, Cookie `en` → Leiste und Chat zeigen englische Texte (aus `en.json`). Ohne Cookie sind sie deutsch.

## Nicht im Umfang
- Bereiche von `import-ods-mitgliedsnummer-48b0` (`core/cmd/vos/import*.go`) und `transport-rollen-konfig-45b5` (`stand*`, Transport).
- Keine Kern-Migration: `accounts.language` und `/api/v1/me/language` gibt es schon.
- Keine maschinellen Übersetzungen der Hilfe, kein Einrichten von Weblate selbst (das macht ein Mensch).
- Kein OIDC-Scope `profile`: `locale` folgt der Regel von `name`, die auch ohne Scope mitgeht.

## Akzeptanzkriterien
1. Go-Test: `GET /api/v1/hilfe/domain?lang=fr` liefert ohne `fr/domain.md` die englische Seite mit `lang: "en"`. Mit einer Testseite `fr/domain.md` (Test-FS) kommt `lang: "fr"`. `?lang=xx` liefert 400.
2. Go-Test: Eine Übersetzung mit geänderter `##`-ID, Raw-HTML, Bild, fremdem Linkziel oder unbekanntem Ordner wird mit Dateiname und Grund abgelehnt. Die echten `de`/`en`-Seiten bestehen den Test.
3. Go-Test: `hilfe.Languages` entspricht `i18n.Codes`.
4. vitest: Die Hilfeseite fragt bei Oberflächensprache `fr` mit `lang=fr` an und setzt `lang="en"` am Artikel, wenn der Kern `en` liefert.
5. Go-Tests (`core/cmd/vos`, Testserver): `vos account language` gibt `none` bzw. `en` aus. `vos account language fr` sendet `PUT {"language":"fr"}`. `--clear` sendet `{"language":null}`. `vos account language xx` endet mit Exit 2 ohne Anfrage. `vos account language --help` funktioniert, und `vos help` nennt den Befehl.
6. Go-Test (`oidc`, `oidc_wiring_test`): Mit gesetzter Kontosprache enthalten ID-Token und UserInfo `"locale":"en"`, ohne Sprache fehlt die Angabe. Discovery nennt `locale`.
7. Go-Test (`sdk/vosauth`): `Identity.Locale` wird übernommen. Ein zu langer oder ungültiger Wert ergibt `""` bei sonst gültigem Token.
8. Testkern-Test: Mit Cookie `vos-testcore-language=en` liefern `/api/v1/topbar` und das ID-Token `en`. Mit `=xx` oder ohne Cookie liefern sie keine Sprache.
9. `./scripts/check` ist grün. `./scripts/browsercheck --module chat` ist grün, einschließlich `sprache.spec.ts`. `./scripts/browsercheck --core` ist grün, und die Hilfe ist unverändert deutsch und englisch.

## Sicherheit & Datenschutz
- Übersetzte Hilfe ist fremder Inhalt. Raw-HTML ist aus, Linkziele dürfen nur aus der `en`-Seite kommen, und gefährliche Schemata filtert goldmark zusätzlich. Weblate schreibt nur über Pull Requests, die ein Mensch prüft.
- `locale` ist eine persönliche Einstellung. Sie geht nur an Module, an denen sich das Konto anmeldet, und nur, wenn sie gesetzt ist. Sie wird nicht geloggt und landet nicht im Audit (wie `SetLanguage`). Eine eigene Löschfrist braucht sie nicht, sie lebt und stirbt mit dem Konto.
- Die CLI nutzt nur die Kern-API. Das Cookie des Testkerns gibt es nur in `vos-testcore`, nie in `vos-core`.

## Bedienung
Es gibt keinen neuen Assistenten. Die Hilfeseite zeigt eine zurückgefallene Seite mit dem richtigen `lang`-Attribut. Ein Hinweis „noch nicht übersetzt“ kommt erst später. Die CLI-Texte sind englisch wie die übrigen `vos`-Texte.

## Vorbild
Home Assistant und YunoHost übersetzen ihre Dokumentation bzw. Oberflächen über Weblate und übernehmen Beiträge per Pull Request. Von dort kommen der Rückfall je Seite auf Englisch und die Regel, dass die Quelle nur im Code geändert wird. OIDC Core 1.0, Abschnitt 5.1, legt `locale` als BCP-47-Angabe fest.

## Später (danach offen bei #12 bzw. als eigene Issues)
- Modul-Namen im Manifest für alle Sprachen (`notify/settings.go`, Modulübersicht).
- c-ii-b/c/d aus dem Backlog: Verarbeitungsverzeichnis in der Vereinssprache, `records.Text` mit eigener Weblate-Komponente und Prüfpflicht, Fehlerseiten nach `Accept-Language`, Test-Mail und Auskunftsbericht in der Kontosprache.
- Go-Texte der Module (z. B. Imkerei-Backend) als Weblate-Komponenten. `locale` in einem Modul ohne Leiste tatsächlich auswerten, sobald es so ein Modul gibt.
- `scripts/i18ncheck` meldet auch die Abdeckung der Hilfe. Hinweis „Diese Seite ist noch nicht übersetzt“ in der Oberfläche.
- Weblate einrichten und die erste Sprache über 90 % in `OFFERED` aufnehmen (menschliche Schritte, CONTRIBUTING).
