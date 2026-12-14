# Verarbeitungsverzeichnis zeigt vos-records.v2, Kern auf v2 (#45, Teil b)

## Ziel
Teil a hat den Vertrag `vos-records.v2` eingeführt, aber die Seite `/verwaltung/verarbeitungsverzeichnis` zeigt Empfängerkategorien, Drittlandübermittlungen und Modul-Maßnahmen nicht an. Auch der Kern selbst meldet seine Übermittlungen in die USA (Web-Push, Anmeldung mit Google/Microsoft) bisher nur als Freitext. Danach sieht der Vorstand auf der Seite, im Ausdruck, im Markdown und im Auskunftsbericht alle Angaben nach Art. 30 Abs. 1 lit. d, e, g und Art. 15 Abs. 1 lit. c, Abs. 2 DSGVO. Bei v1-Modulen sieht er, dass Angaben fehlen.

## Umfang
- **`core/internal/records`**: `Core.Contract` = `"vos-records.v2"`, `Core.TOMs` = leeres, nicht-nil Slice (es gelten die Kern-Maßnahmen aus `ropa/toms.go`). Jeder Kern-Record bekommt `RecipientCategories` und `ThirdCountryTransfers`, beide nicht-nil. Regeln:
  - „Keine“ bzw. „nur das Konto selbst“ ergibt `[]`.
  - Einsicht durch berechtigte Personen oder installierte Module ergibt `internal`. Annahme: Module (auch OIDC an Module bei `accounts`, `member_directory`, `data_exports`, `erasures`) gehören zum selben Verantwortlichen. Das Enum hat keinen Wert „Modul“, der Freitext `recipients` nennt sie weiter.
  - `controller`: `internal`, `authority`. `mail`: `processor` (SMTP-Server). `calendar_feeds`: `third_party`, ohne Übermittlungseintrag, weil die Kalender-App die Person selbst wählt.
  - `push_subscriptions` (und `push_queue`, falls dessen `recipients` den Push-Dienst nennt): `third_party`, eine Übermittlung `US`, Empfänger „Push-Dienste der Browser-Hersteller (Google, Apple, Mozilla, Microsoft)“, `adequacy`. In `details` steht: EU-US Data Privacy Framework, soweit zertifiziert, Inhalt Ende-zu-Ende verschlüsselt (Text nach `docs/datenschutz/push.md`).
  - `external_identities`: `third_party`, `US`, Google LLC / Microsoft Corp., `adequacy`, `details` nach `docs/datenschutz/anmeldung.md` (DPF, sonst Standardvertragsklauseln).
  - Die übrigen Texte bleiben unverändert. Die Reihenfolge der Records bleibt (dataexport hängt daran).
- **`core/internal/ropa/markdown.go`**: Der Kern-Abschnitt bekommt `Contract` von `r.Core` und damit die v2-Zeilen. Den Block „Maßnahmen des Moduls“ und den v1-Hinweis gibt es nur bei Modulen, nicht beim Kern.
- **`core/internal/dataexport`**: Im HTML-Bericht (`report.go`, Template `records`) stehen bei v2-Docs zusätzlich die Zeilen „Empfängerkategorien“ und „Drittlandübermittlung“ (Land, Empfänger, Garantie, Details; „Keine“ bei leerem Array), mit Labels de/en in der bestehenden Tabelle. `recordsCtx` bekommt dazu `V2 bool` aus `Doc.Contract`. Das gilt für Kern-Abschnitte und für Module. Den Kommentar „report shows the fields of v1 only“ in `collect.go` anpassen. `core/records.json` im ZIP ist danach v2.
- **`web/app/src/lib/records.ts`**: `ProcessingRecord` bekommt `recipientCategories?: string[]` und `thirdCountryTransfers?: Transfer[]` (`undefined` = v1). `ModulePart` bekommt `contract: 'v1' | 'v2' | null` und `toms: RecordText[]`, der Kern ebenso (`Register.coreContract`). Strenge Prüfung wie bisher: falsche Typen ergeben `invalid_response`, unbekannte Enum-Werte bleiben als Text erhalten.
- **`web/app/src/pages/admin-records.tsx`**:
  - `RecordCard` zeigt bei v2 nach „Empfänger“ die Zeilen „Empfängerkategorien“ (Liste der Bezeichnungen, sonst „Keine“) und „Drittlandübermittlung“ („Keine“ oder je Eintrag Land, Empfänger, Garantie, Details als verschachtelte `dl`). Das Land kommt über `Intl.DisplayNames(type: 'region')` in der Seitensprache, Rückfall ist der Code.
  - `ModuleSection` zeigt bei v2 nach den Records „Maßnahmen des Moduls“ (Liste oder „Keine eigenen; es gelten die Maßnahmen des Kerns“). Bei v1 steht unter der Überschrift ein Hinweis (`role="note"`, `data-records-v1`, Tokens `bg-surface-container-high`/`text-on-surface-variant`, kein Fehlerrot): „Angaben fehlen …“.
  - Der Hinweis und alle v2-Zeilen erscheinen auch im Ausdruck (kein `print:hidden`), Karten bleiben `break-inside-avoid`.
