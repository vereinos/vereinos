# UI-Review Runde 1

## Geprüfte Bereiche
- Navigation (`web/app/src/components/navigation.tsx`, `destinations.ts`): Postfach in `ADMIN_DESTINATIONS`, Rail ab 600 px zeigt alle Ziele, Leiste unter 600 px max. 5 (`BAR_MAX`), aktives ausgeblendetes Ziel ersetzt das fünfte, Unterseiten bleiben über NavLink ohne `end` aktiv markiert.
- Push-Dialog (`components/push.tsx`, `lib/push.ts`): neue Zustände `blocked`/`unsupported`, Brave-Erkennung, Hilfelink.
- Assistentenschritt „Du im Verein“ (`components/wizard-member-step.tsx`, `pages/club-wizard.tsx`): Schalter, Felder, Weiter/Später/Jetzt-nicht.
- i18n-Ergänzungen de/en.

## Befunde
Keine Befunde mit Einstufung „hoch“ oder „mittel“.

Einzelheiten zur Kontrolle (keine Änderungsnotwendigkeit, nur zur Nachvollziehbarkeit):
- Material 3/Tokens: Alle neuen Klassen nutzen bestehende Token-Utilities (`text-error`, `bg-secondary-container`, `bg-surface-container-low`, `rounded-small`/`rounded-large`, `text-body-*`), keine festen Farbwerte oder Inline-Styles gefunden. Komponenten (`Button`, `TextField`, `Dialog`, `HelpLink`) werden wiederverwendet statt neu gebaut. Das Schalter-Muster (`input[type=checkbox] role=switch` mit `accent-primary`, `switchRow` min-h-12) entspricht exakt dem bereits in Settings/Account-Dialogen verwendeten Muster.
- Responsiv: `BAR_MAX = 5` hält die Navigation Bar unter 600 px bei höchstens 5 Zielen ein (M3-Vorgabe 3–5), die Rail ab 600 px (Token `--breakpoint-medium: 37.5rem`) zeigt alle bis zu 7 Ziele. Die Schalter-Zeile hat mit `min-h-12` eine Toucherzone ≥ 48 px. Das Datumsfeld begrenzt sich ab „medium“ auf `max-w-xs`, wächst aber bei 360 px auf volle Breite.
- Fokus/Tastatur: Nach einem fehlgeschlagenen „Weiter“-Klick wird gezielt das erste als ungültig markierte Feld fokussiert (`aria-invalid` + `.focus()`); Fehlermeldungen laufen weiter über die vorhandene `aria-live="assertive"`-Region. Der „Noch einmal versuchen“-Button entfällt bei `unsupported` konsequent, da dort ein erneuter Versuch sinnlos wäre.
- Barrierefreiheit: Keine Information nur über Farbe – Fehlertexte stehen immer auch als Text in der aria-live-Region; der Hilfelink bei „blocked“ ergänzt zusätzlich eine Handlungsoption.
- Sprachen: Neue de/en-Texte (`clubWizard.member.*`, `notifications.push.blocked*`) sind in beiden Sprachdateien vorhanden und mit denselben Schlüsseln; die deutschen Texte sind wie gewohnt länger, liegen aber in Containern/Dialogen, die laut bestehendem Muster schon mit langen Texten umgehen (kein neues Layout-Risiko erkennbar). Der Schritt-Fortschritt zeigt nur eine Zahl („Schritt 3 von 5“), keine Label-Länge, die das Layout gefährden könnte.
- PWA: Keine externen Schriften/CDNs hinzugefügt; Brave-Erkennung läuft rein über `navigator.brave`, keine Netzwerkabfrage.

Urteil: OK
