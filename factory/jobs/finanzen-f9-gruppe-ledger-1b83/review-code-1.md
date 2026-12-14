# Code-Review Runde 1
Prüfungen: ./scripts/check – grün (`# skipped 0`, selbst gelaufen)

## Bewertung der Testkern-Änderung
- Besser als 794411e7: Das echte Manifest ersetzt die gleichnamige Vorlage. Damit prüft `sdk/group` unter `--module finanzen` die echte `provides.group` (so sah es die Spec vor). Der zweite Proxy, `isModuleHost`, `groupPath` und der Sonderpfad `/group/nav.css` entfallen; `/group/` im Modul ist wieder frei. Das ist weniger Code und weniger Sonderfall im Handler.
- Abdeckung: Verloren geht nur der Schritt „Kassenbericht“ (Gruppenseite auf fremdem Host ohne eigenen Link) für `--module finanzen`. Er bleibt für jedes andere Modul unverändert, und für die Kasse hat sie jetzt eine echte Einzelseite statt einer Vorlagenseite. Dafür wird das echte Manifest, die Kachel „Finanzen“ und das Menü der Kasse im Browser geprüft (`finanzen/gruppe`, `finanzen/teilkasse`). Der Verlust ist vertretbar.
- `sdk/group` für andere Module: `realAnchor` ist nur bei `env.module === 'finanzen'` wahr, sonst identische Erwartungen. `loadGroupFixtures` und die Fixture selbst bleiben. Go-Test `TestGroupFixturesWithTheAnchorUnderTest` prüft die Seiten und dass alle Pfade am Kassen-Host beim Modul landen.

## Befunde
1. [mittel] modules/finanzen/module.json, modules/finanzen/README.md – Merge-Konflikt mit main (finanzen 2026.11.21, F4a-ii; `git merge-tree` meldet genau diese zwei Dateien). Version beim Merge 2026.11.22, nicht .20: Version in module.json, „Stand: Version“ im README-Kopf, Abschnitt „Menügruppe und Kernversion“ („Seit F9 (2026.11.20)“) und der Satz für den Release-Hinweis („ab 2026.11.20“) müssen auf .22 gesetzt werden; im Kopf-Absatz steht F4a-ii von main zusätzlich zu F9. `provides.group` bleibt beim Auflösen erhalten. Danach `./scripts/check` erneut. Hinweis: AK 1 der Spec nennt noch 2026.11.19 (überholt).
2. [niedrig] web/topbar/package.json – Der neue Export `./nav` steht in `web/topbar/package.json`, die in `Dockerfile.inputs` von imkerei, beitraege, spenden und chat steht. Deren Quell-Zeitstempel (SOURCE_DATE_EPOCH, damit Image-Digest) ändert sich durch diesen Commit, ohne dass sich Code ändert. Kein Fehler und für nicht gepinnte Module folgenlos; für released Module (beitraege) im Release-Hinweis bzw. Backlog erwähnen. Die Lockfile-Änderung (`link:../topbar`) wirkt ohnehin auf alle Images. Der Export selbst ist sauber (`nav-index.ts` existiert, kein Eintrag im Topbar-Bundle, `vite build --mode nav` unberührt); `pnpm install --frozen-lockfile --filter "@vereinos/finanzen..."` mit nur den kopierten package.json (Nachbau des Dockerfiles) läuft durch. Die Kassenoberfläche importiert `@vereinos/topbar` nur im Test, nicht in der Produktion (devDependency, nicht im npm-list/SBOM).
3. [niedrig] web/e2e/flows/finanzen/steps.ts:`menu()` – Alle Kassenabläufe finden das Menü jetzt nur unter dem Namen „Finanzen“, der erst nach dem Laden der Leiste gilt. Playwright wartet automatisch; lädt die Leiste nicht, brechen alle Abläufe mit „navigation ‚Finanzen‘ nicht gefunden“ statt einem gezielten Fehler. Für die Browserprüfung vertretbar (Testkern liefert die Leiste immer). Optional: ein Satz im Kommentar, dass ein Fehlschlag überall auf die Leiste/Gruppe hindeutet.
4. [niedrig] web/finanzen/src/group.test.tsx – Der Test für AK 4 liest Shadow-DOM-Klassen (`.nav .item:not(.more)`, `.label`) des echten `vos-nav`; bricht bei internem Umbau der Komponente. Akzeptabel, weil es das echte Element über Kopplung an Verhalten prüft; kein Handlungsbedarf.

## Abdeckung der Akzeptanzkriterien
1. Manifest: `vos module validate` Teil von `./scripts/check` (grün); Seite, `permissions` unverändert (Diff). Version siehe Befund 1.
2. Vitest „module.json names the cash book…“ (Label de/en, Symbol).
3. Vitest `it.each` über acht Pfade plus „Kein Zugriff“ (Leser, Teilkasse); Kinder `Kassenbuch, Buchen, Übersicht, Einrichten`.
4. Vitest mit echtem `vos-nav` und `vos-topbar-groups`; `/count` aktiv „Kassenbuch“; Teilkasse zusätzlich.
5. Ablauf `finanzen/gruppe` (360 px/Desktop, hell/dunkel; warn-Prüfung, Menü, Kachel, Alternative mit zweitem Gruppenmodul nach Spec). Browsercheck-Läufe laut Build grün; von mir nicht wiederholt (Maschine ausgelastet).
6. Standard- und spenden-Lauf laut Build grün; Änderungen am Testkern sind für andere Module neutral (Go-Tests grün).
7. README-Abschnitt und Konzept 3.1/Tabelle vorhanden und stimmig (Mindest-Kernversion, Grund „nur eine Seite“, `core.ledger.read` ab F8).
8. `sdk/nav.md`: nur Beispielverweis, Vertrag unverändert.
9. `./scripts/check` grün.

Konventionen: Kommentare englisch und nur mit Warum, Doku deutsch, keine neue externe Abhängigkeit, kein Go-Panic-Pfad neu.

Urteil: ÄNDERUNGEN
