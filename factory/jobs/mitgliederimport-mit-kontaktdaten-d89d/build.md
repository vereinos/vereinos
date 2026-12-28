## Runde 1
Status: FERTIG

Commits:
- `a4d9fe591` Import: refuse a joining date before the date of birth
- `bd6cf42c0` Move the CSV, XLSX and ODS readers to sdk/vostable
- `f60da2ccb` Members: contact data in an import, enabling single fields
- `a17cf7cea` Import and export contact data of members
- `94c50972a` Import wizard: ask for what the file leaves open
- `92469923e` Document the import and export of contact data
- `8061b4132` Browser check: the import questions and the export note
- `9ed984bda` Import preview: keep field names whole on a phone
- `a1ed59d60` Browser check: name the origin in the module filter flow
- `ff63f1567` Import preview: put the field above the problem in the error table

Geändert:
- `sdk/vostable/`: Datei-Leser aus dem Kern hierher verschoben, dazu je Zelle, ob sie eine Zahlenzelle war; `scripts/check` ruft die Fuzz-Tests am neuen Ort auf.
- `core/internal/clubimport/`: Zielfelder (`targets.go`), Antworten, Rückfragen und Warnungen (`answers.go`), Formularfeld `options`, Digest.
- `core/internal/members/`: Import der sieben Felder, `EnableFields` mit `POST /api/v1/members/fields/enable`, Ländernamen, Schutz des Geburtsdatums.
- `core/internal/clubexport/`: sieben Spalten, nur wenn eingeschaltet.
- `core/internal/ai/tasks.go`: Bedeutung der neuen Felder. `core/cmd/vos/`: neue Optionen von `vos import members`.
- `web/app/`: Assistent in vier Bausteinen (`components/club-import/`), Hinweis im Export, Texte de/en, Hilfe-Link.
- `web/e2e/`: neuer Ablauf „Import mit Kontaktdaten“, Zahlenzellen in `ods.ts`, `vos.look` (nur Bild, ohne axe).
- `docs/`, `CHANGELOG.md`: Import, Export, Datenschutz, CLI, neue Hilfeseite `import` (de, en).
- Außerhalb des Umfangs: `web/e2e/flows/core/modul-herkunft.spec.ts`, nur Spieldaten (siehe unten).

Prüfungen (beide auf `ff63f1567`):
- `./scripts/check` – grün
- `./scripts/browsercheck --core` – grün, 56 Abläufe in 4 Ansichten, 376 Tests

Vorher rot und behoben:
- `./scripts/check`: `select-pages.test.ts` suchte das Auswahlfeld in `admin-import.tsx`; es liegt jetzt in `mapping-step.tsx`. Der Test folgt dorthin.
- `browsercheck`: `core/modul-herkunft` war rot. Das ist kein Fehler dieses Jobs: Der unveränderte Ausgangsstand `9be92fd8d` scheitert genauso (in einer Kopie nachgestellt). Seit `e5c28dc38` steht ein Modul unbekannter Herkunft nur unter „Alle“, die Spieldaten nannten keine Herkunft. Ergänzt in eigenem Commit, kein Produktcode.

Review-Punkte: keine (Runde 1)

### Bilder
Alle aus dem letzten grünen Lauf, nur erfundene Daten. Am Desktop zeigt ein Bild den ganzen Schritt, bei 360 px gibt es zusätzlich Bilder je Abschnitt.

| Schritt | `bilder/desktop/` | `bilder/360px/` |
| --- | --- | --- |
| Datei | 01 | 01 |
| Spalten | 02 | 02 (oberer Teil) |
| Einschalten | 03 | 03, 04 |
| Datum für alle | 03 | 05 |
| Meldung ohne Antwort | 04 | 06 |
| Doppelte Zeilen | 05, 06 (eigenes Datum), 07 (beantwortet) | 07, 08, 11 |
| Postleitzahl | 05 | 09, 12 |
| Telefon | 05 | 10 |
| Vorschau mit Fehlern | 08 | 13, 14 |
| Vorschau mit Warnungen | 09 | 15 bis 18 |
| Export: Spalten | 10 | 19 |
| Export mit Hinweis | 11 | 20, 21 |

