## Runde 1
Status: FERTIG
Commits: 952c39d Store the chosen language at the account and hand it to modules
Geändert:
- `core/internal/store/migrations/0033_account_language.sql` – Spalte `accounts.language` mit CHECK auf die 25 Codes, NULL = nicht gewählt; Kommentar zu Zweck/Löschung.
- `core/internal/i18n/i18n.go` (+Test) – `Codes`, `Valid`; der Test vergleicht die Liste mit `web/ui/src/lib/languages.ts`, `scripts/i18ncheck/main.go`, dem CHECK der Migration und dem `enum` in `topbar.v1.json`.
- `core/internal/store/migrate_test.go` – `TestMigration0033AccountLanguage`: Upgrade von 0032 mit Konto (NULL), alle Codes erlaubt, `xx`/`DE`/`""`/`zh-hans`/`de-DE` bei INSERT und UPDATE abgelehnt.
- `core/internal/auth/auth.go` – `Account.Language`, `selectAccount`/`scanAccount` lesen die Spalte (eine Abfrage für Topbar und Auskunft).
- `core/internal/auth/language.go` (+`language_test.go`) – `Service.SetLanguage`, `NewLanguageHandler` für `GET/PUT /api/v1/me/language`: nur Sitzung, PUT nur `sameOrigin` (sonst 403) und JSON (415), Körper ≤ 1 KiB (sonst 400), unbekannter Code 400 `invalid`, `""`/Zahl/fehlendes Feld 400 `invalid_body`, `null` löscht, 204; kein Prüfprotokoll, keine Logzeile mit dem Wert, keine CORS-Header. Tabellengetriebener Test deckt AK 1 ab.
- `core/cmd/vos-core/main.go` – Mount von `auth.LanguagePath`; `topbarAccounts.Account` liefert Name und Sprache.
- `core/internal/topbar/topbar.go` (+Tests) – Interface `Accounts.Account(ctx,id) (Account, error)` statt `DisplayName`; `Account.Language` mit `omitempty`. `TestAccountLanguage` (AK 3) inkl. Vertragsprüfung; `checkSchema` prüft jetzt auch `enum`.
- `core/cmd/vos-testcore/testcore.go` – an das neue Interface angepasst (ohne Sprache).
- `core/internal/dataexport/collect.go`, `core/cmd/vos-core/dataexport_wiring.go` (+Test `TestDataExportAccountLanguage`, AK 4) – Feld `language` in der Auskunft, fehlt bei NULL; der Test prüft außerdem `/api/v1/topbar` end-to-end und dass der Wert mit der Zeile verschwindet.
- `core/internal/records/records.go` – „gewählte Sprache“/„chosen language“ unter `DataCategories` von `accounts`.
- `sdk/contracts/topbar.v1.json`, `sdk/topbar.md` – `account.language` (enum der 25 Codes), Ereignis `vos-topbar-language` mit Beispiel für Module, Datenschutzabsatz ergänzt.
- `docs/datenschutz/anmeldung.md`, `docs/architektur.md` – Zeile zur Datenart, Auskunft, Migration; Satz zur Reihenfolge Konto → lokal → Browser.
- `web/ui/src/lib/languages.ts` (+Test) – `TOPBAR_LANGUAGE_EVENT`, `onTopbarLanguage(offered, apply, target)`: prüft mit `isOffered`, alles andere wird ignoriert.
- `web/topbar/src/data.ts`, `topbar.ts`, `index.ts` (+Tests, AK 5) – `parseTopbar` liest `account.language` nur als bekannten Code; nach erfolgreichem Laden feuert die Leiste das Ereignis (bubbles, composed, nicht abbrechbar), wenn die Sprache von `lang`/`<html lang>` abweicht. `LANGUAGE_EVENT` exportiert.
- `web/chat/src/i18n.ts`, `main.tsx`, `web/imkerei/src/i18n.ts`, `main.tsx` (+Tests, AK 6) – `followTopbarLanguage(i18n)`: lädt Texte, schaltet um, setzt `<html lang>`; nichts lokal gespeichert. In `main.tsx` vor dem Rendern registriert.
- `web/app/src/lib/account-language.ts` – `saveAccountLanguage` (PUT).
- `web/app/src/lib/settings-context.tsx` – übernimmt das Ereignis mit angebotener Sprache über `update` (speichert lokal).
- `web/app/src/components/settings-menu.tsx` – bei Anmeldung PUT ans Konto zusätzlich zur lokalen Wahl; Hinweis „Gilt für dein Konto, auch in den Modulen.“; bei Fehler Statushinweis (Flag, damit er in der neuen Sprache erscheint; nur die letzte Wahl zählt).
- `web/app/src/pages/club-wizard.tsx` – Schritt „Sprache wählen“ schickt beim Verlassen (Weiter, Später, Jetzt nicht) die Sprache einmal ans Konto (gleiche Sprache nicht erneut), blockiert nicht; Fehler → Hinweis. Intro-Text angepasst („gilt für dein Konto“ statt „für diesen Browser“).
- `web/app/src/locales/{de,en}.json` – `settings.language.hint`, `settings.language.saveFailed`, `clubWizard.language.intro`.
- Tests `web/app/src/app.test.tsx`, `pages/club-wizard.test.tsx` (AK 7): PUT mit neuem Code, Fehlerhinweis, Ereignis über echte Topbar-Antwort und direkt (`en` → Englisch + `vereinos.settings`, `fr` → nichts), kein PUT bei Übernahme aus dem Konto.

