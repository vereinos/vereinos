# UX-Review Runde 2
## Befunde
Alle Befunde aus Runde 1 sind mit Commit 082d5cd2 behoben.

1. [mittel, behoben] Fußzeile und Vorschau – An eine Abteilung steht jetzt „nach Satzung oder Abteilungsordnung“ (Kern: `mandatoryFooterDepartment(NoClub)`, Oberfläche: `footer.mandatoryDepartment(NoClub)`, de/en). Die Wahl hängt an der Zielart, Vorschau und echte Mail stimmen überein. An „Alle Mitglieder“ und Gruppen bleibt „nach der Satzung“, das ist richtig. Der Schalter heißt neutral „Pflichtmitteilung“, auch im Assistententext und in `textHintMandatory`.
2. [niedrig, behoben] Bestätigung – `confirm.textMandatory_*` nennt die Zielabteilung.
3. [niedrig, behoben mit Abweichung] Leerzustand – Die Abweichung ist sinnvoll. Es gibt keinen Schalter mit leerer Liste, stattdessen erklärt `mandatory.unavailable` in Schritt 1, warum der Schalter fehlt, und nennt eine Lösung („frag dafür den Vorstand“). Der Text ist klar und nennt beide Rechte mit ihren Oberflächennamen.
4. [niedrig, behoben] „auch für die Rundmails anderer Abteilungen“ in `confirmText`; `objection.hint` nennt auch die Abteilungsordnung.

Kleiner Hinweis, kein Mangel: Der Satz „frag dafür den Vorstand“ ist für Vorstände selbst unpassend, aber diese haben das Recht meist vereinsweit und sehen ihn dann nicht.

## Geprüft ohne Befund
- Texte de/en, Hilfe und Doku sind nachgezogen. Alle neuen Texte laufen über i18n.
- Browsercheck 360 px/Desktop, hell/dunkel grün (laut Build).

Urteil: OK
