# i18n Teil c-i: Sprache am Konto, ausgeliefert über die Leiste

## Ziel
Seit Teil a/b wählt jede Oberfläche ihre Sprache nur aus dem Browser (`web/app` zusätzlich aus `vereinos.settings`). Kern und Module laufen auf verschiedenen Ursprüngen. Wer im Kern Englisch wählt, sieht Chat und Imkerei deshalb weiter in der Browser-Sprache. Nach diesem Job speichert der Kern die gewählte Sprache am Konto, `/api/v1/topbar` liefert sie aus, und Kern-Oberfläche, Leiste, Chat und Imkerei zeigen dieselbe Sprache. Damit ist auch die Grundlage für Mails in der Sprache des Kontos gelegt (Teil c-ii).

## Umfang
- **Migration `0033_account_language.sql`:** `ALTER TABLE accounts ADD COLUMN language TEXT` mit `CHECK (language IS NULL OR language IN (…25 Codes…))`, Kommentar zu Zweck und Löschung wie in 0005. `NULL` heißt „nicht gewählt“.
- **Sprachliste in Go:** neues Paket `core/internal/i18n` mit `Codes` (die 25 Codes aus `web/ui/src/lib/languages.ts`) und `Valid(code) bool`. Kommentar verweist auf `languages.ts` und `scripts/i18ncheck`. Ein Go-Test vergleicht die Liste mit dem CHECK der Migration. **Annahme:** Der Server nimmt alle 25 Codes an, nicht nur `OFFERED`. Die Auswahl beschränkt weiter die Oberfläche. Ist eine gespeicherte Sprache dort nicht angeboten, erkennen die Clients die Sprache neu. Die Spalte bleibt dabei unverändert.
- **Kern-API (Paket `auth`, Eigentümer der Tabelle `accounts`):** `GET /api/v1/me/language` liefert `{"language":"en"}` oder `{"language":null}`. `PUT /api/v1/me/language` nimmt denselben Körper an: `null` löscht die Wahl, ein unbekannter Code ergibt 400. Antwort 204. Nötig ist nur eine Sitzung, kein Recht. Schreibende Anfragen nur gleicher Ursprung (`sameOrigin`), es gibt keine CORS-Header. Körper höchstens 1 KiB.
- **`/api/v1/topbar`:** `account.language` (String) kommt neu dazu, aber nur wenn eine Sprache gesetzt ist. `topbar.Accounts` liefert dafür Anzeigename und Sprache in einer Abfrage. `sdk/contracts/topbar.v1.json` und `sdk/topbar.md` werden ergänzt. Die Änderung ist rückwärtsverträglich, denn Leser ignorieren unbekannte Felder.
- **`web/topbar`:** Nach dem Laden löst die Leiste das Ereignis `vos-topbar-language` aus (`bubbles`, `composed`, nicht abbrechbar, `detail: { language }`), wenn `account.language` gesetzt ist und von der aktuellen Seitensprache abweicht. Die Leiste selbst folgt wie bisher `lang` bzw. `<html lang>`. In `sdk/topbar.md` steht dazu, dass Module auf das Ereignis hören und dann ihre Sprache und `<html lang>` umstellen sollen.
- **`web/chat`, `web/imkerei`:** In `main.tsx` hören sie auf `vos-topbar-language`, prüfen den Wert mit `isOffered` gegen das eigene `OFFERED`, rufen `loadLanguage` und `changeLanguage` auf und setzen `document.documentElement.lang`. Lokal wird nichts gespeichert.
- **`web/app`:** Die Reihenfolge ist künftig Konto, dann `vereinos.settings`, dann Browser.
  - Ist jemand angemeldet, schreibt eine Änderung der Sprache in den Einstellungen per `PUT /api/v1/me/language` ans Konto und wie bisher lokal.
  - Kommt `vos-topbar-language` mit einer angebotenen Sprache, übernimmt `settings-context` sie und speichert sie lokal.
  - Der Schritt „Sprache wählen“ im Einrichtungsassistenten schreibt nach Anlage des ersten Kontos einmal ans Konto.
- **Datenschutz-Doku:** `records.go` ergänzt beim Eintrag `accounts` unter `DataCategories` den Punkt „gewählte Sprache“ (de/en). `dataexport.Account` bekommt das Feld `language` (fehlt bei `NULL`). `docs/datenschutz/anmeldung.md` wird um einen Satz ergänzt.

## Nicht im Umfang
- Go-Texte des Kerns (Mail, Datenexport-Bericht, Verarbeitungsverzeichnis, Benachrichtigungen) und `docs/hilfe`. Sie kommen in c-ii und c-iii.
- CLI-Befehl für die Sprache, Sprachwahl durch Admins für fremde Konten, `OFFERED` erweitern (bleibt `de`/`en`).
- Module, die die Leiste nicht einbinden, und die OIDC-Claim `locale`.

