## Runde 1
Status: FERTIG
Commits: ab927774 finanzen: ledger inbox surface and storage failures (F8-iii) · 101f9484 finanzen: end the kinds of a source with a full stop
(Vorher `git merge main` – war schon aktuell auf 170a401a.)

Geändert:
- `modules/finanzen/internal/inbox/fetch.go` – `refused`: `store.ErrInvalid` → `invalid`, jeder andere Speicherfehler → `storage`, zählt weiter als Fehlschlag (Log `ERROR` mit Code, ohne Inhalte); Benachrichtigungstext für `storage` nennt den Speicher des Servers, nicht die Quelle.
- `modules/finanzen/internal/store/inbox.go` – Konstante `SourceStorage`, `InboxSourceFailed` nimmt `storage`.
- `modules/finanzen/internal/store/migrations/0021_ledger_sources_storage.sql` – **neu**, Tabellenumbau `ledger_sources` mit `CHECK (last_error IN (…, 'storage'))`, Index und Trigger wieder angelegt; Fremdschlüssel von `ledger_inbox` über `PRAGMA defer_foreign_keys` (Kopie in TEMP-Tabelle, DROP, CREATE, INSERT – das Einfügen gleicht den Zähler der verzögerten Fremdschlüssel wieder aus).
- `modules/finanzen/internal/store/inboxstorage_test.go` – **neu**, Migrationstest über Bestandszeilen (gestörte und benachrichtigte Quelle, Vorschläge): Zeilen unverändert, FK-Check leer, FK von `ledger_inbox` da, Index/Trigger da, keine TEMP-Reste, alte CHECKs gelten, `storage` geht. Test findet die Migration über das Suffix, nicht über die Nummer.
- `modules/finanzen/internal/inbox/fetch_test.go` – Tabelle `TestFetchStoreErrors` mit `storage`/`invalid` für Seite und Reset, neuer `TestFetchStorageNotified` (4 Fehlschläge → `failures` 4, `last_error` storage, eine Benachrichtigung mit Speicher-Text, Erfolg setzt zurück), `TestFetchNotificationText` tabellengetrieben über alle vier Codes.
- `modules/finanzen/module.json` – Version 2026.11.56.
- `core/cmd/vos-testcore/ledger.go`, `ledger_test.go`, `testcore.go` – Routen `GET /api/v1/module/ledger` und `…/ledger/{module}` nur im Testkern, hinter dem Client-Geheimnis; `spenden` (erreichbar, je Slot 0–3 drei Einträge mit eigenem Betrag/Text, Tage vor heute im laufenden Jahr in Europe/Berlin, plus Eintrag zwei Jahre zurück), `beitraege` (als nicht erreichbar gelistet, Feed immer 503). Test prüft `vosconform.Validate(LedgerSources)` und `ValidateLedger` für mehrere `after`/`limit`, 401/400/404/503, Jahreswechsel in Berlin. `time/tzdata` eingebunden (Standardbibliothek).
- `web/finanzen/src/pages/inbox.tsx`, `components/inbox-{sources,wizard,list,entry,error}.tsx`, `lib/inbox.ts`, `lib/inbox-hint.ts`, `types.ts` – Seite `/inbox` und `/inbox/:n` (siehe Spec).
- `web/finanzen/src/app.tsx`, `lib/nav.ts` – Routen hinter `NotForSubCash`, Menüeintrag `nav.inbox` (`inventory`, `needs: 'read'`, aktiv auch unter `/inbox/…`).
- `web/finanzen/src/locales/{de,en}.json` – nur `nav.inbox` und Block `inbox.*`.
- `web/finanzen/src/inbox.test.tsx`, `test/inbox-fake.ts` – 60 vitest (AK 2–9 inkl. Tabellen aller Fehlercodes); angepasste Menülisten in `group/overview/rights/sub-cash/sub-cash-read.test.tsx`; `no-fixed-colors.test.ts` erlaubt `lib/inbox-hint.ts` (nur das Kennzeichen „Jetzt nicht“ in `localStorage`).
- `docs/hilfe/{de,en}/finanzen-eingangskorb.md` (50 Zeilen), `finanzen-eingangskorb-entscheiden.md` (48 Zeilen), `docs/hilfe/hilfe_test.go` – Abschnitte und Seitenliste.
- `web/e2e/flows/finanzen/eingangskorb.spec.ts` – neuer Ablauf; `steps.ts` `openMenuEntry` geht über „Mehr“ (wie Spenden), neu `expectMenuCurrent`; `gruppe.spec.ts` und `einrichtung.spec.ts` an das sechste Ziel angepasst.
- `modules/finanzen/README.md`, `docs/finanzen-verfahren.md` – Stand 2026.11.56, Oberfläche `/inbox`, Code `storage` (Abschnitt 17 „Störungen“, Routenbeschreibung, Änderungszeile).

