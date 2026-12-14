# Export-Assistent Teil c-i (#28): Vertrag für Moduldaten und Kern-Anbindung

## Ziel
Vorstände und Fachverantwortliche brauchen auch Moduldaten (z. B. die Völkerliste der Imkerei) als Datei, der Export-Assistent kennt bisher nur die vier Kern-Arten. Danach meldet ein Modul seine Exportarten im Manifest an, der Kern holt die Zeilen seitenweise mit Aufruf-Token und schreibt sie in die vorhandenen Formate – mit denselben Regeln (Recht, frische Bestätigung, Prüfprotokoll, keine Daten auf dem Server).

## Umfang
- **Manifest** (`sdk/module.schema.json`, `core/internal/manifest`): `provides.exports`, 1–10 Arten je `{kind, name{de,en}, right, columns[], preselected[]}`. `kind` `^[a-z][a-z0-9_]{0,31}$`, eindeutig; `right` muss in `provides.rights` stehen (Go-Prüfung im Manifest-Paket, Schema kann das nicht); `columns` 1–40 je `{key ^[a-z][a-z0-9_]{0,31}$, name{de,en} je 1–60 Zeichen, personal: bool}`, Schlüssel eindeutig; `preselected` ⊆ `columns`, mindestens eine.
- **Vertrag** `sdk/contracts/vos-club-export.v1.json` + Abschnitt in `sdk/pflicht-endpunkte.md` (optionaler Endpunkt, nur mit `provides.exports`): `GET /vos/club-export/{kind}?subject=…&columns=a,b[&cursor=…]`. Antwort `200 {"contract":"vos-club-export.v1","module","kind","total":int≥0,"rows":[[…]],"next":string|null}`; jede Zeile ein Array in der Reihenfolge von `columns`, Zellen string (≤ 4096 Zeichen) | number | boolean | null. Höchstens 1000 Zeilen und 4 MiB je Seite, `next` `^[A-Za-z0-9_.~-]{1,256}$`. Fehler wie bei den Pflicht-Endpunkten (`vos-error.v1`, 400 `invalid` für unbekannte/doppelte Spalte, 404 `not_found` für unbekannte Art, 405, 401 vor allem anderen). `subject` ist das paarweise Subject des exportierenden Kontos für dieses Modul; das Modul liefert nur, was dieses Konto in seiner Oberfläche sehen darf, und nur die verlangten Spalten. Unbekanntes Subject: `total` 0, leere `rows`.
- **SDK** `sdk/vosconform`: Prüfung einer Antwort gegen v1 inkl. Spaltenzahl je Zeile = verlangte Spalten; `conformtest` bekommt einen optionalen Lauf `ClubExport` für Module mit `provides.exports`.
- **Kern** `core/internal/modcall`: `ClubExportTarget(kind, subject, columns, cursor)`, `MaxClubExportPage = 4 MiB`. `core/internal/clubexport`:
  - Modularten aus den Manifesten aktiver Module; Schlüssel `<modul>.<kind>`, Pfad gleich (ein Pfadsegment, Kern-Pfade haben keinen Punkt), Formate XLSX, CSV, JSON (kein vCard/ICS), Recht = `right` aus dem Manifest.
  - `GET /api/v1/club-export/kinds` listet sie nach den Kern-Arten (sortiert nach Modul-ID, dann Reihenfolge im Manifest), zusätzlich `module`, `name{de,en}`, `column_names{key:{de,en}}`, `personal[]`. Kern-Arten unverändert.
  - `GET …/{modul}.{kind}` und `…/check`: gleiche Prüfung wie Kern-Arten (Recht + frische Sitzung, `ParseRequest` gegen die Spalten des Manifests; `status`/`lang` unbekannt). Download: erste Seite holen, **dann** Prüfprotokoll `export.module` mit `module`, `kind`, `format`, `columns`, `count` (= `total` der ersten Seite), dann Header und Streaming Seite für Seite über den vorhandenen `writer` (CSV-Formelschutz, XLSX inlineStr, JSON-Dokument `vereinos.module-export.v1` mit Liste `rows` aus Objekten). Grenzen: höchstens 100 000 Zeilen/200 Seiten, wiederholter Cursor = Abbruch. Fehler vor dem ersten Byte: `502 module_unavailable` (Modul nicht aktiv/nicht erreichbar/Antwort ungültig); danach Verbindungsabbruch wie bisher (`http.ErrAbortHandler`).
  - Antwortprüfung im Kern: `contract`, `module`, `kind` passen, Spaltenzahl je Zeile stimmt, Zelltypen erlaubt; sonst ungültig.
  - Assistenten-Stand (`WizardState.Validate`) und Schreibtisch-Karte (`desk.go`) lösen Arten über einen Resolver auf (Kern + Manifeste); verschwundene Modulart ⇒ Stand gilt als ungültig, Assistent beginnt von vorn (wie bisher). Keine Migration: der Stand liegt schon als JSON in `export_wizard`.
