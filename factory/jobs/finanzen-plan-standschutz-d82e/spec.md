# Finanzen: Stand-Schutz beim Speichern der Planpositionen

## Ziel
Bearbeiten zwei Personen (oder zwei Fenster) denselben Entwurf des Haushaltsplans, überschreibt heute der letzte `PUT /api/budgets/{id}/lines` still die Änderung des anderen. Danach sendet jede Änderung den `lines_sha256` des Stands mit, auf dem sie beruht. Weicht der gespeicherte Stand davon ab, lehnt der Server mit `409 budget_changed` ab, die Seite lädt neu und erklärt, dass die eigene Änderung nicht gespeichert ist.

## Umfang
- **Vertrag (nur diese Route):** Body `{"lines": [...], "lines_sha256": "<hex>"}`. Feldname, Hash und Fehlercode wie bei `POST …/adopt`. Fehlt `lines_sha256` oder ist es `null`, folgt `400 invalid`. Jeder andere Wert als der aktuelle Hash ergibt `409 budget_changed`, auch ein falsch geformter (wie bei adopt, also ohne eigene Formatprüfung). Leerer Entwurf: Der Hash ist `linesDigest([])` = SHA-256 von `[]`, wie ihn `GET /api/budgets/{id}` schon liefert.
- **Reihenfolge der Fehler:** zuerst `400 invalid` (Form inkl. fehlendem Hash), dann `404 not_found`, dann `409 budget_adopted`, dann `409 budget_changed`, dann `422 unknown_category`/`direction_mismatch`.
- `modules/finanzen/internal/store/budgets.go`: `SetBudgetLines` bekommt den erwarteten Hash, zum Beispiel als Parameter `seen string`. Er wird im bestehenden `inTx` direkt nach `draftBudget` mit `d.LinesSHA256` verglichen (`ErrBudgetChanged`), noch vor DELETE/INSERT. Weil `_txlock=immediate` gilt, laufen Prüfung und Schreiben atomar. Bei einer Abweichung ändert sich nichts und es wird kein Prüfprotokoll-Eintrag geschrieben. Den Doc-Kommentar (Errors) ergänzen.
- `modules/finanzen/internal/api/budgets.go`: `budgetLinesInput` bekommt `LinesSHA256 *string` (`json:"lines_sha256"`). Ohne den Wert folgt `ErrInvalid`. `ErrBudgetChanged` → 409 ist in `server.go` schon abgebildet.
- **Oberfläche** `web/finanzen/src/lib/api.ts`: `putBudgetLines(bid, lines, linesSha256)` sendet `lines_sha256`. Der Fake-Server `web/finanzen/src/test/fake-server.ts` prüft das Feld wie der echte Server (400 ohne, 409 bei Abweichung).
- `web/finanzen/src/pages/budget.tsx`: `save` sendet den `lines_sha256` genau der Version `b`, aus deren `b.lines` `changedLines` die Liste gebaut hat, also Hash und Basis aus demselben Datenstand. Hat die Seite zwischendurch neu geladen (Fokus), beruht die Änderung schon auf dem neuen Stand und geht durch. Das ist gewollt: Dann geht nichts verloren. Bei 409 bleibt es beim bestehenden Weg über `run`: Dialog schließen, Liste und Version neu laden, Fehler auf der Seite. Neu ist der Kontext `budgetLines` mit eigenem Text, ergänzt in `BY_CONTEXT` in `lib/errors.ts` und als `error.code.budget_changed_budgetLines` in `locales/de.json`/`en.json`.
- **Doku:** `docs/finanzen-verfahren.md` Abschnitt 14 (Text zu `PUT …/lines` und Oberfläche, Routentabelle unverändert bis auf den Hinweis „mit `lines_sha256`“) und Änderungsverzeichnis mit Vermerk „Vertragsänderung an `PUT /api/budgets/{id}/lines`“. Außerdem `modules/finanzen/README.md` (Zeile zu `PUT …/lines` mit Pflichtfeld und `409 budget_changed`, Oberflächen-Absatz). Modulversion: die nächste freie `2026.11.N` in `module.json`.
- Annahme: Die Änderung bleibt eng auf diese Stellen begrenzt, weil `finanzen-plan-folgejahr-cc7e` parallel in denselben Dateien arbeitet. Es gibt kein Umbenennen und kein Umsortieren.

## Nicht im Umfang
- Keine Migration, keine neuen Rechte, keine Änderung an anderen Routen (adopt, create, discard).
- Kein Zusammenführen von Änderungen (Merge) und kein Offenhalten des Dialogs mit der Eingabe nach einem 409.
- Keine Änderung der Hilfe `docs/hilfe/{de,en}/finanzen-haushalt.md`, weil die Seite mit 60 Zeilen am Limit ist. Der Hinweis auf der Seite erklärt sich selbst.
- Kein `If-Match`/ETag-Header, sondern ein Body-Feld wie bei adopt.

