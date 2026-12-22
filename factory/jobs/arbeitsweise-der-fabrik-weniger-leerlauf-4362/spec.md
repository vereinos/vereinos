# Prüfungen schneller machen, ohne eine wegzulassen

## Ziel
Jeder Pull Request wartet heute rund eine Viertelstunde oder länger auf den Pflicht-Check. Danach geht es deutlich schneller, und jede Prüfung von heute läuft weiter. Drei Teile, drei Pull Requests: Testdatenbank kopieren statt neu bauen (1), Check auf GitHub parallel (2), weniger Leerlauf in der Fabrik (3).

**Selbst gemessen am 2026-12-22, main 69386db7:**

| Was | Wert |
|---|---|
| Check auf GitHub, letzte 40 grüne Läufe | Median 18,9 min, Spanne 14,3–25,9 (Beratersitzung: 16,7; andere Auswahl) |
| davon Go-Tests / Web-Teil (zwei Läufe) | 4:45 und 7:26 / 7:07 und 10:15 min |
| `go test -count=1 ./...`, 4 Kerne, lokal | 3:49 min; 151 Pakete grün, 0 rot; 16.417 Testnamen mit Untertests, davon 81 übersprungen |
| Anteil `migrate` an der CPU-Zeit | finanzen/store 84 %, core/auth 86 %, vos-core 81 % |
| Wegwerf-Versuch: nur `storetest.New` und `open` in finanzen/store kopieren eine Vorlage, `store.Open` unverändert | 1:47 min, 151 grün, 0 rot |

Die drei roten Pakete der Beratersitzung waren hier grün. Der Web-Teil ist auf GitHub der längste Block; ihn verkürzt erst Teil 2.

## Umfang
**Ablauf:** Dieser Job baut nur Teil 1. Teil 2 und 3 werden eigene Jobs mit dieser Spec als Vorlage, weil ein Fabrik-Job genau einen Branch und einen Pull Request hat. Jeder Merge braucht ein eigenes Ja des Maintainers.

**Teil 1 – Datenbankvorlage (sofort)**
- Je Testprogramm einmal: Datenbank vollständig migrieren, schließen, Datei in den Speicher lesen. Jeder Test bekommt eine Kopie (Rechte 0600) in seinem `t.TempDir()` und öffnet sie mit dem normalen `store.Open`. Das Öffnen prüft also weiter Version und (im Kern) Prüfsummen.
- **WAL:** Kopiert wird erst nach `Close`. Liegt danach noch eine nicht leere `-wal`-Datei da, bricht die Testhilfe mit Fehler ab.
- **Die Vorlage enthält nur, was die Migrationen hinterlassen.** `Open` schreibt in manchen Modulen mehr: beitraege und spenden eine zufällige `epoch` in `ledger_state`, finanzen `settings.created_at`, mit Schlüssel dazu `key_check`. Käme das in die Vorlage, teilten sich alle Tests dieselbe Kennung und Uhrzeit. Diese Daten schreibt deshalb erst das `Open` des einzelnen Tests.
- Kern: `core/internal/store/storetest` (`New` behält die Signatur, dazu eine Hilfe für einen vorgegebenen Pfad). Module beitraege, chat, finanzen, imkerei, spenden: je eine eigene Testhilfe im Modul, ohne Kern-Pakete und ohne Erweiterung von `sdk/`. Die Store-Tests liegen im Paket `store` selbst; die Hilfe darf dort keinen Importkreis erzeugen.
- Direkte `Open`-Aufrufe in Tests umstellen, wenn nur eine leere, fertige Datenbank gebraucht wird. Nicht umgestellt: Tests für Migrationen, alte Datenbanken, `ErrSchemaTooNew`, Dateirechte, erneutes Öffnen, Backup und Wiederherstellung. `build.md` listet die bewusst belassenen Stellen mit Grund.

**Teil 2 – Check parallel (Bau erst nach dem Merge von Baustein 1, `faehigkeiten-im-manifest-vertrag-2-8acd`)**
- `scripts/ci [Teil]`, ohne Argument alles wie heute, unbekannter Teil = Exit 2. `scripts/check` bekommt dafür die Teile `go` und `extras`; ohne Argument unverändert.

| Teil | Inhalt |
|---|---|
| `go` | gofmt, vet, Tests (Wurzel, `sdk`, `templates/module`) |
| `extras` | Fuzz, Host-Tests, `fab scan` (alle drei), Manifeste, i18n, `sh -n`, shellcheck, dazu alles aus Baustein 1 |
| `windows` | vet und Bau für Windows |
| `web-app` | ui, topbar, app, e2e: Typen, Tests, `e2e unit`, Bau |
| `web-module` | die fünf Modul-Oberflächen: Typen, Tests, Bau |

