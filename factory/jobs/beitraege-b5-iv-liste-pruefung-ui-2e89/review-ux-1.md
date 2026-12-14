# UX-Review Runde 1
## Befunde
1. [niedrig] `audit.col.sub` / `Who` – „Von (Kennung)“ mit acht Zeichen einer pseudonymen ID sagt Kassenprüfern nichts → Spaltentitel „Geändert von (interne Kennung)“ und in der Hilfe ein Satz, dass die volle Kennung in der CSV steht.
2. [niedrig] `collection-new.tsx` `PrenoticeList` – Nach dem Drucken lädt die Vorschau neu; die Erfolgsmeldung nennt das („Hinweise oben sind neu geladen“), aber der Fokus bleibt am Knopf. Das ist ausreichend, am Handy liegen die Hinweise aber weit oben → optional auf die aktualisierten Hinweise verweisen oder die Meldung als `role=status` ankündigen (prüfen, ob `PageMessage` das schon tut).
3. [niedrig] `audit.tsx` Karten – Jede Karte hat eine `h2` (Zeit), daneben steht der `h2` „Für die Prüfakte“; die Gliederung ist flach → Karten-Titel als `h3` oder `<p>` mit Stärke.
4. [niedrig] `docs/hilfe/de/beitraege-einzug.md` – Doppelte Leerzeile vor `## Kassenprüfung`, der „Kassenprüfung“-Begriff steht in der Hilfe auch für die Prüfer selbst („gib den Einzug der Kassenprüfung“) → harmlos, Leerzeile entfernen.
5. [niedrig] `return-dialog.tsx` – Knopf „Noch einmal versuchen“ statt des Spec-Wortlauts „Erneut versuchen“; `action.retry` wird vermutlich überall so genannt → gleicher Begriff, kein Handlungsbedarf.

Positiv: Abschnitt „Vorabankündigung“ erklärt den Nachweis („Liste erzeugt am“) in Klartext, Sprachauswahl mit Vorgabe UI-Sprache, gesperrte Knöpfe nennen den Grund (offline, Vorschau lädt) per `aria-describedby`, Doppelklick gesperrt, Fehler- und Popup-Texte vorhanden. Kassenprüfung deckt leer, lädt, Fehler, ohne Rechte, offline und `since: null` ab; Details in Klartext, unbekannte roh; Tabelle mit `th scope`, am Handy Karten, Ziele mindestens 48 px. Der Rücklastschrift-Dialog nennt die Unumkehrbarkeit und zeigt Laden, Fehler und Wiederholen sauber. Texte de/en vollständig, Hilfe mit `#kassenpruefung` verlinkt. Kein Assistent nötig (laut Spec).

Urteil: OK
