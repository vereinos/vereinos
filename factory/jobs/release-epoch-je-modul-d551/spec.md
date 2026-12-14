# Release: Modul-Images reproduzierbar über Commits hinweg

## Problem
`scripts/release` setzt `SOURCE_DATE_EPOCH` auf die Zeit des HEAD-Commits (Zeile 61) und nutzt sie auch für die Modul-Images (`rewrite-timestamp`). Jeder neue Commit im Repo ändert damit den Digest jedes Modul-Images, auch ohne Änderung am Modul. Folge: `./scripts/release 2026.11.2` bricht ab, weil `vereinos-chat:2026.11.4` schon mit anderem Digest veröffentlicht ist (Regel: veröffentlichte Version ändert sich nie – richtig so).

## Lösung
- Je Modul eigene Epoche: Zeit des letzten Commits, der eine Bau-Eingabe des Moduls ändert (`git log -1 --format=%ct -- <pfade>`). Die Pfade ergeben sich aus dem Dockerfile/Build-Kontext des Moduls (z. B. `modules/<id>/`, gemeinsame Teile wie `sdk/`, `go.mod`/`go.sum`, `web/ui/`, `web/package.json`, `web/pnpm-lock.yaml`, `web/pnpm-workspace.yaml` – genau das, was der Bau des Moduls tatsächlich liest). Liste je Modul an einer Stelle festlegen und mit einem Test absichern, der prüft, dass jede `COPY`-Quelle im Dockerfile von der Liste abgedeckt ist.
- Paket, Programme und SBOM behalten die Epoche des HEAD-Commits.
- `BUILDINFO` nennt je Modul die Epoche.
- **Einmalige Versionserhöhung:** Die veröffentlichten Digests (chat 2026.11.4, imkerei 2026.11.3) entstanden mit der alten Epoche und lassen sich nicht mehr erzeugen. Daher `modules/chat/module.json` → 2026.11.5 und `modules/imkerei/module.json` → 2026.11.4 (inkl. aller Stellen, die die Version spiegeln, z. B. Katalog/Tests).
- Doku: `docs/installation.md` (Modul-Images) und `CONTRIBUTING.md` ergänzen: wann eine Modul-Version erhöht werden muss (jede Änderung an seinen Bau-Eingaben).

## Akzeptanzkriterien
1. Zwei `--no-publish`-Läufe auf zwei verschiedenen Commits, die keine Bau-Eingabe eines Moduls ändern (z. B. nur `docs/` oder `factory/`), ergeben dieselben Modul-Digests.
2. Ein Commit, der eine Bau-Eingabe von chat ändert, ändert den chat-Digest, nicht den von imkerei (soweit imkerei die Eingabe nicht liest).
3. Test: jede COPY-Quelle des Dockerfiles ist in der Eingabeliste.
4. `./scripts/check` grün (# skipped 0). Kein echter Push, kein docker login.
