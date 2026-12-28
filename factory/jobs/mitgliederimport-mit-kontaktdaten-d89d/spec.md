# Mitgliederimport mit Kontaktdaten (Issue 36, Release „Umsteigen“)
Grundlage: `kurz-spec.md`, Fassung 3, vom Maintainer freigegeben. Sie gilt bei jedem Zweifel; ihre Punkte sind hier mit (Ablauf n), (Entscheidung n), (f–i) genannt.

## Ziel
Horst lädt seine alte Mitgliedertabelle hoch, und E-Mail, Telefon, Anschrift und Mitgliedsnummer kommen mit. Heute fallen sie weg, obwohl das Register die Felder kennt (Migration 0045). Der Assistent fragt nach, was fehlt oder was Excel verändert hat.

## Umfang
**Datei-Leser nach `sdk/vostable`:** `csv.go`, `xlsx.go`, `ods.go` samt Tests, Fuzz-Tests, `testdata` und Hilfen (`runeOffset`, Codes) aus `core/internal/clubimport` verschieben, Grenzen und Schutz vor Zip-Bomben unverändert. Neu: je Zelle, ob sie eine Zahlenzelle war (XLSX/ODS). Nur Standardbibliothek, `sdk/go.mod` bleibt ohne `require`, Einbindung über das vorhandene `replace`. Fuzz-Pfade in `scripts/check` (Z. 36/37) mitziehen.
**Kern, `core/internal/clubimport`:** Zielfelder `member_number, email, phone, street, postal_code, city, country` mit Synonymen (deutsch, englisch, Schlüssel des Exports). Die Feldliste wird Parameter von Vorschlag und Prüfung der Zuordnung. Vorschau, Digest, Fehler und Änderungen kennen die neuen Felder.
**Antworten des Assistenten:** neues Formularfeld `options` (JSON, höchstens 32 KiB) bei Vorschau und Import: `joined_on` (ein Datum für alle), `fill_postal`, `fill_phone` (bool), `rows` (Zeile → eigenes `joined_on` oder `omit`). Alles geht in den Digest ein. Die Vorschau liefert additiv: ausgeschaltete zugeordnete Felder, offene Fragen mit Anzahl und bis zu 3 Beispielen, doppelte Zeilen, zu prüfende 49er-Nummern, Namenswarnungen (Listen je höchstens 100, mit Kennzeichen „gekürzt“) und die Zahlen „weggelassen“ und „ohne Kontaktdaten“.
**Kern, `core/internal/members`:** `ImportMember`, `ImportUpdate`, `ImportExpect`, `DiffImport`, `applyUpdate`, `ImportWith` um die Felder erweitern (Prüfung über `checkOptional`, in der Transaktion erneut `checkEnabled`). Neu `EnableFields` und `POST /api/v1/members/fields/enable` (Recht `core.club.write`), die nur **hinzufügen**: `PUT /fields` setzt die ganze Liste und könnte mit veraltetem Stand Felder ausschalten und Werte löschen. Ländernamen (de, en) → ISO-Code, Groß-/Kleinschreibung egal.
**Export, `core/internal/clubexport`:** dieselben sieben Felder als Spalten der Mitglieder (CSV, XLSX, JSON), nur wenn eingeschaltet, nicht vorausgewählt.
**Oberfläche:** `web/app/src/pages/admin-import.tsx`, `lib/club-import.ts` (Datei, Zuordnung, Rückfragen, Vorschau als getrennte Bausteine), `admin-export.tsx`, `lib/club-export.ts`, Texte in `locales/de.json` und `en.json`.
**Kommandozeile `vos import members`:** neue Felder in `--map`; `--joined-on`, `--fill-postal`, `--fill-phone`, `--row-date ZEILE=DATUM`, `--omit ZEILE`. Ausgabe nur mit Zahlen, Zeilen, Feldern und Codes, nie Werten.
**KI, `core/internal/ai/tasks.go`:** Bedeutungen der neuen Zielfelder; gesendet wird weiter nur wie heute.
**Doku:** `docs/import.md`, `docs/datenschutz/import.md`, Hilfe (neue Seite `import` in `docs/hilfe/de` und `en`, Eintrag in `web/app/src/lib/help.ts`), dazu `docs/export.md`, `docs/datenschutz/export.md`, `docs/cli.md`, `docs/architektur.md` (nur Aufzählung der SDK-Pakete).

