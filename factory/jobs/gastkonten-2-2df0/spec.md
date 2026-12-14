# Gastkonten 2: Oberfläche für Helfer, Gäste und Schalter

## Ziel
Die Kern-API für Gäste (Job 1) hat noch keine Oberfläche: Mitglieder können niemanden einladen, und ein Gast mit Link sieht nur die Anmeldeseite. Danach lädt ein Mitglied auf dem Handy in wenigen Tippern ein und teilt den Link per WhatsApp oder SMS. Der Gast öffnet den Link, tippt „Annehmen“ und ist angemeldet. Bis Job 4 landet er auf der Warteseite, danach im Modul. Gastgeber verwalten ihre Helfer, Gäste ihren Zugang, und die Administration schaltet Gäste ein.

## Umfang
Grundlage: `docs/konzept-gastkonten.md` (Abschnitte 4, 5, 9, 13; E1–E13 wie empfohlen), API aus Job 1 (`core/internal/guests/http.go`, `auth/http_guests.go`, `auth/me.go`, `club` mit `guests_enabled`). Keine neuen Endpunkte und keine Änderung an der Fachlogik.
- **Pfade** (`web/app/src/lib/guests.ts` mit API-Aufrufen und Typen): `/konto/helfer` (Meine Helfer), `/gast` (Annahme), `/gast/start` (Warteseite), `/gast/zugang` (Mein Gastzugang).
- **Gast erkennen:** `auth-context` ruft `GET /api/v1/me` auf, wenn `auth/status` „nicht angemeldet“ meldet. Bei `kind: "guest"` gilt der Zustand `guest`. `AuthGate` schickt Gäste bei jedem Pfad außer `/gast*` und `/hilfe*` nach `/gast/start`. Für Gäste gibt es keine AppShell, keinen Schreibtisch und keine Leiste mit Vereinsfunktionen.
- **Meine Helfer** (`pages/my-helpers.tsx`, Eintrag im Einstellungsmenü neben „Sicherheit“/„Meine Daten“): für jedes Konto mit Mitglied.
  - Liste mit Name, Notiz, Kennzeichen „Gast“/„Mitglied“ und „seit“. Bei Gästen zusätzlich: Geräte („Android · Chrome, seit 3. Mai“ oder „kein Gerät angemeldet“), „Passkey eingerichtet: ja/nein“ und ein offener Anmeldelink mit Ablauf.
  - Aktionen: „Neuen Link senden“ (nur wenn `primary`, sonst „Einen neuen Link sendet *{primary_host}*“), „Zugang zurücksetzen“ und „Zugang beenden“ (beide mit Bestätigungsdialog). Offene Einladungen mit Gedächtnisstütze, Ablauf und „Widerrufen“.
  - „Helfer einladen“ und „Neuen Link senden“ erscheinen nur, wenn `guests_enabled` (`GET /api/v1/club`) und `core.guests.invite` gegeben sind.
- **Assistent „Helfer einladen“** (Dialog): Erklärung → Gedächtnisstütze (optional, ≤ 64 Zeichen) → frische Bestätigung über den bestehenden Reauth-Weg wie `invite-dialog.tsx` → Link. Den Linkschritt nutzt auch „Neuen Link senden“ (`components/share-link.tsx`):
  - Hauptknopf „Teilen“ über `navigator.share({text, url})`, nur wenn vorhanden.
  - „Kopieren“ immer, bei fehlendem Teilen als Hauptknopf; Rückmeldung „Kopiert“.
  - Darunter QR-Code (`qr` aus der Antwort) und Ablauf (7 Tage bzw. 24 Stunden).
  - Fehlercodes (`guests_disabled`, `no_member`, `member_leaving`, `limit`, `not_primary`, Ratenlimit) als verständliche Texte.
