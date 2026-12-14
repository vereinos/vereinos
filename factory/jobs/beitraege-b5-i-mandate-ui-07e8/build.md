# Build beitraege-b5-i-mandate-ui-07e8

## Runde 1
Status: FERTIG
Commits: 31005ed5 beitraege: UI for mandates and collections (B5-i)
Geändert:
- `web/beitraege/src/types.ts`, `lib/rights.ts` (`collect` = `beitraege.einziehen`), `lib/api.ts` (`ApiError.reference` für `iban_exists`, `requestBlob` für Druckseiten/Datei, alle Routen von Mandaten und Einzug), `lib/errors.ts` (alle Codes der Spec plus `charge_in_collection`, `forbiddenCollect`, `invalid` je Formular), `lib/limits.ts` (Name 70, 1–20 Mitglieder, Tagesgrenzen), `lib/setup.ts` (`groupIBAN`), `lib/format.ts` (`formatTime`), `lib/files.ts` (Druckfenster beim Klick, `opener = null`, `blob:`-URL nach dem Laden freigegeben; Download über `a[download]`, URL gleich danach freigegeben), `lib/nav.ts` (Menü „Einzug“, „Mandate“; Sätze/Ermäßigungen/Einrichtung jetzt unter „Mehr“), `api/hooks.ts` (Queries mit `gcTime 0`).
- Neue Seiten `pages/mandates.tsx` (Liste Karten/Tabelle, Filter aktiv/alle, Dialog „Mandat anlegen“ mit Rückfrage bei `iban_exists`), `pages/mandate.tsx` (Kopf, Zahler, Vorabankündigungen; IBAN anzeigen, Ändern, Zahler ändern, Widerrufen, Druck de/en), `pages/collections.tsx`, `pages/collection-new.tsx` (Vorschau, Datumsfeld, Gläubiger-Änderung mit Pflicht-Häkchen, Bestätigung), `pages/collection.tsx` (Datei, eingereicht, verwerfen); `components/collect.tsx` (Setup-Link Schritt 3/4, Meldungen in `role="status"`, Restore-Banner mit Dialog, Status-Badges), `components/member-list.tsx`; `member-picker` nimmt eine Liste zum Ausschließen.
- Tests: `mandates.test.tsx`, `collections.test.tsx` (neu), `rights.test.tsx`, `sw.test.ts` (POST unter `/api`), `i18n.test.tsx` (Gründe, Zustände, Fehlercodes de/en, `compareHash`); `test/fake-server.ts` mit Mandaten, Druckseiten, Läufen, Restore-Sperre; `test/data.ts` `fillCollect`; `test/helpers.tsx` gibt den QueryClient heraus.
- Backend (nur CSP, wie erlaubt): `printout.StyleSource`, `webui.CSP(core, styles...)` mit `style-src 'self' 'sha256-…'`, `api.uiCSP`; Tests `TestCSPStyles`, `TestUICSP`. Nötig: Die Browserprüfung zeigt, dass die Druckseite als `blob:` die CSP der App erbt (ohne Hash wäre `<style>` blockiert); mit Hash ist sie formatiert (`body` 768 px) ohne CSP-Befund.
- `scripts/browsercheck`: für `beitraege` frische Schlüsseldatei (32 Zufallsbyte) und Restore-Markierung (RFC 3339, jetzt) im Temp-Ordner, read-only gemountet, `VOS_DATA_KEY_FILE`/`VOS_RESTORED_AT_FILE`; Test in `core/cmd/vos-testcore/browsercheck_test.go` (Größe 32, RFC 3339 UTC, Dateien danach gelöscht, Chat bekommt nichts).
- e2e: `flows/beitraege/mandat.spec.ts`, `einzug.spec.ts`; `steps.ts` (`openMenuEntry` über „Mehr“, `collectTurn`, `ensureDebitSetup`, `createMandate`, `testIBAN`); `einrichtung.spec.ts` toleriert einen schon eingetragenen Gläubiger.
- Doku: Hilfe `#mandate`/`#einzug` de/en, `docs/hilfe/hilfe_test.go` (Abschnitte Pflicht; Seitenlänge für `beitraege.md` 80 statt 60 Zeilen), `modules/beitraege/README.md` (Oberfläche), `docs/browserpruefung.md` (Schlüssel/Markierung, neue Abläufe).
Prüfungen: ./scripts/check – grün. ./scripts/browsercheck --module beitraege – grün (Exit 0, 40/40, Bericht `.cache/browsercheck/20261123T154805Z`).
Review-Punkte: – (Runde 1)
Hinweise für Reviewer:
- Die volle IBAN aus „IBAN anzeigen“ liegt nur im `useState` des Dialogs (kein `useMutation`, also auch nicht im Mutation-Cache); Test prüft DOM, Query- und Mutation-Cache nach dem Schließen. Eingetippte IBANs werden beim Schließen/Senden geleert, der Dialog wird ausgehängt.
- Die Oberfläche verlässt sich bei Zustandswechseln nicht auf 200/409 eines wiederholten Wechsels (B3a-2): nach jedem Schritt wird der Lauf neu geladen und der Zustand vom Server angezeigt; `invalid_transition`/`invalid_state` laden ebenfalls neu.
- Menü hat jetzt 7 Einträge, `<vos-nav>` zeigt 4 und „Mehr“ (Reihenfolge Sollliste, Einzug, Mandate, Zahler | Sätze, Ermäßigungen, Einrichtung). Die bestehenden Abläufe gehen über „Mehr“.
- Browserprüfung: Mandate und Einzüge teilen ein Modul (ein Einzug nimmt jedes aktive Mandat), daher laufen `mandat` und `einzug` aller Projekte nacheinander (`collectTurn`). Eigene Sperre statt `withLock` aus `src/core.ts`: Dessen Alters-Grenze (60 s) brach Runden am Handy, die Sperre wird jetzt nur gebrochen, wenn der haltende Prozess weg ist. `einzug` legt je Projekt einen Jahressatz „Erwachsene“ 2017–2020 an (ein Monatssatz hätte die Monate von `guthaben` mitbelastet). Gläubiger und Kürzel schreibt `ensureDebitSetup` einmal per API aus der Seite, falls sie fehlen; `creditor_missing` beim Druck spielt `page.route`.
- Hilfe-Seite `beitraege.md` ist mit den zwei Pflichtabschnitten 79 Zeilen lang; die Grenze im Test ist nur für diese Seite auf 80 gehoben (Spec verlangt die Abschnitte in dieser Datei).
- Übersprungene Posten der Vorschau zeigt die Seite bis 50, dann „… und n weitere“.

