## Runde 1
Status: FERTIG
Commits:
- 1332240d finanzen: carry correction as part of the year closing (F4a-iii)
- 71da2f81 finanzen: UI and help for the carry correction (F4a-iii)

Geändert:
- `modules/finanzen/internal/store/migrations/0011_carry_corrections.sql` – neue Tabelle `carry_corrections` mit Triggern: Insert nur mit passender Buchung (Jahr+1, 1.1., Konto, Betrag |O−E|, Richtung), unveränderlich bis auf `created_by_sub` → NULL, kein DELETE vor `retain_until`; `entries_no_reverse_carry` sperrt Storno-INSERTs auf eine Korrekturbuchung.
- `store/carry.go` (neu) – Konstanten (Text, Kategorie-Schlüssel), Fehler `ErrCategoryMissing`/`ErrCarryCorrection`, `correctable`, Formprüfung der Korrekturen, `bookCarryCorrection` (Buchung + Prüfprotokoll + Zeile + `checkCash`), Listen für Übersicht, `CarryCorrectionsBy`.
- `store/closing.go` – `ClosingCarry.difference_cents`/`correctable`; `CloseInput.Corrections`; `CloseYear` lässt `carry_possible` nur bei vollständig abgedeckten korrigierbaren Konflikten durch, prüft Hash vor „Korrektur ohne Konflikt“, bucht alles in derselben Transaktion; `YearClosing.carry_corrections` (nur Antwort).
- `store/entries.go` – `Entry.carry_correction` per LEFT JOIN; `ReverseEntry` → `ErrCarryCorrection`.
- `store/counts.go` – `CountReportData`: eine nach der Zählung gebuchte Korrektur verschiebt den Anfangsbestand, den die Zählung sah (sonst „report does not add up“ → 500 für jede alte Zählung des Folgejahres).
- `store/overview.go`, `store/audits.go` – `carry_corrections` in Übersicht und Prüfseite (Folgejahr, mit Grund), `closing.carry_doc_nos` (Abschlussjahr); beide auf der Prüfseite `omitempty`, damit `facts_sha256` von Jahren ohne Korrektur gleich bleibt.
- `store/purge.go`, `daily/daily.go` – Fristlauf löscht Korrekturen mit den Buchungen ihres Jahres (vor ihnen), zählt und loggt die Anzahl.
- `store/subjects.go` – `/vos/export` listet `carry_corrections` (Jahr, Zeitpunkt; ohne Betrag/Grund); Erase lässt `created_by_sub` stehen.
- `store/audit.go` – Detail `CARRY_CORRECTION`.
- `api/closing.go`, `api/server.go`, `api/vos.go`, `api/records.go` – `corrections[]` im POST, Fehler `409 category_missing`/`409 carry_correction`, `retained` nennt `carry_corrections`, neuer Eintrag in `/vos/records`.
- `printout/report.go`, `printout/overview.go`, `printout/audit.go` (+ Golden `audit_note.html`/`audit_draft.html`) – Hinweissatz R4-y und Tabelle Konto/Beleg/Betrag in Kassenbericht und Jahresübersicht (Druck); Prüfbericht nennt die Belegnummern (ohne Grund).
- Tests: `store/carry_test.go` (neu), `api/carry_test.go` (neu), `printout/printout_test.go` (`TestCarryNote`), angepasst `closing_test.go` (Vorschau-JSON), `store_test.go` (Schema), `api/overview_test.go` (Schlüssel).
- `module.json` – Version 2026.11.25.
- `web/finanzen`: `components/carry-correction.tsx` (neu, Abschnitt + Dialog), `pages/closing.tsx` (Vormerkungen im Seitenzustand, Sperrgrund, Bestätigung, Zählhinweis), `components/entry-list.tsx` (Chip, Grund, kein Storno), `pages/overview.tsx`, `pages/audit.tsx` (neuer Abschnitt „carry“), `types.ts`, `lib/errors.ts`, `locales/{de,en}.json`, `test/fake-server.ts`, `carry.test.tsx` (neu).
- Doku: `docs/finanzen-verfahren.md` (Abschnitt 12, Wiederöffnen, Änderungsverzeichnis), `docs/datenschutz/finanzen.md` (Datenart, R4-m angepasst, R4-w als erledigt/ersetzt durch R4-z, neue Prüfpunkte R4-x bis R4-z mit Entscheidung 2026-11-26, Auskunft/Löschung, Logs), `docs/hilfe/{de,en}/finanzen-abschluss.md` (neuer Abschnitt `#uebertragskorrektur`, Prüfliste ohne „spätere Version“), `docs/hilfe/{de,en}/finanzen-einrichten.md`, `docs/hilfe/hilfe_test.go` (Anker), `modules/finanzen/README.md`.

