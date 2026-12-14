# UX-Review Runde 1

Geprüft: Diff main...HEAD (Texte de/en, Erneut versuchen in Schritt 3, Zurücksetzen nach „Wie bei einer anderen Person“, Abteilungsleitung bei vorhandener Funktion, noneLeft/noneAtAll). Vokabular Funktion/Zugang/Person/Administration wird eingehalten; en nutzt role/account. Alle neuen Texte laufen über i18n (de+en). Leer-, Fehler- und Rechtezustände sind bedacht (Hinweis mit role="note", Meldungen mit role="status", Karten bleiben bei Ladefehler wählbar). Assistenten-Verhalten „Später“/„Jetzt nicht“ ist unverändert.

## Befunde
1. [niedrig] personCopy.undo / Zurücksetzen – „Zurücksetzen“ klingt nach „alles zurück auf Anfang“, gemeint ist nur die Übernahme. Der Meldetext erklärt es, der Knopf selbst nicht → „Übernahme rückgängig“ (en: „Undo taking over“). Kein Muss.
2. [niedrig] copy-from-person.tsx – Nach Klick auf „Zurücksetzen“ verschwindet der Knopf, der Fokus fällt auf die Seite zurück. Tastatur- und Screenreader-Nutzer verlieren die Position → Fokus auf die Statuszeile `data-copy-undone` oder den Link „Wie bei einer anderen Person“ setzen.
3. [niedrig] personCopy.reason.scopeMismatch – Kürzer, aber „passt nicht zum Bereich (Verein oder Abteilung)“ sagt nicht, was nicht passt. Eine Vereinsleitung muss raten → „Die Funktion gilt hier für eine andere Ebene (Verein oder Abteilung) als bei der anderen Person. …“.
4. [niedrig] personWizard.roles.loadFailed (en) – „So some may be missing here.“ wirkt holprig → „Some may be missing here.“ Das de „Deshalb fehlen hier vielleicht welche.“ ist in Ordnung.
5. [niedrig] copy-from-person – Bei „noch keine andere Person hat einen Zugang“ bleibt der Link „Wie bei einer anderen Person einrichten“ sichtbar und führt in einen leeren Dialog. Der neue Text erklärt es gut, der Umweg bleibt aber → optional Link nur zeigen, wenn Kandidaten da sind (neue Funktion, daher nur Hinweis).
6. [niedrig] person-wizard.tsx – „Erneut versuchen“ im Assistenten erhöht nur `attempt`. Im Wechsel-Assistenten wird vorher der Entwurf gesichert. Beim Anlegen kommt der Entwurf aus dem Speicher, das sollte reichen. Prüfen, dass Schritt und Eingaben beim Neuladen nicht zurückspringen (im Browsercheck mitnehmen).

Positiv: Der Hinweis „Abteilungsleitung hat sich gerade geändert … bitte versuche es noch einmal“ sagt, was zu tun ist, und der Dialog bleibt offen. noneLeft („Alle aktiven Mitglieder leiten diese Abteilung schon.“) passt jetzt zum Ort. Die Vorlage wird bei vorhandener Funktion nicht stillschweigend erweitert, und es gibt nur eine Bestätigung. rolesWithoutAccess und rolesOnPersonPage sind kürzer und sagen, wo es weitergeht.

Urteil: OK
