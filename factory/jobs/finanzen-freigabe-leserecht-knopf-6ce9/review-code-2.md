# Code-Review Runde 2
Prüfungen: ./scripts/check – grün (erster Lauf, "all checks passed", Exit 0, keine der bekannten wackligen Tests aufgefallen). Browsercheck nicht gestartet (Berichte des Builders: finanzen 104/104, spenden 48/48, beitraege 56/56).

## Prüfung der Schwerpunkte
1. Befund Runde 1 behoben: Hilfe de/en („Ohne dieses Recht lässt sich auch dein eigener Antrag nicht zurückziehen; er läuft nach 7 Tagen ab. Mit dem Leserecht geht es unter Freigaben“), Verfahrensdoku (Leserecht, Oberfläche, Änderungsverzeichnis) und README sagen übereinstimmend: Server erlaubt `200 WITHDRAWN`, Oberfläche bietet es ohne Leserecht nicht an. Doc-Kommentare in `ui.go`, `api.ts`, `types.ts` wieder an ihrer Stelle (laut Diff eb3a6497).
2. `TestInboxReverseApprovalID`: Anpassung richtig. `mayDecide` = `lesen` und Entscheidergruppe; alle Eingangskorb-Routen verlangen `RightRead` (GET /api/inbox/{n} `right: RightRead`), eine Person mit „Bestätigen“ ohne Lesen erreicht die Route nie, also verdeckt das Hinzufügen von `RightRead` zur zweiten Person keinen ungeprüften Fall. Sie bestätigt über `/api/approvals/.../confirm`, wo jetzt `lesen` gilt (vorher 403 read_required). Tabelle unverändert; `inbox-fake.ts` nutzt `permissionsOf(rights).mayDecide`, in `rights.ts` seit Runde 1 mit `read`, stimmig. Weitere Stellen aus F8-ii-d: Trennen/Wiederanschließen/Buchen/Zuordnen/Ignorieren prüfen `allRights: [RightRead, RightBook]` und berühren keine Freigabe-Entscheidung; `inboxdecide.go:74` ist die einzige Stelle (`mayDecide`) und nutzt die neue Bedingung automatisch. Kein weiterer Anpassungsbedarf gefunden.
3. Konfliktauflösung: .70 und .71 (F8-ii-d mit Migration 0029) stehen im Änderungsverzeichnis, .72 darüber/danach; README-Stand-Zeile hat beide Seiten; `module.json` 2026.11.72. Hilfe, Datenschutzdoku, README-Anker, Hinweiskarte nennen 2026.11.72 (Stichprobe per grep, keine .71-Reste dieses Jobs).
4. `git diff --name-only $(merge-base main HEAD) main` liefert nur `factory/backlog.md`: kein weiterer Merge nötig.

## Befunde
Keine.

Urteil: OK
