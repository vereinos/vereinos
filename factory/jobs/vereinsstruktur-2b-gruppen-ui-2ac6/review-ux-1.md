# UX-Review Runde 1

## Befunde
1. [niedrig] `pages/admin-groups.tsx` (Leerzustand mit `write`) – Der Hinweis „Gruppen einrichten?“ erscheint nur, solange die Liste leer ist; sobald eine Gruppe von Hand ohne Assistenten angelegt wurde, ist der Wiedereinstieg zwar über das Seitenmenü „Assistent starten“ möglich, aber dort nicht offensichtlich beschriftet als Fortsetzung für eine zweite Gruppe. Kein Blocker, da laut Spec/AK 9 der Hinweis nur auf der leeren Seite vorgesehen ist und das Menü den Einstieg erlaubt.
2. [niedrig] `components/group-rule-editor.tsx` – Beim Entfernen einer Zeile wandert der Fokus sinnvoll zur Nachbarzeile, aber es gibt keine Live-Region-Ansage „Zeile entfernt“; bei Tastatur-/Screenreader-Nutzung ist der Effekt nur über den Fokuswechsel erkennbar. Für die vorgesehene Zielgruppe (ehrenamtliche, meist sehende Nutzer) unkritisch, aber eine kurze `aria-live`-Bestätigung wäre eine runde Ergänzung für 2c.

Ansonsten entspricht die Umsetzung sehr genau der Spezifikation und dem Vorbild der Abteilungsseiten:
- Assistent hat auf jedem Schritt „Später“ (merkt Zustand, kommt wieder) und „Jetzt nicht“ (bleibt weg, über Seitenmenü neu startbar) – genau wie in AK 9 verlangt, inkl. Teilerfolgs-Meldung beim Mitglieder-Hinzufügen.
- Ablauf ist kurz: vier Schritte, Key folgt automatisch dem Namen (hinter „Mehr“ versteckt), „Mitglieder wählen“ ist überspringbar, Regel-Editor zeigt vor dem Speichern „Wirkt heute für N Mitglieder“ entprellt – gute Vorschau statt Rückfrage.
- Löschen hat Rückfrage mit Fokus auf „Abbrechen“ (`ConfirmDialog`), passend zu „Rückgängig statt Rückfrage wo möglich“ – da Löschen nicht rückgängig zu machen ist, ist die Rückfrage hier angemessen und der Text sagt das auch klar („Das lässt sich nicht rückgängig machen“).
- Texte sind klar, ohne Fachjargon, mit konkreten Beispielen („Übungsleiter“, „Jugend Fußball“); Fehlermeldungen (`useGroupErrorText`) übersetzen alle Codes aus 2a in Text, inkl. feldbezogener Anzeige im Regel-Editor je Zeile statt eines allgemeinen Fehlers.
- Leer-, Lade-, Fehler- und Rechte-Zustände sind durchgängig bedacht (Liste: loading/error mit „Erneut versuchen“/forbidden/empty vs. emptyWrite; Mitgliederseite ohne `groups.read` zeigt den Abschnitt gar nicht und ruft die API nicht auf; Filter schließen sich gegenseitig aus wie in der Spec gefordert).
- Mobile: Knöpfe brechen bei 360 px um (`wrapButtonClass`), die Navigation wurde bewusst zu „Struktur“ mit Unterreitern zusammengeführt, um die Rail nicht auf acht Ziele zu bringen – nachvollziehbar und im Build-Dokument begründet, bleibt aber eine Abweichung von der wörtlichen Spec-Vorgabe „Eintrag Gruppen direkt nach Abteilungen“; laut Build-Notiz vom Orchestrator so vorgegeben.
- Kein „KI“-Zustand vorgesehen bzw. nötig in diesem Teil.

Urteil: OK
