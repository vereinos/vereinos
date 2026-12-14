# UI-Review Runde 1

## Befunde
Keine.

Geprüft: `navigation.tsx`/`navigation.test.tsx`/`admin-area.test.tsx` (Mehr-Navigation unter 600 px), `sign-in.tsx`/`sign-in.test.tsx` (Hinweis auf der Anmeldeseite), `module-update-dialog.tsx`/`admin-modules-update.test.tsx`/`admin-modules.tsx` (Warnung im Update-Dialog), außerdem `account-data.tsx`, `account-actions.tsx`, `page-heading.tsx`, `destinations.ts`, `locales/{de,en}.json`, `einrichtung.spec.ts`.

- Material 3: Nur Tokens (`bg-surface-container`, `bg-secondary-container`, `bg-error-container`, `text-on-*`, `rounded-medium/large`, `text-body-medium` usw.); kein Hex-Farbwert, kein `rgb()`/`rgba()`, kein Inline-`style` im gesamten Diff (per Grep geprüft). „Mehr“ folgt dem M3-Überlauf-Muster (`BAR_MAX = 5`), bestehende Bausteine (`navItemClass`, `navIndicatorClass`, `HelpLink`) werden wiederverwendet statt neu gebaut.
- Responsiv: Die „Mehr“-Liste begrenzt sich mit `max-w-[calc(100vw-2rem)]` gegen horizontales Scrollen bei 360 px; Leisten-Buttons bleiben bei `navItemClass` (`min-h-12` = 48 px) und die neuen Listeneinträge (`moreItemClass`, `min-h-12`) ebenfalls ≥ 48 px. Ab 600 px bleibt die Leiste/Rail unverändert (Fallunterscheidung nur unterhalb 600 px aktiv).
- Hell/Dunkel: Alle neuen Flächen (Hinweis auf der Anmeldeseite, Warnung im Update-Dialog, „Mehr“-Liste) nutzen Container/On-Container-Tokenpaare, die in beiden Themen den Kontrast sicherstellen; nichts Neues umgeht das Token-System.
- Barrierefreiheit: „Mehr“ hat `aria-expanded`/`aria-controls` (nur gesetzt, wenn offen), Escape und Klick außerhalb schließen und geben den Fokus zurück auf den Button, der erste Listeneintrag erhält beim Öffnen den Fokus (Tests in `navigation.test.tsx`, e2e in `einrichtung.spec.ts` inkl. `vos.check` für axe). Warnungen nutzen `role="note"` mit Text und Symbol (`TriangleAlert`/Icon ist `aria-hidden`), also keine Information nur über Farbe. `account-data.tsx` hat jetzt genau eine Überschrift mit korrektem `aria-labelledby`.
- PWA/Fremdressourcen: Keine neuen CDNs oder Web-Fonts, nur lokale i18n-Strings und vorhandene Icons (`lucide-react`, bereits Abhängigkeit).
- Sprachen: Neue Texte (de + en) für `nav.more`, `auth.signIn.otherAddress(Link)`, `modules.update.backupKey.*`, `modules.jobCodes.recipients_unreadable` sind vorhanden; lange Warntexte stehen in `flex-col gap-2`-Containern ohne feste Breite/Höhe, brechen also auch mit längeren Übersetzungen nicht. Übersetzungs-Vollständigkeitstest (`admin-modules-update.test.tsx`, `describe.each(['de','en'])`) deckt die neuen Schlüssel ab.

Urteil: OK
