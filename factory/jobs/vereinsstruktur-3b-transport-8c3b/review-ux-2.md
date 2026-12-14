# UX-Review Runde 2
Geprüft: Commit a2d6c3e (stand.go, stand_apply.go, main.go, docs/stand.md) gegen review-ux-1.md und build.md „Runde 2“.

## Befunde
Behoben aus Runde 1:
- 1 (Sackgasse `confirmation_required`): Der Text sagt jetzt ehrlich, dass Struktur-Schritte heute nirgends angewendet werden, und nennt den Weg (von Hand unter Administration → Structure/Roles, danach `vos stand apply` für Rollen und Module). Die Doku nennt das im Kasten ganz oben in „Vereinsstruktur im Plan“. Ein `--confirm` fehlt bewusst (Umfang 3b-ii). Akzeptiert.
- 2 (Satz „confirmed in the browser“): ersetzt durch „not by vos stand apply yet (docs/stand.md): by hand in …“.
- 3 (Offline-Reichweite): Hinweiszeile am Planende, dazu Warnung bei sensiblen Rechten, die an eine Gruppe gebunden werden.
- 4 (`key_missing`): nennt Abteilung bzw. Beitragsart, Flag-Empfehlung nur ohne `--with-departments`.
- 5 bis 8 und 10: Plural („1 person“, „nobody yet“), eigene Hilfezeile für `--with-departments`, Handlungsanweisungen bei `binding_*`, Verweis aufs Log bei `structure_*`, „Berechtigungslogik“ ersetzt.
- 9: `roles_forbidden` nennt fehlende Struktur-Rechte; Eskalationsfall erklärt die Regel.

Offen, nur niedrig:
1. [niedrig] `structure_*`-Meldungen – Der Verweis auf `journalctl -u vos-core` setzt Zugang zum Server voraus. Für Vorstände ist das oft nicht gegeben → Zusatz „or ask whoever runs the server“ beim nächsten Überarbeiten.
2. [niedrig] Web-Oberfläche – Ein Nutzer ohne `core.groups.read` erhält bei einem Struktur-Plan nur `403 forbidden` (steht schon in build.md, für 3b-ii vormerken).

Urteil: OK
