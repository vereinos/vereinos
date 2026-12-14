## Runde 1
Status: FERTIG
Commits: cf435c8aa web: tooltips on buttons, stage c (modules, transport, terminal, mail, AI) · a00f132cf e2e: find blocked reasons by their element, not by text

Geändert:
- `web/app/src/locales/de.json`, `en.json`: 11 neue Kurzhilfen unter `hint.*` (`modules`, `transport`, `terminal`, `mail`, `ai`). Dazu kommt ein sichtbarer Hinweis `ai.apiKeyRemoveHint`. Jeder Text ist gegen den Code geprüft, siehe Texttabelle.
- `web/app/src/components/hint.tsx`:
  - `HintName` um die 11 Namen erweitert.
  - `BlockedHint` rendert jetzt immer `Tooltip` (bei fehlendem Grund mit leerem Text, dann gibt `Tooltip` nur den Knopf zurück). Vorher wechselte das Element zwischen Knopf und `Tooltip`. Dadurch baute React den Knopf neu auf, wenn ein Grund kam oder ging, und er verlor den Fokus. Aufgefallen ist das an drei Tests mit dem Häkchen für Anschriften, die einen veralteten Knopf in der Hand hielten. Neuer Test `blocked-hint.test.tsx`.
- `web/ui/src/components/tooltip.tsx`: Der Esc-Listener prüft `isOpen` (Ref) statt nur `open` (State). Zwischen Blur und dem nächsten Render hing der Listener noch und schluckte ein Esc. Im Terminal kam dann das Esc nach dem Verlassen von „Beenden“ nicht in der Shell an (Test `admin-terminal` „Esc und dann Tab“). Neuer Unit-Test in `tooltip.test.tsx`, ohne den Fix rot.
- Knöpfe mit Kurzhilfe (Regel 2):
  - `module-detail.tsx`: Entfernen
  - `module-card.tsx`: „Zum Update“ (Karte und Modulseite)
  - `module-rollback.tsx`: „Auf … zurücksetzen“ und „Update zurücknehmen“. Das ist derselbe Knopf, der Text richtet sich nach Art und Daten.
  - `module-publishers.tsx`: Abo beenden
  - `transport-core-update.tsx`: Kern aktualisieren
  - `admin-transport.tsx`: Transport starten
  - `admin-terminal.tsx`: Beenden
  - `admin-mail.tsx` und `admin-ai.tsx`: jeweils Einrichtung entfernen
- Gesperrte Knöpfe mit Grund (Regel 3, vorhandener Text als Label):
  - `module-detail.tsx`: Sichern, Starten, Anhalten und Entfernen (`modules.locked.*`)
  - `module-card.tsx`: „Zum Update“ und „Einrichten“ (Häkchen für Anschriften)
  - `module-updates.tsx`: Ansehen
  - `module-catalog.tsx`: Hinzufügen (`modules.catalog.locked`)
  - `module-install-wizard.tsx`: Weiter und Hinzufügen
  - `module-update-dialog.tsx`: Aktualisieren (Häkchen)
  - `module-rollback.tsx`: Zurücksetzen bei laufendem Vorgang
  - `admin-transport.tsx`: „Transport starten“, solange die Vereinsstruktur nicht bestätigt ist. Dafür bekam der sichtbare Grund `transport.structure.confirmFirst` eine ID, und der Knopf verweist jetzt per `aria-describedby` darauf. Vorher stand der Grund nur daneben.
- `admin-ai.tsx`, „Schlüssel entfernen“: Das ist ein **Kästchen**, kein Knopf (Wirkung erst beim Speichern). `Tooltip` umschließt Knöpfe. Am Kästchen fiele die Kurzhilfe beim Darüberfahren über den Beschriftungstext aus und fehlte auf Touch ganz. Deshalb steht der Satz sichtbar darunter (`ai.apiKeyRemoveHint`, per `aria-describedby`). Die Regel dazu steht in `docs/architektur.md` §7, Regel 4.
- Tests:
  - Seitentests prüfen die Beschreibung über `aria-describedby` bzw. die Label-Kurzhilfe des Grunds in `admin-modules-manage`, `admin-modules-rollback` (drei Varianten plus gesperrt), `admin-modules-update`, `admin-modules-publishers`, `admin-transport`, `admin-transport-core`, `admin-terminal`, `admin-mail` und `admin-ai`.
  - Neu sind `blocked-hint.test.tsx` und ein Tooltip-Test.
  - `hint.test.ts` und `vocabulary.test.ts` erfassen die neuen Texte ohne Änderung.
- `web/e2e/flows/core/kurzhilfe.spec.ts`, Abschnitt Etappe c, nur lesend: Die Modulseite „Vereinskasse“ wird per `page.route` gespielt wie in `module-aktionen.spec.ts`, deren Backup auf die Wiederherstellung wartet (`restore_pending`). Hover über das gesperrte „Starten“ zeigt den Grund im Viewport. Tab zu „Entfernen“ öffnet die Kurzhilfe, `toHaveAccessibleDescription(hint.modules.remove)` ist erfüllt, Esc schließt sie, und der Fokus bleibt. Laufzeit je Projekt 7–17 s.
- `docs/architektur.md` §7, Regel 4: Kästchen und Eingabefelder bekommen keine Kurzhilfe, ihre Wirkung steht sichtbar darunter.