Prüfungen:
- `./scripts/check` – grün auf dem committeten Stand 101f9484 („✓ all checks passed“, `# skipped 0`). Zweimal (vor dem Commit und einmal auf 101f9484) scheiterte der fremde Test `web/app/src/pages/admin-modules-update.test.tsx` (erster Test über das Zeitlimit von 5 s, die übrigen 33 als Folge) bei Systemlast ~38 durch die parallelen Bau-Jobs; einzeln jeweils 34/34 grün, die Wiederholung von `./scripts/check` jeweils grün. `web/app` ist von diesem Job nicht berührt.
- `./scripts/browsercheck --module finanzen` – Exit 0 (alle Abläufe inkl. „Vorjahr“, 4 Projekte), Bericht `.cache/browsercheck/20261201T091416Z`.
- `./scripts/browsercheck --module spenden` – Exit 0 (`.cache/browsercheck/20261201T091825Z`); `--module beitraege` – Exit 0 (`.cache/browsercheck/20261201T091941Z`).

Fotos (relativ zu WT, je `mobile-hell`, `mobile-dunkel`, `desktop-hell`, `desktop-dunkel` unter `.cache/browsercheck/20261201T091416Z/screenshots/finanzen/eingangskorb/<projekt>/eingangskorb/`):
- leerer Korb mit Assistent: `01-leerer-eingangskorb-mit-assistent.png`
- Assistent Schritt Stichtag: `02-assistent-schritt-stichtag.png`
- Quellenkarten mit Störung (`unavailable`): `03-quellen-beitrage-nicht-erreichbar.png`
- Liste mit Filter: `04-vorschlage-gefiltert-nach-spenden.png`
- Eintragsseite mit Vorschlag: `05-vorschlag-mit-buchung.png`
- Buchen-Bestätigung bei Doppelbuchung: `06-buchen-mogliche-doppelbuchung.png`
- Ignorieren-Auswahl: `07-ignorieren-mit-grund.png`
- Ignorierte mit `before_cutoff`: `08-ignorierte-vorschlage.png`

Review-Punkte: – (Runde 1)