- `check.yml`: ein Job je Teil, dazu der Sammeljob `check` (Name bleibt) mit `needs` auf alle Teile und `if: always()`. Grün nur, wenn jedes Ergebnis `success` ist.
- **Baustein 1 bleibt vollständig:** der Schritt `history` (`git fetch -q --filter=blob:none --unshallow origin`) vor `scripts/ci`, `VOS_REQUIRE_GIT_HISTORY: "1"`, `check-published-digests` und `TestPublishedDigestsMatchHistory`. Sie laufen in `extras`. Das Tag aus `packaging/catalog-floor` wird in `go` und `extras` geladen. Vor dem Bau `scripts/check` und `check.yml` auf main neu lesen; maßgeblich ist der gemergte Stand.
- `packaging/workflow_test.go`: Jeder Teil von `scripts/ci` steht im Workflow und im `needs` des Sammeljobs; jedes Paket aus `web/pnpm-workspace.yaml` gehört zu genau einem Web-Teil. `TestCheckWorkflowHistory` vergleicht heute die erste Fundstelle im Text; er wird auf den Job `extras` bezogen, nicht abgeschwächt.
- Unverändert: kein Cache, keine fremden Actions, keine Pfadfilter, `permissions: contents: read`, Lauf auf main nach dem Merge. `CONTRIBUTING.md` nennt die Teile.

**Teil 3 – Arbeitsweise**
- `factory/tools/land --files`: Sind alle geänderten Dateien `*.md` unter `factory/`, entfällt lokal `./scripts/check`; das Werkzeug sagt das. Alles andere, auch gemischte Aufrufe und `land <Branch>`, prüft wie heute. `pr_scan_files` und `scan_history` laufen immer vor dem Push, GitHub macht den vollen Check vor dem Merge. `factory/README.md` und Tests in `TestPRFlow` ziehen mit.
- Texte wie im nächsten Abschnitt. Danach einmalig per `land --files`: erledigte Zeilen (heute 440) ins Archiv und der Satz zu niedrigen Befunden im Kopf von `factory/backlog.md`. Das geht nicht im Job-Branch, weil `merge-job` das Backlog aus dem Hauptcheckout nimmt.

### Wortlaut für Teil 3 (gilt erst nach dem Ja des Maintainers)
**`.claude/skills/factory/SKILL.md`**
1. Schleife, Schritt 1. Alt: „… mit blockierenden Fragen → `needs-human`, Note „Spec hat offene Fragen“, Ende.“ Neu, angehängt: „Lege dem Maintainer alle Fragen einer Spec in **einem** Paket vor, jede mit Empfehlung, nicht einzeln nacheinander.“
2. Schleife, Schritt 4. Alt: der ganze Absatz „**Kleinkram sofort beheben** (Regel des Maintainers vom 2026-11-03): … landet als Folge im Backlog.“ Neu: „**Niedrige Befunde** (Regel des Maintainers vom 2026-12-22, lockert die vom 2026-11-03): Gibt es ohnehin eine Nacharbeitsrunde, behebt der builder darin auch alle Befunde „niedrig“, die nur Texte, Übersetzungen, toten Code, Kommentare, Benennung oder Doku betreffen. Bleiben am Ende nur Befunde „niedrig“, startest du dafür **keine** eigene Runde: Sie kommen als eine Zeile „Folgen aus <id>: …“ ans Ende des Backlogs und gehen in den nächsten Sammeljob. **Ausgenommen** sind Befunde zu Sicherheit, Datenschutz oder Rechten, gleich aus welchem Review: Sie werden vor dem Merge behoben, notfalls in einer kurzen Runde (builder, danach `reviewer-code` und `reviewer-security`).“
3. „Kleinkram ohne Job“, am Ende anfügen: „Ändert `--files` nur `*.md` unter `factory/`, läuft lokal nur die Prüfung auf Privates; den vollen Check macht GitHub vor dem Merge.“
4. Letzter Absatz. Alt: „… und bringst sie mit dem Backlog per `factory/tools/land --files factory/stand.md factory/backlog.md -m "…"` nach `main`.“ Neu: „… und verschiebst die erledigten Zeilen (`- [x]`, Job auf dem Board `merged`) wortgleich aus `factory/backlog.md` nach `factory/backlog-archiv.md`. Alles zusammen bringst du mit **einem** Aufruf nach `main`: `factory/tools/land --files factory/stand.md factory/backlog.md factory/backlog-archiv.md -m "…"`. Während der Sitzung gibt es keinen Pull Request je Zeile: Backlog-Zeilen reisen mit dem nächsten `merge-job` oder warten bis zum Sitzungsende.“

**`.claude/agents/builder.md`** (im Auftrag nicht genannt, sonst widersprechen sich die Regeln), Schritt 2. Alt: „… Benennung oder Doku betreffen – sie sollen nicht als Folge im Backlog landen.“ Neu: „… Benennung oder Doku betreffen, und jeden Befund zu Sicherheit, Datenschutz oder Rechten, gleich welcher Stufe.“