Prüfungen:
- `./scripts/check` – grün („✓ all checks passed“, `# skipped 0`).
- `./scripts/browsercheck --module finanzen` – grün, Exit 0, 48/48 (alle Abläufe in desktop/mobile hell/dunkel; nur Hinweise „axe ungeprüft 14“, kein Fehler; Bericht `.cache/browsercheck/20261126T185554Z`); keine Zeitüberschreitung, keine Wiederholung nötig.

Review-Punkte: – (Runde 1)

Entscheidungen, wo die Spec schweigt (sichere Lösung):
- **Wiederöffnen/Wiederabschluss nach einer Korrektur:** Die Korrekturbuchung bleibt unverändert stehen (sie liegt im offenen Folgejahr, kein Storno). Der Anfangsbestand des Folgejahres bleibt der übernommene Endbestand E (`CARRIED`, von Hand gesperrt). Beim Wiederabschluss ist O = dieser übernommene Wert: gleicher Endbestand → kein Konflikt, keine Korrektur (eine mitgeschickte Korrektur → `400 invalid`); anderer Endbestand E' mit Konflikt (gezählt/negativ) → wieder korrigierbar über E − E' (zweite Korrektur). Die Summe aller Korrekturen ist dann O₀ − E', jeder Tagesbestand bleibt gleich (Test `TestCarryCorrectionReopen`). Ein anderer Endbestand **ohne** Konflikt (nicht gezählt, nicht negativ) überschreibt den Anfangsbestand wie bisher (R4-m/R4-t), die alte Korrektur bleibt stehen.
- **`closing_id` ohne Fremdschlüssel:** Der Abschluss von year wird ein Jahr vor der Buchung in year+1 gelöscht (Frist year+10 vs. year+11); ein FK würde den Fristlauf des Abschlussjahres blockieren. Die Spalte ist `NOT NULL CHECK (length = 36)`, im Kommentar der Migration begründet.
- **Kategorie mit falscher Richtung:** Hat `cash_difference` eine Richtung, die nicht zur Korrektur passt (nur von Hand anlegbar), antwortet das Modul ebenfalls `409 category_missing` (fail-closed), statt eine Buchung entgegen der Kategorie zu schreiben.
- **Bereich leer:** `area` darf fehlen; dann nimmt der Server `default_area` der Kategorie (die Oberfläche schickt immer einen Bereich, Vorgabe der Kategorie).
- **„Abbrechen“ im Dialog:** verwirft nur die Eingabe des Dialogs; eine schon bestehende Vormerkung bleibt (sonst ginge sie beim bloßen Ansehen verloren). Entfernen geht ausdrücklich mit „Vormerkung entfernen“.
- **Inaktives Konto:** Eine Korrektur geht auch für ein deaktiviertes Konto (der Abschluss trägt deaktivierte Konten mit), daher wird die Buchung ohne `checkAccount`/`checkCategory` direkt über `insertEntry` geschrieben.

Hinweise für Reviewer:
- Eine Korrekturbuchung ist meist eine **Nachbuchung** (`late`, weil sie nach dem 1.1. geschrieben wird, Barkasse > 1 Tag). Das ist wahr und wurde nicht unterdrückt; sie erscheint deshalb auch unter „Nachbuchungen“ der Prüfseite.
- `checklist_sha256` ändert sich einmalig durch die zwei neuen Felder in `carry` (Upgrade: eine offene Seite bekommt einmal `409 checklist_changed`). Gewollt: veraltete Korrekturen fallen damit auf.
- Prüfbericht nennt nur Belegnummern, keinen Grund (Regel aus R13-g „ohne Grund“); die Prüfseite zeigt den Grund.
- `/closing` im Browsercheck: Der e2e-Ablauf kann keinen Konflikt erzeugen (laufendes Jahr nicht vorbei, Zählungen in der Zukunft unmöglich); Abschnitt und Dialog sind daher per vitest geprüft (inkl. 360-px-Struktur), der Browsercheck läuft über die bestehenden Seiten.
- Vorbestehender, seltener Flake gesehen: `TestCountExportErase` prüft `!contains("7777")` im Export – eine zufällige UUID kann das enthalten; 5 Wiederholungen grün, nicht angefasst.

### Wortlaute für den Mensch-Prüfpunkt (de, wörtlich)

Buchungstext: „Übertragskorrektur {Jahr}“ (z. B. „Übertragskorrektur 2025“), Kategorie „Kassendifferenz“.