## Akzeptanzkriterien
1. `PUT …/lines` ohne `lines_sha256` (fehlt oder `null`) antwortet `400 invalid`, und die Positionen bleiben unverändert. Go-Test tabellengetrieben in `internal/api/budgets_test.go`.
2. Weicht `lines_sha256` vom gespeicherten Stand ab, antwortet der Server `409 budget_changed`. Positionen, `lines_sha256` und Prüfprotokoll bleiben unverändert, auch wenn die gesendeten Positionen zusätzlich eine unbekannte Kategorie enthalten. Ein passender Hash ergibt `200` mit dem neuen `lines_sha256`. Tabellengetriebener Go-Test im Store und in der API.
3. Ein frisch angelegter leerer Entwurf nimmt Positionen mit dem Hash aus `GET /api/budgets/{id}` an (SHA-256 von `[]`). Die Konstante wird im Test fest geprüft.
4. Wettlauf: Zwei Schreiber senden gleichzeitig verschiedene Positionen mit demselben geladenen Hash. Genau einer bekommt `200`, der andere `409 budget_changed`. Der gespeicherte Stand ist vollständig der des Gewinners, und es gibt genau einen `LINES_SET`-Eintrag. Go-Test mit Goroutinen gegen den Store auf der echten SQLite-Datei; er läuft stabil mit `-count=20`.
5. Die Oberfläche sendet bei Hinzufügen, Ändern und Entfernen den `lines_sha256` der Version, aus der die Liste gebaut wurde. vitest prüft den Body am Fake-Server.
6. Bei 409 aus einem Positionsdialog schließt der Dialog, die Seite lädt Liste und Version neu und zeigt `error.code.budget_changed_budgetLines` (de und en vorhanden, i18n-Test grün). Der Text sagt ausdrücklich, dass die eigene Änderung nicht gespeichert wurde. vitest mit Fake-Server, der zwischen Laden und Speichern den Stand ändert.
7. E2E-Schritt in `web/e2e/flows/finanzen/haushalt.spec.ts`: Bei geöffneter Seite ändert ein zweiter Zugriff (API oder zweite Seite) die Positionen. Danach speichert die erste Seite eine Position, sieht den Hinweis, zeigt den neuen Stand und speichert erneut erfolgreich. Das läuft innerhalb von `withLock('finanzen-budget')`.
8. Verfahrensdoku Abschnitt 14, Änderungsverzeichnis und README beschreiben Pflichtfeld, 400/409 und die Reihenfolge der Fehler. `./scripts/check` ist grün.

## Sicherheit & Datenschutz
- Es gibt keine neuen Rechte, die Route bleibt bei `finanzen.abschliessen`. Der Hash enthält nur Kategorie, Bereich, Richtung und Betrag, also keine personenbezogenen Daten. Er wird nicht geloggt und steht nicht im Prüfprotokoll.
- Ein abgelehnter Schreibversuch hinterlässt keine Spur in Daten oder Prüfprotokoll. Löschfristen bleiben unverändert, die Modulgrenzen sind nicht berührt.

## Bedienung
Kein neuer Assistent. Der Hinweis steht wie bei den anderen 409 auf der Seite (`ChangeError`) und ist nur über i18n (de + en) erreichbar.

## Vorbild
Das eigene Muster von `POST …/adopt` (`lines_sha256`, `409 budget_changed`, Neuladen mit Grund) und optimistisches Sperren wie bei hitobito/Rails (`lock_version`) bzw. HTTP `If-Match`. Übernommen wird nur das Prinzip „Stand mitsenden, bei Abweichung ablehnen“.

## Entscheidungen für den Maintainer
- **Wortlaut bei 409.** Der vorhandene Text `budget_changed` passt nicht, weil er vom Beschluss spricht. Vorschlag:
  - de: „Der Plan hat sich inzwischen geändert, etwa in einem anderen Fenster. Deine Änderung ist nicht gespeichert. Die Seite ist neu geladen – bitte prüfe die Positionen und trage die Änderung noch einmal ein.“
  - en: „The plan has changed in the meantime, say in another window. Your change has not been saved. The page is loaded anew – please check the lines and make the change again.“
- **Dialog bei 409:** Er schließt sich (bestehender Ablauf über `run`), und die Eingabe wird nicht übernommen, sondern im Hinweis erklärt. Ein Offenhalten mit vorbefüllter Eingabe wäre die Alternative für „Später“.

## Später
- Nach einem 409 den Positionsdialog mit der eigenen Eingabe auf dem neuen Stand wieder öffnen.
- In der Hilfe `finanzen-haushalt` einen Satz zu gleichzeitigem Bearbeiten ergänzen, sobald die Seite gekürzt ist.
