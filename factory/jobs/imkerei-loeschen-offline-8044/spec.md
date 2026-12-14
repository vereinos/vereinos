# Imkerei 2g-ii-c-ii-b-iii: Durchsicht ohne Netz löschen

## Ziel
Am Stand ohne Netz sieht die Imkerin ihre letzten Durchsichten und kann sie bearbeiten. Eine doppelt oder versehentlich erfasste Durchsicht kann sie aber erst später mit Netz löschen, und dann hat sie es oft vergessen. Nach diesem Job löscht sie eine Durchsicht auch ohne Netz: Eine noch nicht gesendete eigene Durchsicht verschwindet sofort aus der Warteschlange. Eine bestehende Durchsicht wartet als `inspection.delete` und ist bis dahin als „wird gelöscht“ markiert. Hat jemand die Durchsicht inzwischen geändert oder gelöscht, landet das als Konflikt in `/queue`, und es wird nichts still verworfen.

## Umfang
Annahmen (bewusst festgelegt):
- **Löschen ist eine Korrektur** (README „Sperre“): Es sperrt nichts. `revertFrames` geht wie mit Netz über das vorhandene Kästchen mit in den Befehl.
- **Durchsichten mit Behandlung (`TREATMENT`) lassen sich ohne Netz nicht löschen.** Das folgt der Linie von 2d-i (Behandlungen ändern nur mit Netz), weil Löschen das Bestandsbuch korrigiert und den Verbrauch mitnimmt. Der Knopf ist dann aus und nennt den Grund. Kommt anderswo eine Behandlung dazu, ändert sich `updated_at` (`touchInspection`), und `ifUpdatedAt` macht daraus einen Konflikt.
- **Was ohne Netz löschbar ist:** abgeschlossene Durchsichten aus `insp:` (mit `updatedAt`) und eigene wartende `inspection.create` (Formular oder Runde). Nicht löschbar sind Durchsichten mit Einträgen `batch.inspect` oder `plan.record` und Durchsichten, deren Eintrag gerade gesendet wird oder abgelehnt ist. In diesen Fällen ist der Knopf aus und nennt den Grund bzw. verweist auf `/queue`.
- **Wiederholung:** Der Server merkt sich je Löschung mit Befehlskennung einen Grabstein (Migration **0012**). So wird eine Wiederholung „bereits gelöscht und eigener Befehl“ als `200` erkannt, und eine fremde Löschung bleibt ein `404`.

Backend (`modules/imkerei`):
- `internal/store/migrations/0012_inspection_deletions.sql`: Tabelle `inspection_deletions(inspection_id TEXT PRIMARY KEY, command_id TEXT NOT NULL, apiary_id TEXT NOT NULL REFERENCES apiaries(id) ON DELETE CASCADE, deleted_at TEXT NOT NULL)`. Sie enthält kein Subject und keinen Inhalt.
- `store.DeleteInspection` bekommt Optionen `{RevertFrames bool; IfUpdatedAt *time.Time; CommandID string}`. Die Reihenfolge:
  1. Zugriff prüfen (`getInspection`, `RoleEditor`), wie bisher.
  2. Fehlt die Durchsicht und gibt es `CommandID`: Gibt es einen Grabstein mit derselben `inspection_id` und `command_id` und hat der Actor jetzt mindestens `EDITOR` am Stand `apiary_id`, ist das Ergebnis Erfolg (Wiederholung). Sonst `ErrNotFound`.
  3. Weicht `IfUpdatedAt` von `updated_at` ab, ist das Ergebnis `ErrChanged`.
  4. Löschen wie bisher, mit `CommandID` in derselben Transaktion den Grabstein schreiben.
- Grabsteine älter als 30 Tage (Einträge leben höchstens 14 Tage) löscht der vorhandene stündliche Lauf in `cmd/imkerei` mit, beim Start und stündlich.
- `internal/api/inspections.go` `deleteInspection`: liest die Query `ifUpdatedAt` (ISO 8601, sonst `400`) und `commandId` (Format wie andere Client-Kennungen, sonst `400`). `ErrChanged` ergibt `409`. Ohne die beiden Parameter bleibt alles wie heute, auch die Antwort `200` mit dem Text von Stockkarte. Eine Wiederholung antwortet genauso.
- `/vos/records`: neue Datenart „Grabsteine gelöschter Durchsichten“ (Zweck: doppeltes Senden ohne Netz erkennen, Frist 30 Tage, mit dem Stand bzw. `/vos/erase`). Kein Export nötig, weil kein Personenbezug über den Stand hinaus besteht. Das steht im README.

