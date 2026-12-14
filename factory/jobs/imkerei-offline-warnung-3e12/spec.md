# Imkerei 2g-ii-e: Kontowechsel löscht wartende Offline-Einträge nicht mehr stumm

## Ziel
Wer offline Durchsichten erfasst und sich dann (im Kern) abmeldet, verliert heute alle nicht übertragenen Einträge, sobald jemand anderes das Modul auf dem Gerät öffnet: `bindAccount` leert die Datenbank ohne Nachfrage. Danach entscheidet die neue Person ausdrücklich, ob die Einträge bleiben oder verworfen werden; sie sieht dabei nur deren Anzahl, keinen Inhalt.

## Umfang
Annahmen (bewusst festgelegt):
- **Kein Abmelden-Knopf im Modul.** Es gibt keinen (README „Restrisiko“, `sdk/topbar.md`: „Abmelden aus einem Modul heraus gibt es noch nicht“). Abgemeldet wird im Kern, auf einem anderen Origin. Das Modul bekommt davon nichts mit. Ein eigener Knopf würde nur die Sitzung des Moduls beenden, und der Kern würde per SSO sofort wieder anmelden. Die Rückfrage beim Abmelden kommt deshalb erst, wenn die Leiste ein abbrechbares Abmelde-Ereignis hat (siehe „Später“).
- **Beim Abmelden bleiben die Einträge**, bis sie übertragen oder verworfen sind, ein anderes Konto sie verwirft oder die Frist von 14 Tagen abläuft. Begründung: Abmelden passiert oft gerade dann, wenn noch kein Netz da war. Würde man beim Abmelden löschen, gingen genau diese Daten verloren. Geschützt sind sie durch die eigene Modul-Subdomain, die kurze Frist und den knappen Inhalt (wie in 2g-i).
- **Kein `beforeunload`.** Die Einträge liegen in IndexedDB, und wer den Tab schließt, verliert nichts: Beim nächsten Öffnen werden sie gesendet. Die Warnung käme gerade offline ständig, also im Normalfall der Warteschlange. Sie käme auch bei jedem Klick in der Leiste, der zum Kern führt (dort liegt das Abmelden), und könnte Abmelden nicht von Navigation unterscheiden. Sie würde nerven und nichts schützen.
- Als „wartend“ zählen alle Einträge in `commands` (`waiting`, `sending`, `conflict`). Liegen nur Schnappschüsse vor, ändert sich nichts: Sie werden wie bisher still geleert, denn sie sind nur Kopien vom Server.

Bauen:
- `web/imkerei/src/lib/offline.ts`: `bindAccount(me)` gibt `{state:'bound'} | {state:'foreign', count} | {state:'failed'}` zurück. Steht in `meta` ein anderes Konto und gibt es Einträge, bleiben `meta` und die Datenbank unverändert, und das Ergebnis ist `foreign` mit der Anzahl. Ohne Einträge wird geleert wie bisher. Neu kommt `discardForeign(me)` dazu: Unter `withSyncLock` werden die Einträge neu gezählt, dann folgen `clearAll()`, `putMeta` mit dem neuen Konto und `refreshQueue()`.
- `web/imkerei/src/api/hooks.ts` (`useMe`): Bei `foreign` folgt `accountUnbound()` (es wird nichts gesendet), und `Me` bekommt das nur im Client vorhandene Feld `foreignEntries: number` (in `types`). Neu ist auch `useDiscardForeign()`: `discardForeign`, dann `accountBound`, dann wird `keys.me` sowie alles andere ungültig.
- `web/imkerei/src/app.tsx`: Bei `me.data.foreignEntries > 0` zeigt die App statt der Routen die Seite `ForeignEntries` (`src/components/foreign-entries.tsx`) mit Leiste, aber ohne Routen, Chip-Link und Daten. Inhalt:
  - Titel „Einträge eines anderen Kontos“.
  - Text: „Auf diesem Gerät warten {{count}} nicht übertragene Einträge, die mit einem anderen Konto erfasst wurden. Sie können nur mit diesem Konto übertragen werden.“
  - Primärer Knopf mit Autofokus: **„Mit dem vorigen Konto anmelden“**. Er schickt `POST /logout` an das Modul (gleicher Origin) und geht dann zur `coreUrl`. Davor steht der Satz „Melde dich in VereinOS ab und mit dem vorigen Konto wieder an. Die Einträge bleiben bis dahin auf dem Gerät (höchstens 14 Tage ab Erfassung).“
  - Zweiter Knopf in Fehlerfarbe: **„Einträge verwerfen und fortfahren“**. Er öffnet die vorhandene `confirm-dialog`-Rückfrage „{{count}} Einträge endgültig verwerfen?“, deren Fokus auf „Abbrechen“ liegt.
  - Alle Texte stehen in `locales/de.json` und `locales/en.json` unter `foreignEntries.*`, mit Pluralformen.