Texttabelle (Spec → eingebaut; Wörter de/en):

| Schlüssel | Spec (de) | eingebaut de / en | Abweichung, Beleg im Code |
|---|---|---|---|
| modules.remove | Nimmt das Modul vom Server. Ob die Daten bleiben, wählst du danach. | Nimmt das Modul vom Server. Ob seine Daten bleiben, wählst du danach. (12) / Takes the module off the server. Then you choose if data stays. (12) | stimmt mit `RemoveModuleDialog` überein (Daten behalten oder löschen). Der Knopf steht auf der Modulseite, auf der Karte ist Entfernen ein Menüeintrag (Regel 4). |
| modules.update | Vorher wird gesichert. Eine Woche lang kannst du zurücksetzen. | Vorher siehst du die Änderungen. Eine Woche lang kannst du zurücksetzen. (11) / You see the changes first. You can go back for one week. (12) | „Zum Update“ öffnet erst den Dialog „Was sich ändert“. Gesichert wird nur bei eigenen Daten (`modules.update.restart`), und ohne Schlüssel bricht das Update ab. Die Woche stimmt (`rollbackWindow = 7 * 24h`). |
| modules.rollback | Das Modul läuft danach wieder in der vorigen Version. | Die vorige Version läuft wieder. Änderungen seit dem Update gehen verloren. (11) / … Changes since the update are lost. (11) | Die Folge fehlte. `rollbackModule` setzt die Daten auf den Stand bei Updatebeginn zurück, der Dialog warnt rot (`dialog.loss`). |
| modules.rollbackNoData (neu) | – | Die vorige Version läuft wieder. Das Modul hat keine Daten zu verlieren. (12) / … The module has no data to lose. (12) | Ohne eigene Datenbank geht nichts verloren (`dialog.noData`). Ein Text mit Verlust wäre dort falsch. |
| modules.takeBack | Bricht das unfertige Update ab, die alte Version läuft wieder. | Die vorige Version läuft wieder, wie vor dem Update. (9) / The previous version runs again, just as before the update. (10) | Falsch in der Spec: Ein laufendes Update wird nicht abgebrochen. Laut `rollback.maybeRunning` geht das Zurücknehmen erst, wenn es fertig ist. `rollbackUpdate` stellt Dateien und Daten von vor dem Update wieder her (`dialog.dataBack`). |
| modules.endPublisher | Keine neuen Module und Updates mehr von hier. Installierte laufen weiter. | Keine neuen Module und Updates mehr. Installierte laufen weiter, neu abonnieren geht. (12) / … Installed ones keep running; you can resubscribe. (12) | Rückweg ergänzt: Der Supervisor löscht den Anbieter samt Katalog (`publishersHandler.remove`), ein neues Abo geht über den Assistenten. „von hier“ entfällt, weil der Knopf in der Zeile des Anbieters steht. |
| transport.coreUpdate | Erst Backup, dann einige Minuten Pause. Bei Fehlern geht es zurück. | VereinOS pausiert einige Minuten. Bei Fehlern kommt die alte Version zurück. (11) / VereinOS pauses for a few minutes. On errors, the old version returns. (12) | Das Backup ist nicht sicher. Ohne Schlüssel läuft das Update ohne Backup (`core.noBackup`), der automatische Rückweg bleibt (`core.rollback`). |
| transport.start | Sichert alle Module und spielt die Updates nacheinander ein. | Wendet den Plan an, Module werden vorher gesichert. Zurücksetzen geht je Modul. (12) / Applies the plan after backing up modules. Each module can go back. (12) | Ein Transport kann auch nur Funktionen oder Schritte der Vereinsstruktur enthalten (`release.rolesAtOnce`, `confirmDetailStructureOnly`). „Updates einspielen“ galt also nicht immer. Der Rückweg je Modul ergänzt (Vorige Version, eine Woche). |
| terminal.stop | Schließt die Sitzung auf dem Server, laufende Befehle brechen ab. | Das Terminal endet, laufende Befehle brechen ab. Neu verbinden geht jederzeit. (11) / The terminal ends and running commands stop. You can reconnect any time. (12) | stimmt: `ws.close(1000)` → `session.finish` schließt pty und löscht den Terminal-Container. „Sitzung auf dem Server“ ist ein Fachbegriff. Den Rückweg gibt „Neu verbinden“. |
| mail.remove | VereinOS verschickt dann keine E-Mails mehr, bis du neu einrichtest. | VereinOS sendet keine E-Mails mehr, bis du das Postfach neu einrichtest. (11) / VereinOS sends no more e-mail until you set up the mailbox again. (12) | stimmt (`mail.Delete`, `removeText`). „Postfach“ wie in der Einleitung der Seite. |
| ai.remove | Die KI-Hilfen sind dann aus, bis du sie neu einrichtest. | Die KI ist danach aus, bis du sie neu einrichtest. (10) / The AI is off until you set it up again. (9) | „KI-Hilfen“ gibt es sonst nirgends. Die Seite sagt „Die KI ist aus“ (`ai.removed`, `ai.empty`). |
| ai.removeKey → `ai.apiKeyRemoveHint` | VereinOS vergisst den Schlüssel. Beim Anbieter bleibt er gültig. | Beim Speichern vergisst VereinOS den Schlüssel. Beim Anbieter bleibt er gültig. (12) / On saving, VereinOS forgets the key. It stays valid at the provider. (12) | Sichtbarer Hinweis statt Kurzhilfe (Kästchen, siehe oben). „Beim Speichern“ ergänzt: Das Häkchen wirkt erst mit „Speichern“ (`apiKey = [geschwärzt] ? null : …`). |

