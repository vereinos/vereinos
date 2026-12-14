# Security-Review Runde 2
## Befunde
Keine.

Befund 1 aus Runde 1 (niedrig, gelöste Verknüpfung ohne Buchungskennung im Protokoll) bleibt laut build.md für später offen. Das ist vertretbar, die Begründung aus Runde 1 gilt weiter.

## Ohne Befund geprüft
- **`unlink_next`, Sichtbarkeit:** `GET /api/inbox/{n}` verlangt `finanzen.lesen` mit `partialDeny`, Teilkasse bekommt also 403. Im Eingangskorb gibt es keine Einschränkung je Zeile, je Konto oder je Quelle: `getInboxProposal` und `listInbox` ignorieren den Scope, und wer lesen darf, sieht jede Zeile über `GET /api/inbox` und `GET /api/inbox/{n}`. Die verwiesene Zeile ist deshalb genau so sichtbar wie die angefragte, und das Feld verrät nichts zusätzlich. Die Abfrage in `unlinkNext` (`store/inboxunlink.go`) ist auf `source = it.Source` gebunden und parametrisiert. Sie liefert nur `n` und `state` derselben Quelle. Andere Quellen und Rohdaten kommen nicht vor. Mit `lesen` ohne `buchen` bekommt man dieselben Angaben wie bisher über `unlink`/`why`, und das Feld öffnet keine Aktion. Berechnet wird es nur, wenn `unlink` einen Grund nennt. Sonst ist es `null`.
- **Personendaten und Logs:** Im Feld stehen nur Ganzzahl und Zustandscode. Der neue Code schreibt kein Log und keinen Audit-Eintrag. Ein Fehler wird mit `%w` eingepackt und läuft über `s.fail`.
- **Oberfläche:** Der Link wird als `/inbox/${next.n}` aus einer Zahl gebaut, über den Router-`Link`, ohne `dangerouslySetInnerHTML`.
- **Rückfrage ohne Belegnummer (`hintPlain`/`askPlain`):** Die Änderung betrifft nur den Text. Handler und Route von `POST /api/inbox/{n}/unlink` sind in dieser Runde nicht geändert (kein Diff in `internal/api`). Unverändert gelten deshalb: `allRights [lesen, buchen]`, `partialDeny`, SameOrigin, Body wird nicht gelesen, `not_matched`, `newer_rev`/`reversed`/`closed_year` in Go, Trigger 0026. Der Server prüft die Zeile `n` selbst, ohne Angabe des Belegs vom Client. Die fehlende Belegnummer schwächt also keine Prüfung.
- **Hilfetext „vor der Kassenprüfung … mit einer zweiten Person wiederöffnen“:** Das passt zu F4a-ii und zu `finanzen-abschluss#wiederoeffnen`. Dazu gehören Antrag mit Grund, Bestätigung durch eine andere Person mit „Abschließen“ oder „Bestätigen“ und die Sperre nach der Prüfung. Die zusätzliche Bedingung „Folgejahr nicht abgeschlossen“ steht im verlinkten Abschnitt. Der Text verspricht keinen Weg am Vier-Augen-Prinzip vorbei.
- **Stichtag-Wortlaut:** Die Regel „änderbar, solange nichts gebucht oder verknüpft; eine stornierte Buchung zählt weiter mit“ stimmt mit `ChangeCutoff` überein (siehe Runde 1).
- **Doku/Records:** `docs/finanzen-verfahren.md` nennt `unlink_next`. Es gibt keine neue Datenart, keine neue Speicherung und keine neue Frist. `/vos/records`, `/vos/export` und `/vos/erase` brauchen keine Änderung.
- **Sonstiges:** Keine neue Abhängigkeit, keine Migration, kein neues Recht. Die Tests `go test ./modules/finanzen/internal/store/ -run 'Unlink|Cutoff'` habe ich selbst laufen lassen, sie sind grün.
Urteil: OK
