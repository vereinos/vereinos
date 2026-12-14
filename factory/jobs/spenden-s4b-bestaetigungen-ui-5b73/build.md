## Runde 1
Status: FERTIG
Commits: 4a995a4b spenden: receipts in the UI (S4b-i)
Geändert:
- `modules/spenden/internal/store/donations.go`: `Donation.Covered` (`receipt` mit ID/Nummer über aktive `receipt_items` einer `ISSUED`-Bestätigung, `proof` über `simple_proofs`, sonst `null`), berechnet per Unterabfrage in `donationColumns`; keine Migration.
- `modules/spenden/internal/store/receipts.go`: `Receipt.replaces_id` jetzt in JSON, neu `replaced_by` (Unterabfrage) – nötig für AK 8 („Ersatz ausstellen“ nicht bei schon ersetzten), weil `GET /api/receipts` das bisher nicht verriet (siehe Hinweise).
- `modules/spenden/internal/store/s2b_test.go`, `internal/api/receipts_test.go`: Tabellentest `TestDonationCovered` (offen, gültig bestätigt, widerrufen → `null`, nachgewiesen), Ersatz-Felder in der Liste, `covered` im JSON von `GET /api/donations`.
- `modules/spenden/internal/webui/webui.go`, `printout/printout.go`, `api/server.go` (+ Tests): Shell-CSP mit `style-src 'self'` und den Hashes beider Stile der Bestätigungen (`printout.StyleSources`), wie in beitraege – die `blob:`-Seiten erben die CSP der Shell, sonst blieben sie ungestylt.
- `modules/spenden/module.json`: 2026.11.7 (`packaging/module-images.json` führt spenden nicht; bleibt in `packaging/unreleased-modules`).
- `modules/spenden/README.md`: Stand S4b-i, Oberfläche (Seite `/receipts`, Abläufe, Sperren), `covered`, `replaces_id`/`replaced_by`, CSP.
- `web/spenden/src/lib/api.ts`: `send`/`requestBlob` (liest `X-Receipt-Id`, `-Number`, `-Hints`), Aufrufe für Liste, Vorschau, Ausstellen (Einzel/Sammel), Druck, Widerruf, Restore-Ack; `createDonor` nutzt `send` (Doppelcode weg).
- `web/spenden/src/lib/files.ts`: `openPrintout`/`PopupBlockedError` aus web/beitraege kopiert, generisch (gibt die Header zurück); ein vom Nutzer schon geschlossenes Fenster ist kein Fehler mehr (die Bestätigung ist dann ja ausgestellt).
- `web/spenden/src/lib/errors.ts`, `locales/*.json`: alle Codes und Hinweise der README-Tabellen, `unconfirmed` im Kontext `issue` mit README-Wortlaut, `not_found` im Kontext `receipt`; neue Texte für Seite, Dialoge, Sperren, Restore.
- `web/spenden/src/lib/setup.ts` (`issueLock`), `lib/receipts.ts` (`isOpen`, `openYears`), `api/hooks.ts` (`useReceipts`, gcTime 0), `types.ts`, `lib/nav.ts` (Menü „Bestätigungen“ `description`, Import jetzt `inventory`), `app.tsx` (Route).
- Komponenten: `issue-dialog.tsx` (Einzel, Sammel, Ersatz mit Auswahl; Vorschau → ggf. Anschrift → Ausstellen), `revoke-dialog.tsx`, `print-dialog.tsx` (Druck/Zweitschrift, `PrintError`), `receipt-list.tsx` (Tabelle/Karten, Auswahl ≤ 50, Zeilenaktionen, `useReceiptDialogs`), `restore-banner.tsx` (ersetzt den Hinweis in `banners.tsx`), `issue-lock.tsx` (Sperrhinweis mit Link zu `/settings`), `donation-list.tsx` (Knopf „Bestätigung ausstellen“, Chip „Bestätigt Nr. …“/„vereinfachter Nachweis“, kein „Stornieren“ mehr bei gedeckten Zuwendungen).
- Seiten: `pages/receipts.tsx` neu; `pages/donations.tsx` und `pages/donor.tsx` mit Ausstellen, Abschnitt „Bestätigungen“ und „Sammelbestätigung“ mit Jahresauswahl.
- Tests: `receipts.test.tsx` (AK 2–9), `rights.test.tsx` (Rechte-Tabelle mit `/receipts`, Bestätigungen, Restore-Banner), `i18n.test.tsx` (liest die README-Tabellen und vergleicht jeden Code/Hinweis wörtlich de/en, R14 und Restore-Feld), `settings.test.tsx`, Fake-Server mit allen Routen der Bestätigungen, `test/data.ts` `fillReceipts`.
- `web/spenden/vite.config.ts`: `server.fs.allow` um `modules/spenden`, damit der Test die README per `?raw` lesen darf (eine einzelne Datei reicht für `?raw` nicht).
- `docs/hilfe/{de,en}/spenden-bestaetigungen.md` neu (32 Zeilen, Anker `ausstellen`, `zweitschrift`, `widerruf`, `wiederherstellung`), `spenden.md` nur Verweise (bleibt 60 Zeilen), `hilfe_test.go` (Pflichtanker, Seitenliste).
- `scripts/browsercheck`: spenden bekommt wie beitraege eine Restore-Markierung; `core/cmd/vos-testcore/browsercheck_test.go` und `docs/browserpruefung.md` angepasst.
- `web/e2e/flows/spenden/bestaetigung.spec.ts` neu, `steps.ts` (`restoreTurn`, `restorePending`, `ensureReceiptSetup`, `giveAs`, `expectHelp` mit Hilfeseite).
Prüfungen: ./scripts/check – grün (Web inkl. `# skipped 0`, spenden 302 Tests); ./scripts/browsercheck --module spenden – Exit 0, 24/24 grün (360 px/Desktop, hell/dunkel, keine CSP-/Konsolenbefunde, axe ohne Verstöße).
Review-Punkte: – (Runde 1)
Hinweise für Reviewer:
- Abweichung von „nur `covered`“ im Backend: zusätzlich `replaces_id`/`replaced_by` in `GET /api/receipts` (keine Migration, keine neue Route) und die Style-Hashes in der Shell-CSP. Ohne Ersteres kann die Oberfläche AK 8 nicht erfüllen (ein Ersatz kann im Folgejahr liegen, die Jahresliste reicht nicht); ohne Letzteres bleiben die Bestätigungen im `blob:`-Fenster ungestylt (CSP-Verstoß).
- Popup-Reihenfolge: `window.open` vor jedem `await`, `opener = null`, blockiert → kein Aufruf (Test zählt POSTs beim Öffnen). Seiten nie im Query-Cache; Anschrift von Hand nur im Zustand von `IssueSteps`; Widerruf per `useChange(..., { forget: true })`.
- Bei Externen sendet die Oberfläche nie `recipient`; auf `409 address_missing` zeigt sie den README-Text plus Hinweis auf „Ändern“ beim Spender.
- Restore-Jahre über `Intl` in Europe/Berlin (Test mit 31.12. 23:30 UTC); Vorgabe je Feld `next_numbers − 1`, gesendet Wert + 1, `restored_at` unverändert.
- e2e: Der Testkern kennt keine Anschriften, darum läuft der Fluss für Mitglieder immer über `409 address_missing` (mit `vos.expectAnswer` angemeldet). Die vier Projekte bestätigen die Wiederherstellung nacheinander (`withLock`); nur das erste findet sie.
- Barrierefreiheit: aria-labels beginnen mit dem sichtbaren Text („Bestätigung ausstellen für die Zuwendung …“, „Ersatz ausstellen für Nr. …“), sonst meldet axe `label-content-name-mismatch`.

