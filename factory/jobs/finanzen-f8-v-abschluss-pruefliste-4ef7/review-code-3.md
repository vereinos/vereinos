# Code-Review Runde 3
Prüfungen: ./scripts/check – grün ("all checks passed", kein Test übersprungen, kein Zeitlimit-Fehler). `git merge-tree --write-tree HEAD main` – sauber, keine Konflikte.
## Befunde
1. [niedrig] web/finanzen/src/lib/inbox.ts:122 – `knownSourceNames` und `sourceName` sind zwei Namensquellen (Übersetzungen gegenüber Namen aus dem Kern). Sie können auseinanderlaufen, wenn ein Modul seinen Namen ändert. Der Test gleicht de/en mit `modules/{beitraege,spenden}/module.json` ab. Das reicht, weil der Server keine Namen speichert und eine zusätzliche Abfrage nur für einen Hinweis zu teuer wäre. Lücke: ein neues Modul mit Quelle fällt ohne Eintrag auf die ID zurück (gewollter Rückfall, im Test belegt). → Kein Muss.
## Geprüft
- `knownSourceNames`: Anzeigenamen aus `inbox.knownSource.*`, `Intl.ListFormat` wie an den anderen Stellen, Rückfall über `defaultValue` auf die ID. Tests: ein Name, zwei Quellen ("Beiträge und Spenden"), Rückfall (`kantine`), Englisch gemischt, Abgleich mit den Manifesten.
- `ToLink wrap`: optional, nur die zwei Eingangskorb-Links auf der Karte nutzen es. Der Link "Zum Eingangskorb" und die anderen Aufrufer bleiben unverändert. `Button` ist unberührt, `cn` ist importiert.
- Go in Runde 3 unverändert. `disturbed_sources` liegt weiter außerhalb von `checklist_sha256`.
- i18n de/en deckungsgleich, die neuen Schlüssel stehen im Schlüsseltest. Der Jargon-Test ist im grünen Lauf enthalten.
- Hilfe `finanzen-eingangskorb-entscheiden`: de und en je 58 Zeilen.
Urteil: OK
