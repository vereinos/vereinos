# UX-Review Runde 1

## Befunde
1. [niedrig] `locales/de.json`/`en.json` `queue.reason.planClosed`/`planChanged` – der Handlungshinweis-Satz ist in beiden Schlüsseln wortgleich doppelt gepflegt (de und en je zweimal). Kein Nutzerproblem, nur Pflegeaufwand bei künftigen Textänderungen → bei Gelegenheit evtl. als eigenen Teilsatz/Interpolation zusammenziehen, nicht blockierend.

## Prüfung im Einzelnen
- **Texte (Punkt 6):** `notRecordable` ist jetzt kürzer und ohne Technik, wie gefordert. `planClosed`/`planChanged` nennen jetzt eine konkrete Handlung („Prüfe die Planung am Volk, dann „Neu erfassen“ oder „Verwerfen““); die genannten Begriffe stimmen exakt mit den tatsächlichen Button-Texten (`queue.again` = „Neu erfassen“, `queue.discard` = „Verwerfen“) überein – wichtig für Laien, die Text und Knopf zuordnen müssen. Alle Texte liegen in de/en parallel vor, keine Hardcodes im UI-Code gefunden.
- **Konflikt-Zuordnung in `/queue`:** Die Erweiterung von `reason()` um `inspection.update` mit `body.ifOpen === true` ordnet den 409-Fall aus Punkt 1 korrekt `planClosed` zu, bevor die allgemeine Edit-Logik (`isEdit`, die auf `ifUpdatedAt` prüft) greifen kann – richtige Reihenfolge, kein Fehlrouting auf „Server-Stand übernehmen“/„Meine Änderung anwenden“ (das wäre hier unpassend, weil die Planung ja absichtlich nicht überschrieben werden soll). Die Buttons „Neu erfassen“/„Verwerfen“ erscheinen dadurch korrekt für diesen Fall.
- **Sammel-Durchsicht (Punkt 2):** Ein `409` auf den `plan.cancel`-Schritt wird im UI jetzt bewusst nicht als Fehler angezeigt (`statusOf(planned.error) === 409 ? null : planned.error`), da dieser Fall laut Spec „erledigt“ bedeutet und den weiteren Ablauf nicht stören soll. Für die Vorständin/den Kassierer am Handy sinnvoll: keine irritierende Fehlermeldung für etwas, das „ohnehin passt“. Scope der `planned`-Fehlerquelle ist eng genug (nur dieser Cancel-Schritt), keine Gefahr, echte Fehler zu verschlucken.
- **Offline-Aufräumen (Punkt 5) und Normalisierung (Punkt 4):** Rein technische Änderungen ohne sichtbare Texte/Dialoge; „leer“/„lädt“/„Fehler“-Zustände der Warteschlange sind unverändert und weiterhin abgedeckt.
- **Backend (Punkt 7):** Die neue Fehlermeldung `"A hive must not repeat in a batch inspection"` ist wie alle bestehenden `BatchError`-Texte ein interner, nicht übersetzter Entwicklertext (Konsistenz mit bestehendem Muster, keine Regression, da diese Meldungen schon vorher nicht über i18n liefen).
- **Browserprüfung:** `./scripts/browsercheck --flow imkerei/sammel-offline` grün (Exit 0, 4 Projekte, 0 Befunde laut `report.md`); die zwei dort erwähnten Hinweise (axe ungeprüft, Ziele < 48 px mobil) sind laut Backlog bekannte, nicht in diesem Job zu lösende Altlasten.
- **Assistent/Dialoge:** Spec verlangt „keine neuen Dialoge“ – im Diff wurden tatsächlich keine neuen Dialogkomponenten eingeführt, nur bestehende Texte/Routing in `queue.tsx` angepasst.
- **CLI:** keine CLI-Ausgaben betroffen.

Urteil: OK
