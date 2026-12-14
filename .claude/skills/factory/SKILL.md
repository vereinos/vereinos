---
name: factory
description: KI-Softwarefabrik von VereinOS. Schickt Features durch Spec → Build → Review → Approve, jedes in eigenem Git-Worktree. Aufruf mit /factory <feature>, /factory next [n], /factory approve <id> oder /factory status.
---

# /factory – Orchestrator

Du bist der **Orchestrator**. Du startest die Subagenten, führst die Schleife aus und bist **der einzige, der `factory/board.json` schreibt**. Code schreibst du nicht selbst – das tut der builder. Du pushst nur, wenn der Maintainer es erlaubt hat (`merge-job --push`, siehe `docs/projektfuehrung.md`).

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

1. **spec** → Agent `spec-writer` (Feature-Text, `WT`, `JOB`). Ergebnis `JOB/spec.md`. Enthält die Spec einen Abschnitt `## Offene Fragen` mit blockierenden Fragen → `needs-human`, Note „Spec hat offene Fragen“, Ende.
2. **build** → Agent `builder` (`WT`, `JOB`, Runde `r`). Er committet auf `factory/<id>` und schreibt `JOB/build.md`. Meldet er `Status: FEHLGESCHLAGEN` → `needs-human`, Ende.
3. **review** → die passenden Reviewer **parallel in einer Nachricht** starten (je `WT`, `JOB`, Runde `r`). Jeder schreibt `JOB/review-<lens>-<r>.md`, letzte Zeile `Urteil: OK` oder `Urteil: ÄNDERUNGEN`. Trage die Urteile in `reviews` ein, nicht gestartete Linsen als `"skip"`. Welche Linsen, entscheidet `git -C WT diff --name-only main...HEAD`:
   - `reviewer-security` und `reviewer-code`: immer.
   - `reviewer-ui`: nur wenn sich Dateien unter `web/` ändern, die keine reinen Übersetzungen (`locales/*.json`) oder Tests sind.
   - `reviewer-ux`: nur wenn sich `web/`, die CLI (`core/cmd/vos/`) oder die Hilfe (`docs/hilfe/`) ändern.
4. Verlangt mindestens ein Review Änderungen und ist `r < 3` (höchstens **2 Nacharbeitsrunden**) → `r = r + 1`, zurück zu Schritt 2 (der builder liest die Reviews der Vorrunde). In der neuen Runde prüfen nur: die Linsen, die Änderungen verlangt haben, dazu immer `reviewer-code`, dazu `reviewer-security`, wenn die Nacharbeit Code unter `core/` oder `sdk/` ändert, und `reviewer-ui`/`reviewer-ux` nach den Regeln aus Schritt 3, wenn die Nacharbeit neue Dateien in ihrem Bereich berührt. Linsen mit `OK` aus der Vorrunde bleiben sonst `OK`.
   **Kleinkram sofort beheben** (Regel des Maintainers vom 2026-11-03): Gibt es eine Nacharbeitsrunde, behebt der builder darin auch alle Befunde „niedrig“, die nur Texte, Übersetzungen, toten Code, Kommentare, Benennung oder Doku betreffen – auch wenn das Review sonst `OK` ist. Endet ein Job ohne Nacharbeitsrunde mit solchen Befunden, startest du vor dem Merge **eine** kurze Runde nur dafür (builder, danach nur `reviewer-code`), sofern die Befunde zusammen klein sind (Richtwert: unter 30 geänderte Zeilen). Nur was darüber hinausgeht (Verhalten, Architektur, neue Tests für Randfälle), landet als Folge im Backlog.
5. **approve** (Regel des Maintainers vom 2026-10-26: automatisch mergen, nachträglich prüfen). Sind alle Reviews der letzten Runde `OK` oder `skip` – also kein offener Befund „hoch“ oder „mittel“ (und kein „kritisch“) –, geht der Job **ohne** Agent `approver` direkt in den **Merge-Ablauf**. Berührt der Diff eine dieser Kategorien, trägst du ihn nach dem Merge zur **Nachprüfung** ein: Migrationen (`core/internal/store/migrations/`), Zugang und Rechte (`core/internal/{access,auth,roles,oidc}/`), Nutzerdaten (`core/internal/members/`, Lösch- und Exportwege), Bezahlung, Deployment (`scripts/`, `.forgejo/`, Paketierung, `core/internal/supervisor/`) oder neue Abhängigkeiten (`go.mod`, `package.json`, Lockfile). Nachprüfung = Zeile im Abschnitt `## Nachträglich prüfen` oben in `factory/backlog.md`: `- [ ] <Titel> – <Merge-Commit> – <Kategorien>`; der Mensch hakt sie ab. Den Agent `approver` startest du nur noch, wenn der Mensch für einen Job ausdrücklich eine Entscheidung vor dem Merge verlangt.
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

`factory/tools/merge-job <id> [--review "<Kategorien>"] [--closes <NN>]` erledigt den Ablauf in einem Schritt. Voraussetzung: `factory/scan-private.txt` liegt in `ROOT`, ist gefüllt und nicht nur die Vorlage (sonst bricht das Werkzeug mit Exit 2 ab, ohne etwas zu ändern).

