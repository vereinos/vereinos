# Security-Review Runde 1

Bewertet: nur Job-Commit 97e1de76 (18 Dateien).

## Befunde
Keine.

## Ohne Befund geprüft
- **Manifest** (`modules/finanzen/module.json`): Neu ist nur `provides.group` mit genau einer Seite `/` (Kassenbuch, `list`, order 10). `permissions` ist unverändert, kein `core.ledger.read`, keine neuen Rechte, keine neuen Rollenvorschläge. Datensparsam, wie in der Spec begründet.
- **Zustimmung beim Update:** `consentChanges` in `core/internal/supervisor/update.go` und docs/supervisor.md Schritt 3 verlangen für jede Änderung an `provides` die Zustimmung der Administration. Ein Update von einer installierten Vorversion lässt sich also nicht still einspielen. Das ist so gewollt (Spec „Sicherheit & Datenschutz“). `finanzen` ist noch nicht in `packaging/module-images.json` gepinnt.
- **Gruppenseite „/“ für jedes Konto, das das Modul sieht:** Sie öffnet keinen neuen Zugang. Die Adresse `/` des Moduls kennt jedes berechtigte Konto schon über `modules`. Das Kassenbuch ist die einzige Seite, die mit jedem Modulrecht erreichbar ist, auch mit `finanzen.teilkasse`. Die Rechte prüft weiter der Server des Moduls. Konten ohne Modulrecht bekommen das Modul und damit die Gruppe nicht. „Buchen“, „Übersicht“ und „Einrichten“ bleiben eigene Kinder, gefiltert nach Rechten (`app-nav.tsx`). Die Vitests decken Teilkasse und Leser ab. Die Gruppe verrät Fremdmodulen nur, dass `finanzen` installiert ist. Das ist seit K-F1 in sdk/topbar.md offengelegt.
- **Frontend** (`app-nav.tsx`): Nur das statische Attribut `group="finanzen"`. Keine Eingabe von außen, kein neues DOM-Rendering fremder Daten.
- **Testkern** (`core/cmd/vos-testcore/*`): Das Modul unter Prüfung ersetzt seine gleichnamige Vorlage. Der zweite Ingress-Proxy für `/group/` am Anker-Host und `/group/nav.css` sind weg, die Angriffsfläche wird also kleiner. Kommt nicht ins Release: `packaging/packaging_test.go:622ff` stellt sicher, dass kein Packaging-Artefakt `vos-testcore` nennt. Der Kern und `core/internal/ingress` sind unverändert. Das Feld `Group` gab es schon (routes.go:122, 295). `go test ./core/cmd/vos-testcore/` ist grün.
- **Lieferkette:** `@vereinos/topbar` ist ein Workspace-Paket (`workspace:*`). Im Lockfile steht nur `link:../topbar`, keine fremde Version und kein Tarball. Es ist eine devDependency und wird nur in `web/finanzen/src/group.test.tsx` importiert, nicht im App-Code. Das Bundle von finanzen ändert sich dadurch nicht. Keine Lizenzfrage.
- **Export `./nav`** in `web/topbar/package.json`: zeigt auf die vorhandene `src/nav-index.ts`. Das ist nur eine Auflösung im Workspace. Das Build-Skript von topbar (`vite build --mode nav`) und damit das ausgelieferte `nav.v1.js` bleiben unverändert.
- **DSGVO:** keine personenbezogenen Daten, keine Migration, kein neuer Eintrag in `/vos/records`, keine Logs. `/vos/export` und `/vos/erase` sind nicht betroffen.
- **Härtung, Geheimnisse, Injection:** nicht berührt. Keine Header-, CSP- oder Container-Änderung, keine Schlüssel.

Urteil: OK
