# Security-Review Runde 3

Geprüft: `docs/konzept-beitraege.md` (Commit ff9df58, Diff `main...HEAD`) gegen `review-security-2.md`, `build.md` Abschnitt „Runde 3“ und die Orchestrator-Vorgabe (volle `core.key`-Rotation als eigener späterer Kern-Job, V3a/V3b). Abgeglichen mit `core/internal/supervisor/state.go` (`moduleSecretsDir`), `core/internal/oidc/keys.go` (`deriveKey`) und `docs/backup.md`.

## Befunde
1. [mittel] docs/konzept-beitraege.md:53, :84, :143 – `holder_is_member` ist nur ein Wahrheitswert. Er sagt nicht, **welches** Mitglied Kontoinhaber ist, obwohl ein Mandat ausdrücklich mehrere Zahler hat („Zahler zuordnen (mehrere Mitglieder je Mandat)“). Die Export-Regel prüft nur zwei Dinge: `holder_is_member` und „eigene `payers`-Zeile ohne fremden `payer_member`“. Daraus ergibt sich ein konkreter Fehlerfall:
   - Mitglied A erfasst Mandat M auf das eigene Konto. Dabei ist `holder_is_member = true`.
   - Mitglied B (z. B. getrennt lebender Ehepartner oder volljähriges Kind) zahlt selbst über M, also `payers(B, payer_member = NULL, mandate_id = M)`.
   - `/vos/export` für B liefert dann die volle IBAN und den Namen von A.

   Das ist dieselbe Klasse wie Runde 2, Befund 2, nur mit einem Kontoinhaber, der selbst Mitglied ist. Außerdem ist die Pflichtfrage bei der Erfassung („Kontoinhaber ist das Mitglied selbst?“) mehrdeutig, sobald mehrere Zahler zugeordnet werden.
   → Abhilfe:
   - Statt des Wahrheitswerts `holder_member` (Pseudonym des Kontoinhabers oder NULL) bei der Erfassung verlangen.
   - Volle IBAN und Kontoinhaber im Export nur, wenn `holder_member` = Pseudonym der betroffenen Person ist. Sonst Referenz und `••••1234`.
   - Bei Erase des Kontoinhabers `holder_member` auf NULL setzen.
   - Den Testfall „zweites Mitglied zahlt selbst über das Mandat eines anderen Mitglieds“ in die Liste unter :143 aufnehmen.

## Ohne Befund geprüft
- **Runde 2, Befund 1 (Rotation):** Der Befund ist gemäß Orchestrator-Vorgabe erledigt. Zur Aufteilung:
  - V3b liefert nur „kein stiller neuer `core.key`“ (`--new-core-key`). Dazu kommt Doku zu Datenverlust und Wiederherstellung, die auch TOTP und die Prüfprotokoll-Kette nennt.
  - :150 (d) sagt ausdrücklich, dass es im Konzept keine Rotation gibt. Die Zusage aus Runde 2 wird in :206 als ersetzt markiert.
  - Der spätere Kern-Job (:182) nennt den vollen Umfang: TOTP, Kette mit Abschlusseintrag, JWKS mit zwei `kid`, Zuordnung von `sub` und Pseudonymen, zweiphasig mit Rücknahme, idempotentes `/vos/rekey`, Löschen des alten Datenschlüssels, Backup-Hinweis.
  - Damit gibt es keine halbe Rotation mehr. `key_check` und `409 key_changed` bleiben als Schutz bei fremdem `core.key`.
- **Runde 2, Befund 2:** `holder_is_member` mit Testfall „Elternteil ohne Mitgliedschaft“ ist eingearbeitet. Der Restfall steht in Befund 1.
- **Runde 2, Befund 3:**
  - Die Restore-Sperre umfasst neuen Lauf, Download und alle Zustandswechsel, auch für eingespielte `CREATED`-Läufe.
  - Die Markierung wird auch beim Zurückspielen des Update-Schnappschusses geschrieben.
  - VM- und Volume-Schnappschüsse stehen in README und `docs/backup.md` als nicht erkannt. Die Doku verlangt dann die Prüfung gegen den Kontoauszug von Hand.
- **Runde 2, Befund 4:** Die `MsgId`-Aussage ist auf gleichen Lauf bzw. gleiches Datum eingeschränkt. Die Restore-Sperre ist als eigentlicher Schutz benannt.
- **Runde 2, Befund 5:**
  - `amend` und `old_iban_enc` bleiben bis `BOOKED` des Laufs mit `AmdmntInd`. Bei `DISCARDED`/`REJECTED` meldet der nächste Lauf erneut.
  - `CreDtTm` = `collections.created_at`. Die Neuerzeugung ist damit stabil.
  - Wird das Mandat vorher beendet, endet `old_iban_enc` spätestens mit dem Mandat (`retain_until`). Das ist begrenzt.
- **Runde 2, Befund 6:** Der Kern leitet über `deriveKey` (vorhanden in `oidc/keys.go`) mit eigenem Label ab. Der Supervisor erhält nur den abgeleiteten Schlüssel und legt ihn in `moduleSecretsDir` ab (vorhanden, `state.go`). Der Supervisor liest `core.key` nie (:36, :149, V3a).
- **Jobschnitt:** V3a liegt vor B2a, V3b vor B2a. Mit V3a/V3b vor B2a gelangen IBANs erst in die Datenbank, wenn Schlüssel und Verlust-Schutz bestehen.
- **Neu hinzugekommen:** Die Audit-Ereignisse `STATE_CHANGED`, `RETURN_BOOKED` und `RESTORE_ACK` stehen mit `detail` ohne IBAN und Namen. `REJECTED` nur mit frischer Bestätigung und Pflicht-Häkchen. RETURN nur nach `BOOKED`, einmal je Einzugsposten. Ein Wiedereinzug geschieht nie automatisch. Der TARGET2-Kalender wird ohne neue Abhängigkeit berechnet.
- **Unverändert sauber:** Rechte (nichts in `guest_rights`, volle IBAN nur mit `einziehen`), Logs ohne personenbezogene Daten, keine neue Abhängigkeit, CSV-Formelschutz, Druck-Header.

Urteil: ÄNDERUNGEN