Entscheidungen zur Nachprüfung:
1. **Abweichung von Spec-Entscheidung 1 (Vorgabe Orchestrator):** Speicherfehler (nicht `ErrInvalid`) bekommen den Code `storage`, zählen **weiter** als Fehlschlag (Zählung, `last_error`, `failing_since`, Benachrichtigung ab drei, Erfolg setzt zurück) – so bleibt der Sicherheitsbefund aus F8-i geschlossen. Dafür Migration mit erweitertem CHECK. **Achtung Nummer: vorläufig `0021_ledger_sources_storage.sql`, weil 0021 auf main noch fehlt (gehört F4d-viii) und der Runner lückenlose Nummern verlangt – beim Merge in `0022_ledger_sources_storage.sql` umbenennen** (README/Verfahrensdoku nennen „Migration 0021“, dort ebenfalls auf 0022 ändern). Tests hängen nicht an der Nummer.
2. Oberfläche nennt `storage` als „vorübergehendes Problem beim Speichern auf diesem Server, kein Fehler der Quelle“ (neutraler Hinweis statt Fehlerfarbe), `invalid` als „liefert ungültige Daten“; Benachrichtigungstitel/-text für `storage` eigen („Vorschläge von X nicht gespeichert … liegt am Speicher dieses Servers“), ohne Inhalte.
3. **Menüposition abweichend von der Spec:** `/inbox` steht **nach `/overview`**, nicht nach `/book`. Grund: mit der Gruppenseite des Testkerns sind es sechs Ziele; nach `/book` wäre die Übersicht unter „Mehr“ gerutscht und mehrere Abläufe paralleler Jobs (Übersicht/Rücklagen/Haushalt/Prüfung prüfen `aria-current` der Übersicht in der Leiste) hätten sich geändert. So landen nur Eingangskorb und Einrichten unter „Mehr“; angepasst sind nur `gruppe.spec.ts`, `einrichtung.spec.ts` und `steps.ts`.
4. Doppelbuchung: Die Seite fragt **vor** dem Senden nach, wenn `proposal.duplicates` nicht leer ist (kein absichtlicher 409 und damit keine Konsolenmeldung im E2E); kommt trotzdem `409 possible_duplicate`, lädt sie den Vorschlag und öffnet dieselbe Rückfrage.
5. „Jetzt nicht“ merkt sich nur das Kennzeichen `finanzen.inbox.wizard = not-now` in `localStorage` (try/catch, sonst nur für die Seite); dafür eigene Datei `lib/inbox-hint.ts` in der Ausnahmeliste von `no-fixed-colors.test.ts`.
6. E2E: Den leeren Zustand mit Assistent fotografiert jedes Projekt, indem es für diese eine Ansicht die Antwort `GET /api/inbox/sources` mit `route.fulfill` leert (echte Antwort per `pageFetch` gelesen, alle Quellen des Kerns als anschließbar) – wie `ruecklagen.spec.ts`; dort wird nichts gesendet („Später“, „Jetzt nicht“). Echtes Anschließen beider Quellen und jedes Abholen laufen unter der Sperre `finanzen-inbox` (einmal je Quelle, abholen je Projekt). Die Handbuchung für die Doppelbuchung läuft über `/book` in der Oberfläche. Kein `route.fetch`, keine Zeitlimits angehoben.
7. Testkern meldet `beitraege` als `reachable: false` (zeigt den Hinweis im Assistenten) und antwortet `503` (Karte „nicht erreichbar“). Die Karte unterscheidet `reachable: false` mit Namen („vom Kern als nicht erreichbar gemeldet“) und ohne Namen („vom Kern nicht mehr gemeldet“).
8. Spec-Entscheidungen 2–6 übernommen: Menüeintrag in `<vos-nav>` ohne neue Gruppenseite; Verknüpfen/geführtes Storno erst F8-iii-b (Seite erklärt den Fall und verlinkt die Buchung); Doppelbuchungs-Bestätigung hier; nur eine Position; E2E-Daten aus dem Testkern.
9. Filter „Zustand“ hat zusätzlich „Alle“ (`state=all`, ohne Parameter an den Server); Zustand, Quelle und Jahr sind Auswahllisten, „nur offene Konflikte“ ein Chip mit Hilfe-Symbol daneben (`flex-nowrap`, bricht nicht um).

Hinweise für Reviewer:
- Migration: `PRAGMA defer_foreign_keys = ON` gilt nur bis zum Ende der Migrations-Transaktion; der Test prüft `pragma_foreign_key_check` und den FK von `ledger_inbox` nach dem Umbau.
- `refused` loggt weiter `err` des Stores (enthält keine Inhalte der Einträge), dazu jetzt den Code.
- Rechte: Lesen sieht alles; Anschließen, Abholen, Buchen, Ignorieren, Konflikt nur mit `bookAccounts === 'all'` (Lesen + Buchen), Teilkasse weder Menü noch Route noch Abruf (vitest prüft, dass kein `/api/inbox*`-Aufruf erfolgt).
- Jede Entscheidung sendet `payload_sha256` bzw. `conflict_sha256` der angezeigten Fassung; `payload_mismatch`, `conflict_mismatch`, `inbox_decided`, `inbox_conflict`, `use_match`, `reverse_first`, `line_key_known`, `possible_duplicate` laden den Vorschlag neu und zeigen den Grund.
- Von `bank_ref` zeigt die Seite nur `line_key` (vitest mit `end_to_end_id` im Objekt).

## Runde 2
Status: FERTIG
Commits: 9aa10201 Merge branch 'main' into factory/finanzen-f8-iii-eingangskorb-ui-6d63 · c6dda559 finanzen: inbox hint line, wizard drafts, clearer texts (F8-iii) · efab4e26 finanzen: keep the duplicate question text, scroll shots on phones only

