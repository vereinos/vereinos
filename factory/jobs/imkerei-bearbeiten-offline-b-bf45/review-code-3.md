# Code-Review Runde 3
Prüfungen: ./scripts/check – grün (laut Build-Protokoll, nicht erneut gestartet)

## Befunde
1. [niedrig] `web/imkerei/src/api/hooks.ts:498,559` – Die Kontozustand-Kennung `wrongAccount ? '!' : (boundAccount() ?? '-')` steht jetzt doppelt (in `editState` und in `useQueuedCreate`). → Könnte in eine kleine gemeinsame Hilfsfunktion (z. B. `ownerKey(queue)`) gezogen werden, um die Dopplung zu vermeiden; nicht dringend.
2. [niedrig] `web/imkerei/src/test/helpers.tsx:72-77` – Beide Zweige des neuen `typeof to === 'number'`-Ternarys rufen identisch `navigateTo?.(to)` auf; der Zweig dient nur der TypeScript-Überladungsauflösung von `NavigateFunction`, ist aber ohne Kommentar auf den ersten Blick wie toter Code lesbar. → Ein kurzer Kommentar („nur zur Typauflösung der Überladung“) würde das klarstellen.

Die eigentliche Sicherheitslücke aus Runde 2 (Review-Punkt „Neu erfassen“ ohne Kontoprüfung) ist sauber behoben: `useQueuedCreate` liest den abgelehnten Eintrag nur bei `ownEntries()`, der Abfrageschlüssel enthält den Kontozustand wie bei `editState`, und `discard(prefill.id)` nach dem Speichern prüft `ownEntries()` erneut zum Zeitpunkt des Erfolgs – damit bleibt ein fremder Eintrag stehen, auch wenn sich das Konto zwischen Vorbelegung und Speichern ändert. Beide neuen vitest-Fälle (412 beim Zurück/Vor-Navigieren; Kontowechsel während das Formular offen ist) decken die beiden Angriffsflächen ab und prüfen Verhalten (Formularinhalt, gesendete Requests, verbleibende Warteschlangen-Einträge), nicht Implementierungsdetails. Die Änderung ist minimal, bleibt im Modul `web/imkerei`, fügt keine neue Abhängigkeit und keine neue Datenart hinzu, und verletzt keine der Leitplanken (Stabilität, Sicherheit, Ressourcen).

Urteil: OK
