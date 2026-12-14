# UI-Review Runde 1

Geprüft: Diff `git -C WT diff main...HEAD` (components/planning.tsx, pages/inspection-form.tsx, pages/queue.tsx, locales/de.json, locales/en.json) sowie Screenshots aus `.cache/browsercheck/planung-offline-2/screenshots/imkerei/planung-offline/` (mobile/desktop × hell/dunkel).

## Befunde
Keine.

Stichproben:
- Formular „Durchsicht bearbeiten“ (geplante Durchsicht ohne Netz, Notiz vorbelegt): in mobile-hell (360 px) und desktop-dunkel sauberer Umbruch, keine horizontale Rolle, Bedienelemente (Checkboxen, Buttons, „Speichern“/„Abbrechen“) wirken ≥ 48 px, Kontrast in beiden Themen ausreichend; Hinweis „Ohne Netz – wird später übertragen“ als Text, nicht nur Farbe.
- Volk-Seite mit wartender Planung: Marken „Aktiv“, „wartet“, „Geplant“ als Text-Chips, nicht nur farblich codiert; Offline-Banner und „3 warten auf Übertragung“ nutzen vorhandene Alert-/Badge-Komponenten.
- Neue Texte (`inspection.offline.lockedPlan`, `inspection.offline.notRecordable`, `queue.reason.planChanged`, `queue.kind.plan.record`) sind längere, vollständige Sätze (de/en) und nutzen den bestehenden `Alert`/`AlertDescription`-Baustein, der bereits für `lockedNew`/`foreign` verwendet wird – kein Sonderlayout, daher auch für Finnisch/Chinesisch/etc. (i18n-Pipeline unverändert) unkritisch.
- `components/planning.tsx`: `PlanDialog` zeigt das Notizfeld jetzt auch ohne Netz (`withNotes` immer) – wiederverwendet die vorhandene `DayForm`/Notizfeld-Komponente, kein neues UI-Element.
- Links/Buttons in den neuen Alert-Zweigen (`lockedPlan`, `notRecordable`) verwenden dieselben Tailwind-/Token-Klassen (`text-primary`, `min-h-12`, `underline-offset-4`) wie die bestehenden Zweige – keine festen Farbwerte, keine Inline-Styles.
- Kein neuer Assistent, „Später“/„Jetzt nicht“ nicht betroffen (keine Assistenten-Änderung).
- Der im `full`-Browsercheck notierte axe-Kontrastbefund (`imkerei/planung` · desktop-hell · Header-Link) liegt außerhalb der von diesem Diff geänderten Dateien (laut build.md nicht von diesem Job verändert, Wiederholung grün) und wird hier nicht gewertet.

Urteil: OK