Merge mit main (F6-iii .54, F4d-viii .55): Migration umbenannt in `0022_ledger_sources_storage.sql` (Inhalt unverändert), „Migration 0021“ → 0022 an den Stellen von F8-iii in README (2) und `docs/finanzen-verfahren.md` (Abschnitt 17, Änderungszeile); Konflikte gelöst in `finanzen-verfahren.md` (Änderungsverzeichnis .53, .54, .55, .56), `hilfe_test.go` (beide Hilfeseiten neben `finanzen-ruecklagen-verlauf`), README (Stand .56 mit F8-iii vor F4d-viii, Route `/inbox` neben `/reserves/<id>`), `module.json` (2026.11.56), `app.tsx` (`/reserves/:id` und `/inbox`, `/inbox/:n`), `nav.ts` (Mechanismus von main, Eintrag `also: ['/inbox']`, Feld `below` entfernt).

Geändert:
- `modules/finanzen/internal/store/inbox.go`, `api/inbox.go`, `api/server.go` – neue Leseroute `GET /api/inbox/summary` (`finanzen.lesen`, `{open, conflicts}` nur aus der eigenen DB, fragt den Kern nicht; `GET /api/inbox/sources` ruft bei jedem Aufruf den Kern und wäre für jede Übersicht/Kassenbuch-Ansicht zu teuer).
- `api/inboxdecide_test.go` – Routentabelle um die Route ergänzt, `TestInboxSummaryAPI` (leer, offen/Konflikt, nach Ignorieren, Lesen ok, Teilkasse 403).
- `web/finanzen/src/components/inbox-notice.tsx` (neu), `pages/ledger.tsx`, `pages/overview.tsx` – Hinweiszeile „Im Eingangskorb wartet etwas auf dich: n Vorschläge und m offene Konflikte“ mit „Zum Eingangskorb“; nur mit `may.read`, `retry: false`, Fehler blendet still aus.
- `lib/inbox-hint.ts` – „Jetzt nicht“-Kennzeichen plus Entwurf von „Später“ (nur Modul-ID und Tag, validiert); `undismissWizard` beim Öffnen über den Kopf.
- `pages/inbox.tsx`, `components/inbox-wizard.tsx` – „Später“ speichert Quelle/Stichtag, Hinweis „Weitermachen“ (leere Seite als Karte, sonst Zeile über den Quellen), Assistent setzt bei Schritt 2 fort; „Jetzt nicht“ blendet aus, Kopf zeigt „Quelle anschließen“; Erklärsatz zu beiden Knöpfen (`wizard.hint`); Stichtag-Hilfe als Symbol neben dem Satz.
- `components/page.tsx` – `helpLabel`: Hilfe als Symbol neben der Überschrift (nur Eingangskorb-Seiten nutzen es).
- `lib/inbox.ts`, `components/inbox-sources.tsx` – `sourceProblem.todo`: je Ursache Handlungssatz mit Hilfe-Symbol dahinter; „Gestört seit …, bisher n Abholungen ohne Erfolg“.
- `components/inbox-entry.tsx` – „Vorschlag der Quelle“ mit Kategorienamen (unbekannter Schlüssel benannt) und Erklärsatz; Konfliktknöpfe mit Folgesatz; Doppelbuchungs-Kandidat mit Betrag/Text (`useEntry`) und Link; Ignorieren ohne Vorauswahl, Knopf gesperrt bis zur Wahl, Satz „lässt sich derzeit nicht zurücknehmen“, Hilfe in der Knopfzeile; Buchenformular zweispaltig ab `md`, „Buchen“ und „Ignorieren“ in einer Zeile (außerhalb des Formulars, `form=`, damit der Ignorier-Dialog kein Formular im Formular ist).
- `components/confirm-dialog.tsx` – optionales `extra` links in der Knopfzeile.
- `locales/{de,en}.json` – nur `inbox.*`: Untertitel, Leertexte, Stichtagtexte, Störungstexte ohne „Kern“/„Versuche“, „Fassung“ → „Stand“, Storno-Satz konkret, neue Schlüssel `later.*`, `notice.*`, `source.todo.*`, `entry.hint*`, `conflict.*Hint`, `duplicate.amount/entryText`, `ignore.final`; entfernt `ignore.need`, `entry.categoryHint`.
- Tests: `inbox.test.tsx` (Später/Jetzt nicht/Weitermachen, Entwurf nur Modul+Tag, Handlungssätze, kein „Kern/Fassung/Vertrag/Versuch“ in de, Kategoriename/unbekannt, Doppelbuchung mit Betrag/Text/Link, Ignorieren ohne Vorauswahl), `inbox-notice.test.tsx` (neu: Kassenbuch und Übersicht, Singular, nichts offen, Fehler still, Teilkasse ohne Abruf), `no-fixed-colors.test.ts` hält die Schlüssel `finanzen.inbox.wizard`/`finanzen.inbox.draft` fest, `test/inbox-fake.ts` mit Summary-Route.
- `docs/hilfe/{de,en}/finanzen-eingangskorb.md` (51 Zeilen), `…-entscheiden.md` (48 Zeilen) – Hinweiszeile, Später/Jetzt nicht, Stichtag nicht änderbar mit Rat, Störungen mit Wer/Was ohne „Kern“/„Vertrag“, Stand statt Fassung, Folgen bei Konflikt/Ignorieren.
- `modules/finanzen/README.md`, `docs/finanzen-verfahren.md` (Route, Änderungszeile), `docs/datenschutz/finanzen.md` (was im Browser bleibt).
- `web/e2e/flows/finanzen/steps.ts` – `openMenuEntry` wartet auf die Leiste; `expectMenuCurrent` prüft unter „Mehr“ zusätzlich `aria-current` des Eintrags im Panel. `eingangskorb.spec.ts` – Fotos am Handy an der Stelle (`scrollIntoViewIfNeeded` nur bei Touch), zusätzliche Fotos, Später/Weitermachen/Jetzt nicht, Ignorieren ohne Vorauswahl, Hinweiszeile auf Übersicht und Kassenbuch mit Link zurück.