- **`/gast`** (`pages/guest-accept.tsx`, außerhalb von `AuthGate`): Token mit `useFragmentToken`, dann `peek`.
  - Bei `in_app` zuerst die Karte „Im Browser öffnen“ mit Anleitung (Menü ⋮ → „Im Browser öffnen“), dazu „Link kopieren“ und „Trotzdem hier weiter“. Den Link setzt die Seite aus dem gemerkten Token neu zusammen, nur im Speicher und nie in der Adresszeile.
  - **Einladung:** Vereinsname, Gastgeber, Feld Anzeigename (Vorschlag leer, 1–64 Zeichen) und darunter ein kurzer Datenschutzhinweis. Der Hinweis nennt Zweck, Daten inkl. Gerätename, die Fristen 7 Tage / 24 Stunden / 90 bzw. 180 Tage / Löschung 7 Tage nach Ende, die Weitergabe an Module, das Mindestalter 16 und einen Link zur Datenschutzerklärung (ausklappbar, Kurzfassung sichtbar). Dazu ein Hauptknopf „Annehmen“ (48 px, ganze Breite auf dem Handy).
  - **Angemeldet** (Mitglied oder Gast): „Annehmen als *Name*“ (`POST /me/hosts`, bei Konten mit Faktor mit Reauth) oder „Neues Gastkonto“ (Abmelden, dann `accept`).
  - **Anmeldelink:** „Als *Tom* anmelden“ mit dem Hinweis, dass dabei alle anderen Geräte und Passkeys abgemeldet werden.
  - Bei `401 invalid_token`: „Link ungültig oder schon benutzt – bitte deinen Gastgeber um einen neuen Link“. Für `guests_disabled`, `self`, `exists` und `limit` eigene Texte.
  - Nach `accept`: Assistent „Passkey einrichten?“ (bestehender `add-passkey-dialog`) mit „Später“ und „Jetzt nicht“, danach `/gast/start`. Den Assistenten nicht zeigen, wenn das Gerät kein WebAuthn kann.
- **Warteseite `/gast/start`:** „Noch nichts freigegeben – *Erika* gibt dir in der Imkerei etwas frei“. Erika ist der älteste Gastgeber aus `GET /me/hosts`, bei mehreren „deine Gastgeber“. Dazu Link „Mein Gastzugang“ und der Knopf „Abmelden“. Die Seite steht schon so da, dass Job 4 hier die Weiterleitung ins Modul einhängen kann.
- **Mein Gastzugang `/gast/zugang`:**
  - Anzeigename ändern (`PATCH /me`), Sprache (`/me/language`).
  - Passkeys mit Liste, Umbenennen und Entfernen. „Hinzufügen“ nur im 10-Minuten-Fenster, sonst Hinweis „geht nur direkt nach dem Öffnen eines Links“.
  - Meine Gastgeber mit „Verlassen“. Beim letzten Gastgeber warnt der Dialog: „Dein Konto wird gesperrt und nach 7 Tagen gelöscht“.
  - Meine Daten: den bestehenden `data-export-panel` wiederverwenden.
  - Ganz unten „Abmelden“.
  - Kopf beider Gast-Seiten: Vereinsname und Menüknopf „Abmelden“ mit den Einträgen „Mein Gastzugang“ und „Abmelden“.
- **Verwaltung:**
  - *Verein → Einstellungen* (`admin-club.tsx`): Schalter „Gäste zulassen“ (`PUT /api/v1/club {guests_enabled}`) mit dem Hinweis, dass die Auskunft und Löschung je Konto durch die Administration erst mit Job 3 kommt.
  - *Konten* (`accounts.tsx`): Kennzeichen „Gast“, Zahl der Gastgeber (`host_count`). Gesperrte Gäste zeigen „Gast ohne Gastgeber“ statt „Mitglied ausgetreten“.
- **Kern (Go, klein):**
  - `webui` setzt für `/gast*` `X-Robots-Tag: noindex`; `Referrer-Policy: no-referrer` gilt schon.
  - Pfadtexte abgleichen: `recover.go` (`guestHint`: „Konto → Meine Helfer → Neuen Link senden“), `guests.notify.passkey.text` de/en („unter Konto → Meine Helfer“), `docs/datenschutz/gaeste.md` (Pfade „Konto → Meine Helfer“, „Mein Gastzugang“).
