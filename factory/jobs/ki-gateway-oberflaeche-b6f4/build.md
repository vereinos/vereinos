## Runde 1
Status: FERTIG
Commits: c9013b8 Set up the AI provider in the administration UI
Geändert:
- core/internal/access/access.go (+Test): neues Recht `core.ai.manage` (`AIManage`) in `CoreRights()` und `AdminRights()`; keine Migration (admin hat jedes Kern-Recht).
- core/internal/roles/{catalog,http}_test.go: Rechtekatalog hat ein Recht mehr.
- core/internal/ai/settings.go: `Input.KeepAPIKey`; `Set` übernimmt das Siegel aus der vorhandenen Zeile in derselben Transaktion, nur bei gleichem Schema/Host/Port (`origin`, Standardport ergänzt, Host klein), sonst `ValidationError{api_key: rehost}` (`CodeRehost`); `KeepAPIKey` + Text = `api_key: invalid`; `EEACountries()`; `KeyUnreadable` bleibt beim Behalten eines unlesbaren Schlüssels erhalten; Log-Hinweis nennt die Oberfläche.
- core/internal/ai/http.go (neu): `/api/v1/ai` GET/PUT/DELETE und `POST /test` nach Muster `mail/http.go` (Recht und frische Sitzung vor dem Body, 4 KiB, `no-store`, `api_key` dreiwertig über `json.RawMessage`).
- core/internal/ai/http_test.go (neu): Akzeptanzkriterien 1–7 (Tabellentest 401/403 inkl. `core.club.write`, reauth vor dem Lesen des Bodys, kein Schlüssel/Siegel in Antworten, Schlüssel behalten/ersetzen/löschen, rehost für Host/Port/Schema/Standardport, CLI-Codes, Test gegen httptest-Fake mit genau einem `ai.call` und Auslöser `user/<id>`, Prüfprotokoll von PUT/DELETE).
- core/cmd/vos-core/main.go: Handler eingehängt; backchannel_shared_test.go: `/api/v1/ai` über den Modulweg 404, am Haupt-Handler 200.
- web/app/src/lib/ai.ts, pages/admin-ai.tsx (+admin-ai.test.tsx): Einstellungsformular mit Basis-URL, Modell, Schlüssel (Passwortfeld, immer leer, „Schlüssel entfernen“ sendet `null`, Warnung bei `key_unreadable`), Aufgaben-Kontrollkästchen, Verarbeitungsort, Land über `Intl.DisplayNames` (alle ISO-Codes ohne Gruppen/Altcodes), Garantie als Pflichtfeld mit Drittland-Hinweis, AVV-Kästchen mit Art.-28-Hinweis, Speichern/Testen/Entfernen über `useReauth`, Feldfehler am Feld mit Fokus.
- web/app/src/app.tsx, components/destinations.ts, pages/admin-club.tsx, lib/roles.ts, lib/admin.ts, test/render.tsx, admin-area.test.tsx: Route `AI_PATH` mit `core.ai.manage`, Kachel unter Verein; die Verein-Seite öffnet sich auch nur mit `core.ai.manage`.
- web/app/src/locales/de.json, en.json: alle Texte (`ai.*`, `admin.club.ai`, `roles.right.core_ai_manage`).
- docs/hilfe/{de,en}/ki.md (neu), docs/hilfe/hilfe_test.go, lib/help.ts: Hilfeseite `/hilfe/ki` für die HelpLinks.
- docs: datenschutz/ki.md („Oberfläche kommt später“ ersetzt, Recht, Schlüsselregel bei Hostwechsel, HTTP-API), rollen.md, datenschutz/pruefprotokoll.md, datenschutz/verzeichnis.md, architektur.md, konfiguration.md, cli.md (Verweis), browserpruefung.md (neuer Ablauf).
- web/e2e/flows/core/ki.spec.ts (neu): e2e-Ablauf ohne Speichern und ohne Verbindung.
Prüfungen: ./scripts/check – grün. ./scripts/browsercheck --core – grün (44/44, inkl. core/ki in 360 px/Desktop, hell/dunkel; Bericht .cache/browsercheck/20261109T123527Z).
Review-Punkte: – (Runde 1)
Hinweise für Reviewer:
- Erweiterung der Spec: `POST /test` antwortet `409 key_unreadable`, wenn eine Einrichtung existiert, ihr Schlüssel aber nicht entschlüsselbar ist (sonst wäre das als `not_configured` irreführend). Es wird dann nichts gesendet und nichts protokolliert.
- Der rehost-Check läuft erst nach der übrigen Feldprüfung (in der Transaktion). Bei gleichzeitig anderen Feldfehlern erscheint `rehost` also erst beim nächsten Speichern.
- Die Länderliste wird aus allen Zwei-Buchstaben-Codes über `Intl.DisplayNames` (fallback none) gebaut. Ausgelassen werden Gruppen (EU, UN …) und Altcodes (über `Intl.getCanonicalLocales`). Ein per CLI gespeicherter Code, den der Browser nicht kennt, bleibt wählbar.
- Ein neues Formular hakt alle `available_tasks` vor. Der Server verlangt mindestens eine Aufgabe.
- Wird `local` gewählt, sendet die Seite `recipient: ""`, `safeguard: ""` und `processor_contract: false`. `safeguard` wird nur bei einem Drittland gesendet.
- Parallel-Jobs: `core/internal/i18n/locales` und `sdk/` sind nicht angefasst. `roles/http_test.go` und `catalog_test.go` zählen die Imkerei-Rechte. Ändert sammel-imkerei-sdk-8a92 dort etwas, kann beim Merge ein Konflikt in diesen Tests entstehen.

