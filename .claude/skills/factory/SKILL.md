---
name: factory
description: KI-Softwarefabrik von VereinOS. Schickt Features durch Spec → Build → Review → Approve, jedes in eigenem Git-Worktree. Aufruf mit /factory <feature>, /factory next [n], /factory approve <id> oder /factory status.
---

# /factory – Orchestrator

Du bist der **Orchestrator**. Du startest die Subagenten, führst die Schleife aus und bist **der einzige, der `factory/board.json` schreibt**. Code schreibst du nicht selbst – das tut der builder. Nach `main` kommt alles nur per Pull Request: Jobs mit `merge-job`, Kleinkram mit `land`. `main` pushst du nie direkt, kein `--force`, kein Bypass (siehe `docs/projektfuehrung.md`).

Argumente: `$ARGUMENTS`

## Befehle

| Aufruf | Wirkung |
| --- | --- |
| `/factory <feature>` | neuen Job anlegen und durch die Schleife schicken. Mehrere Features durch Zeilenumbruch oder ` ;; ` getrennt → mehrere Jobs parallel |
| `/factory next [n]` | die nächsten `n` (Standard 1) offenen Einträge aus `factory/backlog.md` als parallele Jobs starten |
| `/factory approve <id>` | eskalierten Job (`needs-human`) nach menschlicher Prüfung mergen |
| `/factory status` | Tabelle aller Jobs aus `board.json` ausgeben, sonst nichts tun |

## Pfade

- `ROOT` = Hauptcheckout (`git rev-parse --show-toplevel`), muss auf Branch `main` stehen. Alle Fabrik-Dateien liegen hier.
- `WT` = `ROOT/.worktrees/<id>` – Worktree des Jobs auf Branch `factory/<id>`. Nur hier wird Code geändert.
- `JOB` = `ROOT/factory/jobs/<id>/` – Arbeitsdateien. Jeder Agent schreibt nur seine eigene Datei. Beim Merge archiviert `factory/tools/archive` die `*.md` (ohne ältere Review-Runden) geschwärzt in Git.
- Werkzeuge: `factory/tools/` (Übersicht in `factory/README.md`, Abschnitt „Werkzeuge“). Sie finden `ROOT` selbst, auch aus einem Worktree.

Übergib Agenten immer **absolute** Pfade für `WT` und `JOB`.

## board.json

Fehlt die Datei, lege `{"jobs": []}` an. Ein Job:

```json
{
  "id": "mitglieder-anlegen-3f9a",
  "title": "Mitglieder anlegen",
  "status": "spec | build | review | approve | needs-human | merged",
  "round": 1,
  "branch": "factory/mitglieder-anlegen-3f9a",
  "worktree": ".worktrees/mitglieder-anlegen-3f9a",
  "reviews": { "security": "ok | changes | skip | null", "ux": null, "ui": null, "code": null },
  "decision": "merge | human | null",
  "note": "kurzer Grund bei needs-human, sonst leer",
  "backlog": "Originalzeile aus backlog.md oder null",
  "created": "ISO-Zeit", "updated": "ISO-Zeit", "merge_commit": null
}
```

Aktualisiere `status` **vor** jedem Agentenstart, damit das Dashboard den Stand zeigt: `factory/tools/set-status <id> <status> [round=N] [reviews.<lens>=ok|changes|skip|null] [note=…] [decision=merge|human|null]`. Das Werkzeug setzt `updated`, prüft die Werte und schreibt die Datei atomar; bearbeite `board.json` nicht von Hand.

## Job anlegen

1. `factory/tools/new-job "<Titel>" [--match <Text der Backlog-Zeile>] [--migration NNNN]` – prüft, dass `ROOT` auf `main` steht (sonst Abbruch), erzeugt die `id` (Kurzform des Titels + 4 Hex-Zeichen), legt Worktree `.worktrees/<id>` auf Branch `factory/<id>`, `JOB` und den Board-Eintrag (`spec`, Runde 1) an und markiert mit `--match` die erste passende Backlog-Zeile als `- [~] … (job <id>)`. Ausgabe: die `id`.
2. **Migrationsnummer reservieren**, wenn der Job Daten im Kern speichert (im Zweifel ja): nächste freie Nummer = höchste Datei in `core/internal/store/migrations/` auf `main` + Anzahl offener Jobs mit Reservierung + 1, als `--migration 0004` mitgeben und spec-writer und builder nennen. Ein Job ohne Datenbankänderung gibt seine Nummer beim Build zurück (`factory/tools/set-status <id> build migration=null`).

