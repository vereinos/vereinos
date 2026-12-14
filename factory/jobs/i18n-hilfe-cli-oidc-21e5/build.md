## Runde 1
Status: FERTIG
Commits:
- 21a7085 Serve help in every language with a per-page fallback
- 38246de Add vos account language
- 5fda89f Send the account language as OIDC claim locale
- 841f1fc Take the account language of the test core from a cookie
- 094ec0c Set the language cookie by domain so Chromium keeps it
- f79ca2e Say which help pages each content test covers

Geändert:
- `docs/hilfe/hilfe.go`: `Languages` = 25 Codes (Reihenfolge `i18n.Codes`), `go:embed */*.md`, `library` (lang → id → Page) aus beliebigem `fs.FS`; `get`/`list` mit Rückfall je Seite bzw. je Listeneintrag lang → en → de, `Page.lang` = gelieferte Sprache; Ordner, die keine Sprache sind, werden nicht geladen; ohne `lang` weiter `de`, unbekannter Code `400 invalid_lang`. `Handler()` nutzt die eingebettete Bibliothek, `handler(lib)` das Test-FS.
- `docs/hilfe/translations_test.go` (neu): `checkTranslations(fsys)` – Ordner ist Code, Datei gibt es in `en/`, `##`-IDs gleich in Menge und Reihenfolge, kein Raw-HTML, keine Bilder, jedes Link-/Autolink-Ziel steht auch in der `en`-Seite; Meldung „<datei>: <grund>“. Tabellentest mit MapFS (geänderte/vertauschte/fehlende ID, HTML-Block, Inline-HTML, Bild, fremder Link, Autolink, `xx/`, `fr-FR/`, ohne Vorlage), Lauf über die echten Seiten (alle Ordner außer `en`, also auch `de`), Rückfalltests (fr→en, sv eigene Seite, nur-de→de, zh-Hans, Liste je Eintrag, `xx` 400), AK 1 mit Test-FS `fr/domain.md` und eingebettet (`fr` → `en`).
- `docs/hilfe/hilfe_test.go`: bestehende Tests auf die Quellen `de`/`en` statt `Languages`; Fehlertests jetzt `xx`, `zh-hans`, `de-DE` statt `fr`.
- `core/cmd/vos-core/help_wiring_test.go`: `hilfe.Languages == i18n.Codes` (AK 3), `fr` → `200` mit `lang: en`, `xx` → `400`.
- `core/internal/i18n/i18n.go`: Kommentar nennt die Kopie in `docs/hilfe`.
- `web/app/src/lib/help.ts`, `pages/help.tsx`: Anfrage mit `i18n.language` (URL-kodiert) statt `sourceLanguage`; `help.test.tsx`: AK 4 (Oberfläche `fr` → `?lang=fr`, Artikel `lang="en"`).
- `core/cmd/vos/account.go` + `account_test.go` (neu): `vos account language [<code>|--clear] [--json]`; lokale Prüfung mit `i18n.Valid`, Exit 2 mit Codeliste vor jeder Anfrage; Code und `--clear` zusammen bzw. `--json` beim Setzen sind Exit 2; `GET`/`PUT /api/v1/me/language` ohne `withReauth`. `main.go`: Usage-Eintrag, `commands`, `withSubcommand` (damit `vos account` allein „missing subcommand“ meldet) und ein `case`.
- `core/internal/oidc/provider.go`, `http.go`: `Account.Language`, Claim `locale` (omitempty) in ID-Token und UserInfo, `claims_supported` mit `locale`; `vos-core/main.go` reicht `acc.Language` durch. Tests: `TestLocaleClaim`, Discovery-Liste, `helpers_test.go` liest `language`; `oidc_wiring_test.go` prüft ID-Token und UserInfo mit/ohne Kontosprache und Discovery (Helfer `signInModuleTokens`, `signInModuleAt` unverändert in der Signatur).
- `sdk/vosauth/idtoken.go`: `Identity.Locale`, nur String ≤ 35 Zeichen im Muster `^[a-z]{2,3}(-[A-Za-z0-9]{1,8})*$`, sonst `""`, Token bleibt gültig; `vosauthtest.WithLocale`. Tabellentest (35/36 Zeichen, Großschreibung, `_`, zu langes Subtag, leer, Markup, Zahl, Liste).
- `core/cmd/vos-testcore/testcore.go`, `oidc.go`: Cookie `vos-testcore-language` (nur `i18n.Codes`) → `/api/v1/topbar` `account.language` (per Request-Kontext an `person.Account`) und, beim `authorize` gemerkt, `locale` im ID-Token; Discovery nennt `locale`. `TestLanguageCookie` (AK 8: en, zh-Hans, xx, EN, Markup, ohne).
- `web/e2e/src/i18n.ts`: `texts(pkg, lang = 'de')` mit Prüfung des Codes; `src/i18n.test.ts` neu, in `unit` aufgenommen.
- `web/e2e/flows/chat/sprache.spec.ts` (neu): ohne Cookie deutsch → Cookie `en` → `/login` → „Conversations“, `<html lang="en">`, Kachel „Club“ → Cookie weg → wieder deutsch.
- Doku: `CONTRIBUTING.md` (Hilfe-Abschnitt, Weblate-Komponenten „Markdown file“ per Component discovery mit Maske und Vorlage, Regeln ergänzt), `docs/architektur.md` (Sprachen: Hilfe, `locale`, CLI), `docs/module-anmeldung.md` (Claim `locale`, wann er fehlt, Rückfall Browser/Englisch, `Identity.Locale`), `docs/datenschutz/anmeldung.md` (Kontosprache als übermittelte Angabe, auch bei Empfängern), `docs/cli.md` (Befehl), `docs/browserpruefung.md` (Cookie des Testkerns, Ablauf `chat/sprache`).