## Runde 2
Status: FERTIG
Commits: 87b4e3e0 spenden: plain words in the receipts UI (review ux-1)
Geändert:
- `web/spenden/src/locales/{de,en}.json`: `hint.address_ignored` und `lock.*` ohne „Kern“/`core.key` („Schlüssel dieser VereinOS-Installation“, „Bescheid des Finanzamts über die Gemeinnützigkeit“, „Server samt Schlüsseldatei gesichert“); `issue.liabilityPlain` (Satz in Alltagssprache vor R14); `exemption_incomplete` erklärt den Veranlagungszeitraum; `print.text` erklärt „Zweitschrift“; Restore-Texte „Sicherung (Backup)“; Widerrufsgrund „nur für eure Unterlagen …“; Mindestwert „so weit sind die gespeicherten Bestätigungen schon“; `receipts.printLabel`/`revokeLabel` beginnen mit dem sichtbaren Wort („Drucken: Nr. …“).
- `modules/spenden/README.md`: Tabellenzeilen `address_ignored` und `exemption_incomplete` im neuen Wortlaut (die README bleibt Quelle, der Test vergleicht weiter wörtlich); Hinweis auf den Satz vor R14.
- `web/spenden/src/components/issue-dialog.tsx`: Satz vor dem Häkchen R14 (Häkchen-Text unverändert); „Anschrift ändern“ in Vorschau- und Ausstell-Schritt führt zurück ins Formular, die Eingaben bleiben; Hinweis im Formular, dass Abbrechen die Anschrift verwirft.
- `web/spenden/src/components/restore-banner.tsx`: Knopf und Dialog erst, wenn `today` bekannt ist (Review code-1).
- `docs/hilfe/{de,en}/spenden-bestaetigungen.md`: Begriff „Zuwendungsbestätigung (kurz Bestätigung)“ eingeführt; Bescheid, Veranlagungszeitraum, Sicherung samt `core.key`, Frage zum Mitgliedsbeitrag, Zweitschrift erklärt; Satz zum Fenster neu („es wird dann nichts ausgestellt“); Widerrufsgrund und Mindestwert wie in der Oberfläche.
- Tests: `receipts.test.tsx` (Satz vor R14, „Anschrift ändern“ behält die Eingabe, neue Labels), `rights.test.tsx` (Labels).
Prüfungen: ./scripts/check – grün (Web, `# skipped 0`); ./scripts/browsercheck --module spenden – Exit 0, 24/24 grün.
Review-Punkte:
- ux-1 Nr. 1 (Jargon): behoben für `hint.address_ignored` und `lock.*`. `error.code.key_*`/`banner.key.*` (README-Wortlaut aus S4a, Fehlercodes des Servers) bleiben, `core.key` erklärt jetzt die Hilfe.
- ux-1 Nr. 2 (Haftung): behoben, Alltagssatz davor, R14 wörtlich im Häkchen.
- ux-1 Nr. 3 (Begriffe): behoben in Hilfe und Texten (Bescheid, Veranlagungszeitraum, Zweitschrift, Sicherung, Mitgliedsbeitrag-Frage).
- ux-1 Nr. 4 (Fenstersatz, Begriff): behoben.
- ux-1 Nr. 5 (Zurück ohne Anschriftverlust, Hinweis zum Verwerfen): behoben.
- ux-1 Nr. 6 (Widerrufsgrund-Text): behoben. Nr. 7 (Mindestwert-Formulierung): behoben. Nr. 8: kein Handlungsbedarf.
- code-1 Nr. 1 (Restore wartet auf today): behoben. Nr. 2 (Vorbelegung mit Minimum): nicht übernommen – die Spec verlangt den Mindestwert, als Folge für S4b-ii notiert vom Reviewer. Nr. 3 (Kopie von openPrintout): bewusst, gemeinsames Paket später.
- ui-1 Nr. 1 (aria-label beginnt mit sichtbarem Wort): behoben für Drucken/Widerrufen (Ersatz schon in Runde 1). Nr. 2, 3: nur Hinweise, kein Handlungsbedarf.
Hinweise für Reviewer: Der README-Wortlaut zweier Codes/Hinweise wurde bewusst geändert, damit Oberfläche und Quelle gleich bleiben.