Oberfläche (`web/imkerei`):
- `lib/save.ts`: neue `SaveKind` `inspection.delete`, `DELETE /api/inspections/{id}?revertFrames=…&ifUpdatedAt=…&commandId=<Befehl-id>` über `URLSearchParams`. Die Gruppe ist `edit:<id>`, das Label nennt Volk und Stand.
- `lib/queue.ts` `queueDelete(inspectionId, …)` unter `withSyncLock`:
  - Wartendes `inspection.create`: Der Eintrag und alle wartenden `inspection.update` derselben Kennung (aus der Runde) werden verworfen. Ergebnis `'discarded'`, kein Request.
  - Wartende Änderung (`edit:<id>`): Sie wird verworfen, danach wird `inspection.delete` mit dem `updatedAt` aus `insp:` (der Basis der Änderung) gereiht. Ergebnis `'queued'`.
  - `sending`/`conflict`: Ergebnis `'blocked'`, es wird nichts geändert.
- `pages/inspection-detail.tsx`: „Löschen“ auch ohne Netz und für `unsent`, im selben Bestätigungsdialog. Ein zusätzlicher Satz nennt eine verworfene wartende Änderung. Ohne Netz oder bei Status `0` geht der Befehl in die Warteschlange. Mit Netz sendet die Seite direkt mit `ifUpdatedAt` und `commandId`; ein `409` lautet „Das ging nicht, weil sich gerade etwas geändert hat …“ (vorhandener Text).
  - Nach `'discarded'` geht es mit `replace` zum Volk: „Durchsicht verworfen – sie war noch nicht übertragen.“
  - Nach `'queued'` zeigt die Seite die Durchsicht mit „Wird gelöscht, sobald Netz da ist.“ und dem Knopf „Nicht löschen“ (verwirft den wartenden Eintrag, nur im Zustand `waiting`). Bearbeiten und Löschen sind dann aus.
- `lib/insp-local.ts`: `localInspection(s)` setzen `deleting` (bzw. `conflict`) bei einem `inspection.delete`. `api/hooks.ts` legt die Marke auch mit Netz über die Liste und das Detail vom Server (wie `editState`).
- `pages/hive-detail.tsx`: In „Durchsichten“ bzw. „Letzte Durchsichten“ tragen solche Durchsichten die Text-Marke „wird gelöscht“ bzw. „Konflikt“ (Link `/queue`).
- Abgleich (`lib/sync.ts`): `200` entfernt die Durchsicht aus `insp:` und macht die Abfragen ungültig wie `useDeleteInspection`.
- `pages/queue.tsx`: Die Art heißt „Durchsicht löschen“.
  - `409`: „Die Durchsicht wurde inzwischen anderswo geändert“ mit zwei Wegen. „Server-Stand übernehmen“ verwirft den Eintrag und liest die Durchsicht neu. „Trotzdem löschen“ (nur mit Netz) liest die Durchsicht und fragt nach. Bei einer Durchsicht mit Behandlung kommt der Hinweis „nur über die Durchsicht-Seite“. Dann wird mit dem aktuellen `ifUpdatedAt` erneut gesendet.
  - `404`: „Die Durchsicht gibt es nicht mehr (inzwischen anderswo gelöscht)“, dazu Verwerfen.
- Dazu kommen i18n (de, en), README („Ohne Netz“, Tabelle `/queue`, Endpunkt-Tabelle, Datenarten) und `docs/browserpruefung.md`.

## Nicht im Umfang
- Löschen ohne Netz von Durchsichten mit Behandlung, von `batch.inspect` und von geplanten Durchsichten (`plan:`/`plan.record`).
- Aktionen und Schnellkontrollen ohne Netz löschen.
- Neue IndexedDB-Version, Kern-Migration, Verschlüsselung.
- `treatments.go`, `treatment-fields.tsx` (paralleler Job imkerei-mengen-exakt-3df3), Karte und Stand-Seite (imkerei-ortssuche-0ed8).

