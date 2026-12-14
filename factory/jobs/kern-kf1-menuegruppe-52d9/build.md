## Runde 1
Status: FERTIG
Commits: 37952a90 core: menu group "Finanzen" via provides.group (K-F1)
Geändert:
- `sdk/module.schema.json` – nur neue Eigenschaft `provides.properties.group`, wörtlich aus der Spec (keine weitere Schemaänderung, wegen K-F3 `provides.ledger`).
- `core/internal/manifest/group.go` (+ `manifest.go`) – `Provides.Group *GroupProvides`, `validateGroup` (ID-Muster, 1–6 Seiten, Pfad-Muster/≤200, kein `//`, kein `..`-Segment, Pfade eindeutig, Label de/en per `validLabel` ≤40, Icon aus `GroupIcons`, order 0–999), `dropInvalidGroup` in `ParseInstalled` → `"provides.group"`.
- `core/internal/menugroup/` – neues Paket mit der festen Gruppe `finanzen` (Anker `finanzen`, Finanzen/Finances).
- `core/internal/ingress/routes.go`, `core/cmd/vos-core/main.go` (`topbarModules`), `modules_reload.go` (`buildSnapshot` mit Logger) – Gruppe aus dem gespeicherten Manifest bis in `topbar.Module`; keine Migration.
- `core/internal/topbar/topbar.go` – `NewModuleSet(mods, log)` baut die Gruppen vor (Anker zuerst, dann nach Namen, Seiten nach `order` stabil; unbekannte Gruppen-ID → `slog.Warn` mit Modul- und Gruppen-ID), Antwort additiv `groups` (immer vorhanden, ggf. `[]`), gefiltert über dieselbe Sichtbarkeitsliste wie `modules`.
- `sdk/contracts/topbar.v1.json`, `sdk/topbar.md`, `sdk/nav.md`, `docs/architektur.md`, `docs/browserpruefung.md` – `groups`, Ereignis `vos-topbar-groups`, Eigenschaft `groups`, Attribut `group`, fremde Hosts, Datenschutz-Absatz (Gruppe verrät, dass `finanzen` installiert ist), neuer Ablauf `sdk/group`.
- `web/topbar/src/data.ts` – `parseTopbar` liest `groups` streng (ID-Muster, `safeUrl`, bekannte Icons, Gruppe ohne gültige Seite fällt weg), `GROUPS_EVENT`, `localized`.
- `web/topbar/src/topbar.ts` – Gruppenkachel statt Einzelmodulen im Raster, markiert bei `current` aus der Gruppe; Ereignis nach jedem erfolgreichen Laden; Getter `groups`.
- `web/topbar/src/nav.ts` – Attribut `group`, Listener am `document`, Eigenschaft `groups` der Leiste beim Verbinden; `groupEntries`/`mergeEntries`/`groupHref` (https, http nur auf http-Seite); fremder Host → kein `vos-nav-navigate`.
- `sdk/testdata/group/{finanzen,gruppentest}.json`, `core/cmd/vos-testcore/group.go` (+ `testcore.go`, `main.go` Option `-group`, `selftest.go` Route `/group/…`), `Dockerfile`/`.dockerignore` (kopiert `sdk/testdata/group` nach `/group`), `scripts/browsercheck` (`-group /group`) – Fixtures und Prüfseite.
- `web/e2e/flows/sdk/group.spec.ts` – neuer Ablauf.
- Tests: `manifest/group_test.go` (Tabellentest inkl. Schema-Abgleich und ParseInstalled), `menugroup_test.go`, `topbar/group_test.go` (AK 3–6, Warnung, Vertrag, Icons), `ingress/routes_test.go`, `vos-core/topbar_modules_test.go`, `vos-testcore/group_test.go`, `browsercheck_test.go`, vitest in `data.test.ts`, `topbar.test.ts`, `nav.test.ts`.

Prüfungen:
- `./scripts/check` – grün (Go, vitest alle Pakete, `# skipped 0`).
- `./scripts/browsercheck` (Imkerei, alle Abläufe inkl. `sdk/group` und `sdk/nav`) – grün, 120/120.
- `./scripts/browsercheck --core` – grün, 156/156.
- Zusätzlich `./scripts/browsercheck --module finanzen --flow sdk/group` – grün 4/4 (Kollision Modul unter Prüfung = Fixture-ID).

Review-Punkte: – (Runde 1)

