# UI-Review Runde 1
Geprüft per Code-Review des Diffs (nicht im Browser ausgeführt): member-form, member-fields-hint, admin-member-fields, countries, members.tsx, admin-club.tsx.

## Befunde
1. [niedrig] web/app/src/pages/admin-member-fields.tsx:~170 – Schalter ist eine native Checkbox (`role="switch"`, 20 px) statt eines M3-Schalters. Ziel ist durch die ganze Zeile (min-h-12, Label) ≥ 48 px, Fokus und Tastatur funktionieren, aber das Aussehen weicht von Material 3 ab → falls in `web/ui` ein Switch existiert, diesen nutzen; sonst später ergänzen.
2. [niedrig] web/app/src/pages/admin-member-fields.tsx:~150 – „Speichern“ und „Zurück“ ohne `wrapButtonClass`; bei langen Übersetzungen (Finnisch) mit `whitespace-nowrap` bei 360 px Überlauf möglich → `wrapButtonClass` ergänzen (wie in der Hinweiskarte und im Bestätigungsdialog nur „Abbrechen“/„Bestätigen“ prüfen).
3. [niedrig] web/app/src/components/member-form.tsx:~262 – Länder-Auswahl: kein Fehlerbezug über `TextField`, sondern eigener Block; passt (aria-invalid, describedby, Label). Mit 250 Einträgen nutzbar, Namen aus `Intl.DisplayNames` in UI-Sprache sortiert, bricht bei Schriften wie Chinesisch/Bulgarisch nichts. Kein Mangel, nur Hinweis: `aria-describedby` fehlt bei „invalid“-Fall nicht, ok.

## Positiv
- Nur Tokens/Klassen aus `web/ui`, keine festen Farben, keine Inline-Styles; `Button`, `Dialog`, `TextField`, `selectClass`, `PageHeading` wiederverwendet.
- Responsiv: Felder einspaltig, `medium:max-w-*` nur ab Desktop; Auswahl min-h-14; Hinweiskarte `flex-wrap`.
- A11y: Labels, `aria-describedby` für Zweck/Fehler, Live-Regionen, `alertdialog` mit Fokus auf „Abbrechen“, Fokus auf ersten ungültigen Feld, `aria-disabled` statt `disabled` hält Fokus; Fehler nicht nur über Farbe (Text).
- Hinweiskarte mit „Später“ und „Jetzt nicht“ (Projektregel), nur mit Recht sichtbar, still ohne Hinweis bei Ladefehler.
- Kein externer Schrift-/CDN-Bezug; Länderliste lokal. Offline: Ladefehler mit „Erneut versuchen“.
- Texte über i18n (de, en).

Urteil: OK
