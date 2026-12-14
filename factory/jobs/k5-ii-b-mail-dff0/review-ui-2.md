# UI-Review Runde 2
Geprüft per Diff-Lesung (Commit ad2ab34a: mail-objection.tsx, invite-dialog.tsx, Locales); kein eigener Browserlauf, Browsercheck laut build.md 4/4 grün.
## Befunde
1. [niedrig] web/app/src/components/mail-objection.tsx – Neuer Knopf „Erneut versuchen“ nutzt die gemeinsame Button-Komponente (outline) mit wrapButtonClass: Token-Klassen, umbrechender Text bei langen Übersetzungen, Fehlertext mit role="alert", Ladezustand wird beim Wiederholen zurückgesetzt. Kein Befund.
2. [niedrig] invite-dialog.tsx – Menüpfad aus nav.admin/nav.club/mail.menu per i18n gebaut; Pfad ist Fließtext, bricht um. Kein Befund.
3. [niedrig] Offen aus Runde 1 (Switch-Komponente, aria-disabled): bewusst nicht bearbeitet, unkritisch.
Urteil: OK