Prüfungen: ./scripts/check – grün. ./scripts/browsercheck --core, ./scripts/browsercheck (Imkerei) und ./scripts/browsercheck --module chat – alle exit 0 (Protokolle in WT/.cache/bc-*.log).

Review-Punkte: – (Runde 1)

Hinweise für Reviewer:
- `topbar.Accounts` ist ein Interface-Bruch innerhalb des Kerns (`DisplayName` → `Account`); alle Implementierungen (vos-core, vos-testcore, Tests) sind angepasst.
- Die Leiste merkt sich die zuletzt gemeldete Sprache (`announced`) und meldet dieselbe nicht erneut. So fragt sie ein Modul, das die Sprache nicht anbietet, nicht bei jedem Neuladen wieder. Nebeneffekt im Kern: Scheitert das PUT, überschreibt ein späteres Auffrischen der Leiste die lokale Wahl in diesem Tab nicht. Nach einem Neuladen der Seite gewinnt aber wieder das Konto (Reihenfolge Konto → lokal → Browser laut Spec).
- Den Ablauf aus AK 8 („Kern auf Englisch, dann Chat öffnen“) prüft keine Browserprüfung automatisch: vos-testcore liefert keine Sprache für die Testperson. Abgedeckt ist er durch den Wiring-Test (PUT → `/api/v1/topbar` liefert `language`), die Leisten-Tests (Ereignis) und die Chat-/Imkerei-Tests (Umschalten). Die drei Browserprüfungen laufen grün.
- `""` ergibt 400 `invalid_body` und unbekannte Codes 400 `invalid` mit `fields.language=unknown`. Beides ist 400, wie in AK 1 verlangt.
- Der Fehlerbereich im Einstellungsmenü steht nur im geöffneten Menü im DOM. Sonst wäre er auf jeder Seite ein zusätzliches `role="status"` (bestehende Tests suchen das erste davon).

## Runde 2
Status: FERTIG
Commits: 5978a91 Wait for the account language before leaving the wizard's first step
Geändert:
- `web/app/src/pages/club-wizard.tsx` – `storeLanguage(action)` ist jetzt async und wird von „Weiter“, „Später“ und „Jetzt nicht“ auf Schritt 1 abgewartet (währenddessen `busy`). Scheitert das PUT, bleibt der Assistent auf dem Sprach-Schritt, zeigt den Hinweis und navigiert nicht; ein zweiter Klick auf dieselbe Aktion geht ohne Konto weiter (wie beim ungespeicherten Vereinsnamen). Eine neue Sprachwahl löscht Hinweis und Fehlerzustand, beim Verlassen wird erneut gesendet.
- `web/app/src/locales/{de,en}.json` – neuer Schlüssel `clubWizard.language.saveFailed` mit `{{action}}`: „Die Sprache ließ sich nicht im Konto speichern und gilt vorerst nur in diesem Browser. Wähle noch einmal „…“, um trotzdem weiterzugehen.“ `settings.language.saveFailed` bleibt fürs Einstellungsmenü.
- `web/app/src/pages/club-wizard.test.tsx` – alter Test „keeps going …“ ersetzt durch `it.each` für Weiter/Später/Jetzt nicht (erster Klick: bleibt auf „Sprache wählen“, Hinweis sichtbar, kein Wizard-PUT; zweiter Klick: weiter bzw. Startseite mit `{later|dismissed, step 0}`, kein zweiter Sprach-PUT) und ein Test, dass eine neue Wahl den Hinweis löscht und erneut sendet.
- `web/app/src/test/render.tsx` – `stubApi` beantwortet `PUT /api/v1/me/language` standardmäßig mit 204, weil der Assistent jetzt darauf wartet (sonst blieben alle bestehenden Assistenten-Tests am 404 hängen).

Prüfungen: ./scripts/check – grün (`.cache/check-r2.log`). ./scripts/browsercheck --core – exit 0, 36/36 (`.cache/bc-core-r2.log`).

Review-Punkte:
- UX 1 [mittel] – behoben: Gewählt wurde „nicht wegnavigieren, Hinweis auf dem Sprach-Schritt“; das ist die einzige Stelle, an der der Hinweis sicher sichtbar bleibt. Tests für „Später“ und „Jetzt nicht“ ergänzt.
- UX 2 [niedrig] – behoben: Auch „Weiter“ wartet; der Hinweis erscheint auf Schritt 1 statt auf „Dein Verein“, und der Text nennt die Sprache ausdrücklich.
- Code/Security/UI-Reviews: Urteil OK, keine Befunde „niedrig“ zu Texten/Doku offen.

Hinweise für Reviewer:
- „Weiter“ auf Schritt 1 wartet jetzt auf das PUT (eine Anfrage, nur wenn sich die Sprache gegenüber dem letzten Senden geändert hat). Das ist eine bewusste Änderung gegenüber Runde 1 („blockiert nicht“): Der Assistent blockiert weiterhin nicht dauerhaft, der zweite Klick geht immer weiter.
- Nach einem Fehlschlag und zweitem Klick wird beim späteren Verlassen von Schritt 1 (z. B. über „Zurück“) nicht erneut gesendet, solange die Sprache nicht neu gewählt wird – der Nutzer wurde bereits informiert.
