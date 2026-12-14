# Finanzen F8-ii-b: Eingangskorb – Stichtag ändern und Ignorieren zurücknehmen

## Ziel
Heute ist der Stichtag einer Quelle nach dem Anschließen fest und ein Ignorieren endgültig (UX-Review F8-iii, Befunde 4 und 6). Wer sich dabei vertut, kann nur noch von Hand buchen. Danach kann die Kassiererin den Stichtag ändern, solange von der Quelle noch nichts gebucht oder verknüpft ist. Ein ignorierter Vorschlag lässt sich wieder öffnen. Beides wird nachvollziehbar protokolliert. „Quelle trennen“ folgt als eigener Job.

## Umfang
Baut auf F8-iii auf (Seiten `/inbox`, `/inbox/:n`, Migration 0022). Version finanzen **2026.11.59**.
- **Migration `0024_ledger_sources_cutoff.sql`** (reservierte Nummer; fehlt 0023 beim Bauen noch auf main, im Worktree vorläufig 0023 und beim Merge umbenennen): Trigger `ledger_sources_fixed` neu. `cutoff_on` darf sich nur ändern, wenn `NOT EXISTS (… ledger_inbox WHERE source = OLD.module AND state IN ('BOOKED','MATCHED'))`. Sonst `RAISE(ABORT)`. Die übrigen Regeln (module, connected_at, connected_by_sub nur leeren) bleiben wörtlich.
- **„Nichts gebucht/verknüpft“** heißt: keine Zeile der Quelle in `BOOKED`/`MATCHED`, auch dann nicht, wenn die Buchung später storniert wurde. Eine solche Zeile bleibt `BOOKED` (Trigger 0020) und hält 10 Jahre. Die Prüfung im Store ist gleich streng wie der Trigger.
- **Store `ChangeCutoff(module, cutoffOn, sub, preview)`** (`store/inboxcutoff.go`), eine Transaktion mit `_txlock=immediate` und Restore-Sperre. Gültiger Bereich wie beim Anschließen (`invalid_cutoff`, `no_open_year`). Ein unveränderter Stichtag ändert nichts und schreibt kein Protokoll. Neuer Stichtag **später** als der alte: Jede `NEW`-Zeile der Quelle mit `date <` neu wird `IGNORED/before_cutoff` (`decided_at` jetzt, `decided_by_sub` NULL, Frist `IgnoredRetainUntil(heute)`). Neuer Stichtag **früher**: Jede `IGNORED/before_cutoff`-Zeile mit `date ≥` neu wird nach den Abholregeln aus Abschnitt 17 neu eingestuft:
  - `NEW` (Frist `RecordRetainUntil(Jahr)`, `decided_*` NULL), wenn sie die höchste `rev` ihrer `id` ist und es keine Zeile gibt, die ihre `id` storniert (`reverses`);
  - `SUPERSEDED/new_rev` bei einer höheren `rev`;
  - `SUPERSEDED/reversed`, wenn ein Storno ihrer `id` vorliegt, oder wenn sie selbst ein Storno einer bekannten `id` ist. Dann werden auch die `NEW`-Revisionen dieser `id` `SUPERSEDED/reversed`. Das ist Regel 5 ohne Buchung.
  - In beide Richtungen werden `cursor` auf 0 und `reset_at` gesetzt. Beim nächsten Abholen liest die Kasse den Feed noch einmal (gleiche Einträge ändern nichts). Einträge, die nach einem Jahr schon gelöscht sind, kommen dann neu und werden nach dem neuen Stichtag eingestuft. Ein laufendes Abholen merkt den Wechsel (`ErrInboxMoved`, `more: true`). Von Personen ignorierte Zeilen und alle `SUPERSEDED`-Zeilen bleiben unverändert.
  - Ergebnis `{cutoff_on, ignored, reopened, superseded}`. Mit `preview: true` werden dieselben Zahlen geliefert und die Transaktion zurückgerollt.
  - Prüfprotokoll: `INBOX_SOURCE` mit Objekt Modul und Detail `CUTOFF`, ohne Datum und ohne Zahlen.
- **Route** `POST /api/inbox/sources/{module}/cutoff` `{cutoff_on, preview?}`. Fehler: `404 not_found`, `400 invalid_cutoff`, `409 no_open_year`, `409 source_booked` (auch wenn der Trigger auslöst), `409 restore_unconfirmed`. `GET /api/inbox/sources` liefert je Quelle zusätzlich `cutoff_fixed: bool`.
- **Store `ReopenInbox(n, sub)`** und Route `POST /api/inbox/{n}/reopen` (ohne Body). Nur `IGNORED` mit einem Grund außer `before_cutoff`, sonst `409 not_ignored` (bei `before_cutoff` mit `why: "before_cutoff"`). Abgelehnt mit `409 not_reopenable` und `why`:
  - `newer_rev`: Es gibt eine höhere `rev` derselben `id`.
  - `reversed`: Ein Storno der `id` liegt vor. Oder die Zeile ist selbst ein Storno einer `id`, von der nichts gebucht ist und die bekannt ist.
  - `before_cutoff`: `date <` Stichtag.
  - Bei Erfolg: `NEW`, `reason`/`decided_at`/`decided_by_sub` NULL, Frist `RecordRetainUntil(Jahr)`. Grund `conflict`: zusätzlich `conflict_decided_*` NULL, der Konflikt ist wieder offen. Prüfprotokoll `INBOX_DECIDED` mit Objekt `<quelle>/<id>/<rev>` und Detail `REOPENED`.
  - `GET /api/inbox/{n}` liefert `reopen`: `"ok"`, ein `why` oder `null` (nicht ignoriert bzw. `before_cutoff`).
