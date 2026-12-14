# Code-Review Runde 1
Prüfungen: ./scripts/check – grün
## Befunde
1. [niedrig] core/cmd/vos-core/groups_wiring.go:wireReachGuards – `RightsChangedTx` läuft bei jedem Schreibvorgang an Gruppen, Zugehörigkeiten und Struktur und prüft alle Gastgeber mit offenen Links (je ein `HasRightTx`). Das ist eine zusätzliche Abfrage je Schreibvorgang, bei üblichen Mengen klein und im Build-Bericht benannt → so lassen; falls Massenimporte von Zugehörigkeiten dazukommen, nur bei vorhandenen offenen Links prüfen.
2. [niedrig] modules/chat, modules/imkerei, packaging/module-images.json – Die Abweichung ist begründet: Die aufgelösten RUN-Zeilen ändern die Build-Eingaben, die Epoch-Prüfung verlangt neue Versionen. `module-images.json` ist jetzt `{}`, die Images chat 2026.11.7 und imkerei 2026.11.13 müssen vor einem Release gebaut und angepinnt werden → beim Release beachten, kein Änderungsbedarf im Diff.
3. [niedrig] web/app/src/pages/groups-wizard.tsx:50 – `handedOverGroupName()` verändert Zustand und läuft im `useState`-Initialisierer. Unter StrictMode ruft React ihn im Dev doppelt auf und behält das erste Ergebnis, daher korrekt. Ein Kommentar wäre hilfreich, ist aber nicht nötig.

Geprüft ohne Befund:
- AK 1: `type=` in Schlüssel und Wert ohne Rücksicht auf Schreibweise, jede RUN-Zeile mit `\` am Ende abgelehnt, `arg == "\\"` entfällt, `# escape=` nur im Dateikopf wie bei Docker (Regex `(?i)^#\s*escape\s*=`). Die Testfälle decken alle genannten Varianten ab, auch cache bleibt erlaubt, `# syntax=` und spätes `# escape=` bleiben erlaubt.
- AK 2: Router-State `start: { kind }`, Key wird aus dem Namen vorgeschlagen, `follow` startet `true`, `handedOverGroupName()` gibt den Namen einmal zurück. Tests vorhanden.
- AK 3: `rolesWithOrigins` baut eine Map id → Herkunft, keine Suche je Rolle.
- AK 4: Guards rufen nach der rolereach-Prüfung `RightsChangedTx` in derselben Transaktion auf, ein Fehler rollt zurück. `wireReachGuards` steht nach `newGuests`. Neuer Test deckt (a), (b) und direktes Recht ab.
- AK 5: Transport-Dateien nicht im Diff (`git diff --stat`), Fundstellen im Build-Bericht plausibel.
- AK 6: `ConfirmationError.Rights` sortiert und ohne Doppelte, 409 ergänzt `rights` additiv, `isSensitiveRight` entfällt, `listGroups` entfällt in `admin-group.tsx`, `type="button"` und „Unbekannte Rolle“ vorhanden, Tests ergänzt. Der Tag `<a>` statt `<link>` ist wegen void elements begründet.
- Datenschutz: Gruppenname und Key liegen nicht mehr im Router-State, keine Namen im Prüfprotokoll oder in Logs.
- Merge mit main ohne Konflikte, check nach dem Merge grün.

Urteil: OK
