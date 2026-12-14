# Community Store Stufe 3 – Rückbau im Browser

## Ziel
Ein Vorstand, der ein Modul (auch eines Dritten) aktualisiert hat und merkt, dass die neue Version fehlerhaft ist, kann heute nicht zurück: Der Supervisor geht nie auf eine ältere Version, und ein abgebrochenes Update lässt sich nur mit `vos-supervisor update <id> --rollback` auf dem Server fortsetzen. Danach geht beides auf der Modulseite (`/verwaltung/module/:id`) mit einem Knopf, in klaren Worten und mit ehrlicher Ansage, was verloren geht – ohne dass der Kern eine Version wählen kann.

## Umfang
**Annahmen (selbst entschieden):** Rückweg-Frist **7 Tage** nach einem erfolgreichen Update, für alle Module gleich. Rückbau heißt immer: genau die zuvor installierte, geprüfte Version (`previous/` + Digest aus `previous/state.json`), bei Modulen mit Datenbank **mit den Daten aus dem Schnappschuss** von vor dem Update; „alte Version auf neuen Daten“ gibt es nicht (Migrationen). Ein abgeschlossenes Update wird zurückgebaut, indem der Supervisor aus der Rückweg-Markierung eine `update.json` schreibt und den vorhandenen `rollbackUpdate` laufen lässt – derselbe erprobte Weg, auch nach Abbruch fortsetzbar. Der Katalog wird dabei nie gefragt (geht also auch nach Widerruf eines Herausgebers).

- **Supervisor `core/internal/supervisor`:**
  - `update.go`: Bei Erfolg Schnappschuss (`snapshot/volume.tar` bzw. `<name>_preupdate`) und `previous/` behalten und `modules/<id>/rollback.json` (`0600`) schreiben: `from`/`to`-Version und -Digest, `database`, `snapshot`, `snapshot_sha256`, `started_at` (Beginn des Updates), `expires_at` (= Erfolg + 7 Tage); erst danach `update.json` löschen. Keine Moduldaten, keine Geheimnisse.
  - Aufräumen (`removeOrphanSnapshot`/`snapshot.go`): Ein Schnappschuss mit gültiger, nicht abgelaufener `rollback.json` ist nicht verwaist. Abgelaufen → Schnappschuss und `rollback.json` löschen; bei `backup create` (auch `--all`, also nächtlich), Start von `serve`, nächstem `update`, `remove`.
  - Rückbau: Lock; installierte Version = `to` der Markierung und `previous/state.json` hat Version/Digest = `from` (sonst `no_rollback`); dann `update.json` aus der Markierung schreiben (gleiche Felder, `phase` leer), `rollback.json` löschen, `rollbackUpdate(...)`. Fehlendes altes Image zieht Compose über `<image>@<digest>` aus `previous/compose.json`.
  - `GET /v1/modules`: neues Feld `rollback` je Modul, `null` oder `{"kind": "interrupted"|"completed", "version": "<alte Version>", "with_data": bool, "since": "<started_at>", "until": "<expires_at>|\"\""}`. `interrupted` nur bei `update.json` ohne `phase`; bei `restore_pending` `null`.
  - `GET /v1/modules/{id}/previous`: `{"manifest": {…}}` = Bytes von `previous/module.json`, nur wenn `rollback` nicht `null` ist, sonst `404 no_rollback`. (Nicht `/v1/publishers`, `/v1/catalogs/{p}` – die gehören community-store-cfb5.)
  - `POST /v1/jobs` Aktion `rollback`: `{"action": "rollback", "module": "<id>", "version": "<alte Version>"}`, sonst nichts. `interrupted` → wie `update <id> --rollback` (ohne `--abandon-snapshot`), `completed` → Rückbau. Neue Codes: `no_rollback` (nichts zurückzunehmen, abgelaufen, `restore_pending`), `rollback_differs` (`version` ≠ Markierung, `409` sofort bzw. unter dem Lock). Laufzeit wie `update` (60 min).
  - CLI: `update <id> --rollback` nimmt auch ein abgeschlossenes Update innerhalb der Frist zurück, dann nur mit `--yes` (ohne: Exit-Code 2 mit Beschreibung des Datenverlusts).
