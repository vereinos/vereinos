# i18n Teil c-ii-c: Fehlerseiten von OIDC und Proxy aus den Kern-Locale-Dateien

## Ziel
Die Fehlerseiten der Modul-Anmeldung (`oidc/errorpage.go`) und des Proxys (`ingress/page.go`) haben ihre deutschen und englischen Texte als Go-Literale; Weblate kommt nicht an sie heran. Nach diesem Job stehen sie in `core/internal/i18n/locales/{de,en}.json` und kommen über den Kern-Übersetzer (c-ii-a). Die Seiten bleiben zweisprachig und byteweise gleich; nur die Quelle der Texte wandert.

## Umfang
- **Commit 1 – nur Golden-Tests, kein Produktivcode:**
  - `core/internal/oidc/errorpage_golden_test.go` mit `testdata/errorpage-<code>.golden.html` für `invalid_request`, `invalid_client`, `invalid_redirect_uri`, `server_error` und einen unbekannten Code (Rückfall auf `server_error`); Aufruf über `authorizeError` mit `Accept: text/html`, verglichen wird der Body und zusätzlich Status und `Content-Security-Policy`.
  - `core/internal/ingress/page_golden_test.go` mit `testdata/page-<name>.golden.html` für alle acht `page*`-Werte über `writePage` (GET), `home` mit `&` und `"`, damit das Escaping mitgeprüft wird; dazu ein Fall HEAD (leerer Body).
  - Erzeugen über `-update`-Flag; danach bleiben die Golden-Dateien unverändert (Ausnahme siehe AK 2).
  - Die Seiten sind heute **eine** zweisprachige Seite (de + `<section lang="en">`); „byte-gleich für de/en“ heißt hier: je Seite eine Golden-Datei, die beide Sprachen enthält.
- **Commit 2 – Umbau:**
  - Locale-Schlüssel (verschachtelt, nur `de.json`/`en.json`):
    - `oidc.error_page.heading` („Anmeldung nicht möglich“ / „Sign-in not possible“), `.home`, `.code` („Fehlercode“ / „error code“); `oidc.error.invalid_request`, `oidc.error.not_set_up`, `oidc.error.server_error`.
    - `ingress.page.<name>.title|text|admin` mit `<name>` ∈ `no_module`, `not_found`, `bad_request`, `unreachable`, `timeout`, `open`, `too_large`, `upgrade` (`admin` nur bei `no_module`); `ingress.page.home`.
  - `errorpage.go`: `errorText{De, En}` und die Map `errorTexts` (Code → Schlüssel) bleiben als Struktur, werden aber beim Paketstart aus `i18n.T("de", …)`/`i18n.T("en", …)` gebaut. Die festen Texte im Template (`<title>`, Überschriften, Linktexte, „Fehlercode / error code“) kommen als Felder in die Template-Daten; `<title>` = de + „ – “ + en, Codezeile = de + „ / “ + en.
  - `page.go`: `pageText` bleibt, die acht Werte werden beim Paketstart aus den Schlüsseln gebaut (wie `ropa/toms.go` in c-ii-b). Linktexte im Template ebenso über Daten. Template-Aufbau, `lang`-Attribute, `pageStyle` und damit der CSP-Hash bleiben unverändert.
  - Kein `template.HTML` für Übersetzungen: alle Texte laufen weiter durch das Escaping von `html/template`.
- **Doku:** `docs/ingress.md`, Absatz „Bewusste Ausnahme …“: Texte kommen jetzt aus den eingebetteten Kern-Locale-Dateien (Weblate-Komponente `core`), weiterhin unabhängig vom Bundle und von der Spracherkennung der Oberfläche. Kommentar oben in `page.go` entsprechend.

