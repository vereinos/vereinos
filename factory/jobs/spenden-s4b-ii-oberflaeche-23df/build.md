## Runde 1
Status: FERTIG
Commits: d8a75860 spenden: year-end run, simplified proof and number list in the UI
Geändert:
- `web/ui/src/lib/printout.ts` (+ `printout.test.ts`, jsdom): gemeinsames `openPrintout<T extends { blob: Blob }>` und `PopupBlockedError`, Verhalten der spenden-Fassung (vom Nutzer geschlossenes Fenster ist kein Fehler); Tests: Fenster vor `load`, `opener = null`, Widerruf der Blob-URL (geladen / geschlossen / 30 s), blockiert ohne `load`, Fehler schließt Fenster, UTF-8-HTML.
- `web/spenden/src/lib/files.ts`, `web/beitraege/src/lib/files.ts`: Kopien von `openPrintout`/`PopupBlockedError` entfernt; `base64Of`/`saveFile` bleiben lokal.
- `web/beitraege/src/pages/{mandate,collection-new}.tsx`, `components/collect.tsx`: importieren aus `@vereinos/ui/lib/printout`, reichen `{ blob }` weiter; `mandates.test.tsx` neu: vom Nutzer geschlossenes Fenster zeigt kein „Pop-up blockiert“.
- `web/spenden/src/types.ts`, `lib/api.ts`, `api/hooks.ts`: Typen für Lauf, Nachweis, Nummernliste; `requestBlob` auch `GET`, liest `X-Proof-Id`; `runPreview`, `run`, `previewProof`, `issueProof`, `printProof`, `proofs`, `numbers`, `printNumbers`; `useProofs`/`useNumbers` mit `gcTime: 0`. Lauf-Vorschau (mit Namen) nur im Zustand der Seite, nie im Query-Cache.
- `web/spenden/src/pages/run.tsx` (neu): Jahreslauf `/run?year=` (Vorgabe Vorjahr), Vorschau → Ausstellen → Ergebnis, Nachtragsliste mit aufklappbarem Formular nur für Mitglieder (Externe: Hinweis + Link zum Spender, weil der Server `manual` für Externe ignoriert), automatische Folgeaufrufe (max. 20, Anhalten, Fortsetzen, `stopped`-Text), Summierung der Teile (`addPart`, übersprungene je Spender dedupliziert), Druck in 50er-Blöcken, Fokus auf Schritt-Überschrift, Fortschritt per `aria-live`.
- `web/spenden/src/pages/numbers.tsx` (neu): Nummernliste mit Kettenzustand (`complete` ruhig, `broken` `role="alert"` + Hilfelink, `copies_checked: false` eigener Hinweis), Tabelle/Karten, Lückentexte wie im Druck, Drucken per `GET …/numbers/print`.
- `components/proof-dialog.tsx`, `components/proof-list.tsx` (neu), `components/donation-list.tsx`, `pages/donations.tsx`, `pages/donor.tsx`, `pages/receipts.tsx`: Aktion „Vereinfachter Nachweis“ (`lib/receipts.ts canProve`), Zweitschrift (nie gesperrt), Abschnitt „Vereinfachte Nachweise <Jahr>“ auf `/receipts`, Knöpfe „Jahreslauf“ (nur `bestaetigen`) und „Nummernliste“.
- `app.tsx`, `lib/nav.ts`: Routen `/run`, `/numbers`, beide unter „Bestätigungen“ in `BELOW`.
- `components/restore-banner.tsx`: Felder starten leer (Pflicht), Mindestwert bleibt Prüfung + Hinweis.
- `locales/{de,en}.json`: alle neuen Texte.
- Tests: `run.test.tsx`, `proofs.test.tsx`, `numbers.test.tsx` (neu), `receipts.test.tsx` (Restore leer/Fokus), `rights.test.tsx` (Regex um jahreslauf|nachweis|zweitschrift, Tabelle erweitert, `/run`, `/numbers`), `i18n.test.tsx` (Lauf-/stopped-Codes), `test/fake-server.ts` (Läufe in Teilen `runBatch`, `stopNext`, Nachweise, Nummernliste), `test/print.ts`.
- `web/e2e/flows/spenden/jahreslauf.spec.ts` (neu), `steps.ts` (`confirmRestore` gemeinsam), `bestaetigung.spec.ts` (Restore-Feld jetzt leer → erst Fehler am Feld, dann `0`).
- `docs/hilfe/{de,en}/spenden-bestaetigungen.md`: `#jahreslauf`, `#nachweis`, `#nummernliste` (48 Zeilen).
- `modules/spenden/README.md` (Stand S4b-ii, Oberfläche), `modules/spenden/module.json` 2026.11.8.

