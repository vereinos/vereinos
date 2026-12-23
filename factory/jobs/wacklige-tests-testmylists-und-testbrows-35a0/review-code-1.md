# Code-Review Runde 1
Prüfungen: ./scripts/check – grün (Web übersprungen, kein node_modules; keine Web-Datei geändert)

## Geprüft
- Ursache TestBrowsercheckCore belegt: neuer Test mit dem Skript von `main` rot in allen drei Fällen (`core.log ""`), mit dem neuen grün (`-run '^TestBrowsercheck' -count=3`). Behoben ohne Retry und ohne Wartezeit; das `sleep 1` steckt nur in der Docker-Attrappe. `core.log` wird jetzt vollständig verglichen (strenger).
- Ursache TestMyLists plausibel (UUIDs im Suchtext), erzwungener Fall bleibt als Unterfall; `-count=2000` grün. Gegenproben an einer Kopie, beide Unterfälle rot: zusätzliches Antwortfeld mit 9900; falscher Betrag. Herausgenommen werden nur die sechs eigenen Kennungen. Die Quoten "vorher" (12/5000, 6/2880) habe ich nicht nachgemessen.
- Skript mit Docker-Attrappe: Abbruch per INT, TERM, HUP (Exit 130) und Fehler von `docker rm` (Exit 2) schreiben ein geschwärztes `core.log`, rufen das Entfernen von Container, Netz und Volume auf und lassen keinen Temp-Ordner zurück.
- Fundliste, Stichprobe: Nr. 1 bis 4 stehen an den genannten Zeilen, Bedingungen stimmen, die Häufigkeiten sind rechnerisch plausibel. Eigene Mustersuche (einzeilige und mehrzeilige Listen, LIKE, kurze Hex-Wörter; nicht jede Fundstelle geöffnet) ergab keinen offensichtlich fehlenden Fund von ähnlicher Häufigkeit. In den geöffneten Kandidaten sind Zeit und Kennungen ausgeblendet oder fest.

## Befunde
1. [niedrig] scripts/browsercheck:389-391 (`save_core_log` / `core_exists`) – Schlägt `docker rm` nach dem ersten Start fehl, liest `cleanup` dasselbe Log noch einmal; `core.log` enthält den ersten Start doppelt (nachgestellt). Das widerspricht "Called once per container". Bei Abbruch genau während `docker rm` kann auch eine Docker-Fehlermeldung im Log landen (nicht nachgestellt). → `core_exists=0` in `save_core_log` nach dem Lesen setzen. Nur Diagnose, kein Blocker.
2. [niedrig] scripts/browsercheck:489, 534 (ohne `--core`) – `testcore.log` und `module.log` kommen weiter aus `docker logs -f` im Hintergrund und können aus derselben Ursache unvollständig sein. Nicht Teil des Auftrags (in build.md genannt) → dem Maintainer als Folgepunkt nennen.

Hinweis: Kein Merge vor dem Ja des Maintainers (Spec, Punkt 4).

Urteil: OK
