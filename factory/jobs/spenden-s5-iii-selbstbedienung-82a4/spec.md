# Spenden S5-iii: „Meine Spenden“ unter „Für mich“ (provides.self_service)

## Ziel
Mitglieder ohne Recht im Modul erreichen „Meine Spenden“ (`/mine`, S5-i) bisher nur über einen Link, zum Beispiel aus der Mail „Bestätigung liegt bereit“. Seit K-S1 kann ein Modul eine Seite für alle Mitglieder anmelden. Danach findet jedes Mitglied mit Konto „Meine Spenden“ im Raster unter „Für mich“ und auf dem Schreibtisch. Wer noch nichts gespendet hat, bekommt dort einen verständlichen Leerzustand statt „Kein Zugriff“.

## Umfang
- **Manifest** `modules/spenden/module.json`: Version **2026.11.14**. Das ändert die Eingaben des Images (`Dockerfile.inputs` enthält `modules/spenden`), daher die neue Version. Additiv kommt `provides.self_service: {"path": "/mine", "name": {"de": "Meine Spenden", "en": "My donations"}}` dazu. Sonst bleibt alles gleich: keine neue Berechtigung, kein neues Recht, keine Migration. Beim Update von 2026.11.13 verlangt der Kern die Zustimmung `provides`, das ist schon vorhanden (K-S1).
- **Zugang zu `/mine` (nur Routing in `web/spenden/src/app.tsx`, `MinePage` bleibt unverändert):** Annahme: Mit K-S1 sehen alle Mitglieder den Link, die meisten sind aber keine Spender (`self = false`). Heute landen sie dann auf „Kein Zugriff“ mit dem Hinweis auf das Recht `spenden.lesen`, und das wäre irreführend. Kassenleute mit `spenden.lesen` ohne `self` bekämen „Seite nicht gefunden“. Neu: Die Route `/mine` gibt es für jede Sitzung, mit und ohne Recht. `self` entscheidet weiter nur über den Menüeintrag und darüber, ob `/` nach `/mine` umleitet. Ohne Spender zeigt `MinePage` den vorhandenen Leerzustand („Für dich sind keine Spenden erfasst.“ / „Fehlt etwas? Frag bei der Kasse …“), denn `GET /api/my` liefert dann schon heute leere Listen. Ohne Recht und ohne `self` bleibt `/` weiter „Kein Zugriff“. Kein Go-Code ändert sich.
- **Testkern:** Er bleibt unverändert. Eine Vorlage ersetzt er nur bei gleicher ID (`testcore.go`). `meinbereich` ≠ `spenden`, deshalb stehen unter `--module spenden` **beide** Einträge unter „Für mich“: „Mein Bereich“ (Vorlage) und „Meine Spenden“ (Modul unter Test, `m.Provides.SelfService` läuft schon durch). `sdk/selfservice` sucht nach dem genauen Namen und bleibt deshalb gültig.
- **Browserablauf** `web/e2e/flows/spenden/mine.spec.ts` wird erweitert: Ida öffnet nach der Anmeldung das Raster der Leiste. Unter „Für mich“ steht der Link „Meine Spenden“ mit `href` = Modul-Host + `/mine`, auf `/mine` mit `aria-current="page"`. Ein Klick darauf führt zur Seite. Das Modul selbst steht nicht unter den Apps, dazu kommt ein `vos.check`.
- **Vitest** (`web/spenden/src/mine.test.tsx` und neuer Test `selfservice.test.ts`): Routing wie oben. Das Manifest wird mit den Texten verglichen: `self_service.name.de/en` = `mine.title` aus `locales/de.json`/`en.json`, und `path` = die Route `/mine` aus `lib/nav.ts`. Vorbild ist der Gruppentest von F9.
- **README** `modules/spenden/README.md`: Der veraltete Satz „Noch nicht freigegeben … unreleased-modules“ wird ersetzt (seit b8963704 freigegeben, erstes Image mit dem nächsten Release). Der Satz „Im App-Raster … nur über einen Link“ wird ersetzt. Neuer kurzer Abschnitt „Für mich und Kernversion“ wie bei finanzen F9: Feld, Zustimmung, Mindest-Kernversion = erstes Release mit K-S1 (das erste nach 2026.11.14), ein älterer Kern oder Supervisor lehnt das Manifest ab, **nicht über einen signierten Katalog `format: 1` verteilen**, dazu der Satz für den Release-Hinweis (siehe Sicherheit).
- **Hilfe** `docs/hilfe/{de,en}/spenden-bestaetigungen.md`, Absatz „Für die Kasse“ (Zeile 60): Er sagt jetzt, dass Mitglieder die Seite unter „Für mich“ finden, und nennt die Mindest-Kernversion. Jede Seite bleibt bei höchstens 60 Zeilen, der Absatz wird ersetzt und nicht ergänzt. In `docs/hilfe/{de,en}/spenden.md` ändert sich nichts.
- **Mindest-Kernversion in Paketierungs-Tests:** Geprüft ist, dass das nicht geht. Es gibt kein Feld `requires.core`. `packaging/*_test.go` prüft nur Pins, `unreleased-modules`, Zeitstempel und Digest, und der Katalog im `.deb` ist immer der des mitgebauten Kerns. Die Mindest-Kernversion steht deshalb **nur als Text** in README, Hilfe, `sdk/pflicht-endpunkte.md` (schon da) und im Release-Hinweis. `packaging/` bleibt unverändert, `module-images.json` schreibt das Release.

