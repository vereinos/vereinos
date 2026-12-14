## Runde 1
Status: OK
Commits: c5b81d30 core: self-service pages for members under "For me" (K-S1)
Geändert:
- core/internal/manifest/selfservice.go (neu), manifest.go – Typ `SelfService`, Prüfung (Pfad über `ValidSetupPath`, Namen über `validLabel`, 1–40 Zeichen), `ParseInstalled` lässt ungültiges Feld weg und meldet `provides.self_service`; selfservice_test.go Tabellentest inkl. Schema-Abgleich und alle `modules/*/module.json`.
- sdk/module.schema.json – `provides.self_service` additiv (additionalProperties false, required path/name).
- core/cmd/vos/module_validate_test.go (neu) – `vos module validate` nimmt `/mine` an, lehnt `mine`, `//x`, `/a/../b`, `/a.b`, `https://x` ab.
- core/internal/access/access.go + selfservice_test.go – `SelfServiceViewer` (Guest + HasMember), `SelfServiceVisible` fail-closed.
- core/internal/roles/roles.go + guesthosts_test.go – `HasMember` (eine Abfrage `member_id IS NOT NULL`).
- core/internal/topbar/topbar.go + selfservice_test.go – `Module.SelfService`, `ModuleSet` baut Einträge einmal (Reihenfolge = Modulname), `Response.SelfService` (`selfService`); HasMember höchstens einmal je Anfrage und nur wenn ein ausgeliefertes Modul das Feld hat; Fehler → leere Liste + Warnung ohne Konto-ID. `Rights` verlangt jetzt `HasMember` (Fakes in topbar-Tests ergänzt).
- core/internal/ingress/routes.go, core/cmd/vos-core/main.go (+ Tests) – Feld läuft über `ingress.Module` → `topbarModules` (modules_reload.go nutzt das schon, keine Änderung nötig).
- sdk/contracts/topbar.v1.json – `selfService` additiv.
- core/internal/supervisor/update_test.go, update_consent_test.go – Zustimmung: hinzufügen/ändern ohne Zustimmung `CodeConsentRequired`, `consentChanges` = `[provides]`, mit `["provides"]` durch. Keine Codeänderung im Supervisor.
- core/internal/desk/tiles_test.go – PUT speichert `core.selfservice`.
- web/topbar: data.ts (`parseSelfService` streng: safeUrl, ID, Name de/en), topbar.ts (h3 „Für mich“ + Kachel-Liste mit aria-labelledby, nur ohne Gast; Leerhinweis „Noch keine weiteren Apps“ entfällt bei Einträgen; Markierung nur, wenn das Modul oben keine eigene Kachel hat), styles.ts (.section-title), locales de/en `forMe`, Tests.
- web/app: lib/desk.ts (`getModules` liefert {modules, selfService}, `selfServiceTile`, `mergeTiles` mit optionaler Kachel `core.selfservice`), pages/home.tsx, components/desk-tiles.tsx (list-Kachel ohne Link/Überschrift, wenn url/Titel leer), locales `desk.tiles.selfService`, `modules.update.provides` ergänzt; Tests in pages/desk.test.tsx.
- Testkern: core/cmd/vos-testcore/selfservice.go (neu, Fixture-Loader + Prüfseite `/selfservice/`), testcore.go (`SelfServiceDir`, Modul unter Test ersetzt gleichnamige Fixture, `HasMember`: anna/ida/kai), main.go (`-selfservice`), selftest.go (Route), Dockerfile/.dockerignore (`/selfservice`), scripts/browsercheck (`-selfservice /selfservice`), Tests selfservice_test.go + browsercheck_test.go.
- sdk/testdata/selfservice/meinbereich.json (neu) – eigenes Recht `meinbereich.lesen` (hält niemand → nicht im Raster), `self_service /selfservice/` „Mein Bereich/My area“; ID kollidiert mit keinem Modul (Test).
- web/e2e/flows/sdk/selfservice.spec.ts (neu) – Ida öffnet über „Für mich“ die Prüfseite, dort Kachel markiert; Tom (Gast) sieht kein „Für mich“.
- Doku: sdk/pflicht-endpunkte.md (Abschnitt „Selbstbedienung (optional)“ mit Mindest-Kernversion), sdk/topbar.md (Raster, Feld, Datenschutz), docs/schreibtisch.md (Kachel `core.selfservice`), docs/architektur.md (Spiegelpunkt), docs/hilfe/{de,en}/module.md (Abschnitt „Für mich“ `#fuer-mich`, Update-Text ergänzt; zwei Absätze in „Einstellungen des Moduls“ zusammengelegt, weil die Hilfe-Seite höchstens 60 Zeilen haben darf), docs/browserpruefung.md (Fixture + Ablauf).
Prüfungen:
- ./scripts/check – grün, `# skipped 0`.
- ./scripts/browsercheck --flow sdk/selfservice – grün 4/4 (desktop/mobile × hell/dunkel); axe-Hinweise „ungeprüft 3“ nur als Hinweis.
- ./scripts/browsercheck --module spenden – grün 44/44 (inkl. sdk/group, sdk/nav, sdk/selfservice).
- ./scripts/browsercheck --module finanzen – grün 52/52.
- ./scripts/browsercheck --core – grün 156/156 (248 Tests).
- Alle Läufe nacheinander, keine Wiederholung nötig.
- Keine Migration (höchste bleibt 0053), keine neue Berechtigung.
Modul-Images: Keine Versionsanhebung nötig. Geändert wurden in web/topbar nur src/ und Locales, in web/ui nichts. Die Dockerfile.inputs von chat und imkerei (Pins chat 2026.11.9, imkerei 2026.11.20) enthalten nur web/topbar/package.json und web/ui/src, keins davon hat sich geändert. Abgleich aller modules/*/Dockerfile.inputs mit den geänderten Pfaden ergab keinen Treffer. Digest und SOURCE_DATE_EPOCH bleiben gleich. packaging-Tests grün.
Review-Punkte: – (Runde 1)
Hinweise für Reviewer:
- `topbar.Rights` hat jetzt `HasMember` (Compile-Zeit-Sicherheit statt Typ-Assertion); roles.Service erfüllt beides.
- Ein Fehler bei der Mitgliedsprüfung führt nicht zu 500, sondern zu leerem `selfService` (fail closed, Rest der Leiste bleibt). Log nur mit err, ohne Konto-ID.
- Sortierung „nach Modulnamen“ nutzt die bestehende Sortierung des ModuleSet (deutscher Name).
- Kachel „Für mich“: Name ohne Link, keine Unterzeile; Zeilen-Titel = Seitenname (de/en, Fallback wie deskText).
- Für alle Mitglieder-Konten (anna/ida/kai) steht im Testkern jetzt in jedem Lauf „Für mich – Mein Bereich“ im Raster; die Module bleiben unverändert.
- AC3: der Supervisor-Fehler meldet `CodeConsentRequired`; dass `provides` die Änderung ist, belegt `TestConsentChanges` (`consentChanges` = `[provides]`).

## Mensch-Prüfpunkt
- Zustimmungstext beim Update (`modules.update.provides`, de): „Ändert, was es VereinOS anbietet (eigene Rechte, Benachrichtigungen, Kacheln, Zähler, Exporte, Seiten für alle Mitglieder).“ (en: „Changes what it offers VereinOS (rights of its own, notifications, tiles, counters, exports, pages for all members).“) Die Zustimmungspflicht selbst ergibt sich wie bisher aus `provides`.
- Leiste: Überschrift im Raster „Für mich“ (en „For me“), Kacheln mit Anfangsbuchstabe und Seitennamen aus dem Manifest.
- Schreibtisch: Kachel `core.selfservice` „Für mich“ (en „For me“), Zeilen = Seitennamen mit Link.
- Neuer Punkt in docs/architektur.md (Abschnitt 4), wörtlich:

- **Selbstbedienung („Für mich“):** Ein Modul meldet unter `provides.self_service` genau eine Seite für alle Mitglieder an (Pfad unter seiner Adresse, Name de/en). `GET /api/v1/topbar` liefert sie additiv als `selfService`, nur für ausgelieferte Module und nur für Konten mit Mitglied, die keine Gäste sind (`access.SelfServiceVisible`, eine Stelle, Fehler ergibt nichts); Leiste („Für mich“ im Raster) und Schreibtisch (Kachel `core.selfservice`) zeigen nur einen Link. Der Eintrag gewährt kein Recht: Die Seite prüft das Mitglied selbst ([Pflicht-Endpunkte](../sdk/pflicht-endpunkte.md#selbstbedienung-optional)). Keine Migration, keine neue Berechtigung; eine neue oder geänderte Seite ist beim Update zustimmungspflichtig (`provides`).
