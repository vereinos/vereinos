# Code-Review Runde 2
Prüfungen: ./scripts/check – nicht ausgeführt (laut Auftrag); build.md Runde 2 nennt grünen Lauf, Protokoll in `.cache/check-r2.log`.

## Befunde
Keine Befunde mit hoch/mittel/niedrig.

Geprüfte Nacharbeit (`git -C WT diff 14bb206~1 14bb206`):
- `core/internal/supervisor/update.go`: `updateOptions.version` ist ein reiner Opt-in-Vergleich direkt nach dem Lesen des Katalogeintrags, vor dem Pin-/Pull-Pfad und vor jeder Änderung; bricht mit `withCode(CodeCatalogDiffers, …)` ab, keine Nebenwirkung. Die CLI `vos-supervisor update` (`cmd()` in `update.go`) baut `updateOptions` weiterhin nur aus den Flags, setzt `version` nirgends → `o.version == ""`, der neue Zweig greift nie, Verhalten unverändert. Korrekt.
- `core/internal/supervisor/transport.go:169`: `transport.update` übergibt jetzt `version: u.Version`, also die in `checkUpdatable` bereits geprüfte, freigegebene Version – passt zur Absicht (TOCTOU zwischen Vorprüfung und Update schließen).
- `core/internal/supervisor/transport_test.go` (`TestUpdateModuleCatalogChanged`): ruft `updateModule` direkt mit `version` ungleich der im Fake-Katalog hinterlegten Version auf und prüft `CodeCatalogDiffers`, keinen Docker-Aufruf (`e.d.seq`, `e.d.pulls` leer), unveränderte installierte Version und kein `previous/`-Verzeichnis. Das deckt den Code-Pfad vollständig und grenzrichtig ab (Abbruch vor jeder Aktion, nicht nur vor dem Pull).
- `core/internal/transport/http.go` (`ask`): Die 202-Antwort enthält jetzt nur `id`, `action`, `plan_id`, `expires_at`; `module`/`all` sind weg. Der einzige CLI-Leser (`confirmationInfo` in `core/cmd/vos/supervisor_actions.go`, verwendet in `stand_apply.go`) dekodiert ohnehin nur `id`, `expires_at`, `state`, `job`, `code` – unbekannte/fehlende JSON-Felder sind für `encoding/json` unschädlich. Verhalten der CLI bleibt gleich.
- `docs/supervisor.md`: Der Transport-Absatz beschreibt weiterhin `"module":""`/`"all"` – das betrifft die unveränderte WebSocket-Nachricht an den Browser bzw. den POST-Bestätigungs-Body (`terminal/confirm.go`, dort unverändert), nicht die hier gekürzte `/apply`-202-Antwort; die Doku ist also weiterhin zutreffend, keine Inkonsistenz durch die Kürzung.
- `web/app/src/components/terminal-confirm-dialog.tsx`: `useId()` erzeugt `actionId`, der auf das `<p id=…>` mit dem Aktionssatz gesetzt wird; `TransportSteps` bekommt `labelledBy` und setzt es als `aria-labelledby` auf die `<ul>`. Eindeutige, instanzgebundene ID (kein Kollisionsrisiko bei mehreren Dialogen durch `useId`). Der lange Kommentar ist sauber auf zwei Zeilen umbrochen.
- `web/app/src/pages/admin-terminal.test.tsx`: Neuer Test liest `aria-labelledby` von der Liste und prüft per `document.getElementById(label)?.textContent`, dass er auf den sichtbaren Aktionssatz zeigt – prüft Verhalten (tatsächliche Verknüpfung im DOM), nicht nur Vorhandensein des Attributs.
- `core/cmd/vos/stand.go` + Golden + `docs/stand.md`: Verify-Zeile jetzt zwei vollständige Teilsätze über Semikolon, 98 Zeichen in der Golden-Datei (< 100-Zeichen-Grenze des bestehenden Tests), Platzhalter weiterhin fest (kein Pfad des Aufrufs in der Zeile).
- `docs/supervisor.md`: Leerzeile und Einrückung vor dem Transport-Absatz stellen ihn korrekt unter Listenpunkt 3.

Alle in `build.md` Runde 2 aufgeführten Review-Punkte sind im Diff nachvollziehbar und wie beschrieben umgesetzt; keine neuen Probleme gefunden.

Urteil: OK