- **i18n:** neue Texte in `web/app/src/locales/{de,en}.json`, Bereiche `guests.*`, `helpers.*`, `guestAccess.*`.
- **Hilfe:** `docs/hilfe/{de,en}/gaeste.md` (Einladen, Teilen, neuer Link, Zurücksetzen, Messenger-Browser, Mein Gastzugang), verlinkt über `help-link` aus „Meine Helfer“ und `/gast`.
- **Browserprüfung:** Ablauf `web/e2e/flows/core/gaeste.spec.ts`.
  1. Der Admin verknüpft sich, falls nötig, mit einem Mitglied (`POST /api/v1/members/self`) und schaltet „Gäste zulassen“ ein.
  2. Er lädt ein.
  3. In einem frischen Kontext (Handy, ohne Sitzung) mit Link: Annehmen, Passkey „Später“, Warteseite, Mein Gastzugang.
  4. Zurück beim Admin: Der Helfer steht mit Gerät in der Liste, dann „Zugang beenden“.

  Dabei gelten `pace()` für POSTs unter `/api/v1/auth` und je Projekt eine eigene Einladung (Grenze: 10 Links pro Tag reicht für 4 Projekte). Ein eigener Ablauf deckt den Messenger-Browser ab: `peek` mit `in_app` (User-Agent mit „WhatsApp“) zeigt die Karte.

## Nicht im Umfang
- Neue Kern-Endpunkte oder Regeln.
- Weiterleitung ins Modul und Menü „Mein Gastzugang“ in der Modul-Leiste (`topbar.v1`, Job 4).
- Filter „Gäste“ und die Liste der Gastgeber in *Konten* (Detail mit `core.accounts.read`).
- Auskunft und Löschung je Konto durch die Administration (Job 3).
- Pflege, Inaktivität, „Wiederherstellen“ (Job 6).

## Akzeptanzkriterien
1. vitest `guests.test.ts`/Seitentests: Ein Konto mit `kind: "guest"` landet von `/`, `/verwaltung` und `/konto/sicherheit` aus auf `/gast/start`. Die AppShell wird nie gerendert.
2. `/gast` mit Token: `peek` kommt vor jedem `accept`. `accept` geht erst nach dem Klick auf „Annehmen“ raus und genau einmal, auch bei Doppelklick. Danach steht das Fragment nicht mehr in `location`.
3. Gibt `peek` `in_app: true` zurück, steht die Karte „Im Browser öffnen“ vor „Annehmen“ und lässt sich überspringen. Bei `false` erscheint keine Karte.
4. Der Datenschutzhinweis (Fristen, Gerätename, Weitergabe an Module, Mindestalter 16, Link zur Datenschutzerklärung) ist vor „Annehmen“ sichtbar, Test in de und en.
5. Einladung ohne Sitzung: Name eingeben und „Annehmen“ führen zum Passkey-Assistenten. „Später“ und „Jetzt nicht“ führen beide zu `/gast/start`; „Jetzt nicht“ merkt sich die Wahl.
6. Angemeldetes Mitglied auf `/gast`: Die Seite zeigt „Annehmen als *Name*“ und sendet `POST /me/hosts` mit Reauth. „Neues Gastkonto“ meldet erst ab.
7. Anmeldelink: Der Text nennt den Gast und den Hinweis, dass alle anderen Geräte und Passkeys abgemeldet werden. `401` zeigt den Text „Link ungültig oder schon benutzt“.
8. Meine Helfer: „Neuen Link senden“ erscheint nur bei `primary: true`, sonst der Name des Haupt-Gastgebers. Ohne Recht oder Schalter fehlen „Einladen“ und „Neuen Link senden“. „Zugang zurücksetzen“ und „Zugang beenden“ fragen nach und laden die Liste neu.
9. Linkschritt: Mit `navigator.share` ruft „Teilen“ es mit der URL auf. Ohne `share` ist „Kopieren“ der Hauptknopf und schreibt in die Zwischenablage. Ein Abbruch des Teilens (`AbortError`) zeigt keinen Fehler.
10. Mein Gastzugang: Name ändern, Sprache wechseln und einen Gastgeber verlassen funktionieren. Beim letzten Gastgeber zeigt der Dialog die Warnung zu Sperre und Löschung. „Meine Daten“ fordert die Auskunft an.
11. Verwaltung: Der Schalter sendet `PUT {guests_enabled}` und zeigt den Zustand nach dem Neuladen. *Konten* zeigt „Gast“, die Zahl der Gastgeber und „Gast ohne Gastgeber“.
12. Go: Test in `webui`, dass `/gast` und `/gast/zugang` die SPA mit `X-Robots-Tag: noindex` liefern. `recover.go`, die Notify-Texte und `gaeste.md` nennen „Meine Helfer“ bzw. „Mein Gastzugang“ wie in der Oberfläche.
13. `./scripts/check` grün (inkl. i18ncheck de/en, `no-fixed-colors`, Fokusring).
14. `./scripts/browsercheck --core --flow core/gaeste` mit Exit 0 in allen vier Projekten (360 px und Desktop, hell und dunkel): kein Überlauf, keine axe-Befunde, keine CSP- und Konsolenfehler. Alle Knöpfe sind mindestens 48 px hoch. Der Ablauf von Link bis Warteseite kommt auf dem Handy mit zwei Eingaben aus (Name, „Annehmen“) plus „Später“.

