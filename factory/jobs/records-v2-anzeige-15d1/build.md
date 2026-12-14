## Runde 1
Status: FERTIG
Commits: 3e442c2 Show vos-records.v2 on the record page, move the core to v2
Geändert:
- `core/internal/records/records.go` – `Core` auf `vos-records.v2`, `TOMs: []Text{}`, je Record `RecipientCategories`/`ThirdCountryTransfers` (nie nil), Übermittlungen `pushTransfer` und `signInTransfer` mit Kommentar „mit push.md/anmeldung.md zusammen ändern“; Konstanten nur für die genutzten Enum-Werte; Reihenfolge und Texte der Records unverändert.
- `core/internal/records/records_test.go` – `TestCoreKeepsTheContract` prüft gegen `RecordsV2`; `TestCoreStaysV1` ersetzt durch `TestCoreV2Fields` (nicht-nil Arrays, genau push_subscriptions/external_identities mit `US`/`adequacy`/`third_party`) und `TestCoreCategories` (Stichproben der Ableitungsregeln).
- `core/internal/ropa/markdown.go` – Kern-Abschnitt bekommt `Contract` von `r.Core`; Parameter `module` sorgt dafür, dass v1-Hinweis und „Maßnahmen des Moduls“ nur bei Modulen erscheinen.
- `core/internal/ropa/markdown_test.go` – neuer `TestMarkdownCore` (de/en: Push-Zeile mit Land, Empfänger, Garantie, Details, Kategorie; kein v1-Hinweis, keine Modul-Maßnahmen; „Keine“ bei allen anderen); Zählung in `TestMarkdownV1AndV2` an die v2-Zeilen des Kerns angepasst.
- `core/internal/dataexport/report.go` – Template `records` zeigt bei v2 „Empfängerkategorien“ und „Drittlandübermittlung“ (verschachtelte `dl`, „Keine“ bei leerem Array), Labels de/en wie in `ropa/markdown.go`; `recordsCtx.V2` aus `Doc.Contract`; `enumText` für Kategorie/Garantie (unbekannte Werte als maskierter Text), ersetzt auch die alte `label`-Logik.
- `core/internal/dataexport/records.go` – `recordsOf`/`reportRecords` übernehmen `TOMs`, damit `core/records.json` gültiges v2 ist.
- `core/internal/dataexport/collect.go` – Kommentar zum Bericht angepasst.
- `core/internal/dataexport/export_test.go`, `sections_test.go` – `core/records.json` gegen v2; neuer `TestReportShowsV2` (Push-Abschnitt de/en mit Garantie, v2-Modul mit Kategorien und Übermittlung, `<b>` maskiert, v1-Modul ohne v2-Zeilen).
- `web/app/src/lib/records.ts` – `Transfer`, `recipientCategories?`/`thirdCountryTransfers?` (undefined = v1), `ModulePart.contract`/`toms`, `Register.coreContract`; strenge Prüfung (falsche Typen und unbekannter Vertrag → `invalid_response`, unbekannte Enum-Werte bleiben Text).
- `web/app/src/lib/records.test.ts` – neu: v1 ohne v2-Felder, v2 vollständig, Fehlerfälle (u. a. `third_country_transfers: "x"`).
- `web/app/src/pages/admin-records.tsx` – `RecordCard` mit v2-Zeilen nach „Empfänger“, `TransferDetails` (Land über `Intl.DisplayNames`, Rückfall Code), `ModuleToms`, v1-Hinweis (`role="note"`, `data-records-v1`, `bg-surface-container-high`/`text-on-surface-variant`, Info-Symbol); nichts davon `print:hidden`.
- `web/app/src/pages/admin-records.test.tsx` – Testdaten mit Kern in v2, v1-Modul und v2-Modul mit allen Kategorien/Garantien (deckt im Test „without missing keys“ alle neuen Schlüssel in de und en ab); neue Tests für Kategorien, Länder, Garantien, Details, „Keine“, Modul-Maßnahmen, Hinweis, Englisch.
- `web/app/src/locales/{de,en}.json` – Schlüssel unter `records.` laut Spec.
- `web/e2e/flows/core/verarbeitungsverzeichnis.spec.ts` – prüft Zeile `records.field.transfers` bei `push_subscriptions` im Kern mit nichtleerem Inhalt, auch unter `emulateMedia({ media: 'print' })`.
- `docs/datenschutz/verzeichnis.md` – Kern in v2 mit Ableitungsregeln, Seite, Art.-30-Tabelle, Abschnitt „Später“ (nur noch Rolle/Herkunft/Fristereignis, Drittland aus Konfiguration, v1-Frist).
- `docs/datenschutz/auskunft.md` – Bericht zeigt v2-Zeilen, `core/records.json` ist v2.
- `docs/hilfe/{de,en}/verarbeitungsverzeichnis.md` – zwei Sätze zu den neuen Zeilen und zum Hinweis bei älteren Modulen (Nutzerhilfe hätte sonst nicht mehr gestimmt).
Prüfungen: ./scripts/check – grün. ./scripts/browsercheck --core – grün (28/28, Exit 0; danach `--flow core/verarbeitungsverzeichnis` mit Druckprüfung grün 4/4). Hinweise nur die bekannten (Skip-Link 48×24, Hilfe-Link, Kontrast der Benachrichtigungskachel ungeprüft), keine neuen. Protokolle in `WT/.cache/`.
Review-Punkte: – (Runde 1)
Hinweise für Reviewer:
- **Drittland/DPF:** `external_identities`: Google LLC und Microsoft Corp. sind unter dem EU-US DPF zertifiziert, Text wie `anmeldung.md` (DPF, sonst SCC). `push_subscriptions`: Die Spec verlangt eine Übermittlung mit `adequacy` für alle vier Push-Dienste. Bei Google, Microsoft und Apple bin ich mir der DPF-Zertifizierung sicher, bei Mozilla nicht. Deshalb schränken die Details wie `push.md` ein („soweit der Anbieter zertifiziert ist“), nennen die DPF-Liste als Prüfstelle und dass der Inhalt Ende-zu-Ende verschlüsselt ist. Sollte das zu weich sein, wäre die Alternative eine zweite Übermittlung mit anderer Garantie; dafür bräuchte es eine geprüfte Aussage zu Mozilla.
- **Ableitungen, die die Spec offen ließ:** `calendar_events` („wer seinen Abo-Link kennt“) ist wie `calendar_feeds` `third_party` ohne Übermittlung. `module_counters`, `accounts`, `data_exports`, `erasures`, `member_directory` (Module) sind `internal`. `push_queue` ist `[]`, weil sein Freitext „Keine.“ sagt. `backups` ist `[]` (Freitext „Keine. Verschlüsselt …“).
- `Register.coreToms` habe ich nicht eingeführt: `Core.TOMs` ist immer leer, die Maßnahmen des Kerns stehen schon in `Register.toms`; ein ungenutztes Feld wäre toter Code. `coreContract` gibt es.
- Im HTML-Bericht und in Markdown steht das Land als Code (keine Ländertabelle im Go-Kern), auf der Seite als Name.
- Die Modul-Maßnahmen erscheinen nur auf der Seite und in Markdown, nicht im Auskunftsbericht (Spec verlangt dort nur Kategorien und Drittland).
- `contract` eines Moduls außer v1/v2/leer ergibt in `records.ts` `invalid_response` (Kern und Oberfläche werden zusammen ausgeliefert).

