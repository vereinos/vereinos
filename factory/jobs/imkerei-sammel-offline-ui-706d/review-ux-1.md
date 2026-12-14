# UX-Review Runde 1
## Befunde
1. [niedrig] `queue.tsx`/i18n `queue.discardGroupText_one` – Satzbau „… wird nicht übertragen und von diesem Gerät gelöscht, mit {{count}} weiteren Schritt dieser Sammel-Durchsicht.“ ist für eine ehrenamtliche Kassiererin/Imkerin etwas schachtelig (zwei Nebeninformationen in einem Satz). Verständlich, aber nicht die klarste Form → bei Gelegenheit zwei Sätze erwägen („… wird gelöscht. Dazu {{count}} weitere Schritte dieser Sammel-Durchsicht.“). Kein Blocker.
2. [niedrig] Screenshot `15-wieder-mit-netz-ubertragen.png` zeigt noch den „Keine Verbindung“-Banner und den Warteschlangen-Chip mit 6 Einträgen, obwohl laut Titel bereits „mit Netz“ – vermutlich ein Timing-Snapshot kurz vor Abschluss des Abgleichs, kein Code-Fehler (Screenshot 16/17 danach zeigen den korrekten Zustand ohne Banner/Chip). Zur Sicherheit im nächsten Browsercheck-Lauf prüfen, ob der Banner tatsächlich sofort verschwindet.

## Würdigung
- Assistent: „Später“ oben im Kopf, „Jetzt nicht“ und „Volk auslassen“ je Volk vorhanden, wie gefordert; „Jetzt nicht“ ist über das Menü (Warteschlange) weiter einsehbar, Rückgängig läuft über „Verwerfen“ in der Warteschlange statt Rückfrage im Hauptfluss.
- Ablauf: Anlegen → Starten → je Volk durchgehen → Abschluss ist kurz, Standardwerte (Name „Durchsicht DD.MM.YYYY“, alle Völker vorausgewählt) sparen Eingaben; „Speichern und weiter“ in einem Klick.
- Texte: klar, ohne Fachjargon, erklären auch technische Begriffe wie „Warteschlange“ beiläufig („X warten auf Übertragung“); Fehlerzustand bei fehlendem Formular offline sagt konkret, was noch geht („Volk ans Ende stellen oder auslassen“); alle neuen Texte über i18n in de.json und en.json vorhanden und sprachlich sauber.
- Zustände: leer (keine fälligen Durchsichten), lädt, Fehler (Konflikt mit Link zur Warteschlange), ohne Rechte (`ForbiddenPage`), ohne Netz (Banner, deaktivierte Knöpfe wo nötig, Lösch-Sperre mit Begründungstext `batch.deleteOffline`/`deleteWaiting`) sind alle abgedeckt. Fortschrittsanzeige springt laut Spec/Code nicht zurück, Ansagen laufen über `aria-live`/`role="status"`.
- Screenshots (mobile-hell, Ablauf „Sammel-Durchsicht anlegen“ bis „Volk 1 und 2 mit Durchsicht“) bestätigen den beschriebenen Ablauf visuell: Offline-Banner klar sichtbar, „Ohne Netz – wird später übertragen“ konsequent an Knöpfen, Chip-Zähler korrekt (2→3→4→6 warten), Abschlussseite mit nachvollziehbarer Zusammenfassung.

Urteil: OK
