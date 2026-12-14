# UI-Review Runde 1

## Befunde
Keine.

Geprüft: `admin-departments.tsx` (Baum mit h2–h6, `ActionMenu`, Verschieben-Dialog), `departments-wizard.tsx` (4 Schritte, Später/Jetzt nicht), `member-departments.tsx` (Abschnitt auf Mitgliedsseite, Dialoge), `department-dialogs.tsx` (Name-/Bestätigungsdialog, Fehlertexte), `action-menu.tsx`, Filter in `members.tsx`, Karte in `admin-home.tsx`, Erweiterung von `member-new.tsx`/`member-form.tsx`, `lib/departments.ts`, `locales/{de,en}.json`.

- Material 3: ausschließlich Tokens aus `web/ui`/Tailwind-Theme (`bg-surface-container-low`, `text-on-surface-variant`, `rounded-large` usw.); keine Hex-Farben, `rgb()` oder `style=`-Attribute im Diff gefunden (geprüft mit grep). Bestehende Bausteine (`Button`, `TextField`, `Dialog`, `PageHeading`, `HelpLink`) wiederverwendet statt neu gebaut; neue Bausteine (`ActionMenu`, `department-dialogs.tsx`) sind generisch gehalten und werden an mehreren Stellen genutzt.
- Responsiv: Layout nutzt `flex-wrap`, `wrap-anywhere`, `min-w-0`, `medium:`-Breakpoints für größere Schirme (z. B. Datumsfelder `medium:max-w-xs`, Filter `medium:max-w-md`); Bedienelemente durchgehend `min-h-12`/`size-icon` (≥48 px), auch Chips und Menüpunkte. Laut Build-Bericht lief `./scripts/browsercheck --core` grün inkl. 360 px.
- Hell/Dunkel: nur semantische Farbrollen (`secondary-container`/`on-secondary-container`, `error`, `primary`), keine fest codierten Werte – funktioniert in beiden Themen über die Tokens. Status „aktiv/vergangen“ bei Zugehörigkeiten ist zusätzlich zur Farbe über Text unterschieden (`departments.member.status.*`), keine reine Farbkodierung.
- Barrierefreiheit: `ActionMenu` mit vollständiger Tastaturbedienung (Pfeiltasten, Escape, Fokus-Rückgabe an den Button), `aria-haspopup/expanded/controls`; blockierte Aktionen bleiben erreichbar und nennen den Grund (`aria-disabled` + sichtbarer Text, nicht nur Farbe); `ConfirmDialog` fokussiert „Abbrechen“ zuerst; Live-Regionen (`aria-live`) für Meldungen und Fehler; Formulare mit sichtbaren Labels (`SelectField`, `TextField`) und Radiogruppen mit `fieldset`/`legend`.
- PWA/Netz: keine externen Schriften, Fonts oder CDN-Referenzen im Diff; alle Anfragen gehen über die vorhandene `apiCall`-Hilfe; Ladefehler zeigen „Erneut versuchen“ statt eines Absturzes.
- Sprachen: lange Texte werden durch `wrap-anywhere`, `flex-wrap`, `min-w-0` abgefangen (Baum-Überschriften, Chips, Menüeinträge, Zusammenfassung des Assistenten); keine festen Breiten, die lange deutsche/finnische Begriffe abschneiden würden.

Urteil: OK