## Runde 2
Status: FERTIG
Commits: 90dda11 Split the push transfer by DPF status, tighten record texts
Geändert:
- `core/internal/records/records.go` – `pushTransfer` aufgeteilt in `pushTransferDPF` (Google LLC/Microsoft Corp., `adequacy`, „beide Unternehmen zertifiziert (Stand 2026-11)“) und `pushTransferSCC` (Apple Inc./Mozilla Corporation, neue Konstante `SafeguardSCC`, „nicht zertifiziert (Stand 2026-11); Standardvertragsklauseln laut Datenschutzhinweisen“); gemeinsamer Satz zur Ende-zu-Ende-Verschlüsselung als Konstante; Kommentar mit Quelle.
- `core/internal/records/records_test.go` – `TestCoreV2Fields` erwartet je Record eine Liste von Garantien (push: adequacy, scc; Anmeldung: adequacy).
- `core/internal/ropa/markdown_test.go` – `TestMarkdownCore` prüft beide Push-Übermittlungen (nummeriert (1)/(2)) in de/en.
- `docs/datenschutz/push.md` – Übermittlung je Anbieter mit Garantie und Stand statt „soweit zertifiziert“ (gleicher Commit wie der Kern).
- `docs/datenschutz/verzeichnis.md` – Zeile 7: zwei Push-Einträge mit Garantien, Anmeldung mit „sonst Standardvertragsklauseln“, Verweis auf push.md/anmeldung.md für den Wortlaut.
- `web/app/src/locales/{de,en}.json`, `admin-records.test.tsx` – `records.moduleToms.none` ohne „(unten)“: „Keine eigenen; es gelten die technischen und organisatorischen Maßnahmen des Kerns.“ / „None of its own; the technical and organisational measures of the core apply.“
Prüfungen: ./scripts/check – grün (`.cache/check-r2.log`). `./scripts/browsercheck --core --flow core/verarbeitungsverzeichnis` – grün 4/4, Exit 0 (`.cache/browsercheck-r2.log`, `.cache/browsercheck/20261104T161240Z`); nur der bekannte Hinweis „Ziele < 48 px“.
Review-Punkte:
- review-security-1 #1 – behoben. Prüfung am 2026-11-04 über die Such-API, die die Seite dataprivacyframework.gov/list selbst nutzt (`POST https://dpfapi.azurewebsites.net/api/participants`, Feld `Search`, alle Status): Google LLC (OrganizationId 5780) EU-US Certification „Active“; Microsoft Corporation (6474) „Active“ (Detail: InstallDate 2016-08-12, UsageEndDate 2027-08-31); „Apple“/„Apple Inc.“ und „Mozilla“/„Mozilla Corporation“ 0 Treffer, weder aktiv noch inaktiv; Gegenprobe über Buchstabenliste A (655) und M (442) ohne Treffer, Teilwortsuche funktioniert („Micro“ → 15). Apple-Datenschutzrichtlinie (apple.com/legal/privacy/en-ww): internationale Übermittlung aus dem EWR nach Standardvertragsklauseln; Firefox-Datenschutzhinweis (mozilla.org/privacy/firefox): Standardvertragsklauseln. Daher zweite Übermittlung mit `scc`.
- review-security-1 #2 – behoben (Einschränkungen übernommen und auf die Quellseiten verwiesen).
- review-ux-1 #1 – behoben (de+en ohne Lageangabe).
- review-ux-1 #2 – nicht geändert, laut Review kein Handlungsbedarf (Bezeichnung folgt der Spec).
Hinweise für Reviewer:
- Abweichung von der Spec (dort eine Push-Übermittlung mit `adequacy`) ist durch den Auftrag dieser Runde gedeckt; Markdown nummeriert mehrere Übermittlungen bereits, Seite und Auskunftsbericht zeigen beide Einträge.
- Die SCC-Aussage stützt sich auf die Datenschutzhinweise von Apple und Mozilla, nicht auf einen gesonderten Vertrag mit dem Verein; der Text sagt deshalb „nennen in ihren Datenschutzhinweisen“.