- `modules/imkerei/README.md`: Die Absätze „Konto“, „Fristen“ und „Restrisiko“ werden angepasst. Neuer Stand: kein stilles Leeren mehr, Gate mit Anzahl, Entscheidung für das Verbleiben beim Abmelden, kein `beforeunload`, Abmelde-Rückfrage erst mit dem Ereignis der Leiste. Bei Bedarf auch die Texte von `offline-queue` in `internal/api/vos.go`.

## Nicht im Umfang
Kein Abmelden-Knopf im Modul und keine Änderung an Kern, Leiste oder `sdk/`. Kein `beforeunload`. Kein Senden der Einträge der vorigen Person unter der neuen Sitzung (der Server antwortet `412`). Keine Änderung am Backend des Moduls und keine Migration.

## Akzeptanzkriterien
1. vitest `offline`: `bindAccount` mit anderem Konto und mindestens einem Eintrag gibt `foreign` mit der richtigen Anzahl zurück. `commands`, `snapshots` und `meta` bleiben unverändert.
2. vitest: Bei anderem Konto ohne Einträge, aber mit Schnappschüssen, wird geleert, und das Ergebnis ist `bound` (bisheriges Verhalten).
3. vitest: Nach `discardForeign` sind `commands` und `snapshots` leer, `meta.account` ist das neue Konto, und der Abgleich startet (`accountBound`).
4. vitest (App, fake-server mit wechselndem `account`): Die Seite zeigt Anzahl und Knöpfe, aber keinen Volk-, Stand- oder Sammelnamen der vorigen Einträge und keine Stand-Liste. Der Fokus liegt auf „Mit dem vorigen Konto anmelden“.
5. vitest: Bei `foreign` sendet der Abgleich nichts (keine Anfrage an `/api/inspections…`).
6. vitest: „Mit dem vorigen Konto anmelden“ schickt `POST /logout` und navigiert zur `coreUrl`, ohne zu löschen.
7. vitest: Für „Verwerfen“ muss bestätigt werden. „Abbrechen“ lässt alles stehen, und nach der Bestätigung zeigt die App die Stände des neuen Kontos.
8. vitest, Wechselwirkung mit 2g-Konto: Ein Tab hat Konto A gebunden, `bindAccount(B)` meldet `foreign`, und `meta` bleibt A. Der Abgleich von Tab A erhält `412`, `wrongAccount` wird gesetzt, und kein Eintrag geht verloren.
9. i18n-Test grün (Schlüssel in de und en vorhanden), `no-fixed-colors` grün, `./scripts/check` grün.
10. Browserprüfung `imkerei/offline` um den Kontowechsel erweitern, wenn die Testumgebung ein zweites Konto einfach hergibt. Sonst im Build begründen, dass vitest reicht.

## Sicherheit & Datenschutz
- Solange niemand entschieden hat, sieht die neue Person nur eine Zahl. Routen, Warteschlangen-Seite, Projektion der Sammel-Durchsicht und Schnappschüsse werden nicht gezeigt, und `queue.tsx` wird nicht gerendert.
- Bevor jemand entschieden hat, wird nichts gesendet (`accountUnbound`). Der Server prüft zusätzlich `X-Imkerei-Account` (`412`).
- Es gibt keine neue Datenart. Die Frist von 14 Tagen bleibt die Obergrenze. Konto-Hashes und Anzahlen erscheinen nicht in Logs oder der Konsole.
- Neues Restrisiko für README und Datenarten: Die Einträge der vorigen Person bleiben bis zur Entscheidung oder zum Ablauf der Frist im Browserprofil, wie heute nach dem Abmelden. Wer das Gerät danach offline öffnet, sieht wie bisher die Schnappschüsse aus `meta` (unverändert dokumentiert).
- Das Modul spricht nur mit seinem eigenen Backend (`/logout`) und navigiert zur `coreUrl`. Es greift nicht auf den Kern zu.

## Bedienung
Das ist eine Entscheidungsseite, kein Assistent. „Mit dem vorigen Konto anmelden“ übernimmt die Rolle von „Jetzt nicht“ und ist die sichere Wahl mit Fokus: Die Einträge bleiben. Ein „Später“ gibt es nicht, weil die App ohne Entscheidung keine fremden Daten freigeben darf. Material-3-Tokens werden verwendet, Knöpfe sind mindestens 48 px groß, der Titel hat `role="alert"` oder bekommt beim Einblenden den Fokus des Überschriften-Musters der App. Alle Texte gehen über i18n (de und en).

## Später
- Sobald die Leiste ein abbrechbares Ereignis `vos-topbar-signout` hat (Kern und `sdk/topbar.md`): Rückfrage beim Abmelden mit Anzahl, „Erst senden“ (nur online, mit Fokus) und „Trotzdem abmelden“ (die Einträge bleiben bis zur Frist).
- Die Seite `/queue` zeigt im Fall von `wrongAccount` (412 in einem alten Tab) noch die Bezeichnungen der Einträge. Prüfen, ob dort ebenfalls nur die Anzahl erscheinen soll.