- Bei gescrollten Desktop-Bildern (etwa 05 und 06) liegt die Kopfleiste mitten im Bild. Das kommt von der Ganzseitenaufnahme, nicht von der Seite.
- Der Knopf „Choose File“ und `dd.mm.yyyy` sind Texte des englischen Test-Browsers.
- **Einschalten ist im Bild nachgestellt:** Im Testkern sind alle Angaben an, weil andere Abläufe sie brauchen. Der Ablauf ändert deshalb bis zum „Weiter“ die Antwort des Kerns und fängt das Einschalten ab. Der echte Weg ist mit Go-Tests belegt (`TestEnableFields`, `TestContactsDisabled`), nicht im Browser.

### Hinweise für Reviewer
- **Eintritt vor Geburtsdatum (Kriterium 14):** Vermutung bestätigt, der alte Code antwortete mit `500`. Ohne Recht auf das Geburtsdatum wird jeder frühere Eintritt gleich abgelehnt (`birth_date_hidden`).
- **Einschalten:** eigener Endpunkt, der nur hinzufügt. Die Frage gilt für alle genannten Angaben zusammen; einzelne wählt man über die Zuordnung ab. Eingeschaltet wird mit „Weiter“, also schon vor der Vorschau und unabhängig davon, ob der Import danach läuft.
- **`options`:** streng geprüft, im Digest, nie in Logs oder im gespeicherten Stand. Bitte Ablehnungen und Meldungen auf Werte prüfen.
- **Geändertes Verhalten:** Leere Zellen ändern auch Austritt und Namen nicht mehr (`cancel_leave` entfällt). Zeilen zählen auch dann als doppelt, wenn ein anderes Feld fehlerhaft ist.
- **Prüfprotokoll:** `import.members` bekommt `count_omitted`, `columns` nennt nur übernommene Felder.
- **Export-Hinweis** erscheint auch, wenn nur die Mitgliedsnummer gewählt ist, nicht bei vCard.
- **Fehlertabelle der Vorschau:** Das Feld steht jetzt über dem Problem statt in einer eigenen Spalte. Mit drei Spalten zerbrach bei 360 px der Feldname; `9ed984bda` war dafür ein Fehlversuch (der Text lief aus dem Rand), `ff63f1567` ersetzt ihn.
- **Schrittzahl:** Der Assistent zeigt „von 3“, bis feststeht, dass es Rückfragen gibt, danach „von 4“.
- **Verein im Ausland ohne Spalte „Land“:** Eine vierstellige Postleitzahl löst dort die Frage aus, weil ein leeres Land laut Spec wie Deutschland zählt. Der Fehlertext nennt den Ausweg.
- `pnpm install --frozen-lockfile` lief im Worktree; die Lockfile ist unverändert, keine neue Abhängigkeit.
- Kein Tag, Push, Merge oder Pull Request; `.claude/` unverändert. Kein Aufruf wurde abgelehnt.

## Runde 2
Status: FERTIG

Commits:
- `353b3c8dd` Import: turn on details with the import, tell duplicates apart
- `70663cc72` Import wizard: export after the import, clearer questions
- `8df30edb2` Browser check: import into a club with the details turned off
- `aa9ef8bea` Document turning on details with the import

Geändert:
- `core/internal/clubimport/`: Einschalten als Antwort `enable`, Unterschiede doppelter Zeilen, ganze Gruppen in langen Listen, Namenswarnungen im Digest.
- `core/internal/members/`: Einschalten in der Transaktion des Imports. Der eigene Endpunkt `POST /api/v1/members/fields/enable` aus Runde 1 ist entfernt; er war nie veröffentlicht.
- `core/cmd/vos/`: `--enable FELD`, Abbruch statt stillem Weglassen.
- `web/app/`: Rückfragen, Vorschau, Ergebnisseite, Texte de/en, Begriff „Kennung“ im Export.
- `web/e2e/`: neuer Ablauf `core/import-einschalten`, `core/import` ohne nachgestellte Antworten zum Einschalten, Projekte `<Ansicht>-danach`.
- `docs/`, `CHANGELOG.md`: nachgezogen.