Hinweissatz Jahresübersicht und Kassenbericht (Druck, `printout.CarryNote`) und Oberfläche der Übersicht: „Enthält eine Übertragskorrektur am 1.1.: Der Anfangsbestand war von Hand anders gesetzt als der gezählte Endbestand des Vorjahres.“ – darunter je Korrektur Konto, Beleg, Betrag mit Vorzeichen.

Prüfbericht (Zeilen der Tabelle „Prüfseite“, nur wenn vorhanden): „Übertragskorrekturen des Abschlusses im Folgejahr“ / „Übertragskorrekturen am 1.1.“ – Wert „{n} ({Belegnummern})“.

**Abschnitt „Übertragskorrektur“ auf /closing**
- `closing.carry.title`: „Übertragskorrektur“
- `closing.carry.text`: „Bei diesen Konten steht der Anfangsbestand {{next}} schon fest, weicht aber vom Endbestand {{year}} ab. Der Abschluss übernimmt trotzdem den Endbestand und bucht die Differenz am 1.1.{{next}} als Übertragskorrektur. Jeder Tagesbestand und jede Zählung in {{next}} bleibt dadurch, wie sie ist.“
- `closing.carry.current`: „Anfangsbestand {{next}} jetzt“
- `closing.carry.carried`: „Übertrag (Endbestand {{year}})“
- `closing.carry.difference`: „Differenz“
- `closing.carry.directionIn`: „Die Korrektur bucht {{amount}} als Einnahme am 1.1.{{next}}.“
- `closing.carry.directionOut`: „Die Korrektur bucht {{amount}} als Ausgabe am 1.1.{{next}}.“
- `closing.carry.open`: „Noch nicht vorgemerkt.“
- `closing.carry.note`: „Übertragskorrektur vormerken…“
- `closing.carry.noted`: „Vorgemerkt, Bereich: {{area}}“
- `closing.carry.notedReason`: „Grund: {{reason}}“
- `closing.carry.change`: „Vormerkung ändern…“
- `closing.carry.remove`: „Vormerkung entfernen“
- `closing.carry.notCorrectable`: „Hier geht keine Übertragskorrektur, weil der Endbestand {{year}} negativ oder zu groß ist. Kläre zuerst die Buchungen im Jahr {{year}}.“
- `closing.carry.categoryMissing`: „Für die Übertragskorrektur fehlt die Kategorie „Kassendifferenz“ (Schlüssel cash_difference). Lege sie unter Einrichten bei den Kategorien an, dann geht es weiter.“
- `closing.carry.help`: „Was ist eine Übertragskorrektur?“

**Prüfpunkt carry_possible (Karte der Prüfliste)**
- `closing.check.carry_possible.hintCorrectable`: „Der Punkt bleibt rot. Abschließen geht trotzdem, wenn du unten für jede Barkasse eine Übertragskorrektur vormerkst; der Abschluss bucht sie dann mit. Damit es nicht wieder passiert: Setze den Anfangsbestand eines neuen Jahres erst nach der Zählung am 31.12.“
- `closing.check.carry_possible.hint`: „Abschließen geht deshalb noch nicht. Bis dahin bleibt das Jahr {{year}} offen, und du kannst weiter buchen. Bei einem negativen Endbestand gibt es keine Übertragskorrektur: Kläre zuerst die Buchungen im Jahr {{year}}. Damit es nicht wieder passiert: Setze den Anfangsbestand eines neuen Jahres erst nach der Zählung am 31.12.“

**Dialog**
- `closing.carry.dialogTitle`: „Übertragskorrektur für {{account}}“
- `closing.carry.dialogText`: „Gebucht wird erst mit dem Abschluss von {{year}}. Bis dahin kannst du die Vormerkung ändern oder entfernen.“
- `closing.carry.account`: „Konto“
- `closing.carry.areaHint`: „Wähle den Bereich, in dem die Kasse ihre Kassendifferenzen bucht. Vorgabe ist der Bereich der Kategorie „Kassendifferenz“.“
- `closing.carry.reason`: „Warum wich der Anfangsbestand ab? (ohne Namen)“
- `closing.carry.reasonHint`: „Der Grund steht im Kassenbuch und auf der Prüfseite und wird 10 Jahre aufbewahrt. Nenne den Fehler, keine Personen.“
- `closing.carry.reasonMissing`: „Bitte nenne einen Grund.“
- `closing.carry.reasonLong`: „Höchstens {{max}} Zeichen.“
- `closing.carry.confirm`: „Ich buche die Übertragskorrektur über {{amount}} am 1.1.{{next}}.“
- `closing.carry.confirmMissing`: „Bitte bestätige die Buchung.“
- `closing.carry.later`: „Die Korrektur lässt sich nicht stornieren. Rückgängig geht nur, wenn das Jahr wiedergeöffnet und neu abgeschlossen wird.“
- `closing.carry.save`: „Vormerken“
- `action.cancel (Knopf)`: „Abbrechen“

