# UI-Review Runde 1
## Befunde
1. [niedrig] web/app/src/components/invite-dialog.tsx (Schalter) – Der Schalter ist ein natives Kontrollkästchen mit `role="switch"` (20 px, `accent-primary`), nicht die M3-Switch-Komponente aus `web/ui`. Die Zeile ist 48 px hoch und ganz klickbar, Zustand per Tastatur und Screenreader erreichbar, daher kein Mangel → bei Gelegenheit eine gemeinsame Switch-Komponente in `web/ui` nutzen, falls es eine gibt.
2. [niedrig] core/backup im Volllauf rot (Zeitüberschreitung bzw. axe-Kontrast im Backup-Assistenten) – nicht Teil dieses Diffs (Backup-Seite, UI-Bibliothek unverändert, laut build.md), `core/einladung` ist in allen vier Projekten grün → separat als Flake/Kontrastthema führen, hier nicht blockierend.
3. [niedrig] share-link.tsx – `mailto:` mit langem Text und Link: manche Mailprogramme kürzen sehr lange URLs; Text ist kurz, daher unkritisch. Link „Per E-Mail“ ist als Button-`asChild`-Anker mit Icon `aria-hidden` und sichtbarem Text, volle Breite auf 360 px, ≥ 48 px → in Ordnung.

## Geprüft
- Material 3: nur Token-Klassen (`bg-error-container`, `text-on-secondary-container`, `rounded-medium`, `text-body-*`), keine festen Farben, keine Inline-Styles; `Button`/`Dialog` wiederverwendet.
- Responsiv: Zeilen `min-h-12`, Aktionen `flex-wrap`, Link zur E-Mail-Seite `min-h-12`; Browsercheck `core/einladung` grün bei 360 px und Desktop.
- Hell/Dunkel: Container-Token-Paare (on-*-container), Browsercheck beide Themen grün; axe-Kontrast im Dialog laut Bericht nur „ungeprüft“ (wie bei anderen Dialogen).
- Barrierefreiheit: Schritt wechselt, Fokus geht auf Überschrift (`step`); Ergebnis mit `role=status` bzw. `alert`, Fehler nicht nur über Farbe (Text + Handlungshinweis); Schalter mit `aria-describedby`; Statuszeile „Wird erstellt …“ als `role=status`; „Abbrechen“ vorhanden; Link/QR/Kopieren bleiben bei Fehler sichtbar.
- PWA/Sprachen: keine externen Ressourcen; Texte über i18n (de, en), Umbruch durch `flex-wrap`/Textfluss, kein festes Breitenlayout; Finnisch/Chinesisch brechen nichts erkennbar (keine festen Breiten an Texten).
- Browsercheck-Bericht 20261119T161130Z: einziger Befund `core/backup`, ohne Bezug zum Diff.

Urteil: OK