Prüfungen:
- `./scripts/check` – grün, gelaufen vor den Commits auf demselben Stand
- `./scripts/browsercheck --core` – grün, 57 Abläufe in 4 Ansichten, alle 381 Tests bestanden (einer davon die Einrichtung)

### Review-Punkte
Alle Befunde sind bearbeitet. UX 2 weicht an einer Stelle bewusst vom Vorschlag ab.

| Befund | Ergebnis |
| --- | --- |
| Sicherheit 1, Namenswarnungen im Digest | behoben, auch für Treffer jenseits der 100 gelisteten; Test `TestNameWarningsInDigestBeyondList` |
| Code 1, lange Liste doppelter Zeilen | behoben: ganze Gruppen, sonst `more`; Test `TestLongListHoldsWholeGroups` |
| Code 2, `isLastRow` anders als der Kern | behoben: Der Kern liefert `base_joined_on` |
| Code 3, Einschalten ohne Nutzen | behoben: Es zählen nur Zeilen, die Kontaktdaten übernehmen. Grenzfall: Fehlt das Eintrittsdatum, ist eine Person vor der Antwort noch nicht als vorhanden erkennbar |
| UI 1, UX 1, „Zum Export“ | behoben: Knopf und Schritte auf der Ergebnisseite. Gibt es nichts zu importieren, stehen die Schritte ohne Knopf in der Vorschau (der Auftrag geht hier weiter als UX 1) |
| UI 2, Umbruch in der Änderungstabelle | behoben: Feld über „Bisher“ und „Neu“, Bild 360px/19 |
| UI 3, Fokus nach „Auswahl aufheben“ | behoben |
| UI 4, Fehlertext mit Abschnitt verknüpft | behoben |
| UI 5, Fristsatz je Angabe | behoben, steht einmal |
| UX 2, falscher Rat bei ausgeschalteten Angaben | behoben: zuerst der kurze Weg (Zurück und Ja, oder Später). Abweichung: Der Weg über den Export wird weiter genannt, weil Kriterium 9 ihn verlangt |
| UX 3, doppelte Zeilen nicht unterscheidbar | behoben, dazu eigener Text, wenn das Datum aus der Datei stammt |
| UX 4, falscher Knopf hervorgehoben | behoben: „Zurück“, solange eine Antwort hilft |
| UX 5, Text bei fehlendem Namen | behoben |
| UX 6, nächster Schritt bei Warnungen | behoben, mit „Andere Datei wählen“ |
| UX 7, UX 8, Begriffe und Sprache | behoben |
| UX 9, `vos` importiert ohne Rückfrage | behoben: bricht ab und nennt `--enable` und `--map FELD=` |

### Ergänzung des Maintainers
1. Alle Befunde: siehe Tabelle.
2. „Zum Export“: auf der Ergebnisseite, in der Vorschau nur angekündigt.
3. Doppelte Zeilen: Zeilennummer und alle Angaben, in denen sich die Zeilen unterscheiden, auch leere. Nur in Antwort und Browser; `vos` nennt weiter nur Zeilen.
4. Einschalten mit dem Import: ging ohne großen Aufwand. Es läuft in derselben Transaktion; Abbruch oder Fehler lassen alles aus. Recht `core.club.write` nötig, geprüft bei Vorschau und Import. Die Vorschau nennt vorher, was eingeschaltet wird. Die Frage heißt deshalb „Diese Angaben mit dem Import einschalten?“ statt „jetzt“.
5. Echter Browser-Ablauf: `core/import-einschalten` schaltet alle Angaben wirklich aus, bricht einmal in der Vorschau ab (Kern: weiter aus), importiert dann wirklich (Kern: an, Werte gespeichert) und geht zum Export. Ein eigener Schritt in der Abnahme-Anleitung ist damit nicht nötig.

