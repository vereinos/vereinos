# Kurzhilfe an Knöpfen (Etappe a: Komponente, Symbolknöpfe, Personen und Funktionen)
## Ziel
Die Vereinsleitung sieht Knöpfe wie „Sperren“, „Widerrufen“ oder „Trennen“ und weiß nicht sicher, was danach passiert. Symbolknöpfe (⋮, ×, Pfeile) haben gar keinen sichtbaren Text. Danach zeigt ein Knopf beim Darüberfahren und beim Ansteuern mit der Tastatur einen Satz dazu, was er tut und wie es sich rückgängig machen lässt. Dieser Job baut die gemeinsame Komponente, legt Regel und Textleitfaden fest und versieht die Symbolknöpfe sowie die Seiten für Personen und Funktionen damit. Die Etappen b und c folgen mit fertigen Texten (unten).

## Umfang
Voraussetzung: Job `beschreibungen-einklappen-e9ff` ist gemergt (gleiche Dateien in `web/app`). Erst danach rebasen und bauen.
- **`web/ui/src/components/tooltip.tsx`** (`Tooltip`), umschließt genau ein Kind (Knopf):
  - Props: `text`, `mode: 'description' | 'label'` (Vorgabe `description`), optional `side: 'top' | 'bottom'`.
  - `description`: `role="tooltip"` mit `useId`. Die ID wird an ein vorhandenes `aria-describedby` des Kindes **angehängt**, z. B. an den Verweis auf einen Grund. Das Element steht immer im DOM (`hidden`), damit die Beschreibung auch geschlossen gilt. `label` (nur Symbolknöpfe): zeigt das vorhandene `aria-label` sichtbar an, ist `aria-hidden` und hat keinen Verweis. So liest der Screenreader den Namen nicht doppelt.
  - Öffnet bei Maus oder Stift (`pointerType !== 'touch'`) nach 400 ms Verweilen und bei Tastaturfokus (`:focus-visible`) sofort. Schließt bei Esc, Blur, Klick auf den Knopf, beim Öffnen einer anderen Kurzhilfe und 150 ms nach dem Verlassen von Knopf **und** Kurzhilfe. Man kann also mit der Maus hinüberfahren (WCAG 1.4.13). Es ist immer nur eine Kurzhilfe offen (Modul-Zustand).
  - Esc: `stopPropagation` nur, wenn die Kurzhilfe offen ist. Das erste Esc in einem Dialog schließt also die Kurzhilfe, erst das zweite den Dialog. Der Fokus bleibt auf dem Knopf, nichts in der Kurzhilfe ist fokussierbar.
  - Darstellung: `popover="manual"` (Top-Layer, wird nicht von `overflow-hidden` abgeschnitten und liegt in Dialogen oben). Positioniert mit `getBoundingClientRect` über CSSOM (`el.style`, kein `style`-Attribut im Markup, CSP). Unter dem Knopf, oben, wenn unten kein Platz ist. Horizontal auf 8 px Rand im Viewport begrenzt, `max-w-[min(20rem,calc(100vw-1rem))]`, bricht um.
  - Tokens (M3 „plain tooltip“): `bg-inverse-surface text-inverse-on-surface text-body-small rounded-extra-small px-2 py-1`, `motion-safe:` Einblenden, `print:hidden`. Keine Farben, keine neue Abhängigkeit.
  - `aria-disabled`-Knöpfe bekommen Hover und Fokus weiterhin, die Kurzhilfe funktioniert also auch dort.