**Bestätigung und Ergebnis des Abschlusses**
- `closing.close.whyCarry`: „Gesperrt: Für jede Barkasse mit Konflikt fehlt noch eine Übertragskorrektur.“
- `closing.close.carryIn`: „Übertragskorrektur {{account}}: Einnahme von {{amount}} am 1.1.{{next}}.“
- `closing.close.carryOut`: „Übertragskorrektur {{account}}: Ausgabe von {{amount}} am 1.1.{{next}}.“
- `closing.close.doneCarry`: „Das Jahr {{year}} ist abgeschlossen. Die Endbestände sind als Anfangsbestände {{next}} übernommen, die Übertragskorrekturen sind am 1.1.{{next}} gebucht.“

**Hinweis „Kasse bald zählen“**
- `closing.carry.countTitle`: „Kasse bald zählen“
- `closing.carry.countText`: „Die Übertragskorrektur ist am 1.1.{{next}} gebucht. Die Tagesbestände haben sich dadurch nicht geändert. Zähle die Kasse trotzdem bald, damit Buch und Kasse sicher zusammenpassen.“
- `closing.carry.countLink`: „{{account}} zählen“

**Kassenbuch**
- `ledger.mark.carry (Chip)`: „Übertragskorrektur“
- `ledger.carryReason`: „Übertragskorrektur beim Abschluss {{year}}, nicht stornierbar. Grund: {{reason}}“

**Jahresübersicht (Seite) und Prüfseite**
- `overview.carry.note`: „Enthält eine Übertragskorrektur am 1.1.: Der Anfangsbestand war von Hand anders gesetzt als der gezählte Endbestand des Vorjahres.“
- `overview.carry.item`: „{{account}}: {{docNo}}, {{amount}}“
- `audit.facts.carry`: „Übertragskorrekturen am 1.1.“
- `audit.facts.carryExplain`: „Der Anfangsbestand einer Barkasse war von Hand anders gesetzt als der gezählte Endbestand des Vorjahres. Der Abschluss des Vorjahres hat die Differenz am 1.1. gebucht; die Tagesbestände blieben gleich.“
- `audit.facts.carryClosing`: „Abschluss des Jahres“
- `audit.facts.carryFrom`: „Anfangsbestand vorher“
- `audit.facts.carryTo`: „Anfangsbestand nachher“
- `audit.facts.carryDocNos`: „Übertragskorrekturen {{next}}“

**Fehlertexte**
- `error.code.category_missing`: „Für die Übertragskorrektur fehlt die Kategorie „Kassendifferenz“ (Schlüssel cash_difference). Lege sie unter Einrichten bei den Kategorien an.“
- `error.code.carry_correction`: „Eine Übertragskorrektur lässt sich nicht stornieren. Rückgängig geht nur über Wiederöffnen des Vorjahres und einen neuen Abschluss.“

## Runde 2
Status: FERTIG
Commits:
- fc8be5f1 finanzen: clearer carry correction page, dialog and help (F4a-iii)

