# Spenden S4b-ii: Oberfläche Massenlauf, vereinfachter Nachweis, Nummernliste

## Ziel
Der Kassenwart kann seit S4b-i Einzel- und Sammelbestätigungen ausstellen, aber den Jahreslauf (alle Spender auf einmal), den vereinfachten Nachweis bis 300 € und die Nummernliste für die Kassenprüfung gibt es nur per API. Danach erledigt er den Jahresabschluss der Spenden vollständig in der Oberfläche, und die Kassenprüfung sieht Nummern, Lücken und Hash-Kette ohne Werkzeugwechsel.

**Teilung (das Feature braucht > 12 AK):** S4b-ii (dieser Job) = der Rest der Bestätigungs-Oberfläche plus der Kleinkram, der dazu gehört (Restore-Felder, gemeinsames `openPrintout`). **S4b-iii** = Einrichtungs-Assistent (vos-setup.v1, Migration 0006), Texte „Kern“/„Kern-Backup“/`core.key` und Freigabe (siehe „Später“).

## Umfang
- **Kein Backend-Umbau.** Alle Routen gibt es (README „Massenlauf“, „Vereinfachter Nachweis“, „Nummernliste“). Keine Migration. Modulversion **2026.11.8** (`module.json`, `packaging/module-images.json` falls dort geführt); README „Oberfläche“ und Stand-Satz ergänzt.
- **Gemeinsames `openPrintout`:** neu `web/ui/src/lib/printout.ts` (Export `@vereinos/ui/lib/printout`) mit `openPrintout<T extends { blob: Blob }>(load)` und `PopupBlockedError`, Verhalten wie die spenden-Fassung (vom Nutzer geschlossenes Fenster ist kein Fehler). Tests (vitest, gefälschtes `window.open`) wandern nach `web/ui`. `web/spenden` und `web/beitraege` importieren es; `base64Of`/`saveFile` bleiben lokal; beitraege-Aufrufer reichen `{ blob }` weiter. Die Kopien in beiden `lib/files.ts` entfallen.
- **Restore-Felder:** Felder „Höchste Nummer auf Papier“ im Restore-Dialog starten leer (Pflichtfeld); Mindestwert `next_numbers − 1` bleibt als Prüfung am Feld und als Hinweistext.
- **`lib/api.ts`:** `requestBlob` kann auch `GET` (für `numbers/print`); neue Aufrufe `runPreview`, `run`, `previewProof`, `issueProof` (liest `X-Proof-Id`), `printProof`, `proofs(year)`, `numbers(year)`, `printNumbers(year)`; Typen, Hooks (`gcTime: 0` für alles mit Namen), Fake-Server für alle Routen.
- **Massenlauf `/run?year=`** (unter „Bestätigungen“ in `BELOW`, Knopf „Jahreslauf“ auf `/receipts` nur mit `spenden.bestaetigen`; Jahr Vorgabe Vorjahr). Schritt 1 Vorschau (`runs/preview`): Anzahl Spender, Zuwendungen, Summe; bereit nach Art und Anschriftquelle; **Nachtragsliste** `missing[]` mit je einem aufklappbaren Anschriftformular (Land Vorgabe DE; leer gelassen = wird übersprungen); `skipped[]` mit Grund. Schritt 2 Ausstellen: R14-Häkchen (Wortlaut wie S4b-i) und „Vorschau geprüft“ → `POST runs` mit `manual`. Ist `remaining > 0` und kein `stopped`, ruft die Seite automatisch erneut auf (höchstens 20 Aufrufe, Fortschritt sichtbar, „Anhalten“ jederzeit); `stopped` zeigt den Code-Text und „Fortsetzen“. Schritt 3 Ergebnis: Anzahl ausgestellt, Liste übersprungener mit Grund, Hinweise `address_ignored`; Druck der Ausgestellten in Blöcken zu 50 (je Block ein Knopf, je Klick ein Fenster über `POST /api/receipts/print`).
- **Vereinfachter Nachweis:** In der Zuwendungsliste (Seite `/` und Spender-Detail) bei `receiptable && !covered && method ∈ {TRANSFER, DEBIT, BANK_DEPOSIT} && amount_cents ≤ 30000` die Aktion „Vereinfachter Nachweis“ (nur `spenden.bestaetigen`) neben „Bestätigung ausstellen“. Dialog: kurzer Erklärtext (Kontoauszug + Beleg genügt dem Finanzamt), Vorschau (Fenster), Häkchen „Vorschau geprüft“, Ausstellen → Seite im Fenster. `covered.kind = "proof"` zeigt Chip „Nachweis“ mit Aktion „Zweitschrift“. Auf `/receipts` ein Abschnitt „Vereinfachte Nachweise“ des gewählten Jahres (Tag, Spender wie in der Bestätigungsliste, Prüfwert-Anfang, „Zweitschrift“). Sperren vorab wie S4b-i (`issueLock`); Zweitschrift nie gesperrt.
- **Nummernliste `/numbers?year=`** (unter „Bestätigungen“, Knopf auf `/receipts`, `spenden.lesen`): Kettenzustand oben (`complete` als ruhiger Hinweis, `broken` als Fehlerbanner mit `broken_at` und Hilfelink; `copies_checked: false` mit Hinweis, dass die Doppel ohne Schlüssel nicht geprüft wurden), Tabelle/Karten (360 px) mit Nummer, Tag, Art, Zustand, Betrag, ersetzt/ersetzt durch; Lückenzeilen mit Text wie im Druck. „Drucken“ öffnet `numbers/print` im Fenster.
- **Texte:** de/en für alle neuen Oberflächen; Codes der README (`method_not_allowed`, `over_limit`, `already_proven`, Lauf-Codes, `stopped`-Codes) über die bestehende Tabelle in `i18n.test.tsx`.
- **Hilfe:** `docs/hilfe/{de,en}/spenden-bestaetigungen.md` um `#jahreslauf`, `#nachweis`, `#nummernliste` (bleibt ≤ 60 Zeilen), Links aus den neuen Seiten.

