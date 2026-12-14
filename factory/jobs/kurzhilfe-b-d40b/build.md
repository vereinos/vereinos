## Runde 1
Status: FERTIG
Commits: e1b007843 web: tooltips on buttons, stage b (members, groups, security, calendar)

Geändert:
- `web/app/src/locales/de.json`, `en.json`: 20 neue Texte unter `hint.*` (`members`, `departments`, `groups`, `inbox`, `security`, `notifications`, `dataExport`, `calendar`, `broadcast`). Jeder Text ist gegen den Code geprüft, siehe Texttabelle.
- `web/app/src/components/hint.tsx`: `HintName` um die 20 Schlüssel erweitert. Komponente und Regel sind unverändert.
- Knöpfe mit `<Hint>` umschlossen:
  - `member-erase-section.tsx`: Mitglied löschen …
  - `member-form.tsx`: Austritt erfassen bzw. Austrittsdatum ändern (derselbe Knopf) und Austritt zurücknehmen
  - `member-departments.tsx`: Beenden und Löschen
  - `member-groups.tsx` und `pages/admin-group.tsx`: Entfernen
  - `pages/member-edit.tsx`: Papier-Einwilligung eintragen bzw. Einwilligung widerrufen (ein Knopf, Text je nach Zustand)
  - `pages/inbox.tsx`: Widerrufen
  - `pages/security.tsx`: Passkey entfernen und Authenticator-App entfernen
  - `devices.tsx`: Abmelden und Überall abmelden
  - `mcp-connections.tsx`: Trennen
  - `push.tsx`: Abmelden
  - `data-export-panel.tsx`: Jetzt löschen
  - `pages/calendar.tsx`: Neu erzeugen, Abo beenden und Termin löschen
  - `pages/admin-broadcast.tsx`: Senden
- Gesperrter Knopf mit Grund (Regel 3), `pages/security.tsx`: „Entfernen“ am letzten Passkey hatte natives `disabled`. Ein solcher Knopf bekommt weder Hover noch Fokus, die Kurzhilfe wäre also nie erschienen. Er ist jetzt `aria-disabled` mit `opacity-38`, und `onClick` tut dann nichts. Die Kurzhilfe zeigt den vorhandenen Grund `auth.security.passkeys.lastReason` als Label. Einen neuen Text gibt es nicht. Auf den anderen Seiten der Etappe gibt es keine gesperrten Knöpfe mit sichtbarem Grund. Dort sind Knöpfe nur während `busy` gesperrt, und gesperrte Auswahlfelder in `admin-group.tsx` sind Radio-Eingaben, keine Knöpfe.
- Tests:
  - `security.test.tsx`: „Handy entfernen“ beschreibt `hint.security.removePasskey` über `aria-describedby`. Das letzte „Entfernen“ ist `aria-disabled`, die Kurzhilfe zeigt den Grund mit `aria-hidden`, und ein Klick öffnet keinen Dialog und löst kein DELETE aus.
  - `member-departments.test.tsx`: Beenden und Löschen haben als Beschreibung zuerst den Abteilungsnamen, dann die Kurzhilfe.
  - `member-groups.test.tsx`: Entfernen hat als Beschreibung den Gruppennamen und die Kurzhilfe.
  - `hint.test.ts` (≤ 14 Wörter, Punkt am Ende, gleiche Platzhalter, gleiche Schlüssel) und `vocabulary.test.ts` erfassen die neuen Texte ohne Änderung.
- `web/e2e/flows/core/kurzhilfe.spec.ts`: neuer Abschnitt Etappe b auf `/konto/sicherheit`, nur lesend:
  - Hover über das gesperrte „Entfernen“ des einzigen Passkeys zeigt den Grund und liegt im Viewport.
  - Shift+Tab vom Hilfelink auf „Überall abmelden“ öffnet die Kurzhilfe, `toHaveAccessibleDescription(hint.security.signOutEverywhere)` ist erfüllt, und Esc verbirgt sie.
  - Laufzeit je Projekt 6–18 s.

