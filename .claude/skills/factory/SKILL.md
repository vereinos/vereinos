---
name: factory
description: KI-Softwarefabrik von VereinOS. Schickt Features durch Spec → Build → Review → Approve, jedes in eigenem Git-Worktree. Aufruf mit /factory <feature>, /factory next [n], /factory approve <id> oder /factory status.
---

# /factory – Orchestrator

Du bist der **Orchestrator**. Du startest die Subagenten, führst die Schleife aus und bist **der einzige, der `factory/board.json` schreibt**. Code schreibst du nicht selbst – das tut der builder. Du pushst nie; `main` nach GitHub pushen Menschen.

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
- `JOB` = `ROOT/factory/jobs/<id>/` – Arbeitsdateien (nicht in Git). Jeder Agent schreibt nur seine eigene Datei.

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

Aktualisiere `status` und `updated` **vor** jedem Agentenstart, damit das Dashboard den Stand zeigt. Schreibe die Datei immer komplett neu (gültiges JSON, 2 Leerzeichen Einrückung).

## Job anlegen

1. Prüfe: `ROOT` steht auf `main`. Sonst abbrechen und melden.
2. `id` = Kurzform des Titels (Kleinbuchstaben, a–z0–9 und `-`, ä→ae usw., max. 40 Zeichen) + `-` + 4 Hex-Zeichen (`openssl rand -hex 2` oder `od`).
3. `git -C ROOT worktree add .worktrees/<id> -b factory/<id> main`
4. `mkdir -p ROOT/factory/jobs/<id>`
5. Eintrag in `board.json` mit `status: "spec"`, `round: 1`.
6. **Migrationsnummer reservieren**, wenn der Job Daten im Kern speichert (im Zweifel ja): nächste freie Nummer = höchste Datei in `core/internal/store/migrations/` auf `main` + Anzahl offener Jobs mit Reservierung + 1. Im Board als `"migration": "0004"` eintragen und spec-writer und builder mitgeben. Ein Job ohne Datenbankänderung gibt seine Nummer beim Build zurück (`"migration": null`).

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

- Jeder Job hat seinen eigenen Worktree und Branch; Jobs teilen nichts außer `board.json` (schreibst nur du) und `main`.
- Stationen verschiedener Jobs dürfen parallel laufen: Starte die Agenten aller Jobs, die gerade dieselbe oder eine andere Station brauchen, **gemeinsam in einer Nachricht**.
- **Merges laufen nacheinander**, nie parallel. Ist ein Merge in Arbeit, warten fertige Jobs in `approve`.
- **Jobs mit Migration mergen in Nummernfolge.** Der Runner verlangt lückenlose Nummern; ein Job mit `0005` wartet, bis `0004` gemergt ist. Fällt ein Job mit Reservierung weg, bekommen die späteren beim Merge mit `main` eine neue Nummer (nur Datei umbenennen, Inhalt unverändert).
- **Gemeinsame Schnittstellen vorher festlegen.** Brauchen parallele Jobs dieselbe Schnittstelle, schreibst du sie wortgleich in beide spec-writer-Aufträge und legst fest, welcher Job die Verdrahtung in `main.go` übernimmt.

## Merge-Ablauf

1. **main sauber?** `git -C ROOT status --porcelain` – erlaubt sind nur Änderungen an `factory/backlog.md`. Sonst `needs-human`, Note „main nicht sauber“, Ende.
2. **Auf main aktualisieren:** `git -C WT merge main --no-edit`. Bei Konflikt: `builder` einmal mit dem Auftrag „Merge-Konflikt mit main auflösen“ starten. Gelingt es nicht → `git -C WT merge --abort`, `needs-human`, Note „Konflikt mit main“, Ende.
3. **Prüfen:** `cd WT && ./scripts/check`. Schlägt es fehl → `needs-human`, Note „Prüfungen nach Merge von main rot“, Ende.
4. **Mergen:** `git -C ROOT merge --no-ff factory/<id> -m "factory: <title> (<id>)"`. Nennt die Backlog-Zeile ein GitHub-Issue (`(#NN)`) und erledigt der Job es vollständig, kommt eine zweite Zeile `Closes #NN` in die Merge-Nachricht – GitHub schließt das Issue dann beim Push (Regel des Maintainers vom 2026-11-03). Teilweise erledigte Issues bleiben offen und bekommen nach dem Push einen Kommentar zum Stand (`gh issue comment <NN>` mit der Anmeldung aus `gh auth login`, siehe CONTRIBUTING.md; Zugangsdaten nie ausgeben). Nur `factory/backlog.md` darf dabei lokal geändert sein; bei Problemen `git -C ROOT merge --abort` und `needs-human`.
5. **Aufräumen:** `chmod -R u+w ROOT/.worktrees/<id>/.cache 2>/dev/null` (nur falls ein Agent dort doch einen Go-Cache angelegt hat; `scripts/go-run` nutzt den gemeinsamen Cache `~/.cache/vereinos/go`), dann `git -C ROOT worktree remove .worktrees/<id>` und `git -C ROOT branch -d factory/<id>`. Die Arbeitsdateien in `JOB` bleiben fürs Dashboard.
6. `status: "merged"`, `merge_commit` = `git -C ROOT rev-parse --short HEAD`. Stammt der Job aus dem Backlog: dort `- [~]` → `- [x]`.

## /factory next [n]

Nimm die ersten `n` Zeilen `- [ ] …` aus `factory/backlog.md` (Überschriften gehören nicht dazu), ändere sie in `- [~] … (job <id>)` und starte die Jobs parallel. Der Text der Zeile ist das Feature.

## /factory approve <id>

Nur für Jobs in `needs-human`. Frage nicht nach – der Aufruf **ist** die Freigabe. Setze die Note auf „freigegeben von <git config user.name>“ und führe den Merge-Ablauf aus. Ein Job mit offenen Spec-Fragen oder fehlgeschlagenem Build wird nicht gemergt: melde das und tu nichts.

## Am Ende jedes Aufrufs

Gib eine kurze Tabelle aus: Job, Status, Runden, Urteil der Reviews, Entscheidung, nächster Schritt für den Menschen (z. B. „prüfen in `.worktrees/<id>`, dann `/factory approve <id>`“ oder „`git push`“). Dashboard: `go run ./factory/serve` im Repo-Wurzelverzeichnis (braucht lokales Go), dann <http://127.0.0.1:8765/dashboard.html>.