## Akzeptanzkriterien
1. Go-Test (tabellengetrieben) für `PUT/GET /api/v1/me/language` mit `de` → 204, danach `GET` → `de`. `null` → 204, danach `GET` → `null`. `xx`, `DE`, `""`, Zahl und mehr als 1 KiB → 400. Ohne Sitzung → 401. `PUT` mit fremdem `Origin` → 403.
2. Go-Test: Die Migration lehnt `INSERT/UPDATE` mit `language = 'xx'` ab. Die Liste in `i18n.Codes` entspricht genau dem CHECK.
3. Go-Test `topbar`: Konto mit Sprache `en` liefert `account.language = "en"`. Konto ohne Sprache liefert kein Feld `language`. Beide Antworten bestehen die Prüfung gegen `topbar.v1.json`.
4. Go-Test `dataexport`: Die Auskunft eines Kontos mit Sprache enthält `language`. Nach dem Löschen des Kontos ist der Wert weg (die Zeile wird entfernt).
5. vitest Topbar: Ist `account.language = "en"` und die Seite `de`, kommt das Ereignis genau einmal mit `{language:'en'}`. Bei gleicher Sprache oder fehlendem Feld kommt kein Ereignis.
6. vitest chat und imkerei: Nach dem Ereignis mit `en` stehen `i18n.language` und `<html lang>` auf `en`. Bei `fr` bleibt alles wie es ist, weil `fr` nicht angeboten wird.
7. vitest `web/app`: Bei Anmeldung führt eine Sprachänderung in den Einstellungen zu `PUT` mit dem neuen Code. Ein Ereignis mit `en` stellt die Oberfläche auf Englisch um und schreibt `vereinos.settings`.
8. Ablauf: Im Kern auf Englisch umstellen und dann Chat öffnen (Browser `de-DE`). Chat und Leiste sind auf Englisch. `./scripts/check`, `./scripts/browsercheck --core` und `--module chat` sind grün.

## Sicherheit & Datenschutz
- Die Sprache ist ein personenbezogenes Datum des Kontos. Zweck: Oberfläche und künftig Mails in der gewünschten Sprache. Rechtsgrundlage und Löschfrist wie beim Konto, die Spalte geht mit der Zeile. Sie steht im Verarbeitungsverzeichnis und in der Auskunft (Art. 15/20).
- Nur die Person selbst liest und ändert die eigene Sprache. Es gibt keine Admin-API und keine Ausgabe in Logs oder im Prüfprotokoll.
- Module erhalten die Sprache nur über die Leiste (CORS-Allowlist wie bisher), nicht über OIDC und nicht über eine neue Schnittstelle. `/api/v1/me/language` sendet keine CORS-Header.
- Der Wert wird an drei Stellen geprüft: Allowlist in Go, CHECK in SQLite und `isOffered` im Client. So kann ein manipulierter Wert weder Pfade noch Inhalte beeinflussen (`loadLanguage` nutzt nur bekannte Codes).

## Bedienung
Es gibt keinen neuen Assistenten. Die bestehende Sprachauswahl in den Einstellungen bekommt einen Hinweis über i18n (de/en): „Gilt für dein Konto, auch in den Modulen.“ Schlägt das Speichern am Konto fehl, gilt die Wahl trotzdem lokal und ein Hinweis erscheint (i18n). Beim Umschalten bleibt der alte Text stehen, bis die neue Sprache geladen ist.

## Vorbild
Home Assistant speichert die Sprache im Benutzerprofil (`frontend.user_data`) statt nur im Browser. Das Frontend übernimmt sie nach der Anmeldung und überschreibt damit die Browser-Erkennung. Diese Reihenfolge Konto, lokal, Browser übernehmen wir.

## Später
- **c-ii, Go-Texte des Kerns:** Die heutigen Go-Maps und Templates (`mail/send.go`, `dataexport/report.go`, `ropa/markdown.go`, `notify/settings.go`, `records.Text`) werden auf **i18next JSON v4** umgestellt, wie in `web/`. Die Dateien liegen unter `core/internal/i18n/locales/<code>.json`, werden per `embed` eingebunden und haben Platzhalter `{{x}}`. Ein kleiner Übersetzer kommt nur mit der Standardbibliothek aus: Rückfall Sprache, dann `en`, dann `de`, Plural über eine feste Tabelle. `scripts/i18ncheck` prüft die Dateien mit, und in Weblate gibt es die Komponente `core`. Mails richten sich nach `accounts.language`.
- **c-iii, `docs/hilfe`:** Die Markdown-Seiten bekommen je Sprache einen Ordner. Weblate erhält eine Komponente im Format Markdown (oder po4a), Rückfall auf `en`.
- CLI `vos account language`, OIDC-Claim `locale` für Module ohne Leiste, Modul-Namen im Manifest für alle Sprachen.
