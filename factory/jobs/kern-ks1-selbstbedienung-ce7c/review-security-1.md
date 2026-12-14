# Security-Review Runde 1
## Befunde
Keine.

## Ohne Befund geprüft
- Pfadprüfung: `validateSelfService` nutzt `ValidSetupPath` (`^/[A-Za-z0-9/_-]{0,127}$`, kein `//`, kein `..`). Damit sind Schema, Host, Punkt, Query, `%`, `\`, Steuerzeichen und Leerzeichen ausgeschlossen. Das Schema-Muster `^(/[A-Za-z0-9_-]+)*/?$` mit maxLength 128 ist gleich streng oder strenger. `ParseInstalled` lässt ein ungültiges Feld weg (fail closed), `Validate` lehnt es bei Installation und Update ab.
- URL-Bildung: Der Kern baut `origin(m.URL) + path`. Der Origin ist in `NewModuleSet` vorher mit Fehlerprüfung berechnet, deshalb ist das ignorierte `err` in der zweiten Schleife unschädlich. Weil der Pfad mit `/` beginnt und kein `//` enthält, kann der Link den Modul-Host nicht verlassen. Leiste und Schreibtisch prüfen ihn noch einmal mit `safeUrl` (nur http/https), `javascript:` wird verworfen (Test vorhanden).
- Name als reiner Text: Der Kern prüft mit `validLabel` (keine Steuerzeichen, keine Cf-/Bidi-Zeichen, 1–40 Zeichen). Die Leiste setzt den Namen über `el`/`textContent`, der Schreibtisch über React-Escaping. Es gibt kein `innerHTML`. Die Modul-ID geht in der Leiste nur in `data`-Schlüssel und Vergleiche und wird gegen `ID` geprüft.
- Sichtbarkeit: `access.SelfServiceVisible` liefert für Gäste und Konten ohne `member_id` false und bei jedem Fehler false. Die Topbar loggt dann nur `err` ohne Konto-ID und liefert eine leere Liste (kein 500). `HasMember` ist eine parametrisierte Abfrage (keine Injection). Unbekannte Konten ergeben false. Die Leiste blendet bei Gästen zusätzlich aus.
- Deaktivierte oder nicht ausgelieferte Module: Das Feld läuft nur über `ingress.Load` → `topbarModules`, also nur bei Modulen mit gültigem Upstream. Das deckt der Test ab.
- Keine Rechteausweitung: `ModuleVisible`, OIDC (`guestVisible` prüft nur Gäste), Ingress, Tiles, Counters und Notify bleiben unverändert. Ein Nicht-Gast konnte sich schon vorher bei jedem Modul über OIDC anmelden und den Host erreichen. Der Link legt also keinen neuen Zugang an, das Modul sieht hinter dem Link genau so viel wie vorher. Was die Seite preisgibt, liegt beim Modul und ist in `sdk/pflicht-endpunkte.md` dokumentiert (Sitzungs-sub → Mitglied). Ein Modul kann Mitglieder auch heute schon per Link auf jede eigene Seite führen, nur der Kern-Eintrag ist neu, und den muss die Administration vorher zulassen (siehe nächster Punkt).
- Zustimmung: `sameProvides` vergleicht `provides` per JSON, also auch `self_service` (omitempty). Wird das Feld hinzugefügt oder geändert, ist das zustimmungspflichtig. Belegt durch `update_test.go`/`update_consent_test.go`, der Dialogtext ist ergänzt.
- Information Disclosure: Allen Mitglieder-Konten werden nur ID und Seitenname von Modulen mit dem Feld neu angezeigt. Das ist gewollt und in `sdk/topbar.md` beschrieben. Bei Modulen ohne das Feld ändert sich nichts. Die Topbar-Antwort geht per CORS nur an Modul-Origins, wie bisher.
- Schreibtisch: Eine gespeicherte ID `core.selfservice` ohne Einträge wird ignoriert. Modul-IDs können wegen des Punkts nicht mit der Kachel-ID kollidieren.
- DSGVO: Es gibt keine neuen personenbezogenen Daten, keine Migration und keinen Personenbezug in Logs (nur Modul-ID oder err).
- Rückwärtsverträglichkeit: `DisallowUnknownFields` und `additionalProperties: false` bewirken, dass ein alter Kern das Feld sauber ablehnt. Alte Leisten ignorieren `selfService`.
- Testkern: Die Fixture-Seite nutzt `html/template` und ist als `/selfservice/{$}` mit fester Route angelegt. Das Image läuft weiter als 65532 und enthält nur Testdaten, Produktion ist nicht betroffen.
- Lieferkette: keine neuen Abhängigkeiten.
- Tests: `go test` für manifest, access, topbar, roles, supervisor und cmd/vos ist grün.

Urteil: OK
