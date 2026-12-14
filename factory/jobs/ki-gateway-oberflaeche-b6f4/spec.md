# KI-Gateway Teil b: Admin-Oberfläche für die Einrichtung (Recht `core.ai.manage`)

## Ziel
Heute kann nur jemand mit Shell auf dem Server die KI einrichten (`vos-core ai set`). Viele Vereine haben aber nur die Weboberfläche. Danach richtet eine Person mit dem Recht `core.ai.manage` den Anbieter unter Verwaltung → Verein → KI ein, testet die Verbindung und entfernt die Einrichtung wieder. Es gelten dieselben Prüfungen und Datenschutzhinweise wie in der CLI, und der API-Schlüssel ist dabei nie zu sehen.

## Umfang
- **Recht** `core.ai.manage` in `core/internal/access` (`AIManage`), aufgenommen in `CoreRights()` und `AdminRights()`, in `web/app/src/lib/roles.ts` und `lib/admin.ts` und mit Bezeichnung in de/en. `admin` bekommt es wie jedes Kern-Recht, also ist keine Migration nötig. `core.club.write` genügt nicht.
- **API** `core/internal/ai/http.go` unter `/api/v1/ai` (Muster `mail/http.go`: `authorized(fresh, …)`, Prüfung vor dem Lesen des Bodys, Body höchstens 4 KiB, `Cache-Control: no-store`), eingehängt in `core/cmd/vos-core/main.go`:
  - `GET /api/v1/ai` liefert `{configured:false}` oder die Einrichtung ohne Schlüssel: `kind, base_url, model, tasks, country, recipient, safeguard, processor_contract, api_key_set, key_unreadable, updated_at`. Immer dabei sind `available_tasks` (IDs aus dem Aufgaben-Register, heute `import.mapping`) und `eea_countries` (die Liste aus `settings.go`), damit die Oberfläche keine eigene Länderliste pflegt.
  - `PUT /api/v1/ai` (fresh) ersetzt die Einrichtung über `Service.Set`. Für `api_key` gilt: Fehlt das Feld, bleibt der gespeicherte Schlüssel. Ein Text ersetzt ihn, `null` löscht ihn. **Ändern sich Schema, Host oder Port der `base_url`, wird ein gespeicherter Schlüssel nicht mitgenommen.** Ohne neuen Schlüssel oder ausdrückliches `null` gibt es dann `400` mit Feld `api_key: rehost`, damit der Schlüssel nicht an einen anderen Dienst geht. Dafür bekommt `ai.Input` ein Feld `KeepAPIKey bool`, und `Set` übernimmt das Siegel aus der vorhandenen Zeile in derselben Transaktion. Feldfehler kommen als `{"error":"invalid","fields":{…}}` mit den Codes aus `settings.go`.
  - `DELETE /api/v1/ai` (fresh) ruft `Service.Remove` auf und liefert `204`, auch ohne Einrichtung.
  - `POST /api/v1/ai/test` (fresh) ruft `Service.Test` auf und testet die *gespeicherte* Einrichtung. Antwort `200 {ok:true, model, duration_ms}` oder `502 {error:<outcome>}` (`timeout`, `provider_error`, `invalid`, `too_large`, `busy`). Ohne Einrichtung `409 not_configured`.
  - Auslöser im Prüfprotokoll ist das Konto (`user/<id>`). Die bestehenden Einträge `ai.settings.*` und `ai.call` bleiben unverändert.
- **Oberfläche** `web/app/src/pages/admin-ai.tsx` und `web/app/src/lib/ai.ts`, Route `${CLUB_PATH}/ki` (`AI_PATH`), Eintrag in `admin-club.tsx` mit `anyOf: [core.ai.manage]`. Es ist ein Einstellungsformular wie `admin-mail.tsx`, kein Assistent. Felder:
  - Basis-URL, Modell und Aufgaben (Kontrollkästchen je `available_tasks`, Bezeichnung über i18n `ai.task.<id>`).
  - Verarbeitungsort als Auswahl: „Im eigenen Netz“ (`local`) oder „Bei einem Anbieter“, dann mit Land (Auswahl über `Intl.DisplayNames`, Code ISO 3166) und Name des Anbieters.
  - Bei einem Land außerhalb von `eea_countries` erscheint ein Pflicht-Auswahlfeld Garantie (Angemessenheitsbeschluss / Standardvertragsklauseln) mit Hinweistext zur Drittlandübermittlung.
  - Bei einem Anbieter (nicht `local`) gibt es das Kontrollkästchen „Auftragsverarbeitungsvertrag liegt vor“. Ist es nicht angehakt, steht darunter ein Hinweis zu Art. 28 DSGVO, inhaltlich wie `processorContractHint` der CLI.
  - API-Schlüssel als Passwortfeld, immer leer. Ist ein Schlüssel gesetzt, steht dort „Gesetzt – zum Ersetzen neu eingeben“, dazu „Schlüssel entfernen“. Bei `key_unreadable` erscheint eine Warnung, dass der Schlüssel neu gesetzt werden muss.
  - Knöpfe „Speichern“, „Verbindung testen“ (nur bei gespeicherter Einrichtung, Ergebnis mit Modell und Dauer) und „Einrichtung entfernen“ (Bestätigungsdialog). Die frische Bestätigung läuft über `useReauth` wie bei Mail. Feldfehler werden am Feld angezeigt.
- **i18n:** alle Texte in `web/app/src/locales/de.json` und `en.json` (andere Sprachen fallen zurück).
- **Doku:** `docs/datenschutz/ki.md` („Eine Oberfläche dafür kommt später“ ersetzen, Recht, Schlüsselregel bei Hostwechsel), Rechte-Liste in `docs/` sowie `sdk/`- und Hilfe-Verweise, soweit vorhanden. Die CLI bleibt unverändert.