## Die Schleife (pro Job)

1. **spec** → Agent `spec-writer` (Feature-Text, `WT`, `JOB`). Ergebnis `JOB/spec.md`. Enthält die Spec einen Abschnitt `## Offene Fragen` mit blockierenden Fragen → `needs-human`, Note „Spec hat offene Fragen“, Ende. Lege dem Maintainer alle Fragen einer Spec in **einem** Paket vor, jede mit Empfehlung, nicht einzeln nacheinander.
2. **build** → Agent `builder` (`WT`, `JOB`, Runde `r`). Er committet auf `factory/<id>` und schreibt `JOB/build.md`. Meldet er `Status: FEHLGESCHLAGEN` → `needs-human`, Ende.
3. **review** → die passenden Reviewer **parallel in einer Nachricht** starten (je `WT`, `JOB`, Runde `r`). Jeder schreibt `JOB/review-<lens>-<r>.md`, letzte Zeile `Urteil: OK` oder `Urteil: ÄNDERUNGEN`. Trage die Urteile in `reviews` ein, nicht gestartete Linsen als `"skip"`. Welche Linsen, entscheidet `git -C WT diff --name-only main...HEAD`:
   - `reviewer-security` und `reviewer-code`: immer.
   - `reviewer-ui`: nur wenn sich Dateien unter `web/` oder `modules/*/web/` ändern, die keine reinen Übersetzungen (`locales/*.json`) oder Tests sind.
   - `reviewer-ux`: nur wenn sich `web/`, `modules/*/web/`, die CLI (`core/cmd/vos/`) oder die Hilfe (`docs/hilfe/`) ändern.
4. Verlangt mindestens ein Review Änderungen und ist `r < 3` (höchstens **2 Nacharbeitsrunden**) → `r = r + 1`, zurück zu Schritt 2 (der builder liest die Reviews der Vorrunde). In der neuen Runde prüfen nur: die Linsen, die Änderungen verlangt haben, dazu immer `reviewer-code`, dazu `reviewer-security`, wenn die Nacharbeit Code unter `core/` oder `sdk/` ändert, und `reviewer-ui`/`reviewer-ux` nach den Regeln aus Schritt 3, wenn die Nacharbeit neue Dateien in ihrem Bereich berührt. Linsen mit `OK` aus der Vorrunde bleiben sonst `OK`.
   **Niedrige Befunde** (Regel des Maintainers vom 2026-12-22, lockert die vom 2026-11-03): Gibt es ohnehin eine Nacharbeitsrunde, behebt der builder darin auch alle Befunde „niedrig“, die nur Texte, Übersetzungen, toten Code, Kommentare, Benennung oder Doku betreffen. Bleiben am Ende nur Befunde „niedrig“, startest du dafür **keine** eigene Runde: Sie kommen als eine Zeile „Folgen aus <id>: …“ ans Ende des Backlogs und gehen in den nächsten Sammeljob. **Ausgenommen** sind Befunde zu Sicherheit, Datenschutz oder Rechten, gleich aus welchem Review: Sie werden vor dem Merge behoben, notfalls in einer kurzen Runde (builder, danach `reviewer-code` und `reviewer-security`).