Hinweise für Reviewer:
- **Modul-Images:** nicht betroffen. Geändert sind nur `web/topbar/src` (nicht in den `Dockerfile.inputs`, die nur `web/topbar/package.json` führen), `sdk/module.schema.json`, `sdk/contracts`, `sdk/testdata` (per `!sdk/**/testdata/**` ausgenommen). `web/ui`, `web/package.json`, Lockfile, `go.mod` unverändert; keine Modulversion, nichts unter `packaging/`. Betroffen ist nur das Testkern-Image der Browserprüfung (kein Release-Bestandteil).
- **Abweichung von der Spec (strenger):** Go prüft Labels zusätzlich mit `validLabel` (nicht nur Leerzeichen, keine Steuer-/Formatzeichen wie Bidi-Overrides), das Schema bleibt wörtlich; die Testfälle sind dort als „Schema sieht das nicht“ markiert. Unbekannte Felder in Gruppe/Seite/Label lehnt schon der Decoder ab (wie bei `provides.setup`), `ParseInstalled` scheitert dann insgesamt.
- **Warnung bei unbekannter Gruppe** kommt beim Bau des `ModuleSet` (Start, Reload), nicht je Anfrage. Dafür bekam `topbar.NewModuleSet` einen Logger-Parameter und `buildSnapshot` einen Logger.
- **Testkern:** Die Fixtures laufen in jedem Modul-Lauf mit (Kachel „Finanzen“ im Raster, ohne Rechte sichtbar für Anna, nicht für Gäste). Ist das Modul unter Prüfung selbst `finanzen`, behält es seinen Host und übernimmt nur die Gruppe der Fixture (`TestGroupFixturesWithTheAnchorUnderTest`, Lauf oben grün). Die Prüfseite läuft am Host `gruppentest-test2345`; ihr eigener Link `/group/` ist doppelt zur Gruppenseite „Gruppentest“.
- Das Menü prüft die Gruppendaten aus dem Ereignis noch einmal selbst (eine Seite kann das Ereignis fälschen); unbekannte Icons zeigen dort den Anfangsbuchstaben, die Leiste verwirft solche Seiten schon vorher.
- `groups` steht immer in der Antwort (leer `[]`), analog zu `modules`.

