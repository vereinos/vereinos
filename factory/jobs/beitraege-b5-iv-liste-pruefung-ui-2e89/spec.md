# Beiträge B5-iv: Oberfläche Vorabankündigungs-Liste und Kassenprüfung

## Ziel
Seit B3b-2 erzeugt das Backend die Vorabankündigungs-Liste (Druck/CSV) und den Kassenprüfungsbericht, die Kassenwartin erreicht beides aber nur über die API. Danach druckt sie die Liste oder lädt die CSV direkt aus der Einzugsvorschau, mit genau den angehakten Wiedereinzügen, und Kassenprüfer sehen auf einer eigenen Seite, welche Mandate und Gläubigerdaten sich seit dem letzten Lauf geändert haben. Dazu kommen kleine Korrekturen aus B5-iii.

## Umfang
`web/beitraege`, Hilfe, Browserprüfung und **eine kleine additive Backend-Erweiterung**. Die Modulversion setzt der builder beim Merge. `modules/beitraege/internal/crypt` wird nicht berührt (X1a läuft parallel).
- **Backend (additiv):** `POST /api/prenotices/list` übergibt heute `nil` an `selectCharges`, Wiedereinzüge fehlen also in der Liste. Neu ist das optionale Feld `recollect_item_ids` (wie bei `POST /api/collections`). `store.PrenoticeListFor` bekommt `recollect ...string` und reicht es an `selectCharges` weiter. Ungültige IDs ergeben `409 recollect_invalid` (Zuordnung in `server.go` besteht schon), mehr als `MaxRecollect` ergeben `400 invalid`. Ohne das Feld bleibt alles wie bisher. Go-Test in `api/prenotices_test.go`, README-Zeile zur Route ergänzen.
- **API/Typen** (`lib/api.ts`, `types.ts`): `api.prenoticeList({collection_date, format, lang, recollect_item_ids?})` über `requestBlob`. Neu ist `getBlob(path)` für GET-Dateien (gleiche Fehlerbehandlung wie `requestBlob`), dazu `api.auditReport(since?)` (JSON) und `api.auditReportCSV(since, lang)`. Typen `AuditReport` und `AuditReportEntry` wie im README.
- **Liste** (`collection-new.tsx`, nur mit `beitraege.einziehen`): Unter den Vorabankündigungs-Warnungen der geladenen Vorschau steht der Abschnitt „Vorabankündigung“ mit einer Sprachauswahl (wie das Mandatsformular, Vorgabe ist die UI-Sprache) und den Knöpfen „Liste drucken“ (`openPrintout`) und „CSV herunterladen“ (`saveFile`, Dateiname aus `Content-Disposition`, sonst `vorabankuendigung-<tag>.csv` bzw. `prenotice-<date>.csv`). Beide senden `collection_date` der Vorschau und genau die angehakten `recollect_item_ids` (ohne Häkchen kein Feld). Der Abschnitt ist auch ohne Warnungen sichtbar, aber nicht bei leerer Vorschau, ohne geladene Vorschau oder bei fehlerhaftem Tag. Danach wird die Vorschau neu geladen, weil sich die Warnungen ändern. `409 creditor_missing`/`recollect_invalid` und `PopupBlockedError` zeigen die vorhandenen Texte. Jede Anfrage geht genau einmal hinaus (`sending`-Ref).
- **Kassenprüfung** (neue Seite `/audit`, `pages/audit.tsx`, mit `beitraege.lesen`): Sie liegt in `nav.ts` unter `/collections` (`BELOW`) und ist auf `/collections` verlinkt. Angezeigt werden „Seit <Zeitpunkt>“ bzw. „Gesamtes Prüfprotokoll (2 Jahre)“ bei `since: null`, dazu die Zählung „angelegt/geändert“ und eine Tabelle (am Handy als Liste) mit Zeit (lokal formatiert), Art (Mandat/Gläubiger), Mandatsreferenz als Link `/mandate?id=` bzw. „gelöscht“ bei `null`, sowie Änderung. `detail` wird über i18n übersetzt (`audit.detail.<WORT>` für CREATED, DELETED, PAYERS, ENDED, REVOKED, EXPIRED, INVALID, NAME, IBAN, CREDITOR, CHANGED), unbekannte Werte erscheinen roh. `sub` wird nicht aufgelöst und nur gekürzt gezeigt. Ein Datumsfeld „Seit“ (optional) wird als lokale Mitternacht in RFC 3339 mit Offset gesendet, „Zurücksetzen“ nimmt den Standard. Der Knopf „CSV herunterladen“ nutzt `getBlob` mit Sprachauswahl. Leerer Bericht: „Keine Änderungen seit …“.
- **Kleinkram B5-iii:**
  - Der `ReturnDialog` nennt in einem Satz, dass die Rücklastschrift nicht rückgängig zu machen ist.
  - Lädt `/api/mandates` noch, zeigt der Dialog an der Zahlerauswahl `<Loading>`. Bei einem Fehler erscheint ein Hinweis mit „Erneut versuchen“, und „Buchen“ ist mit Gebühr gesperrt.
  - Die Wiedereinzug-Häkchen werden geleert, sobald sich der abgefragte Tag (`queried`) ändert.
  - Die MD01/AC04-Warnung im Dialog bekommt ein `sr-only`-Präfix „Warnung:“ wie die Vorabankündigungs-Warnungen.
