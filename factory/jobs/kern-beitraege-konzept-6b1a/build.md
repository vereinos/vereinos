# Build

## Runde 2

Alle Befunde aus `review-security-1.md` und `review-code-1.md` in `docs/konzept-beitraege.md` eingearbeitet (196 Zeilen, nur Doku; `./scripts/check` grün, Web übersprungen).

### Security
1. [hoch] core.key-Wechsel/-Verlust: `settings.key_check` (HMAC des Datenschlüssels), Sperre `409 key_changed` für Sollstellung/Einzug/Download/IBAN-Anzeige; Sollstellung sperrt bei > 20 % (min. 5) unauflösbaren Pseudonymen (`409 pseudonyms_unresolved`); V3 liefert verbindlich `vos-core key rotate` mit `POST /vos/rekey` UND „kein stiller neuer core.key bei Moduldaten“ (`--new-core-key`) mit Datenverlust- und Wiederherstellungsbeschreibung in `docs/backup.md` (Abschnitt 9, Job V3).
2. Restore: Supervisor-Markierung `/run/secrets/restored_at`, Einzug gesperrt bis bestätigte Prüfung (`settings.restore_ack`); `MsgId`/`EndToEndId` deterministisch per HMAC; Hinweis in backup.md/README (Abschnitt 9, B3a).
3. `amended` → `amend` JSON ohne IBAN (SMNDA/REF/CREDITOR); falls R4 die alte IBAN verlangt, `old_iban_enc` (AAD Mandats-ID‖„amended“), gelöscht nach erstem Einzug mit AmdmntInd; DSGVO-Zeile ergänzt.
4. Export: volle IBAN/Kontoinhaber nur, wenn Person selbst zahlt, sonst Referenz + ••••1234; Ablauf 10 „Kontoinhaber: Auskunft/Sperren“; Testfälle genannt.
5. `xml_enc` gestrichen (E12): Datei wird deterministisch neu erzeugt und gegen `file_sha256` geprüft; Download nur `einziehen`, POST, frische Bestätigung, `audit` FILE_DOWNLOADED; ab SUBMITTED kein Download; Vorschau/Detail zeigen NbOfTxs, CtrlSum, Gläubigerkonto ••••, Hash-Präfix.
6. Vier-Augen-Ersatz: Gläubiger-ID/-konto-Änderung mit frischer Bestätigung, `audit` CREDITOR_CHANGED, `core.notifications.send` an Vorstand; Hinweis in Laufvorschau; Kassenprüfungsliste neuer/geänderter Mandate; `created_by_sub`/`updated_by_sub` an `mandates` (E10, Ablauf 1/4/9).
7. CSV-Formelschutz (`csvText`-Muster) und Druck-Header in Abschnitt 9.
8. DSGVO-Tabelle: `audit` (2 Jahre, R7), `prenotices`, alte IBAN; Erase setzt fremde `payer_member` auf NULL („Zahler fehlt“); Mandat ohne Zahler bekommt `ended_on` → `retain_until`.

### Code
1. Tabelle `collection_item_charges(item_id, charge_id, amount_cents)`; Buchung und Rückbuchung je Sollposten.
2. Spalte `revision`, `UNIQUE(member, fee_type_id, period, revision) WHERE cancels_charge_id IS NULL`; Korrektur = Storno + Neuposten revision+1; Sollstellung legt nur an, wenn noch kein Posten existiert; Guthaben, Verrechnung (`OFFSET`), Erstattung (`REFUND`).
3. Wie Security 3.
4. `prenotices` mit „Liste erzeugt am“, Prüfung je Mandat (Betrag, Termin, nach IBAN-Änderung); Mandatsänderungen Name/IBAN/Referenz/Gläubiger-ID, Widerruf, Verfall 36 Monate; Rücklastschrift auch nach BOOKED bis 13 Monate, MD06/MD01-Regeln, Wiedereinzug nur bewusst; Verwerfen nur aus CREATED, danach `REJECTED` mit Zwangsbestätigung.
5. Jobs geteilt: B1a/B1b, B3a/B3b, B4a/B4b; R-Zuordnung angepasst.
6. B1a ohne `provides.setup`, `settings` ohne Gläubiger in B1a, Gläubiger-Felder in B2, `provides.setup` + `GET /vos/setup` in B4b (nach V2).
7. Verwendungszweck ohne K4 mit Mandatsreferenz (E9).
8. Erase Hauptmitglied (Zahler fehlt, Mandat beendet), Einzug nutzt aktuellen Zahler; neue Entscheidung E13 (Rhythmus hängt an Beitragsart).
9. V3 auf `moduleSecretsDir` (`/run/secrets/data_key`) und `deriveKey` (HKDF, festes Label); Schlüssel bei Entfernen/Neuinstallation gleich, Volume-Löschung erst nach Aufbewahrungshinweis und Export.
10. `paid_on`, `period_kind`.
11. Abschnitt 12 „Review 2026-11-19: eingearbeitet“.

## Runde 3

Alle Befunde aus `review-security-2.md` und `review-code-2.md` eingearbeitet (207 Zeilen, nur Doku; `./scripts/check` grün, Web übersprungen).