### Bilder
Alle aus dem grünen Gesamtlauf, nur erfundene Daten. Bilder aus Runde 1 sind ersetzt.

| Schritt | `bilder/desktop/` | `bilder/360px/` |
| --- | --- | --- |
| Datei, Spalten | 01, 02 | 01, 02 |
| Datum, Postleitzahl, Telefon | 03 | 03 bis 06 |
| Meldung ohne Antwort | 04 | 07 |
| Doppelte Zeilen mit Unterschieden | 05 bis 07 | 08 bis 11 |
| Vorschau mit Fehlern | 08 | 12, 13 |
| Vorschau mit Warnungen | 09 | 14 bis 17 |
| **Änderungstabelle mit Kontaktfeldern** | 10 | 18, **19** |
| Einschalten: Frage, ohne Antwort | 11, 12 | 20, 21 |
| Vorschau nennt das Einschalten | 13 | 22 |
| **Ergebnisseite mit „Zum Export“** | **14** | **23** |
| Export: Spalten, Hinweis | 15, 16 | 24 bis 26 |

Bei gescrollten Desktop-Bildern (etwa 07) liegt die Kopfleiste mitten im Bild; das kommt von der Ganzseitenaufnahme.

### Hinweise für Reviewer
- **Sicherheit:** `enable` in `clubimport/http.go` (Recht), `ImportWith` und `enableTx` in `members/` (Transaktion, nur hinzufügen, `member.fields_set` im Prüfprotokoll), `details` der doppelten Zeilen (Zellen nur in der Antwort).
- **`403` beim Einschalten** trägt `rights: ["core.club.write"]`. Daran unterscheidet die Oberfläche es vom `403` eines Austritts.
- **`vos import members`** endet jetzt auch mit `--dry-run` mit Exit-Code 1, wenn Angaben der Datei ausgeschaltet sind und keine Wahl getroffen ist.
- **Projekte `<Ansicht>-danach`:** laufen erst nach allen anderen Abläufen, weil der Ablauf die Angaben im ganzen Verein löscht. Scheitert vorher etwas, überspringt Playwright sie.
- Kein Tag, Push, Merge oder Pull Request; `.claude/` unverändert; keine neue Abhängigkeit. Kein Aufruf wurde abgelehnt.

## Runde 3
Status: FERTIG

Commits:
- `92ff821e6` Import: bound the name digest, name rows without contact data

Geändert:
- `core/internal/clubimport/`: Prüfsumme je Name statt aller Eintrittsdaten je Zeile, `Enabling` im Digest, neue Liste `contact_rows`.
- `core/cmd/vos/`: nennt die Zeilen, deren Kontaktdaten wegfallen (nur Zeilennummern, keine Namen).
- `web/app/`: Liste in Vorschau und Ergebnisseite, Reihenfolge der Fehlersätze, Menüweg, `aria-describedby`, Texte de/en.
- `web/e2e/`: beide Import-Abläufe prüfen die neue Liste.
- `docs/import.md`, `docs/datenschutz/import.md`: nachgezogen.

Prüfungen (beide auf dem Stand von `92ff821e6`, Check vor dem Commit gelaufen):
- `./scripts/check` – grün
- `./scripts/browsercheck --core` – grün, 57 Abläufe in 4 Ansichten, 380 Tests. Auch der Bericht von Runde 2 nennt 380; die Zahl 381 oben war falsch.

Review-Punkte: alle behoben, keiner weggelassen.

| Befund | Ergebnis |
| --- | --- |
| Sicherheit 1, Speicherbedarf der Namenswarnungen | behoben: je Name einmal SHA-256 über die sortierten Eintrittsdaten, je Zeile nur diese. Test `TestNameWarningsManyNamesakes` mit 3000 Namensgleichen in Register und Datei begrenzt den Umfang und erwartet weiter `409`, wenn eine Person dazukommt |
| Code 1, `Enabling` im Digest | behoben, Test `TestEnablingInDigest` |
| UI 1, Unterschiede nicht verknüpft | behoben: `aria-describedby` am `fieldset`, auch beim Satz ohne Unterschiede |
| UX 1, Menüweg | behoben: „Exportiere die Mitgliederliste mit der Kennung: Verwaltung → Export.“ |
| UX 2, Reihenfolge der Fehlersätze | behoben: zuerst „Zurück“, danach „Die übrigen Zeilen …“. Hilft keine Antwort, bleibt der bisherige Satz |
| UX 3, Zeilen und Namen | behoben, in Vorschau und Ergebnisseite, höchstens 100 Einträge |

