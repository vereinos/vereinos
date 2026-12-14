# Datenauskunft ohne 404 und Browserprüfung des Verarbeitungsverzeichnisses

## Ziel
`GET /api/v1/data-export` (und `/members/{id}`) antwortet mit `404`, solange keine Auskunft angefordert ist. Chromium meldet das auf `/konto/meine-daten` und der Mitgliedsseite als Konsolenfehler, deshalb steht heute eine Ausnahme in `web/e2e/allow.ts`. Danach ist „keine Auskunft“ ein normaler Zustand (`200`), die Ausnahme fällt weg. Außerdem prüft `./scripts/browsercheck --core` jetzt auch `/verwaltung/verarbeitungsverzeichnis`.

## Umfang
1. **Kern, `core/internal/dataexport/http.go`:** Im Handler `status` (nur `GET Prefix` und `GET membersPrefix`) wird `ErrNotFound` aus `Manager.Get` zu `200` mit dem JSON-Body `null` (weiter mit `Cache-Control: no-store`). Ein unbekanntes Mitglied (`ErrNotFound` aus `Directory.OfMember` in `member()`) bleibt `404 not_found`, denn das passiert vor `status`. `DELETE`, `…/download` und `…/download/check` bleiben unverändert (`404`, wenn nichts da ist). Annahme: `null` statt eines Objekts `{"status":"none"}`, weil der Client schon `DataExport | null` liefert.
2. **Tests, `core/internal/dataexport/http_test.go`:** Die Erwartungen in Zeile 97, 101 und 110 ändern sich auf `200` mit Body `null`. Neuer Fall: ein unbekanntes Mitglied bleibt `404`.
3. **Oberfläche, `web/app/src/lib/data-export.ts`:** `getExport` gibt bei der Antwort `null` direkt `null` zurück. Den Zweig für `404 not_found` behalten wir für ältere Kerne während eines Updates. Die Tests in `web/app/src/pages/my-data.test.tsx` simulieren „keine Auskunft“ künftig mit `200 null`. Ein Test behält `404` und deckt so den alten Kern ab.
4. **Browserprüfung:** Den Eintrag aus `web/e2e/allow.ts` entfernen, die Liste bleibt leer (`[]`). In `web/e2e/src/allow.test.ts` erwartet der erste Test die leere Liste. Den Test „the entry for the access report …“ ersetzen: Derselbe 404-Befund wird jetzt nicht mehr ausgenommen. Prüfen, dass `report.md` und `report.json` mit leerer Liste funktionieren (`allowed: []`, kein „Ausgenommen“ bzw. 0).
5. **Neuer Ablauf `web/e2e/flows/core/verarbeitungsverzeichnis.spec.ts`** nach dem Muster von `rollen.spec.ts`: `page.goto('/verwaltung/verarbeitungsverzeichnis')`, Überschrift h1 `t('records.title')` sichtbar, Abschnitt `t('records.core')` mit mindestens einem Eintrag sichtbar, Abschnitt TOM (`t('records.toms.title')`) sichtbar, danach `vos.check('Verarbeitungsverzeichnis')`. Der Ablauf nutzt die Anmeldung als Admin aus `setup.ts`. Die Buttons zum Drucken und Herunterladen werden nicht geklickt.
6. **Doku:**
   - `docs/browserpruefung.md`, Abschnitt „Bekannte Befunde und `allow.ts`“: Den Absatz „Eingetragen ist heute …“ und den Punkt zur Datenauskunft ersetzen durch „Derzeit ist kein Befund eingetragen.“ Den Ablauf in der Liste der Kern-Abläufe nachtragen, falls es dort eine gibt.
   - `docs/datenschutz/auskunft.md` Zeile 77: `200` mit Status oder `null` ohne eigenen Auftrag. Zeile 80 bleibt: Ein unbekanntes Mitglied gibt weiter `404`.
7. **`factory/backlog.md`:** Beide Punkte als erledigt markieren.

## Nicht im Umfang
- Andere 4xx-Antworten oder andere Endpunkte der Datenauskunft (`DELETE`, `download`, `check`)
- Änderungen an der Seite des Verarbeitungsverzeichnisses selbst. Findet der neue Ablauf dort einen echten Befund, wird er gemeldet (Backlog), aber nicht in `allow.ts` eingetragen.
- Keine Migration

## Akzeptanzkriterien
1. `go test ./core/internal/dataexport/...`: Ohne Auftrag liefert `GET /api/v1/data-export` `200` mit Body `null`. Dasselbe gilt für `GET …/members/{id}` bei einem bekannten Mitglied und für Anna, wenn ein Admin ihren Auftrag gestartet hat. `GET …/members/unknown` bleibt `404 not_found`.
2. Mit laufendem Auftrag liefert `GET` weiter `200` mit dem Status-Objekt wie bisher. `DELETE` ohne Auftrag bleibt `404`.
3. `pnpm test` (vitest): `getExport` gibt `null` zurück, sowohl für `200 null` als auch für `404 not_found`. Die Seite „Meine Daten“ zeigt in beiden Fällen den leeren Zustand mit dem Button zum Anfordern.
4. `web/e2e/allow.ts` exportiert `[]`. `allow.test.ts` prüft genau das und ist grün (`./scripts/check`).
5. `./scripts/browsercheck --core` endet mit Exit `0`. Der Bericht enthält keine ausgenommenen Befunde und führt den Ablauf „Verarbeitungsverzeichnis“ in allen 4 Projekten als `grün`. `/konto/meine-daten` und die Mitgliedsseite haben keinen Konsolenbefund.
6. `docs/browserpruefung.md` nennt keinen bekannten Befund mehr. `docs/datenschutz/auskunft.md` beschreibt `200 null`.

## Sicherheit & Datenschutz
- Die Rechte bleiben gleich: Die eigene Auskunft braucht eine Sitzung, die Variante für Mitglieder braucht `core.privacy.manage`. `200 null` verrät nicht mehr als bisher `404`. Fremde Aufträge sind weiterhin nicht sichtbar, die Antwort ist dann ebenfalls `null`.
- Ein unbekanntes Mitglied gibt weiter `404`. So lässt sich auch nicht unterscheiden, ob eine ID existiert, wenn man das Recht nicht hat: Dann kommt vorher `403`.
- Der Ablauf zum Verarbeitungsverzeichnis läuft nur gegen die Testdaten des Setups. Es entstehen keine neuen personenbezogenen Daten und keine Logs mit solchen Daten.

## Später
- Prüfen, ob andere Kern-Endpunkte einen leeren Zustand mit `404` melden (gezielt mit `./scripts/browsercheck --core` suchen).
