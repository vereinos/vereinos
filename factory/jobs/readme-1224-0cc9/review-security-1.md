# Security-Review Runde 1
## Befunde
Keine.
## Ohne Befund geprüft
- Umfang des Diffs `main...HEAD`: 2 Dateien, 3 Zeilen (README.md:27, README.md:51, docs/installation.md:47). Geändert wird nur `2026.12.3` → `2026.12.4`. Links, Download-Adressen (`codeberg.org/oerm/vereinos/releases/download/v$v`, `raw/tag/v$v/packaging/allowed_signers`), Principal `release@vereinos`, Namespace `vereinos-release`, Fingerabdruck und Prüfbefehle (`ssh-keygen -Y verify`, Prüfung je Datei per `sha256sum -c -`) bleiben unverändert.
- Beispielversion passt zur Anleitung: Tag `v2026.12.4` existiert. `dist/2026.12.4/` enthält `install.sh`, `vereinos_2026.12.4_{amd64,arm64}.deb`, `SHA256SUMS` und `SHA256SUMS.sig`. `SHA256SUMS` hat je eine Zeile für `install.sh` und beide `.deb`, damit greifen die `grep "  $deb\$"`-Zeilen. `packaging/allowed_signers` erlaubt `release@vereinos` mit Namespace `vereinos-release`.
- Keine weiteren `2026.12.3`-Reste in README.md und docs/installation.md.
- Keine Geheimnisse, keine Abhängigkeiten, kein Code betroffen. Zugriff, Modulgrenzen, DSGVO und Härtung sind nicht berührt.
Urteil: OK
