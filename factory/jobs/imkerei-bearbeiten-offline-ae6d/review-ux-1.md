# UX-Review Runde 1

## Befunde
1. [niedrig] `web/imkerei/src/pages/queue.tsx`, `EditConflict` – „Meine Änderung anwenden“ lädt erst beim Klick den Server-Stand (`load()`); bis dahin ist nicht sichtbar, dass im Hintergrund etwas passiert außer dem `disabled`-Zustand des Knopfs selbst. Ein kurzer Ladetext oder Spinner-Beschriftung (z. B. „Lädt …“) würde älteren Nutzerinnen mit langsamer Verbindung mehr Rückmeldung geben, bevor der Vergleichs-Dialog erscheint. Kein Blocker, da der Knopf disabled ist und `queue.loadFailed` bei Fehlschlag informiert.
2. [niedrig] `web/imkerei/src/pages/inspection-form.tsx`, gesperrte Bearbeiten-Seite – der Hinweistext `inspection.offline.locked` erklärt den Grund gut und verlinkt zur Warteschlange; es fehlt aber ein Link zurück zur Durchsicht selbst (nur „Zur Warteschlange“). Nutzer, die nur nachsehen wollten, müssen über Browser-Zurück navigieren. Geringfügig, da Breadcrumbs oben weiterhin zur Durchsicht führen.

## Prüfung im Einzelnen
- **Assistent:** Kein neuer Assistent, wie in der Spezifikation vermerkt; „Später“/„Jetzt nicht“ entfallen zu Recht.
- **Konfliktdialog „Meine Änderung anwenden“:** Zeigt vor dem Überschreiben die betroffenen Felder als Klartext-Liste (Datum, Notizen, Beobachtungen, Wetter, Aktionen, plus Status laut Hinweis im build.md), mit „Anwenden“/„Abbrechen“ über die gemeinsame `ConfirmDialog`-Komponente (Fokus auf Abbrechen, Escape schließt). Entspricht der Vorgabe „kein stilles Überschreiben“.
- **„Server-Stand übernehmen“:** Wirkt ohne Rückfrage, was angesichts der eindeutigen Beschriftung und der Nicht-Destruktivität (verwirft nur den wartenden lokalen Patch, nicht die Durchsicht) angemessen ist.
- **Texte:** Durchgehend klar, ohne Fachjargon, über i18n (de/en, geprüft per Diff). Fehlertexte wie `queue.loadFailed` („Der aktuelle Stand ließ sich nicht laden. Bitte versuche es noch einmal.“) sagen, was zu tun ist. Marken „wartet“/„Konflikt“ sind Text, nicht nur Farbe (Screenshots bestätigen das).
- **Ablauf:** Bearbeiten-Formular unverändert (Vorbild Stockkarte), `ifUpdatedAt` läuft unsichtbar mit; zweite Offline-Änderung ersetzt die erste statt einen weiteren Eintrag zu erzeugen – vermeidet doppelte Wartungslast für die Nutzerin. Screenshots zeigen den Chip „1 wartet“ bleibt bei zweiter Änderung unverändert, wie gefordert.
- **Zustände:** leer (keine Durchsichten → Abschnitt entfällt), lädt (`Loading`), Fehler (`ErrorView`, `queue.loadFailed`), ohne Rechte (`ForbiddenPage`, kein „Bearbeiten“ ohne `editHives`), ohne Netz (Snapshot-Hinweis, gesperrtes Löschen, gesperrtes Bearbeiten bei Konflikt) sind jeweils behandelt. Screenshots (mobil, hell) zeigen Offline-Banner, Snapshot-Datum, Bearbeiten-Formular mit „Ohne Netz – wird später übertragen“ und die „wartet“-Marke konsistent.
- **CLI:** nicht betroffen (reine Oberflächen-/API-Änderung).
- **Barrierefreiheit/Größe:** Ziele laut Code ≥48 px (`min-h-12`), Ansagen über `role="status"` bzw. `role="alert"`, wie gefordert.

Urteil: OK
