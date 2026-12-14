# UI-Review Runde 1

Geprüfter Umfang: `git -C WT diff main...HEAD -- web` (Lokalisierung `de.json`/`en.json`, `admin-modules.tsx`, zugehörige Tests). Statische Prüfung gegen `JOB/spec.md` (Abschnitt „Oberfläche“, „Bedienung“) und `JOB/build.md`.

## Befunde

Keine Befunde mit Einstufung „hoch“ oder „mittel“.

Beobachtungen (niedrig, keine Änderung nötig):
1. [niedrig] `web/app/src/pages/admin-modules.tsx:384` – `setUpHint` ("… startet es dafür neu.") beschreibt den Neustart des Moduls, nicht des Kerns; das ist spec-konform (kein Kern-Neustart mehr), könnte aber von Nutzern kurz missverstanden werden. Keine Änderung erforderlich, nur zur Kenntnis.

## Prüfpunkte

- **Modulkarte/Zustände:** Die alten Hinweise `notReachable`/`removedHint` sind vollständig entfernt (de+en, Komponente, Tests). Bei `sign_in: false` erscheint `SignInMissing` mit Text + Symbol (`Info`, `aria-hidden`) und bei `core.modules.manage` zusätzlich dem Knopf „Einrichten“ (`KeyRound`-Icon + Label, kein Icon-only-Button). Ohne das Recht erscheint statt des Knopfs der Hilfe-Link `#nach-dem-installieren` (Anker existiert in `docs/hilfe/{de,en}/module.md`). Deckt sich mit `spec.md`.
- **Material 3 / Tokens:** Nur Klassen aus `web/ui`-Tokens (`text-on-surface-variant`, `text-error`, `bg-surface-container`, `rounded-medium` usw.), keine Inline-Styles, keine festen Farbwerte. `Button` wiederverwendet (Variante `outline`, Standardgröße), kein Neubau einer Schaltfläche. Fehlermeldung (`data-set-up-error`, `aria-live="assertive"`, `text-error`, `empty:hidden`) folgt exakt dem Muster, das an vielen Stellen im Code schon existiert (`module-dialogs.tsx`, `push.tsx`, `account-roles.tsx` u. a.).
- **Responsiv (360 px / Desktop):** Button nutzt `wrapButtonClass` (`max-w-full py-2 text-center whitespace-normal`), wie der vorhandene „Öffnen“-Button – lange Übersetzungen umbrechen statt die Seite zu verbreitern. Container `flex flex-col items-start gap-2`, kein festes `width`. `Button`-Standardgröße ist laut `web/ui/src/components/button.tsx` `min-h-12` (48 px) – erfüllt die Mindestgröße für Bedienelemente.
- **Hell/Dunkel & Kontrast:** Ausschließlich Token-Farben (`on-surface-variant`, `error` usw.), die in beiden Themen über `tokens.css`/`theme.ts` definiert sind; keine neuen festen Farbwerte, somit keine erkennbare Kontrastregression.
- **Barrierefreiheit:** Knopf hat sichtbaren Text (nicht nur Icon), `aria-describedby` verweist auf die `h2` der Karte (gleiches Muster wie beim „Öffnen“-Link). `aria-disabled` statt `disabled` während der Anfrage – konsistent mit dem im Projekt etablierten Muster (Fokus bleibt erhalten, siehe `totp-dialog.tsx`, `module-dialogs.tsx` Kommentar „the button stays reachable and says why it waits“). Fehler wird per `aria-live="assertive"` angesagt. Status wird nie nur über Farbe vermittelt (Info-Icon + Text).
- **PWA:** Nur vorhandene lokale Icons (`lucide-react`, bereits Projektabhängigkeit), keine externen Schriften/CDNs, keine neuen Netzwerkaufrufe außer dem bestehenden `installModule`-Call.
- **i18n de/en:** Neue Schlüssel `setUp`, `setUpHint`, `setUpHelp` in beiden Sprachdateien ergänzt, `signInMissing` in beiden Sprachen aktualisiert, verwaiste Schlüssel (`signInHelp`, `removedHint`, `notReachable`, `notReachableHelp`) in beiden Dateien synchron entfernt. Laut `build.md` sind die i18n- und `no-fixed-colors`-Tests grün.
- **Tests:** Diff zeigt passende, erweiterte Vitest-Abdeckung (`admin-modules.test.tsx`, `admin-modules-manage.test.tsx`) für Einrichten-Fluss inkl. `reauth_required`, `busy` und Erfolg – deckt die in der Spec geforderten Kartenzustände ab.

Keine Hinweise auf feste Farbwerte, fehlende Fokus-Sichtbarkeit oder Layout-Bruch bei 360 px gefunden.

Urteil: OK
