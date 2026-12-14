## Runde 1
Status: FERTIG
Commits: 7733fd0 Keep controller details for the record of processing
Geändert:
- `core/internal/store/migrations/0030_privacy_controller.sql` – Tabelle `privacy_controller`, genau eine Zeile (STRICT, `id = 1`, Trigger gegen DELETE), Längen-CHECKs, `dpo_appointed` NULL/0/1, CHECK: `dpo_contact` nur bei `dpo_appointed = 1` nicht leer.
- `core/internal/store/migrate_test.go` – `TestMigration0030PrivacyController` (leer und ab 0029; eine Zeile, DELETE/zweite Zeile/zu lang/ungültige Kombinationen abgelehnt).
- `core/internal/ropa/controller.go` – `ControllerService` (`Get`, `Update`), Validierung (trimmen, UTF-8, Steuerzeichen außer `\n` in den mehrzeiligen Feldern, Längen in Zeichen nach Normalisierung von CRLF), `ValidationError` mit Feld-Codes, Prüfprotokoll `privacy.controller_update` in derselben Transaktion nur bei echter Änderung, `missingKeys`.
- `core/internal/ropa/controller_http.go` – `GET`/`PUT /api/v1/privacy/controller`, `core.privacy.manage` vor dem Body, `no-store`, 16 KiB, nur `application/json`, unbekannte Felder abgelehnt, 400 `{"error":"invalid","fields":…}` ohne Werte.
- `core/internal/ropa/ropa.go` – `Options.Controller` (Pflicht), `Controller` im Register mit allen Angaben und `missing`.
- `core/internal/ropa/markdown.go` – Kopf mit Verein, Anschrift, Vertretung, Kontakt, DSB; fehlende als leere Zeile, „Kein Datenschutzbeauftragter benannt“ bei `false`; mehrzeilige Angaben als harte Zeilenumbrüche, jede Zeile maskiert (auch Listen-, Zitat-, Linien- und Setext-Anfänge); Hinweissatz nur, wenn etwas fehlt.
- `core/internal/ropa/http.go` – kleine Helfer `withPrincipal`/`principal`, von beiden Handlern genutzt.
- `core/internal/ropa/*_test.go` – Service-, Validierungs-, Handler- (401/403/200, tabellengetriebene 400 ohne Echo, 413, 415), Builder- und Markdown-Tests.
- `core/internal/records/records.go` (+Test) – Kern-Eintrag `controller` (Speicher `privacy_controller`), am Ende, daher nicht in der Auskunft.
- `core/cmd/vos-core/main.go`, `records_wiring.go` (+Test) – Service, Handler und Verdrahtung; Wiring-Test prüft frische Installation (`missing = [address, representation, contact, dpo]`), PUT über den echten Kern, Register/Markdown und Prüfprotokolleintrag.
- `web/app/src/lib/records.ts` – Typen, Parser, `putController`, `missingOf`.
- `web/app/src/components/controller-dialog.tsx` – Formular im Dialog (Anschrift, Vertretung, Kontakt, DSB benannt/nicht benannt, DSB-Kontakt), Feldfehler aus den Codes mit `aria-describedby`, Fokus aufs erste fehlerhafte Feld.
- `web/app/src/components/text-field.tsx` – `TextAreaField` (wie `TextField`, mehrzeilig).
- `web/app/src/pages/admin-records.tsx` (+Test) – Kopf zeigt gespeicherte Werte (`whitespace-pre-line wrap-anywhere`), fehlende als `BlankLine`; Hinweis mit Liste der fehlenden Angaben, Knopf „Angaben ergänzen“/„Angaben bearbeiten“ (nicht im Druck).
- `web/app/src/locales/de.json`, `en.json` – Schlüssel unter `records.controller.*`; `fillTitle`/`fillText` entfernt; Einleitung und Beschreibung des Rechts `core.privacy.manage` angepasst.
- `docs/datenschutz/verzeichnis.md` – Abschnitt „Angaben zum Verantwortlichen“, Zeile lit. a, API, JSON-Format, Datenschutz, Prüfprotokoll; „Später“-Punkt ersetzt durch die Folgepunkte der Spec.
- `docs/datenschutz/pruefprotokoll.md`, `docs/rollen.md` – neue Aktion, erweitertes Recht.
- `docs/hilfe/{de,en}/verarbeitungsverzeichnis.md` – Abschnitt `#verantwortlicher` beschreibt das Formular.
Prüfungen: ./scripts/check – grün (inkl. web: typecheck, vitest). ./scripts/browsercheck --core – grün (Exit 0, 24/24; Bericht `.cache/browsercheck/20261104T144323Z`). Die Seite /verwaltung/verarbeitungsverzeichnis hat dort noch keinen Ablauf (kommt vom parallelen e2e-Job), wurde also nicht im Browser geprüft.
Review-Punkte: – (Runde 1)
Hinweise für Reviewer:
- Abweichung von der Spec: `dpo_contact` wird nicht nur bei `dpo_appointed = 0`, sondern auch bei `null` geleert (Service und CHECK der Migration). Sonst könnte ein Kontakt gespeichert sein, während das Verzeichnis den DSB als fehlend führt und ihn nicht zeigt; Datensparsamkeit.
- Spec nennt „Dialog aus `web/ui`“; einen Dialog gibt es nur in `web/app/src/components/dialog.tsx` (nativer `<dialog>`, M3-Tokens). Den habe ich genutzt.
- Nach dem Speichern zeigt die Seite die gespeicherten Werte sofort (lokal, `missingOf` wie im Kern) und lädt das Register im Hintergrund neu, ohne in den Ladezustand zu wechseln: So bleibt der Knopf erhalten und bekommt den Fokus zurück (ein Ladezustand hätte die Seite bis zu 30 s ausgetauscht).
- `Options.Controller` ist Pflicht in `ropa.New` (wie `ClubName`), damit eine fehlende Verdrahtung nicht still leere Angaben liefert.
- Prüfprotokoll-Detail `fields` in fester Reihenfolge `address,representation,contact,dpo_appointed,dpo_contact`.
- Die Handler-Tests stehen wie in der Spec gefordert in `ropa/http_test.go`; `decodeJSON` ist eine Kopie des Musters aus `club/http.go` (eigenes Paket, kein gemeinsamer Helfer vorhanden).

