# Code-Review Runde 2
Prüfungen: ./scripts/check – grün

## Befunde

Keine neuen Befunde.

Geprüfte Nacharbeit (Commits 1668335, feefb5b):

- `1668335` ist ein unproblematischer Merge von `main` (nur `factory/backlog.md`, kein Konflikt im Feature-Code).
- `feefb5b` setzt den aus Runde 1 verbliebenen Befund security-1 um: Jeder `apply`-Eintrag muss jetzt `rights` (die vom Katalog gezeigten Vorschlagsrechte) als Pflichtfeld mitschicken (`core/internal/modules/rolehints.go`). Fehlt es, `400 invalid_request`; weicht es als Menge von `hint.Rights` aus dem installierten Manifest ab, `409 changed`, ohne etwas zu schreiben (`sameRights`, über `slices.Sort`+`slices.Compact`, damit Reihenfolge und Dopplungen keine Rolle spielen).
- Die Prüfung läuft klar vor dem Aufbau der `roles.Change`-Liste und vor `ApplyDefinitionsFrom`; bei mehreren Einträgen bricht der erste Verstoß die ganze Anfrage ab, bevor irgendetwas angewendet wird – die Transaktionsgarantie „alles oder nichts“ ist weiterhin eingehalten.
- Tests: `core/internal/modules/rolehints_test.go` deckt die neuen Fälle „without the seen rights“ (400) und „other rights than seen“ (409) sowie sämtliche bestehenden Fälle mit angepassten Bodies ab; neuer `TestRoleHintsUpdatedBetweenPreviewAndApply` prüft den beschriebenen Ablauf konkret: Vorschau lesen, Manifest ändert sich (ein Recht mehr), Übernahme mit den alten gesehenen Rechten → 409 ohne jede Nebenwirkung (Rollen, Zuweisungen, Prüfprotokoll unverändert, geprüft per `reflect.DeepEqual`), danach mit den neuen Rechten (andere Reihenfolge) → 204 und die Rolle hat die erwarteten Rechte. Der frühere „unknown field“-Testfall nutzte zufällig `rights` als Beispiel für ein unbekanntes Feld; das wurde korrekt auf `grant` umgestellt, damit der Test weiterhin ein wirklich unbekanntes Feld prüft statt ein jetzt gültiges.
- Oberfläche: `web/app/src/lib/modules.ts` (`RoleHintChoice.rights`, `roleHintChoices` sendet `h.rights` aus dem Katalogeintrag mit) und die zugehörigen Tests (`admin-modules-role-hints.test.tsx`, `modul-rollen.spec.ts`) sind konsistent angepasst; der 409-Testfall zeigt jetzt einen Vorschlag mit zusätzlichem Recht und prüft, dass der zweite Versuch die neuen Rechte sendet – deckt den Ablauf Ende-zu-Ende ab (bestehender Mechanismus „bei `changed` frische Vorschau“ greift unverändert).
- Doku (`docs/rollen.md`, `docs/supervisor-schnittstelle.md`) korrekt um `rights` als Pflichtfeld und den neuen `409 changed`-Grund ergänzt; Beispielkörper im Einklang mit dem Code.
- Sicherheits-/Datensparsamkeitsaspekte unverändert eingehalten: keine personenbezogenen Daten, keine neuen Rechte, Bindung erfolgt rein über die vom Katalog gelieferte Rechtemenge statt z. B. eines Manifest-Hashes – das blockiert die Übernahme nicht unnötig bei reinen Namens-/Doku-Änderungen im Manifest, wie im Build-Protokoll begründet.
- Die in Runde 1 als „nicht übernommen“ markierten ux-1/code-1-Punkte sind reine Verzichtsentscheidungen ohne Code-Auswirkung und bedürfen keiner weiteren Prüfung.
- `./scripts/check` lokal erneut grün ausgeführt (Go-Tests inkl. der neuen Fälle, gofmt, vet, Web-Typecheck/-Tests, Modul-Validierung).

Urteil: OK
