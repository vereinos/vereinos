# Finanzen F2b-ii: Oberfläche Import Altbestand

## Ziel
Kassenwarte, die ihr Kassenbuch bisher in Excel geführt haben, können den Import aus F1c bisher nur über die API nutzen. Mit diesem Job gibt es dafür einen geführten Assistenten in der Vereinskasse. Er führt von der CSV-Datei über die Zuordnung und die Vorschau mit Fehlern je Zeile bis zum stimmenden Endbestand und zur Übernahme. Die Sprache ist für Ehrenamtliche ohne Buchhaltungs- oder IT-Wissen verständlich.

## Umfang
Nur `web/finanzen`, Hilfe und Doku. Kein Go-Code, keine Migration, kein neues Recht. Version `module.json` 2026.11.77 (vorläufig).
- **Seite `/import?year=Y`** (`pages/import.tsx`, Teile unter `components/import-*.tsx`, Logik in `lib/import.ts`, Typen in `types.ts`, API-Aufrufe in `lib/api.ts`). Das Menü bleibt gleich: `/import` kommt in `also` von „Kassenbuch“. Einstieg ist ein Link „Altbestand aus Excel übernehmen“ im Kassenbuch. Er erscheint nur mit `finanzen.lesen` + `finanzen.buchen` (`bookAccounts === 'all'`) und nur, wenn ein offenes Jahr gewählt ist.
- **Assistent** mit `SetupWizard` aus `web/ui`, 7 Schritte, „Schritt n von 7“, immer „Später“ und „Jetzt nicht“:
  1. **Datei:** Wahl des Jahrs (nur offene, aus `GET /api/years`), Dateifeld `.csv`, Prüfung auf 1 MiB schon im Browser. Hinweis „In Excel: Datei → Speichern unter → CSV (Trennzeichen-getrennt). Excel speichert nur das aktive Blatt.“ Darunter frühere Importe des Jahrs (`GET …/imports`).
  2. **Spalten:** Nummer der Kopfzeile, je Feld eine Auswahl aus den Spaltenköpfen. Die Köpfe kommen aus `columns` der Antwort `422 invalid_file`/`column_missing` einer ersten Vorschau. Gängige Köpfe (Datum, Text, Betrag, Einnahme, Ausgabe, Konto, Kategorie, Beleg) werden als Vorschlag vorbelegt. Dazu die Wahl „ein Betrag mit Vorzeichen“ oder „Einnahme und Ausgabe getrennt“ und das Dezimalzeichen, beides mit Beispiel.
  3. **Konten:** ohne Kontospalte ein festes Konto, sonst je Wert der Spalte (mit Anzahl der Zeilen) ein aktives Konto.
  4. **Kategorien und Textmuster:** je alter Kategorie ein Ziel. Ziel ist eine Kategorie (Bereich vorbelegt aus der Kategorie, änderbar; Kostenstelle wahlweise), „Umbuchung“ (wahlweise mit Gegenkonto) oder „Überspringen“. Dazu eine Liste von Textmustern „Text enthält … → Ziel“ (höchstens 100, je 60 Zeichen, sortierbar, „der erste Treffer gilt“).
  5. **Vorschau:** Zahlen (Buchungen, Umbuchungen, übersprungen, Fehler), Fehlerliste je Zeile als „Zeile 27 · Kategorie: …“ mit Filter „nur Fehler“ sowie Zeilen mit Ziel und angewandter Regel. Für die **Sammelzuordnung** markiert man Zeilen und wählt „Ziel für markierte Zeilen“; daraus wird `lines`. Bei 360 px Karten statt Tabelle.
  6. **Endbestände:** je Konto Anfangsbestand, vorhandene Buchungen, Einnahmen und Ausgaben des Imports, Bestand danach, Feld „Endbestand laut Excel“ und Differenz. Pflicht laut `required`. Für Gegenkonten ist die Angabe freiwillig, mit Satz, warum sie sich lohnt. `opening_missing` verweist auf die Kontenseite.
  7. **Übernehmen:** Zusammenfassung, der R16-Hinweis als „Vorläufiger Hinweis“ (Text aus §18, über i18n) und Knopf „{n} Buchungen übernehmen“. Er ist nur frei bei `ready` und ohne `already_imported`. Nach `201` kommt eine Meldung mit Zahlen und Link ins Kassenbuch des Jahrs, der Entwurf ist gelöscht.