- **Kern `core/internal/modules`, `core/cmd/vos-core`:** `rollback` aus `/v1/modules` prüfen (Kalenderversion, Zeiten RFC 3339, `kind` aus fester Liste) und in `GET /api/v1/modules` durchreichen. `POST /api/v1/modules/{id}/rollback`, Body streng `{"version": "…"}`: holt `/v1/modules/{id}/previous`, prüft Manifest (`manifest.Parse`, gleiche `id`, Version = Body), legt eine Zeile in `module_update_consents` an (Version = alte, `from_version` = installierte, Manifest-Bytes, leere Zustimmung, `erase_since` = `since` bei `with_data`), startet den Auftrag. Der vorhandene Abgleich (`settleUpdates`) übernimmt bei Erfolg das alte Manifest für den OIDC-Client und lädt neu; eine ältere offene Update-Zeile des Moduls wird dabei ersetzt.
- **Migration 0055** `module_update_consents.erase_since` (TEXT, NULL). Bei Erfolg mit `erase_since`: Löschungen `member.erase`/`account.delete` aus dem Prüfprotokoll ab dieser Sekunde (eingeschlossen) per `erasure.QueueReplaysTx` (Ziel `module/<id>`) einreihen und sofort abarbeiten wie beim Start (`erase_now.go`), nicht erst beim nächsten Start.
- **Oberfläche `web/app/src/components/module-detail.tsx`, `web/app/src/lib/modules.ts`, Locales de/en:** Abschnitt „Vorige Version“ (siehe Bedienung). Hilfe `docs/hilfe/de|en/module.md`, Abschnitt „Zurück auf die vorige Version“.
- **Doku:** `docs/supervisor.md` (Update, Schnappschuss, Rückbau), `docs/supervisor-schnittstelle.md` (Feld, Endpunkt, Aktion, Codes, Kern-Endpunkt, Prüfprotokoll), `docs/backup.md` und `docs/datenschutz/backup.md` (Schnappschuss bis 7 Tage statt „sofort“).

## Nicht im Umfang
- Wiederherstellen des verschlüsselten Backups im Browser („Restore ausstehend“, braucht die Identität), `--abandon-snapshot` über den Socket.
- Zurück über mehr als eine Version; frei wählbare Versionen; Rückbau eines Kern-Updates.
- Frist einstellbar machen oder den Rückweg vorzeitig verwerfen.
- Andere Löschungen als Mitglieder/Konten nachholen (wie beim Restore).

## Akzeptanzkriterien
1. Nach erfolgreichem `update` eines `sqlite`- und eines `postgres`-Moduls liegen Schnappschuss, `previous/` und `rollback.json` (`0600`, ohne Moduldaten/Geheimnisse) vor; ein Modul ohne Datenbank hat `rollback.json` mit leerem `snapshot` (Test mit Fake-Docker).
2. Ist `expires_at` überschritten, löschen `backup create`, `backup create --all`, `serve`-Start, das nächste `update` und `remove` Schnappschuss und `rollback.json`; vorher lassen sie beides stehen (tabellengetriebener Test).
3. `GET /v1/modules` liefert `rollback` für `completed`, `interrupted` und `null` (keine Markierung, abgelaufen, `restore_pending`); `GET /v1/modules/{id}/previous` liefert genau die Bytes von `previous/module.json` bzw. `404 no_rollback`.
4. Auftrag `rollback` auf ein `completed`-Modul mit Datenbank: alte Version läuft mit Digest aus `previous/state.json`, Daten wie vor dem Update (Test: Wert nach dem Update geschrieben ist danach weg), Schnappschuss und Markierungen gelöscht, `state: succeeded`. Ohne Datenbank: alte Version läuft.
5. Auftrag `rollback` auf ein `interrupted`-Modul verhält sich wie `update <id> --rollback` (gleiche Ergebnisse inkl. „Restore ausstehend“ beim Rückfall).
6. Der Kern kann keine Version erzwingen: falsche `version` → `409 rollback_differs`, ohne Markierung → `no_rollback`, unbekannte Felder → `400`; der Rückbau liest nie den Katalog und klappt auch für ein Modul eines Dritten, dessen Zeile aus `/etc/vereinos/allowed_signers` entfernt wurde (Test).
7. Wird der Rückbau nach dem Schreiben von `update.json` hart abgebrochen, zeigt `/v1/modules` `interrupted`, und ein zweiter Auftrag `rollback` (bzw. `update <id> --rollback`) bringt das Modul auf die alte Version.
8. CLI: `update <id> --rollback` auf ein abgeschlossenes Update ohne `--yes` → Exit-Code 2 mit Text zum Datenverlust, nichts geändert; mit `--yes` wie AK 4.
9. `POST /api/v1/modules/{id}/rollback`: ohne `core.modules.manage` `403`, ohne frische Bestätigung `403 reauth_required`; Prüfprotokoll `module.rollback_requested` (Details `via`, `version`, `kind`, `with_data`) vor dem Supervisor-Aufruf, dann `module.job_started`/`module.job_finished`; ein ungültiges `previous`-Manifest → `503 supervisor_unavailable`, kein Auftrag.
10. Nach erfolgreichem Rückbau hat der OIDC-Client wieder das alte Manifest (Rechte, Name, Version) über `settleUpdates`; bei `with_data` werden die seit `since` gelöschten Mitglieder/Konten sofort erneut eingereiht (`erasure.replay_queued`, Ziel `module/<id>`), bei Fehlschlag des Auftrags nichts davon (Wiring-Test).
11. Modulseite: bei `completed` Knopf „Auf <Version> zurücksetzen“ mit „möglich bis <Datum>“; Dialog nennt bei `with_data` „Alles, was seit <Datum, Uhrzeit> in diesem Modul eingetragen oder geändert wurde, geht verloren“; bei `interrupted` Knopf „Update zurücknehmen“; bei `restore_pending` nur Erklärung + Hilfe-Link. Sperren bei laufendem Auftrag wie bei den anderen Knöpfen (vitest).
12. `./scripts/check` grün; `./scripts/browsercheck --core` ohne neue Befunde für die Modulseite mit offenem Dialog (360 px/Desktop, hell/dunkel, axe).

