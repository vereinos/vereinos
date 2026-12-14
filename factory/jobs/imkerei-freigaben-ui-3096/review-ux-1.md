# UX-Review Runde 1

## Befunde
1. [niedrig] `apiary-sharing.tsx` `Members`: Beim ersten Laden der Freigaben-Liste (`members.isPending`) erscheint gar nichts, kein Lade-Hinweis. Entspricht der Spec-Vorgabe ("Abschnitt erscheint nur, wenn die Liste geladen ist") und ist bei der üblichen Ladezeit unauffällig; falls das Verzeichnis-/Backend künftig langsamer wird, wäre ein kurzer `state.loading`-Text (wie im Hinzufügen-Dialog) für Vorstände am Handy hilfreicher als eine leere Fläche.
2. [niedrig] Radioknöpfe in Person- und Rollenauswahl sind nur 20×20 px, die Zielgröße ≥48 px wird über das ganze `<label>` (`min-h-12`) erreicht – wie an anderer Stelle im Modul, vom Build selbst als bewusster Kompromiss benannt. Kein neuer Befund, nur dokumentiert.
3. [niedrig] axe meldet "color-contrast ungeprüft" beim `ConfirmDialog` für "Freigabe entfernen" (Hintergrund hinter dem modalen Dialog) – laut Build ein bestehendes Muster aller `ConfirmDialog`s, kein neues Problem.

## Prüfung im Einzelnen
- **Assistent:** Laut Spec bewusst kein Assistent (kurzer, direkter Dialog wie andere Dialoge im Modul); daher korrekt kein "Später"/"Jetzt nicht". Passt zur Vorgabe.
- **Ablauf:** Wenige Schritte (Suche → Person wählen → Rolle wählen → Hinzufügen), sinnvoller Standardwert "Ansehen", keine doppelte Eingabe. Entfernen und Verlassen sind über `ConfirmDialog` abgesichert statt reiner Rückfrage ohne Kontext – Rückgängig ist hier naturgemäß nicht möglich (Zugriffsentzug), eine Bestätigung ist daher angemessen statt überflüssiger Rückfrage. Rollenwechsel speichert sofort ohne Zwischenbestätigung, mit `aria-live`-Rückmeldung ("Rolle von … geändert") – gute Wahl für wenige Klicks.
- **Texte (de/en):** Klar, ohne Fachjargon, erklären Konsequenzen in Alltagssprache ("sieht den Stand mit Ort und allen Völkern", "Was die Person hier erfasst hat, bleibt in der Stockkarte", "Dein Zugriff endet sofort, und die Offline-Kopien … werden gelöscht"). Fehlermeldungen sagen, was zu tun ist ("Bitte später erneut versuchen.", "Bitte eine Person wählen."). Alle neuen Texte liegen unter `sharing.*` in `de.json`/`en.json`, keine Hartkodierung im Code gefunden. 409/503 werden mit den in der Spec vorgegebenen Texten abgefangen, alle anderen Fehler über die generische `MutationError`.
- **CLI:** Keine CLI-Änderungen in diesem Job (reine Oberfläche); nicht betroffen.
- **Zustände:** Leer ("Noch keine Helfer.", "Keine weiteren Mitglieder im Verzeichnis.", "Niemand passt zu dieser Suche."), lädt (Dialog zeigt `state.loading`, Liste siehe Befund 1), Fehler (eigener `Alert` mit "Erneut versuchen" sowohl für Liste als auch Verzeichnis, getrennte Texte für 503/409/offline), ohne Rechte (Abschnitt erscheint gar nicht für Nutzer ohne `manageApiary`/`isShared`, laut AK1 per Test geprüft), ohne Netz (alle Schreibknöpfe aus, Begründung per `aria-describedby`, Text "Freigaben nur mit Netz."). Zustand "ohne KI" ist für dieses Feature nicht einschlägig (keine KI-Funktion betroffen).
- **Browserbericht** (`.cache/browsercheck/20261103T154526Z`): Alle Abläufe grün, Exit 0, axe ohne neue Befunde über den zuvor genannten, bereits dokumentierten Hinweis hinaus; 360 px und Desktop, hell/dunkel abgedeckt.
- **Datenschutz-Berührung der Oberfläche:** Namen/`userId` erscheinen nur im Arbeitsspeicher (`gcTime: 0`), nicht in Logs oder Fehlermeldungen, passend zur Spec.

Urteil: OK