- **Vorschau-Takt:** Nach jeder Änderung der Zuordnung oder der Endbestände läuft die Vorschau entprellt (ca. 800 ms), immer höchstens eine Anfrage zugleich. Eine veraltete Antwort wird verworfen (Zähler wie in `spenden`). Fehler zeigen die Schritte 5–7. Für Schritt 3 darf eine Zwischenvorschau mit vorläufiger Kontozuordnung laufen, nur um `values` zu holen; ihre Fehler bleiben unsichtbar. Übernommen wird nur mit dem `digest` der letzten Vorschau, die zum aktuellen Stand passt.
- **Antworten:**
  - `429 import_busy`: „Gerade läuft ein anderer Import …“ mit Restzeit aus `Retry-After`, danach ein automatischer neuer Versuch, nach dem dritten Fehlschlag Knopf „Erneut versuchen“.
  - `409 preview_stale`: „Seit der Vorschau hat sich etwas geändert“, neue Vorschau, nichts gebucht.
  - `422 end_balance_mismatch`: zurück zu Schritt 6, je Konto die Differenz aus `accounts`.
  - `already_imported`: Datum und Uhrzeit, in der Vorschau schon vor dem Klick.
  - `422 import_invalid`: zurück zur Fehlerliste.
  - `invalid_file` mit Code und Zeile; `year_not_open`, `year_closed`, `restore_unconfirmed`, `import_timeout` (Satz: nichts gebucht, große Dateien, wenn niemand sonst bucht), `413`.
  - Texte aller Codes aus README „Import Altbestand“ in de und en.
- **Zustand:**
  - Die Datei liegt nur im Zustand der Seite (wie `spenden`).
  - Der Entwurf liegt in `sessionStorage` (`finanzen.import.draft.<Jahr>`, in die Schlüsselliste des Speicher-Tests aufnehmen): Schritt, Zuordnung, Endbestände und `file_sha256`, keine Datei und keine Vorschau. Er gilt nur, solange der Tab offen ist.
  - Nach Neuladen oder „Später“ steht ehrlich da: „Die Datei musst du noch einmal wählen – der Browser behält sie nicht. Deine Zuordnung ist noch da.“ Bei gleicher Datei geht es am gemerkten Schritt weiter. Bei anderer Datei fallen die Zeilenzuordnungen (`lines`) weg, mit Hinweis.
  - „Später“ behält den Entwurf und führt zurück ins Kassenbuch, mit Meldung. „Jetzt nicht“ löscht den Entwurf und führt ebenfalls zurück.
