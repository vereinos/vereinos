# UX-Review Runde 1
Geprüft: CLI (`vos roles list|assign|unassign --department`), API-Fehlercodes, `docs/rollen.md`, `docs/cli.md`, `docs/datenschutz/rollen-geltungsbereich.md`, Auskunft. Keine Oberfläche in 4-i; Assistent, „Später“ und „Jetzt nicht“ nicht betroffen (4-ii).

## Befunde
1. [niedrig] CLI `--department <id>` – Es gibt in `vos` keinen Befehl, der Abteilungs-IDs auflistet (nur `vos export departments`); `vos roles list` zeigt ebenfalls nur IDs für Konto und Abteilung → in 4-ii oder `vos departments list` nachziehen; bis dahin in `docs/cli.md` einen Hinweis, wo man die ID findet.
2. [niedrig] CLI-Fehler `errNotScopable` – „right that acts club-wide only“ ist für Laien schwer; nennt die Rolle nicht → „Die Rolle <x> enthält Rechte, die nur für den ganzen Verein gelten. Für eine Abteilung geht nur eine Rolle mit ausschließlich core.members.read/write.“
3. [niedrig] CLI/API `403 forbidden` ohne `rights` bei Zuweisung mit Geltungsbereich – die Meldung sagt nicht, dass man alle Rechte der Rolle vereinsweit selbst haben muss → Hinweis im CLI-Text oder in `docs/rollen.md` unter Fehlern.
4. [niedrig] `vos roles list` – Zuweisungen mit Geltungsbereich stehen nicht in `--json` (dokumentiert in cli.md) und nur für Rollen mit nur members-Rechten; Abschnittstitel auf Englisch ist konsistent mit der übrigen CLI → ok, nur Hinweis.
5. [niedrig] Doku – `docs/rollen.md` ist für Administrationen verständlich, aber dicht; ein kurzes Beispiel („Abteilungsleitung Fußball anlegen: 3 Befehle“) würde helfen. Die Warnung, dass `core.members.write` im Bereich in 4-i noch nichts erlaubt, ist klar und gut sichtbar.

Positiv: Fehlercodes sind stabil und dokumentiert, Fehler außerhalb des Bereichs verraten nichts („gibt es nicht“), Datenschutzseite nennt Zweck, Frist, Art. 9 und Auskunft klar; i18n de/en für die Auskunftstexte ist ergänzt.

Urteil: OK