- **`web/app`**: Wrapper `components/hint.tsx` (`Hint`, Text über `t()`). Neuer i18n-Bereich `hint.*` in `de.json` und `en.json`. Die anderen Sprachen kommen über Weblate.
- **Regel, welcher Knopf eine Kurzhilfe bekommt** (als Abschnitt in `docs/architektur.md` §7 und als Kommentar in `hint.tsx`):
  1. Symbolknöpfe ohne sichtbaren Text: **immer**, `mode="label"`. Ein eigener Text nur, wenn der Name die Wirkung nicht sagt.
  2. Knöpfe mit Folgen für andere, für Daten oder für Zugänge (Löschen, Entfernen, Entziehen, Sperren, Trennen, Widerrufen, Beenden, Einladen, Zurücksetzen, Aktualisieren, Senden an viele): **ja**, und zwar am Knopf, der die Sache **auslöst**. Der Bestätigungsknopf im Dialog bekommt keine, denn der Dialog erklärt die Folgen schon.
  3. Gesperrte Knöpfe (`aria-disabled`) mit Grund: Die Kurzhilfe zeigt **denselben Grundtext** (vorhandener Schlüssel, kein neuer Text) mit `mode="label"`, weil `aria-describedby` schon auf den sichtbaren Grund zeigt. In Etappe a gilt das nur auf den Seiten dieser Etappe.
  4. **Nein** bei selbsterklärenden Knöpfen (Weiter, Zurück, Abbrechen, Speichern, Später, Jetzt nicht, Schließen mit Text, Kopieren, Herunterladen, Hinzufügen, Umbenennen, Filter zurücksetzen), bei Menüeinträgen (`role="menuitem"`, der Grund steht dort schon im Eintrag) und bei Links.
  5. Die Kurzhilfe ist **nie die einzige Quelle** einer Folge, denn Touch hat kein Hover. Folgenreiche Knöpfe haben einen Bestätigungsdialog oder sichtbaren Text, Symbolknöpfe ein `aria-label`. Auf Touch gibt es bewusst keinen Langdruck.
- **Textleitfaden** (in `docs/architektur.md` §7, kurz):
  - ein Satz, höchstens 12 Wörter (Test: höchstens 14), mit Punkt am Ende;
  - sagt, was **danach** gilt, nicht den Knopftext noch einmal;
  - bei Folgen ein zweiter Halbsatz, ob und wie es rückgängig geht;
  - Du-Form, Vokabular Funktion, Zugang und Person (nie Rolle, Konto, Admin);
  - keine Fachwörter; de und en inhaltlich gleich, en nicht wörtlich übersetzt;
  - Platzhalter nur, wenn nötig.
- **Etappe a, gebaut in diesem Job**:
  - Symbolknöpfe mit `mode="label"`: `action-menu.tsx` (7 Stellen), `settings-menu.tsx` (Schließen), `desk-tiles.tsx` (Pfeile; `title=` entfällt, die Schlüssel `desk.tiles.up/down` werden gelöscht, falls sie sonst nicht mehr genutzt werden), `departments-wizard.tsx` (×), `group-rule-editor.tsx` (×).
  - Symbolknöpfe mit eigenem Text: `admin-modules.tsx` Aktualisieren (`title=` entfällt), `module-job-bar.tsx` und `module-role-hints.tsx` (Ausblenden).
  - Dazu die Tabelle „a“ unten: **13 Symbolknopf-Stellen mit Label und 18 Texte** (Zeilen „a“, einschließlich Aktualisieren und Ausblenden) und die gesperrten Knöpfe in `person-access.tsx`, `account-actions.tsx`, `account-roles.tsx`, `pages/roles.tsx`, `role-groups.tsx`, `my-helpers.tsx` und `department-lead-dialog.tsx`.