## Nicht im Umfang
- **`records.go` / `records.Text`:** bleibt in diesem Job unverändert. Begründung: `records.Text{De, En}` ist Vertragsdatentyp (`vos-records`, JSON des Verzeichnisses); die Texte sind rechtlich formulierte Angaben zu Zweck, Rechtsgrundlage und Löschfrist, die nur auf de/en ausgegeben werden. Eine Verlagerung bringt heute keine weitere Sprache, aber Übersetzer-Änderungen an Rechtstexten über Weblate. Siehe „Später“.
- Sprachwahl per `Accept-Language` (Seiten bleiben zweisprachig de + en).
- Mails und Auskunftsbericht in der Kontosprache (c-ii-d).
- `vos-testcore/corepage.go` (Testwerkzeug, nicht im Kern-Server).
- Keine Migration, keine neue API, keine Änderung an `web/`.

## Akzeptanzkriterien
1. Commit 1 enthält nur Testcode und `testdata/`; die Golden-Tests sind auf diesem Commit grün.
2. Nach dem Umbau sind alle Golden-Tests grün. `git diff <commit1> -- core/internal/oidc/testdata core/internal/ingress/testdata` ist leer – mit genau einer erlaubten Ausnahme: Kommt „To the club's start page“ jetzt als Daten ins Template, macht `html/template` aus `'` ein `&#39;`. Diese Änderung (und nur sie) kommt als eigener Commit, der ausschließlich diese Zeile(n) der Golden-Dateien ändert, mit Begründung in der Commit-Nachricht.
3. `errorpage.go` und `page.go` enthalten keine deutschen oder englischen Fließtexte mehr außer Kommentaren (Prüfung per `grep` auf Umlaute und typische Wörter wie „Modul“, „module“, „Startseite“, „start page“ ohne Kommentarzeilen).
4. Go-Test: jeder in `errorpage.go` und `page.go` verwendete Schlüssel existiert per `i18n.Has` in `de` und `en`; kein gebauter Text ist leer oder enthält `{{`.
5. Bestehende Tests (`errorpage_test.go`, `proxy_test.go` u. a.) bleiben unverändert grün; der CSP-Hash in `pageCSP` ist unverändert.
6. `go run ./scripts/i18ncheck core/internal/i18n/locales` grün (de 100 %, en 100 %); `./scripts/check` grün.

## Sicherheit & Datenschutz
- Keine personenbezogenen Daten, keine neue Verarbeitung, keine Löschfristen betroffen.
- Übersetzungen werden escapt (kein `template.HTML`); CSP der Seiten unverändert (`default-src 'self'` bzw. `'none'` + Style-Hash). Übersetzungen gelangen nur per Pull Request aus Weblate ins Repo; `i18ncheck` verhindert fremde Platzhalter.
- Die Proxy-Seiten bleiben ohne Abhängigkeit von Oberfläche, Datenbank oder Netzwerk: die Locale-Dateien sind eingebettet, ein Fehler darin ist ein Build-/Startfehler (`panic` in `i18n`), kein Laufzeitfall.
- Paket `i18n` bleibt kernintern.

## Vorbild
Wie c-ii-a/b (Home Assistant: Backend-Texte als JSON je Sprache); Muster „Werte beim Paketstart aus Schlüsseln bauen“ aus `ropa/toms.go`.

## Später
- **c-ii-c2:** Fehlerseiten nach `Accept-Language`: erster Block in der gewünschten Sprache, falls sie in `i18n` vollständig übersetzt ist, sonst wie heute de; zweiter Block en; `Vary: Accept-Language`. Erst sinnvoll, wenn weitere Sprachen Übersetzungen haben.
- **`records.go`:** Kern-Verarbeitungen als Locale-Schlüssel (Namensraum `records`, eigene Weblate-Komponente mit Prüfpflicht) zusammen mit „Verzeichnis in der Vereinssprache“ (`records.Text` mit Rückfall bzw. Map je Sprache). Bis dahin bleiben die Literale.
- **c-ii-d:** Test-Mail in `accounts.language` statt `?lang` (Rückfall Vereinssprache, dann de); Auskunftsbericht zusätzlich in der Kontosprache, wenn sie weder de noch en ist; künftige Benachrichtigungs-Mails ebenso (heute gibt es außer der Test-Mail keine Mail mit Kerntext).
