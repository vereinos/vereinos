# Code-Review Runde 2
Prüfungen: ./scripts/check – grün („✓ all checks passed“, selbst gelaufen auf dem Stand des Worktrees)

## Befunde
1. [niedrig] web/e2e/flows/spenden/bestaetigung.spec.ts:62 – Die Zeile, die den Menüeintrag „Bestätigungen“ nach `signIn` prüfte, ist weg. `signIn` wartet jetzt auf den Gruppennamen, und `openMenuEntry('nav.receipts')` weist den Eintrag später ohnehin nach. Die Aussage bleibt also erhalten → kein Handlungsbedarf.
2. [niedrig] web/e2e/flows/sdk/group.spec.ts:24-26 – Der Komparator liefert nie 0, was bei verschiedenen Modulnamen nicht vorkommt. Er vergleicht Kleinbuchstaben nach UTF-16, der Kern nach Bytes (`strings.ToLower` + `strings.Compare`, core/internal/topbar/topbar.go:252, 301). Für „beiträge“ < „gruppentest“ < „spenden“ ist das gleich; Anker `finanzen` steht davor, imkerei und chat haben keine Gruppenseiten, also bleibt `[groupTest]` → kein Handlungsbedarf.

Geprüft ohne Beanstandung:
- Manifest: Version 2026.11.19, `kassenpruefer` mit `["spenden.lesen"]` und gleichem Namen wie in finanzen, `provides.group` mit einer Seite `/`, `drop`, order 10. `./scripts/check` validiert es gegen das Schema.
- `app-nav.tsx`/`nav.ts`: `MENU_GROUP`, JSX-Typ um `group` ergänzt. `NAV_ICONS` ist die Quelle des Typs und wird im Test benutzt.
- `group.test.tsx` nutzt das echte `<vos-nav>`. Es deckt AK 2 bis 4 ab: alle zehn Pfade, kein Menü ohne Recht, Gruppenseite ersetzt `/`, genau ein `aria-current` auf `/donors`. Die Workspace-devDependency `@vereinos/topbar` und das Lockfile sind passend und minimal.
- `steps.ts`: `menu()` über `vos-nav[group="finanzen"]`, `signIn` und `openMenuEntry` warten auf den Gruppennamen. Der Eintrag „Spenden“ ersetzt „Zuwendungen“ (`app.name` statt `nav.donations`). Das Nichtvorhandensein des Menüs in `mine.spec.ts` prüft jetzt `vos-nav` statt der Rolle. Das ist aussagekräftig, weil der Rollenname nun „Finanzen“ wäre.
- `spenden/gruppe.spec.ts`: `pageFetch`, kein `route.fetch`, keine erhöhten Zeitlimits. Anker, Fixtures, „Spenden“, „Mehr“, Raster, `aria-current` und Konsolenwarnung sind abgedeckt.
- `rolehints_test.go`: Die zehn lesenden Routen werden in beide Richtungen mit `routes()` abgeglichen. Texte und Zeilengrenze (je ≤ 60 Zeilen: de 60, en 60) sind geprüft.
- Hilfe: Die zusammengelegten Absätze unter „Einstellungen“ sind wörtlich erhalten und nur durch ein Leerzeichen verbunden (de und en).
- `docs/browserpruefung.md` ergänzt.

Urteil: OK