## Nicht im Umfang
Einrichtungs-Assistent und `GET /vos/setup`, Textangleich „Kern“/`core.key` in README, `error.code.key_*`, `banner.key.*`, `setupText`, Backup-Karte, Entfernen aus `packaging/unreleased-modules` (alles S4b-iii). Sachspenden (S3), Auswertungen, Mail (S5). Keine Änderung an Backend-Logik, Mustern, Nummernkreis. Keine Berührung von modules/finanzen, web/finanzen.

## Akzeptanzkriterien
1. `@vereinos/ui/lib/printout` exportiert `openPrintout`/`PopupBlockedError`; Tests in `web/ui` decken Fenster vor `await`, `opener = null`, Blob-URL-Widerruf, blockiertes Popup ohne Aufruf von `load`, Fehler schließt das Fenster ab. `web/spenden` und `web/beitraege` haben keine eigene Kopie mehr (grep), ihre bestehenden Tests sind grün.
2. Restore-Dialog: Felder starten leer; Absenden mit leerem Feld oder Wert unter `next_numbers − 1` zeigt den Fehler am Feld mit Fokus und sendet nichts; gültige Werte senden Wert + 1 (vitest).
3. Jahreslauf-Vorschau zeigt Zahlen, bereit/Nachtragsliste/übersprungen; Knopf und Seite nur mit `spenden.bestaetigen` (Rechte-Tabelle in `rights.test.tsx`); `issueLock` deaktiviert „Ausstellen“ mit Begründung (vitest).
4. Ausstellen im Lauf sendet `confirm`/`liability_ack` erst mit beiden Häkchen und `manual` nur für Spender mit vollständig ausgefülltem Formular; nie für Spender aus `ready[]` (vitest).
5. Bei `remaining > 0` folgen weitere Aufrufe bis `remaining = 0`, höchstens 20; „Anhalten“ verhindert den nächsten Aufruf; `stopped` zeigt den Text und „Fortsetzen“; Ergebnisse mehrerer Aufrufe werden zusammengezählt (vitest mit Fake-Server, der in zwei Teilen antwortet).
6. Ergebnis bietet Druck in Blöcken zu 50 (z. B. 120 Ausgestellte → 3 Knöpfe mit 50/50/20 IDs an `POST /api/receipts/print`); übersprungene stehen mit Grundtext (vitest).
7. Aktion „Vereinfachter Nachweis“ erscheint genau bei den Bedingungen aus „Umfang“ (Tabellentest über Methode, Betrag 30000/30001, `covered`, Recht); Ausstellen sendet `confirm: true` erst nach dem Häkchen, danach Chip „Nachweis“; „Zweitschrift“ ruft `simple-proofs/{id}/print` (vitest).
8. `/receipts` listet die Nachweise des Jahres mit leerem Zustand; nur mit `spenden.lesen` keine Aktion (vitest).
9. `/numbers` zeigt Zeilen und Lücken, `complete`, `broken` (mit `broken_at`, Banner mit `role="alert"`) und `copies_checked: false` unterscheidbar; „Drucken“ öffnet `GET …/numbers/print?year=` per Blob; mit nur `spenden.lesen` sichtbar (vitest).
10. Alle neuen Texte de/en, `i18n.test.tsx` (README-Codes) und `no-fixed-colors.test.ts` grün; Hilfe de/en ≤ 60 Zeilen mit den drei Ankern, `docs/hilfe`-Tests grün; `./scripts/check` grün; Modulversion 2026.11.8.
11. Browserprüfung: neuer Flow `web/e2e/flows/spenden/jahreslauf.spec.ts` (Lauf mit einem nachgetragenen Spender, Druck eines Blocks, Nachweis ausstellen + Zweitschrift, Nummernliste + Druck) in `./scripts/browsercheck spenden` mit 360 px/Desktop, hell/dunkel, ohne CSP-/Konsolenfehler, axe ohne Verstöße; bestehender Flow `bestaetigung.spec.ts` und `./scripts/browsercheck beitraege` bleiben grün.
12. **[R, Mensch]** Maintainer prüft auf der VM: Jahreslauf mit ≥ 3 Spendern (einer ohne Anschrift), Druckbild eines vereinfachten Nachweises gegen R9-d, Nummernliste nach einem Widerruf. Ergebnis als Haken im Backlog-Eintrag; ohne ihn keine Freigabe in S4b-iii.

