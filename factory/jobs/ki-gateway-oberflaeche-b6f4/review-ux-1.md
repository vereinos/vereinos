# UX-Review Runde 1

## Befunde
1. [niedrig] `admin-ai.tsx` Feld „Adresse des Dienstes“ – Fachbegriffe wie „Basis-URL“, „Modell“, „llama.cpp, Ollama, vLLM, Mistral“ setzen technisches Vorwissen voraus, das ein Vorstand ohne KI-Hintergrund nicht hat → unvermeidbar für diese Einrichtung (Vorbild CLI/Home Assistant), aber die vorhandenen Platzhalter/Hinweistexte mit Beispieladressen mildern das bereits gut ab; kein Änderungsbedarf, nur als Beobachtung für eine spätere Einstiegshilfe (z. B. Verweis auf fertige Empfehlungen) vermerkt.
2. [niedrig] `ai.thirdCountry` / Hilfeseite „Art. 44 ff. DSGVO“ bzw. „Art. 28 DSGVO“ – Gesetzesverweise bleiben in einem sonst klar formulierten Satz stehen → für Vorstände ohne Rechtskenntnis unwichtig, da der Text davor und danach den Sinn in Alltagssprache erklärt; keine Änderung nötig.

## Positives (keine Befunde, aber geprüft)
- Kein Assistent nötig: Laut Spezifikation ist die Seite bewusst ein Einstellungsformular wie `admin-mail.tsx`, daher entfällt „Später“/„Jetzt nicht“ zu Recht; „Abbrechen“ = Seite verlassen, das ist konsistent umgesetzt.
- Ablauf: Drittland-Hinweis und Pflichtfeld „Garantie“ erscheinen nur bei Bedarf (Land außerhalb EU/EWR), AVV-Hinweis nur bei „Bei einem Anbieter“ und unangehaktem Kästchen; beim Wechsel zu „Im eigenen Netz“ werden Land/Garantie/Empfänger automatisch zurückgesetzt – keine doppelte Dateneingabe, sinnvolle Fokussierung.
- API-Schlüssel: Feld bleibt nach dem Speichern immer leer, Hinweistext „Gesetzt – zum Ersetzen neu eingeben“ bzw. „Noch kein Schlüssel gespeichert“ ist klar; „Schlüssel entfernen“ deaktiviert sichtbar das Eingabefeld; `key_unreadable` zeigt eine verständliche Warnung mit Handlungsanweisung.
- Rehost-Schutz: Fehlertext „Die Adresse zeigt auf einen anderen Dienst. … gib den Schlüssel für diesen Dienst ein oder hake „Schlüssel entfernen“ an“ sagt genau, was zu tun ist.
- Verbindung testen: Button nur bei gespeicherter Einrichtung sichtbar, Hinweis bei ungespeicherten Änderungen („Der Test nutzt noch die alten Angaben“), Ergebnis mit Modell und Dauer, bei Fehlschlag Verweis auf Hilfeseite (`/hilfe/ki#test`). Fehlercodes (`timeout`, `provider_error`, `invalid`, `too_large`, `busy`, `key_unreadable`, `not_configured`) haben je eine klare, handlungsorientierte Übersetzung ohne Fachjargon.
- Entfernen: Bestätigungsdialog mit Konsequenz („Danach ist die KI aus, und Assistenten arbeiten ohne Vorschlag“), frische Bestätigung über `useReauth` wie bei Mail.
- Zustände: Laden (`role=status`), Fehler beim Laden mit „Erneut versuchen“, keine Berechtigung mit Verweis auf einen Admin, leere Einrichtung mit eigenem Hinweistext und ausgeblendetem Test-Bereich – alle vier Zustände sind bedacht. Feldfehler erscheinen am Feld, und der Fokus springt automatisch zum ersten fehlerhaften Feld.
- Texte: alle Strings über i18n (`de.json`/`en.json`), inhaltlich und in der Begriffswahl deckungsgleich zur Hilfeseite `/hilfe/ki` (gleiche Begriffe wie „Gesetzt“, „Angemessenheitsbeschluss“, „Standardvertragsklauseln“, „Auftragsverarbeitungsvertrag liegt vor“). Hilfeseite ist in klarer, bürgernaher Sprache geschrieben, mit konkreten Beispielen und Fehlerursachen beim Verbindungstest.
- CLI: unverändert, daher keine Begriffsabweichung zu prüfen; Begriffe der Oberfläche stimmen laut Build-Notiz mit der CLI überein (`processorContractHint` inhaltlich wie CLI).
- Mobil/Darstellung: laut Build-Notiz `./scripts/browsercheck --core` grün inkl. 360 px und Kontrast/axe für die neue Seite.

Urteil: OK