Prüfungen:
- `./scripts/check` auf c6dda559 – grün („✓ all checks passed“, `# skipped 0`).
- `./scripts/browsercheck --module finanzen` auf c6dda559 – Exit 0, 96/96 (inkl. `ruecklagen`, `finanzen-vorjahr/freigaben` mit der Menüänderung), `.cache/browsercheck/20261201T095129Z`; `--module spenden` und `--module beitraege` – je Exit 0.
- Danach zwei kleine Korrekturen (efab4e26: Schlüssel `duplicate.text` war versehentlich mit der Beschriftung „Text“ überschrieben – Satz der Rückfrage fehlte im Foto 11; Desktop-Fotos scrollten mit fester Leiste). vitest/tsc grün. Auf efab4e26 (committeter Endstand): `./scripts/check` grün (Exit 0, „✓ all checks passed“, `# skipped 0`), `./scripts/browsercheck --module finanzen`, `--module spenden`, `--module beitraege` je Exit 0 (`.cache/browsercheck/20261201T100312Z`, `…T100942Z`, `…T101136Z`).

Fotos (relativ zu WT, Endstand efab4e26: `.cache/browsercheck/20261201T100312Z/screenshots/finanzen/eingangskorb/{mobile-hell,mobile-dunkel}/eingangskorb/`; Lauf auf c6dda559: `…/20261201T095129Z/…`):
- leere Seite: `01-leerer-eingangskorb-mit-assistent.png`, Knöpfe: `02-leerer-eingangskorb-knopfe-des-assistenten.png`
- Assistent Stichtag: `03-assistent-schritt-stichtag.png`, mit Knöpfen: `04-assistent-schritt-stichtag-mit-knopfen.png`; Hinweis nach Später: `05-hinweis-nach-spater.png`
- Quellenkarte mit Störung und Handlungssatz: `06-quellen-beitrage-nicht-erreichbar.png`
- Liste mit Filter: `07-vorschlage-gefiltert-nach-spenden.png`, `08-vorschlage-liste.png`
- Eintragsseite oben/unten: `09-vorschlag-oben.png`, `10-vorschlag-unten-mit-buchen-und-ignorieren.png`
- Doppelbuchungs-Rückfrage: `11-buchen-mogliche-doppelbuchung.png` (im Lauf 095129Z ohne Erklärsatz, im Lauf 100312Z mit)
- Ignorieren-Dialog ohne Vorauswahl: `12-ignorieren-ohne-vorauswahl.png`
- ignorierte Einträge: `13-ignorierte-vorschlage.png`
- Hinweiszeile: `14-hinweiszeile-auf-der-ubersicht.png`, `15-hinweiszeile-im-kassenbuch.png`

