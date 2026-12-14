# Code-Review Runde 1
Prüfungen: ./scripts/check – grün

## Befunde
1. [niedrig] `core/internal/members/http.go:170` / `members.go:471` – Die Prüfung von `group` (ID-Form, Konflikt mit `department`) steht sowohl im Handler (für den `rights`-Check davor) als auch nochmal in `groupCond`. Funktional korrekt und mit Tests belegt, aber doppelte Logik; könnte künftig auseinanderlaufen. Kein Blocker.
2. [niedrig] `core/internal/members/members.go:478` – `s.groupFilter == nil` liefert `"unknown"` statt z. B. eines internen Fehlers. Das ist defensiv korrekt (Wiring setzt den Filter immer), aber der Kommentar könnte kurz erklären, warum „kein Filter“ wie „unbekannte Gruppe“ behandelt wird.

## Würdigung
- Navigation: Die Abweichung „Struktur“ statt eigenem Ziel „Gruppen“ ist durch den Orchestrator vorgegeben (max. 7 Ziele in der Rail) und sauber umgesetzt: `Destination.sections`, `allowedDestinations` wählt die erste erlaubte Unterseite, `StructureTabs` verlinkt zwischen Abteilungen/Gruppen, beide Seiten bleiben über ihre eigene URL erreichbar. Mit nur `groups.read` führt „Struktur“ direkt zu `/verwaltung/gruppen`; ohne Recht fehlt der Eintrag; direkter Aufruf zeigt `Forbidden` (AK 1 erfüllt, abgewandelt wie vorgegeben).
- Rechteprüfung `POST /api/v1/groups/preview`: `ServeHTTP` prüft `groups.write` vor dem Routing/Body-Lesen (gemeinsam mit allen Schreibpfaden), belegt durch einen Tripwire-Body-Test (AK 4).
- `Preview` prüft die Regel mit denselben Funktionen wie `Create` (`checkRuleShape`, `checkRule`, jetzt über `departments.Querier` statt `*sql.Tx`, damit keine Schreibtransaktion nötig ist) und wertet mit `membersOf` aus – keine zweite Implementierung, nichts wird geschrieben oder protokolliert (Tabellentest mit Zeilenzählung in `groups`/`group_rules`/`audit_log`, Tabellentest Vorschau = `len(MembersOf)` für alle 2a-AK-3-Fälle).
- `GET /api/v1/members?group=` liefert exakt `MembersOf` ∩ `status`, mit `invalid`/`unknown`/`conflict`-Feldcodes, nie `500`, und `groups.read` zusätzlich zu `members.read` (403 `rights`). Der Abhängigkeitstest bestätigt, dass `members` `groups` nicht importiert (AK 5).
- UI: Regel-Editor mit Baum, „mit Unterabteilungen“ sperrt die Beitragsart, 20-Zeilen-Grenze mit Begründungstext, entprellte Vorschau (`PREVIEW_DELAY_MS`) über `AbortController`. Mitgliederseite „Gruppen“ ruft `…/groups` nur mit `groups.read` auf (kein Aufruf ohne Recht, Komponente gibt vor dem Fetch `null` zurück). Mitgliederliste tauscht Gruppen- und Abteilungsfilter gegenseitig aus (`?group=`/`?department=`), URL-Zustand korrekt.
- Datenschutz: Gruppennamen nicht in `document.title` der Detailseite (generischer Titel „Gruppe“), `localStorage` nur `later`/`dismissed` ohne Personenbezug, URLs tragen nur UUIDs.
- Fehlertexte: `useGroupErrorText` deckt `409 exists` (name/key/generic), `409 rule_group`, `404`, `400 invalid` mit allen Feldcodes inkl. `rule.N.*`-Zeilenbezug ab, mit Tabellentest gegen rohe Codes; `departments.inUse.group_rules` wiederverwendet den bestehenden generischen Mechanismus ohne Codeänderung.
- Tests decken alle Akzeptanzkriterien ab (Go-Tabellentests, vitest, e2e-Flow `gruppen.spec.ts`); `browsercheck --core` laut Build-Protokoll grün nach Locator-Fix.
- Keine toten Codepfade, keine unbegründeten neuen Abhängigkeiten, Go-Code nutzt Standardbibliothek; Modulgrenzen (`members` kennt `groups` nicht) eingehalten.

Urteil: OK