Texttabelle (Spec → eingebaut; Wörter de/en). Jeder Text ist gegen Code und Dialog geprüft. Grundsätze: höchstens 12 Wörter, bei Folgen ob rückgängig, kein Wiederholen des Knopftexts.

| Schlüssel | Spec (de) | eingebaut de / en | Abweichung, Beleg im Code |
|---|---|---|---|
| members.erase | Für Löschanträge nach DSGVO. Vorher siehst du, was gelöscht wird. | Für Löschanträge nach DSGVO, endgültig. Vorher siehst du, was gelöscht wird. (11) / For GDPR erasure requests, for good. You see what goes first. (11) | „endgültig“ ergänzt. `eraseMember` löscht sofort, der Dialog sagt „nicht rückgängig“, und der Leitfaden verlangt die Aussage zum Rückgängigmachen. |
| members.leave | Ab dem Datum laufen die Löschfristen. Zurücknehmen geht bis zum Vortag. | Ab dem Datum endet der Zugang, Löschfristen laufen. Zurücknehmen bis zum Vortag. (12) / Access ends then and deletion periods start. Undo until the day before. (12) | Der Zugang fehlte. `SetAfterLeave` → `LockLeftMembers` sperrt den Zugang am Austrittstag, und das ist die unmittelbare Folge. `CancelLeave` gilt nur vor dem Austrittstag (`ErrAlreadyLeft`). Der Knopf hat keinen Dialog, die Löschfrist steht im sichtbaren Hinweis darüber. |
| members.cancelLeave | Die Person bleibt Mitglied, der eingetragene Austritt entfällt. | wie Spec (9) / wie Spec (10) | stimmt, Dialog `cancelText` |
| departments.endMembership | Trägt den letzten Tag ein. Der Eintrag bleibt als Nachweis erhalten. | wie Spec (11) / wie Spec (10) | stimmt, `endText` |
| departments.removeMembership | Nur für Fehleinträge. Wer gegangen ist, bekommt „Beenden“. | Nur für Fehleinträge, nicht rückgängig. Wer gegangen ist, bekommt „Beenden“. (10) / Only for wrong entries; cannot be undone. If someone left, use “End”. (12) | „nicht rückgängig“ ergänzt, wie im Dialog `removeText` |
| groups.removeMember | Das Mitglied verlässt die Gruppe und verliert Funktionen, die nur sie gibt. | Die Person verliert Funktionen, die nur diese Gruppe gibt. Neu hinzufügen geht. (12) / The person loses roles only this group gives. You can re-add them. (12) | Kein Bestätigungsdialog, `RemoveMember` löscht sofort. Deshalb steht der Rückweg im Text, und „verlässt die Gruppe“ fällt weg, weil das schon der Knopf sagt. Vokabular „Person“. |
| inbox.enterConsent | Nur mit Unterschrift: Dokumente kommen dann ins Postfach statt per Post. | Nur mit Unterschrift: Mit Zugang kommen Dokumente ins Postfach statt per Post. (12) / Only with a signature. With an account, documents go to the inbox. (12) | Ohne Zugang kommt weiter Post (`enterConfirm`, `onPaper`), die Spec-Aussage galt also nicht für alle |
| inbox.withdrawMember | Das Mitglied bekommt wichtige Dokumente danach wieder per Post. | wie Spec (9) / wie Spec (8) | stimmt, `withdrawConfirm` |
| inbox.withdrawOwn | Dokumente des Vereins kommen danach wieder per Post. | … wieder per Post. Neu einwilligen geht jederzeit. (12) / Club documents come by post again. You can agree again any time. (12) | Rückweg ergänzt: „Digitale Zustellung einrichten“ ist jederzeit möglich |
| security.removePasskey | Mit diesem Passkey kann sich danach niemand mehr anmelden. | wie Spec (9) / wie Spec (9) | stimmt, `removeText`. „Passkey“ bleibt, weil der Knopf und die Karte so heißen. |
| security.removeTotp | Codes aus der App gelten nicht mehr. Neu einrichten geht jederzeit. | wie Spec (11) / Codes from the app stop working. You can set it up again. (12) | en gekürzt (Spec en hatte 14) |
| security.signOutDevice | Auf diesem Gerät musst du dich danach neu anmelden. | Auf dem Gerät musst du dich danach neu anmelden. (9) / wie Spec (9) | „diesem“ → „dem“. Der Knopf steht in jeder Zeile, und „diesem Gerät“ heißt auf der Seite das eigene Gerät (Marke „dieses Gerät“). |
| security.signOutEverywhere | Beendet deine Anmeldung auf allen Geräten, auch auf diesem. | wie Spec (9) / wie Spec (9) | stimmt, `everywhereText`. Nur in `devices.tsx`, siehe Hinweise. |
| security.disconnectAi | Die KI-Anwendung verliert sofort den Zugang. Neu verbinden geht jederzeit. | wie Spec (10) / The AI application loses access at once. You can reconnect it. (11) | en „AI application“ wie auf der Seite (Spec en „AI app“) |
| notifications.signOff | Dieses Gerät bekommt danach keine Benachrichtigungen mehr. | Das Gerät bekommt keine Mitteilungen mehr, bis du sie dort einschaltest. (11) / That device gets no more alerts until you turn them on there. (12) | Falsch in der Spec: Das Gerät bekommt keine **Mitteilungen** (Push, en „alerts“) mehr. Die **Benachrichtigungen** (Glocke) in VereinOS bleiben. „Dieses“ war mehrdeutig. Einschalten geht nur auf dem Gerät selbst (`consentElsewhere`). |
| dataExport.delete | Löscht die ZIP-Datei sofort statt nach 24 Stunden. | wie Spec (8) / wie Spec (9) | stimmt, `dataexport.TTL = 24h` |
| calendar.renewFeed | Der bisherige Abo-Link hört sofort auf zu funktionieren. | wie Spec (8) / wie Spec (7) | stimmt, `renewText` |
| calendar.stopFeed | Deine Kalender-App bekommt danach keine Vereinstermine mehr. | … mehr. Ein neues Abo geht jederzeit. (12) / Your calendar app gets no more club events; you can subscribe again. (12) | Rückweg ergänzt („Abo-Link erzeugen“) |
| calendar.deleteEvent | Der Termin verschwindet für alle, die ihn sehen konnten. | Der Termin verschwindet für alle, auch aus Kalender-Abos. Nicht rückgängig. (10) / The event disappears for everyone, also from subscriptions. Cannot be undone. (11) | `deleteText`: auch aus den Abos, nicht rückgängig. Das fehlte. |
| broadcast.send | Du prüfst Empfänger und Text noch einmal, dann geht die Mail raus. | Nach einer Rückfrage geht die Rundmail raus. Unverschicktes lässt sich noch abbrechen. (11) / After a confirmation the mail goes out; unsent mail can be stopped. (12) | Falsch in der Spec: Empfänger und Text prüft man schon in der Vorschau, auf der der Knopf steht. Danach kommt nur eine Rückfrage mit der Anzahl, und nur noch nicht verschickte Mails lassen sich abbrechen (`confirm.text`). |

