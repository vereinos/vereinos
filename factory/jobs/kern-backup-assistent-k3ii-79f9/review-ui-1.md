# UI-Review Runde 1
Geprüft: offsite-wizard.tsx, admin-backup.tsx (Abschnitt Außer Haus), Browsercheck 130550Z (rot: Ziel < 48 px bei der Zusammenfassung „Aufbewahrung“) und 130648Z (core/backup in allen vier Varianten grün, Summary jetzt `min-h-12`) sowie 130812Z (core/system grün).
## Befunde
1. [niedrig] web/app/src/components/offsite-wizard.tsx (Abschnitt „Aufbewahrung“, `<details>`) – Die Aufbewahrung ist nur als eingeklappter Block erreichbar. Wenn `keepError` gesetzt ist, bleibt der Block eventuell zu und der Fehler ist unsichtbar. → `open` setzen, sobald `keepError` vorhanden ist.
2. [niedrig] Schaltflächen mit `aria-disabled` (Speichern ohne Test, Zurück/Später während `busy`) – Sie sind per Tastatur erreichbar, das ist gewollt, und „Speichern“ hat `aria-describedby` auf den Grund. Während `busy` fehlt dieser Hinweis. → Optional: kurzer Statustext „Test läuft“ per `aria-live` (der Button-Text wechselt bereits).
3. [niedrig] Lange Übersetzungen (fi, zh, el, bg) – Es gibt `wrapButtonClass`, `flex-wrap` und Platzhalter für `host`. Ein sehr langer Host in `backup.offsite.target` bricht möglicherweise nicht um. → `break-all` oder `break-words` auf `data-offsite-target`.
## Zusammenfassung
- Material 3: nur Token-Klassen (`text-error`, `bg-surface-container`, `rounded-medium`), keine festen Farben oder Inline-Styles; `Button`, `Dialog`, `TextField` und `HelpLink` werden wiederverwendet.
- Responsiv: 360 px und Desktop im Browsercheck grün. Der frühere Fund „Ziel < 48 px“ ist behoben.
- Hell/Dunkel: im Browsercheck mit axe in beiden Themen grün.
- Barrierefreiheit: Labels, Hinweise und Fehler über `TextField`, `role=status` und `role=alert`. Der Fehler ist nicht nur durch Farbe erkennbar (Symbol plus Text). Der Abschalten-Dialog ist ein `alertdialog`. Der Fokus nutzt `focus-visible`.
- Spec: „Speichern“ erst nach gelungenem Test (an die Eingaben gebunden), „Später“ merkt den Stand ohne Passwort, „Jetzt nicht“ blendet den Hinweis aus, Passkey-Bestätigung über `withReauth`, Zustände gesperrt/eingerichtet/wartet vorhanden.
- PWA: keine externen Ressourcen. Der Offline-Zustand ist durch die Fehlercodes (`unreachable`, `failed`) abgedeckt.
Urteil: OK
