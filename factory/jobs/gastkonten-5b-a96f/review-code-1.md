# Code-Review Runde 1
Prüfungen: ./scripts/check – grün (59/59 im Lauf, inkl. Go-Tests, Vitest und i18ncheck laut build.md; selbst geprüft über den vollständigen Lauf, keine Fehlschläge)

## Befunde
Keine.

Stichproben, die die Akzeptanzkriterien abdecken:
- AK 1–5: `web/imkerei/src/helper-home.test.tsx` deckt Menü, EDITOR-/VIEWER-Karte, Sortierung, Leertext, 20/21-Stände-Grenze, Offline-Snapshot ohne Halterin, Hinweis bei 1/2/0 wartenden Einträgen, Englisch ab – jeweils mit konkreten DOM-Prüfungen, nicht nur Implementierungsdetails.
- AK 6–7: `web/imkerei/src/guest-offline.test.tsx` prüft `refreshRounds` für Tom (nur EDITOR-Stände, Futtersorten je `apiaryId`), Kontotrennung Tom/Gina (keine fremden Daten, kein Versand mit falschem Konto), Zustellung am Tag 13 und Verwurf nach 14 Tagen.
- AK 8: `modules/imkerei/internal/api/guests_test.go` (`TestManifestHelperRoleHint`) prüft Rollenvorschlag, fehlendes `right_requires`, fehlenden Pin in `packaging/module-images.json`; Version in `module.json` und `mcptool_test.go` konsistent auf `2026.11.11`.
- AK 9: `core/cmd/vos-testcore/testcore_test.go` (`TestPersonCookie`) prüft alle Fälle (ohne Cookie, tom, gina, unbekannt, Groß-/Kleinschreibung, `sub`-Wert als Cookie) für ID-Token und Leiste.
- AK 10: laut `build.md` lief `./scripts/browsercheck --flow imkerei/gast-handy` mit Exit 0; der Ablauf `web/e2e/flows/imkerei/gast-handy.spec.ts` folgt der Spec, mit nachvollziehbar begründeter Abweichung bei den Browser-Kontexten (dokumentiert in `build.md` und als Kommentar im Spec-File).
- Sicherheit/Datenschutz: Rechteprüfung bleibt serverseitig, Halterinname wird nicht gespeichert (`OnlineCards`/`ApiaryCard` lesen `ownerName` nur `network`), Fristen (14 Tage Warteschlange, 7 Tage Snapshots) unverändert, keine neuen Endpunkte.
- Rollenvorschlag ändert nichts an `guest_rights`, keine erneute Zustimmung nötig – passt zur Spec.
- Keine unnötigen Abhängigkeiten, Startseite nutzt bestehende Hooks (`useDueInspections`, `useDeviceDue`, `useStoredApiaries`, `useOwnEntries`) statt neuer Abstraktion; Abweichung von `ApiaryDue` ist im `build.md` begründet und im Code durch eine schlankere, eigene Liste umgesetzt, die exakt das zeigt, was die Spec fordert (keine Verschieben/Absagen/Sammel-Funktionen für Helfer).
- `core/`-Änderungen bleiben auf `vos-testcore` beschränkt (reines Prüfwerkzeug), `core/internal/supervisor/catalog_test.go` ändert nur die Erwartung, kein Kern-Verhalten.
- Texte sind doppelt (de/en) und liegen in eigenem `today`-Namensraum ohne Kollision mit `nav.today`; i18n-Fallback für übrige Sprachen laut Spec erwartet additiv.

Urteil: OK
