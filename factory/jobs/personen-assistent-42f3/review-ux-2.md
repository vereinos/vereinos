# UX-Review Runde 2

Geprüft: `personWizard.*` und `people.access.*` (de), `step-access.tsx`, `step-check.tsx`, Abschlussseite, Build-Notiz. Maßstab: Alltagssprache, Intuition.

## Behoben aus Runde 1
1. E-Mail für neue Personen: behoben. Wer „Einladung per E-Mail senden“ wählt, bekommt direkt in der Karte das Feld „E-Mail-Adresse“ mit Hinweis, wohin sie gespeichert wird und woher die Mail kommt. Gesperrt ist die Karte nur noch aus echtem Grund (Postfach fehlt, Verein führt keine Adressen) und der Grund nennt den Ausweg („Erzeuge einen Link.“).
2. Gleichnamigkeit: behoben. Die Wahl heißt „Noch keinen Zugang einrichten“ mit „Einladen kannst du später auf der Personenseite.“ „Jetzt nicht“ bleibt dem Abbruch vorbehalten.
3. Funktion ohne Zugang: behoben. Der Hinweis erscheint schon in Schritt 4 bei „kein Zugang“ und in Schritt 5 mit Knopf „Zugang wählen“. Der Text ist ehrlich und nennt den Weg („Funktion vergeben“ auf der Personenseite).
4. Grund für das gesperrte „Weiter“: behoben („Wähle zuerst eine Möglichkeit, dann geht es weiter.“, per aria-describedby verknüpft).
5. Erklärsätze: behoben (Gruppen von Hand / mit Regel, „Funktionen wirken erst mit Zugang“, „Zugang heißt: Die Person kann sich anmelden.“).
6. „Du kannst gleich weitermachen.“: behoben.
7. Link nur jetzt: behoben, steht auf der Abschlussseite („Bitte kopiere den Link jetzt oder zeige den QR-Code …“).

## Befunde
1. [niedrig] Schritt 3 – Laden der Vorlagen ohne eigene Meldung. Fehlen sie, fehlen nur Karten, ohne Hinweis. → Als Folge vormerken, kein Blocker.
2. [niedrig] `personWizard.rolesWithoutAccess` – Der Satz „Ohne Zugang bekommt die Person {{roles}} jetzt nicht.“ ist etwas sperrig, wenn mehrere Funktionen genannt werden. → Bei Gelegenheit kürzen, etwa „{{roles}} wird erst mit Zugang vergeben.“ Verständlich ist er jetzt schon.
3. [niedrig] `personWizard.check.submit` – „Mit Passkey bestätigen und einrichten“ nennt den Passkey ohne Erklärung. Der Dialog selbst führt weiter, und `confirmDetail` hilft. → Nur beobachten.

Zustände (leer, Handy, fehlende Rechte, Teilfehler, Ladefehler mit Wiederholen, Neuladen) sind bedacht. Ohne KI nicht betroffen.

Urteil: OK
