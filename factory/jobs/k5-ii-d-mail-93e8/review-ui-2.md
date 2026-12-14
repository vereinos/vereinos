# UI-Review Runde 2
(Vom Orchestrator abgelegt; der Reviewer konnte die Datei nicht selbst schreiben.)

Geprüft: Commit 082d5cd2, web/app/src/pages/admin-broadcast.tsx und Locales de/en (Schalter, Leerzustand-Satz, Bestätigung, Vorschau-Fuß).

## Befunde
1. [niedrig] admin-broadcast.tsx (Absatz `data-mandatory-unavailable`) – Der Hinweis ist ein einfacher Absatz mit `text-on-surface-variant` und Token-Klassen. Er hat keine feste Farbe und keinen Inline-Style, und Kontrast und Umbruch sind unauffällig. Er erscheint nur, wenn `grantsHaveSomewhere` im Zustand `ready` ist. Beim Laden der Rechte fehlt er kurz. Das ist unkritisch, weil er rein erklärend ist. → Kein Handlungsbedarf.
2. [niedrig] de/en `broadcast.mandatory.unavailable` – Der Satz ist lang (Deutsch/Finnisch brechen im Fließtext um). Er steht in einem Block-Absatz ohne feste Breite, ein Layoutbruch ist nicht zu erwarten. → Keine Änderung nötig. Beim Finnischen später auf Übersetzungslänge achten.
3. [niedrig] Der Schaltername ist jetzt kurz („Pflichtmitteilung“ / „Mandatory notice“). Das hilft den schmalen 360 px, die Zeile `min-h-12` bleibt erhalten. Die Information „nach Satzung“ hängt nicht mehr nur an der Farbe oder dem Namen, sondern an Hint-Text und Fuß. Der Fuß in der Vorschau folgt der Zielart und deckt sich mit dem Kern-Fuß. → In Ordnung.
4. [niedrig] `confirm.textMandatory_*` nennt die Zielabteilung über `{{target}}`, mit Plural-Formen für de und en. Alle Texte laufen über i18n, die Konstante `RIGHT_MAIL_MANDATORY` ist sauber ausgelagert. → In Ordnung.

Material 3: nur Token-Klassen, keine festen Farben, keine neuen Komponenten. Responsiv, Hell/Dunkel und Barrierefreiheit: keine Verschlechterung (Label am Schalter bleibt, Fokusüberschrift unverändert). PWA: keine externen Ressourcen. Der Nacharbeits-Lauf von browsercheck (360 px/Desktop, hell/dunkel) war laut build.md grün.
Urteil: OK