- **Hilfe** `docs/hilfe/{de,en}/beitraege-einzug.md`: Der Abschnitt `#wiedereinzug` bekommt einen Absatz zur Liste (Druck/CSV, Nachweis „Liste erzeugt am“, Wiedereinzüge vorher anhaken). Neu ist der Abschnitt `#kassenpruefung`, der auch in `required` von `hilfe_test.go` kommt. Die Grenze von 60 Zeilen bleibt, vorhandene Absätze werden bei Bedarf gestrafft. Die Seite `/audit` verlinkt auf `#kassenpruefung`.
- **Tests:** `fake-server.ts` bekommt `POST /api/prenotices/list` (merkt den Body, liefert HTML/CSV) sowie `GET /api/audit-report` und `/csv`. vitest-Fälle kommen in `collections.test.tsx`, `rights.test.tsx` und die neue Datei `audit.test.tsx`. `einzug.spec.ts` öffnet `/audit`.

## Nicht im Umfang
Druckseite der Kassenprüfung, Auflösung von `sub` in Namen, Anschriften im Serienbrief, E-Mail-Versand (B7), `members` am Einzugsposten, sonstiger Kleinkram B5-iii (360-px-Optionen, Feldfehler vom Server, Sperrgrund-Position).

## Akzeptanzkriterien
1. Backend: `POST /api/prenotices/list` mit `recollect_item_ids` eines zurückgebuchten Postens (AM04) führt dessen Mandat mit dem Betrag inklusive Wiedereinzug und schreibt die `LIST`-Zeile mit diesem Betrag. Eine unbekannte oder nicht wieder einziehbare ID ergibt `409 recollect_invalid` ohne geschriebene Zeile. Ohne Feld ist das Ergebnis unverändert (bestehende Golden Files grün). Go-Tabellentest.
2. Rechte: Der Abschnitt „Vorabankündigung“ erscheint nur mit `beitraege.einziehen`. `/audit` und der Link darauf sind mit `beitraege.lesen` sichtbar (vitest, `rights.test.tsx`).
3. Liste drucken: Der Klick öffnet das Fenster vor dem `await`, setzt `opener = null`, sendet genau einmal `{collection_date, format:"html", lang}` und gibt die Objekt-URL wieder frei. Bei blockiertem Fenster geht keine Anfrage hinaus, und der Popup-Text erscheint (vitest).
4. CSV: „CSV herunterladen“ sendet `format:"csv"`, speichert über `saveFile` mit dem Dateinamen des Servers und gibt die URL frei. Ein Doppelklick erzeugt eine einzige Anfrage (vitest).
5. Wiedereinzug: Ohne Häkchen enthält der Body kein `recollect_item_ids`. Mit Häkchen enthält er genau die angehakten IDs und den Tag der Vorschau. `409 recollect_invalid` leert die Häkchen und meldet die Änderung (vitest).
6. Nach erfolgreicher Liste lädt die Vorschau neu. `409 creditor_missing` zeigt seinen Text. Bei leerer Vorschau fehlt der Abschnitt (vitest).
7. Kassenprüfung: Die Seite zeigt Since-Text, Zählung und je Eintrag Zeit, Art, Referenz-Link bzw. „gelöscht“ und den übersetzten `detail`, auch für `since: null` und leere Liste. Ein unbekanntes Detail erscheint roh (vitest, `audit.test.tsx`).
8. Kassenprüfung „Seit“: Ein Datum ruft `GET /api/audit-report?since=<RFC 3339 mit Offset>` auf, „Zurücksetzen“ ruft ohne `since`. Die CSV nutzt dasselbe `since` und die gewählte Sprache und speichert über `saveFile` (vitest).
9. Kleinkram: Der Rücklastschrift-Dialog nennt die Unumkehrbarkeit. Bei ladendem `/api/mandates` zeigt er Laden, bei Fehler Hinweis und Wiederholen, und „Buchen“ mit Gebühr ist gesperrt. Ein Tageswechsel in der Vorschau leert die Häkchen. Die MD01-Warnung hat das `sr-only`-Präfix (vitest).
10. Hilfe: `beitraege-einzug.md` hat in de und en `#kassenpruefung` und den Absatz zur Liste, höchstens 60 Zeilen. `go test ./docs/hilfe/...` ist grün, auch `TestUILinks`.
11. Qualität: Alle neuen Texte gibt es in de und en (`i18n.test.tsx`, `scripts/i18ncheck`), ohne feste Farben. `./scripts/check` ist grün.
12. `./scripts/browsercheck --module beitraege` endet mit Exit 0 (360 px/Desktop, hell/dunkel, axe, CSP, Konsole). `einzug.spec.ts` öffnet `/audit` und sieht die Mandatsänderung aus dem Ablauf.