## Sicherheit & Datenschutz
- Server entscheidet: `spenden.bestaetigen` für Lauf, Nachweis, Druck; `spenden.lesen` für Nachweisliste und Nummernliste. Oberfläche blendet nur aus.
- Nachgetragene Anschriften leben nur im Zustand der Lauf-Seite, nie in Query-Cache, `localStorage`, Service Worker oder URL; beim Verlassen der Seite verworfen. `missing[].name` nur im Speicher, Antworten mit Namen `gcTime: 0`.
- Druckseiten nur als Blob im neuen Fenster, Popup vor dem `await` (sonst kein Aufruf, also kein `RECEIPT_PRINTED`/`SIMPLE_PROOF_ISSUED` ohne sichtbare Seite).
- Nummernliste enthält keine Namen; Widerrufsgrund nie angezeigt. Keine personenbezogenen Daten in Konsole oder Logs. Löschfristen unverändert.
- Gemeinsames Paket in `web/ui` ist reiner Browsercode ohne Modulwissen; Modulgrenzen unberührt.

## Bedienung
Kein Einrichtungs-Assistent (S4b-iii). Der Jahreslauf ist ein dreistufiger Ablauf (Vorschau → Ausstellen → Ergebnis) mit „Abbrechen“ vor dem Ausstellen, Fokus auf der Überschrift nach jedem Schritt, Fortschritt per `aria-live`. Alle Texte über i18n (de + en), Material-3-Tokens aus `web/ui`, Tastatur, 360 px und Desktop.

## Vorbild
OpenJVerein: Sammelbestätigungen als Jahreslauf mit anschließendem Sammeldruck. Intern: Einzugslauf in web/beitraege (`charge-run.tsx`, `collection-new.tsx`) für den mehrstufigen Lauf, S4b-i für Dialoge und Druck.

## Später
- **S4b-iii (nächster Job):** Einrichtungs-Assistent über `vos-setup.v1` wie beitraege B4b-ii: `provides.setup` (Pfad `/settings`, Recht `spenden.einrichten`), `GET /vos/setup`, `GET`/`PUT /api/setup`, Tabelle `setup` in Migration **0006**, Schritte Vereinsdaten, Beitragsfrage, Sicherung, Bescheid, `SetupWizard` aus `@vereinos/ui` mit „Später“/„Jetzt nicht“; dabei die Texte „Kern“, „Kern-Backup“, `core.key` in README-Codetabelle (`key_*`, `backup_unconfirmed`), `error.code.key_*`, `banner.key.*`, `setupText` und Backup-Karte gemeinsam entschärfen; als letztes AK `spenden` aus `packaging/unreleased-modules` entfernen (Image-Pin, Katalog) mit Release-Notes-Hinweis – erst nach R8/R9/R14, AK 12 dieses Jobs und VM-Abnahme.
- Sachspenden (S3), Auswertungen, Mail (S5).
