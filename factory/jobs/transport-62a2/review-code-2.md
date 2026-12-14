# Code-Review Runde 2
Prüfungen: ./scripts/check – nicht ausgeführt (laut Auftrag); laut build.md grün, Protokoll in WT/.cache/check-r2.log.

## Befunde
1. [niedrig] `core/cmd/vos/stand.go:230-233` (`stepLines`, `core_update`) – Die Beschreibungszeile ist mit ca. 280 Zeichen sehr lang (vom Autor im build.md auch so vermerkt). Technisch korrekt und für Terminal-Ausgabe zum Kopieren gedacht, lesbarer wäre ein Umbruch wie beim `verify`-Schritt. Kein Änderungsbedarf, nur Hinweis.

## Prüfung der Runde-1-Befunde
- UX 1 (hoch, roher `apt install vereinos=<version>`-Befehl ohne Signaturprüfung): behoben. Der neue Text verweist auf das geprüfte `.deb` aus `docs/installation.md#update` (`ssh-keygen -Y verify`, `sha256sum -c`), der Befehl selbst installiert nur eine lokale Datei (`sudo apt-get install ./vereinos_<version>_<arch>.deb`). `<arch>` bleibt bewusst Platzhalter statt geraten, ein unverändertes Kopieren schlägt fehl statt etwas Falsches zu installieren – stimmt mit der Sicherheitsvorgabe „nichts Rohes in Befehlszeilen“ überein, `s.To` ist weiterhin durch `IsRelease` geprüft bevor es in den Dateinamen kommt (Zeile 224).
- UX 2 (niedrig, `verify` als unklarer Fließtext): behoben, drei nummerierte Handlungen, Golden-Datei und `docs/stand.md` stimmen überein.
- Code 1 (niedrig, Fehlerpfad in `stepLines` landet nicht über `exitStatus`): laut Runde-1-Review bewusst nicht geändert – nachvollziehbar, da `Plan` diesen Zustand laut Vertrag nie liefert und Runde 1 keine Änderung verlangte.
- Code 2 (niedrig, `remove` als Rückweg in der Doku): `docs/stand.md` stellt jetzt klar „von Hand …; der Plan selbst gibt nie `remove` aus“ – ausreichend, kein Widerspruch zum Code mehr.

## Weitere Prüfung
- Neuer Test `TestStandPlanGolden` prüft zusätzlich, dass `apt install vereinos=` nie in der Ausgabe erscheint; `TestStandPlanExitCodes` prüft im Fall „module update without core“ jetzt `apt-get`/`vereinos_` statt des alten `apt install` – Verhalten statt Implementierung, passt zu AC4/AC6.
- `core/internal/stand/plan.go` und `plan_test.go` sind in Runde 2 unverändert (bereits in Runde 1 geprüft, Urteil OK).
- Diff ist auf die drei UX/Code-Punkte beschränkt (`stand.go`, `stand_test.go`, ein Golden-File, Doku) – keine neuen Abstraktionen, keine neue Abhängigkeit, kein toter Code.
- Dokumentation (`docs/stand.md`) wurde konsistent mit dem neuen Golden-File und der CLI-Ausgabe aktualisiert; `docs/architektur.md:139` wurde bewusst nicht angefasst (Zielbild eines künftigen APT-Repositories, nicht Teil dieses Jobs) – nachvollziehbar, aber dort entsteht ein kleiner Widerspruch zwischen Zielbild und heutigem Verfahren, den der Autor transparent benannt hat; kein Handlungsbedarf für diesen Job.

Urteil: OK