## Sicherheit & Datenschutz
- Die Oberfläche blendet nur aus, der Server entscheidet: Liste mit `beitraege.einziehen`, Bericht mit `beitraege.lesen`, Gläubiger-ID, Recollect-Prüfung.
- Liste und CSV enthalten Kontoinhaber-Namen und eine maskierte IBAN. Sie werden nicht gespeichert, nicht im Query-Cache gehalten und nicht in URLs oder Logs geschrieben, und Objekt-URLs werden freigegeben. Der Nachweis ist die `prenotices`-Zeile (Frist wie Mandat, besteht seit B3b-2).
- Der Bericht enthält weder IBAN noch Namen. `sub` bleibt eine pseudonyme Kennung. Neu hinzu kommen weder eine Datenart noch ein Speicher. Die Backend-Erweiterung loggt weiterhin nur die Zeilenzahl.

## Bedienung
- Kein Assistent. Knöpfe mit `min-h-12`, am Handy volle Breite, gesperrte Knöpfe nennen den Grund per `aria-describedby`. Die Tabelle hat echte `<th scope>`, am Handy eine Liste.
- Die i18n-Schlüssel liegen unter `collect.prenoticeList*`, `audit.*`, `audit.detail.<WORT>`, `returns.irreversible` und `returns.mandatesError`, Quelle de und en.

## Vorbild
OpenJVerein: Vorabankündigung als Liste/Serienbrief aus dem Abrechnungslauf. Im Haus: `openPrintout`/`saveFile` aus B5-i (Blob, Objekt-URL freigeben, Fenster ohne opener) und die Sprachauswahl des Mandatsformulars.

## Später
Druckseite der Kassenprüfung, Namen zu `sub` über die Kern-API, übriger Kleinkram B5-iii (360 px, Feldfehler vom Server), `members` am Einzugsposten.
