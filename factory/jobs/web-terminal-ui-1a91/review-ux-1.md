# UX-Review Runde 1

## Befunde

1. [niedrig] `admin.terminal.unavailable` (de/en) – Der Text nennt das Admin-Werkzeug „vos-supervisor“ als Lösung. Für ehrenamtliche Vorstände ohne Technikhintergrund ist das Fachjargon, den sie nicht einordnen können (und oft auch nicht selbst ausführen dürfen/können). → Formulierung allgemeiner halten, z. B. „Wer den Server betreut, kann es einschalten“ oder zusätzlich auf eine Doku-Seite verweisen statt auf einen Kommandozeilenbefehl.

2. [niedrig] Einstiegskarte (`intro`) – Die Warnung ist klar und auf Deutsch gut verständlich, aber es gibt keinen Hinweis, was „Befehle“ überhaupt sind bzw. dass man ohne Vorwissen besser „Jetzt nicht“ wählt. Das ist aber bereits implizit durch „Was du nicht verstehst, tippe nicht ein“ abgedeckt – kein Änderungsbedarf, nur als Beobachtung vermerkt.

3. [niedrig] Tastatur-Hinweis (`admin.terminal.keys`) – „Um das Terminal zu verlassen, drück Esc und gleich danach Tab oder Umschalt+Tab“ ist für sehende Nutzer am Bildschirm sichtbar (WCAG 2.1.2 erfüllt), aber für Screenreader-Nutzer, die den Bildschirmleser-Modus erst nach dem Start einschalten müssen, kommt der Hinweis evtl. zu spät – er steht zwar vor dem Terminal im DOM und wird per `aria-describedby` verknüpft, das ist ausreichend. Kein Änderungsbedarf.

Alle übrigen Anforderungen sind erfüllt:
- Einstiegskarte mit Erklärung, Warnung, Limits (60 min, 15 min Idle, ein Terminal je Konto), „Terminal öffnen“ und „Jetzt nicht“ (führt zurück zu `/verwaltung`). „Später“ fehlt bewusst und nachvollziehbar begründet (nichts zu merken).
- Bestätigung (Re-Auth) läuft nur, wenn `check` vorher 204 meldet – kein unnötiges TOTP-Abfragen, wenn ohnehin kein Start möglich wäre.
- Zustände `checking`, `connecting` (mit Hinweis auf bis zu 1 Minute beim ersten Start nach einem Update), `connected`, `ended` mit je eigenem, verständlichem Text pro Endgrund, `unavailable`, `already_open`, `error`, `forbidden` – alle vorhanden und mit „Neu verbinden“ bzw. „Zur Verwaltung“ versehen.
- Nach `session_ended` wird der Anmeldestatus neu geholt, sodass die Nutzer sauber zur Anmeldung geführt werden statt in einem unklaren Zwischenzustand zu landen.
- Texte sind durchgehend klar, ohne unnötigen Jargon, vollständig über i18n (de/en) gepflegt, Fehlertexte sagen jeweils, was zu tun ist („Schließ es dort und verbinde dann neu“, „Prüf die Verbindung und versuche es erneut“).
- Auffindbarkeit als Kachel auf `/verwaltung` (nicht in der Navigationsleiste) ist nachvollziehbar begründet (Leiste ist mit 5 Zielen unter 600 px bereits voll) und für Kassierer/Vorstände, die selten im System sind, plausibel – sie landen ohnehin meist auf der Verwaltungsübersicht.
- Handy-Hinweis vorhanden und nur unterhalb der `medium`-Breakpoint sichtbar; die Seite bleibt laut Spec/Build ohne waagrechten Überlauf.
- Rechteprüfung: ohne `core.terminal.use` weder Kachel noch Zugriff (Forbidden-Seite), konsistent mit dem Rest der Oberfläche.
- „Beenden“ ist ein normaler, klar beschrifteter Knopf außerhalb des Terminal-Rahmens, kein versteckter Shortcut.
- Kein Assistent nötig/vorhanden – für diesen einmaligen, klar abgegrenzten Ablauf angemessen.

Urteil: OK