Prüfungen: ./scripts/check – grün (# skipped 0). `./scripts/browsercheck --module spenden` grün 28/28 (inkl. jahreslauf in allen vier Ansichten), `./scripts/browsercheck --module beitraege` grün 40/40.

Review-Punkte: – (Runde 1)

Hinweise für Reviewer:
- **beitraege-Version NICHT erhöht – Entscheidung nötig.** `web/beitraege` und `web/ui/src` gehören zu den Image-Eingaben von beitraege (`Dockerfile.inputs`), ein Bump auf 2026.11.18 wäre also fällig. `packaging/pins_test.go` verlangt aber, dass `packaging/module-images.json` (beitraege gepinnt auf 2026.11.17 mit Digest) zur `module.json` passt; der Bump ginge nur mit Entfernen/Ändern des beitraege-Pins (Vorbild K5-ii-c: Pins geleert, Images beim nächsten Release). Das Entfernen des Pins wurde mir verweigert und widerspricht der Vorgabe, dort nichts zu ändern. Folge ohne Bump: Ein `scripts/release` mit beitraege 2026.11.17 würde ein anderes Image bauen als das gepinnte („geänderter Build bei gleicher Modulversion bricht vor dem Push ab“). Vorschlag: Mensch/Approver bumpt beitraege auf 2026.11.18 und nimmt den beitraege-Pin aus `module-images.json` (oder setzt ihn nach dem nächsten Release). chat/imkerei lesen `web/ui/src` ebenfalls, importieren `printout.ts` aber nicht – ihr Bundle ändert sich nicht.
- Chip bleibt „vereinfachter Nachweis“ (bestehender Text, enthält „Nachweis“), statt nur „Nachweis“ – deutlicher in der Liste.
- Externe in `missing[]` bekommen kein Formular (Server ignoriert `manual` für Externe mit `address_ignored`), sondern den Hinweis aus S4b-i plus Link zum Spender.
- Lauf-Vorschau ist ein expliziter Knopf, kein Auto-Laden: sie schreibt `ADDRESS_READ_CORE`, das soll nicht schon beim Öffnen der Seite passieren.
- e2e: Jahreslauf nimmt je Projekt ein eigenes Jahr (heute − 3 − slot) und das Mitglied des Ablaufs „Spender“ (legt keine Zuwendungen an), damit sich die vier parallelen Projekte und andere Abläufe nicht gegenseitig Zuwendungen ausstellen. Die Restore-Bestätigung liegt jetzt in `steps.ts confirmRestore` und wird von beiden Abläufen im Wechsel genutzt.
- **AK 12 [R, Mensch] offen:** Maintainer prüft auf der VM: Jahreslauf mit ≥ 3 Spendern (einer ohne Anschrift, im Formular nachtragen), Druckbild eines vereinfachten Nachweises gegen R9-d, Nummernliste nach einem Widerruf („widerrufen und ersetzt“/Ersetzt-Spalten). Ergebnis als Haken im Backlog-Eintrag; ohne ihn keine Freigabe in S4b-iii. Nicht von mir abgehakt.
- `packaging/unreleased-modules` und `packaging/module-images.json` unverändert.