## Runde 2
Status: FERTIG
Commits: 4eeea0d Allow only ASCII hosts in the AI base URL
Geändert:
- core/internal/ai/settings.go: `baseURLCode` lehnt Hosts außerhalb von ASCII ab (`invalid_chars`, geprüft am geparsten Host, also auch `%C4%B0`); `origin()` liefert `""` für Nicht-ASCII-Hosts und faltet nur ASCII (`asciiLower` statt `strings.ToLower`), Standardport wie bisher; `Set` mit `KeepAPIKey` meldet `rehost`, wenn der gespeicherte Host nicht ASCII ist (Bestandszeile); `hostASCII` für gespeicherte Zeilen; Schema wird vor dem Speichern klein geschrieben (sonst 500 durch den CHECK der Tabelle, siehe Hinweise).
- core/internal/ai/ai.go: `ErrHostNotASCII` (umhüllt `ErrDisabled`); `ready` nutzt eine gespeicherte Einrichtung mit Nicht-ASCII-Host nicht (Warnung ohne Inhalt im Log, nichts gesendet, nichts protokolliert).
- core/internal/ai/http.go: `POST /test` antwortet dann `409 base_url_invalid`.
- core/cmd/vos-core/aicmd.go: `ai set` erklärt `invalid_chars` an `--base-url` mit Punycode-Hinweis; `ai test` nennt den Grund bei `ErrHostNotASCII`.
- Tests: `TestHTTPRehost` als Tabelle mit eigener Ausgangs-URL und erwartetem Feld: `İ` (`kİ.lan` gegen `ki.lan`), `%C4%B0`, Unicode gegen seinen Punycode (`bücher.lan` gegen `xn--bcher-kva.lan`) → `base_url: invalid_chars`, Zeile unverändert, auch mit neuem Schlüssel; Trailing-Dot → `rehost`; Großbuchstaben-Host, großes Schema und expliziter Standardport → kein rehost. Neu `TestHTTPStoredHostNotASCII` (Bestandszeile: Test 409 ohne Verbindung und ohne Protokolleintrag, `Run` → `ErrHostNotASCII`, Schlüssel geht weder zum Punycode noch zu einem anderen Host mit). `TestOrigin`, `TestSetValidation`/`TestSetAccepts` (Unicode/escaped abgelehnt, Punycode und großes Schema angenommen), CLI-Tests (`ai set` mit Unicode-Host, `ai test` mit Bestandszeile). Test-Resolver ignoriert wie DNS Groß-/Kleinschreibung und den abschließenden Punkt.
- web/app/src/pages/admin-ai.tsx (+Test), locales de/en: Feldtext `ai.field.base_url.invalid_chars` mit Punycode-Hinweis, Testergebnis `ai.test.baseUrlInvalid`; Tests für alle drei 409-Codes und den Feldfehler.
- docs/hilfe/{de,en}/ki.md, docs/datenschutz/ki.md, docs/cli.md: ASCII-Host/Punycode, Bestandszeilen, `409 base_url_invalid`.
Prüfungen: ./scripts/check – grün (Protokoll .cache/check-r2.log). browsercheck nicht erneut gelaufen (nur neue Texte, keine Layoutänderung).
Review-Punkte:
- security-1 [hoch] rehost per Unicode-Host: behoben wie vorgeschlagen (nur ASCII-Hosts, ASCII-Faltung in `origin`). Die CLI nutzt dieselbe Prüfung (`Set` → `validate` → `baseURLCode`), Test ergänzt.
- Bestandszeilen (Teil a): Waren möglich, weil `vos-core ai set` vorher jeden Host annahm. Sie werden jetzt beim Lesen für Aufrufe und Test als ungültig behandelt (KI aus, `409 base_url_invalid`) und ihr Schlüssel wird nie mitgenommen; `GET` zeigt die Zeile weiter an, damit sie in der Oberfläche korrigiert werden kann (Speichern zeigt dann `invalid_chars` an der Adresse).
- ux-1 [niedrig] 1 und 2, ui-1 [niedrig] 1 und 2: Die Reviews selbst sagen „keine Änderung nötig“ bzw. bestehendes Muster; nicht übernommen.
Hinweise für Reviewer:
- Nebenbei gefunden: Ein großgeschriebenes Schema (`HTTPS://…`) bestand die Prüfung, scheiterte dann am CHECK von `ai_settings` (nur `http://`/`https://`) mit 500. Das Schema wird jetzt vor dem Speichern klein geschrieben (betrifft auch die CLI).
- Ein Trailing-Dot (`llm.lan.`) gilt weiterhin als anderer Host (rehost) – die vorsichtige Richtung.
- `ErrHostNotASCII` umhüllt `ErrDisabled`; Aufrufer von `Run`, die nur `ErrDisabled` prüfen, verhalten sich unverändert.