Geändert:
- `web/finanzen/src/components/carry-correction.tsx` – `Row` hält nur Beträge auf einer Zeile (Text bricht um, `min-w-0`); Zeile „Konto“ im Dialog gestrichen (Name steht im Titel); „Vormerkung entfernen“ setzt den Fokus auf „Übertragskorrektur vormerken…“ derselben Karte und meldet „Vormerkung entfernt.“ (`role=status` in der Karte); beide Knöpfe je Karte mit `aria-describedby` auf die Kartenüberschrift (Kontoname); Satz zur Vormerkung „nur solange die Seite offen ist“; konkreter Folgesatz je Karte mit echten Beträgen; Nicht-korrigierbar getrennt in „negativ“ (mit Betrag) und „über der Grenze“ (1.000.000.000,00 € = `MaxOpeningCents`/`MaxEntryCents`); Hinweis „nur mit Recht Abschließen“; Knopf gesperrt, solange Kategorien fehlen/laden, mit Hinweis bei Ladefehler; Kategorie mit falscher Richtung eigener Hinweis; Fokus auf erstes fehlerhaftes Feld; `aria-live` am Zähler entfernt; Hilfe-Link auf neue Seite.
- `web/finanzen/src/components/form-dialog.tsx` – Prop `local`: „Vormerken“ geht auch offline (nur Seitenzustand, der Abschluss braucht weiter online).
- `web/finanzen/src/pages/closing.tsx` – reicht `categoriesFailed` durch.
- `web/finanzen/src/pages/audit.tsx` – unter „Nachbuchungen“ steht bei einer Übertragskorrektur der Hinweis `audit.facts.lateCarry`.
- `web/finanzen/src/locales/{de,en}.json` – Texte wie unten; `closing.carry.account` und `closing.carry.notCorrectable` entfernt.
- `web/finanzen/src/carry.test.tsx` – neue/angepasste Tests (Entfernen mit Fokus/Status, `aria-describedby` bei zwei Konten, offline vormerken mit „Ursache nicht mehr feststellbar“, negativ/Grenze, falsche Richtung, Ladefehler Kategorien, Hinweis ohne Recht, Fokus aufs Grundfeld, Prüfseite Nachbuchung markiert, kein Kontoname in `dd` des Dialogs).
- `docs/hilfe/{de,en}/finanzen-uebertragskorrektur.md` (neu) – eigene Hilfeseite: Worum es geht, Beispiel (500/520 €), Schritte als nummerierte Liste, Grund mit Beispielen und ehrlichem Ausweg, nach dem Abschluss/Endgültigkeit, „Wenn es nicht geht“ (Kategorie, negativ, Grenze, an wen wenden). „Tagesbestand“ erklärt. In `hilfe_test.go` eingetragen (Abschnitte + englischer Titel).
- `docs/hilfe/{de,en}/finanzen-abschluss.md` – Stand von main wiederhergestellt (die zusammengelegten Absatzpaare sind wieder getrennt, Abschnitt `#uebertragskorrektur` entfernt), nur der Prüfpunkt „Anfangsbestände lassen sich übernehmen“ verweist auf die neue Seite; 60 Zeilen, Grenze unverändert.
- `docs/hilfe/{de,en}/finanzen-einrichten.md` – Link auf die neue Seite.
- `modules/finanzen/internal/store/carry_test.go` – Teiltest „three rounds with a count in between“: drei Runden, Zählung 2026-01-02 zwischen Runde 2 und 3, `CountReportData` dieser Zählung, `dayBalances` unverändert, Summe der Korrekturen, Kette/Zählungen vollständig; Runde 3 mit Grund „Ursache nicht mehr feststellbar“ (Server nimmt ihn an).
- `modules/finanzen/internal/api/counts_test.go` – `TestCountExportErase` dekodiert den Export und prüft, dass kein Schlüssel auf `_cents` endet (statt „7777“ zu suchen; kein Flake mehr).
- `store/purge.go`, `store/subjects.go` – lange Kommentarzeilen umbrochen.

Prüfungen:
- `./scripts/check` – grün („✓ all checks passed“, `# skipped 0`).
- `./scripts/browsercheck --module finanzen` – grün, Exit 0, 48/48 (nur Hinweise „axe ungeprüft 14“), Bericht `.cache/browsercheck/20261126T192531Z`.

Review-Punkte:
- UI 1 (nowrap/Konto) – behoben: Zeile gestrichen, `Row` nowrap nur für Beträge.
- UI 2 (Fokus nach Entfernen) – behoben: Fokus auf „vormerken…“ derselben Karte, Status „Vormerkung entfernt.“.
- UI 3 (gleichnamige Knöpfe) – behoben: `aria-describedby` auf die `h3` mit Kontonamen (sichtbares Label bleibt gleich, WCAG 2.5.3).
- UI 4 (Fokus erstes Fehlerfeld) – behoben, wie in reverse-dialog/count.
- UI 5 (`aria-live` Zähler) – behoben: entfernt; der Fehler „Höchstens 140 Zeichen.“ steht am Feld.
- UI 6 (offline vormerken) – behoben: `FormDialog local`.
- UI 7 (Fokusring Häkchen dunkel) – im Browsercheck grün; der Dialog ist dort nicht erreichbar (kein Konflikt im e2e erzeugbar), nicht eigens sichtbar bestätigt → siehe unten.
- UX 1 (Vormerkung geht verloren) – behoben: `closing.carry.keep` auf der Seite, Satz im Dialog, Hilfe.
- UX 2 (Zahlenbeispiel) – behoben: Folgesatz je Karte mit echten Beträgen (`directionIn/Out` mit `{{carried}}`), ausführliches Beispiel in der Hilfe.
- UX 3 (Grund) – behoben: Beispiele und „Ursache nicht mehr feststellbar“ im Hinweis und in der Hilfe; Server nimmt ihn an (Go-Test Runde 3, vitest offline).
- UX 4 (nicht korrigierbar) – behoben: zwei Texte (negativ mit Betrag / über 1.000.000.000,00 €), mit Weg und Ansprechperson; `carry_possible.hint` verweist auf den Abschnitt.
- UX 5 (Hilfe lesbar) – behoben: eigene Seite mit Schritten als Liste, Grenze 60 Zeilen nicht angehoben, Absatzpaare in finanzen-abschluss wieder getrennt.
- UX 6 (Endgültigkeit) – behoben: Häkchen „… und weiß, dass sie endgültig ist.“, `later` mit Antrag/zweiter Person.
- UX 7 (Bereich) – behoben: `areaHint` neu.
- UX 8 (category_missing) – behoben: ohne Schlüssel, mit „Recht Einrichten“; Hinweis `onlyClose` für Leser ohne Recht.
- UX 9 (Storno-Knopf) – bestätigt: `reversible()` schließt Korrekturen aus; Test „the cash book shows the chip and the reason and no "Stornieren"“ (Karten und Tabelle) prüft, dass kein Storno-Knopf erscheint.
- UX 10 (Kategorien laden) – behoben: Knopf aus, solange Kategorien nicht da sind; bei Ladefehler Hinweis.
- Code 1 (Flake `TestCountExportErase`) – behoben.
- Code 2 – keine Änderung nötig (laut Review).
- Code 3 (drei Runden, Zählung dazwischen) – behoben.
- Code 4 (falsche Richtung) – behoben: eigener Text auf der Seite (`categoryDirection`) und `error.code.category_missing` nennt die Richtung.
- Code 5 (Nachbuchungen) – behoben: Hinweis in der Liste „Nachbuchungen“ der Prüfseite.
- Code 6 (lange Kommentare) – behoben.

