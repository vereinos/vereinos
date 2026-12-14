# SDK-Vertrag vos-records.v2: Drittland, Empfängerkategorien, Maßnahmen (Teil a)

## Ziel
Bisher liefern Module über `/vos/records` keine Angaben zur Drittlandübermittlung, zu strukturierten Empfängerkategorien und zu eigenen technisch-organisatorischen Maßnahmen (TOMs). Damit fehlen dem Verein im Verarbeitungsverzeichnis Pflichtangaben nach Art. 30 Abs. 1 lit. d, e und g DSGVO. Danach gibt es den Vertrag `vos-records.v2`, `vosconform` prüft ihn, Imkerei und Chat nutzen ihn, und der Kern nimmt v1 und v2 an und schreibt die neuen Angaben in JSON und Markdown des Verzeichnisses.

## Umfang
- **`sdk/contracts/vos-records.v2.json`** (neu, v1 bleibt unverändert): alle Felder von v1, `contract` = `"vos-records.v2"`, dazu:
  - Oben `toms`: Array von `text` (de+en), Pflicht, 0–50 Einträge. Das sind die Maßnahmen des Moduls zusätzlich zu den Kern-TOMs (lit. g). Ein leeres Array heißt: Es gelten nur die Kern-Maßnahmen.
  - Je Record `recipient_categories`: Pflicht, `uniqueItems`, höchstens 5. Werte aus dem Enum `internal` (berechtigte Personen im Verein), `core` (Kern von VereinOS), `processor` (Auftragsverarbeiter), `third_party` (Dritte in eigener Verantwortung), `authority` (Behörden). Ein leeres Array heißt: keine Empfänger. Das bisherige `recipients` bleibt als Freitext-Beschreibung (lit. d).
  - Je Record `third_country_transfers`: Pflicht, 0–20 Objekte `{country, recipient, safeguard, details}`. `country` folgt ISO 3166-1 alpha-2 `^[A-Z]{2}$`. `recipient` und `details` sind `text`. `safeguard` ist ein Enum: `adequacy` (Art. 45), `scc` (Art. 46 Abs. 2 lit. c), `bcr` (Art. 47) oder `derogation` (Art. 49). Ein leeres Array heißt: keine Übermittlung (lit. e). Annahme: Nur Schlüsselwörter, die `vosconform` schon kann. Bedingungen wie „wenn Übermittlung, dann Garantie“ sind daher als Array-Form gelöst, ohne `if/then`.
- **`sdk/vosconform`**: Konstante `RecordsV2 = "vos-records.v2"`. Die ID-Eindeutigkeit gilt weiter für alle `vos-records.*`. Dazu kommt die Hilfsfunktion `RecordsContract(body) (string, error)`. Sie liest `contract` und erlaubt nur v1 oder v2. Fehlermeldungen nennen Stellen, nie Werte.
- **`sdk/vosconform/conformtest`**: `GET /vos/records` ist mit v1 oder v2 gültig, je nach `contract` der Antwort. Neue Option `RequireRecordsV2 bool` lehnt v1 ab. Die `retained`-Prüfung bleibt für beide.
- **`core/internal/records`**: `Record` bekommt `RecipientCategories []string` und `ThirdCountryTransfers []Transfer` (beide `omitempty`), `Doc` bekommt `TOMs []Text` (`omitempty`). `records.Core` bleibt v1, seine Ausgabe ändert sich byteweise nicht.
- **`core/internal/ropa`**: `decode` erkennt den Vertrag über `RecordsContract`, prüft gegen das passende Schema und nimmt beide an. `ModulePart` bekommt `contract` und `toms` (für v1 leer). Im Markdown:
  - je v2-Record die Zeilen „Empfängerkategorien“ und „Drittlandübermittlung“, mit „Keine“ bei leerem Array, sonst je Eintrag Land, Empfänger, Garantie und Details;
  - je v2-Modul nach seinen Records „Maßnahmen des Moduls“;
  - für v1-Module unter der Modulüberschrift einen Satz: „Angaben zu Empfängerkategorien, Drittlandübermittlung und Maßnahmen fehlen (Modul nutzt vos-records.v1).“
  Labels und Enum-Bezeichnungen stehen in den bestehenden de/en-Tabellen von `markdown.go`, alle Texte werden wie bisher maskiert.
- **Imkerei** (`modules/imkerei/internal/api/vos.go`) auf v2:
  - `map-tiles`: `third_party`, Übermittlung `GB`, Empfänger OpenStreetMap Foundation, `adequacy` (Angemessenheitsbeschluss Vereinigtes Königreich). In `details` steht, dass das für den Standard-Host gilt und ein über `IMKEREI_MAP_TILES` eingestellter Host eigene Angaben braucht.
  - `geocoder`: genauso mit `IMKEREI_GEOCODER` und Nominatim.
  - Übrige Records: `internal` bzw. `[]` und keine Übermittlung.
  - `toms`: 1–3 modulspezifische Maßnahmen, z. B. „ohne Internet, Karte und Geocoder nur nach Klick“.
- **Chat** (`modules/chat/internal/vos/records.go`) auf v2:
  - Records mit Benachrichtigungen bzw. Zählern an den Kern (`messages`, `members`): `internal` + `core`.
  - Übrige: `internal` bzw. `[]`. Keine Übermittlung.
  - `toms`: z. B. „Benachrichtigungen ohne Inhalte, Anhänge nur für Gesprächsmitglieder“.
