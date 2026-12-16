# Code-Review Runde 1
Prüfungen: ./scripts/check – grün (web übersprungen, pnpm/node_modules fehlt; reine Doku-Änderung)

Wortlaut: stimmt mit der Spec überein (Reihenfolge, Kopfzeile „Stand: 2026-12-16“, Satz in architektur.md). Geändert sind nur `docs/architektur.md` und `docs/projektfuehrung.md`. Der zusätzliche Satz „Werkzeuge: …“ entspricht der Vorgabe, den Verweis auf merge-job und land zu behalten. Tabelle und Markdown sind in Ordnung, neue Links gibt es keine.

## Befunde
Alle Befunde sind Widersprüche zu anderen Stellen. Der freigegebene Wortlaut und die Dateiliste bleiben unverändert, in diesem Job ist nichts zu tun.

1. [niedrig] docs/projektfuehrung.md:27 – „mit getrenntem Ersatzschlüssel … Das steht in der Anleitung ‚Module anbieten‘“: Die Anleitung kennt noch keinen Ersatzschlüssel (docs/module-anbieten.md:190: kein Weg zum Schlüsselwechsel). → Schon im Backlog, Phase 2c; dort erledigen.
2. [niedrig] docs/projektfuehrung.md:27 – „Wer ihn verliert, kann schädliche Updates … ausliefern“: docs/module-anbieten.md:192–193 unterscheidet „verloren“ (niemand kann signieren) und „gestohlen“ (Gefahr; installiert wird nur mit Zustimmung im Verein). → Maintainer hinweisen; gemeint ist wohl „Wem er abhandenkommt“. Beim Nachziehen in Phase 2c klären.
3. [niedrig] README.md:51 – „Standard- und Community-Module gehören zum Projekt selbst“ ist der in architektur.md ersetzte alte Wortlaut. → Als Kleinkram nachziehen.
4. [niedrig] factory/README.md:106 – verweist auf eine „Dauer-Erlaubnis in docs/projektfuehrung.md“; diesen Begriff gibt es dort nicht mehr. → Als Kleinkram auf „Das darf Claude ohne Rückfrage“ verweisen.
5. [niedrig] docs/versionen.md:20, :34, :40, :64 und SECURITY.md:18 – nennen `2026.12.6` als Beispiel für ein Sicherheitsupdate und schließen neue Funktionen und Vertragsänderungen außerhalb der Halbjahres-Releases aus; die einmalige Ausnahme fehlt dort. → versionen.md ist in Phase 2d eingeplant; SECURITY.md dabei mitprüfen (braucht das Ja des Maintainers).
6. [niedrig] docs/projektfuehrung.md:61 – „Das SDK ist ein eigenes Go-Modul (`vereinos.org/vereinos/sdk`)“: In diesem Branch gibt es nur ein `go.mod` (`github.com/vereinos/vereinos`). → Wird mit Phase 2a wahr (läuft); kein Handeln, falls 2a vor dem Release gemergt wird.

Urteil: OK