Nicht erledigt (niedrig):
- UI 7: Fokusring des nativen Häkchens im Dunkelthema nicht im Browser angesehen, weil der Browsercheck keinen Übertragskonflikt erzeugen kann (laufendes Jahr nicht vorbei). Nur vitest-Struktur geprüft.

Hinweise für Reviewer:
- Buchhaltungslogik, Server-Code und Fachregeln R4-x/y/z sind unverändert (nur Tests und Kommentarumbrüche in Go).
- Die Grenze 1.000.000.000,00 € ist `MaxOpeningCents`/`MaxEntryCents`; die Oberfläche unterscheidet die Fälle über `carried_cents < 0` (negativ), sonst Grenze.
- Die Kategorieprüfung auf falsche Richtung in der Oberfläche spiegelt `cashDifference` (BOTH oder passende Richtung); der Server bleibt maßgeblich.
- Der Hilfe-Link der Seite geht jetzt auf `/hilfe/finanzen-uebertragskorrektur` (Anker `#uebertragskorrektur` in finanzen-abschluss entfällt).

### Wortlaute für den Mensch-Prüfpunkt (de, wörtlich, Stand Runde 2)

Buchungstext: „Übertragskorrektur {Jahr}“ (z. B. „Übertragskorrektur 2025“), Kategorie „Kassendifferenz“. (unverändert)

Hinweissatz Jahresübersicht und Kassenbericht (Druck, `printout.CarryNote`) und Oberfläche der Übersicht: „Enthält eine Übertragskorrektur am 1.1.: Der Anfangsbestand war von Hand anders gesetzt als der gezählte Endbestand des Vorjahres.“ – darunter je Korrektur Konto, Beleg, Betrag mit Vorzeichen. (unverändert)

Prüfbericht (Zeilen der Tabelle „Prüfseite“, nur wenn vorhanden): „Übertragskorrekturen des Abschlusses im Folgejahr“ / „Übertragskorrekturen am 1.1.“ – Wert „{n} ({Belegnummern})“. (unverändert)

