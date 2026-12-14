# i18n Teil a: Sprachdateien der Hauptoberfläche, Prüfung, Weblate-Doku

## Ziel
Vereine in ganz Europa sollen VereinOS in ihrer Sprache nutzen. Bisher kennt `web/app` nur `de` und `en`, es gibt keine Dateien für weitere Sprachen, und niemand prüft, ob Übersetzungen zusammenpassen. Nach diesem Job liegen Platzhalter für alle 24 EU-Amtssprachen und Chinesisch in einem Format, das Codeberg Translate (Weblate) direkt versteht. `./scripts/check` erkennt kaputte Übersetzungen, und fehlende Texte fallen sauber auf Englisch zurück.

## Umfang
- **Format: i18next JSON v4, verschachtelt** (Weblate-Dateiformat „i18next JSON file v4“). Begründung: `web/app`, `web/chat` und `web/imkerei` nutzen es schon, Plurale (`_one`/`_other`/`_few` …) und `{{x}}` versteht Weblate nativ, und es braucht keine neue Abhängigkeit. Go-Texte und `web/topbar` (`{x}`) ziehen in Teil b nach.
- **Dateien** `web/app/src/locales/<code>.json` für `bg cs da el es et fi fr ga hr hu it lt lv mt nl pl pt ro sk sl sv` und `zh-Hans`, jeweils mit dem Inhalt `{}`. `de.json`/`en.json` bleiben unverändert. Keine maschinellen Übersetzungen.
- **`web/app/src/i18n.ts`:**
  - `LANGUAGES` = alle 26 Codes. `OFFERED` = Sprachen, die in Auswahl und Einrichtungsassistent stehen, anfangs `['de','en']` und von Hand gepflegt. Eine Sprache kommt erst dazu, wenn die Prüfung ≥ 90 % Abdeckung meldet.
  - `de`/`en` werden weiter fest eingebunden. Alle anderen Sprachen lädt `import.meta.glob` erst beim Wechsel nach, damit das Bundle nicht wächst.
  - `fallbackLng: ['en','de']`. Leere oder fehlende Schlüssel zeigen also den englischen Text, nie den Schlüssel.
  - `detectLanguage`: Die erste Browser-Sprache aus `OFFERED` gewinnt. `zh`, `zh-CN`, `zh-SG` und `zh-Hans` werden zu `zh-Hans`, `zh-TW`/`zh-HK` nicht. **Annahme:** Ohne Treffer gilt künftig `en` statt `de`, weil Englisch für fremdsprachige Nutzer verständlicher ist. Der bestehende Test `['fr','pl'] → de` wird angepasst.
  - Ein in `vereinos.settings` gespeicherter Wert hat Vorrang vor der Browser-Sprache. Ist er nicht in `OFFERED`, wird wieder neu erkannt.
  - Eine Konto-Einstellung zur Sprache gibt es im Kern noch nicht. Sie ist in diesem Job nicht vorgesehen, siehe „Später“.
- **Sprachnamen:** `language.<code>` in de/en für alle 26 Codes, z. B. „Polski“ (in beiden Dateien jeweils der Eigenname der Sprache).
- **Prüfwerkzeug** `scripts/i18ncheck` (Go, nur Standardbibliothek). Aufruf: `go run ./scripts/i18ncheck <locales-Ordner>…`. Es läuft in `./scripts/check` für `web/app/src/locales` und damit auch ohne pnpm. `gofmt` deckt dann auch `scripts/` ab. Exit 1 bei:
  1. Schlüssel nur in `de` oder nur in `en`, oder leerer Text in `de`/`en`.
  2. Schlüssel in einer Zielsprache, die es in `en` nicht gibt. Ausnahme: zusätzliche Pluralformen `_zero/_two/_few/_many`, wenn `<basis>_other` in `en` existiert.
  3. Platzhalter `{{x}}` einer Zielsprache, die nicht genau denen des `en`-Textes entsprechen (als Menge). Auch `de` wird gegen `en` geprüft.
  4. Ungültiges JSON, Werte, die weder String noch Objekt sind, oder eine Datei, deren Code nicht in der festen Liste steht.
  - Ausgabe: je Fehler Datei, Schlüssel und Grund. Am Ende eine Zeile Abdeckung je Sprache (z. B. `pl 0 %`).
