# UI-Review Runde 1

## Befunde
Die Oberflächenänderungen sind rein funktional/verdrahtend, nicht gestalterisch:
- `components/states.tsx`: neuer Zweig für `ForeignQueueError` in `MutationError`/`SaveError` nutzt die vorhandene `Alert`/`AlertDescription`-Komponente (Variante `destructive`, `role="alert"`) im selben Muster wie die Nachbarzweige (`QueueFullError`, Statuscodes) – keine festen Farben, keine Inline-Styles, keine neue Komponente. Übersetzung `inspection.offline.foreign` existiert bereits in `de.json`/`en.json` und wird in `inspection-form.tsx` schon so verwendet; kein neuer i18n-Schlüssel.
- `pages/inspection-form.tsx`: Änderungen beschränken sich auf den Datenzugriff (`useQueue` → `useOwnEntries()`, Wegfall einer doppelten `ownEntries`-Prüfung vor `discard`). Kein JSX/Markup geändert, keine neuen Layoutelemente.
- `api/hooks.ts`: nur Imports, Wurf von `ForeignQueueError` in `queued()` und `useDeleteMarks()` liest jetzt `useOwnEntries()` statt `entries`/`wrongAccount` – keine Oberflächenlogik mit eigenem Markup.

Damit entfällt die übliche Prüfliste (Responsiv, Hell/Dunkel, Tastatur/Fokus, PWA, Sprachlängen) größtenteils, da keine neue Struktur, keine neuen Texte und keine neuen interaktiven Elemente entstehen; der sichtbare Effekt ist laut Spec nur, dass fremde Einträge keine Marken/Sperren mehr erzeugen (Soll-Verhalten, kein neues UI).

Der mitgelieferte Browserbericht (`.cache/browsercheck/20261103T155005Z`) ist für alle geprüften Abläufe (`imkerei/am-stand`, `imkerei/bearbeiten-offline`, `imkerei/behandlungen`) in allen vier Projekten (desktop-hell/-dunkel, mobile-hell/-dunkel) grün, 0 Befunde, axe/CSP/Konsole/Overflow ohne Fund; Exit 0. Die vermerkten „Hinweise, kein Fehler“ (37 axe-ungeprüft, 53 Ziele < 48 px mobil) sind bestehender Zustand und nicht durch diesen Diff verursacht (keine neuen Bedienelemente hinzugefügt).

Keine Befunde der Schwere hoch oder mittel gefunden.

Urteil: OK