Vokabular: Funktion, Zugang, Person; kein „Rolle“, „Konto“ oder „Admin“ in de (Test `vocabulary` grün). Fachwörter nur dort, wo Knopf oder Karte sie schon tragen: Passkey, Authenticator-App (über „App“), ZIP-Datei, DSGVO.

Prüfungen:
- `./scripts/check`: grün, unter anderem App 3353 Tests, UI 119 Tests, typecheck, i18ncheck und e2e-Unit. Im ersten Lauf war `TestRunACME` (Go, `core/cmd/vos-core`) rot mit „connection refused“ unter hoher Last. Allein lief der Test grün, ebenso im zweiten vollen Lauf. Go-Code ist in diesem Job nicht geändert.
- `./scripts/browsercheck --core --flow kurzhilfe`: grün in allen vier Projekten, 63 s, axe ohne Befund, 1 Hinweis „ungeprüft“.
- Berührte Abläufe einzeln: `kalender`, `rundmail`, `gruppen`, `ki-anwendungen`, `mitteilungen`, `posteingang`, `personenseite`, `loeschungen`, `anmelden` und `meine-daten` jeweils 4/4 grün.
- `./scripts/browsercheck --core` voll: 203/204 grün, 682 s (unter 20 min), keine CSP- oder Konsolenfehler, axe ohne Befund (106 Hinweise „ungeprüft“ wie bisher). Bericht in `.cache/browsercheck/20261210T121038Z`.
  - Rot war nur `person-einrichten` in desktop-dunkel. `acceptInvite` bekam HTTP 500, und laut `core.log` lag ein SQLite-„disk I/O error“ beim Audit-Append in `auth/invite/finish` vor.
  - Zwei Wiederholungen dieses Ablaufs scheiterten je in einem anderen Projekt an der Zeitgrenze von 120 s, und zwar in `acceptInvite` (Ratenbremse `pace` plus WebAuthn) bei einer Last von 27 bis 48.
  - Gegenprobe auf `main` (c29b381f8, im selben Worktree ausgecheckt, danach zurück): dasselbe Bild, 3/4 und desktop-dunkel rot.
  - Die Ursache ist die Last auf dem Rechner (parallel läuft der Builder für Backup-Restore), nicht diese Änderung. Der Ablauf berührt keine Kurzhilfe, er nutzt nur API und WebAuthn.