| Etappe/Stelle | Schlüssel `hint.…` | de | en |
|---|---|---|---|
| a admin-modules Aktualisieren | `modules.refresh` | Holt die Modulkataloge neu. Letzter Stand: {{time}} Uhr. | Fetches the module catalogues again. Last checked: {{time}}. |
| a job-bar/role-hints Ausblenden | `modules.dismiss` | Blendet nur die Meldung aus, am Modul ändert sich nichts. | Only hides this message; the module stays as it is. |
| a person-access Einladen | `accounts.invite` | Die Person richtet mit dem Link ihren Zugang ein, noch ohne Rechte. | The link lets the person set up an account, without rights yet. |
| a person-access Neuen Link | `accounts.newLink` | Der bisherige Einladungslink gilt dann nicht mehr. | The previous invitation link stops working. |
| a person-access Widerrufen | `accounts.revoke` | Der Einladungslink wird ungültig. Du kannst jederzeit neu einladen. | The invitation link stops working. You can invite again any time. |
| a account-actions Sperren | `accounts.lock` | Beendet alle Anmeldungen und nimmt die Funktionen. Entsperren gibt sie zurück. | Ends all sign-ins and takes the roles. Unlocking gives them back. |
| a account-actions Entsperren | `accounts.unlock` | Die Person kann sich wieder anmelden. Funktionen wählst du danach aus. | The person can sign in again. You choose the roles next. |
| a account-actions Löschen | `accounts.delete` | Endgültig, nicht rückgängig. Das Mitglied bleibt und kann neu eingeladen werden. | Final, cannot be undone. The member stays and can be invited again. |
| a account-roles Entziehen | `roles.unassign` | Die Person verliert diese Funktion. Du kannst sie jederzeit wieder vergeben. | The person loses this role. You can give it again any time. |
| a roles Löschen | `roles.delete` | Nimmt die Funktion allen Personen. Vorher siehst du, wen es trifft. | Takes the role from everyone. You see who is affected first. |
| a role-groups Trennen | `roles.unbindGroup` | Wer die Funktion nur über diese Gruppe hat, verliert sie sofort. | Anyone who has the role only through this group loses it at once. |
| a admin-group Trennen | `groups.releaseRole` | Die Gruppe gibt diese Funktion dann nicht mehr an ihre Mitglieder. | The group no longer gives this role to its members. |
| a department-lead Entziehen | `departments.revokeLead` | Die Person leitet die Abteilung dann nicht mehr. Neu ernennen geht jederzeit. | The person no longer leads the department. You can appoint again any time. |
| a my-helpers Helfer einladen | `helpers.invite` | Eine Person bekommt Zugang, um dir bei deinen Aufgaben zu helfen. | Gives someone access to help you with your tasks. |
| a my-helpers Widerrufen | `helpers.revokeInvite` | Die Einladung wird ungültig, bevor sie angenommen ist. | The invitation stops working before anyone accepts it. |
| a my-helpers Neuen Link senden | `helpers.newLink` | Schickt einen neuen Anmeldelink, falls der alte nicht mehr da ist. | Sends a new sign-in link in case the old one is gone. |
| a my-helpers Zugang zurücksetzen | `helpers.reset` | Meldet überall ab und löscht die Passkeys. Danach braucht es einen neuen Link. | Signs out everywhere and deletes the passkeys. A new link is needed then. |
| a my-helpers Zugang beenden | `helpers.remove` | Die Person hilft dir nicht mehr und sieht deine Freigaben nicht mehr. | The person stops helping you and no longer sees what you shared. |
| b member-edit Mitglied löschen … | `members.erase` | Für Löschanträge nach DSGVO. Vorher siehst du, was gelöscht wird. | For erasure requests under the GDPR. You see what goes first. |
| b member-edit Austritt erfassen | `members.leave` | Ab dem Datum laufen die Löschfristen. Zurücknehmen geht bis zum Vortag. | Deletion periods start on that date. You can undo it until the day before. |
| b member-edit Austritt zurücknehmen | `members.cancelLeave` | Die Person bleibt Mitglied, der eingetragene Austritt entfällt. | The person stays a member; the recorded leaving date goes. |
| b member-departments Beenden | `departments.endMembership` | Trägt den letzten Tag ein. Der Eintrag bleibt als Nachweis erhalten. | Records the last day. The entry stays as a record. |
| b member-departments Löschen | `departments.removeMembership` | Nur für Fehleinträge. Wer gegangen ist, bekommt „Beenden“. | Only for wrong entries. For someone who left, use “End”. |
| b member-groups/admin-group Entfernen | `groups.removeMember` | Das Mitglied verlässt die Gruppe und verliert Funktionen, die nur sie gibt. | The member leaves the group and loses roles only it gives. |
| b inbox-admin Papier-Einwilligung | `inbox.enterConsent` | Nur mit Unterschrift: Dokumente kommen dann ins Postfach statt per Post. | Only with a signature: documents then go to the inbox, not by post. |
| b inbox-admin Einwilligung widerrufen | `inbox.withdrawMember` | Das Mitglied bekommt wichtige Dokumente danach wieder per Post. | The member gets important documents by post again. |
| b inbox Widerrufen | `inbox.withdrawOwn` | Dokumente des Vereins kommen danach wieder per Post. | Club documents come by post again. |
| b security Passkey entfernen | `security.removePasskey` | Mit diesem Passkey kann sich danach niemand mehr anmelden. | Nobody can sign in with this passkey any more. |
| b security Authenticator entfernen | `security.removeTotp` | Codes aus der App gelten nicht mehr. Neu einrichten geht jederzeit. | Codes from the app stop working. You can set it up again any time. |
| b devices Abmelden | `security.signOutDevice` | Auf diesem Gerät musst du dich danach neu anmelden. | You have to sign in again on that device. |
| b devices/Konto Überall abmelden | `security.signOutEverywhere` | Beendet deine Anmeldung auf allen Geräten, auch auf diesem. | Ends your sign-in on every device, this one included. |
| b mcp Trennen | `security.disconnectAi` | Die KI-Anwendung verliert sofort den Zugang. Neu verbinden geht jederzeit. | The AI app loses access at once. You can connect it again any time. |
| b push Abmelden | `notifications.signOff` | Dieses Gerät bekommt danach keine Benachrichtigungen mehr. | This device gets no more notifications. |
| b data-export Jetzt löschen | `dataExport.delete` | Löscht die ZIP-Datei sofort statt nach 24 Stunden. | Deletes the ZIP file now instead of after 24 hours. |
| b calendar Neu erzeugen | `calendar.renewFeed` | Der bisherige Abo-Link hört sofort auf zu funktionieren. | The previous subscription link stops working at once. |
| b calendar Abo beenden | `calendar.stopFeed` | Deine Kalender-App bekommt danach keine Vereinstermine mehr. | Your calendar app gets no more club events. |
| b calendar Termin löschen | `calendar.deleteEvent` | Der Termin verschwindet für alle, die ihn sehen konnten. | The event disappears for everyone who could see it. |
| b broadcast Senden | `broadcast.send` | Du prüfst Empfänger und Text noch einmal, dann geht die Mail raus. | You check recipients and text once more, then the mail goes out. |
| c module-card Entfernen | `modules.remove` | Nimmt das Modul vom Server. Ob die Daten bleiben, wählst du danach. | Takes the module off the server. You choose next whether data stays. |
| c module-card Aktualisieren | `modules.update` | Vorher wird gesichert. Eine Woche lang kannst du zurücksetzen. | A backup comes first. You can go back for one week. |
| c module-rollback Zurücksetzen | `modules.rollback` | Das Modul läuft danach wieder in der vorigen Version. | The module runs the previous version again. |
| c module-rollback Update zurücknehmen | `modules.takeBack` | Bricht das unfertige Update ab, die alte Version läuft wieder. | Cancels the unfinished update; the old version runs again. |
| c publishers Abo beenden | `modules.endPublisher` | Keine neuen Module und Updates mehr von hier. Installierte laufen weiter. | No new modules or updates from here. Installed ones keep running. |
| c transport Kern aktualisieren | `transport.coreUpdate` | Erst Backup, dann einige Minuten Pause. Bei Fehlern geht es zurück. | Backup first, then a few minutes offline. On errors it goes back. |
| c transport Transport starten | `transport.start` | Sichert alle Module und spielt die Updates nacheinander ein. | Backs up all modules and installs the updates one by one. |
| c terminal Beenden | `terminal.stop` | Schließt die Sitzung auf dem Server, laufende Befehle brechen ab. | Closes the session on the server; running commands stop. |
| c mail Einrichtung entfernen | `mail.remove` | VereinOS verschickt dann keine E-Mails mehr, bis du neu einrichtest. | VereinOS sends no more e-mail until you set it up again. |
| c ai Einrichtung entfernen | `ai.remove` | Die KI-Hilfen sind dann aus, bis du sie neu einrichtest. | The AI helpers are off until you set them up again. |
| c ai Schlüssel entfernen | `ai.removeKey` | VereinOS vergisst den Schlüssel. Beim Anbieter bleibt er gültig. | VereinOS forgets the key. It stays valid at the provider. |

