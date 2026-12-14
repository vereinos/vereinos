# Code-Review Runde 3
Prüfungen: ./scripts/check – grün (nur Doku, Commit ff9df58; Web-Prüfung übersprungen, pnpm fehlt)

Alle neun Befunde aus Runde 2 sind in `docs/konzept-beitraege.md` eingearbeitet und im Text gegengeprüft:
- Befund 1: „Im Einzug“ (Ablauf 4) lässt den Wiedereinzug nach `RETURN` zu, der Testfall steht dabei.
- Befund 2: `UNIQUE(cancels_charge_id)`, `409 charge_in_collection`, offen und Guthaben je Schlüssel `(member, fee_type_id, period)`, eingezogen wird die höchste nicht stornierte Revision.
- Befund 3: `RETURN` nur nach `BOOKED`, nur einmal je Einzugsposten, ohne Teilrückbuchung. `REJECTED` legt keine Zahlung an.
- Befund 4: eine Transaktion je Mandat (`UNIQUE(collection_id, mandate_id)`), Vorabankündigung je Mandat, Abschnitt 2 und E6 angepasst.
- Befund 5: B2a/B2b, V3a/V3b, „ggf. teilbar“ bei V1 und B3a, Obergrenze je Job im Backlog.
- Befund 6: V3b ohne V1, `prenotices` entsteht in B2b, die Prüfung folgt in B3b.
- Befund 7: Prüfpunkte R6 vor B1b, R5/R7 vor B2a, R1 (Verfall), R3 und R4 (SMNDA) vor B2b.
- Befund 8: Feiertagskalender im Code berechnet, Tabellentest 2026–2030.
- Befund 9: `STATE_CHANGED`, `RETURN_BOOKED` und `RESTORE_ACK` in `audit`.

Das Datenmodell ist schlüssig: Soll und Zahlung laufen über den Schlüssel, `collection_item_charges` hält den Posten der höchsten Revision, und `DEBIT`/`RETURN` sind je Zeile gegengebucht. Die Jobs sind geordnet. Die Abhängigkeiten sind azyklisch, V3a → V3b → B2a und V1 → B1a. Jeder Job ist schneidbar, und die Schnitte der grenznahen Jobs sind benannt.

## Befunde
1. [niedrig] docs/konzept-beitraege.md:50, 167, 169 – `payers.mandate_id` verweist auf `mandates`, die Tabelle entsteht aber erst in B2a, die Zahler-Tabelle schon in B1a. → In B1a vermerken: `payers` zunächst ohne `mandate_id` (B2a ergänzt die Spalte per Migration) oder `mandates` als leeres Schema schon in B1a anlegen. Beim Spezifizieren von B1a/B2a klären, kein Konzeptmangel.
2. [niedrig] docs/konzept-beitraege.md:120 vs. 152 – R4 nennt noch „Doppeleinreichungsprüfung über `MsgId`“, Abschnitt 9 schwächt sie ab (nur gleicher Lauf bzw. gleiches Datum, Schutz ist die Restore-Sperre). → R4 gleich formulieren.
3. [niedrig] docs/konzept-beitraege.md:84, 118, 128 – Das Mandatsformular mit Fälligkeitsplan (`prenotices` `FORM`) kommt in B2b, der Prüfpunkt R2 (Wirksamkeit des Fälligkeitsplans) erst vor B3b. → R2 zusätzlich vor B2b aufführen oder den Plan als „Entwurf“ kennzeichnen.
4. [niedrig] docs/konzept-beitraege.md:3 – Kopfzeile sagt „nach zwei Runden“, Abschnitt 12 enthält schon die dritte. → „nach drei Runden“.

Keine Befunde „hoch“ oder „mittel“. Die niedrigen Befunde sind Politur oder gehören in die Spezifikation der Einzeljobs.

Urteil: OK
