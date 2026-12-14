# Security-Review Runde 2
## Befunde
Keine.

## Ohne Befund geprüft
- **Befund 1 aus Runde 1 (2a7f6a13, erasure.go:679):** Jetzt `since < ?` für `erasure_member_modules`. Beide Seiten haben dasselbe Format ohne Bruchteil. Der Trigger schreibt `strftime('%Y-%m-%dT%H:%M:%SZ','now')`, `formatTime` schreibt `UTC().Format(RFC3339)` und schneidet den Bruchteil ab. Der Textvergleich ist deshalb ein Zeitvergleich auf ganze Sekunden.
  - Neuinstallation in der Sekunde S, Purge endet ebenfalls in S: `S < S` ist falsch, der Eintrag bleibt. Das ist richtig.
  - Purge endet in S-1, Neuinstallation in S: `S < S-1` ist falsch, der Eintrag bleibt. Das ist richtig und war schon mit `<=` so.
  - Die Neuinstallation liegt vor dem Purge-Ende in einer früheren Sekunde (gewöhnlicher Fall, alte Installation): Der Eintrag wird gestrichen.
  - Der neue Tabellentest `TestMemberModulePurgedSameSecond` deckt alle drei Fälle ab (gleiche Sekunde mit +999 ms, Sekunde davor, nächste Sekunde). `go test ./core/internal/erasure/` ist grün.
- **Zurückbleibender Eintrag eines wirklich gepurgten Moduls:** Das geht nur, wenn das Manifest der alten Installation in derselben Sekunde gespeichert wurde, in der der Purge-Auftrag endete. Das letzte Speichern liegt aber vor dem Entfernen. Danach folgen der Start des Auftrags, das Entfernen der Route und das Löschen der Daten. Praktisch tritt der Fall nicht ein.
  - Die Folge wäre harmlos und fiele in die sichere Richtung. Neue Mitglieds-Löschungen bekämen einen Teil für das Modul. Ohne Route wartet der Teil ohne Aufruf und ohne Fehlversuch. Nach einer Neuinstallation wird er nachgeholt, und der nächste Purge schließt ihn als `removed`.
  - Es fließen keine Daten ab. Kein Modul bekommt ein Pseudonym, bevor es eine Route hat.
  - Die Auskunft schneidet die Liste mit den installierten Modulen. Für die Auskunft hat ein solcher Eintrag also keine Wirkung.
  - Einziger Preis: Bis dahin bleibt die Löschung mit der Mitglieds-ID im Kern offen. So verhält sich das schon heute bei `vos-supervisor remove --purge` auf der Kommandozeile, und `loeschung.md` beschreibt das.
- **`erasure_kept_modules` weiter mit `<=`:** Der Eintrag entsteht beim Entfernen der Route, also vor dem Purge. Eine Neuinstallation legt keinen solchen Eintrag an. Hier gibt es keinen Gleichstand in die unsichere Richtung.
- **Befund 2 aus Runde 1:** Der Kommentar zu `eraseHooks` (inbox_wiring.go:34-38) beschreibt jetzt die Mitglieds-Teile unter dem Pseudonym.
- **Weitere Änderungen im Commit:** Kommentar in erase_now.go neu umbrochen; die Klasse `wrap-anywhere` steht jetzt am `<li>` statt am `<code>`, weiter ohne HTML-Einschub (React-Text); Texte de/en und Doku (`loeschung.md`, `rueckweg-mitglieder.md`) passen zum Verhalten. Keine neuen Abhängigkeiten.

Urteil: OK
