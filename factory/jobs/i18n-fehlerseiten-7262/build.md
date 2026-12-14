## Runde 1
Status: FERTIG
Commits:
- d70bcae Pin the OIDC and proxy error pages with golden files
- 962e2c6 Take the OIDC and proxy error page texts from the core locales
- c2e1f6c Accept the escaped apostrophe in the proxy page golden files
Geändert:
- `core/internal/oidc/errorpage_golden_test.go`, `testdata/errorpage-*.golden.html` (Commit 1): Golden-Test über `authorizeError` mit `Accept: text/html` für `invalid_request`, `invalid_client`, `invalid_redirect_uri`, `server_error` und unbekannten Code (`errorpage-unknown`); prüft Body, Status und CSP; `-update` schreibt. In Commit 2 ergänzt um `TestErrorPageTextsExist` (AK 4).
- `core/internal/ingress/page_golden_test.go`, `testdata/page-<name>.golden.html` (Commit 1): alle acht `page*` über `writePage` (GET) mit `home` = `https://verein.example/?a=1&b="2"`, CSP fest als Konstante `goldenCSP` (Hash des unveränderten `pageStyle`, AK 5); Fall HEAD mit leerem Body. In Commit 2 ergänzt um `TestPageTextsExist` (AK 4).
- `core/internal/i18n/locales/{de,en}.json`: Schlüssel `oidc.error_page.{heading,home,code}`, `oidc.error.{invalid_request,not_set_up,server_error}`, `ingress.page.<name>.{title,text}`, `ingress.page.no_module.admin`, `ingress.page.home`; nur de/en, Texte wörtlich wie bisher.
- `core/internal/oidc/errorpage.go`: `errorText{De,En}` bleibt; `errorKeys` (Code → Schlüssel) und daraus beim Paketstart `errorTexts`; feste Seitentexte als `errorPageLabels` (Titel de + „ – “ + en, Codezeile de + „ / “ + en) in den Template-Daten.
- `core/internal/ingress/page.go`: `pageText` bleibt, die acht Werte über `newPageText(name, admin)` beim Paketstart; Linktexte `pageHomeDe/En` als Daten; Template-Aufbau, `lang`, `pageStyle`/CSP unverändert; Kopfkommentar angepasst.
- `docs/ingress.md`: Absatz „Bewusste Ausnahme …“ nennt jetzt die eingebetteten Kern-Locale-Dateien (Weblate-Komponente `core`).
Prüfungen: ./scripts/check – grün (inkl. web, i18n: de 100 %, en ist Quellsprache und paritätsgeprüft); `./scripts/browsercheck` – exit 0; `./scripts/browsercheck --core` – exit 0. Protokolle unter `WT/.cache/`.
Review-Punkte: – (Runde 1)
Hinweise für Reviewer:
- `git diff d70bcae -- core/internal/oidc/testdata core/internal/ingress/testdata` zeigt nur die erlaubte Ausnahme: je Proxy-Golden-Datei die eine Linkzeile `club's` → `club&#39;s` (Commit c2e1f6c, Begründung in der Nachricht). Die OIDC-Golden-Dateien sind unverändert.
- Auf Commit 962e2c6 allein ist `TestPageGolden` rot, weil die Golden-Anpassung laut AK 2 ein eigener Commit sein muss; auf c2e1f6c ist alles grün.
- AK 3: `grep -nE '[äöüÄÖÜß]|Modul|module|Startseite|start page|Anmeldung|Sign-in|error code|Fehlercode'` ohne Kommentarzeilen trifft nur den Bezeichner `pageNoModule`, keinen Text.
- Kein `template.HTML` für Übersetzungen; nur der bisherige `template.CSS(pageStyle)` bleibt.
