# Code-Review Runde 1
Prüfungen: ./scripts/check – nicht erneut ausgeführt (Builder meldet grün), Diff und Inhalte geprüft

## Befunde
1. [niedrig] `web/app/src/lib/api.ts:80` – Die Bedingung `data === null && !(nullable && parsed)` ist korrekt, aber etwas verschachtelt; ein Kommentar erklärt sie bereits über der Funktion (Docstring von `apiGetOrNull`). Kein Handlungsbedarf, nur zur Kenntnis: Verhalten für `res.status === 204` bleibt unverändert (früher Return `null`), unabhängig von `nullable` – das ist konsistent mit dem bestehenden Vertrag.
2. [niedrig] `factory/backlog.md` – Laut `build.md` Punkt 7 sollten beide Backlog-Punkte als erledigt markiert werden; der Builder hat das laut Hinweis „auf Anweisung des Orchestrators“ nicht getan. Das ist dokumentiert, aber falls das keine echte Anweisung des Orchestrators war, bitte in einer Folgerunde nachholen.

## Würdigung der Abweichung `apiGetOrNull`
Die in `build.md` begründete Abweichung ist nachvollziehbar und sauber umgesetzt: `apiCall` bleibt unverändert (lehnt JSON-`null` weiter als `invalid_response` ab, Risiko ungeprüfter Casts in `erasures.ts`/`accounts.ts` entfällt), `apiGetOrNull` ist eine schmale neue Funktion nur für GET, die `null` ausschließlich dann zulässt, wenn das JSON tatsächlich als `null` geparst wurde (`parsed`-Flag), nicht bei kaputtem JSON. Tests in `api.test.ts` decken genau das ab (null, Nicht-JSON, Fehlercode, sowie dass `apiCall` weiterhin ablehnt). `data-export.ts` nutzt die neue Funktion und behält den 404-Zweig für ältere Kerne. Das ist minimal-invasiv und stimmt mit den Akzeptanzkriterien (3) überein.

## Abdeckung der Akzeptanzkriterien
1. Kern-Tests (`http_test.go`): `wantNull` für `GET` ohne Auftrag (eigene und Mitglieds-Auskunft), `GET …/members/unknown` bleibt `404`. ✓
2. Laufender Auftrag weiterhin Status-Objekt, `DELETE` ohne Auftrag weiter `404` (unverändert, nicht im Diff berührt). ✓
3. `api.test.ts` und `my-data.test.tsx`: `getExport` liefert `null` für `200 null` und `404`; leerer Zustand mit Button in beiden Fällen getestet. ✓
4. `web/e2e/allow.ts` → `[]`; `allow.test.ts` prüft das und den neuen Fall, dass der 404-Befund nicht mehr ausgenommen ist. ✓
5. Neuer Ablauf `verarbeitungsverzeichnis.spec.ts` nach Vorgabe (h1, Region Kern mit Listeneintrag, Region TOM, `vos.check`, kein Klick auf Drucken/Herunterladen); laut Build-Bericht 28/28 grün inkl. 4 Projekte. `report.test.ts` deckt leere `allowed`-Liste und Fehlen von „Ausgenommen“ ab. ✓
6. `docs/browserpruefung.md` und `docs/datenschutz/auskunft.md` aktualisiert wie gefordert. ✓

## Einfachheit, Stabilität, Ressourcen, Konventionen
Keine unnötigen Abstraktionen; Änderung im Kern ist minimal (ein neuer `errors.Is`-Zweig, kommentiert). Keine neuen Abhängigkeiten. Fehlerpfade (unbekanntes Mitglied, altes Kern-Verhalten) sind abgedeckt. Keine Polling-Schleifen oder unbegrenzte Ressourcen eingeführt. Sprache/Namen folgen den Konventionen (Englisch im Code, Deutsch in `docs/`).

Urteil: OK
