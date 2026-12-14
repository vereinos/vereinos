# UI-Review Runde 1
Geprüft: module-address-consent.tsx, module-dialogs.tsx, module-update-dialog.tsx, Locales de/en, admin-modules.tsx.

## Befunde
1. [niedrig] web/app/src/components/module-address-consent.tsx:~33 – Beschriftung `<span>` und Text `<p>` ohne `min-w-0`/`wrap-anywhere`; lange Wörter (Finnisch, Deutsch) können bei 360 px im Flex-Kasten überlaufen (die Rechteliste daneben nutzt `wrap-anywhere`). → `min-w-0 wrap-anywhere` an Span und Absatz.
2. [niedrig] module-address-consent.tsx:~29 – Fokusrahmen am Label ohne `rounded-small`/`outline-offset`, anders als in department-dialogs.tsx. → Klassen angleichen.
3. [niedrig] module-dialogs.tsx / module-update-dialog.tsx – Der Knopf wartet mit `aria-disabled`, verweist per `aria-describedby` auf den ganzen Kasten (langer Text wird vorgelesen). Funktioniert, ist aber ausführlich. → Optional kurzer Hinweis „Zustimmung nötig“ als Beschreibung.
4. [niedrig] module-address-consent.tsx:~35 – `required` am Häkchen ohne Formular ist wirkungslos. → Statt dessen `aria-required` oder weglassen.

Positiv: nur Design-Tokens (bg-tertiary-container, rounded-medium, accent-primary), keine festen Farben/Inline-Styles; Zeile ≥ 48 px (min-h-12) und ganze Zeile klickbar; sichtbarer Fokus wie bestehende Muster; Häkchen programmatisch beschriftet und beschrieben; Information nicht nur über Farbe; Text über i18n (de + en); keine externen Ressourcen; Zustimmung wird beim Wechsel des Moduls zurückgesetzt; Klick bei wartendem Knopf wird abgefangen (Tastatur/aria-disabled bleibt fokussierbar). Dunkel/Hell: Container-Token-Paar sichert Kontrast. Offline unverändert (Fehlerpfad `consent_required` hat Text).

Urteil: OK
