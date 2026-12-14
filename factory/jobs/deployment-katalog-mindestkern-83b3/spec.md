# Signierter Katalog: Untergrenze für ältere Supervisoren in catalog-sign

## Ziel
Der Maintainer kann mit `scripts/catalog-sign` versehentlich einen Katalog signieren, den Installationen auf v2026.11.14 als Ganzes ablehnen, sobald ein festgelegtes Manifest neue Felder trägt (spenden: `self_service`, `core.register.address`). Danach prüft `catalog-sign` jedes Manifest mit dem echten Code der ältesten unterstützten Version, lässt unverträgliche Einträge sichtbar weg und spielt den fertigen Katalog zur Probe in genau diesen alten Supervisor ein. Ältere Installationen bekommen weiter Modul-Updates, ohne dass sie etwas Neues können müssen.

**Ist-Stand** (Worktree `870c0994`, Tag `v2026.11.14` an denselben Stellen gleich):
- `core/internal/supervisor/signedcatalog.go:143-194`: Der Supervisor liest strikt (`DisallowUnknownFields`, `format` muss 1 sein, `:155`). Für jeden Eintrag ruft er `manifest.Parse` auf (`:186`). **Ein** ungültiges Manifest macht den **ganzen** Katalog ungültig. Dasselbe steht in `docs/supervisor-schnittstelle.md:153`.
- `core/internal/manifest/manifest.go:449`: Auch das Manifest wird mit `DisallowUnknownFields` gelesen. Seit dem Tag sind neu: `provides.group`, `provides.self_service` und `provides.ledger` (`:208-214`), außerdem die Rechte `core.register.address` und `core.ledger.read` (`:36-37`). v2026.11.14 lehnt sie ab („unknown field“ bzw. „unknown core permission“, `:548`).
- Betroffen sind auf `main`: `modules/spenden/module.json` (2026.11.14, freigegeben) und `modules/finanzen/module.json` (steht in `unreleased-modules`). `packaging/module-images.json` legt **heute** nur chat 2026.11.9 und imkerei 2026.11.20 fest. Deren Manifeste sind seit dem Tag unverändert, ein Katalog von heute wäre also noch verträglich. Zum Problem wird es, sobald das nächste Release spenden festlegt.
- `scripts/catalog-sign:91-111` schreibt jedes festgelegte Manifest ungeprüft in `format: 1`. Anders als `packaging/write-catalog:59` prüft das Skript `unreleased-modules` nicht.
- Folgen auf v2026.11.14: Der Supervisor holt den Katalog nicht selbst, `catalog import` startet nur von Hand (`supervisor-schnittstelle.md:164`). Der Import endet mit Exit-Code 2 und „nothing was changed“ (`signedcatalog.go:647-680`). Der zuvor eingespielte Katalog und der Paket-Katalog gelten weiter. Ein Fehler wird also laut gemeldet und richtet keinen Schaden an, aber das ganze Paket an Modul-Updates kommt nicht an, auch eine Sicherheitskorrektur für chat nicht.
- **Kern-Updates laufen nicht über den Modul-Katalog**, sondern über `vos-upgrade` mit `release_url` und den signierten `SHA256SUMS` (`docs/installation.md:219-221`). Die Annahme im Backlog „auch das Kern-Update nicht“ stimmt deshalb nicht. Der Ausweg für eine alte Installation ist: erst den Kern aktualisieren, dann den Katalog einspielen.
- Rückweg nach einem Kern-Update: Ein alter Supervisor ignoriert einen neueren, gespeicherten Katalog mit Log und nimmt den Paket-Katalog (`signedcatalog.go:402-408`). Auch das schlägt sicher fehl.