## Runde 3
Status: FERTIG
Commits: 6cf5471 Base Apple/Mozilla push transfer on explicit consent
Geändert:
- `core/internal/records/records.go` – `pushTransferSCC` → `pushTransferConsent` mit `SafeguardDerogation`; `details` (de+en): kein Angemessenheitsbeschluss (nicht DPF-zertifiziert, Stand 2026-11), keine Standardvertragsklauseln mit dem Verein, Übermittlung nur nach ausdrücklicher Einwilligung beim Einschalten von Push mit Hinweis auf das Drittland (Art. 49 Abs. 1 lit. a), Inhalt Ende-zu-Ende verschlüsselt; `SafeguardSCC` entfernt (ungenutzt); Kommentar nennt den Dialogtext als Gegenstück.
- `core/internal/records/records_test.go`, `core/internal/ropa/markdown_test.go` – Erwartung `derogation` bzw. „Ausnahme für bestimmte Fälle (Art. 49 DSGVO)“ / „Derogation …“ und Kernsätze der Details in de/en.
- `web/app/src/components/push.tsx` – im Zustimmungsdialog (`PushConsentDialog`, einzige Stelle, die über `enablePush` → `pushManager.subscribe` einschaltet; Hinweis und Einstellungen öffnen beide diesen Dialog) bekommt der Absatz zum Mitteilungsdienst eine ID; der Knopf „Erlauben“/„Noch einmal versuchen“ verweist mit `aria-describedby` darauf. Kein zusätzlicher Klick.
- `web/app/src/locales/{de,en}.json` – `notifications.push.dialog.service` neu: Dienst des Browsers (Google, Apple, Microsoft oder Mozilla), teils in den USA; für Apple und Mozilla kein gleichwertiges Datenschutzniveau festgestellt (kein Angemessenheitsbeschluss); Inhalt Ende-zu-Ende verschlüsselt; „Mit „Erlauben“ willigst du in diese Übermittlung ein.“ (Knopf heißt „Erlauben“, daher nicht „mit dem Einschalten“).
- `web/app/src/pages/push.test.tsx` – neuer Test: Hinweis steht im Dialog vor dem Knopf, ist per `aria-describedby` zugeordnet und enthält alle Pflichtaussagen, auch nach Ablehnung für „Noch einmal versuchen“; bestehender Test prüft „teils in den USA“ statt „außerhalb der EU“.
- `docs/datenschutz/push.md` – Übermittlung an Apple/Mozilla: Art. 49 Abs. 1 lit. a statt Art. 46, Begründung (keine SCC mit dem Verein, Anbieter-SCC betreffen eigene Übermittlungen), Inhalt und Zuordnung des Hinweises; Rechtsgrundlage ergänzt.
- `docs/datenschutz/verzeichnis.md` – Zeile 7: Apple/Mozilla mit Ausnahme nach Art. 49 Abs. 1 lit. a (`derogation`).
- `docs/benachrichtigungen.md` – Beschreibung des Zustimmungsdialogs an den neuen Hinweis angepasst. `docs/hilfe/{de,en}` beschreiben Push nicht, daher unverändert.
Prüfungen: ./scripts/check – grün (`.cache/check-r3.log`). ./scripts/browsercheck --core – grün 28/28, Exit 0 (`.cache/browsercheck-r3.log`, `.cache/browsercheck/20261104T161913Z`); nur bekannte Hinweise (axe ungeprüft 1, Ziele < 48 px mobil 4).
Review-Punkte:
- review-security-2 #1 – behoben nach Entscheidung des Maintainers (2026-11-04): Art. 49 Abs. 1 lit. a mit Hinweis beim Einschalten; Name `pushTransferSCC` geändert, `SafeguardSCC` entfernt, Tests und push.md/verzeichnis.md mitgezogen.
- review-code-2 – keine Befunde.
Hinweise für Reviewer:
- Die Einwilligung ist der bestehende Klick auf „Erlauben“ im Dialog; der Hinweis ist sichtbar vor dem Knopf und ihm als Beschreibung zugeordnet. Für Google/Microsoft bleibt `adequacy`; der Dialogtext nennt alle vier Dienste, weil die App nicht weiß, welchen Dienst der Browser nutzt.
- Bestehende Abos (vor diesem Text eingeschaltet) holen keine neue Einwilligung ein; das ist nicht Teil des Auftrags und wäre eine eigene Entscheidung.
