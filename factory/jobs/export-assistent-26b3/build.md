## Runde 1
Status: FERTIG
Commits: 4002960 Add export wizard for the member list (CSV, JSON, vCard)
Geändert:
- `core/internal/clubexport/` (neu): `clubexport.go` Parameterprüfung (`ParseRequest` auf der rohen Query, Fehlercodes je Feld), `write.go` Schreiber CSV/JSON/vCard mit seitenweisem Lesen, `wizard.go` Assistenten-Stand (2 KB, streng, 90 Tage, `ExportOf` für die Auskunft), `http.go` API, `desk.go` Schreibtisch-Quelle `core.export`; Tests tabellengetrieben.
- `core/internal/store/migrations/0032_export_wizard.sql`: Tabelle `export_wizard` (FK auf accounts mit CASCADE, CHECK auf Länge und Zeitformat).
- `core/internal/members/members.go`: neue Methode `Count(status)` (gemeinsamer Filter mit `List`), für `count` im Prüfprotokoll vor dem ersten Byte.
- `core/cmd/vos-core/clubexport_wiring.go` (+Test): Service, API, Purge-Job; `main.go` nur drei kleine Stellen (API in `slices.Concat`, Purge-Job angehängt); `desk_wiring.go` registriert die Quelle; `dataexport_wiring.go` nimmt den Stand in `core/desk.json` (`export_wizard`) auf.
- `core/internal/records/records.go`: Eintrag `export_wizard` am Ende von `records.Core`; `dataexport/records.go` ordnet ihn dem Bereich `desk` zu (+ Testliste).
- Web: `lib/club-export.ts`, `pages/admin-export.tsx` (+vitest), Route in `app.tsx`, Kachel in `destinations.ts`, „Jetzt nicht“ für `core.export` in `desk-wizards.tsx`, Texte de+en (`clubExport.*`, `nav.export`, `admin.home.export`, `desk.text.export`), `admin-area.test.tsx` um die neue Kachel ergänzt.
- `web/e2e/flows/core/export.spec.ts`: Ablauf durch die drei Schritte (speichert nichts, lädt nichts herunter, damit andere Ansichten unberührt bleiben).
- Doku: `docs/export.md`, `docs/datenschutz/export.md`, Abschnitt `core.export` in `docs/schreibtisch.md`, `export.members` in `pruefprotokoll.md`, `auskunft.md`, `verzeichnis.md`.
Prüfungen: ./scripts/check – grün. ./scripts/browsercheck --core – grün (36/36, `core/export` in allen vier Ansichten grün, ohne axe-Befund; als Hinweis bleiben nur der globale Skip-Link und die 20-px-Eingaben in 48-px-Labels wie im Einrichtungsassistenten). Berichte in WT/.cache/.
Review-Punkte: – (Runde 1)
Hinweise für Reviewer:
- Prüfprotokoll vor dem Streamen: `count` kommt aus `members.Count` zu Beginn; bei gleichzeitigen Änderungen kann die gelieferte Zahl abweichen (dokumentiert). Schlägt der Eintrag fehl, gibt es keinen Export.
- Bricht das Lesen mitten im Download ab, `panic(http.ErrAbortHandler)`, damit keine scheinbar vollständige Datei entsteht; geloggt werden nur Format, Stufe und Abbruch, nicht der Fehlertext (der könnte eine Mitglieds-ID enthalten).
- Ein unkodiertes `;` in der Query (`sep=;`) würde Go stillschweigend verwerfen und auf `,` zurückfallen; deshalb wird die rohe Query geparst und eine fehlerhafte Query mit `400 {"query":"invalid"}` abgelehnt. Die Oberfläche kodiert `;` als `%3B`.
- `encoding/csv` mit `UseCRLF` schreibt Zeilenumbrüche in Feldern als CRLF; Rückgelesen ergibt das wieder `\n` (Test).
- `PUT /wizard` > 2 KB antwortet `400 too_large` (Spec), nicht 413 wie andere Kern-APIs. Leere `columns` sind im Stand erlaubt (Assistent offen), im Download nicht.
- Der Stand landet zusätzlich in der DSGVO-Auskunft (`core/desk.json`, `export_wizard`), weil er einem Konto gehört; der Eintrag steht am Ende von `records.Core`, die Reihenfolge der Auskunft bleibt sonst gleich.
- Spec-Abweichung klein: Der Stand speichert zusätzlich `sep` (gehört zur Formatwahl).
- „Jetzt nicht“ auf der Seite löscht den Stand und führt zur Verwaltung (dort die Kachel „Export“); der Hinweis „wo der Export zu finden ist“ erscheint auf dem Schreibtisch nach „Jetzt nicht“ der Karte und dauerhaft unter den Knöpfen des Assistenten.

## Runde 2
Status: FERTIG
Commits: 6b30f02 Name chosen columns in export summary, note vCard
Geändert:
- `web/app/src/locales/de.json`, `en.json` – Hinweis in Schritt 2 nennt, dass die Spaltenauswahl bei vCard nicht gilt; neue Kurznamen `clubExport.columnShort.*`; `summary_one/_other` durch `summary` mit `{{columns}}` ersetzt.
- `web/app/src/pages/admin-export.tsx` – Zusammenfassung zählt die Spalten mit Namen auf (in der üblichen Reihenfolge über `ordered`, verbunden mit `Intl.ListFormat` der UI-Sprache, z. B. „Vorname, Nachname und Status“).
- `web/app/src/pages/admin-export.test.tsx` – Erwartungen an die Zusammenfassung und den vCard-Hinweis angepasst.
- `core/internal/clubexport/clubexport.go` – unbekanntes `sep` lässt keinen Default mehr im (ohnehin verworfenen) Request stehen, gleiches Muster wie bei `status`.
Prüfungen: ./scripts/check – grün (Protokoll `.cache/check-r2.log` im Worktree). browsercheck nicht nötig: der Ablauf `core/export` prüft nur Schrittüberschrift und `summaryTitle`, beide unverändert.
Review-Punkte:
- review-ux-1 #1 (vCard-Hinweis in Schritt 2): behoben.
- review-ux-1 #3 (Spaltennamen in der Zusammenfassung): behoben.
- review-code-1 #2 (`sep`-Default): behoben.
- review-ux-1 #2 (Radiogruppe mit einer Option) und review-code-1 #1 (`panic(http.ErrAbortHandler)`): laut Auftrag nicht Teil dieser Runde; beide Reviews halten sie selbst für vertretbar.
Hinweise für Reviewer: Die Kurznamen in `columnShort` lassen die Klammerzusätze der Checkbox-Beschriftungen weg, damit die Aufzählung kurz bleibt.