## Runde 2
Status: FERTIG
Commits: eb08ac37 beitraege: robust e2e collect lock, no POST on blocked popup
Geändert:
- `web/e2e/src/core.ts`: `withLock` baut jetzt auf `lockIn(dir, name, fn)` auf. Die Sperre ist ein Ordner unter `CORE_DIR` mit `owner` = `<pid> <uuid>`, atomar geschrieben (`owner.new` → rename). Gebrochen wird sie nur, wenn der Halter-Prozess nicht mehr lebt oder `owner` fehlt/leer ist und der Ordner älter als `NO_OWNER_MS` (5 s) ist, nie nach Alter. Brechen läuft unter einer zweiten Sperre `<name>.lock.break`, synchron, und entfernt per `rename` auf einen eindeutigen Namen und erst dann `rm`. Das `finally` entfernt nur bei eigenem Token. Das gilt auch für `auth-bucket`, `passkey-admin` usw. (vorher Alter 60 s).
- `web/e2e/src/core.test.ts`: Tests für `lockIn`: nur ein Halter gleichzeitig; lebender Halter nie gebrochen, auch nach 1 h nicht; toter Halter gebrochen; Owner fehlt oder ist leer: Warten, solange frisch, nach `NO_OWNER_MS` gebrochen; fremde Sperre wird beim Freigeben nicht gelöscht.
- `web/e2e/flows/beitraege/steps.ts`: `collectTurn` = `withLock('beitraege-collect', fn)`, eigene Sperre und `/tmp`-Pfad entfernt.
- `web/beitraege/src/lib/files.ts`: `openPrintout` wirft `PopupBlockedError`, bevor der POST läuft, wenn `window.open` `null` liefert. Kommentar zum 250-ms-Intervall (kein Load-Ereignis vor der Navigation verfügbar).
- `web/beitraege/src/mandates.test.tsx`: Test mit blockiertem Pop-up: Meldung, kein POST an `/form` oder `/holder-report`.
- `locales/de.json`, `en.json`, `collections.test.tsx`, `i18n.test.tsx`: `collections.compareHash` geduzt („Vergleiche diese Prüfsumme mit der Upload-Bestätigung deiner Bank“). `collection.downloaded` nennt jetzt „Lösche die Datei nach dem Hochladen.“ bzw. „Delete the file after uploading it.“
- `modules/beitraege/internal/webui/webui_test.go`: Kommentar zum festen Hash in `TestCSPStyles`.
- `docs/hilfe/{de,en}/beitraege.md`: Die Schritte auf der Mandatsseite stehen jetzt als Liste mit fetten Stichworten (UX-Befund 2). `hilfe_test.go`: Grenze für `beitraege.md` 90 statt 80 (85 Zeilen), mit dem Kommentar, dass B5-ii die Seite teilen soll.
- `docs/browserpruefung.md`: Beschreibung von `withLock` ergänzt. Die Zeile `beitraege/einzug` war veraltet (sie beschrieb einen Monatssatz 2021) und nennt jetzt den Jahressatz 2017–2020.
Prüfungen: ./scripts/check – grün. `./scripts/browsercheck --module beitraege` dreimal hintereinander grün (Exit 0, je 40/40): `.cache/browsercheck/r2-run1`, `r2-run2`, `r2-run3` im Worktree. `--repeat-each` geht hier nicht: Ein Lauf legt Sätze und Sollstellungen an, eine Wiederholung in derselben Datenbank stieße auf `409`.
Review-Punkte:
- Code 1 (Sperre): behoben, als Sperre nach dem Vorschlag im Review. Auf eine Sperre ganz zu verzichten geht nicht: Der erste Einzug nimmt die offenen Posten aller aktiven Mandate, auch die der anderen Projekte. Damit fänden die übrigen `einzug`-Läufe ihr Mandat als `in_collection` übersprungen, und `file_changed` wäre ebenso möglich. Die vier Projekte müssen also nacheinander laufen. `mode: 'serial'` gilt nur innerhalb eines Projekts. Projekt-Abhängigkeiten bräuchten je Ansicht ein zusätzliches Projekt mit eigenem Namen. Dann hätte der Bericht neue Spalten, `slot()` bräuchte eine Zuordnung, und schlägt eine Ansicht fehl, würden die folgenden übersprungen.
  Ursache des Überlappens in Runde 1, belegt mit `module.log` von `.cache/browsercheck/20261123T154303Z`: Der erste Durchgang (mobile, mit Restore-Bestätigung) hielt die Sperre von etwa 15:43:50 bis 15:46:13, also deutlich über 60 s. `withLock` brach sie nach Alter. Das `finally` des ersten Halters löschte danach die Sperre des Nachfolgers, sichtbar am Fehler `ENOENT … rmdir beitraege-collect.lock`. Um 15:46:33/34 liefen zwei Durchgänge gleichzeitig: zwei `POST /api/mandates` in derselben Sekunde und `PATCH /api/mandates/{id}` mit `409`. In den drei Läufen von Runde 2 dauert der erste Durchgang wieder rund 2 min (z. B. 16:08:52–16:10:54), und alle Schreibzugriffe auf Mandate und Einzüge kommen streng nacheinander, Durchgang für Durchgang.