## Akzeptanzkriterien
1. Go, store tabellengetrieben: Löschen mit passendem `IfUpdatedAt` löscht und schreibt einen Grabstein. Ein abweichendes ergibt `ErrChanged`, und die Durchsicht bleibt. Eine Wiederholung mit derselben `CommandID` ist Erfolg. Eine andere `CommandID` und eine Löschung ohne Grabstein ergeben `ErrNotFound`. Wer am Stand nur `VIEWER` ist oder keinen Zugang hat, bekommt bei der Wiederholung `ErrNotFound` bzw. `ForbiddenError`, und zwar vor jeder Vorbedingung.
2. Go, api: `400` bei kaputtem `ifUpdatedAt`/`commandId`, `409` bei Abweichung, `200` bei Wiederholung. Ohne Parameter bleibt das Verhalten byte-gleich wie heute. Der Grabstein fällt mit dem Stand weg, und der Lauf löscht Grabsteine älter als 30 Tage. `/vos/records` nennt die Datenart. In den Logs stehen keine IDs.
3. vitest `queueDelete`: In den Fällen `'discarded'` (inklusive Update der Runde), `'queued'` (verwirft die wartende Änderung, `ifUpdatedAt` = Basis) und `'blocked'` passiert nichts außer dem Beschriebenen, alles unter `withSyncLock`.
4. vitest offline (`fake-indexeddb`): Detail → Löschen → Bestätigen. Danach liegt genau ein `inspection.delete` in der Warteschlange, Detail und Volk-Seite zeigen „wird gelöscht“, und „Nicht löschen“ entfernt den Eintrag. Bei einer Durchsicht mit `TREATMENT` ist der Knopf aus und nennt den Grund. Eine eigene wartende neue Durchsicht wird ohne Request verworfen.
5. vitest Abgleich und `/queue`: `200` entfernt den Eintrag und die Durchsicht aus `insp:`. `409` zeigt „Durchsicht löschen“ mit „Server-Stand übernehmen“ und „Trotzdem löschen“, `404` zeigt den Text „gibt es nicht mehr“. Spätere Einträge der Gruppe `edit:<id>` warten mit.
6. Browserprüfung `web/e2e/flows/imkerei/loeschen-offline.spec.ts`: ohne Netz eine bestehende Durchsicht löschen, die Marke ist sichtbar, mit Netz ist sie auf dem Server weg und der Chip leer. Zweiter Ablauf: ohne Netz löschen, die Durchsicht anderswo (API) ändern, mit Netz erscheint der Konflikt in `/queue`, „Server-Stand übernehmen“ behält die Durchsicht.
7. i18n-Tests (de, en), `no-fixed-colors`, `save-only.test.ts` und `./scripts/check` sind grün, ebenso die Browserprüfungen `bearbeiten-offline`, `volk-offline`, `offline` und `grundablauf`.

## Sicherheit & Datenschutz
- Rechte prüft der Server vor jeder Vorbedingung. Ein `404` verrät nichts über fremde Durchsichten: Die Wiederholung braucht den Grabstein mit der eigenen Befehlskennung **und** heute `EDITOR` am Stand. Ein Rechteentzug wird als Konflikt sichtbar und nicht als stiller Erfolg.
- Der Grabstein enthält nur Kennungen und eine Zeit, kein Subject und keinen Inhalt. Er wird nach 30 Tagen, mit dem Stand oder bei `/vos/erase` gelöscht. Damit ist er als Datenart dokumentiert.
- Auf dem Gerät kommt keine neue Datenart dazu: Der Befehl trägt nur Kennungen und Zeit. Es gelten die Fristen 14 Tage, `clearAll` beim Kontowechsel und `X-Imkerei-Account`.
- Es wird nichts still überschrieben: `ifUpdatedAt` schützt fremde Änderungen. Behandlungen (Bestandsbuch) werden nie ohne Netz gelöscht.
- Keine IDs oder Notizen in Logs oder Konsole. Modulgrenzen: nur `modules/imkerei`, `web/imkerei`, `web/e2e`, `docs/`.

## Bedienung
Es gibt keinen Assistenten, daher entfallen „Später“ und „Jetzt nicht“. Die Bestätigung ist ein `<dialog>` mit dem Fokus auf „Abbrechen“. Ansagen gehen über `role="status"`. Die Marken sind Text, nicht nur Farbe, und Ziele sind mindestens 48 px groß. Es gelten die Material-3-Tokens, alle Texte gehen über i18n (de, en).

## Vorbild
- Muster aus c-ii-a/b-i: `replaceOrAdd`, `replaceCreate`, „Meine Änderung anwenden“.
- Outbox mit Tombstones wie bei Sync-Protokollen (CouchDB `_deleted`, Home-Assistant-Registry „deleted_devices“): Ein gelöschter Datensatz bleibt kurz als Kennung bestehen, damit eine Wiederholung erkannt wird.

## Später
- Aktionen und Schnellkontrollen ohne Netz löschen (gleiches Muster, gleiche Tabelle verallgemeinern).
- Durchsichten mit Behandlung ohne Netz löschen, falls sich das im Betrieb als nötig zeigt.
- Wartende `batch.inspect` verwerfen bzw. löschen, mit Wirkung auf den lokalen Fortschritt.
