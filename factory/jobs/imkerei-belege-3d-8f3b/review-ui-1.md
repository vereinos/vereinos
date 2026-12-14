# UI-Review Runde 1
## Befunde
1. [niedrig] web/imkerei/src/components/attachments-panel.tsx:131 – HEIC-Umwandlung (`heicToJpeg`) läuft ohne sichtbaren Zustand; die Buttons bleiben aktiv, bis der Upload startet → `converting`-Zustand setzen (Buttons sperren, „Wird vorbereitet …“ in `aria-live`).
2. [niedrig] web/imkerei/src/components/attachments-panel.tsx:186 – `<progress>` nutzt nur `accent-primary`, kein Token für Spur/Höhe im Dunkelmodus nachgewiesen → in `browsercheck` (hell/dunkel) auf 3:1 prüfen.
3. [niedrig] web/imkerei/src/components/attachments-panel.tsx:231 – `<summary>` ohne eigenen Fokusring (nur Browser-Standard) → `focus-visible:outline-3 outline-ring` wie bei Button ergänzen.
4. [niedrig] web/imkerei/src/components/attachments-panel.tsx:97 – Schloss-Hinweis „Aufbewahrt wie das Bestandsbuch“ ist lang (Finnisch); er umbricht dank `flex-wrap`, aber ohne Textumbruch-Schutz bei sehr schmalen Zeilen → `min-w-0`/`break-words` ergänzen.

## Geprüft, in Ordnung
- Material 3: nur Token-Klassen (text-primary, text-on-surface-variant, text-error, divide-outline-variant), keine festen Farben, keine Inline-Styles; `Button`, `ConfirmDialog`, `Loading`, `ErrorView` wiederverwendet.
- 360 px: Zeilen mit `flex-wrap`, Dateiname `break-all`/`min-w-0`, Buttons `min-h-12`, Löschen `size-12`, Summary `min-h-12`; keine horizontale Rolle zu erwarten.
- Foto am Handy: Kamera-Button nur bei `(pointer: coarse)`, `capture="environment"`, Dateiwahl immer; versteckte Inputs mit `tabIndex=-1`, Bedienung über Buttons (Tastatur ok).
- Zustände: laden, Fehler mit Wiederholen, leer, offline (Hinweis statt Liste), Upload mit Fortschritt (Label verknüpft), Fehler `role="alert"` mit sprechenden Texten je Status, geschützt (Schloss mit Text, nicht nur Icon), Löschen mit Bestätigung.
- A11y: Delete-Button mit `aria-label` inkl. Dateiname, Icons `aria-hidden`, Link mit `rel=noopener`.
- i18n: de und en vorhanden; Texte komplett über Schlüssel. PWA: keine externen Ressourcen.

Urteil: OK