**Annahmen**
- A1 Neuer Schritt „Rückfragen“ zwischen Zuordnung und Vorschau (`WizardSteps` 4), nur wenn es etwas zu fragen gibt. „Später“ merkt keine Antworten: Sie hängen an Zeilen einer Datei, die neu gewählt wird. Die Grenze von 2048 Zeichen in Migration 0034 bleibt, keine neue Migration.
- A2 „Leere Zelle ändert nichts“ gilt bei Personen mit Kennung für alle Felder, auch Name, Eintritt und Austritt. `cancel_leave` und `already_left` entfallen damit für leere Zellen. Das gemeinsame Datum gilt nur für Zeilen, die keine Person im Register über die Kennung treffen.
- A3 Eigenes Datum gibt es nur für doppelte Zeilen, deren Eintritt aus dem gemeinsamen Datum stammt; „Zeile weglassen“ für jede Doppelung aus Name und Datum. Mindestens eine Zeile je Person bleibt. Weggelassene Zeilen werden nicht zusammengeführt, auch nicht ihre Abteilung; der Assistent sagt das. Dieselbe Kennung zweimal bleibt ein Zeilenfehler.
- A4 Für den Anfang einer Telefonnummer zählen Leerzeichen, Klammern, `-` und `/` nicht: `(0371) …` beginnt mit 0. Die Null kommt vor die erste Ziffer.
- A5 Für die Postleitzahl zählt das Land der Zeile, auch wenn die Angabe „Land“ ausgeschaltet ist; bei leerer Zelle einer Person mit Kennung das Land im Register.
- A6 Gleicht ein Wert schon dem Register (Person mit Kennung), gibt es weder Frage noch Fehler; sonst änderte der erneute Import etwas.
- A7 Zeilen, deren Person ohne Kennung schon im Register steht, lösen weder Fragen noch Fehler zu Kontaktdaten aus, denn diese werden nicht übernommen.
- A8 E-Mail-Zellen dürfen 254 Zeichen haben (Grenze des Registers), andere Zellen weiter 200.
- A9 Der Hinweis auf den Export verlinkt ihn mit passender Vorauswahl (Kennung, Namen, Eintritt, eingeschaltete Kontaktfelder). vCard bleibt beim Namen.

## Nicht im Umfang
Geburtsdatum, Bankdaten, Suche und Filter in der Mitgliederliste, Import für Module (Issue 37), Umstieg der CSV-Leser von Spenden und Finanzen, Umzug der Bausteine nach `web/ui`, neuer Tag `sdk/v…`, Veröffentlichung, Release. Kein Merge vor dem Ja des Maintainers.

## Akzeptanzkriterien
Alle Tests nur mit erfundenen Daten. Go-Tests neben dem Code, Oberfläche in `admin-import.test.tsx` und `admin-export.test.tsx`, Ablauf in `web/e2e/flows/core/import.spec.ts`.
1. CSV, XLSX und ODS mit allen sieben Angaben: Spalten werden vorgeschlagen, nach dem Import stehen die Werte im Register.
2. (Ablauf 2) Zugeordnete, ausgeschaltete Angaben: Frage „Jetzt einschalten?“ mit Zweck und Löschfrist je Angabe. Mit Ja sind genau diese zusätzlich an, auch wenn parallel jemand eine andere eingeschaltet hat. Ohne Ja werden die Spalten übersprungen, und der Hinweis aus Kriterium 9 erscheint.
3. (Ablauf 2) Ohne `core.club.write` lehnt die API das Einschalten mit 403 ab; der Assistent nennt, wer es darf, und lässt ohne die Spalten weitermachen.
4. (Ablauf 3) Fehlt die Spalte Eintritt oder sind Zellen leer, wird ein Datum für alle verlangt; vorhandene Daten der Datei bleiben.
5. (Ablauf 4, g) Gleicher Name durch das gemeinsame Datum: Zeilen werden gezeigt; eigenes Datum löst es; „Ist dieselbe Person, Zeile weglassen“ löst es; ohne Wahl `duplicate_in_file`. Die Vorschau nennt die Zahl weggelassener Zeilen. Alle Zeilen einer Person wegzulassen lehnt der Kern ab.
6. (Ablauf 5) PLZ `1067`, Land leer oder Deutschland: eine Frage für alle mit Beispiel 1067 → 01067; Ja ergänzt, ohne Ja Zeilenfehler. Land Österreich: keine Frage, `1010` bleibt.
7. (f) Tabelle: `371…` → eine Frage für alle mit Beispielen, Ja ergänzt, ohne Ja unverändert; `0371…`, `(0371)…`, `+49…` → keine Frage; `49…` → nie ergänzt, in der Vorschau zum Prüfen gezeigt.
8. (f) Mitgliedsnummern aus Zahlenzellen: genau ein Hinweis in der Vorschau, dass Nullen am Anfang fehlen können, nichts ergänzt. Aus Textzellen (`007`): kein Hinweis, Wert unverändert.
9. Person schon im Register oder Einschalten übersprungen: keine Kontaktdaten, Vorschau nennt Anzahl und Weg (Verein exportieren, Angaben in der Export-Datei ergänzen, wieder einlesen).
10. Name schon mit anderem Eintrittsdatum im Register: deutliche Warnung mit Zeile in der Vorschau, vor dem Knopf „Importieren“; der Import bleibt möglich.
11. (Entscheidung 1, 2) Export-Datei mit ergänzten Angaben ändert genau diese Personen. Leere Zellen ändern nichts, der Import löscht nie. Eine passende Mitgliedsnummer ohne Kennung ändert niemanden.
12. (Entscheidung 3, 4) „Deutschland“, „Österreich“, „Germany“, „de“ werden erkannt, Unbekanntes ist ein Zeilenfehler. Straße, PLZ und Ort in einer Spalte werden nicht zerlegt, der Import sagt es.
13. Doppelte Mitgliedsnummer in der Datei oder im Register (ohne Groß-/Kleinschreibung, nach allen Änderungen): Zeilenfehler ohne Namen der anderen Person. Entsteht sie erst nach der Vorschau: 422, kein 500. Tauschen zwei Personen ihre Nummern, gelingt der Import.
14. **Zuerst bauen, Fehler durch Test belegen:** Verschiebt der Import den Eintritt vor das Geburtsdatum, scheitert er heute vermutlich am `CHECK` aus 0045 mit 500 (`applyUpdate` prüft es nicht). Danach: Zeilenfehler ohne Geburtsdatum. Ohne `core.members.birthdate` wird bei eingeschaltetem Geburtsdatum **jeder** frühere Eintritt gleich abgelehnt, wie beim Bearbeiten von Hand (`BirthDateHidden`), damit sich das Datum nicht durch Probieren finden lässt.
15. `member.create` und `member.update` nennen beim Import die gesetzten Felder in `fields`, `email` eingeschlossen. `AddressFromScope` liefert danach dasselbe wie nach einer Änderung von Hand durch eine vereinsweit berechtigte Person.
16. Test am KI-Aufruf: Die Anfrage enthält nur Überschriften und Formen, keinen Namen, keine Adresse, keine Nummer und nichts aus `options`.
17. (h) Sind Kontaktspalten gewählt, steht vor dem Herunterladen, dass die Datei Kontaktdaten enthält und sicher aufbewahrt werden muss. Ohne vereinsweites `core.members.read` 403; ausgeschaltete Angaben werden nicht angeboten und auf direkte Anfrage abgelehnt.
18. (i) Nummern mit `+` am Anfang überstehen Export und erneuten Import in CSV und XLSX unverändert.
19. Alles oder nichts: Ein Fehler in einer Zeile ändert nichts. Weichen Datei, Zuordnung, `options` oder Register von der Vorschau ab: `409 digest_mismatch`.
20. **Abnahme:** 200 erfundene Zeilen als XLSX mit PLZ als Zahlenzellen laufen am Stück durch. Export und erneuter Import derselben Datei: 0 neu, 0 geändert, keine Fragen.
21. `./scripts/check` (mit `packaging/sdkmodule_test.go` und Fuzz-Tests am neuen Ort) und `./scripts/browsercheck --core` sind grün; Bilder aller Schritte des Assistenten liegen dem Ergebnis bei. Die Sicherheitsprüfung läuft vor den anderen Prüfungen.

