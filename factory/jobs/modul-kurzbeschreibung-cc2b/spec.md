# Kurzbeschreibung je Modul (Manifestfeld `summary`)

## Ziel
Ehrenamtliche sehen in der Modulverwaltung heute nur Namen wie „Vereinskasse“ oder „Imkerei“. Woran sie erkennen sollen, wofür sie ein Modul brauchen, steht nirgends. Danach bringt jedes Modul einen Satz in Alltagssprache mit (de/en, höchstens 120 Zeichen). Die Kern-APIs reichen ihn weiter, damit die Oberfläche (paralleler Job „Kern Modulseite gliedern“) ihn anzeigen kann.

## Umfang
- **Manifest** (`core/internal/manifest`): optionales Feld `Summary map[string]string` mit `json:"summary,omitempty"`. Wenn es da ist, gelten genau die Schlüssel `de` und `en` (beide Pflicht, keine weitere Sprache wie bei `right_names`), je 1–120 Zeichen (Runen). Der Text darf nicht nur aus Leerzeichen bestehen und keine Steuer- oder Formatzeichen enthalten (`validLabel`, also auch keine Zeilenumbrüche, Bidi-Zeichen oder Zeichen ohne Breite). Exportiert als `manifest.ValidSummary`. `Validate`/`Parse` und damit `vos module validate` lehnen Verstöße ab und nennen `summary`. `ParseInstalled` ist dagegen tolerant: Eine ungültige `summary` fällt weg, und `ignored` enthält `"summary"`. So läuft ein installiertes Modul weiter.
- **Schema** `sdk/module.schema.json`: Eigenschaft `summary` mit `additionalProperties: false`, `required: [de, en]`, `maxLength: 120` und demselben Zeichenmuster wie `name`. Die Beschreibung sagt: ein Satz, wofür ein Verein das Modul braucht, ohne Fachjargon. Dazu Testfälle unter `sdk/testdata`, wenn die Schema-Tests dort liegen.
- **Supervisor** (`core/internal/supervisor`): `CatalogModule` (`GET /v1/catalog`) und `ModuleStatus` (`GET /v1/modules`, `vos-supervisor list`) bekommen `summary,omitempty`. Der Wert kommt aus dem Katalog-Manifest (Paket oder signierter Katalog) bzw. aus der gespeicherten `module.json`. `summary` gehört nicht zu `consent`: Ändert sich nur die Kurzbeschreibung, braucht ein Update keine Zustimmung.
- **Kern-API** (`core/internal/modules`): `wireModule` und die Katalog-Antwort lesen `summary` optional. Der Kern traut der Supervisor-Antwort nicht und prüft sie mit `manifest.ValidSummary`. Ist sie ungültig, fällt nur das Feld weg, und das Log nennt Modul-ID und `problem=summary`, nie den Inhalt. `moduleJSON` (`GET /api/v1/modules`) und `catalogJSON` (`GET /api/v1/modules/catalog`) geben `summary,omitempty` aus. Bei Modulen, die nur im Kern registriert sind, kommt der Wert wie `Name` aus dem gespeicherten Manifest (`Registered.Summary`); die Angabe des Supervisors hat Vorrang. Ohne Feld bleibt die Antwort wie heute.
- **Web-Typ**: In `web/app/src/lib/modules.ts` bekommen die Typen für Modul und Katalogeintrag `summary?: Record<string, string>`, das ist wortgleich mit dem Modulseiten-Job. Eine Anzeige baut dieser Job nicht.
- **Texte** (Annahme, kleine Umformulierungen erlaubt, solange ≤ 120 Zeichen und ohne Jargon):
  - beitraege: „Legt fest, wer welchen Mitgliedsbeitrag zahlt, und zieht ihn per Lastschrift ein.“ / “Sets who pays which membership fee and collects it by direct debit.”
  - chat: „Kurze Nachrichten im Verein, zu zweit oder in Gruppen – ohne private Messenger-Gruppen.“ / “Short messages within the club, one-to-one or in groups, without private messenger groups.”
  - finanzen: „Das Kassenbuch des Vereins: Einnahmen und Ausgaben mit Beleg, bis zum Jahresabschluss.“ / “The club’s cash book: income and expenses with receipts, up to the year-end closing.”
  - imkerei: „Bienenstände, Völker und Durchsichten festhalten – mit Aufgaben, Behandlungen und Honigverkauf.“ / “Record apiaries, hives and inspections, with tasks, treatments and honey sales.”
  - spenden: „Spenden an den Verein erfassen und Zuwendungsbestätigungen für das Finanzamt ausstellen.“ / “Record donations to the club and issue donation receipts for the tax office.”