- Code 2 (Polling-Intervall): Kommentar ergänzt.
- Code 3 (Seitenlänge Hilfe): Grenze bewusst auf 90 gesetzt, weil der UX-Befund 2 die Liste verlangt. Kommentar: B5-ii soll die Seite teilen.
- Code 4 (fester CSP-Hash): Kommentar ergänzt. Der Befund trifft so nicht zu: Der Hash in `TestCSPStyles` ist nur ein Beispielwert, den `CSP` unverändert einsetzt, und bricht bei Änderungen an `print.css` nicht. Den echten `printout.StyleSource` prüft `TestUICSP`. So steht es jetzt im Kommentar.
- Security 1 (blockiertes Pop-up): behoben, mit Test.
- UX 1 (`compareHash` siezt): behoben. Die Spec im Job-Ordner nennt noch den alten Wortlaut, ich habe sie nicht geändert.
- UX 2 (Hilfe als Liste): behoben.
- UX 3 (Löschhinweis nach dem Download): behoben.
- UX 4, UI 1–4: kein Handlungsbedarf laut Review, nicht geändert. UI 1, die Spalte „Unterschrift“ erst ab 1024 px, wäre eine Layout-Änderung und kein reiner Text.
Hinweise für Reviewer:
- Mit der neuen Sperre bricht nichts mehr nach Alter, auch nicht für die Core-Abläufe (`passkey-admin` usw.). Ein hängender Halter blockiert die anderen, bis sein Test-Timeout den Worker beendet. Dann ist seine PID tot, und die Sperre wird gebrochen.
- Ein Breaker-Ordner, der älter als 5 s ist, wird mit `rmdir` entfernt. Dieser Fall tritt nur ein, wenn ein Prozess mitten im synchronen Brechen getötet wurde.

