# Release vorbereiten (Finanzen frei, Chat/Imkerei-Versionen)

## Ziel
Der Testbau `./scripts/release --no-publish 2026.12.0` (Commit 3bcd7ea4) zeigt zwei Hindernisse für das Release 2026.12.0. Entscheidung des Maintainers vom 2026-12-07: beide beheben.

## Umfang
1. Finanzen freigeben: `finanzen` aus `packaging/unreleased-modules` streichen (Muster: Commit b8963704 „packaging: release the spenden module“). Das Release baut dann sein Image, schreibt den Pin und nimmt es in den Katalog auf. `packaging/module-images.json` bekommt keinen Pin von Hand; den schreibt das Release.
2. Chat auf 2026.11.10 und Imkerei auf 2026.11.21 anheben (`module.json`, Stand-Zeile im README bzw. Änderungsverzeichnis, falls vorhanden), ohne inhaltliche Änderung. Grund: Ihre Bau-Eingaben (u. a. `web/ui/src`, `go.mod`) haben sich seit den veröffentlichten Images chat 2026.11.9 und imkerei 2026.11.20 geändert, der Digest weicht ab, und der veröffentlichende Lauf bräche vor dem Push ab. Die bisherigen Pins für chat und imkerei in `packaging/module-images.json` entfernen (wie 713405c6 bei beitraege), damit Katalog und Pins nicht auf alte Versionen zeigen; prüfe mit `packaging/pins_test.go`, ob das zulässig ist, sonst begründen und den Weg nehmen, den die Tests erlauben.

## Akzeptanzkriterien
1. `packaging/unreleased-modules` enthält `finanzen` nicht mehr; `packaging/pins_test.go`/`unreleased_test.go` grün.
2. chat 2026.11.10, imkerei 2026.11.21 in `module.json` (und README/Änderungsverzeichnis, wo eine Version steht).
3. `./scripts/check` grün.
4. `./scripts/release --no-publish 2026.12.0` auf dem committeten Stand läuft durch und `dist/2026.12.0-unpublished/module-images.json` enthält beitraege, chat 2026.11.10, finanzen 2026.11.78, imkerei 2026.11.21, spenden. Vorher den alten Ordner `dist/2026.12.0-unpublished` im Worktree nicht anfassen (der liegt im Hauptcheckout; im Worktree entsteht ein eigener).
5. Nichts veröffentlichen, kein `docker login`, kein Push, kein Tag.