**Abschnitt „Übertragskorrektur“ auf /closing**
- `closing.carry.title`: „Übertragskorrektur“
- `closing.carry.help`: „Was ist eine Übertragskorrektur?“
- `closing.carry.text`: „Bei diesen Barkassen steht der Anfangsbestand {{next}} schon fest, weicht aber vom Endbestand {{year}} ab. Der Abschluss setzt den Anfangsbestand trotzdem auf den Endbestand und bucht den Unterschied am 1.1.{{next}} als Übertragskorrektur. Die Bestände ab dem 1.1. und die Zählungen in {{next}} bleiben dadurch, wie sie sind.“
- `closing.carry.keep`: „Eine Vormerkung gilt nur, solange diese Seite offen ist. Lädst du die Seite neu oder verlässt sie, ist die Vormerkung weg. Gebucht wird erst beim Abschließen, merke also vor und schließe das Jahr {{year}} in einem Zug ab.“
- `closing.carry.onlyClose`: „Vormerken dürfen nur Personen mit dem Recht Abschließen.“
- `closing.carry.categoryMissing`: „Für die Übertragskorrektur fehlt die Kategorie „Kassendifferenz“. Lege sie unter Einrichten bei den Kategorien an, dann geht es weiter. Fehlt dir das Recht Einrichten, bitte eine Person, die es hat.“
- `closing.carry.categoryDirection`: „Die Kategorie „Kassendifferenz“ passt nicht zu dieser Korrektur: Sie ist nur für Einnahmen oder nur für Ausgaben eingerichtet. Stelle sie unter Einrichten bei den Kategorien auf „beides“ um, oder bitte eine Person mit dem Recht Einrichten darum.“
- `closing.carry.categoriesFailed`: „Die Kategorien ließen sich nicht laden, deshalb geht Vormerken gerade nicht. Lade die Seite später neu.“
- `closing.carry.current`: „Anfangsbestand {{next}} jetzt“
- `closing.carry.carried`: „Übertrag (Endbestand {{year}})“
- `closing.carry.difference`: „Differenz“
- `closing.carry.directionIn`: „Der Abschluss setzt den Anfangsbestand {{next}} auf {{carried}} und bucht dazu {{amount}} als Einnahme „Kassendifferenz“ am 1.1.{{next}}. So bleibt der Bestand am 1.1. gleich.“
- `closing.carry.directionOut`: „Der Abschluss setzt den Anfangsbestand {{next}} auf {{carried}} und bucht dazu {{amount}} als Ausgabe „Kassendifferenz“ am 1.1.{{next}}. So bleibt der Bestand am 1.1. gleich.“
- `closing.carry.open`: „Noch nicht vorgemerkt.“
- `closing.carry.note`: „Übertragskorrektur vormerken…“
- `closing.carry.noted`: „Vorgemerkt, Bereich: {{area}}“
- `closing.carry.notedReason`: „Grund: {{reason}}“
- `closing.carry.change`: „Vormerkung ändern…“
- `closing.carry.remove`: „Vormerkung entfernen“
- `closing.carry.removed`: „Vormerkung entfernt.“
- `closing.carry.notCorrectableNegative`: „Hier geht keine Übertragskorrektur: Der Endbestand {{year}} dieser Barkasse ist negativ ({{amount}}), und eine Barkasse kann nicht im Minus ins neue Jahr starten. Prüfe im Kassenbuch die Buchungen {{year}} dieser Barkasse: Fehlt eine Einnahme oder ist eine Ausgabe zu hoch, korrigiere das im Jahr {{year}}. Danach geht der Abschluss. Kommst du nicht weiter, wende dich an die Person, die VereinOS bei euch betreut.“
- `closing.carry.notCorrectableLarge`: „Hier geht keine Übertragskorrektur: Der Endbestand {{year}} oder der Unterschied ist größer als {{max}}, der höchste Betrag einer Buchung. Das ist fast immer ein Tippfehler. Prüfe die Buchungen {{year}} und den Anfangsbestand {{next}} dieser Barkasse. Kommst du nicht weiter, wende dich an die Person, die VereinOS bei euch betreut.“

**Prüfpunkt carry_possible (Karte der Prüfliste)**
- `closing.check.carry_possible.hintCorrectable`: „Der Punkt bleibt rot. Abschließen geht trotzdem, wenn du unten für jede Barkasse eine Übertragskorrektur vormerkst; der Abschluss bucht sie dann mit. Damit es nicht wieder passiert: Setze den Anfangsbestand eines neuen Jahres erst nach der Zählung am 31.12.“
- `closing.check.carry_possible.hint`: „Abschließen geht deshalb noch nicht. Bis dahin bleibt das Jahr {{year}} offen, und du kannst weiter buchen. Was bei welcher Barkasse zu tun ist, steht unten unter „Übertragskorrektur“. Damit es nicht wieder passiert: Setze den Anfangsbestand eines neuen Jahres erst nach der Zählung am 31.12.“