- **Versionen**: `module.json` gehört zur Bau-Eingabe. Deshalb steigen die Versionen: beitraege 2026.11.24 → 2026.11.25, chat 2026.11.10 → 2026.11.11, finanzen 2026.11.78 → 2026.11.79, imkerei 2026.11.21 → 2026.11.22, spenden 2026.11.20 → 2026.11.21. Ihre Pins in `packaging/module-images.json` entfallen (danach `{}`); das nächste Release schreibt sie neu, wie in Commit 4697cd97. `packaging/write-catalog` kopiert `module.json` unverändert, `summary` kommt so von selbst ins Paket.
- **Doku** (zusammen höchstens 60 Zeilen): `sdk/pflicht-endpunkte.md` beschreibt das Manifestfeld und die Regeln, `docs/supervisor-schnittstelle.md` nennt `summary` in `/v1/catalog`, `/v1/modules`, `GET /api/v1/modules` und `GET /api/v1/modules/catalog` und erklärt die Untergrenze (siehe Sicherheit).
- Keine Migration im Kern.

## Nicht im Umfang
- Die Anzeige auf Karten und auf der Modulseite (Job „Kern Modulseite gliedern“), die Zeile „Sieht: …“ und vitest für die Anzeige.
- Die Untergrenze `packaging/catalog-floor` anheben und `scripts/catalog-sign` ändern.
- Weitere Sprachen außer de/en, Langbeschreibung, Screenshots und Symbole im Katalog.

## Akzeptanzkriterien
1. Ein tabellengetriebener Test in `core/internal/manifest` prüft Folgendes. Gültig sind: ohne `summary`, de+en mit Umlauten und genau 120 Zeichen. Abgelehnt werden mit einem Fehler, der `summary` nennt: nur `en`, zusätzlich `fr`, 121 Zeichen, nur Leerzeichen, `\n`, U+202E, U+200B und ein leerer Text. `vos module validate` auf ein solches Manifest endet mit Exit-Code ≠ 0.
2. `ParseInstalled` mit ungültiger `summary` liefert das Manifest ohne `summary` und `ignored` mit `"summary"`. Ein Test belegt das.
3. Supervisor-Tests prüfen: `GET /v1/catalog` und `GET /v1/modules` enthalten `summary` für ein Manifest mit Feld (aus Paket- und aus signiertem Katalog) und lassen den Schlüssel ohne Feld ganz weg. Ein Update, das nur `summary` ändert, hat ein leeres `consent`.
4. Kern-Tests in `core/internal/modules` prüfen: `GET /api/v1/modules` und `GET /api/v1/modules/catalog` geben eine gültige `summary` des Supervisors weiter. Fehlt sie (älterer Supervisor), fehlt auch der Schlüssel. Ist sie ungültig (zu lang oder mit Bidi-Zeichen), fehlt der Schlüssel, und das Log enthält die Modul-ID, aber nicht den Text.
5. Alle fünf `modules/<id>/module.json` haben `summary` mit de und en (je ≤ 120 Zeichen) und die oben genannten neuen Versionen. `packaging/module-images.json` enthält keine Pins für diese Versionen mehr, und `packaging/write-catalog` (Packaging-Tests) läuft durch.
6. Die Doku ist wie unter Umfang ergänzt, und `./scripts/check` ist grün, einschließlich Manifestprüfung, Packaging-Tests und Floor-Test von `catalog-sign`.

## Sicherheit & Datenschutz
- Keine personenbezogenen Daten: Der Text ist statisch und kommt vom Herausgeber. Es gibt keine neuen Rechte. Die Endpunkte behalten ihre Rechte (`core.system.read` bzw. das Verwaltungsrecht des Katalogs).
- Texte von Drittanbietern sind nicht vertrauenswürdig. Sie sind kurz begrenzt und frei von Steuer- und Formatzeichen (gegen Bidi-Täuschung). Der Kern prüft sie bei jeder Supervisor-Antwort erneut, und die Oberfläche gibt sie nur als Text aus, nie als HTML. Im Log steht kein Inhalt.
- Abwärtskompatibilität: Supervisoren bis zur Untergrenze 2026.11.14 lesen Manifeste strikt (`DisallowUnknownFields`) und lehnen `summary` ab. Ein signierter Katalog deckt die Manifest-Bytes ab, das Feld lässt sich also nicht nachträglich für alte Supervisoren entfernen. Neuere Kerne mit `summary` sind davon nicht betroffen, weil Kern, Supervisor und Paket-Katalog zusammen im selben `.deb` kommen. `scripts/catalog-sign` lässt Einträge mit `summary` mit einer Meldung weg, solange die Untergrenze darunter liegt. Alte Server sehen deshalb nie einen ungültigen Katalog, die Module kommen weiter über das Paket. Das steht in `docs/supervisor-schnittstelle.md`.
- Modulgrenzen bleiben unverändert: Module lesen ihr eigenes Manifest nicht strikt neu ein, das Feld ändert also nur Kern und Supervisor.

## Vorbild
Home Assistant (Add-on `description` in `config.yaml`, ein kurzer Satz im Store) und YunoHost (`description` je Sprache im Manifest). Wir übernehmen: ein optionaler Kurzsatz im Manifest, je Sprache, ohne Formatierung.

## Später
- Die Untergrenze mit dem nächsten Release auf eine Version mit `summary` anheben, mit Release-Hinweis, damit die fünf Module wieder in signierte Kataloge kommen.
- `summary` in `vos-supervisor list` als Text anzeigen und als Vorschlag in einer Modulvorlage (`vos module new`).
