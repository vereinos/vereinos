# Security-Review Runde 1
## Befunde
Keine.

## Ohne Befund geprüft
- Token nur aus dem Fragment: `/gast` nutzt das bestehende `useFragmentToken` (`web/app/src/lib/fragment-token.ts`), das den Token einmal liest und das Fragment per `history.replaceState` aus der Adresse und dem aktuellen Verlaufseintrag entfernt. Der Token bleibt nur im React-Zustand. Kein `localStorage`, kein `console`, nicht im Query-String; `peek`, `accept` und `POST /me/hosts` senden ihn im JSON-Body. Fragmente gehen nie in den Referrer, zusätzlich gilt `Referrer-Policy: no-referrer` (`core/internal/server/server.go:69`).
- `peek` beim Öffnen verbraucht nichts. `accept` und `acceptAsSignedIn` gehen nur aus dem Submit- oder Klick-Handler raus, eine `useRef`-Sperre verhindert doppeltes Einlösen und bleibt nach Erfolg gesetzt. Es gibt kein automatisches oder vorab geladenes `accept`. „Neues Gastkonto“ meldet nur ab, die Annahme braucht danach wieder einen Klick.
- Messenger-Karte: Den Link setzt die Seite nur im Speicher aus `origin`, `/gast` und dem Token zusammen und schreibt ihn nur auf Klick in die Zwischenablage, nie in die Adresszeile. Die Karte lässt sich überspringen.
- AuthGate: Der Zustand `guest` gilt nur, wenn `GET /me` `kind: "guest"` liefert, sonst fail-closed „abgemeldet“. Gäste kommen nur auf `/gast*`, alles andere führt nach `/gast/start`. Die Gast-Routen liegen außerhalb der AppShell. Mitglieder auf `/gast/start|zugang` gehen nach `/`. Die Entscheidung bleibt beim Server (`auth.GuestRoutes`).
- Freigabeliste: Gast-Seiten rufen nur `/me`, `/me/language`, `/me/hosts`, `/auth/passkeys*`, `/auth/sessions`, `/auth/logout`, `/auth/reauth*` und `/data-export*` auf, alle stehen in `core/internal/auth/guests.go:24`. Dazu kommen die öffentlichen `/auth/status`, `/club` und `guest-link/peek|accept`. Der Mock-Test in `web/app/src/guests.test.tsx` lässt unerwartete Aufrufe scheitern (37/37 grün, lokal ausgeführt).
- Teilen und Kopieren: `navigator.share({text, url})` bekommt nur einen festen i18n-Text und den Link, ohne Namen oder Notiz. `AbortError` wird still behandelt. Der Hilfe-Dialog verwirft Link und QR beim Schließen (`reset()` → `setLink(null)`). Den QR liefert der Kern (`qr` aus der Antwort), ohne neue Abhängigkeit.
- `noindex`: `core/internal/webui/webui.go` setzt `X-Robots-Tag: noindex` für `/gast` und `/gast/…`, nicht für `/gastro`. `TestGuestPagesNoIndex` ist grün.
- Ausgabe: Anzeigenamen, Notizen und Gerätenamen erscheinen nur als React-Text bzw. in `aria-label` (React escaped, i18next `escapeValue: false` ist hier korrekt). `document.title` der Gast-Seiten ist fest („Einladung“, „Mein Gastzugang“) und enthält keine Namen. Nichts davon steht in URLs.
- Reauth: Einladen, „Neuen Link senden“ und „Annehmen als …“ laufen über `withReauth`, der Server prüft.
- DSGVO: Der Datenschutzhinweis (Daten inkl. Gerätename, Fristen, Weitergabe an Module, Mindestalter 16, Link auf `/hilfe/gaeste#datenschutz`) steht vor „Annehmen“. `docs/datenschutz/gaeste.md` ändert nur Pfade, es kommt kein neues Datum hinzu. In `localStorage` stehen nur Konto-ID und Wahl („later“/„notNow“).
- Lieferkette: keine neuen Abhängigkeiten (Go oder npm).
- Kern-Texte (`recover.go`, Notify de/en) ändern nur Pfadangaben und enthalten keine personenbezogenen Daten in Logs.

Urteil: OK