Vokabular: Es kommt kein „Rolle“, „Konto“ oder „Admin“ vor (Test `vocabulary` grün), und im Englischen nie „account“. Fachwörter stehen nur dort, wo Knopf oder Seite sie schon tragen: Modul, Update, Terminal, Plan, KI.

Prüfungen:
- `./scripts/check`: grün, unter anderem App 3452 Tests, UI 120, typecheck, i18ncheck und e2e-Unit.
- `./scripts/browsercheck --core --flow kurzhilfe`: grün in allen vier Projekten, 53 s, axe ohne Befund, 1 Hinweis „ungeprüft“ (color-contrast/elmPartiallyObscuring wie bisher), Bericht `.cache/browsercheck/20261210T142218Z`.
- Berührte Abläufe einzeln: `module-aktionen` (lief zeitgleich mit einem fremden Browsercheck, trotzdem grün), `terminal` und `modul-rueckbau` 4/4 grün. `transport` war zuerst 4/4 rot, weil `getByText(confirmFirst)` auch die versteckte Kurzhilfe fand (strict mode). `modul-anschrift` hatte dasselbe Muster mit `addressConsentNeeded`. Beide suchen jetzt das Element des Grunds (`[data-transport-confirm-first]`, `[data-address-consent-waiting]`), und `transport` prüft zusätzlich `toHaveAccessibleDescription` am gesperrten Knopf (a00f132cf). Danach 4/4 grün.
- `./scripts/browsercheck --core` voll: 202/204 grün, 693 s (unter 20 min), keine CSP- oder Konsolenfehler, axe ohne Befund (104 Hinweise „ungeprüft“ wie bisher). Bericht `.cache/browsercheck/20261210T145249Z`.
  - Rot war nur `backup` „Backup: Stand“ in mobile-hell und mobile-dunkel: `[data-desktop-only]` erwartet 0, gefunden 1 (`admin-backup.tsx`, `useDesktopOnly('backup')`). Die Seite Backup ändert dieser Job nicht.
  - Wiederholung auf dem Branch: dasselbe Bild.
  - Gegenprobe auf der Basis `f562fe99d` (main beim Start des Jobs, im selben Worktree ausgecheckt, danach zurück): ebenfalls 2/4 rot mit demselben Fehler, Bericht `.cache/browsercheck/20261210T150612Z`. Der Fehler kommt also schon von main (Wiederherstellung aus dem Browser) und ist ein Kandidat für einen eigenen Fix. Der bekannte rote `person-einrichten`-Lauf trat diesmal nicht auf.

Review-Punkte: – (Runde 1)

Hinweise für Reviewer:
- Bewusst ohne Kurzhilfe:
  - „Update zurücknehmen“ auf der **Karte** öffnet nur die Modulseite bei „Vorige Version“. Die Kurzhilfe sitzt dort am Knopf, der es auslöst (Regel 2).
  - Entfernen und Aktualisieren im Kartenmenü sind Menüeinträge (Regel 4).
  - „Alle Module sichern“ (`backup-all-modules.tsx`) liegt auf der Seite Backup, die der parallele Job Backup-Restore ändert. Den gesperrten Knopf dort habe ich nicht angefasst, um Konflikte zu vermeiden.
  - „Bestätigen“ im Terminal-Dialog und „Entfernen“ im Entfernen-Dialog haben keinen sichtbaren Grund, auf den sie verweisen.
- Terminal: Liegt die Maus auf „Beenden“, ist dessen Kurzhilfe offen. Ein Esc im Terminal schließt dann zuerst die Kurzhilfe und erreicht die Shell nicht. So verhält sich die Komponente überall (WCAG 1.4.13, erstes Esc schließt die Kurzhilfe). Per Tastatur ist das kein Problem, denn der Fokus verlässt den Knopf (Blur schließt die Kurzhilfe, siehe Fix oben).
- `BlockedHint` und `Tooltip` sind gemeinsame Komponenten. Beide Änderungen sind klein und durch Tests belegt (je ohne Fix rot). Das Verhalten der Etappen a und b bleibt gleich, und ihre Tests sind grün.
- Einrücken: Die umschlossenen Knöpfe sind um zwei Leerzeichen eingerückt, deshalb wirkt der Diff in `module-detail.tsx` größer. Inhaltlich sind sie unverändert.

Status: FERTIG
