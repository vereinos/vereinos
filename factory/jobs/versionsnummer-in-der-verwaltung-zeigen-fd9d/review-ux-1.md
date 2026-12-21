# UX-Review Runde 1
## Befunde
1. [niedrig] Seite Verein, Fehlertext – "Die Version ließ sich gerade nicht abfragen." sagt nicht, was zu tun ist → Zusatz wie "Lade die Seite neu." (de/en); die Spezifikation lässt bewusst keinen Knopf zu, ein Satz genügt.
2. [niedrig] Seitenleiste eingeklappt – Das Info-Symbol erscheint ohne Wort "Version"; Tooltip und Name lauten nur "VereinOS 2026.12.6" → ausreichend verständlich; optional "Version VereinOS …" für Screenreader. Kein Muss.
3. [niedrig] Seitenleiste 96 px – label-small mit Umbruch "VereinOS / 2026.12.6" ist klein, für ältere Mitglieder knapp lesbar → vertretbar, weil dieselbe Angabe auf der Seite Verein in body-large steht (dort auch am Handy).
4. [niedrig] docs/verein.md – Abschnitt "Version von VereinOS" steht in einer API-Seite; der Satz nennt Pfade (`/vos/health`) und ist für Vorstände wenig hilfreich → optional einen Hinweis in der Anwenderdoku zur Verwaltung ergänzen.

Bewertung: Die Version steht an fester Stelle (Seite Verein, ab 600 px zusätzlich unten in der Rail), als normaler markierbarer Text mit klarer Beschriftung "Version" und ohne Fachjargon. Am Handy ist sie auf der Seite Verein erreichbar. Zustände (laden, Fehler, eingeklappt, Mitgliederbereich) sind bedacht; Texte liegen in de und en über i18n. Entwicklungsversionen erscheinen wörtlich.

Urteil: OK