Bilanz: 567 `<Button>`/`<button>` in `web/app` (ohne Tests). Davon bekommen 13 Symbolknopf-Stellen und 49 Texte eine Kurzhilfe (a: 18, b: 20, c: 11), dazu die gesperrten Knöpfe der jeweiligen Seiten. Vor dem Einbau prüft der Job jeden Text gegen das Verhalten im Code. Weicht er ab, gilt der Code, und der Text wird angepasst.

## Nicht im Umfang
Etappen b und c, Modul-Oberflächen (`web/finanzen`, `web/imkerei`, `web/beitraege`, `web/spenden`, `web/chat`) und `web/topbar`. Kein Kern- oder Modulcode, keine Migration, keine gespeicherte Einstellung, keine neue Abhängigkeit (keine Floating-UI).

## Akzeptanzkriterien
1. `web/ui/src/components/tooltip.test.tsx`:
   - Fokus über die Tastatur öffnet sofort, Maus-Hover nach 400 ms (Fake-Timer), `pointerType: 'touch'` öffnet nie.
   - Esc schließt, der Fokus bleibt auf dem Knopf, und ein umgebender `keydown`-Handler (Dialog) bekommt das erste Esc nicht.
   - `description` hängt die ID an ein vorhandenes `aria-describedby` an. `label` setzt `aria-hidden` und keinen Verweis.
   - Die Kurzhilfe bleibt offen, solange die Maus auf ihr liegt. Klick auf den Knopf und Blur schließen sie. Es ist nur eine Kurzhilfe zugleich offen.