- **Ohne Recht:** Erklärkarte statt Assistent. Sie nennt die nötigen Rechte in den Worten der Oberfläche, erklärt, dass eine Teilkasse nicht reicht, und verlinkt die Hilfe.
- **Hilfe** de+en, je ≤ 60 Zeilen: `docs/hilfe/{de,en}/finanzen-import.md` (Vorbereiten in Excel, Ablauf, Endbestand, Abschrift und Aufbewahrung, Korrigieren per Storno) und `finanzen-import-zuordnen.md` (Spalten, Konten, Kategorien, Textmuster, markierte Zeilen, Umbuchungen, häufige Fehler). Links mit Anker aus jedem Schritt.
- **Doku:** README (Stand-Zeile, Abschnitt Oberfläche), `docs/finanzen-verfahren.md` §18 („Die Oberfläche kommt mit F2b-ii“ ersetzen) und Änderungsverzeichnis, `docs/browserpruefung.md` (neuer Ablauf).
- **E2E** `web/e2e/flows/finanzen/import.spec.ts`:
  - Unter der neuen Sperre `finanzen-import`, Vorbedingungen wie `buchen` (Einrichtung, `confirmRestore`).
  - Erzeugte UTF-8-Datei nur auf `K1`, mit Datum heute. **Nur Vorschauen, nie Übernahme**: Die gemeinsame Testdatenbank bleibt unverändert, und die Sperre verhindert `429` zwischen den Projekten.
  - Ablauf: Fehlerdatei mit Fehlern je Zeile, korrigierte Zuordnung, Sammelzuordnung, falscher Endbestand mit Differenz, R16-Hinweis, „Später“, Neuladen mit Hinweis auf erneute Dateiwahl, „Jetzt nicht“.
  - `vos.check` je Schritt: Fotos zeigen Hinweis **und** die Knöpfe „Später“/„Jetzt nicht“.
  - API nur per `pageFetch`, kein `route.fetch`, keine Zeitlimits anheben.

## Nicht im Umfang
Änderungen am Backend, Übernahme im E2E-Ablauf, echtes `.xlsx`/`.ods`, Zuordnungsvorlagen speichern, Import zurücknehmen, Anfangsbestände/Konten/Kategorien aus dem Assistenten anlegen, Anzeige von `IMPORT_DONE` (das Prüfprotokoll hat keine Oberfläche).

## Akzeptanzkriterien
1. `./scripts/check` grün, Version 2026.11.77, keine Migration, kein Go-Code geändert. Alle bestehenden Tests laufen unverändert. `./scripts/browsercheck --module finanzen` Exit 0.
2. **Rechte** (vitest): Mit lesen+buchen erscheinen Link und Assistent. Mit nur lesen, nur buchen oder Teilkasse gibt es keinen Link, und `/import` zeigt die Erklärkarte mit den fehlenden Rechten. Ohne offenes Jahr gibt es einen Hinweis statt Dateifeld.
3. **Ablauf** (vitest mit Fake-Server, Musterdaten wie `kassenbuch-2025.csv`): Die Schritte 1–7 führen zu genau einem `POST …/imports` mit `file`, `mapping` (Spalten, Konten, Kategorien, Muster, `lines`), `end_balances` und dem `digest` der letzten Vorschau. Die Meldung zeigt 53 Buchungen und 3 Umbuchungen.
4. **Fehlerliste:** Die Antwort der Fehlerdatei zeigt je Zeile Nummer, Feld und übersetzten Code (alle 8 Fehler). Fehlt eine Übersetzung eines README-Codes in de oder en, schlägt ein Test fehl. „Übernehmen“ ist gesperrt, solange `ready` false ist oder `already_imported` gesetzt ist.
5. **Sammelzuordnung und Muster:** Zeilen markieren und ein Ziel wählen erzeugt `lines`. Das Muster „Rücklastschrift“ löst `category_direction` von Zeile 27. Die Reihenfolge der Muster ist änderbar und wird gesendet.
6. **Entprellen:** Fünf Änderungen in kurzer Folge lösen eine Vorschau aus (fake timers). Eine spät eintreffende ältere Antwort überschreibt die neuere nicht.
7. **Antwortcodes:**
   - `429` mit `Retry-After: 5` zeigt die Wartezeit und versucht es nach 5 s erneut.
   - `409 preview_stale` startet eine neue Vorschau und bucht nichts.
   - `422 end_balance_mismatch` führt zu Schritt 6 mit Differenz je Konto.
   - `409 already_imported` zeigt das Datum.
   - `503 import_timeout` und `invalid_file` (`column_missing` bietet die Spaltenwahl an) zeigen ihre Texte.