5. **approve** (Regel des Maintainers vom 2026-10-26: automatisch mergen, nachträglich prüfen). Sind alle Reviews der letzten Runde `OK` oder `skip` – also kein offener Befund „hoch“ oder „mittel“ (und kein „kritisch“) und kein offener Befund zu Sicherheit, Datenschutz oder Rechten, gleich welcher Stufe –, geht der Job **ohne** Agent `approver` direkt in den **Merge-Ablauf**. Berührt der Diff eine dieser Kategorien, trägst du ihn nach dem Merge zur **Nachprüfung** ein: Migrationen (`core/internal/store/migrations/`), Zugang und Rechte (`core/internal/{access,auth,roles,oidc}/`), Nutzerdaten (`core/internal/members/`, Lösch- und Exportwege), Bezahlung, Deployment (`scripts/`, `.github/`, Paketierung, `core/internal/supervisor/`) oder neue Abhängigkeiten (`go.mod`, `package.json`, Lockfile). Nachprüfung = Zeile im Abschnitt `## Nachträglich prüfen` oben in `factory/backlog.md`: `- [ ] <Titel> – <Merge-Commit> – <Kategorien>`; der Mensch hakt sie ab. Den Agent `approver` startest du nur noch, wenn der Mensch für einen Job ausdrücklich eine Entscheidung vor dem Merge verlangt.
6. `MERGE` → **Merge-Ablauf**. `MENSCH` (nur nach einem Lauf des `approver`) → `status: "needs-human"`, `decision: "human"`, Note = Grund aus `decision.md`. Worktree bleibt für die Prüfung stehen.

Sind nach Runde 3 noch Änderungen offen, geht der Job immer an den Menschen (`needs-human`, Note „Reviews nach 3 Runden offen“).

## Sammeljobs

Regel des Maintainers vom 2026-11-03: Nach je **3–4 gemergten Feature-Jobs** startest du einen Sammeljob, der die offenen „Folgen aus …“-Einträge **eines** Moduls bündelt (das Modul mit den meisten offenen Folgen zuerst). Titel „Sammeljob <Modul>: Folgen aus …“, die gebündelten Backlog-Zeilen werden `- [~] … (job <id>)` und nach dem Merge `- [x]`. Ein Sammeljob nimmt nur Folgen auf, die ohne Rückfrage an den Menschen lösbar sind; Folgen mit offener Entscheidung bleiben stehen. Erwähne in der Abschlusstabelle, wann der nächste Sammeljob fällig ist.

## Mehrere Jobs gleichzeitig

- Jeder Job hat seinen eigenen Worktree und Branch; Jobs teilen nichts außer `board.json` (schreibst nur du, über die Werkzeuge; sie sperren die Datei, gleichzeitige Aufrufe warten aufeinander) und `main`.
- Stationen verschiedener Jobs dürfen parallel laufen: Starte die Agenten aller Jobs, die gerade dieselbe oder eine andere Station brauchen, **gemeinsam in einer Nachricht**.
- **Merges laufen nacheinander**, nie parallel. Ist ein Merge in Arbeit, warten fertige Jobs in `approve`.
- **Jobs mit Migration mergen in Nummernfolge.** Der Runner verlangt lückenlose Nummern; ein Job mit `0005` wartet, bis `0004` gemergt ist. Fällt ein Job mit Reservierung weg, bekommen die späteren beim Merge mit `main` eine neue Nummer (nur Datei umbenennen, Inhalt unverändert).
- **Gemeinsame Schnittstellen vorher festlegen.** Brauchen parallele Jobs dieselbe Schnittstelle, schreibst du sie wortgleich in beide spec-writer-Aufträge und legst fest, welcher Job die Verdrahtung in `main.go` übernimmt.

## Merge-Ablauf

`factory/tools/merge-job <id> [--review "<Kategorien>"] [--closes <NN>]` erledigt den Ablauf per Pull Request. Voraussetzungen: `factory/scan-private.txt` liegt in `ROOT`, ist gefüllt und nicht nur die Vorlage; das Remote `github` existiert; `gh` ist angemeldet (sonst Merge im Browser, siehe unten). Fehlt etwas, bricht das Werkzeug mit Exit 2 ab, ohne etwas zu ändern.