2. Tests in `web/app`:
   - `hint.test.ts`: Jeder `hint.*`-Text in de und en hat höchstens 14 Wörter, endet auf „.“ und enthält dieselben Platzhalter.
   - `vocabulary.test.ts` erfasst `hint.*` ohne Ausnahme.
   - Neuer `no-title-tooltip.test.ts` (wie `no-fixed-colors.test.ts`): kein `title=` an `Button` oder `button`.
3. Ein Seitentest (z. B. `person-access.test.tsx`) prüft, dass „Sperren“ über `aria-describedby` die Beschreibung `hint.accounts.lock` hat. Ein gesperrter Knopf auf `roles.tsx` zeigt seinen Grund als Kurzhilfe.
4. Neuer E2E-Ablauf `web/e2e/flows/core/kurzhilfe.spec.ts`, liest nur und braucht höchstens 30 s:
   - Auf der Gruppenseite zeigt Hover über ⋮ „Weitere Aktionen zu Gruppen“ als `role=tooltip`.
   - Auf einer Personenseite mit Zugang bringt Tab zu „Sperren“ die Kurzhilfe, `toHaveAccessibleDescription` ist erfüllt. Esc verbirgt sie, und „Sperren“ bleibt fokussiert.
   - Im Dialog „Schreibtisch anpassen“ schließt das erste Esc nur die Kurzhilfe eines Pfeils, das zweite den Dialog.
   - Bei 360 px liegt die Kurzhilfe ganz im Viewport. `vos.check` macht je einen Prüfschritt hell und dunkel.
5. `./scripts/browsercheck --core` ist grün: axe ohne neue Befunde, keine CSP- oder Konsolenfehler, Zeitbudget von 20 min eingehalten.
6. `./scripts/check` ist grün (i18ncheck de/en, `no-fixed-colors`, `focus-ring`).

## Sicherheit & Datenschutz
Nur Darstellung. Keine Daten, keine Endpunkte, keine Rechte. Platzhalter in Kurzhilfen enthalten keine personenbezogenen Daten: Namen stehen schon im `aria-label`. Die Kurzhilfe ersetzt keine Bestätigung, Folgen erklärt weiter der Dialog.

## Bedienung
Kein Assistent. Hover und Tastaturfokus zeigen die Kurzhilfe, Esc schließt sie. Sie nimmt nie den Fokus und verdeckt keinen Text dauerhaft, die Maus kann hinüberfahren. Alle Texte über i18n (`hint.*`, de und en).

## Vorbild
- Material 3 „Plain tooltip“: Farben `inverse-surface`, kurzer Text, keine Aktionen darin.
- WAI-ARIA APG Tooltip Pattern: `aria-describedby`, Esc, Fokus bleibt am Knopf.
- WCAG 1.4.13 „Content on Hover or Focus“.

## Später
- Etappe b: Mitglieder, Abteilungen, Gruppen, Postfach, eigene Sicherheit, Kalender, Rundmail (20 Texte oben). Danach Etappe c: Module, Transport, Terminal, E-Mail, KI (11 Texte oben). Beide mit den gesperrten Knöpfen ihrer Seiten.
- Modul-Oberflächen und `web/topbar` (Profilknopf, Glocke) mit derselben Komponente aus `web/ui`.