- **i18n** `web/app/src/locales/{de,en}.json` unter `records.`: `field.recipientCategories`, `field.transfers`, `transfer.{country,recipient,safeguard,details}`, `category.{internal,core,processor,third_party,authority}`, `safeguard.{adequacy,scc,bcr,derogation}` (gleiche Bezeichnungen wie `ropa/markdown.go`), `nothing`, `moduleToms.{title,none}`, `v1Missing`.
- **Doku**: `docs/datenschutz/verzeichnis.md` (Seite zeigt v2, Kern ist v2, Abschnitt „Später“), `docs/datenschutz/auskunft.md` nur, wo sich Aussagen ändern.
- Keine Migration, kein neues Recht, keine neue Abhängigkeit.

## Nicht im Umfang
- Rolle (Auftragsverarbeitung, gemeinsame Verantwortung), Herkunft der Daten, maschinenlesbares Fristereignis.
- Frist, ab der v1 als veraltet gilt.
- Drittlandangaben aus der Konfiguration ableiten (eigener SMTP-Server, Kalender-Cloud, Kachel-Host).
- Änderungen am Vertrag `vos-records.v2` oder an `vosconform`.

## Akzeptanzkriterien
1. `records_test.go`: `TestCoreKeepsTheContract` prüft `records.Core` mit `vosconform.Validate(vosconform.RecordsV2, …)`. `TestCoreStaysV1` wird ersetzt durch einen Test, der `push_subscriptions` und `external_identities` mit je einer Übermittlung `US`/`adequacy` und `third_party` verlangt und für jeden Record nicht-nil Arrays.
2. `ropa`: Markdown (de, en) des Kern-Abschnitts enthält die Zeilen Empfängerkategorien/Drittland, bei Push „Vereinigte Staaten“ bzw. den Code, und weder „Maßnahmen des Moduls“ noch den v1-Hinweis. Die bestehenden v1/v2-Modultests bleiben grün.
3. `dataexport`: Ein Bericht-Test zeigt beim Kern-Abschnitt „push“ die Drittlandzeile mit Garantie (de und en). Ein v2-Modul zeigt die Kategorien, ein v1-Modul keine v2-Zeilen. HTML wird maskiert (`<` in `details` erscheint als Text).
4. `records.ts` (vitest): v1-Antwort ergibt `recipientCategories === undefined`. v2-Antwort wird vollständig gelesen, `third_country_transfers: "x"` ergibt `invalid_response`.
5. `admin-records.test.tsx`: Ein v2-Modul zeigt Kategorien, ein Land mit Name, Garantie, Details und die Modul-Maßnahmen. Ein v1-Modul zeigt den Hinweis `data-records-v1`. Leere Arrays zeigen „Keine“. Der Test „renders without missing keys“ deckt de und en ab.
6. `web/e2e/flows/core/verarbeitungsverzeichnis.spec.ts` bleibt grün und prüft zusätzlich: Im Kern-Abschnitt hat der Record `push_subscriptions` die Zeile `t('records.field.transfers')` mit nichtleerem Inhalt.
7. `./scripts/browsercheck --core` auf der Seite ohne neue Befunde (360 px, hell/dunkel, axe), Druckvorschau zeigt v2-Zeilen und Hinweis.
8. `./scripts/check` ist grün.

## Sicherheit & Datenschutz
- Weiterhin nur mit `core.privacy.manage`. Die Angaben beschreiben Verarbeitungen und enthalten keine personenbezogenen Daten.
- Modultexte bleiben nicht vertrauenswürdig: React rendert sie als Text (kein `dangerouslySetInnerHTML`), Markdown und HTML-Bericht maskieren wie bisher.
- Die Kern-Angaben zum Drittland stimmen mit `docs/datenschutz/push.md` und `anmeldung.md` überein. Ändert sich eins, müssen beide mit (Kommentar über `Core`).
- Keine neue Datenart, keine Löschfrist berührt, Modulgrenzen unverändert.

## Bedienung
- Kein Assistent: Es ist eine reine Anzeige. Der v1-Hinweis ist eine Information, keine Aufgabe.
- Alle Texte über i18n (de + en). Länder über `Intl.DisplayNames`, keine eigene Ländertabelle.

## Vorbild
- Darstellung wie die vorhandenen Felder der `RecordCard` und wie die Markdown-Ausgabe aus Teil a: dieselben Bezeichnungen, damit Seite, Ausdruck und Datei übereinstimmen.

## Später
- Rolle, Herkunft der Daten, Fristereignis (neuer Vertragsteil).
- Frist, ab der v1 als veraltet gilt, und eine Warnung, sobald sie überschritten ist.
- Drittlandangaben aus der Konfiguration (SMTP-Host, Kachel-Host der Imkerei).
