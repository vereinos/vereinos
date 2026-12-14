# UX-Review Runde 1

## Befunde
1. [niedrig] `web/app/src/pages/admin-records.tsx` – Derselbe Pencil-Button heißt je nach Zustand „Angaben ergänzen“ oder „Angaben bearbeiten“, zeigt aber immer das Stift-Symbol. Für den fehlenden Zustand würde ein Plus-Symbol die Dringlichkeit („es fehlt etwas“) klarer von der reinen Bearbeitung unterscheiden → optional, kein Pflicht-Fix.
2. [niedrig] `web/app/src/components/controller-dialog.tsx` – Liefert der Server für `dpo_appointed` einen Feld-Code, der nicht in `API_FIELDS` steht, wird die Meldung „Bitte prüfe die markierten Felder“ angezeigt, ohne dass ein Feld markiert ist (da die Radio-Auswahl keinen eigenen Fehlerzustand kennt). In der Praxis selten (das clientseitige `required`-Checking für `dpoContact` fängt den Hauptfall ab), aber falls der Server einen anderen Code zu `dpo_appointed` schickt, bleibt der Hinweis ohne erkennbaren Bezugspunkt.
3. [niedrig] `web/app/src/locales/de.json`/`en.json` – Fehlermeldung „invalid_chars“ nennt „Steuerzeichen“ (de) bzw. „control characters“ (en); für Laien ungewohnter Begriff, tritt aber nur bei eingefügtem Sonderzeichen-Müll auf (seltener Randfall), daher vertretbar.

## Würdigung
- Formular statt Assistent entspricht der Spec; „Abbrechen“ wirkt wie „Später“ (Hinweis bleibt stehen, Formular verwirft Eingaben), es gibt kein zusätzliches „Jetzt nicht“ nötig, weil kein Assistent läuft.
- Ablauf: ein Knopf, ein Dialog, Felder mit sinnvollen Hinweistexten (Hint-Text statt Platzhalter), DSB-Kontakt erscheint nur bei „Benannt“ – vermeidet unnötige Eingabefelder.
- Nach dem Speichern zeigt die Seite die neuen Werte sofort an (optimistisches Update), ohne Ladezustand zwischendurch; Fokus bleibt auf dem Knopf. Guter Kompromiss für seltene Nutzung.
- Fehlertexte sind konkret und sagen, was zu tun ist („Bitte kürze ihn“, „Bitte ausfüllen“); Feldfehler sind über `aria-describedby` verknüpft, Fokus geht automatisch zum ersten fehlerhaften Feld.
- Hinweisbox benennt genau, was fehlt (Liste statt Sammelsatz), und verlinkt bei fehlendem Vereinsnamen direkt zu den Vereinseinstellungen.
- Texte sind vollständig in de/en vorhanden, konsistent mit den Begriffen der Oberfläche (Markdown-Ausgabe nutzt dieselben Formulierungen wie Formular und Hinweisbox, etwa „Kein Datenschutzbeauftragter benannt“).
- Hilfeseiten (de/en) erklären den neuen Ablauf Schritt für Schritt in einfacher Sprache.
- Zustände: leer/fehlend (Hinweis + Liste), Fehler beim Speichern (`saveError`), ohne Recht (`forbidden` im Dialog sowie die generelle Forbidden-Seite), „ohne KI“ nicht einschlägig (kein KI-Bezug in diesem Feature).

Keine CLI-Berührung durch diese Änderung.

Urteil: OK