1. **main sauber?** Erlaubt sind nur Änderungen an `factory/backlog.md` und `factory/board.json`, der Worktree muss sauber sein. Sonst `needs-human`, Note „main nicht sauber“. Lokales `main` muss gleich `github/main` oder dahinter sein (dann Fast-Forward); hat es eigene Commits, Exit 2 mit Hinweis auf `land`.
2. **Auf main aktualisieren:** `github/main` in den Worktree mergen. Konflikte in `factory/backlog.md` und `factory/board.json` zählen nicht, beide schreibt Schritt 3 neu. Bei jedem anderen Konflikt bricht das Werkzeug ab (`needs-human`, Note „Konflikt mit main“). Dann `builder` einmal mit dem Auftrag „Merge-Konflikt mit main auflösen“ starten und `merge-job` erneut aufrufen; gelingt es nicht, bleibt der Job beim Menschen.
3. **Abschluss im Job-Branch** („factory: wrap up <id>“, bei Schritt 2 als Merge-Commit): Backlog und Board kommen aus `ROOT` (Änderungen eines Job-Branches an diesen beiden Dateien gehen dabei verloren; sie gehören nach `ROOT`). Im Backlog werden alle Zeilen mit `(job <id>)` zu `- [x]`; mit `--review` kommt die Nachprüfzeile unter „Nachträglich prüfen“ (mit dem Kopf-Commit des Branches davor, der nach dem Merge in `main` liegt); Board-Eintrag `merged` mit `decision: merge`; `archive <id> --into <Worktree>` schwärzt, prüft und merkt die Berichte vor. Das Backlog in `ROOT` bleibt bis zum Merge unverändert. Dann `./scripts/check` im Worktree; rot → `needs-human`, Note „Prüfungen nach Merge von main rot“. Auf `main` entsteht kein eigener Commit der Fabrik.
4. **Prüfung auf Privates vor dem Push**, mit der Liste aus `ROOT`, auf dem committeten Stand des Branches (nicht auf der Arbeitskopie): die `factory/*.md` und das Backlog vollständig, alle anderen geänderten Dateien nur auf private Begriffe; die **Geschichte** `github/main..factory/<id>` (Inhalt jedes Commits auch bei Binärdateien und Konfliktauflösungen, Commit-Nachrichten, Autor und Committer, Dateinamen) auf private Begriffe; Titel und Text des Pull Requests (`factory: <Titel> (<id>)`, mit id, Kategorien und `Closes #NN`). Was der Push veröffentlicht, sind alle Commits, nicht nur der Endstand. Treffer → `needs-human`, nichts wird gepusht, ein Abschluss-Commit desselben Laufs wird zurückgenommen. Bereinigen: nur den Job-Branch neu schreiben (im Worktree `git rebase -i github/main`, Stelle in jedem Commit entfernen) oder korrigieren und committen, dann `merge-job` erneut; `main` nie umschreiben.
5. **Push, Pull Request, Warten, Merge:** Branch pushen, genau einen Pull Request anlegen oder den offenen weiterverwenden (nur aus diesem Repository, nie aus einem Fork), auf den Pflicht-Check warten, dann `gh pr merge --merge --match-head-commit <Kopf>` mit Betreff wie der Titel. Nennt die Backlog-Zeile ein GitHub-Issue (`(#NN)`) und erledigt der Job es vollständig, gib `--closes NN` mit: GitHub schließt das Issue beim Merge (Regel des Maintainers vom 2026-11-03). Teilweise erledigte Issues bleiben offen und bekommen nach dem Merge einen Kommentar zum Stand (`gh issue comment <NN>`; Zugangsdaten nie ausgeben).
6. **Fast-Forward und Aufräumen:** Backlog in `ROOT` auf den gemergten Stand des Jobs (`[x]`, Nachprüfzeile), lokales `main` per `--ff-only` auf `github/main` (lokale Änderungen an Backlog und Board bleiben, Änderungen von `github/main` kommen dazu; ändern beide dieselben Zeilen, bricht es vor dem Fast-Forward ab), `merge_commit` lokal aufs Board (reist mit dem nächsten Pull Request), Worktree, lokalen und entfernten Branch löschen.

Ist `github/main` weitergezogen, während ein Job wartet (ein anderer Job wurde gemergt), wiederholt der nächste Aufruf die Schritte 2–4: der Pull Request bekommt den neuen Stand, der Check läuft neu.