- **Doku:** Tabelle in `sdk/pflicht-endpunkte.md` (v1 und v2, v2 empfohlen), `docs/datenschutz/verzeichnis.md` (JSON-Form, Markdown, Eintrag unter „Später“ anpassen), `docs/datenschutz/imkerei.md` und `docs/datenschutz/chat.md` nur, wo sich Aussagen ändern.
- Keine Kern-Migration, kein neues Recht.

## Nicht im Umfang
- Anzeige der neuen Angaben in der Oberfläche `web/app/src/pages/admin-records.tsx` (Teil b). Der Parser in `web/app/src/lib/records.ts` ignoriert unbekannte Felder und bleibt unverändert.
- Kern-Records (`records.Core`) auf v2 und Drittlandangaben des Kerns (Push, OIDC).
- Auskunftsbericht (`dataexport`, Art. 15 Abs. 1 lit. c, Abs. 2).
- Rolle (Auftragsverarbeitung, gemeinsame Verantwortung), Herkunft der Daten, maschinenlesbares Fristereignis.

## Akzeptanzkriterien
1. `vosconform.Validate("vos-records.v2", …)`: Tabellentests in `validate_test.go` akzeptieren ein gültiges Dokument mit leeren und mit gefüllten Arrays. Abgelehnt werden: unbekannte Kategorie, doppelte Kategorie, `country` in Kleinbuchstaben, fehlendes `toms`, fehlendes `third_country_transfers`, unbekannte Eigenschaft und doppelte Record-ID. Fehlertexte enthalten keine Werte.
2. `RecordsContract` liefert für v1 und v2 den Namen. Für `vos-records.v3`, fehlendes `contract` und ungültiges JSON liefert es einen Fehler.
3. Alle bisherigen v1-Tests (`vosconform`, `conformtest`, `ropa`, `records`) laufen unverändert grün. `TestCoreKeepsTheContract` gilt weiter für v1.
4. `conformtest`: Ein Testmodul mit v2 besteht. Mit `RequireRecordsV2` fällt ein v1-Modul durch. Ein v2-Modul mit ungültiger Kategorie fällt durch.
5. `ropa`: Ein Testmodul mit v1 und eines mit v2 sind beide `status: ok`. Das JSON enthält `contract`, beim v2-Modul `toms`, `recipient_categories` und `third_country_transfers`. Ein v2-Dokument, das das v2-Schema verletzt, ergibt `invalid`.
6. Markdown (de und en): Beim v2-Modul stehen die Zeilen Empfängerkategorien und Drittland. Wo nichts übermittelt wird, steht „Keine“ bzw. „None“, dazu die Maßnahmen des Moduls. Beim v1-Modul steht der Hinweis „Angaben … fehlen“. Ein `|` oder `#` in `details` wird maskiert.
7. Imkerei und Chat: Ihre bestehenden Tests rufen `/vos/records` auf und prüfen es mit `vosconform` gegen v2 (bzw. `conformtest` mit `RequireRecordsV2`). Imkerei meldet für `map-tiles` und den Geocoder je eine Übermittlung `GB`/`adequacy`, Chat bei `messages` die Kategorie `core`.
8. `./scripts/check` ist grün.

## Sicherheit & Datenschutz
- `/vos/records` enthält keine personenbezogenen Daten. Antworten der Module bleiben nicht vertrauenswürdig: Sie werden gegen das Schema geprüft, sind auf 1 MiB begrenzt und im Markdown maskiert. Logs nennen nur Modul-ID und Status.
- Modulgrenzen: Module importieren nur `sdk/`. Die Kern-Typen in `core/internal/records` bleiben kern-intern.
- Die Angaben der Module sind Selbstauskünfte. Das Verzeichnis zeigt sie, ohne sie zu bewerten. Der Verein bleibt für Abweichungen durch eigene Konfiguration verantwortlich, etwa einen anderen Kachel-Host. Das sagt `details` bei der Imkerei ausdrücklich.
- Keine neue Datenart, keine Löschfrist berührt.

## Vorbild
- hitobito/OpenJVerein haben kein Art.-30-Schema. Übernommen wird das Muster aus dem eigenen Haus: versionierte Verträge nebeneinander (wie `vos-records.v1` neben dem Kern), ein Enum für Kategorien und Freitext für Erläuterungen.
- Garantiearten folgen Kapitel V DSGVO (Art. 45–49).

## Später
- **Teil b:** Oberfläche `admin-records.tsx` zeigt Kategorien, Drittland und Modul-TOMs, bei v1-Modulen den Hinweis „Angaben fehlen“, mit Texten über i18n (de+en) in `web/app/src/locales`. `browsercheck --core`.
- `records.Core` auf v2 (Push-Dienste USA/DPF, OIDC Google/Microsoft), dann Kern-Drittlandangaben auch im Markdown.
- Drittland und Empfängerkategorien im Auskunftsbericht (`dataexport`).
- Rolle, Herkunft der Daten, maschinenlesbares Fristereignis. Drittlandangaben aus der Modulkonfiguration ableiten, z. B. für einen eigenen Kachel-Host.
- v1 als veraltet kennzeichnen und eine Frist setzen, ab der v2 für die Aufnahme ins Repository Pflicht ist.
