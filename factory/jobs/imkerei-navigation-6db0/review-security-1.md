# Security-Review Runde 1
## Befunde
1. [niedrig] web/imkerei/src/lib/api.ts:70 / modules/imkerei/internal/api/hives.go:273 – `GET /api/hives?includeInactive=true` ohne `apiaryId` liefert alle Völker aller erreichbaren Stände ungeblättert. Damit wird zum ersten Mal ein Weg in der Oberfläche benutzt, dessen Antwort mit der Zahl der Stände wächst. Das ist kein Zugriffsproblem, sondern nur eine Frage der Antwortgröße. Die Archivierten werden mitgeladen und erst im Browser verworfen. → Für später (kein Blocker): serverseitig `status`-Filter „nicht ARCHIVED“ oder ein Limit vorsehen, wenn Vereine mit vielen Ständen auftauchen.

## Ohne Befund geprüft
- Skript laden: `loadNav` geht über dieselbe Funktion `loadScript` wie `loadTopbar` und damit über `coreOrigin`. Nur absolutes http(s), keine Zugangsdaten, keine Query und kein Fragment in der Adresse. `javascript:`, relative, protokollrelative und leere Adressen laden nichts (Tests in topbar.test.ts). Das Skript wird höchstens einmal eingefügt (`data-vos-nav`). Die Adresse stammt aus `/api/me` (`coreUrl`) des eigenen Moduls. Die CSP des Moduls (`script-src 'self' <core>`) begrenzt das zusätzlich.
- Ereignis `vos-nav-navigate`: Fremde Origins werden nicht abgefangen, sondern bleiben dem Browser überlassen. Der Router bekommt nur `pathname + search` derselben Origin, ein Open Redirect über den Router ist also nicht möglich. Die Ziele der Einträge sind feste Konstanten.
- Rechte-Filter des Menüs: rein kosmetisch (`navItems`), im Code ausdrücklich als „keine Schutzgrenze“ kommentiert. Die Seite `/hives` nutzt nur den vorhandenen Endpunkt.
- Zugriff `/hives` (IDOR): `listHives` läuft über `s.api` (Sitzung). `Store.Hives` verbindet über `JOIN access x` (accessCTE: Eigentümer oder Mitglied ohne `missing_since`), Völker fremder Stände kommen also nicht zurück. Ein `apiaryId` wird nicht mitgeschickt, die Rolle wird für jede Zeile über den Join geprüft. Der fake-server bildet das mit `this.role(...)` nach.
- Eingaben: keine neuen Parameter vom Nutzer. `includeInactive` ist fest gesetzt und wird serverseitig geprüft (true/false). Kein `dangerouslySetInnerHTML`, Namen werden von React escaped. Die IDs in `aria-labelledby` sind Server-UUIDs.
- Datenschutz: keine neuen personenbezogenen Daten, kein `localStorage`/`sessionStorage`, keine Logs oder `console` im Diff. Gezeigt werden Namen von Ständen und Völkern sowie Status und Bewertung, die über den Stand schon sichtbar sind. `/vos/records`, `/vos/export` und `/vos/erase` sind nicht betroffen.
- Modulgrenzen: nur `/api/me` und die Modul-API, kein Kern-Paket, keine Backend- oder Kernänderung, kein Docker- oder Host-Zugriff.
- Lieferkette: keine neuen Abhängigkeiten (package.json und go.mod unverändert).
- Härtung: Header und Fehlerbehandlung sind unverändert. Fehler laufen über das vorhandene `ErrorView`. Die e2e-Marke auf `window` gibt es nur im Test.
Urteil: OK