Prüfungen:
- `./scripts/check` – grün (Exit 0, „# skipped 0“, Web-Teil lief: vorher `pnpm install --frozen-lockfile` in `WT/web`).
- `./scripts/browsercheck --module chat` – Exit 0, 24/24 grün einschließlich `chat/sprache` (`.cache/browsercheck/chat-all`).
- `./scripts/browsercheck --core` – Exit 0, 64/64 grün (`.cache/browsercheck/core-all`).
- Zwei frühere Läufe nur von `chat/sprache` waren rot (Exit 1) und haben die Cookie-Frage geklärt, siehe Hinweise.

Review-Punkte: – (Runde 1)

Hinweise für Reviewer:
- Cookie im Ablauf: Die Leiste lädt `/api/v1/topbar` vom Modul-Host `chat-test2345.localhost` aus, für Chromium eine andere Site als `localhost`. Mit `SameSite=Lax` kam das Cookie nur bei der Top-Level-Navigation zu `/oidc/authorize` an, nicht beim Fetch der Leiste. `SameSite=None; Secure` über `addCookies({url: 'http://localhost:8399'})` verwirft Chromium; über `domain: 'localhost'` bleibt es und wird an `http://localhost` gesendet. Das steht im Kommentar von `sprache.spec.ts`.
- Der Chat folgt der Leiste (`vos-topbar-language`), nicht dem ID-Token; `locale` im ID-Token des Testkerns prüft nur der Go-Test (AK 8). Ein Modul, das `locale` wirklich auswertet, gibt es noch nicht (Spec „Später“).
- `checkTranslations` läuft absichtlich auch über `de/`: Die echten `de`-Seiten haben dieselben IDs in derselben Reihenfolge und dieselben Linkziele wie `en`, sie bestehen (AK 2).
- `newLibrary` lädt eine übersetzte Seite zur Laufzeit ungeprüft (nur Ordner außerhalb von `Languages` fallen weg); die Prüfung ist der Test in `./scripts/check` vor dem Merge des Weblate-PR, wie in der Spec vorgesehen. Gerendert wird ohnehin ohne Raw-HTML.
- `withSubcommand` in `core/cmd/vos/main.go` ist eine zweite kleine Liste neben `commands`; ohne den Eintrag meldete `vos account` „unknown command“ statt „missing subcommand“.
- Keine Migration, nichts an `clubimport`/`import*.go` und `stand*`/Transport geändert.

## Runde 2
Status: FERTIG
Commits:
- b057d0b Name the account language in the records; strip heading attributes
- c839525 Show the language name in vos account language

Geändert:
- `core/internal/records/records.go`: Eintrag `accounts`, `Recipients` de/en nennt jetzt „…, den Anzeigenamen, ihre Rechte im Modul und, falls gewählt, die Kontosprache“ / „…, the display name, the person's rights in the module and, if chosen, the account language“.
- `docs/hilfe/hilfe.go`: `render` entfernt an jeder Überschrift (alle Ebenen, auch in Listen, ATX und Setext) alle Attribute außer `id` (`keepOnlyID`); Paketkommentar ergänzt. `library.list` sammelt die IDs in einer Menge (`map`) und sortiert mit `slices.Sorted(maps.Keys(…))` statt `slices.Contains` in der Schleife.
- `docs/hilfe/translations_test.go`: `checkTranslation` parst die Übersetzung zusätzlich roh (ohne das Entfernen aus `render`) und meldet jede Überschrift mit anderem Attribut als `id` („heading attribute "class"“ usw.); Tabellenfälle `class`, `style`, `hidden`, `contenteditable` (letzteres an einer `###`-Überschrift). `TestEmbeddedFallsBackToEnglish` sucht die erste Sprache ohne `domain.md` mit `slices.IndexFunc` statt der verschachtelten Schleife; sind eines Tages alle übersetzt, endet der Test ohne `t.Skip` (damit „# skipped 0“ bleibt), den Rückfall deckt dann `TestFallback` ab.
- `docs/hilfe/hilfe_test.go`: `TestRenderDropsHeadingAttributes` (class, style, hidden, contenteditable, ohne id, Setext, Überschrift in einer Liste) prüft das gerenderte HTML.
- `core/internal/i18n/i18n.go` + Test: `Name(code)` mit den Sprachnamen in der jeweiligen Sprache (Endonyme, wie `language.<code>` in `web/app/src/locales`); `TestNamesMatchWeb` vergleicht die Liste mit `web/app/src/locales/en.json`, keine neue Abhängigkeit.
- `core/cmd/vos/account.go` + Test: Setzen meldet „Account language set to Français (fr).“, Lesen gibt „fr (Français)“ aus; ein Code, den die CLI nicht kennt (neuerer Kern), erscheint unverändert. `--json` bleibt die rohe Antwort für Skripte.
- `docs/cli.md`: Ausgabe von `vos account language` mit Namen beschrieben.

Prüfungen: `./scripts/check` – grün (Exit 0, „# skipped 0“, „✓ all checks passed“; Protokoll `WT/.cache/check-r2.log`). browsercheck nicht erneut gelaufen: keine Änderung an Oberfläche oder Testkern.

Review-Punkte:
- security [mittel] Verarbeitungsverzeichnis `accounts`/Recipients: behoben. Die Golden-Dateien in `core/internal/ropa/testdata` enthalten den Kerneintrag `accounts` nicht (sie nutzen eigene Testeinträge), `records`- und `ropa`-Tests sind ohne Anpassung grün; eine andere Kopie des Textes gibt es im Repository nicht (grep).
- security [niedrig] Überschriften-Attribute: behoben, Prüfung vor dem Merge (`checkTranslation`) und Laufzeitschutz (`keepOnlyID` in `render`), Tests für class, style, hidden, contenteditable in beiden.
- code [niedrig] `library.list` O(n²): behoben (Menge).
- code [niedrig] Schleife in `TestEmbeddedFallsBackToEnglish`: behoben (`slices.IndexFunc` mit Kommentar).
- ux [niedrig] Sprachname in CLI-Meldungen: behoben mit Endonymen aus der vorhandenen Liste der Oberfläche (als Go-Kopie mit Vergleichstest, da der Kern die Web-Dateien nicht einbettet).
- ux [niedrig] Hinweis „noch nicht übersetzt“ und Undo-Hinweis: laut Review selbst kein Umsetzungsbedarf (Spec „Später“ bzw. ein Aufruf korrigiert), nicht übernommen.

Hinweise für Reviewer:
- Die Lese-Ausgabe von `vos account language` ändert sich von `fr` zu `fr (Français)`. Wer skriptet, nimmt `--json`; `docs/cli.md` nennt das.
- `Name` liefert Endonyme bewusst unabhängig von der Sprache des Lesers; die CLI ist englisch und nicht über i18n übersetzt.
- `keepOnlyID` greift auch für die Quellen `de`/`en`; dort trägt keine Überschrift andere Attribute (TestContent und der Lauf über die echten Seiten sind grün).
