# Sammeljob 8: Texte und Feinschliff (Gäste, nur am Computer, Rollen)

## Ziel
Mehrere kleine Stellen führen Nutzer in Sackgassen oder lesen sich unklar: „Meine Helfer“ sagt bei ausgeschalteten Gästen nicht, wo man sie einschaltet, Gäste sehen ihre Passkey-Erinnerung nicht mehr, der Sperrhinweis „nur am Computer“ verschweigt, dass Lesen weitergeht. Danach weiß jeder, was als Nächstes zu tun ist, und die Rollen-Seite ist bei vielen Modulen übersichtlicher.

## Umfang
1. **Meine Helfer, Gäste aus** (`web/app/src/pages/my-helpers.tsx`): Ist `guestsEnabled` falsch und hat das Konto `core.club.write`, zeigt die Seite statt `helpers.guestsOff` den Text `helpers.guestsOffAdmin` („Gäste sind im Verein noch nicht zugelassen. Du kannst sie unter Verwaltung → Verein einschalten.“) und einen Link „Gäste zulassen“ (`helpers.guestsOffLink`) auf `CLUB_PATH#gaeste`. Alle anderen mit dem Einladerecht bekommen den neuen `helpers.guestsOff`: „Gäste sind im Verein noch nicht zugelassen. Das schaltet die Verwaltung unter Verwaltung → Verein → Gäste zulassen ein. Frag im Vorstand.“ In `admin-club.tsx` bekommt die Gäste-Karte `id="gaeste"` (auch wenn statt des Schalters der Sperrhinweis „nur am Computer“ steht). Der Link wird am Handy nicht ausgeblendet, er führt auf die Seite mit dem Sperrhinweis.
2. **Passkey-Erinnerung in „Mein Gastzugang“** (`web/app/src/pages/guest-access.tsx`): Die Erinnerung aus `guest-start.tsx` (gleiche Bedingung: Wahl „Später“, kein Passkey, `canAdd`) erscheint als Karte oben auf „Mein Gastzugang“ mit „Passkey einrichten“ (startet `GuestPasskeyWizard`) und „Jetzt nicht“ (speichert `notNow`). Die Karte wird als kleine Komponente in `components/guest-passkey.tsx` herausgezogen und von beiden Seiten genutzt.
3. **Passkey-Erklärung** (gleiche Seite, zusammen mit 2): Der Abschnitt „Passkeys“ zeigt unter `guestAccess.passkeys.intro` zusätzlich `guests.passkey.intro` sinngemäß, damit der Grund vor „Passkey hinzufügen“ sichtbar ist. Umsetzung: `guestAccess.passkeys.intro` wird ersetzt durch „Freiwillig. Mit einem Passkey meldest du dich auf einem neuen Gerät selbst wieder an, ohne neuen Link. Einrichten geht nur kurz nach dem Öffnen eines Links.“
4. **Sperrhinweis „nur am Computer“** (`components/desktop-only.tsx`, Locales): `desktopOnly.text` endet mit „Ansehen kannst du hier weiterhin alles.“ Für den Bereich `terminal` gibt es einen eigenen Text `desktopOnly.textTerminal`, der Sperrgrund und Handy-Grund zusammenführt („Auf dem Handy verdeckt die Bildschirmtastatur viel, und ein Fehltipp wirkt sofort auf den Server. Öffne das Terminal deshalb bitte am Computer.“). In `admin-terminal.tsx` erscheint `admin.terminal.mobile` nur noch, wenn die Seite nicht gesperrt ist (Ausnahme geöffnet), nie zusammen mit dem Sperrhinweis.
5. **Doku nur am Computer** (`docs/nur-am-computer.md`, Punkt 4 der Abläufe): Satz ergänzen, dass „Erneut versuchen“ nach einem Fehler die Rückfrage bewusst überspringt (sie wurde schon bestätigt). `docs/hilfe/{de,en}/am-computer.md` übernimmt „Ansehen geht weiter“ wörtlich, falls der Hinweistext dort zitiert wird.
6. **Gäste-Schalter-Hinweis**: Der Befund (doppelte Verneinung) ist mit dem heutigen `admin.club.guests.hint` schon behoben. Nur prüfen; kein neuer Text, Abschluss im Bericht vermerken.
7. **Teilen-Text** (`components/share-link.tsx`, `helpers.share.text.*`): Einladung: „{{host}} lädt dich ein, bei {{club}} mitzuhelfen. Tippe auf den Link und dann auf „Annehmen“.“; neuer Anmeldelink: „Dein neuer Anmeldelink für {{club}} von {{host}}. Tippe darauf, um dich anzumelden.“ `host` = `displayName` des angemeldeten Kontos, `club` = Vereinsname aus `getClub` (lädt `my-helpers.tsx` schon; als Prop an `ShareLink` bzw. `HelperInviteDialog`). Fehlt ein Wert, gilt eine Variante ohne ihn (`textNoClub`); `host` fehlt nie.
8. **Rollen** (`web/app/src/pages/roles.tsx`, `role-edit.tsx`): Umbenennen-Icon `Type` → `PencilLine` aus lucide-react (schon eingebunden; „Bearbeiten“ behält `Pencil`, Unterschied über Strich). Auf `role-edit.tsx` ab 4 Rechte-Gruppen ein Knopf „Alle zuklappen“/„Alle aufklappen“ (`roles.editor.collapseAll`/`expandAll`) über den Gruppen, steuert alle `<details>`.
9. **catalog.go:76**: Noch aktuell (`ParseInstalled` setzt weiter `{"en": ID}`). Verhalten bleibt (kosmetisch, Review sagte „keine Änderung nötig“); ein Tabellenfall in `core/internal/roles/catalog_test.go` hält fest: Name `{"en": id}` → Gruppe ohne Namen, `{"en": id, "de": "…"}` → Name bleibt.

