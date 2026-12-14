# Security-Review Runde 1
## Befunde
Keine.

## Ohne Befund geprüft
- `inspections.go` `inspectionPatch.change`: bei `ifOpen` auf nicht mehr geplanter Durchsicht gilt nur noch `store.SameInspection(was, *dst)` (Volk, Datum, ganztägig, Status, Wetter, Notizen, Werte, Beobachtungen, Aktionen) als Wiederholung, sonst `ErrNotPlanned` (409). Eine anderswo am selben Tag mit anderem Inhalt erledigte Durchsicht schluckt die Offline-Erfassung nicht mehr; Absagen wiederholt bleibt 200 (gleicher Inhalt).
- Rechte vor Vorbedingungen: `UpdateInspection` lädt per `getInspection(..., RoleEditor)` in der Transaktion, bevor `change` läuft. 409 erreicht also nur Berechtigte, fremdes Volk ergibt 404 vor 409 (Test `inspections_ifopen_record_test.go`). Wechselt der Patch das Volk, hängt die 409-Entscheidung nur an der eigenen Durchsicht; das Zielvolk prüft danach weiter `writableHive`/`ownersMatch`, es gibt kein Leck. Go-Tests von `modules/imkerei/internal/...` grün.
- `plan.record` (`save.ts`): PATCH mit `ifOpen: true` und `ifUpdatedAt` nur, wenn bekannt. `insp-local` lässt `updatedAt` weg, solange ein eigenes `plan.create`/`plan.reschedule` wartet. Das Restrisiko (nur `ifOpen`, Notiz-Änderung anderswo im selben Zeitfenster wird ersetzt) steht in der Spec und im README und ist vom Maintainer angenommen.
- `replaceOrAdd`: Bei einem wartenden `plan.record` derselben Durchsicht behält der Eintrag seine Vorbedingungen (`ifOpen`, `ifUpdatedAt`), die neue Eingabe kann sie weder entfernen noch verschieben. Ein abgelehnter Eintrag ergibt `'conflict'` und sperrt das Formular.
- Kontobindung:
  - `localInspection` setzt `recordable` nur bei `ownEntries()`.
  - Eigene wartende `plan.create` zählen nur bei `own`, `localInspections` filtert neue `inspection.create` weiter nach `own`.
  - `useQueuedCreate` („Neu erfassen“) nur bei `ownEntries` und ohne die Vorbedingungen.
  - Sendet die Warteschlange, gilt weiter `X-Imkerei-Account`/412. Bei fremden wartenden Einträgen sperrt `ForeignEntries` alle Routen.
- `keepPlans` nach dem Abgleich (`sync.ts` `plansKeepable`): nur mit Netz, gebundenem Konto gleich `meta.account`, `RIGHT_WRITE` und Rolle OWNER/EDITOR des Stands. `keepPlans` liest unter `readAs`/`keepAs`, `savePlans` schreibt nur unter `ownStore`. `followPlan` ändert nur vorhandene `plan:`-Schnappschüsse (`updateSnapshot` legt nichts an), und das nur nach einer vom Server angenommenen Änderung.
- `savePlans` speichert nur die erlaubten Felder `{id, hiveId, date, isAllDay, notes, updatedAt, extra}`, höchstens 100 und weiter keine Koordinaten, keinen Ort und keinen Verfasser. Die Notizen im Browser sind durch die Entscheidung 2026-11-03 (Variante A) freigegeben.
- `/vos/records` (`vos.go`): Der bestehende Eintrag `offline-queue` nennt in Zweck und Kategorien (de/en) die Planungsnotizen in wartenden Befehlen und in `plan:`, die Änderungszeit, `extra` und das Erfassen geplanter Durchsichten. Fristen gelten unverändert (14 Tage Befehl, 7 Tage Schnappschuss, `clearAll` beim Kontowechsel). Es gibt keinen zweiten Eintrag, `vos_test.go` ist angepasst.
- Logs und Fehlertexte: keine neuen `console`-/`slog`-Ausgaben. Die 409-Meldung ist ein fester Text ohne Notizen oder Kennungen, die `/queue`-Texte kommen über i18n.
- Eingaben: Die Validierung des Patches bleibt beim Server (`validInspection`, `ifUpdatedAt` ISO-8601), Pfad-IDs werden mit `encodeURIComponent` gebildet.
- Lieferkette: keine neue Abhängigkeit (kein `go.mod`/`package.json` geändert). Keine Migration, keine Änderung an Kern, Containern oder Headern.

Urteil: OK