## Runde 2
Status: FERTIG
Commits: de1de241 topbar: group menu marks its page, names the group (K-F1 review)
Geändert:
- `web/topbar/src/nav.ts` – `currentPage` markiert die Gruppenseite der aktuellen Adresse selbst (gleiche Origin, längster Pfadpräfix, segmentweise), wenn kein Kind `aria-current` trägt; `groupName`; das `<nav>` heißt mit Gruppe wie die Gruppe, in der Rail steht der Name darüber (`aria-hidden`, weil das `aria-label` ihn trägt), in der Bar nicht; beim erneuten Verbinden ohne Leiste bleiben die zuletzt gemeldeten Gruppen erhalten.
- `web/topbar/src/nav-styles.ts` – Rail als Spalte, Klasse `.group-title` (nur Tokens).
- `web/topbar/src/topbar.ts` – Gruppenkachel nur, wenn die Seiten der Gruppe aus mindestens zwei Modulen kommen; einmaliges `console.warn` (nur Modul- und Gruppen-ID), wenn das Modul aus `current` in einer Gruppe ist und die Seite kein `<vos-nav group="…">` hat.
- `web/topbar/src/{nav,topbar}.test.ts` – Tests für Selbstmarkierung, Präfixregel, Gruppenname/Rail/Bar bei 360 px, Einzelmodul-Gruppe, Warnung.
- `web/e2e/flows/sdk/group.spec.ts` – Menü heißt „Finanzen“, Name nur in der Rail sichtbar; neuer Schritt: Klick auf „Kassenbericht“ (anderer Host, kein eigenes Kind markiert ihn) → Menü markiert ihn selbst.
- `sdk/nav.md` – aktive Gruppenseite, Name der Gruppe, Neuladen bei fremden Hosts, Verhalten beim Laden; Abschnitt „Pflicht für Module einer Gruppe“ mit 1–3 Seiten je Modul und Checkliste F9/B9/S7/EA7.
- `sdk/topbar.md` – Gruppenkachel erst ab zwei Modulen, Pflicht und Konsolenhinweis.
- `core/cmd/vos-testcore/testcore.go` – Kommentar zu `bar[0]`.
- `JOB/spec.md` – „Nachtrag Runde 2“.
Prüfungen: ./scripts/check – grün (`# skipped 0`); ./scripts/browsercheck – grün 120/120 (inkl. sdk/group, sdk/nav); ./scripts/browsercheck --core – grün 156/156.
Review-Punkte:
- UX 1 (mittel, aktive Seite + Gruppenüberschrift): behoben. Die Überschrift kommt aus `groups[].name` des Kerns (de/en), es gibt keinen neuen festen Text. Ab 600 px steht sie über der Rail. Bei 360 px fehlt sie sichtbar und steckt nur im `aria-label` des `<nav>`, damit die Einträge ihren Platz behalten (Screenshot mobile: 4 Einträge ohne Verlust). In „Mehr“ steht weiter „Mehr“ als Titel; die Gruppe nennt dort schon das `<nav>`.
- UX 2 (mittel, Sackgasse): behoben. Die Einzelkachel fiel schon bisher nur weg, wenn die Gruppe Seiten des Moduls enthält (`grouped` aus `pages[].module`). Die Pflicht steht jetzt in sdk/nav.md und sdk/topbar.md, dazu die Checkliste und `console.warn` der Leiste. `vos module validate` prüft das nicht, weil es die Oberfläche nicht sieht.
- UX 3 (niedrig, Konto sieht nur ein Modul): behoben, und zwar im Raster der Leiste mit der Regel „Gruppe erst ab zwei sichtbaren Modulen“. Das ist die einfachere Variante: Die Leiste kennt den Anker nicht, die Antwort des Kerns bleibt wie in AK 4, und das Menü des Moduls bekommt die Gruppe weiter. Zusätzlich steht in sdk/topbar.md, dass „Finanzen“ mehrere Finanzmodule bündelt.
- UX 4 (niedrig, 1–3 Seiten): in sdk/nav.md aufgenommen.
- UX 5 (niedrig, Gruppensymbol): laut Spec „Später“, keine Änderung.
- UX 6 (niedrig, Layoutsprung): begründet nicht umgesetzt. Die Seitenabstände stehen schon mit dem ersten eigenen Kind (die Checkliste verlangt die eigene Startseite als Kind), daher springt die Seite nicht. Nur die Einträge im Menü ordnen sich nach dem Laden einmal neu. Platz für unbekannte Gruppenseiten lässt sich nicht verlässlich reservieren: Die Eigenschaft `groups` der Leiste ist vor dem Laden `[]` und von „keine Gruppe“ nicht zu unterscheiden. Das Verhalten ist in sdk/nav.md beschrieben.
- UI 1 (niedrig, fremde Hosts laden neu): in sdk/nav.md erwähnt, kein Symbol.
- UI 2/3 (niedrig): ohne Handlungsbedarf (Gruppensymbol ist „Später“, „Mehr“ ist bestehende Logik).
- Code 1 (niedrig, Warnung bei Reload): ohne Änderung, wie das Review empfiehlt.
- Code 2 (niedrig, `bar[0]`): Kommentar ergänzt.
Hinweise für Reviewer:
- Nur additiv: keine Änderung an der API, am Schema oder an Ereignissen. Neu ist nur Verhalten im Menü und im Raster. `aria-label` des Menüs ist mit Gruppe der Gruppenname und hat damit Vorrang vor dem Attribut `label`. Das steht in der Tabelle in sdk/nav.md.
- Selbstmarkierung nur, wenn kein Eintrag aktiv ist. Ein Kind mit `aria-current`, auch eines außerhalb der Gruppe, geht vor.
- `console.warn` kommt einmal je Leiste, nach dem ersten erfolgreichen Laden, ohne Verzögerung. Ein Menü, das erst später ins DOM kommt, kann also einen unnötigen Hinweis auslösen. Das ist nur eine Warnung, kein Fehler, und die Browserprüfung zählt nur Konsolenfehler.

## Merge mit main
Commits: 63802dc3 Merge branch 'main' into factory/kern-kf1-menuegruppe-52d9
Konflikte: `core/internal/manifest/manifest.go` (Feld `Provides.Group` und `Provides.Ledger` beide behalten, `validateGroup` und `validateLedger` beide aufgerufen), `docs/architektur.md` (Absätze „Menügruppen“ und „Buchungsvorschläge“ beide behalten). `sdk/module.schema.json` automatisch gemergt: `provides.properties` enthält `group` und `ledger`; `$defs/label` weiterhin 6 Verweise, `TestLabelPatternOnce` unverändert. Keine inhaltliche Änderung.
Prüfungen: ./scripts/check – grün (`# skipped 0`); ./scripts/browsercheck – grün 148/148 (inkl. sdk/group, sdk/nav); ./scripts/browsercheck --core – grün 248/248.