## Nicht im Umfang
`MinePage`, `GET /api/me`, `GET /api/my` und die Bedeutung von `self` bleiben, wie sie sind. Außerdem nicht im Umfang: Testkern, Vorlage, `sdk/`, Kern, `packaging/`, `scripts/catalog-sign`, `requires.core`, Kachel-Daten oder Zähler für „Für mich“ und eine Mail-Änderung (der Link `/mine` bleibt).

## Akzeptanzkriterien
1. `vos module validate modules/spenden/module.json` ist grün. Version `2026.11.14`, `provides.self_service` genau wie oben, `permissions` und `provides.rights` unverändert gegenüber 2026.11.13. Die höchste Modul-Migration bleibt dieselbe.
2. Vitest: Name de/en und Pfad im Manifest stimmen mit `mine.title` und der Route `/mine` überein.
3. Vitest (`mine.test.tsx`): Ohne Recht und ohne `self` zeigt `/mine` die Überschrift „Meine Spenden“ und den Leerzustand, `/` zeigt weiter „Kein Zugriff“. Mit `spenden.lesen` ohne `self` zeigt `/mine` den Leerzustand und das Menü hat keinen Eintrag „Meine Spenden“. Die bestehenden Fälle mit `self` bleiben grün.
4. `./scripts/browsercheck --module spenden` ist grün (360 px/Desktop, hell/dunkel, axe, CSP), auch mit `spenden/mine` samt dem neuen Schritt „Für mich“ (AK oben unter Browserablauf) und mit `sdk/selfservice`, `sdk/group` und `sdk/nav`.
5. README und beide Hilfe-Seiten nennen „Für mich“, die Zustimmung beim Update und die Mindest-Kernversion. Der Satz für den Release-Hinweis steht in README und `build.md`. Die Hilfe-Seiten haben höchstens 60 Zeilen, `i18ncheck` ist grün.
6. `./scripts/check` ist grün (`# skipped 0`).

## Sicherheit & Datenschutz
- Es kommen keine neuen Rechte, Berechtigungen oder Daten dazu und keine Migration. Der Eintrag ist nur ein Link, die Daten schützt weiter `GET /api/my` (Sitzungs-sub → Register → Mitglied → Spender). Für Nicht-Spender, Nicht-Mitglieder und Gäste liefert es leere Listen, so wird nicht verraten, ob Daten existieren. Dass `/mine` jetzt für jede Sitzung erreichbar ist, legt deshalb nichts offen.
- Neu für alle Mitglieder sichtbar ist, dass der Verein das Modul Spenden installiert hat (siehe `sdk/topbar.md`). Deshalb gilt die Zustimmung `provides` beim Update.
- **Rückwärts:** Bisher gibt es kein veröffentlichtes Image von spenden, kein Pin, und in keinem Release war spenden enthalten. Über das `.deb` bekommt also nur ein Kern mit K-S1 das Modul. Gefährlich wäre ein **signierter Katalog `format: 1`** mit diesem Manifest: Ältere Supervisoren lehnen dann den **ganzen** Katalog ab (`manifest.Parse`, unbekanntes Feld). Dasselbe gilt schon für finanzen F9 (`provides.group`).
- **Satz für den Release-Hinweis** (als Vorschlag, der Mensch prüft ihn): „Spenden (ab 2026.11.14) meldet ‚Meine Spenden‘ unter ‚Für mich‘ an und braucht einen Kern ab diesem Release (erstes mit K-S1); ältere Kerne und Supervisoren lehnen das Manifest ab. Nicht über einen signierten Katalog an ältere Installationen verteilen. Beim Update stimmt die Verwaltung der Änderung ‚provides‘ zu.“

## Bedienung
Es gibt keinen Assistenten. Neue Texte kommen nicht hinzu: Die Namen stehen im Manifest und entsprechen `mine.title`, der Leerzustand ist schon vorhanden. „Für mich“ in der Leiste und auf dem Schreibtisch kommt vom Kern (K-S1).

## Vorbild
Home Assistant Add-ons mit `panel_admin: false`: Das Add-on meldet sein Panel an, der Supervisor zeigt nur den Eintrag, und die Rechte prüft das Add-on selbst. Diese Trennung übernehmen wir unverändert aus K-S1.

## Später
- Eine Sperre in `scripts/catalog-sign` (oder ein Test), die Manifeste mit `provides.self_service`/`provides.group` in einem Katalog `format: 1` ablehnt, oder gleich `format: 2`. Das betrifft auch F9.
- Ein maschinenlesbares Feld für die Mindest-Kernversion (`requires.core`, mit K-F2).
- Kachel-Daten für „Für mich“, etwa „1 neue Bestätigung“.