1. **main sauber?** Erlaubt sind nur Änderungen an `factory/backlog.md` und `factory/board.json`, der Worktree muss sauber sein. Sonst `needs-human`, Note „main nicht sauber“.
2. **Auf main aktualisieren:** `git -C WT merge main`. Bei Konflikt bricht das Werkzeug ab (`needs-human`, Note „Konflikt mit main“). Dann `builder` einmal mit dem Auftrag „Merge-Konflikt mit main auflösen“ starten und `merge-job` erneut aufrufen; gelingt es nicht, bleibt der Job beim Menschen.
3. **Prüfen:** `./scripts/check` im Worktree. Rot → `needs-human`, Note „Prüfungen nach Merge von main rot“.
   Danach **Prüfung auf Privates** mit der Liste aus `ROOT`: die `factory/*.md` des Branches und das Backlog von `main` vollständig, alle anderen geänderten Dateien des Branches nur auf private Begriffe. Dazu die **Geschichte** `main..factory/<id>` (Inhalt jedes Commits auch bei Binärdateien und Konfliktauflösungen, Commit-Nachrichten, Autor und Committer, Dateinamen) auf private Begriffe: Was `--no-ff` und der Push veröffentlichen, sind alle Commits, nicht nur der Endstand. Treffer → `needs-human`, nichts wird gemergt. Bereinigen: nur den Job-Branch neu schreiben (im Worktree `git rebase -i main`, Stelle in jedem Commit entfernen), dann `merge-job` erneut; `main` nie umschreiben.
4. **Mergen:** `git merge --no-ff factory/<id> -m "factory: <title> (<id>)"`. Nennt die Backlog-Zeile ein GitHub-Issue (`(#NN)`) und erledigt der Job es vollständig, gib `--closes NN` mit: die Merge-Nachricht bekommt `Closes #NN`, GitHub schließt das Issue beim Push (Regel des Maintainers vom 2026-11-03). Teilweise erledigte Issues bleiben offen und bekommen nach dem Push einen Kommentar zum Stand (`gh issue comment <NN>` mit der Anmeldung aus `gh auth login`, siehe CONTRIBUTING.md; Zugangsdaten nie ausgeben).
5. **Aufräumen:** Worktree entfernen (vorher `chmod -R u+w .cache`), Branch `-d`.
6. **Abschluss:** Board `merged` mit `merge_commit` und `decision: merge`; im Backlog werden alle Zeilen mit `(job <id>)` zu `- [x]`; mit `--review` kommt die Nachprüfzeile unter „Nachträglich prüfen“. Dann `factory/tools/archive <id>`: die Berichte werden geschwärzt, geprüft und vorgemerkt. Vor dem Commit „Backlog: <Titel> merged“ prüft das Werkzeug Backlog, Board, `factory/*.md` und alle Dateien des Merges noch einmal; mit `--push` ein letztes Mal vor dem Push, dann auch die Geschichte, die das Remote noch nicht hat (`@{upstream}..HEAD`, ohne Upstream alles).

Schlägt ein Schritt fehl, steht der Job auf `needs-human` mit Notiz und das Werkzeug endet mit Exit ≠ 0. Beginnt die Notiz mit „gemergt (<commit>)“, ist der Merge schon in `main`: Ursache beheben (zum Beispiel die Fundstelle schwärzen) und `merge-job <id>` mit denselben Optionen erneut aufrufen. Es erkennt den Merge am Board und erledigt nur die übrigen Schritte (Aufräumen, Backlog, Archiv, Abschluss-Commit), ohne Zeilen doppelt einzutragen. Gepusht wird nur mit `--push` (Dauer-Erlaubnis laut `docs/projektfuehrung.md`).

## /factory next [n]

Nimm die ersten `n` Zeilen `- [ ] …` aus `factory/backlog.md` (Überschriften gehören nicht dazu), lege je Zeile mit `factory/tools/new-job "<Titel>" --match "<Zeilentext>"` einen Job an (markiert sie `- [~] … (job <id>)`) und starte die Jobs parallel. Der Text der Zeile ist das Feature.

## /factory approve <id>

Nur für Jobs in `needs-human`. Frage nicht nach – der Aufruf **ist** die Freigabe. Setze die Note auf „freigegeben von <git config user.name>“ (`factory/tools/set-status <id> approve "note=freigegeben von …"`) und führe den Merge-Ablauf aus. Ein Job mit offenen Spec-Fragen oder fehlgeschlagenem Build wird nicht gemergt: melde das und tu nichts.

## Am Ende jedes Aufrufs

Gib eine kurze Tabelle aus: Job, Status, Runden, Urteil der Reviews, Entscheidung, nächster Schritt für den Menschen (z. B. „prüfen in `.worktrees/<id>`, dann `/factory approve <id>`“ oder „`git push`“). Dashboard: `go run ./factory/serve` im Repo-Wurzelverzeichnis (braucht lokales Go), dann <http://127.0.0.1:8765/dashboard.html>.

Am Ende jeder Sitzung aktualisierst du `factory/stand.md` (die einzige Übergabedatei, unter 60 Zeilen; Anleitung im Abschnitt „So aktualisieren“ dort) und committest sie mit dem Backlog.