### Security
1. Vorgabe Orchestrator: V3 → V3a (Datenschlüssel, `restored_at`) und V3b (nur `--new-core-key` + Doku). Vollständige `core.key`-Rotation (TOTP, Prüfprotokoll-Kette, OIDC/JWKS, paarweise `sub`, Modul-Datenschlüssel, zweiphasig mit Rücknahme, idempotentes `/vos/rekey`, alten Schlüssel löschen, Backup-Hinweis) als eigener späterer Kern-Job unter „Später“.
2. `mandates.holder_is_member` (Pflicht bei Erfassung); Export mit voller IBAN nur damit und Eigennutzung; Testfall Kind mit Mandat eines Elternteils ohne Mitgliedschaft.
3. Restore-Sperre für neuen Lauf, Download und alle Zustandswechsel; Markierung auch beim Zurückspielen des Update-Schnappschusses; VM-/Volume-Schnappschüsse in README und `docs/backup.md` als nicht erkannt benannt.
4. `MsgId`-Aussage abgeschwächt (nur gleicher Lauf/gleiches Datum), Restore-Sperre als eigentlicher Schutz.
5. `amend`/`old_iban_enc` bleiben bis der Lauf mit `AmdmntInd` `BOOKED` ist; `CreDtTm` = `collections.created_at`; DSGVO-Frist angepasst.
6. Kern leitet Datenschlüssel ab, Supervisor liest `core.key` nie (Abschnitt 3, 9).

### Code
1. „Im Einzug“ = Lauf CREATED/SUBMITTED oder BOOKED ohne RETURN; Wiedereinzug damit vereinbar; Testfall genannt.
2. `UNIQUE(cancels_charge_id)`; Storno/Korrektur gesperrt (`409 charge_in_collection`) bei CREATED/SUBMITTED; offen/Guthaben je `(member, fee_type_id, period)`, eingezogen wird höchste nicht stornierte Revision.
3. RETURN nur bei BOOKED, in Höhe der DEBIT-Zahlung, einmal je Einzugsposten, keine Teilrückbuchung; REJECTED ohne Zahlung, Posten sofort offen.
4. Eine Transaktion je Mandat (`UNIQUE(collection_id, mandate_id)`), Vorabankündigung je Mandat; Begriffe und E6 angepasst.
5. B2a/B2b, V3a/V3b; V1 und B3a „ggf. teilbar“ mit Schnitt; AK-Obergrenze je Job im Backlog.
6. V3b ohne V1 (Rotation entfällt); `prenotices` entsteht in B2b, Prüfung in B3b.
7. R6 vor B1b; R1 (Verfall), R3, R4 (SMNDA) vor B2b; R5, R7 vor B2a.
8. TARGET2-Schließtage im Code berechnet (Osterformel), Tabellentest 2026–2030.
9. `audit` mit `STATE_CHANGED`, `RETURN_BOOKED`, `RESTORE_ACK` und `detail`.

## Abschluss
Status: FERTIG
Commits: 390632d docs: finalize contributions concept after maintainer approval
Geändert: docs/konzept-beitraege.md – `holder_member` statt `holder_is_member`, niedrige Befunde aus review-security-3/review-code-3, E1–E13 als freigegeben markiert (nur Doku, kein Code)
Prüfungen: ./scripts/check – grün (Web übersprungen, pnpm fehlt)
Review-Punkte:
- Security 3, Befund 1 [mittel]: behoben. `mandates.holder_member?` (Pseudonym des Kontoinhabers, NULL = kein Mitglied) im Datenmodell; Pflichtfrage bei Erfassung „Welches Mitglied ist Kontoinhaber?“ (Auswahl oder „kein Mitglied“); Export mit voller IBAN und Kontoinhaber nur, wenn `holder_member` = Pseudonym der betroffenen Person, sonst Referenz und ••••1234; Erase des Kontoinhabers setzt `holder_member = NULL`; Testfall „zweites Mitglied zahlt selbst über das Mandat eines anderen Mitglieds“ ergänzt; B2a nennt `holder_member`. Kein `holder_is_member` mehr im Dokument (Abschnitt 12 Runde 3 als „im Abschluss präzisiert“ umformuliert).
- Code 3, Befund 1 [niedrig]: behoben. `payers` in B1a ohne `mandate_id`, B2a ergänzt die Spalte per Migration (Datenmodell, B1a, B2a).
- Code 3, Befund 2 [niedrig]: behoben. R4 gleich wie Abschnitt 9 (MsgId nur bei gleichem Lauf/Datum, Schutz ist Restore-Sperre).
- Code 3, Befund 3 [niedrig]: behoben. R2 zusätzlich vor B2b; Fälligkeitsplan im Mandatsformular bis zur R2-Prüfung als „Entwurf“.
- Code 3, Befund 4 [niedrig]: behoben. Kopfzeile „nach drei Runden“.
- Maintainer-Freigabe: Abschnitt 11 heißt „Entscheidungen“, Spalte „Entscheidung“ statt „Empfehlung“, neue Spalte „Status“ mit „entschieden, freigegeben vom Maintainer am 2026-11-19“ bei E1–E13; Kopfzeile statt „Entwurf zur Entscheidung“ mit Freigabe-Vermerk; Abschnitt 12 um „Abschluss 2026-11-19“ ergänzt.
Hinweise für Reviewer: Inhalt der Entscheidungen E1–E13 unverändert; nur die Status-Kennzeichnung ist neu. Nicht gepusht.