Alle neuen/geänderten Texte de + en. Keine Migration, keine API-Änderung.

## Nicht im Umfang
- Alles aus sammeljob-7-kern: Host-Umleitung, keygen, Navigation der Verwaltung unter 600 px, `account-data.tsx`.
- Ein eigenes Flag „Name verworfen“ aus `ParseInstalled` bis in den Rollen-Katalog.
- Vereinsname für Gäste-Seiten selbst (nur im Teilen-Text des Gastgebers).

## Akzeptanzkriterien
1. Vitest `my-helpers`: Gäste aus + `core.club.write` → Link „Gäste zulassen“ mit `href` auf `/…/verein#gaeste`; Gäste aus + nur `core.guests.invite` → Text nennt „Verwaltung → Verein“, kein Link. Auf `admin-club` existiert `#gaeste` auch im gesperrten Zustand (Test mit Handy-Viewport).
2. Vitest `guest-access`: Wahl `later`, keine Passkeys, `canAdd` → Erinnerungskarte mit „Passkey einrichten“ und „Jetzt nicht“; „Jetzt nicht“ blendet sie aus und speichert `notNow`. `guest-start`-Tests bleiben grün.
3. Vitest `guest-access`: Abschnitt „Passkeys“ enthält den Satz „ohne neuen Link“ vor dem Knopf „Passkey hinzufügen“.
4. Vitest `desktop-only`: gesperrter Hinweis enthält „Ansehen kannst du hier weiterhin alles“; Terminal-Seite gesperrt → genau ein Hinweis (`data-terminal-mobile` fehlt), entsperrt am Handy → `data-terminal-mobile` vorhanden.
5. `docs/nur-am-computer.md` nennt das Überspringen der Rückfrage bei „Erneut versuchen“; `go test ./docs/hilfe/...` grün.
6. `admin.club.guests.hint` (de/en) enthält keine doppelte Verneinung – Sichtprüfung im Bericht.
7. Vitest `share-link`: `navigator.share` bekommt einen Text mit Gastgeber- und Vereinsname; ohne Vereinsname die Variante ohne Verein.
8. Vitest `roles`/`role-edit`: Umbenennen-Knopf rendert ein anderes Icon als Bearbeiten; mit 4+ Gruppen klappt „Alle zuklappen“ alle `<details>` zu und der Knopf wechselt zu „Alle aufklappen“; mit 3 Gruppen kein Knopf.
9. `go test ./core/internal/roles/...` mit dem neuen Tabellenfall grün.
10. `./scripts/check` grün (inkl. i18ncheck de/en); `./scripts/browsercheck --core` ohne neue axe-Befunde auf Meine Helfer, Mein Gastzugang, Rollen.

## Sicherheit & Datenschutz
- Der Link „Gäste zulassen“ ist nur Navigation; die Seite prüft `core.club.write` und die Sperre „nur am Computer“ weiter selbst. Wer das Recht nicht hat, sieht keinen Link.
- Teilen-Text enthält den eigenen Anzeigenamen und den Vereinsnamen; beides teilt die Person selbst bewusst über das System-Teilen. Keine Notiz, kein Gastname im Text. Nichts davon in Logs.
- Keine neuen Daten, keine neuen Löschfristen, keine Modulgrenzen berührt.

## Bedienung
- Passkey-Erinnerung behält „Passkey einrichten“/„Jetzt nicht“ wie auf der Warteseite; der Assistent selbst hat weiter „Später“/„Jetzt nicht“.
- Alle Texte über i18n (de + en), Material-3-Tokens, Knöpfe ≥ 48 px, Link mit sichtbarem Text statt nur Icon.
- `docs/hilfe/{de,en}/gaeste.md` (Abschnitt Einladen) nennt, wo die Verwaltung Gäste zulässt; Hilfe-Seiten anpassen, wo sie geänderte Texte wörtlich zitieren.

## Später
- Verworfene Modulnamen über ein explizites Feld statt Heuristik (catalog.go:76).
