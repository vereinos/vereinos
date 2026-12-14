# UX-Review Runde 1

## Befunde
1. [niedrig] `queue.tsx` / `queue-status.tsx` – Auf der Warteschlangen-Seite selbst erscheint zusätzlich zum Seiteninhalt weiter oben der Chip „n warten auf Übertragung“ (Screenshot `11-warteschlange.png`); das ist auf der Zielseite redundant, verwirrt aber nicht, da er anklickbar bleibt und den gleichen Text wie die Überschrift der Liste trägt. Kein Handlungsbedarf, nur als Hinweis festgehalten.
2. [niedrig] Konflikt-Zustand (`conflict`, Gründe 400/403/404/409/413) ist in Spec und Code sauber mit „Jetzt senden“/„Verwerfen“/„Neu erfassen“ umgesetzt, aber es liegt kein Screenshot davon vor (nur der ungestörte Ablauf bis zum Neuladen ohne Netz). Keine Rückfrage an diese Runde, da die Texte (`queue.reason.*`) im Diff klar und verständlich sind und die Browserprüfung laut `build.md` grün ist – reine Dokumentationslücke der Scratchpad-Screenshots, kein Code-Mangel.

## Würdigung
- Assistent: „Später“ und „Jetzt nicht“ bleiben in der Runde erhalten (`round-page.tsx`, Screenshot `08-ohne-netz-runde.png`), kein neuer Assistent nötig, wie von der Spec gefordert.
- Rückmeldung bei Offline-Speichern ist klar und beruhigend: Banner „Keine Verbindung. Du siehst, was schon geladen ist. Die Runde speichert auf dem Gerät und überträgt später; alles andere geht erst wieder mit Netz.“ plus Live-Ansage „Ohne Netz gespeichert: …“ je Volk/Schnellkontrolle (`round.savedOffline`, `round.quickCheckOffline`, `role="status"`). Für Imker ohne Empfang am Stand ist damit eindeutig erkennbar, dass gespeichert, aber noch nicht übertragen wurde.
- Chip „n warten auf Übertragung“ / „Wird gesendet …“ / „n Konflikte“ ist `aria-live="polite"`, mind. 48 px hoch, farblich über Material-3-Tokens abgesetzt (Konflikte in Fehlerfarbe), und verlinkt auf `/queue` – gut auffindbar ohne eigenen Menüpunkt.
- `/queue`: klare, undramatische Texte ohne Fachjargon, keine internen Kennungen im DOM, „Verwerfen“ mit Bestätigungsdialog, „Jetzt senden“ korrekt deaktiviert ohne Netz (Screenshot `11-warteschlange.png`), Leerzustand „Nichts wartet auf Übertragung.“ vorhanden.
- Zustände bedacht: leer (`queue.empty`), lädt (Standard-`Loading`), Fehler/Konflikt mit Grund in Alltagssprache (z. B. „Keine Berechtigung mehr für diesen Stand“), ohne IndexedDB (`queue.unavailable`), Schnellkontrollliste offline „Ohne Netz nicht verfügbar.“, Stand-Liste/-Seite offline mit Zeitstempel „Ohne Netz – Stand vom …“. Rechte-Verlust zeigt sich als Konflikt, nicht als stiller Datenverlust.
- Abmelden/Kontowechsel: Die Spec entscheidet bewusst gegen eine Warnung beim Abmelden im Modul (kein Abmelden-Knopf im Modul, Restrisiko in README dokumentiert); bei Kontowechsel (`bindAccount`) wird die Datenbank vor der ersten Anzeige geleert, unübertragene Einträge der vorigen Person gehen dabei ohne Warnung verloren – das ist eine ausdrückliche, dokumentierte Produktentscheidung dieser Spec und kein Implementierungsfehler. Für eine ehrenamtliche Kassiererin, die das Gerät kurz wechselt, ist das ein gewisses Risiko, aber außerhalb des Umfangs dieser Runde (siehe „Später“ in `spec.md`: „Abmelden im Modul, das die Warteschlange vorher leert oder warnt“).
- CLI: keine Berührung in diesem Diff.
- Texte durchgängig über i18n (`de.json`/`en.json`), freundlich, ohne Fachjargon, mit konkreter Handlungsanweisung bei Fehlern.

Urteil: OK
