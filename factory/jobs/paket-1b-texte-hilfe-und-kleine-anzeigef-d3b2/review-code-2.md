# Code-Review Runde 2
Prüfungen: ./scripts/check – grün

Geprüft: Commit a1e488336. `./scripts/browsercheck --core` wurde im Review nicht wiederholt; laut `build.md` ist Lauf 3 auf dem Commit grün, Lauf 1 und 2 waren rot mit „disk I/O error“ (Pflichtzeile für Paket 3).

Befunde aus Runde 1:
1. Knopfname: behoben. „Funktion anpassen“ / „Adjust role“ entspricht den Locales, auch in `rollen.md`.
2. Verbrauchter Einmal-Code: behoben. `setup_done` fragt nur über Loopback, ändert und startet nichts; ohne Antwort bleibt es beim bisherigen Verhalten. `TestInstallShUsedCode` deckt fertig, offen und keine Antwort ab.
3. Doppelter Satz in `gaeste.md#verwaltung`: behoben.
4. Importliste: behoben.

## Befunde
1. [niedrig] packaging/install.sh:589-599 – `setup_done` liest Adresse und TLS-Modus aus der Konfigurationsdatei. Lauscht `vos-core` wegen eines systemd-Drop-ins (`VOS_ADDR` u. Ä.) oder einer festen Nicht-Loopback-Adresse woanders, kommt keine Antwort und der verbrauchte Code steht wieder da. Das ist der Stand von vorher und ohne Schaden. → So lassen.
2. [niedrig] web/app/src/components/module-updates.tsx:23-24 – Der Kommentarblock ist nach der Ergänzung ungleich umbrochen. → Bei nächster Gelegenheit neu umbrechen.

Urteil: OK
