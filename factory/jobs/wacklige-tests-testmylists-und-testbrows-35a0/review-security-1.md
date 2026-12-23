# Security-Review Runde 1
Geprüft: `main...HEAD` (6b2d13c0f, 204897e5d).

## Befunde
Keine.

## Ohne Befund geprüft
- **TestMyLists, fremde Beträge:** nicht schwächer. Die Kennungen der Spenden und die Nummern der Bescheinigungen werden weiter exakt und vollständig verglichen, neu auch alle `amount_cents` und `total_cents`. „9900“ wird weiter in der ganzen Antwort gesucht, nur die sechs erwarteten eigenen Kennungen sind herausgenommen. Fremde Kennungen, Pseudonyme und Adresse bleiben in der Suche.
- **Gegenproben, selbst in einer Wegwerfkopie:** fremde Bescheinigungen sichtbar → rot; fremde Spenden sichtbar → rot (je beide Unterfälle).
- **Fehlerausgabe des Tests:** gibt die Antwort aus; die Testdaten sind erfunden.
- **Zufallsquelle:** `rand.Reader` wird nur im Test getauscht und danach zurückgesetzt; Produktivcode unverändert.
- **browsercheck, Log:** Das Rohlog bleibt im `mktemp -d`-Ordner und wird am Ende gelöscht; `core.log` entsteht nur über die unveränderte Schwärzung. Auch der Code des ersten Starts ist erfasst (Muster `code=`). Gegenprobe ohne Schwärzung → rot, ebenso ohne Sicherung des Logs und mit `--rm`.
- **browsercheck, Aufräumen:** Ohne `--rm` entfernt `cleanup` den Container bei Ende, Fehler, INT, TERM und HUP mit `docker rm -f`, auch wenn `docker run` nach dem Anlegen scheitert. Keine anonymen Volumes (kein `VOLUME` im Image). Aktuell keine Reste `vos-bc-*` auf dem Rechner. Nach SIGKILL kann ein beendeter Container samt Log mit Einmal-Code liegen bleiben; der Code gilt nur für die Wegwerf-Installation des Laufs, und ein laufender Container blieb schon vorher liegen.
- **browsercheck, Hängenbleiben:** `docker logs` ohne `-f` endet von selbst. Es hängt nur, wenn Docker selbst nicht antwortet; dann hinge auch das bisherige `docker rm -f`. Die entfallene Warteschleife ist durch das direkte `docker rm` nach `docker stop` ersetzt, ein Fehler dort endet mit Exit 2.
- **Härtung der Container:** unverändert (`--read-only`, `--cap-drop ALL`, `no-new-privileges`, internes Netz, Limits).
- **Zugriff, Modulgrenzen, Eingaben, DSGVO, Lieferkette:** kein Produktivcode und keine Abhängigkeit geändert.
- **Tests:** `TestMyLists` und `TestBrowsercheckCore` im Worktree grün. Nicht selbst wiederholt: `./scripts/check`, der echte Docker-Lauf und die Häufigkeitsmessungen aus `build.md`.

Urteil: OK
