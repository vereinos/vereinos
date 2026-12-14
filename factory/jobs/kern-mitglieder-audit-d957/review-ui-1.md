# UI-Review Runde 1

Nicht betroffen: Der Job ändert ausschließlich Kern-Pakete (`core/internal/members`, `core/cmd/vos-core`) sowie Doku (`docs/`). `web/` ist laut `git -C WT diff main...HEAD --stat` nicht Teil des Diffs; es gibt keine HTML-, CSS- oder Komponentenänderungen.

Die API-Änderung (`http.go`) ist nicht oberflächenrelevant: Pfade, Methoden und Erfolgs-Antwortformate (`memberJSON`) bleiben gleich. Die Fehler-Zuordnung in `fail()` ist unverändert (400 `invalid` bei `ValidationError`, 404 `not_found`, sonst 500 `internal`); ein neuer 500-Fall entsteht nur bei einem ungültigen Principal (leere ID, unbekannter Typ), was bei funktionierendem `Authorize` im normalen UI-Betrieb nicht auftritt. Für die Oberfläche ändert sich daher kein sichtbares Verhalten.

Urteil: OK
