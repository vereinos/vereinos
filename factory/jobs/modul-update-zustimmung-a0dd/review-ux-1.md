# UX-Review Runde 1

## Befunde
1. [niedrig] `web/app/src/locales/{de,en}.json` `modules.jobCodes.consent_required` / `.update` / `DONE.update` – Die Texte sind inhaltlich klar und beruhigend ("die installierte Version bleibt, wie sie ist"), aber in dieser Runde über die Oberfläche noch gar nicht erreichbar: Es gibt noch keinen „Aktualisieren“-Knopf (laut Spec erst in ii-c), und `update` ist auch kein Terminal-Befehl. Kein Handlungsbedarf jetzt, nur zur Erinnerung für ii-c: wenn der Knopf kommt, bitte diese Texte im echten Fluss (inkl. Assistent mit „Später“/„Jetzt nicht“) noch einmal gegen den tatsächlichen Dialog lesen – isoliert gelesen wirken sie gut, aber ob "Das geht hier noch nicht" im Kontext eines frisch geklickten Update-Knopfs noch passt, zeigt sich erst mit dem Assistenten.
2. [niedrig] `web/app/src/pages/admin-modules.tsx` (`setUp`/`AddModuleDialog.install`) – Nach `catalog_differs` wird der Katalog im Hintergrund neu geladen, aber bis die Antwort da ist, zeigt die Karte/der Dialog noch den alten (falschen) Eintrag mit demselben „Einrichten“-Knopf. Ein zweiter, schneller Klick in diesem kurzen Zeitfenster führt zu demselben `409` und derselben Fehlermeldung. Harmlos (löst sich nach dem Neuladen von selbst, Text sagt sinngemäß „versuche es noch einmal“), aber ein deaktivierter Knopf oder ein kurzer Ladezustand während `catalogAttempt` läuft wäre für eine ungeübte Kassiererin, die mehrfach klickt, noch etwas robuster.

## Einschätzung der geprüften Texte
- `modules.errors.catalog_differs` (de/en): klar und handlungsorientiert – sagt, was passiert ist ("Katalog hat sich geändert"), dass nichts kaputt ist, und was zu tun ist ("versuche es noch einmal"). Gut für Vereins-Admins ohne Fachjargon.
- `modules.jobCodes.catalog_differs` und `.consent_required` (de/en): ebenfalls verständlich, ohne Technikbegriffe wie "Hash" oder "Manifest"; `consent_required` erklärt sinnvoll, warum (andere Rechte/Internetzugang/Datenbank) und beruhigt, dass die installierte Version bleibt.
- `docs/supervisor.md`: Der update-Auftrag ist für die Zielgruppe dieser Doku (Betreiber/Entwickler) klar und vollständig beschrieben (Bindung an Version/Hash, `catalog_differs`, `consent_required`, Timeout-Begründung). Keine Befunde, da es sich nicht an Vereins-Admins richtet.
- Ablauf beim Einrichten nach `catalog_differs`: nachvollziehbar – Katalog wird automatisch neu geladen, Fehlertext bleibt an Ort und Stelle stehen (Karte bzw. Dialogzeile), Admin muss nur erneut klicken.

Urteil: OK