8. **Zellinhalte nur als Text** (vitest): Spaltenkopf, Konto- und Kategoriewert mit `<img src=x onerror=…>`, `=HYPERLINK(…)` und U+202E erscheinen wörtlich. Es entsteht kein Element, kein Link und keine Umkehr der Nachbartexte (bidi-isoliert).
9. **Zustand:**
   - Nach dem Neuladen steht der Hinweis auf die erneute Dateiwahl da, die Zuordnung ist erhalten.
   - Gleiche Datei: es geht am gemerkten Schritt weiter. Andere Datei: `lines` fallen weg, mit Hinweis.
   - „Jetzt nicht“ löscht den Entwurf.
   - `sessionStorage` enthält weder Dateiinhalt noch Zeilentexte noch Beträge der Zeilen. `localStorage` bleibt unberührt.
10. **R16:** In Schritt 7 steht der Hinweis sichtbar als „Vorläufiger Hinweis“ mit Jahr. Der Text enthält keine Zusage wie „rechtssicher“ oder „GoBD-konform“ (Test auf die Quelle de/en).
11. **Oberfläche:** bei 360 px und am Desktop, hell und dunkel, ohne seitlichen Überlauf. axe ohne Befund, nur Material-3-Tokens (bestehender Test). Jeder Text über i18n.
12. **E2E** (`import.spec.ts`, alle vier Projekte unter `finanzen-import`): Der Ablauf aus „Umfang“ ist grün. Laut `GET /api/years/{Y}/imports` und `GET /api/entries` kommt nichts hinzu. Je Schritt gibt es ein Foto mit Hinweis und Knöpfen. Die Hilfe-Seiten bestehen `docs/hilfe/hilfe_test.go` (≤ 60 Zeilen, de/en).

## Sicherheit & Datenschutz
- Die Oberfläche blendet nur aus, was der Server ablehnt. Für den Import braucht es `finanzen.lesen` + `finanzen.buchen`, eine Teilkasse reicht nie. Kein neues Recht, keine neue Regel.
- Die Datei bleibt nur im Speicher der Seite: nicht in Query- oder Mutation-Cache, nicht in Adresse oder Log. Der Entwurf liegt nur in `sessionStorage` dieses Tabs. Er kann alte Kategorie- und Kontotexte sowie eigene Textmuster enthalten. „Jetzt nicht“ und eine erfolgreiche Übernahme löschen ihn.
- Alle Werte aus der Datei (`columns`, `values`, `text`, Fehlerzeilen) sind ungeprüfte Zellinhalte. Sie werden nur als React-Text gezeigt, bidi-isoliert, nie als HTML, Link oder Formel.
- Modulgrenzen: nur die eigene Modul-API. Die Codes stammen aus dem README von F1c.

## Bedienung
Assistent wie oben, mit „Später“/„Jetzt nicht“. Es gibt Duzen und kurze Sätze, kein Jargon („Grundaufzeichnung“ nur im R16-Hinweis und mit Erklärung). Vor einem Schritt mit Pflichtfeldern sagt der Assistent, was fehlt. „Weiter“ springt nie über Fehler, sondern zeigt sie. Nach Schrittwechsel liegt der Fokus auf dem Titel. Beträge werden mit `formatCents` angezeigt und mit der bestehenden Geldeingabe eingegeben. Alle Texte stehen in `locales/de.json` und `en.json`.

## Vorbild
`web/spenden` Import (S1c/S4a): Datei nur im Seitenzustand, Zähler gegen veraltete Antworten, Fehler als Zeile, Feld und Text, `already_imported`. Der Assistent folgt `SetupWizard` und dem Assistenten „Quelle anschließen“. Für die Spaltenzuordnung dienen hitobito und OpenJVerein als Vorbild.

## Später
- (a) Sammelstorno eines ganzen Imports.
- (b) Zuordnungsvorlagen speichern.
- (c) Kennzeichnung „Abschrift“ in Kassen- und Prüfbericht, falls R16 sie verlangt.
