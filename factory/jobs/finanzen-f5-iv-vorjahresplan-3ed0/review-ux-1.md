# UX-Review Runde 1

Geprüft: spec.md, build.md, Diff (Oberfläche, Locales de/en, Fehlertexte, Hilfe de/en, Verfahrensdoku Abschnitt 14). Die Entscheidungen vom 2026-11-29 sind wie vorgegeben umgesetzt (Angebot nur ohne Version im Planjahr, kein Angebot bei Vorjahresentwurf, deaktivierte Kategorien mit Zusatz, Beträge 1:1 mit Hinweis, Wortlaut „Aus Haushaltsplan {{prev}} übernehmen“ / „Leer aufstellen“).

Fotos angesehen (WT/.cache/browsercheck/20261129T203340Z/vorjahr/screenshots/finanzen-vorjahr/haushalt/, 360 px):
- mobile-hell/…/01-haushaltsplan-aus-dem-vorjahr-angeboten.png
- mobile-hell/…/02-haushaltsplan-aus-dem-vorjahr-ubernommen.png
- mobile-dunkel/…/01-haushaltsplan-aus-dem-vorjahr-angeboten.png

Eindruck: Leerer Zustand klar. Erklärtext, dann der volle Hauptknopf (breit, über 48 px, gut lesbar in hell und dunkel), darunter die Zusammenfassung (Version, Tag, Positionen, Summen) in Fließtext mit Umbruch, kein seitliches Scrollen. „Leer aufstellen“ liegt darunter und fällt auf dem 360-px-Foto knapp unter die Falz, die Reihenfolge Hauptweg zuerst ist aber richtig. Die Zusammenfassung ist verständlich, auch für Selten-Nutzer.

## Befunde
1. [niedrig] Foto „übernommen“ – zeigt nur den unteren Teil (Positionen, Summen); die Meldung „Version 1 aus dem Plan … übernommen – Beträge bitte prüfen“, der wichtigste Hinweis, ist auf keinem Foto sichtbar. → Zusätzlich ein Foto direkt nach dem Klick (Meldung im Bild) vor dem Ändern aufnehmen, damit belegt ist, dass sie am Handy sichtbar ist.
2. [niedrig] Texte – „Plan {{prev}}“ in der Erfolgsmeldung, „Haushaltsplan {{prev}}“ am Knopf: zwei Begriffe für dasselbe. → Wenn der Wortlaut nicht fest vorgegeben ist, in der Meldung „Haushaltsplan“ verwenden.
3. [niedrig] Zusammenfassung – Sie nennt nicht, dass Positionen mit deaktivierter Kategorie dabei sind; der Hinweis kommt erst nach der Übernahme („deaktiviert“ an der Position, Hilfe). Akzeptabel, da „Entfernen“ ein Klick ist. → Optional später: „davon {{n}} mit deaktivierter Kategorie“.
4. [niedrig] Hilfe `#aufstellen` (de/en) – der neue Absatz ist sehr lang und enthält Übernahme, Fehlerfälle und deaktivierte Kategorien in einem Block. → Beim nächsten Anfassen in zwei bis drei kurze Absätze teilen, Fehlerfälle getrennt.
5. [niedrig] Fehlertexte 409 – `budget_exists` („…etwa aus einem anderen Fenster. Die Seite ist neu geladen und zeigt ihn.“) und `budget_changed_budgetCopy` („…bitte prüfe die angebotene Version und übernimm sie noch einmal.“) sind verständlich, freundlich und sagen, was zu tun ist. Kein Änderungsbedarf; bei `budget_changed`, wenn danach kein Angebot mehr erscheint, passt „angebotene Version“ nicht ganz, der Fall ist aber selten.

Weitere Punkte ohne Befund: de und en vollständig und parallel (inkl. Singular/Plural der Zusammenfassung), keine festen Texte im Code, Zustände bedacht (Laden mit Platzhalter statt Flackern, Vorjahresfehler ohne Meldung, ohne Recht kein Knopf und kein Abruf, Hinweis `budget.mayNot`), Verfahrensdoku Abschnitt 14 (Satz „beginnt leer“ ersetzt, Routentabelle, Prüfprotokoll, Änderungsverzeichnis) stimmig mit Umsetzung. Kein Assistent, daher „Später“/„Jetzt nicht“ laut Spec nicht nötig.

Urteil: OK