## Umfang
- **Neue Datei `packaging/catalog-floor`**: genau eine Version `YYYY.M.N`, anfangs `2026.11.14`. Die älteste Kernversion, deren Supervisor einen signierten Katalog annehmen muss, ist dann der Tag `v<version>`. Ein Test in `packaging/` prüft die Form (wie `pins_test.go`).
- **`scripts/catalog-sign`**, jeweils vor dem Signieren:
  1. Ein Pin eines Moduls aus `unreleased-modules` ergibt Exit-Code 1, wie `write-catalog:59`.
  2. Die Quellen von `v<floor>` kommen per `git archive` nach `.cache/catalog-floor/<floor>/` (nicht in Git). Fehlt der Tag, endet das Skript mit Exit-Code 1 und dem Hinweis `git fetch --tags`.
  3. Jedes festgelegte Manifest wird mit dem `vos module validate` **dieses Tags** geprüft (`scripts/go-run go -C … run ./core/cmd/vos`). Was dort durchfällt, bleibt draußen. Das Skript meldet auf stderr ID, Version und die erste Fehlerzeile („left out: needs a core newer than <floor>“).
  4. Bleibt kein Eintrag übrig, endet es mit Exit-Code 2, und es entstehen keine Dateien.
- **Probe nach dem Signieren**: Der Supervisor des Tags führt `catalog import --dir <tmp unter .cache> --signers <allowed_signers des Tags>` aus. Scheitert das, löscht das Skript `.json` und `.sig` und endet mit Exit-Code 1. So prüft der Code, der draußen läuft, Inhalt **und** Schlüssel.
- Für Tests ersetzt `VOS_CATALOG_FLOOR_VALIDATE` bzw. `VOS_CATALOG_FLOOR_IMPORT` die beiden Befehle des Tags, wie es `VOS_CATALOG_ROOT` schon für das Repository tut. Eine Option zum Überspringen der Prüfung gibt es nicht.
- **Doku (Deutsch)**:
  - `CONTRIBUTING.md` „Katalog signieren“: Untergrenze, weggelassene Einträge, Probe.
  - `docs/supervisor-schnittstelle.md` „Signierter Katalog“: ein Absatz zur Untergrenze.
  - `docs/installation.md` „Neue Modul-Versionen ohne neues Paket“: Lehnt der Import ein Manifest ab, zuerst den Kern aktualisieren.
- Annahmen:
  - Weglassen statt Abbrechen. Sonst sperrt ein einziges neues Manifest jeden Katalog, bis die Untergrenze steigt.
  - Neuere Supervisoren bekommen ein weggelassenes Modul weiter über ihren Paket-Katalog, denn `mergeCatalogs` (`signedcatalog.go:476`) nimmt bei fehlendem signiertem Eintrag den Paket-Eintrag.
  - Supervisor, Katalog-Format, Signatur und Kern bleiben unverändert. Eine Migration ist nicht nötig.

## Nicht im Umfang
Änderungen am Supervisor-Code, `format: 2`, `requires.core`, Prüfung einzelner Einträge im Supervisor, `scripts/release`, Release-Notizen (nur ein Textvorschlag) und Kataloge Dritter.

## Akzeptanzkriterien
1. `packaging/catalog-floor` enthält `2026.11.14`. Der Test lehnt eine leere Datei, zwei Zeilen und eine Version ohne Kalenderform ab.
2. Ein Pin für ein Modul aus `unreleased-modules` ergibt Exit-Code 1. Es entsteht keine Datei (Test in `catalogsign_test.go`).
3. Ein Prüfer, der ein Manifest ablehnt, führt dazu, dass dieser Eintrag im signierten Katalog fehlt. stderr nennt ID und Version, die übrigen Einträge stehen unverändert drin, Exit-Code 0 (Test mit `VOS_CATALOG_FLOOR_VALIDATE`).
4. Lehnt der Prüfer jeden Eintrag ab, endet das Skript mit Exit-Code 2, und weder `.json` noch `.sig` existieren (Test).
5. Scheitert die Probe mit `VOS_CATALOG_FLOOR_IMPORT`, endet das Skript mit Exit-Code 1, und `.json` und `.sig` sind gelöscht (Test).
6. Fehlt der Tag `v<floor>` und ist keine Ersatz-Variable gesetzt, endet das Skript mit Exit-Code 1 und dem Hinweis `git fetch --tags`. Es wird nicht signiert (Test mit `VOS_CATALOG_ROOT` ohne Tag).
7. Echter Lauf (Test nur mit `VOS_TEST_RELEASE_SIGN` und vorhandenem Tag, sonst Handprüfung): Für `module-images.json` von heute plus einen Pin `spenden 2026.11.14` mit Platzhalter-Digest wird spenden weggelassen. chat und imkerei sind drin, und der Supervisor von v2026.11.14 übernimmt den Katalog.
8. Die bisherigen Tests von `catalogsign_test.go` und `signedcatalog_test.go` sind grün, `./scripts/check` ist grün. Verträgliche Einträge sind byte-gleich wie bisher (`format: 1`, dieselben Felder).
9. Die drei Doku-Stellen aus „Umfang“ sind ergänzt. Ein Satz für den Release-Hinweis liegt im Job als Vorschlag vor.