Review-Punkte:
- UX 1 Auffindbarkeit – behoben (Hinweiszeile, neue Leseroute begründet oben).
- UX 2 Später/Jetzt nicht – behoben.
- UX 3 Störungen mit Handlungssatz – behoben.
- UX 4 Ignorieren ohne Vorauswahl, endgültig – behoben.
- UX 5 Zweck/Jargon – behoben (Kern → System, Fassung → Stand, Konflikt erklärt, „Vorschlag der Quelle“ erklärt, Vertrag aus der Hilfe).
- UX 6 Stichtag ehrlich – behoben (Schritt 2 und 3, Hilfe).
- UX 7–12 (niedrig) – behoben (Betrag/Text/Link, Folgen bei Konflikt, Storno konkret, Hilfe ohne „Vertrag“).
- UI 1 Fotos – behoben (15 Fotos, scrollen am Handy).
- UI 2 Hilfe nie allein – behoben (Seitenkopf, Stichtag, Störungskarte, beide Dialoge in der Knopfzeile).
- UI 3 Einzug – behoben (Symbol direkt neben der Überschrift).
- UI 4 Kategoriename – behoben. UI 5 Desktop-Breite – behoben (zwei Spalten, Knöpfe nebeneinander).
- Code 1 `openMenuEntry` wartet – behoben; Code 2 `expectMenuCurrent` strenger – behoben; Code 3 Schlüssel festgehalten – behoben; Code 4 Merge-Auflagen – erledigt.

Offen für später: Zähler am Menüeintrag „Eingangskorb“.

Hinweise für Reviewer:
- Neue Route `GET /api/inbox/summary` ist eine kleine Backend-Ergänzung (Routentabelle + Test); Version bleibt 2026.11.56.
- `PageHeader` hat ein optionales `helpLabel`, `ConfirmDialog` ein optionales `extra`; andere Seiten ändern sich nicht (bis auf `items-center` in der Knopfzeile des ConfirmDialog, ohne sichtbare Wirkung bei gleich hohen Knöpfen).
- „Buchen“ steht außerhalb des `<form>` (`form={formId}`), weil der Ignorier-Dialog selbst ein Formular rendert.

## Merge mit main (2)
Status: FERTIG
Commits: b423ac07 Merge branch 'main' into factory/finanzen-f8-iii-eingangskorb-ui-6d63 · 41b6f2c5 finanzen: desktop inbox shots from the top, dialogs included
Geändert:
- `docs/finanzen-verfahren.md`: Konflikt im Änderungsverzeichnis – Zeile F6-iv (2026.11.56) von main und Zeile F8-iii dahinter, jetzt 2026.11.57.
- `modules/finanzen/README.md`: Kopf auf Version 2026.11.57 mit F8-iii vor F6-iv (beide Einträge behalten); Seitenliste mit den Rücklagen-Zeilen von main (Knopf „Bewegungen als CSV“, Kennzeichen „nach Prüfung eingetragen“) und dem Eingangskorb dieses Jobs.
- `modules/finanzen/module.json`: 2026.11.57.
- `web/e2e/flows/finanzen/eingangskorb.spec.ts`: Desktop-Fotos scrollen vor dem Foto nach oben, die Dialoge Doppelbuchung und Ignorieren gehen auch über `checkAt`. Grund: Der Klick auf „Buchen“ weiter unten hatte die Seite gescrollt, deshalb stand die feste Kopf- und Seitenleiste mitten im ganzseitigen Desktop-Foto. Nur der Prüfablauf ändert sich, an der Fachlichkeit nichts.
Geprüft: `git grep 2026.11.56` nennt nur noch die F6-iv-Zeile im Änderungsverzeichnis (und den Backlog im Hauptcheckout); Migration bleibt 0022; Routentabelle enthält `GET /api/reserves/{id}/moves.csv` und `GET /api/inbox/summary` (Inbox-Rechtetest prüft nur `/api/inbox`); Locales de/en gültig, 1884 Schlüssel, deckungsgleich.
Prüfungen (auf 41b6f2c5): ./scripts/check – grün („✓ all checks passed“, `# skipped 0`); browsercheck finanzen exit 0 (20261201T102345Z), spenden exit 0 (20261201T102841Z), beitraege exit 0 (20261201T103017Z). Auch der Lauf auf b423ac07 war in allen vier Prüfungen grün.
Hinweise für Reviewer: Im Desktop-Foto 11 deckt die Abdunklung des Dialogs nur die erste Bildschirmhöhe ab (800 px), weil das Foto die ganze Seite zeigt. Die Seitenleiste endet aus demselben Grund ebenfalls bei 800 px (auch in Foto 08). Das liegt an der Aufnahme und ist kein Fehler der Oberfläche.
