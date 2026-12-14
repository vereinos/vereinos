## Runde 1
Status: FERTIG
Commits: 4697cd97 packaging: release finanzen, bump chat and imkerei, drop their pins
Geändert:
- `packaging/unreleased-modules` – `finanzen` gestrichen (Muster b8963704); die Datei enthält nur noch den Kommentarkopf, `TestUnreleasedEmpty` deckt das ab.
- `packaging/module-images.json` – Pins chat 2026.11.9 und imkerei 2026.11.20 entfernt (Muster 713405c6); Ergebnis ist `{}`, die kanonische leere Form, die `checkPins` (Fall „empty“ in `pins_test.go`) und `scripts/catalog-sign` (`'{}'`) annehmen.
- `modules/chat/module.json` – 2026.11.9 → 2026.11.10, sonst nichts.
- `modules/imkerei/module.json` – 2026.11.20 → 2026.11.21, sonst nichts.
- `modules/imkerei/internal/api/mcptool_test.go` – der Test prüft die Manifest-Version wörtlich, auf 2026.11.21 nachgezogen.
- `core/internal/supervisor/catalogsign_test.go` – Teiltest „floor tag“ hängte spenden per String-Schnitt an die heutigen Pins an und brach mit `{}` (ungültige Zeile, danach „nothing to sign“, weil der Kern 2026.11.14 spenden nicht lesen kann). Er sammelt die Pin-Zeilen jetzt zeilenweise und nimmt, wenn heute keine Pins da sind, Pins und Manifeste des Floor-Tags v2026.11.14 (`git show <commit>:…`).
- README chat/imkerei: keine aktuelle Versionszeile (nur „Stand: Teil/Etappe …“ und „Nach dem Update auf …“-Hinweise), ein Änderungsverzeichnis gibt es nicht; daher unverändert. Das `docker build`-Beispiel im Chat-README nennt 2026.11.7 (schon vorher veraltet, nur Beispiel), nicht angefasst.

Prüfungen:
- `./scripts/check` – grün (`✓ all checks passed`; Web-Teil übersprungen, weil im Worktree kein `web/node_modules`). Erster Lauf vor dem Test-Fix rot an `TestCatalogSign/floor_tag` (s. o.). Logs: `[geschwärzt]`.
- `./scripts/release --no-publish 2026.12.0` auf dem committeten Stand 4697cd97 (Worktree sauber) – Exit 0, „module images NOT published“. Log: `[geschwärzt]`.

`dist/2026.12.0-unpublished/module-images.json` des Worktrees:

```json
{
  "beitraege": {"version": "2026.11.24", "digest": "sha256:bc12a0bddd119dc898554fdb7094ef1b9d19cc819c022e3f56912426d023ac1d"},
  "chat": {"version": "2026.11.10", "digest": "sha256:d8816aef0a2097567a2085588a48b9c4c0318a0b65398ba350c574f648c64526"},
  "finanzen": {"version": "2026.11.78", "digest": "sha256:066f7ff6864fc8da8fc1ac9c80b72ed6cd0fb8146034261d75a732a0691fd9a6"},
  "imkerei": {"version": "2026.11.21", "digest": "sha256:a8a7edc6bb5588ce5c51e60980b51eba0cb675d2295e3365379056c8906c90e6"},
  "spenden": {"version": "2026.11.20", "digest": "sha256:7d83fc9a78c98f25f2b2e950b87fad6fe73318f3c10f70a1fabaffa350a7cc68"}
}
```

SHA256SUMS-Auszug: amd64.deb f7b531ed…, arm64.deb 499fd578…, module-images.json a5fbaaa2….

Nichts veröffentlicht, kein `docker login`, kein Push, kein Tag; `factory/board.json` nicht angefasst; der alte `dist/2026.12.0-unpublished` im Hauptcheckout unberührt.

Review-Punkte: – (Runde 1)

Hinweise für Reviewer:
- Der Test-Fix in `catalogsign_test.go` ist nötig, weil `module-images.json` zwischen Releases jetzt leer ist; danach schreibt das Release wieder Pins und der Teiltest nutzt wieder die heutigen.
- Der Teiltest „floor tag“ läuft nur mit `ssh-keygen`, Docker und Tag v2026.11.14 (hier gegeben); mit `./scripts/go-run` im Container wird er übersprungen.