## Runde 2
Status: FERTIG
Commits: 5a38050 Polish controller dialog: plus icon, officer error, plain wording
Geändert:
- `web/app/src/pages/admin-records.tsx` – Knopf zeigt `Plus` bei „Angaben ergänzen“, `Pencil` nur bei „Angaben bearbeiten“ (Symbole kommen wie überall in `web/app` aus `lucide-react`; `web/ui` hat keine eigene Symbolsammlung, `Plus` wird schon in members/club-wizard/account-roles genutzt).
- `web/app/src/components/controller-dialog.tsx` – `dpo_appointed` ist jetzt ein Formularfeld mit Fehlerzustand: beide Radios `aria-invalid`, Fehlertext unter der Auswahl, per `aria-describedby` an der Fieldset verknüpft, Fokus auf das erste Radio, Auswahl löscht den Fehler. Kommt nur ein unbekannter Feld-Code (keiner lässt sich markieren), erscheint die neue Meldung `records.controller.invalid` statt „Bitte prüfe die markierten Felder“, ohne Fokussprung.
- `web/app/src/locales/de.json`, `en.json` – `records.controller.errors.invalid_chars` ohne „Steuerzeichen“/„control characters“ („etwa unsichtbare Sonderzeichen aus kopiertem Text. Bitte entferne sie oder tippe den Text neu ein.“); neuer Schlüssel `records.controller.invalid`.
- `web/app/src/pages/admin-records.test.tsx` – Symbolprüfung (Plus/Stift), tabellengetriebener Test für Fehler zu `dpo_appointed` (markiert, Fokus, Löschen bei Auswahl) und unbekanntes Feld (keine Markierung, andere Meldung); erwarteter `invalid_chars`-Text angepasst.
Prüfungen: ./scripts/check – grün (Protokoll `WT/.cache/check-r2.log`). Browserprüfung laut Auftrag nicht ausgeführt.
Review-Punkte:
- review-ux-1 #1 (Plus statt Stift) – behoben.
- review-ux-1 #2 (unbekannter Code zu `dpo_appointed`) – behoben: Radiogruppe wird markiert; für gänzlich unbekannte Feldnamen Meldung ohne Verweis auf markierte Felder.
- review-ux-1 #3 („Steuerzeichen“) – behoben in de+en, nur für den Dialog dieses Jobs. Andere Stellen mit „Steuerzeichen“ (Anzeigename, Vereinsname, Absender u. a.) stammen nicht aus diesem Job und bleiben unverändert.
- review-code-1 – nur dokumentierte Abweichungen, laut Auftrag keine Änderung.
Hinweise für Reviewer: Der Kern liefert heute keinen Feld-Code für `dpo_appointed` (ungültige Typen scheitern schon beim JSON-Dekodieren); der Pfad ist Vorsorge und per Test abgedeckt.