- **Doku:** Abschnitt „Übersetzen“ in `CONTRIBUTING.md`, Einrichtung von Codeberg Translate durch einen Menschen. Inhalt: Projekt anlegen, Komponente `web-app` mit Dateimaske `web/app/src/locales/*.json`, monolingualer Basisdatei `en.json`, Format i18next JSON v4, Sprachcode-Stil BCP 47, Push über Pull Request auf einen Branch `weblate` (kein direkter Push auf `main`), Codeberg-Webhook und Lizenz der Übersetzungen (Projektlizenz).
  - Regeln: `de`/`en` nur per Pull Request ändern. Maschinelle Vorschläge nur als Vorschlag, nie automatisch übernehmen. Ab welcher Abdeckung eine Sprache in `OFFERED` kommt.
  - Kurzer Hinweis in `docs/architektur.md` Abschnitt 7 auf das Format.

## Nicht im Umfang
- `web/chat`, `web/imkerei`, `web/topbar`, Modul-Oberflächen und Go-Texte des Kerns (Mail, Berichte, Fehlerseiten, `docs/hilfe`). Sie kommen in Teil b.
- Die tatsächliche Einrichtung in Weblate, echte Übersetzungen, Rechts-nach-links-Unterstützung (keine EU-Amtssprache braucht sie).

## Akzeptanzkriterien
1. Es gibt 26 Dateien unter `web/app/src/locales/`. Alle außer `de`/`en` enthalten `{}`. `./scripts/check` ist grün.
2. Go-Tests für `i18ncheck` (tabellengetrieben, Testdaten in `testdata/`) decken jeden Fehlerfall 1–4 einzeln ab. Sie prüfen außerdem, dass `pl` mit `x_few` bei vorhandenem `x_other` gültig ist und dass `{{count}}` vs. `{{anzahl}}` scheitert.
3. Wird in `fr.json` ein unbekannter Schlüssel eingetragen, endet `./scripts/check` mit Exit 1 und nennt Datei und Schlüssel.
4. vitest: `detectLanguage(['fr','pl'])` ergibt `en`, `['zh-CN']` ergibt `zh-Hans`, sobald `zh-Hans` in `OFFERED` steht (Test setzt die Liste), `['zh-TW']` ergibt `en`, und `['de-AT']` ergibt `de`.
5. vitest: Eine Testsprache, die nur einen von zwei Schlüsseln übersetzt hat, zeigt für den anderen den englischen Text. Die Sprache wird nachgeladen und nicht im Haupt-Bundle eingebunden: Nach `pnpm build` taucht `fr.json` nur als eigener Chunk auf.
6. Die Sprachauswahl in den Einstellungen und im Einrichtungsassistenten zeigt genau `OFFERED`.
7. `CONTRIBUTING.md` enthält die Weblate-Anleitung mit allen genannten Feldern.

## Sicherheit & Datenschutz
- Es gibt keine neuen personenbezogenen Daten. Die Sprachwahl bleibt wie bisher nur im Browser (`localStorage`) und wird nicht an den Server übertragen.
- Übersetzungen gelten als fremder Inhalt. Sie werden nie als HTML gerendert (React escaped). `escapeValue: false` bleibt nur deshalb zulässig. Das Prüfwerkzeug lehnt Nicht-String-Werte ab.
- Weblate bekommt keinen Schreibzugriff auf `main`, nur Pull Requests (Lieferkette, CRA).

## Bedienung
Kein neuer Assistent. Die bestehende Sprachauswahl (Einstellungen, Schritt „Sprache wählen“) nutzt `OFFERED` und Sprachnamen über i18n. Beim Nachladen einer Sprache bleibt der alte Text stehen, bis die neue Sprache da ist, ohne Flackern auf Schlüssel.

## Vorbild
Home Assistant Frontend: eine Basissprache in Weblate/Lokalise und Sprachdateien je Code. Neue Sprachen erscheinen erst ab einer Mindestabdeckung, fehlende Texte kommen aus Englisch. Das übernehmen wir als `OFFERED` und `fallbackLng`.

## Später
- **Teil b:** `web/chat`, `web/imkerei`, `web/topbar` (auf `{{x}}` umstellen) und Modul-Oberflächen. Sie kommen in dieselbe Prüfung und bekommen je eine eigene Weblate-Komponente.
- **Teil c:** Go-Texte des Kerns (Mail, Datenexport-Bericht, Fehlerseiten) als JSON-Dateien unter `core/internal/i18n` mit derselben Prüfung, dazu `docs/hilfe`.
- Spracheinstellung am Konto (Kern-API), damit Mails und Benachrichtigungen in der Sprache des Mitglieds kommen. Vorrang dann: Konto, Browser-Speicher, Browser-Sprache.
- Abdeckung automatisch aus der Prüfung in `OFFERED` übernehmen und als Abzeichen im README anzeigen.
