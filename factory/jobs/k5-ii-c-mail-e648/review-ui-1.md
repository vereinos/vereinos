# UI-Review Runde 1
## Befunde
1. [niedrig] web/ui/src/components/select.tsx:14 – Das Select hat keinen eigenen `disabled`-Zustand im Pfeil; das Feld wird über `fieldClass` gedimmt (opacity-38), der Pfeil liegt außerhalb des `<select>` und bleibt voll sichtbar. → Wrapper mit `has-[:disabled]:opacity-38` oder Pfeil mit `peer-disabled`.
2. [niedrig] web/app/src/components/mail-objection.tsx (Button „Abbestellung eintragen“/„Aufheben“) und admin-broadcast.tsx (Anhalten/Fortsetzen) – `aria-disabled` statt `disabled` ist richtig (Fokus bleibt), aber ein visueller gesperrter Zustand hängt von der Button-Variante ab; bei langen Texten (fi) bricht `wrapButtonClass` im Verwaltungsdialog um, bei Pause/Fortsetzen sorgt `flex-wrap` dafür. → bei Gelegenheit mit 360 px und fi prüfen, kein Blocker.
3. [niedrig] web/app/src/pages/admin-mail.tsx – Vorlagen-Select zeigt „Eigene Werte“, sobald die Zahlen von einer Vorlage abweichen: sinnvoll und per `aria-describedby` erklärt. Kein Handlungsbedarf.

Geprüft ohne Befund:
- Select: nur Token-Klassen (`border-outline`, `text-on-surface`, `fill-current`/`text-on-surface-variant`), keine festen Farben, kein Inline-Style; `min-h-12` (48 px), Fokusring `outline-primary` wie Input, `aria-invalid` mit Fehlerrand; natives Element bleibt (Tastatur, Screenreader, Telefon-Auswahl); Pfeil `aria-hidden`, folgt dem Thema; Dunkel: `color-scheme` wird in `theme.ts` gesetzt, Popup bleibt lesbar. Drei Seiten nutzen das gemeinsame Bauteil statt eigener `selectClass` (Test `select-pages.test.ts`).
- Vorlagen: Label verknüpft (`htmlFor`), Hinweis per `aria-describedby`, Werte füllen nur die Felder, Fehler der Felder werden zurückgesetzt, Texte über i18n.
- Anhalten/Fortsetzen: Kennzeichen „angehalten“ als Text (nicht nur Farbe), Symbol `aria-hidden` mit Textbeschriftung, Rückmeldung in Live-Region `polite`, Doppelklick durch `busy` abgefangen, `409 finished` eigens behandelt.
- Abbestellen/Aufheben in member-edit: Bestätigungsdialog, bei Aufheben frische Anmeldung (Reauth), Status `polite`, Fehler `assertive`, `empty:hidden` vermeidet leere Flächen; Mitglieds-Abbestellung wird nicht aufhebbar angeboten (Hinweistext).
- Einladungsdialog: Abfrage alle 3 s, höchstens 2 min, 404 → „unbekannt“, Abbruch beim Schließen; Live-Region wird nur bei Endzuständen gesprochen (`aria-busy` während Warten), Wiederholungszeit lokal formatiert, Weitergabe-Hinweis bleibt erreichbar; Zeitüberschreitung hat eigenen Text. Offline-Fehler werden in der nächsten Runde erneut versucht, kein Absturz.
- PWA: keine externen Schriften/CDNs. Sprachen: Umbruch über `wrapButtonClass`/`flex-wrap`, Texte aus i18n (de/en).
- Browserprüfung laut build.md: `--core` Abläufe einladung, rundmail, e-mail, mitglieder sowie Module chat und imkerei jeweils Exit 0 (360 px/Desktop, hell/dunkel, axe).

Urteil: OK