**`docs/projektfuehrung.md`**
1. „Feste Regeln“, **Fabrik**, am Ende anfügen: „Nur niedrige Befunde lösen keine eigene Nacharbeitsrunde aus, sie gehen in den nächsten Sammeljob; Befunde zu Sicherheit, Datenschutz und Rechten werden immer vor dem Merge behoben (Entscheidung vom 2026-12-22). Fragen zu einer Spec kommen gebündelt und mit Empfehlung.“
2. **Release-Umfang zuerst**. Alt: „„Später“-Ideen aus Specs und niedrige Review-Befunde kommen nicht automatisch ins Backlog (Ideen nach [`factory/ideen.md`](../factory/ideen.md), Kleinkram behebt der Builder im selben Job).“ Neu: „„Später“-Ideen aus Specs kommen nicht automatisch ins Backlog, sondern nach [`factory/ideen.md`](../factory/ideen.md). Niedrige Review-Befunde stehen gesammelt am Ende des Backlogs, eine Zeile je Job, für den nächsten Sammeljob.“
3. „Das darf Claude ohne Rückfrage“. Alt: „Backlog, `ideen.md`, Nachprüfung und Entscheidungen pflegen.“ Neu, angehängt: „Änderungen daran landen gesammelt, einmal am Sitzungsende oder mit dem nächsten Job. Erledigte Zeilen wandern nach `factory/backlog-archiv.md`.“

## Nicht im Umfang
Änderungen an `store.Open`, Migrationen oder anderem Produktivcode. Security- und Code-Review, Lauf auf main nach dem Merge, Fuzz-Dauer und Prüfung auf Privates bleiben, wie sie sind. Keine Tests streichen, zusammenlegen oder auf `t.Parallel` umstellen.

## Akzeptanzkriterien
**Teil 1**
1. `git diff --name-only main...HEAD` zeigt nur `*_test.go`, Testhilfe-Pakete und Fabrik-Berichte. Kein Produktivcode importiert eine Testhilfe.
2. Die Testnamen samt Untertests aus `go test -count=1 -json ./...` vorher und nachher: Kein Name fehlt, keiner ist neu übersprungen, neue Namen gehören nur zu den Tests der Testhilfen. Der Vergleich steht in `build.md`.
3. Im Kern und in jedem der fünf Module vergleicht ein Test Vorlage und frisch migrierte Datenbank: gleiches `sqlite_schema`, gleicher Inhalt aller Tabellen außer Zeitstempeln.
4. Tests belegen: Zwei Kopien beeinflussen sich nicht; zwei Datenbanken in beitraege und in spenden haben verschiedene `epoch`; in finanzen stammt `settings.created_at` aus der Uhr des Tests.
5. Laufzeit vorher/nachher im selben Aufbau (`--cpus=4`, `-count=1`) steht in `build.md`, gesamt und für die drei langsamen Pakete. Ziel: gesamt höchstens 2:00 min (heute 3:49).
6. `./scripts/check` ist grün.

**Teil 2**
7. Die `→`-Zeilen aller fünf Teile zusammen ergeben dieselbe Liste wie `./scripts/ci` ohne Argument; beim Web-Teil zusätzlich dieselben Pakete und Testzahlen.
8. `workflow_test.go` wird rot, wenn ein Teil im Workflow oder in `needs` fehlt, `if: always()` fehlt, ein Web-Paket fehlt oder der Schritt `history` bzw. die Variable aus `extras` verschwindet (je ein Testfall).
9. Auf GitHub macht ein absichtlich roter Teil `check` rot, ein übersprungener (`if: false`) ebenso. Adressen beider Läufe im Bericht.
10. Laufzeit vorher/nachher aus mindestens drei Läufen im Bericht. `merge-job` wartet richtig, solange `check` noch nicht angelegt ist.

**Teil 3**
11. `TestPRFlow`: `land --files factory/stand.md` gelingt trotz rotem lokalem `scripts/check`; mit einer Datei außerhalb von `factory/` oder einer Nicht-Textdatei darunter scheitert es; ein privater Begriff stoppt vor dem Push.
12. Die Texte stehen wortgleich wie bestätigt. Beim Archivieren geht keine Zeile verloren (Zeilen vorher = Backlog + Archiv nachher).

## Sicherheit & Datenschutz
- Keine Rechte, keine Daten von Mitgliedern, keine Löschfristen betroffen. Die Vorlage enthält keine Testpersonen und keine Schlüssel. Module bleiben vom Kern getrennt.
- Größtes Risiko ist ein Check, der grün meldet, obwohl etwas fehlt: GitHub wertet einen übersprungenen Pflicht-Job als bestanden. Dagegen stehen Kriterien 7 bis 9.
- Teil 3 verschiebt nur den vollen Check auf GitHub. Die Prüfung auf Privates bleibt lokal vor dem Push, weil Gepushtes öffentlich ist.

## Freigaben durch den Maintainer
1. Spec und Bau von Teil 1.
2. Wortlaut für Teil 3, einschließlich `builder.md`.
3. Für Kriterium 9: ein Probe-Branch mit Entwurfs-Pull-Request, der nie gemergt und danach geschlossen wird. Empfehlung: ja, anders ist das Verhalten von GitHub nicht belegbar.
4. Jeder der drei Merges einzeln.
