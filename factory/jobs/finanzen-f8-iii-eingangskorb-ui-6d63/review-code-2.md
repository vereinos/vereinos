# Code-Review Runde 2
Prüfungen: ./scripts/check – grün (selbst auf HEAD efab4e26 gelaufen: "✓ all checks passed", Exit 0, kein übersprungener Test, kein Zeitlimit-Fehler, keine Wiederholung nötig)

## Geprüft
- Merge 9aa10201 sauber: `0022_ledger_sources_storage.sql` ist inhaltsgleich zur früheren 0021 (diff gegen 101f9484 leer); main hat 0021_approvals_cash_box. `nav.ts`: `also: ['/inbox']` (greift für `/inbox/:n` per Präfix, nötig), Feld `below` weg. `app.tsx` mit beiden Routen, je in `NotForSubCash`. `hilfe_test.go` mit beiden neuen Seiten in `required` und in `TestPageAPI`.
- `GET /api/inbox/summary`: Handler, `Store.InboxSummary` (ein `count`-Abfrage auf `ledger_inbox`, ohne Kern), Routentabelle mit `RightRead`, `TestInboxSummaryAPI` vorhanden.
- `InboxNotice`: nur mit Leserecht; Teilkasse sendet nichts (Test), Fehler blendet still aus (Test). `gcTime: 0` und `retry: false`: jeder Seitenaufruf fragt einmal neu, aber Übersicht und Kassenbuch sind getrennte Routen, also keine doppelte Abfrage zugleich. Die Zeile erscheint erst nach der Antwort (kein Flackern wegen Fehlerzustand, nur ein kleiner Sprung beim Einblenden; siehe Befund 1).
- `inbox-hint.ts`: Entwurf wird beim Lesen validiert (`cleanDraft`), nach Anschließen/„Jetzt nicht“ geräumt; `no-fixed-colors.test.ts` hält Datei und genau die zwei Schlüssel fest.
- Assistent „Später“/„Jetzt nicht“/„Weitermachen“ in vitest (inbox.test.tsx 158 ff., 195 ff.). Ignorieren-Dialog ohne Vorauswahl, Knopf gesperrt: getestet.
- Jargon-Test (inbox.test.tsx:71) prüft `JSON.stringify(de.inbox)` auf Kern/Fassung/Vertrag/Versuch; einfach und brauchbar.
- Geteilte Komponenten liegen in `web/finanzen/src/components` (nicht `web/ui`), berühren keine anderen Module. `PageHeader.helpLabel` und `ConfirmDialog.extra` sind optional; einzige Wirkung auf andere Seiten ist `items-center` in der Knopfzeile (laufende Tests im Check grün). „Buchen“ mit `form=` außerhalb des `<form>` ist begründet (verschachtelte Formulare).
- Fix efab4e26: eigener Schlüssel für das Etikett, Rückfragetext (`inbox.duplicate.text`) wieder da; festgehalten durch inbox.test.tsx:484 und 488.
- E2E: Scrollen nur bei `hasTouch`; `openMenuEntry` wartet auf die Leiste (`inBar.or(more)`), `expectMenuCurrent` prüft `aria-current`/`data-active`; kein `route.fetch`, keine angehobenen Zeitlimits (grep leer).
- i18n de/en deckungsgleich (Schlüsselvergleich leer; `i18n.test.tsx` prüft es zusätzlich).

## Konflikte gegen den jetzigen main (F6-iv)
`git merge-tree` zeigt zwei Textkonflikte: `docs/finanzen-verfahren.md` und `modules/finanzen/README.md`. `server.go`, `de.json`, `en.json` mischen automatisch. `modules/finanzen/module.json` steht hier und auf main auf 2026.11.56 (kein Konflikt); beim Merge muss er auf 2026.11.57 gehen. Die zwei Dokumente sind beim Merge von Hand zusammenzuführen (beide Seiten behalten).

## Befunde
1. [niedrig] web/finanzen/src/components/inbox-notice.tsx:20 – `gcTime: 0` ohne Platzhalter: die Zeile erscheint erst nach der Antwort und schiebt den Inhalt nach unten → hinnehmbar, nur bei Bedarf später `staleTime` kurz setzen.
2. [niedrig] web/finanzen/src/inbox.test.tsx:72 – der Jargon-Test prüft nur `de.inbox`, nicht `nav.inbox` → kein Handlungsbedarf, Menüeintrag ist unkritisch.

Urteil: OK