## Sicherheit & Datenschutz
- Die Oberfläche entscheidet nichts. Sie blendet nur aus, alle Rechte prüft der Server (Freigabeliste `auth.GuestRoutes`). Gast-Seiten rufen nur Endpunkte dieser Liste auf, Test per Mock: Ein unerwarteter Aufruf lässt den Test scheitern.
- Der Token kommt nur aus dem Fragment, steht nur im Speicher und geht nie in `localStorage`, Logs oder Analytics. Ins Teilen und Kopieren geht nur der Link selbst. Den angezeigten Link verwirft die Oberfläche beim Schließen des Dialogs.
- Kein automatisches `accept`, kein Vorab-Laden. `peek` erst beim Öffnen, `accept` nur auf Klick, kein `accept` im Hintergrund.
- Anzeigenamen, Notizen und Gerätenamen erscheinen nur als Text (React escaped) und stehen nie in `title`/URL.
- Kein neues Datum, keine neue Frist. `gaeste.md` bleibt inhaltlich gleich, nur die Pfade ändern sich.

## Bedienung
- Material-3-Tokens aus `web/ui`, keine festen Farben, 360 px zuerst, Ziele ≥ 48 px, WCAG 2.2 AA. Fokus nach jedem Schritt auf die Überschrift.
- Assistenten „Helfer einladen“ und „Passkey einrichten?“ haben „Später“ und „Jetzt nicht“. „Später“ erinnert auf dem Schreibtisch bzw. beim nächsten Öffnen, „Jetzt nicht“ zeigt keinen Hinweis mehr. Beide Assistenten lassen sich über ihren Menüeintrag erneut starten.
- Kurze Sätze, du-Form wie im übrigen Kern. Alle Texte über i18n (de, en).

## Vorbild
- `pages/invite.tsx` und `fragment-token.ts` (Token im Fragment, Annahme nach Klick).
- Stockkarte: Freigaben auf dem Handy zuerst.
- Teilen-Muster gängiger Messenger-Einladungen (Signal, Nextcloud Talk): erst das Teilen-Menü des Systems, Kopieren als Rückfall, QR für das Gegenüber am Tisch.

## Später
- Job 4: Weiterleitung ins Modul statt Warteseite, Menü in `topbar.v1`.
- *Konten*: Filter „Gäste“ und Gastgeber im Detail.
- Erinnerung an abgelaufene, nicht eingelöste Einladungen.
