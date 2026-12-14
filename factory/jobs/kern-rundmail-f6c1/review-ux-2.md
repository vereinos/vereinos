# UX-Review Runde 2
## Befunde
1. [niedrig] `broadcast.error.limit.*` (de/en) – Die Zahlen (2 000, 5, 3) stehen fest im Text und müssen mit den Grenzen im Kern übereinstimmen → bei Änderung der Grenzen mitziehen oder `fields` die Zahl mitgeben (Folgepunkt, kein Blocker).
2. [niedrig] `broadcast.runs.counters` – Die Abbruch-Zähler (Rest zählt als „fehlgeschlagen“) sind nur in der Hilfe erklärt, nicht an der Zahl selbst → bei Status „Abgebrochen“ den Rest später als „nicht mehr gesendet“ ausweisen (Folgepunkt).
3. [niedrig] `unsubscribe.done*` – Verweis „antworte auf eine Rundmail oder sprich jemanden aus dem Vorstand an“ ist konkret genug und passt zum Absender (Vereinspostfach). Kein Änderungsbedarf.

## Prüfung der Nacharbeit
- Pflichtmitteilungen: `broadcast.wizard.mandatory` als fünfter Punkt (de/en) und im Hilfeabschnitt „Abmelden“ – klar, ohne Jargon. Behoben.
- Vorschau bei Abbestellten: `broadcast.preview.objectedNote` sagt, dass diese Mitglieder auch diese Mail nicht bekommen, und nennt Alternativen (Brief, Telefon). Behoben.
- Abmeldeseite: Wiederanmelden-Weg konkret benannt, mit und ohne Vereinsname. Behoben. Rate-Limit-Text sagt, was zu tun ist.
- rate_limited: `broadcast.error.limit.recipients|per_day|queued` nennen nur die greifende Grenze, jeweils mit Handlungshinweis. Behoben (siehe Befund 1).
- Zähler: in der Hilfe erklärt, ausreichend für Runde 2 (Befund 2).
- Abteilungsleitungen: Kachel mit `somewhere`, Navigation zeigt nur „Übersicht“, Rundmail über die Kachel; Tests und browsercheck `core/abteilungsleitung` grün laut Build. Behoben.
- „Später“/„Jetzt nicht“: unverändert wie in Runde 1 (Kenntnisnahme).

Urteil: OK