## Sicherheit & Datenschutz
- **Rechte:** Import weiter `core.members.write` vereinsweit und frische Bestätigung; Einschalten zusätzlich `core.club.write`; kein neues Recht.
- **Export (geprüft):** Er verlangt heute `core.members.read` vereinsweit und frische Bestätigung. Dasselbe Recht zeigt in der Mitgliederliste alle Angaben außer dem Geburtsdatum. Wer es nur für Abteilungen hat, sieht dort Kontaktdaten, darf aber gar nicht exportieren. Punkt h ist damit ohne neues Recht erfüllt und wird mit Test festgehalten.
- **Daten:** Datei, `options`, Beispiele und Listen nur im Speicher der Anfrage und im Browser der importierenden Person (`no-store`). Logs, Prüfprotokoll und Assistenten-Stand enthalten nie Werte, höchstens Feldnamen und Zahlen.
- **Zweck und Frist:** wie `docs/datenschutz/mitglieder-angaben.md` (mit dem Mitglied, beim Ausschalten sofort). Keine neue Datenart, keine neuen Empfänger, keine Migration.
- **Export-Datei:** Schutz vor Formeln (`defuse`) gilt auch für die neuen Spalten; `undefuse` nimmt ihn beim Import zurück.
- **Eingaben:** `options` streng prüfen (unbekannte Felder, fremde Zeilen, ungültige Daten → 400); Fehler nennen Feld und Code, nie Werte.
- **Modulgrenzen:** `sdk/vostable` importiert nichts aus `core/`. Regeln für Mitglieder und die KI-Zuordnung bleiben im Kern.

## Bedienung
- Reihenfolge: Datei → Spalten → Rückfragen (einschalten, Datum für alle, doppelte Zeilen, Postleitzahl, Telefon) → Vorschau. Jede Frage einmal für alle, keine Antwort vorausgewählt. Neue Fragen nach einer Antwort erscheinen im selben Schritt.
- „Später“ und „Jetzt nicht“ in jedem Schritt wie heute. Du-Form, keine Fachwörter („Kennung aus dem Export“ statt UUID), alle Texte über i18n (de, en). Zweck- und Fristtexte aus `memberFields` wiederverwenden.
- Bedienbar bei 360 px und mit Tastatur; Warnungen stehen ganz da, nicht hinter „Mehr anzeigen“.

## Später
Import-Dienst für Module (Issue 37) auf `sdk/vostable`, Bausteine nach `web/ui`, Umstieg von Spenden und Finanzen. Tag für das SDK erst mit eigenem Ja des Maintainers.