Review-Punkte: – (Runde 1)

Hinweise für Reviewer:
- „Überall abmelden“ im Menü Profil und Einstellungen (`settings-menu.tsx`) bekommt bewusst **keine** Kurzhilfe, obwohl die Spec „devices/Konto“ nennt. Direkt darunter steht sichtbar `auth.account.signOutEverywhereHint`, und das ist derselbe Satz. Eine Kurzhilfe würde ihn doppelt zeigen und dem Screenreader doppelt vorlesen.
- Regel 5 (Kurzhilfe nie einzige Quelle einer Folge): Drei Knöpfe haben keinen Bestätigungsdialog.
  - „Entfernen“ in Gruppen (`member-groups.tsx`, `admin-group.tsx`): Auf Touch gibt es keinen Hinweis auf verlorene Funktionen. Das war schon vorher so, und ein Dialog liegt außerhalb dieses Jobs (keine Verhaltensänderung). Kandidat für einen Folgejob.
  - Abmelden eines fremden Geräts (`devices.tsx`)
  - Abmelden eines Mitteilungsgeräts (`push.tsx`)
  - Diese beiden sind leicht rückgängig zu machen, dort reicht die Kurzhilfe.
- Passkey: Aus `disabled` wurde `aria-disabled`. Der Knopf ist jetzt fokussierbar, und das ist so gewollt (Regel 3, wie in Etappe a). Der Klick ist im Handler gesperrt, das prüft der Unit-Test.
- Austritt: Ein Text gilt für „Austritt erfassen“ und für „Austrittsdatum ändern“, denn beides ist derselbe Knopf.
- Weitere Knöpfe mit Folgen, die die Spec-Tabelle nicht nennt, bleiben bewusst ohne Kurzhilfe: Verknüpfung lösen (externe Anmeldung) auf der Sicherheitsseite und Abbrechen einer laufenden Rundmail. Kandidaten für Etappe c oder später.

Status: FERTIG

## Merge mit main
Status: FERTIG
Commits: 037abcd40 Merge branch 'main' into factory/kurzhilfe-b-d40b

Geändert:
- `web/app/src/components/hint.tsx`: Konflikt in `HintName` aufgelöst. Die 20 Namen der Etappe b und `backup.restore`/`backup.discardRestore` von main sind beide erhalten.
- `web/app/src/locales/de.json` und `en.json`: Konflikt in `hint` aufgelöst. Die Bereiche `members`, `inbox`, `security`, `notifications`, `dataExport`, `calendar` und `broadcast` sind erhalten, dazu `backup` von main. Beide Dateien sind gültiges JSON im bisherigen Format (Einzug 2). de und en haben dieselben 40 Schlüssel unter `hint`.

Prüfungen: `./scripts/check` grün, darunter App 3418 Tests, `hint.test.ts`, `vocabulary.test.ts` und i18ncheck. Ein Browsercheck war laut Auftrag nicht nötig.

Status: FERTIG
