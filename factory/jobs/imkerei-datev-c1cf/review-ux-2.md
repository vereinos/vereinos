# UX-Review Runde 2
## Befunde
Prüfung der Nacharbeit (817d937) gegen review-ux-1.md:

- UX-1 Rückfrage Kontenrahmen: behoben. Der Wechsel öffnet einen ConfirmDialog („Kontenrahmen auf SKR04 wechseln?“, sagt, dass Konten und Bestätigung zurückgesetzt werden); ungespeicherte Kontoeingaben werden eigens genannt; Abbrechen ändert nichts. Rückfrage statt Rückgängig ist begründet und akzeptabel.
- UX-2 Hinweis ungeprüfte Konten: behoben. Hinweis mit Link „Konten in den Einstellungen prüfen“ auf der Verkaufsseite, Download bleibt möglich, kein Flackern vor dem Laden.
- UX-3 Download-Fehler: behoben. Download per fetch/Blob; Meldungen als Sätze mit Handlungshinweis (Belegnummern, Zeitraum, später noch einmal, ohne Netz/Rechte); Servertext wird nie ungefiltert gezeigt. Erfolg: „Die Datei ist heruntergeladen. Gib sie deinem Steuerbüro.“
- UX-4 Fachjargon: behoben. „Automatikkonten“ und „Buchungsstapel“ sind aus den Texten entfernt; Kontenrahmen wird erklärt mit Standard-Empfehlung SKR03; Einleitung erklärt, was die Datei ist.
- UX-5 Abschnitt nur bei gewerblich: behoben.
- UX-6 Hinweise zu Berater-/Mandantennummer: behoben.
- UX-7 Schnellwahl/Leerhinweis: bewusst nicht übernommen, niedrig, als Backlog-Kandidat vertretbar.
- Alle neuen Texte über i18n (de und en vorhanden), Zustände (Laden, Fehler, ohne Netz, ohne Rechte) bedacht.

1. [niedrig] datev-export.tsx / Dialog – Schlägt das Speichern des Wechsels fehl, ist die Fehlermeldung nicht geprüft; der Dialog schließt vor dem Ergebnis. → Optional beobachten, kein Handlungsbedarf.
2. [niedrig] Text „Prüf …“ (Imperativ ohne e) ist umgangssprachlich, passt aber zur du-Anrede des Moduls.

Urteil: OK