- **CLI** `core/cmd/vos/export.go`: feste Liste `exportKinds` entfällt, Art wird aus `/kinds` aufgelöst (also auch `vos export imkerei.hives …`).
- **Doku**: `docs/export.md` (Modularten, Rechte, Prüfprotokoll), `docs/datenschutz/export.md`, `docs/architektur.md` Abschnitt 4 (ein Satz zu `provides.exports`), `docs/cli.md`.
- Annahme: Tests laufen mit einem Testmodul (httptest, prüft das Aufruf-Token mit `modcall.Verify`); der erste echte Nutzer kommt in c-ii.

## Nicht im Umfang
Oberfläche des Assistenten für Modularten (c-ii); Imkerei-Endpunkt (c-ii); vereinsweite Exporte über Kontogrenzen eines Moduls hinweg; Dateien/Anhänge; Filter außer Spaltenwahl; ICS/vCard aus Modulen; Import (paralleler Job `clubimport`, Migration 0037 bleibt dort).

## Akzeptanzkriterien
1. `vos module validate` lehnt ab: `exports.right` nicht in `provides.rights`, doppelte `kind`/Spalte, `preselected` außerhalb `columns`, fehlender `name.de`/`en`; nimmt ein gültiges Beispiel an (Tests in `manifest`, Schema-Testdaten).
2. `vosconform` erkennt gültige und ungültige `vos-club-export.v1`-Antworten (falscher `contract`, falsche Spaltenzahl, Objekt als Zelle, zu langer String, ungültiges `next`) – tabellengetriebener Test.
3. `/kinds` listet die Modulart nur, wenn das Konto das Recht hat und das Modul aktiv ist; Kern-Arten unverändert (bestehende Tests grün).
4. Download ohne Recht ⇒ 403 `forbidden`, ohne frische Sitzung ⇒ 403 `reauth_required`, unbekannte Spalte ⇒ 400 `invalid` – jeweils **ohne** Aufruf beim Modul (Testmodul zählt Aufrufe).
5. Ein Download über drei Seiten ergibt CSV, XLSX und JSON mit allen Zeilen in Reihenfolge; das Testmodul sah nur die verlangten Spalten, das richtige paarweise `subject` und gültige Aufruf-Tokens mit passendem `vos_path`.
6. Prüfprotokoll `export.module` steht vor dem ersten Byte, enthält Modul, Art, Format, Spalten, Anzahl, aber keine Zellwerte und kein Subject.
7. Modul nicht erreichbar oder erste Seite ungültig ⇒ 502 `module_unavailable`, kein Protokolleintrag; Fehler auf Seite 2, wiederholter Cursor oder > 100 000 Zeilen ⇒ abgebrochene Verbindung, Log ohne Subject/Werte.
8. CSV-Zelle `=HYPERLINK(…)` aus dem Modul kommt entschärft an; XLSX enthält keine Formeln.
9. `vos export imkerei.hives --format csv --columns …` gegen einen Kern mit Testmodul schreibt die Datei; unbekannte Art nennt die verfügbaren aus `/kinds`.
10. Gespeicherter Assistenten-Stand mit Modulart wird nach Entfernen des Moduls verworfen, Schreibtisch-Karte verschwindet.
11. `./scripts/check` grün.

## Sicherheit & Datenschutz
- Doppelte Rechteprüfung: Kern prüft das Manifest-Recht und die frische Bestätigung; das Modul begrenzt per `subject` auf das, was das Konto sieht, und liefert nur verlangte Spalten (Datensparsamkeit). Kein Export über `/vos/export` (das bleibt Personenauskunft).
- Subject, Cursor und Zellwerte nie in Logs oder Fehlern (`modcall` behält die Regel: Ziel nie geloggt). Nichts wird auf dem Server gespeichert; Stand des Assistenten enthält nur Schlüssel (Löschfrist 90 Tage unverändert).
- `personal` im Manifest steuert den Hinweis in der Oberfläche (c-ii); Spalten mit Personenbezug sollen nicht vorausgewählt sein.
- Grenzen gegen Ressourcenmissbrauch: Seitengröße, Zeilenzahl, Gesamtseiten, 30 s je Seite, Circuit-Breaker von `modcall`.
- Modulgrenzen: Module importieren nur `sdk/`; der Kern kennt keine Modultabellen.

## Vorbild
YunoHost-Paketprüfung (gleicher Konformitätslauf für alle Module, hier `vosconform`); Home Assistant (Fähigkeiten deklarativ im Manifest).

## Später
- **c-ii Imkerei + Oberfläche:** `provides.exports` mit `hives` („Völkerliste“, Recht `imkerei.staende.lesen`, Spalten `apiary`, `name`, `status`, `installation_date`, `notes` [personal]; vorausgewählt `apiary`, `name`, `status`), Endpunkt mit `accessCTE` auf das Subject (eigene + geteilte Stände), `conformtest`-Lauf; Assistent zeigt Modularten mit Namen/Spalten aus `/kinds` (Sprache der Oberfläche, Rückfall en→de), Hinweis bei `personal`-Spalten, `./scripts/browsercheck --core` mit Testmodul.
- Bestandsbuch (Behandlungen) der Imkerei als zweite Art; Chat bietet bewusst keine an.
- Filter je Modulart (z. B. Status), vereinsweite Exporte mit eigenem Admin-Recht.