Gegenprobe: In einer Wegwerfkopie ohne die beiden Korrekturen schlagen beide neuen Go-Tests fehl. Der Speichertest maß dort 606 MiB zugeteilten Speicher gegenüber 19 MiB mit verschiedenen Namen (Summe aller Zuteilungen, nicht Spitzenwert).

### Bilder
Alle 42 Bilder stammen aus dem grünen Gesamtlauf dieser Runde, Namen und Zuordnung wie in Runde 2. Inhaltlich neu:

| Was | `bilder/desktop/` | `bilder/360px/` |
| --- | --- | --- |
| Reihenfolge der Fehlersätze | 08 | – |
| Zeile und Name bei „Kontaktdaten bleiben draußen“ | 08, 09 | 16 |
| Ergebnisseite mit Name und Menüweg | 14 | 23 |

Bei 360 px beginnt der Ausschnitt 13 erst an der Fehlertabelle, die beiden Sätze stehen darüber.

### Hinweise für Reviewer
- **Sicherheit:** `warnNames` in `answers.go`. `contact_rows` enthält nur Zeilennummer und Name aus der hochgeladenen Datei, höchstens 100, nur in der Antwort (`no-store`).
- **Die Liste nennt alle betroffenen Zeilen,** auch die, bei denen die Angabe nur ausgeschaltet bleibt, nicht nur vorhandene Personen.
- **Digest-Version 7:** Eine Vorschau von vor dem Update muss einmal neu geladen werden.
- Kein Tag, Push, Merge oder Pull Request; `.claude/` unverändert; keine neue Abhängigkeit. Kein Aufruf wurde abgelehnt.

## Runde 4
Status: FERTIG (nur die zwei niedrigen Befunde aus `review-ux-3.md`)

Commits:
- `9b133bb01` Import: put the list of affected rows after the steps

Geändert:
- `web/app/`: Reihenfolge in Vorschau und Ergebnisseite, Texte de/en, Tests für Reihenfolge und Text.
- `docs/import.md`: Platz der Liste nachgezogen.

Prüfungen:
- `./scripts/check` – grün (vor dem Commit, gleicher Stand)
- `./scripts/browsercheck --core` – grün auf `9b133bb01`, 57 Abläufe in 4 Ansichten, 380 Tests

Review-Punkte:
- UX 1, lange Namensliste: anders als vorgeschlagen gelöst. Nicht eingeklappt, weil Hinweise laut Spec ganz dastehen. Die Liste steht jetzt am Ende ihres Kastens, hinter den Schritten und „Zum Export“. Neu davor der Satz „Diese Zeilen sind betroffen:“, sonst stünde sie dort ohne Zusammenhang.
- UX 2, `errorsRest`: behoben, „wählst die Datei noch einmal“ (en: „choose the file once more“).

Bilder: ersetzt sind `bilder/desktop/` 08, 09, 13, 14 und `bilder/360px/` 12 bis 17, 23, alle aus diesem Lauf. Die übrigen stammen aus Runde 3.

Hinweise für Reviewer:
- Was nach dem Kasten kommt, rutscht bei einer langen Liste weiter nach unten: in der Vorschau „Bitte kurz prüfen“, Änderungen, Fehler und die Knöpfe, auf der Ergebnisseite „Zur Mitgliederliste“. Eine lange Liste ist in keinem Bild zu sehen.
- `errorsIntro` („wähle sie danach noch einmal“) hat dieselbe Unschärfe wie `errorsRest`. Nicht Teil des Auftrags, unverändert.
- Kein Tag, Push oder Merge; `.claude/` unverändert.