## Sicherheit & Datenschutz
- Die Signaturprüfung wird nicht aufgeweicht. Die Probe ist eine zusätzliche Prüfung mit dem Vertrauensanker des alten Pakets, und das Skript liest weiterhin keinen privaten Schlüssel.
- Code aus `git archive` eines Tags des eigenen Repositorys läuft im gepinnten Go-Image von `scripts/go-run`. Es kommt keine neue Abhängigkeit dazu.
- Es sind keine personenbezogenen Daten betroffen. Meldungen nennen nur Modul-ID, Version und Feldnamen.
- **Mensch-Prüfpunkt Untergrenze:** Vorschlag `2026.11.14`. Sie steigt nur per Pull Request und nur zusammen mit einem Release-Hinweis („Installationen unter X: erst Kern aktualisieren, dann Katalog einspielen“). `SECURITY.md` unterstützt formal nur die neueste Version. Die Untergrenze ist eine Zusage zur Betriebsfähigkeit, keine zu Sicherheitsupdates.
- **Mensch-Prüfpunkt Weglassen:** Ist ein sichtbares Weglassen erwünscht, oder soll das Skript lieber abbrechen? Vorschlag: weglassen (Begründung unter „Umfang“).

## Vorbild
Home Assistant und HACS: Integrationen tragen eine Mindestversion von HA, ältere Installationen sehen sie nicht als Update. Wir übernehmen das Prinzip „die alte Version entscheidet, was sie sieht“. Weil v2026.11.14 nichts Neues lernen kann, filtert hier der Herausgeber und prüft mit dem echten alten Code.

## Später
- **(c) Einzelne Einträge ablehnen:** Künftige Supervisoren verwerfen nur den ungültigen Eintrag eines **signierten** Katalogs (Log mit ID) statt des ganzen. Das ist ein Mensch-Prüfpunkt zur Sicherheit, weil sich damit ändert, was „ungültig signierter Inhalt“ bedeutet. Alten Supervisoren hilft es nicht.
- **(b) `format: 2` mit Mindest-Kernversion je Eintrag** (`requires_core` im Katalogeintrag, nicht im Manifest, denn auch ein neues Manifest-Feld lehnt v2026.11.14 ab), zusammen mit K-F2a. Übergang: `vereinos-catalog.json` bleibt in `format: 1` und wird mit der Untergrenze gefiltert, daneben kommt `vereinos-catalog-v2.json`. Neuere Supervisoren nehmen v2, alte lehnen v2 ohnehin ab (`:155`). Änderung am Katalog-Format: Mensch-Entscheidung.
- Prüfen, ob ein Supervisor nach dem Rückweg eines Kern-Updates installierte Manifeste mit neuen Feldern noch lesen kann (`ParseInstalled` liest strikt). Heute ist das unwahrscheinlich, weil der Rückweg nach höchstens etwa 150 Sekunden kommt.
- `write-catalog` und der Paket-Katalog brauchen keine Untergrenze, weil das `.deb` immer den passenden Kern mitbringt.
