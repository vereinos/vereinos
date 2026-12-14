# Security-Review Runde 1
## Befunde
1. [niedrig] web/imkerei/src/pages/batch/batch-new.tsx:30 (und batch/batch-inspect.tsx:55) – `useKeepHives(id)` läuft vor der Prüfung `editHives`. Seit diesem Job lädt `useKeepHives` (api/hooks.ts, `keep(() => api.completedOfApiary(...))`) auch `insp:<apiaryId>` mit Notizen. Ruft eine Person mit Rolle VIEWER `/apiaries/<id>/batch/new` direkt auf, landen die letzten Durchsichten samt Notizen trotzdem im Browser. Die Spezifikation sagt dagegen „nur bei `editHives`“. Der Server liefert diese Daten Lesenden ohnehin, und der Weg führt nur über eine direkt eingegebene URL. Deshalb ist das Risiko gering. → Die Rolle in `useKeepHives` selbst prüfen: einen Parameter `role` übergeben oder `undefined` reichen, solange `apiary.data` fehlt oder `editHives(role)` falsch ist, wie schon in apiary-detail.tsx:131.
2. [niedrig] modules/imkerei/internal/api/vos.go:815 – In `/vos/records` steht „die eigenen Futtersorten“. An einem fremden Stand speichert `feed:<apiaryId>` aber die Futtersorten der Halterin oder des Halters (`api.feedTypes(apiaryId)`, ab EDITOR). Personenbezogen ist das kaum, denn es sind nur Bezeichnung, Form, Dichte und Zuckergehalt. Für Art. 30 sollte der Text trotzdem stimmen. → In de und en schreiben: „die Futtersorten, die am Stand nutzbar sind (eigene bzw. die der Halterin oder des Halters, auch archivierte)“.

## Ohne Befund geprüft
- **Rechte vor `ifUpdatedAt`:** `store.UpdateInspection` ruft zuerst `getInspection(..., RoleEditor)` auf, erst danach `change`. Wer keinen Zugang hat, bekommt 404, Lesende bekommen 403, beides vor 409 oder 200 (Test Zeilen 141–149). Dass eine ungültige Zeit schon vor der Rechteprüfung ein 400 ergibt, verrät nichts über die Daten. Die 200-Antwort ohne Schreiben geht nur an Personen mit Schreibrecht.
- **`ifUpdatedAt`:** `parseDate` mit RFC3339Nano und Jahresgrenzen. `null`, eine Zahl oder Text ergibt 400. Im `POST` lehnt das strenge Dekodieren das Feld ab. Die Kombination mit `ifOpen` ist sauber getrennt. Ein Wechsel auf ein anderes Volk prüft `writableHive` und `ownersMatch` weiterhin. Bei einem Konflikt wird nichts gespeichert, weil die Transaktion abbricht.
- **`SameInspection`:** vergleicht Volk, Datum, Felder, Status, Bewertung, Beobachtungen (ohne Reihenfolge) und Aktionen nach `sameAction`. Ein echter Unterschied kann so nicht als Wiederholung durchgehen und still verloren gehen.
- **Aktionen setzen `updated_at`:** `touchInspection` läuft in derselben Transaktion bei `UpdateAction` und `DeleteAction`, nach der Rechteprüfung über `getAction(..., RoleEditor)`, und die SQL ist parametrisiert. SPLIT kann keine Aktion einer Durchsicht sein (actions.go:168). `markOverdue` bleibt unberührt.
- **Schnappschüsse `insp:`/`feed:`:**
  - Geschrieben wird nur unter `ownStore` und über `keepAs` mit `X-Imkerei-Account`, in `refreshRounds` nur für Stände mit OWNER oder EDITOR.
  - Grenzen: 3 je Volk, nur `COMPLETED`, 90 Tage, höchstens 300 je Stand. `storedOnly` lässt `createdByUserName` der Durchsicht und der Aktionen weg, es gibt keine Koordinaten.
  - `saveApiaries` räumt `insp:`/`feed:` auf. `prune` löscht nach 7 Tagen, die Gruppe `edit:<id>` hält `insp:` nicht fest. `updateSnapshot` und `refreshInspection` lassen `at` unverändert, die Frist verlängert sich also nicht.
  - Beim Kontowechsel greift `clearAll` wie bisher.
- **„Meine Änderung anwenden“:** geht nur mit Netz, holt per `GET` den aktuellen Stand (mit Konto-Header) und nennt die Felder nur mit Namen, ohne Werte. `sendOver` setzt `ifUpdatedAt` auf den gelesenen Stand. Ändert jemand die Durchsicht dazwischen erneut, gibt es wieder 409 und kein stilles Überschreiben. „Erneut senden“ schickt die alte Basis und ergibt 409.
- **Ersetzen in der Warteschlange:** `replaceOrAdd` läuft unter `withSyncLock`, ein Eintrag im Konflikt sperrt. `queued` prüft `queueable`, die Sperre für fremde Konten (2g-ii-e) bleibt.
- **`followUpdate` ohne `ownStore`:** Die Funktion ändert nur Einträge, die schon im eigenen `insp:` liegen, und legt keine neuen an. Nach `clearAll` bleibt sie also ohne Wirkung.
- **`/vos/records` `offline-queue`:** Zweck, Kategorien (Notizen, ohne Verfasser) und Frist sind angepasst, vos_test.go ist ergänzt.
- **Logs und Konsole:** Der Diff bringt kein neues `console`, `slog` oder `log`. Fehlertexte nennen Felder, keine Werte.
- **Lieferkette:** keine neuen Abhängigkeiten (Go und npm).
- **Modulgrenzen:** Geändert ist nur `modules/imkerei`, `web/imkerei`, `web/e2e` und die Doku. Es gibt keinen Zugriff auf Kern, Docker oder Host.
- **Härtung:** Das 409 kommt im gemeinsamen Fehlerformat ohne Interna. Die Header und der Container sind unverändert.

Urteil: OK