**Dialog**
- `closing.carry.dialogTitle`: „Übertragskorrektur für {{account}}“
- `closing.carry.dialogText`: „Gebucht wird erst mit dem Abschluss von {{year}}. Bis dahin kannst du die Vormerkung ändern oder entfernen. Sie gilt nur, solange diese Seite offen ist.“
- `closing.carry.areaHint`: „Meist passt die Vorgabe, der Bereich der Kategorie „Kassendifferenz“. Ändere ihn nur, wenn ihr Kassendifferenzen in einem anderen Bereich bucht.“
- `closing.carry.reason`: „Warum wich der Anfangsbestand ab? (ohne Namen)“
- `closing.carry.reasonHint`: „Zum Beispiel „Anfangsbestand vor der Zählung geschätzt“ oder „Wechselgeld vom Sommerfest nicht mitgezählt“. Kennst du die Ursache nicht, schreib ehrlich „Ursache nicht mehr feststellbar“. Keine Namen: Der Grund steht im Kassenbuch und auf der Prüfseite und wird 10 Jahre aufbewahrt.“
- `closing.carry.reasonMissing`: „Bitte nenne einen Grund.“
- `closing.carry.reasonLong`: „Höchstens {{max}} Zeichen.“
- `closing.carry.confirm`: „Ich buche die Übertragskorrektur über {{amount}} am 1.1.{{next}} und weiß, dass sie endgültig ist.“
- `closing.carry.confirmMissing`: „Bitte bestätige die Buchung.“
- `closing.carry.later`: „Die Buchung lässt sich danach weder löschen noch stornieren. Ersetzen lässt sie sich nur, wenn das Jahr {{year}} wiedergeöffnet (das braucht einen Antrag und eine zweite Person) und neu abgeschlossen wird.“
- `closing.carry.save`: „Vormerken“
- `action.cancel` (Knopf): „Abbrechen“
- `closing.reopen.counter` (Zähler): „{{n}} von {{max}} Zeichen“

**Bestätigung und Ergebnis des Abschlusses**
- `closing.close.whyCarry`: „Gesperrt: Für jede Barkasse mit Konflikt fehlt noch eine Übertragskorrektur.“
- `closing.close.carryIn`: „Übertragskorrektur {{account}}: Einnahme von {{amount}} am 1.1.{{next}}.“
- `closing.close.carryOut`: „Übertragskorrektur {{account}}: Ausgabe von {{amount}} am 1.1.{{next}}.“
- `closing.close.doneCarry`: „Das Jahr {{year}} ist abgeschlossen. Die Endbestände sind als Anfangsbestände {{next}} übernommen, die Übertragskorrekturen sind am 1.1.{{next}} gebucht.“

**Hinweis „Kasse bald zählen“**
- `closing.carry.countTitle`: „Kasse bald zählen“
- `closing.carry.countText`: „Die Übertragskorrektur ist am 1.1.{{next}} gebucht. Die Tagesbestände haben sich dadurch nicht geändert. Zähle die Kasse trotzdem bald, damit Buch und Kasse sicher zusammenpassen.“
- `closing.carry.countLink`: „{{account}} zählen“

**Kassenbuch**
- `ledger.mark.carry` (Chip): „Übertragskorrektur“
- `ledger.carryReason`: „Übertragskorrektur beim Abschluss {{year}}, lässt sich nicht stornieren. Grund: {{reason}}“

**Jahresübersicht (Seite) und Prüfseite**
- `overview.carry.note`: „Enthält eine Übertragskorrektur am 1.1.: Der Anfangsbestand war von Hand anders gesetzt als der gezählte Endbestand des Vorjahres.“
- `overview.carry.item`: „{{account}}: {{docNo}}, {{amount}}“
- `audit.facts.carry`: „Übertragskorrekturen am 1.1.“
- `audit.facts.carryExplain`: „Der Anfangsbestand einer Barkasse war von Hand anders gesetzt als der gezählte Endbestand des Vorjahres. Der Abschluss des Vorjahres hat die Differenz am 1.1. gebucht; die Tagesbestände blieben gleich.“
- `audit.facts.carryClosing`: „Abschluss des Jahres“
- `audit.facts.carryFrom`: „Anfangsbestand vorher“
- `audit.facts.carryTo`: „Anfangsbestand nachher“
- `audit.facts.carryDocNos`: „Übertragskorrekturen {{next}}“
- `audit.facts.lateCarry`: „Das ist eine Übertragskorrektur, siehe „Übertragskorrekturen am 1.1.“.“

**Fehlertexte**
- `error.code.category_missing`: „Für die Übertragskorrektur fehlt die Kategorie „Kassendifferenz“, oder sie passt nicht zur Richtung der Korrektur. Lege sie unter Einrichten bei den Kategorien an oder stelle sie auf „beides“. Fehlt dir das Recht Einrichten, bitte eine Person, die es hat.“
- `error.code.carry_correction`: „Eine Übertragskorrektur lässt sich weder löschen noch stornieren. Ersetzen lässt sie sich nur, wenn das Vorjahr wiedergeöffnet und neu abgeschlossen wird.“

**Hilfe:** neue Seite `docs/hilfe/de/finanzen-uebertragskorrektur.md` (Titel „Übertragskorrektur“; Abschnitte „Worum es geht“, „Ein Beispiel“, „So gehst du vor“, „Der Grund“, „Nach dem Abschluss“, „Wenn es nicht geht“) – Wortlaut siehe Datei.