- **Oberfläche** (`inbox-sources.tsx`, `inbox-entry.tsx`, neue `components/inbox-cutoff.tsx`, `lib/inbox.ts`, `types.ts`):
  - Die Quellenkarte bekommt „Stichtag ändern“ (nur mit Buchen und `!cutoff_fixed`). Sonst steht dort der Satz, warum der Stichtag fest ist.
  - Dialog: Datum, dann Vorschau und eine Rückfrage mit Folgen. Ändern zeigt das Ergebnis.
  - Eintragsseite bei `IGNORED`: „Ignorieren zurücknehmen“ mit Rückfrage. Bei `before_cutoff` steht stattdessen der Hinweis mit Link zur Quelle („Stichtag ändern“), bei `why` die Erklärung.
  - Texte, die heute „lässt sich derzeit nicht ändern/zurücknehmen“ sagen (`inbox.*` intro/final/ignoreHint, Hilfe), werden ersetzt.
  - Hilfe: Abschnitt „Stichtag ändern“ in `finanzen-eingangskorb.md` und „Zurücknehmen“ in `…-entscheiden.md`, de und en, je ≤ 60 Zeilen.
- **Doku:** `docs/finanzen-verfahren.md` Abschnitt 17 (Regeln, Routen, Änderungsverzeichnis), `docs/datenschutz/finanzen.md`, README.

## Nicht im Umfang
Quelle trennen (siehe Später); Stichtag ändern nach Buchen oder Verknüpfen; Zurücknehmen von Buchen, Verknüpfen und Konflikt-Behalten; Vorauswahl im Ignorieren-Dialog (F8-iii); Kern/SDK; neue Rechte.

## Akzeptanzkriterien
1. Migration läuft auf einer Datenbank von 2026.11.57 (nach F8-iii). Trigger-Test: Ein Stichtag-Update gelingt ohne gebuchte Zeile. Mit einer `BOOKED`-Zeile, deren Buchung storniert ist, und mit einer `MATCHED`-Zeile bricht es ab. `module`/`connected_at` bleiben gesperrt. `vos module validate` grün mit 2026.11.59.
2. Stichtag später (tabellengetrieben): `NEW` davor → `IGNORED/before_cutoff` mit Frist 1 Jahr. Von Personen ignorierte und `SUPERSEDED`-Zeilen bleiben gleich. Der Cursor ist 0, das nächste Abholen erzeugt keine Duplikate.
3. Stichtag früher (tabellengetrieben: höchste rev, ältere rev, Storno vorher/nachher, allein stehender Storno): Die Zustände sind dieselben wie bei einer frisch mit dem neuen Stichtag angeschlossenen Quelle mit gleichem Feed. Fristen sind korrekt. Ein nach einem Jahr gelöschter Eintrag kommt beim nächsten Abholen als `NEW` (Uhr-Test).
4. `preview` liefert dieselben Zahlen wie das echte Ändern und ändert nichts (Zeilen, Cursor, Protokoll unverändert). Gleicher Stichtag: nichts, kein Protokoll. Fehlercodes `404`, `invalid_cutoff`, `no_open_year`, `source_booked`, `restore_unconfirmed` werden ohne Seiteneffekt abgelehnt.
5. Wettlauf: Parallel zu `ChangeCutoff` gibt `book` auf eine dadurch ignorierte Zeile `409 inbox_decided`, oder das Ändern gibt `409 source_booked`. Nie beides erfolgreich. Ein Abholen, das während des Wechsels läuft, endet mit `more: true` und speichert nach dem alten Cursor nichts.
6. Zurücknehmen: Jeder der vier Gründe → `NEW`, Subs/`decided_at` leer, Frist neu. Bei `conflict` ist der Konflikt wieder offen. `before_cutoff` → `409 not_ignored`. `newer_rev`/`reversed`/`before_cutoff` → `409 not_reopenable` mit `why`. Zwei parallele Aufrufe: einer `200`, einer `409 not_ignored`. Danach ist `book` möglich.
7. Rechte: Beide Routen verlangen `finanzen.lesen` + `finanzen.buchen`. Nur Lesen → `403`, Teilkasse → `403` (Routentabelle im Test). Prüfprotokoll `INBOX_SOURCE/CUTOFF` und `INBOX_DECIDED/REOPENED` ohne Datum, Betrag oder Text. Die Logs enthalten keine Inhalte (Test).
8. `/vos/export` zeigt nach dem Zurücknehmen keine Entscheidung des früheren Subjects mehr an der Zeile. `/vos/records` nennt das Leeren von `decided_by_sub` beim Zurücknehmen (Test hält Doku und Code gleich).
9. Oberfläche (vitest): Der Knopf „Stichtag ändern“ erscheint nur mit Buchen und `!cutoff_fixed`, sonst kommt der Erklärsatz. Die Rückfrage nennt die Vorschau-Zahlen. Jeder Fehlercode und jedes `why` hat einen Text. Das Zurücknehmen fragt nach und lädt danach neu. Die Texte zu „derzeit nicht“ sind ersetzt.
10. i18n de + en (`i18ncheck`), `no-fixed-colors`, Hilfe ≤ 60 Zeilen, `hilfe_test.go` aktuell. `./scripts/browsercheck --module finanzen` grün mit Ablauf: Stichtag der Testquelle `spenden` früher setzen, der Eintrag zwei Jahre zurück erscheint unter Offen; einen ignorierten Eintrag zurücknehmen. `./scripts/check` grün.