## Sicherheit & Datenschutz
- Version und Digest kommen nur aus Dateien des Supervisors (`rollback.json`, `previous/`), die vorher beim geprüften Update entstanden; `version` im Auftrag bindet nur (wie bei `transport`). Ein übernommener Kern kann höchstens innerhalb von 7 Tagen auf die zuvor installierte Version zurück – das darf die Administration ohnehin; neue Rechte entstehen dabei nie (alte Version hatte sie schon mit Zustimmung).
- Der Schnappschuss ist eine Klartext-Kopie und lebt jetzt bis zu 7 Tage statt Minuten: gleiche Vertrauensgrenze wie bisher (`0700`/`0600`, `<name>_preupdate` ohne `CONNECT` für die Modulrolle), nie im Backup-Ziel, nie über den Socket; doppelter Speicher für die Frist – im Verarbeitungsverzeichnis (`docs/datenschutz/backup.md`) mit Zweck „Rückbau eines Updates“ und Löschfrist 7 Tage nachtragen.
- Ein Rückbau mit Daten bringt Gelöschtes zurück; Mitglieder- und Kontolöschungen holt der Kern sofort nach (AK 10), andere Löschungen nennt der Dialog.
- Logs: nur Modul-ID, Versionen, Digests, Art des Schnappschusses, Code; keine Pfade über den Socket, keine Inhalte.
- Modulgrenzen unverändert: Module sehen weder Markierung noch Schnappschuss.

## Bedienung
- Abschnitt „Vorige Version“ auf der Modulseite, nur wenn `rollback` gesetzt ist; Texte über i18n (de, en), Material-3-Tokens.
- Dialog (Bestätigung, kein mehrstufiger Assistent) mit „Zurücksetzen“ und „Jetzt nicht“; danach frische Bestätigung (Passkey) wie bei Entfernen. Kein Fachwort („Schnappschuss“, „Digest“), stattdessen „Stand von vor dem Update am …“.
- Nach dem Auftrag: Erfolg „<Modul> läuft wieder in Version <X>.“, bei `with_data` zusätzlich „Gelöschte Mitglieder und Konten werden erneut gelöscht.“; Fehler mit Code-Text und Hilfe-Link, nie Serverbefehle.

## Vorbild
- Kern-Update-Rückweg (`docs/installation.md`, „Automatisch mit Rückweg“): Downgrade nur auf die geprüfte vorige Version, Kopie mit Prüfsumme, Löschungen nachholen (`erasure_replays`).
- Home Assistant: Add-on-Update mit Teil-Backup und „Wiederherstellen“ in der Oberfläche; YunoHost `app upgrade` mit Backup und Rückweg.

## Später
- Backup-Restore eines Moduls im Browser (Identität einfügen) für „Restore ausstehend“ und nach Ablauf der Frist.
- Frist je Verein einstellbar, Rückweg vorzeitig verwerfen (Speicher freigeben), Speicherbedarf vor dem Update anzeigen.
- Rechtevergleich neu → alt im Rückbau-Dialog.
