# UX-Review Runde 1

Geprüft: `JOB/spec.md` (Teil i), `JOB/build.md`, `git diff main...HEAD -- core/cmd/vos docs/` (Teil i, nur CLI – die Oberfläche folgt als eigener Job).

## Befinde für Vereins-Admins

- **Ablauf:** `vos stand apply` erkennt `core_update_required` selbst, fragt einmal nach (`[y/N]`, mit Hinweis auf kurze Ausfallzeit und automatischen Rückweg) und wartet danach selbst über den Neustart hinweg, bis zu 10 Minuten mit sichtbarem „The core restarts …“. Keine doppelte Eingabe, sinnvoller Default (Ziel aus dem geplanten Schritt). Für die seltene Rückkehr nach `rollback_failed` zeigt `vos-upgrade status` auf dem Server Ergebnis, Code und Pfad des Protokolls knapp und brauchbar.
- **Nachfrage/Ergebnis:** Ergebnis-Text unterscheidet klar `updated` (mit nächstem Schritt „Run vos stand apply again“), `refused` (nichts geändert, alter Kern läuft), `rolled_back` (mit Löschhinweis: Anzahl erneut ausgeführter Löschungen bzw. „none“, plus Hinweis auf seither gelöschte Dokumente) und `rollback_failed` (klarer Hinweis: `vos-core` ist gestoppt, `vos-upgrade status` auf dem Server zeigt die Befehle für die Handarbeit). Das deckt genau die geforderten Punkte (Ergebnis mit Grund, Protokoll-Hinweis, Löschhinweis, rollback_failed-Pfad).
- **Web-Terminal:** `403 reauth_required` wird explizit in eine verständliche Meldung übersetzt: „run vos login and vos stand apply on your own computer, or update by hand“ – genau der verlangte Hinweis, nicht nur ein technischer Fehlercode.
- **Exit-Codes:** 0/1/2 für das ausgelöste Update sind in `docs/stand.md#kern-update` tabellarisch mit `outcome` und Bedeutung erklärt und in `docs/cli.md` zusammengefasst; 3 bleibt der bestehende „abgelehnt/nicht ausgelöst“-Code aus `stand apply`. Einzige Unschärfe: Exit 2 bedeutet bei `stand apply` sonst „falscher Aufruf/ungültige Datei“, beim ausgelösten Kern-Update aber „refused, nichts geändert“ – beides ist dokumentiert, aber ein Skript, das nur auf Zahlen schaut, könnte das verwechseln. Niedrig, weil explizit so in der Spec verlangt und an beiden Stellen dokumentiert.
- **`vos-upgrade status`:** klar strukturierte Ausgabe (laufend/letztes Ergebnis/Code/Schritt/Löschungen/Protokollpfad), genau für die seltene Handarbeit durch eine technisch versierte Person auf dem Server gedacht; passt zur Zielgruppe (root, nicht die Vereinsperson selbst).
- **`docs/installation.md#automatisch-mit-rückweg`:** nennt die Von-Hand-Befehle nach `rollback_failed` sowohl im Fließtext als auch nochmal kompakt als Codeblock – doppelt vorhanden, aber redundant im positiven Sinn (gleiche Befehle wie im Protokoll, leicht auffindbar).
- **`docs/stand.md#kern-update`:** vollständiges Beispiel-Transkript inklusive Rückfrage und Ergebnis, Tabelle mit `outcome`/Exit-Code, eigener Abschnitt zu Löschungen nach dem Rückweg und Prüfprotokoll-Einträgen. Gut auffindbar über Verweise aus `core_update_required`, `installation.md` und `cli.md`.
- **Sprache:** CLI-Texte durchgehend Englisch, ohne Fachjargon, mit konkreter Handlungsanweisung bei jedem Fehlerfall (reauth, updater_missing, core_update_running, signature_invalid, release_unavailable). Das ist konsistent mit der bereits bestehenden `vos`-CLI (komplett Englisch); die i18n-Pflicht aus `CLAUDE.md` gilt laut Spec für Teil ii (Oberfläche), nicht für die CLI – keine Abweichung.
- **`release_url`-Fehlermeldung** bei `config set`/ungültigem Wert nennt den Grund und ein Beispiel (Standard-URL) – gut verständlich für die seltene Handarbeit.

Keine Befunde mit Einstufung „hoch“ oder „mittel“ gefunden; die Unschärfe bei Exit-Code 2 ist niedrig und bereits dokumentiert.

Urteil: OK