## Merge mit main
Status: FERTIG
Commits: 764be16e Merge main into factory/beitraege-b5-i-mandate-ui-07e8
Geändert:
- `modules/beitraege/README.md`: Konflikt in der Stand-Zeile aufgelöst. Sie nennt jetzt beides: B3a mit Einzugslauf, Buchen und Zurückweisen (Backend) und B5-i mit der Oberfläche für Mandate und Einzug. Die Knöpfe zum Buchen/Zurückweisen (B5-ii) und Rücklastschriften (B3b) folgen. Der Rest der README kam ohne Konflikt aus main (API-Beschreibung für Buchen/Ablehnen).
- `modules/beitraege/module.json`: Version 2026.11.11 (main: 2026.11.10).
- `web/beitraege/src/types.ts`: optionales Feld `booked_cents` am Lauf (neu aus B3a-2), wird noch nicht angezeigt.
- `web/beitraege/src/collections.test.tsx`: Der Test „keine Knöpfe außer bei CREATED“ läuft jetzt für SUBMITTED, BOOKED und REJECTED.
Die Oberfläche kannte BOOKED und REJECTED schon (`COLLECTION_STATES`, Texte de/en „gebucht“/„zurückgewiesen“ bzw. „booked“/„rejected“, Badge in Liste und Detail; Aktionen nur bei CREATED). Neue Texte waren nicht nötig.
Prüfungen: ./scripts/check – grün (nach `pnpm install --frozen-lockfile`). `./scripts/browsercheck --module beitraege` – grün, 40/40, Exit 0 (`.cache/browsercheck/20261123T162607Z` im Worktree).
Hinweise für Reviewer: Die Migration 0007 aus main und die B5-i-Änderungen berühren sich nicht; die Oberfläche nutzt `POST …/state` nur für CREATED → SUBMITTED/DISCARDED.
