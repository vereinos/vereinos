## Runde 1
Status: FERTIG
Commits: e5785e1c spenden: enter gifts in kind and issue their receipt in the UI (S3-ii)
Geändert:
- `web/spenden/src/components/donation-dialog.tsx` – erste Frage „Art der Zuwendung“ (Geld/Sache, ohne Vorauswahl, Pflicht). Das gestufte Formular für Sachen hat die Abschnitte 1–7 der Spec. Ausgeblendete Felder werden nicht gesendet. Ein Wert über dem Kaufpreis wird vorab am Wertfeld abgefangen. Serverfehler mit `field` (`amount_cents`, `received_on`, `earmark`, `in_kind.*`) stehen am Feld statt im Alert, der Fokus springt zum ersten Fehler. Dazu ein `HelpLink` auf `/hilfe/spenden-sachspende`.
- `components/yes-no.tsx` – neue generische `Choice` (Radiogruppe), auf der `YesNo` aufbaut. Neues `notice` (tertiary-container) ist über `aria-describedby` an die Frage gebunden. Dazu kommt `Notice`.
- `components/donation-list.tsx` – Tabelle und Karte zeigen „Sache: <Bezeichnung>“ (`line-clamp-2`, `break-words`) bzw. „Sache: Angaben gesperrt“ bei `in_kind: null`. Die Spalte heißt jetzt „Zahlart oder Sache“. Die Badges für beide neuen Hinweise kommen über `donations.state.notice.*`.
- `components/issue-dialog.tsx` – bei Sachspenden (einzeln und als Ersatz im Einzelmodus) wird `kind: "SINGLE_IN_KIND"` gesendet. Der Titel ist „Bestätigung über Sachzuwendung“ (als Ersatz „Ersatz für Nr. …: Bestätigung über Sachzuwendung“). Der Umfang nennt Wert und Bezeichnung, auch in der Auswahl beim Ersatz.
- `types.ts`, `lib/limits.ts`, `lib/api.ts` – `Donation.kind`, `InKind`, `in_kind`, `DonationInput = MoneyInput | InKindInput`, `IssueInput.kind`, `VALUATION_BASES`, `DONATION_KINDS`, neue `NOTICES` und `LIMITS`. `ApiError.detail.field` liest `field` aus der Antwort.
- `lib/receipts.ts` – `canProve` und `openYears` nehmen nur `MONEY`.
- `lib/errors.ts` – `value_above_cost` steht in `ERROR_CODES`, `not_money` in `RECEIPT_CODES`/`RECEIPT_TABLE_CODES`.
- `locales/{de,en}.json` – alle neuen Texte. `notice.in_kind_*`, `error.code.value_above_cost` und `error.code.not_money` stimmen wortgleich mit dem README überein.
- `test/fake-server.ts` – `IN_KIND` mit den Regeln und der Reihenfolge von `validateInKind` (Feld im Fehler, `method` wird als `OTHER` gespeichert, Hinweise, Schlüssel). Nachweis: `409 not_money`. Belege prüfen `kind` gegen die Art der Zuwendung. Sammelbestätigung und Lauf nehmen nur Geld.
- `inkind.test.tsx` (neu, 17 Tests), `i18n.test.tsx` (README-Tabelle „Codes der Sachspende“ wortgleich, neue Schlüssel), `donations.test.tsx` (Helfer wählt zuerst „Geld“).
- `modules/spenden/README.md` – Zeile `not_money` in der Codetabelle der Bestätigungen (der vorhandene Test verlangt Listen-Gleichheit). Der Hinweis „Oberfläche folgt mit S3-ii“ ist aktualisiert. `module.json` steht auf 2026.11.11.
- `docs/hilfe/{de,en}/spenden-sachspende.md` (neu, je 35 Zeilen) – Anmeldung in `docs/hilfe/hilfe_test.go` (`required` und erwartete Liste). Links aus `spenden-bestaetigungen.md` (Satz zur Sachspende) und aus `spenden.md` (Art der Zuwendung, ohne neue Zeilen, die Seite hat schon 60).
- `web/e2e/flows/spenden/sachspende.spec.ts` (neu) und `zuwendung.spec.ts` (wählt „Geld“). `steps.ts`: `confirmRestore` lädt die Seite im Lock neu, bevor es den Restore-Zustand liest. Ohne das sah ein Projekt nach der Bestätigung durch ein anderes noch den alten Banner (rot in mobile-dunkel beim ersten Lauf).
- `docs/browserpruefung.md` – Zeile `spenden/sachspende`, dazu bei `spenden/zuwendung` die Art „Geld“.
Prüfungen: ./scripts/check – grün (vitest spenden 410 bestanden, keine übersprungen, node-Tests „# skipped 0“). `./scripts/browsercheck --module spenden` – grün, Exit 0, 32/32 (alle 8 Abläufe × 4 Projekte), Bericht `.cache/browsercheck/20261126T132504Z`. `git diff main -- modules/spenden/internal` ist leer, Go-Code und Migrationen sind unverändert.
Review-Punkte: – (Runde 1)
Hinweise für Reviewer:
- AK2 „bestehende Tests unverändert grün“: Weil die Art Pflicht ist und nicht vorbelegt wird, muss jeder Test zuerst „Geld“ wählen. Geändert ist nur der Helfer `fillDonation` (eine Zeile). Alle Body-Erwartungen der Geld-Tests sind unverändert, der Geld-Body bleibt ohne `kind`.
- Stufung: Betrag/Zahlart bzw. die Sachfelder erscheinen erst nach der Wahl der Art. Spender und Eingangstag stehen für beide Arten direkt nach der Art (nicht zwischen Abschnitt 2 und 4), damit Geld unverändert bleibt.
- `web/ui` ist nicht geändert, packaging/ auch nicht. Der Hinweis nutzt `bg-tertiary-container`/`text-on-tertiary-container` (wie in web/app).
- Die Datei `web/e2e/flows/spenden/steps.ts` hat nur die Zeilen in `confirmRestore` geändert.
- „Angaben gesperrt“ erscheint als „Sache: Angaben gesperrt“. Im Ausstell-Dialog steht dann „…: Angaben gesperrt“ statt der Bezeichnung.
