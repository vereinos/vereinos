# Code-Review Runde 1
Prüfungen: ./scripts/check – grün (WT, Commit a6eeaba0, Exit 0, `✓ all checks passed`, 78 Node-Tests, skipped 0).
./scripts/browsercheck --module finanzen – grün (WT, Commit a6eeaba0, Exit 0): `Tests: 159 bestanden` (keine „bekannte Fehler“), `Durchgänge: Abläufe grün (Exit 0, 71 s) · Vorjahr grün (Exit 0, 84 s)`, Summe 72/72 grün, finanzen-vorjahr/uebertrag in allen 4 Projekten grün. Hinweise, kein Fehler: axe ungeprüft 36.

## Befunde
1. [niedrig] modules/finanzen/internal/printout/narrow_test.go (Außen-Prüfung) – Der Test erkennt eine geänderte Print-Regel (Block wörtlich) und jede neue Regel mit „wide“ außerhalb von @media screen. Eine geänderte bestehende Regel außerhalb (z. B. `.prior`, `th, td`) oder eine neue ohne „wide“ im Namen bemerkt er nicht. Das entspricht der Spec, ist aber weniger streng als „wörtlich unverändert“ → optional: den Rest von report.css (ohne die Screen-Blöcke) gegen eine Konstante prüfen.
2. [niedrig] report.css:23/57/60 – Feste Farbe `#5f5f5f` statt `GrayText`. Vertretbar: report.css hat schon feste Farben (Ampeln #2e7d32, #f9a825, #c62828), die Seiten sind helle Eigendokumente, 6,4:1 Kontrast. `.prior`-Überschreibung gilt nur am Bildschirm; `.prior` kommt nur im Kassenbericht vor (audit.go/day.go nutzen es nicht), Prüf- und Zählbericht sind nicht betroffen. Kein Handlungsbedarf.
3. [niedrig] report.go:~300 – Hinweis einmal je Abschnitt statt vor jeder Tabelle: sinnvoll (sonst viermal hintereinander), Test prüft „genau einer, vor dem ersten Rahmen, keiner ohne Rahmen“. Der Hinweis steht außerhalb der Schleife über `.Areas`; bei leerer Liste (kommt nicht vor, es gibt immer vier Bereiche) stünde er ohne Rahmen. Kein Handlungsbedarf.
4. [niedrig] web/e2e/src/check.ts – `axeWindow` wird nur in `expectFits` (drei Tests) aufgerufen, `checkWindow` unverändert, andere Druckfenster ohne axe. Die 8 neuen „ungeprüft“-Hinweise (Scroll-Schatten-Verlauf) sind Hinweise, kein Befund, ändern den Exit nicht (Exit 0 bestätigt); Bericht anderer Module bleibt unberührt, da die Methode nur in finanzen-vorjahr benutzt wird.

Weitere Punkte ohne Befund:
- Vorlagen: Rahmen korrekt geschachtelt (div um table, `</div>` vor dem folgenden `<p>`), Rahmen mit Hinweis mit/ohne Vorjahr getestet; aria-label über html/template escaped (`{{.Name}}` im Attribut), eindeutig („Einnahmen und Ausgaben: <Bereich>“, Abweichung von der Spec sinnvoll). Leere Tabelle („Keine Konten“) bleibt im Rahmen. Übertragskorrektur, Gesamt, Zählbericht, Prüfbericht ohne Rahmen; Test belegt es.
- CSP-Hash: aus report.css errechnet (report.go:35), Tests grün; Golden-Diff nur report_{draft,audited,club}.html (je 12 Zeilen), audit_*/day_* unverändert.
- E2E: `knownBug` und Import entfernt, neue Tests hart (Breite, Rahmen-Labels, Hinweis, letzte Spalte, td.num einzeilig, Konto ≤ 2 Zeilen, Druck-Emulation am Desktop); keine „bekannten Fehler“ in der Ausgabe.
- Version 2026.11.33 in module.json, README, finanzen-verfahren.md; Doku browserpruefung.md angepasst.
- Einfachheit: reines CSS, kein Skript, keine Abhängigkeit; Scroll-Schatten sind kleiner Zusatz über die Spec hinaus, aber ohne Kosten.

Urteil: OK
