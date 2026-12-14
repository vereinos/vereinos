# Browserprüfung: Image-Namen, Container und Netze je Worktree eindeutig

## Ziel
Parallele Läufe von `./scripts/browsercheck` aus verschiedenen Worktrees dürfen sich nicht gegenseitig Images, Container oder Netze überschreiben oder löschen. Jeder Lauf prüft garantiert den Code seines eigenen Worktrees.

## Umfang
1. In `scripts/browsercheck` eine Kennung des Checkouts bilden (z. B. kurzer Hash des absoluten Repo-Pfads, portabel für Linux und Git Bash unter Windows) und in alle Image-Tags (`vereinos-browsercheck/<modul>`, `…/testcore`, `…/runner`) aufnehmen, z. B. `vereinos-browsercheck/imkerei:<kennung>`.
2. Container- und Netznamen enthalten bereits eine Laufkennung? Prüfen; wenn nicht, Kennung von Checkout + Lauf ergänzen. Aufräumen (`trap`) entfernt nur eigene Container/Netze.
3. Alte Images desselben Checkouts dürfen ersetzt werden; fremde Tags werden nie gelöscht. Kein `docker image prune`.
4. `docs/browserpruefung.md` (Abschnitt Aufbau/Fehler verstehen, z. B. `docker ps --filter name=vos-bc-`) und ggf. Trace-Befehl (`vereinos-browsercheck/runner`) an die neuen Namen anpassen.
5. Den in imkerei-planung-erfassen-offline-9f6c gesehenen BuildKit-Fehler „fehlender Snapshot“ bei parallelen Builds kurz untersuchen; wenn eine einfache Abhilfe besteht (z. B. Wiederholung des Builds einmal bei genau diesem Fehler), umsetzen und begründen, sonst in build.md dokumentieren.

## Nicht im Umfang
Inhalt der Abläufe, Testkern, Runner-Image-Inhalt.

## Akzeptanzkriterien
1. Zwei gleichzeitige Läufe aus zwei Worktrees (z. B. `--flow sdk/nav` in diesem Worktree und parallel einer aus einem zweiten, temporären Worktree desselben Repos) laufen beide durch und verwenden unterschiedliche Image-Tags (Nachweis per `docker images`/Log in build.md). Den zweiten Worktree danach entfernen.
2. Ein einzelner kompletter Lauf `./scripts/browsercheck` ist grün; `--selftest` liefert weiter genau die vier Befunde.
3. `shellcheck` (über `./scripts/check`) grün; `./scripts/check` Exit 0.