## Nicht im Umfang
Modul-API für KI-Aufgaben (siehe „Später“), Anbindung im Import-Assistenten, neue Aufgaben, Testen ungespeicherter Werte, Anzeige des KI-Aufruf-Protokolls in der Oberfläche, weitere Anbieter-Typen (`kind` bleibt fest `openai` und wird nicht angezeigt).

## Akzeptanzkriterien
1. Alle vier Endpunkte liefern ohne Anmeldung `401` und ohne `core.ai.manage` `403`, auch mit `core.club.write` (Tabellentest). `PUT`, `DELETE` und `test` liefern ohne frische Sitzung `403 reauth_required`, bevor der Body gelesen wird.
2. Keine Antwort enthält den Schlüssel oder sein Siegel (Test sucht den Klartext in GET-, PUT- und Fehlerantworten). `api_key_set` stimmt.
3. `PUT` ohne `api_key` behält den Schlüssel, ein Text ersetzt ihn, `null` löscht ihn (Test über `Settings.APIKeySet` und Zeileninhalt).
4. `PUT` mit anderem Host, anderem Port oder anderem Schema und ohne `api_key` ergibt `400 fields.api_key=rehost`, und die Zeile bleibt unverändert. Mit neuem Schlüssel oder `null` klappt es.
5. `country: "US"` ohne `safeguard` ergibt `400 fields.safeguard=safeguard_required`. `http://` auf eine öffentliche Adresse ergibt `plain_http_public`. `local` mit öffentlichem Host ergibt `local_public_host`. Die Codes sind dieselben wie in der CLI.
6. `POST /test` gegen einen `httptest`-Fake liefert `ok` mit Modell. Ein Fake mit 500 liefert `502 provider_error`. Ohne Einrichtung kommt `409`. Jeder Test schreibt genau einen `ai.call` mit Auslöser `user/<id>`.
7. `PUT` und `DELETE` schreiben `ai.settings.set` bzw. `ai.settings.remove` mit Auslöser `user/<id>`.
8. vitest `admin-ai.test.tsx`: Das Schlüsselfeld ist nach dem Laden leer, auch wenn `api_key_set` gesetzt ist. Der Drittland-Hinweis und das Pflichtfeld Garantie erscheinen bei `US`, aber nicht bei `DE` und nicht bei `local`. Der Art.-28-Hinweis erscheint bei Anbieter ohne Haken. Ein `reauth_required` öffnet die Bestätigung und wiederholt das Speichern. Der Menüpunkt fehlt ohne `core.ai.manage`.
9. `./scripts/browsercheck --core` bleibt grün (360 px, hell/dunkel, axe). Die Prüfung auf feste Farben (`no-fixed-colors`) und die i18n-Tests sind grün, und jeder neue Schlüssel steht in de und en.
10. `./scripts/check` ist grün. Es gibt keine neue Abhängigkeit und keine Migration.

## Sicherheit & Datenschutz
- Es gibt ein eigenes Recht, weil die Einrichtung festlegt, wohin Vereinsdaten gehen. Jede Änderung, jeder Test und das Entfernen brauchen eine frische Bestätigung, denn ein Test löst einen Netzabruf aus und kann Kosten verursachen.
- Der Schlüssel ist nur schreibbar und geht nie zurück an den Browser, in Logs oder ins Prüfprotokoll. Bei einem Wechsel von Host, Port oder Schema wird er verworfen, damit er nicht an einen anderen Dienst geht.
- Die Adressregel (SSRF, DNS-Rebinding) bleibt im Dienst und wird nicht in der Oberfläche nachgebaut. Die Oberfläche zeigt nur die Codes an.
- Es werden keine neuen personenbezogenen Daten gespeichert. Die Einrichtung bleibt bis zum Entfernen, und das Verzeichnis (`ai_requests`) folgt der Einrichtung wie bisher.
- Modulgrenze: `/api/v1/ai` ist über den Modulweg (`kern-erreichen.md`) nicht erreichbar (404).

## Bedienung
Ein Einstellungsformular, kein Assistent, daher gibt es kein „Später“ und kein „Jetzt nicht“. Abbrechen heißt, die Seite zu verlassen. Alle Texte laufen über i18n (de + en). Die Hinweise zu Drittland und Art. 28 stehen als Info-Text am Feld und nicht als Dialog. Die Bausteine sind `TextField`, `Dialog`, `HelpLink` und Material-3-Tokens.

## Vorbild
Home Assistant (Integrationen für OpenAI/Ollama): Der Schlüssel wird beim Ändern nur neu eingegeben, nie angezeigt, und „Verbindung prüfen“ liegt am Formular. Im eigenen Code ist `admin-mail.tsx` mit `mail/http.go` das Vorbild (Passwort nur setzen, frische Bestätigung, Test-Knopf).

## Später
- b-ii: Modul-API `POST /api/v1/module/ai/tasks/{task}` mit Recht `core.ai.use` bzw. `ai.use:<task>` im Manifest, nur freigegebene Aufgaben mit typisierter Eingabe, Eintrag in `kern-erreichen.md`. Das gehört nicht in diesen Teil: Die einzige Aufgabe `import.mapping` ist eine Kern-Aufgabe, und kein Modul hätte heute eine passende Aufgabe. Ein Endpunkt ohne Nutzer wäre ungetestete Angriffsfläche.
- c: „Vorschlag holen“ im Import-Assistenten.
- Ungespeicherte Werte testen, Protokoll der KI-Aufrufe in der Oberfläche.