## Sicherheit & Datenschutz
- Kein neues Recht, keine neue Sichtbarkeit. Beide Aktionen brauchen `finanzen.lesen` + `finanzen.buchen` wie die anderen Aktionen im Eingangskorb. Teilkassen sind nie berechtigt. Der Server entscheidet, die Oberfläche blendet nur aus.
- Keine neuen personenbezogenen Daten. Beim Zurücknehmen wird `decided_by_sub` geleert, weil die Zeile wieder unentschieden ist. Wer ignoriert und wer zurückgenommen hat, steht nur im Prüfprotokoll (Frist wie Prüfprotokoll). Wer den Stichtag geändert hat, steht ebenfalls nur dort. `connected_by_sub` bleibt.
- Fristen folgen dem Zustand: `NEW` Jahr + 10, `IGNORED` 1 Jahr ab Entscheidung. Zurücknehmen ist möglich, solange die Zeile besteht.
- Modulgrenzen: nur Tabellen des Moduls, kein neuer Aufruf am Kern.

## Bedienung
360 px zuerst. Datum und Rückfrage stehen im Dialog. Rückfragen nennen die Folgen, z. B. „12 offene Vorschläge verschwinden aus der Liste und stehen unter Ignoriert (vor dem Stichtag).“, „5 ältere Einträge werden wieder vorgeschlagen.“, „Der Vorschlag steht danach wieder unter Offen.“ Fester Stichtag: „Der Stichtag lässt sich nicht mehr ändern, weil schon Vorschläge dieser Quelle gebucht oder verknüpft sind.“ Keine Begriffe wie „Kern“, „Fassung“ oder „Cursor“. Material-3-Tokens, alle Texte über i18n (de + en).

## Vorbild
Bank-Feeds in Buchhaltungsprogrammen (z. B. Xero „Restore“ bei gelöschten Bankzeilen, Startdatum der Bankverbindung änderbar, solange nichts abgeglichen ist): übernommen „zurückholen statt endgültig“ und die Sperre nach dem ersten Abgleich.

## Entscheidungen (nachträglich prüfen)
1. „Gebucht/verknüpft“ zählt auch dann, wenn die Buchung storniert ist. Grund: Die Zeile bleibt `BOOKED`, und die Prüfung lässt sich im Trigger einfach und streng ausdrücken.
2. Der Cursor wird bei jeder Änderung auf 0 gesetzt, nicht nur beim früheren Stichtag. So ist der Wettlauf mit dem Abholen einheitlich, und gelöschte Einträge kommen zurück.
3. Beim früheren Stichtag werden nur `before_cutoff`-Zeilen neu eingestuft. Entscheidungen von Personen bleiben.
4. Zurücknehmen ist für jede Person mit Buchen-Recht möglich, ohne eigene Frist (Grenze ist die Aufbewahrung von 1 Jahr). Es braucht keinen Hash, weil sich der Inhalt nie ändert.
5. Beim Zurücknehmen wird `decided_by_sub` geleert und die Person nur im Prüfprotokoll festgehalten (Datensparsamkeit, CHECK `NEW` ⇔ `decided_at` NULL).
6. Ein zurückgenommenes `IGNORED/conflict` öffnet den Konflikt wieder.
7. Quelle trennen ist abgetrennt (≤ 10 AK).

## Später
- Finanzen F8-ii-d: Eingangskorb – Quelle trennen, solange von ihr nichts gebucht/verknüpft ist (Migration: `ledger_sources.disconnected_at`/`disconnected_by_sub`, CHECK und Trigger; getrennte Quelle wird nicht abgeholt und nicht gemeldet, zählt nicht zu `MaxLedgerSources`, `NEW`-Zeilen → `IGNORED/disconnected`, Zeilen bleiben bis Frist; erneutes Anschließen setzt die Trennung zurück, mit neuem Stichtag und Cursor 0; `INBOX_SOURCE/DISCONNECTED`; Oberfläche mit Rückfrage „n Vorschläge werden ignoriert“) – nach F8-ii-b (≤ 8 AK)