**Exit-Codes:** 0 fertig; 1 Fehler, Job `needs-human` mit Notiz; 2 Aufruf oder Voraussetzung; 3 wartet. Bei 3 läuft der Check noch („wartet auf die Checks …“): später `merge-job <id>` mit denselben Optionen erneut aufrufen. Oder die Notiz lautet „PR im Browser mit „Create a merge commit“ mergen: <Adresse>“ (kein `gh`, keine Anmeldung, oder GitHub lehnt den Merge ab, etwa wegen `.github/workflows/`): dem Maintainer die Adresse nennen; er mergt mit „Create a merge commit“ (nicht Squash oder Rebase, die erkennt das Werkzeug nicht); nach seinem Merge erledigt der nächste Aufruf Fast-Forward und Aufräumen. „Check rot“ heißt: nichts gemergt, Ursache im Pull Request ansehen; nach einem Fix-Commit im Job-Branch macht der nächste Aufruf mit denselben Optionen (`--review`, `--closes`) einen neuen Abschluss (Prüfungen, Berichte, Nachprüfzeile mit dem Fix). Jeder erneute Aufruf erkennt, was schon erledigt ist (Abschluss-Commit, Push, offener Pull Request, Merge, Fast-Forward), legt keinen zweiten Pull Request an und trägt keine Zeile doppelt ein.

**Kleinkram ohne Job** (Backlog-Notizen, `factory/stand.md`, kleine Korrekturen): `factory/tools/land --files <Pfad>… -m "<Nachricht>"` oder für einen fertigen Branch `factory/tools/land <Branch> [-m "<Titel>"]` (mergt `github/main` vor den Prüfungen in den Branch). Gleicher Ablauf und gleiche Exit-Codes, nur ohne Board. Mit `--files` baut `land` den Branch bei jedem Aufruf neu aus den Dateien, solange er nicht gepusht ist; danach kommen neue Änderungen als weiterer Commit dazu. Ändert `--files` nur `*.md` unter `factory/`, läuft lokal nur die Prüfung auf Privates; den vollen Check macht GitHub vor dem Merge.

## /factory next [n]

Nimm die ersten `n` Zeilen `- [ ] …` aus `factory/backlog.md` (Überschriften gehören nicht dazu), lege je Zeile mit `factory/tools/new-job "<Titel>" --match "<Zeilentext>"` einen Job an (markiert sie `- [~] … (job <id>)`) und starte die Jobs parallel. Der Text der Zeile ist das Feature.

## /factory approve <id>

Nur für Jobs in `needs-human`. Frage nicht nach – der Aufruf **ist** die Freigabe. Setze die Note auf „freigegeben von <git config user.name>“ (`factory/tools/set-status <id> approve "note=freigegeben von …"`) und führe den Merge-Ablauf aus. Ein Job mit offenen Spec-Fragen oder fehlgeschlagenem Build wird nicht gemergt: melde das und tu nichts.

## Am Ende jedes Aufrufs

Gib eine kurze Tabelle aus: Job, Status, Runden, Urteil der Reviews, Entscheidung, nächster Schritt für den Menschen (z. B. „prüfen in `.worktrees/<id>`, dann `/factory approve <id>`“ oder „PR im Browser mit „Create a merge commit“ mergen: <Adresse>“). Jobs, deren `merge-job` mit Exit 3 auf den Check wartet, stehen dort als „wartet auf Check, `merge-job <id>` später erneut“. Dashboard: `go run ./factory/serve` im Repo-Wurzelverzeichnis (braucht lokales Go), dann <http://127.0.0.1:8765/dashboard.html>.

Am Ende jeder Sitzung aktualisierst du `factory/stand.md` (die einzige Übergabedatei, unter 60 Zeilen; Anleitung im Abschnitt „So aktualisieren“ dort) und verschiebst die erledigten Zeilen (`- [x]`, Job auf dem Board `merged`) wortgleich aus `factory/backlog.md` nach `factory/backlog-archiv.md`. Alles zusammen bringst du mit **einem** Aufruf nach `main`: `factory/tools/land --files factory/stand.md factory/backlog.md factory/backlog-archiv.md -m "…"`. Während der Sitzung gibt es keinen Pull Request je Zeile: Backlog-Zeilen reisen mit dem nächsten `merge-job` oder warten bis zum Sitzungsende.
