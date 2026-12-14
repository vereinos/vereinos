# Security-Review Runde 1
## Befunde
Keine.

## Ohne Befund geprüft
- Zugriff Detailseite: `web/app/src/app.tsx:241` hängt `/verwaltung/module/:id` in denselben `RequireRight anyOf={[RIGHT_SYSTEM_READ, RIGHT_MODULES_MANAGE]}`-Block wie die Modulseite. Die Route-ID wird nur gegen die geladene `getModules`-Liste verglichen (`admin-modules.tsx:596`), daraus folgt kein API-Aufruf mit der ID. Unbekannte ID führt zu „Modul nicht gefunden“. Für den i18n-Schlüssel wird `[a-z0-9-]+` geprüft (`module-card.tsx:53`). Kein IDOR, keine Injection.
- Pflege und Menü: Ändernde Knöpfe (`ModuleCare`, Kartenmenü `menuFor`, `onUpdate`, `onSetUp`) gibt es nur bei `canAct` (`RIGHT_MODULES_MANAGE` und Modulverwaltung ok und kein Handy) und nur für `managed`. Ohne diese Bedingungen bleibt nur „Details“. Alle Aktionen (install, start, stop, backup, update, remove, applyRoleHints) laufen weiter über `withReauth`. Die Server-APIs prüfen selbst (unverändert, kein Go-Diff).
- Katalog und Jobs werden nur bei `canManage` geladen (`admin-modules.tsx:188`, `:206`). Ein Konto mit nur `core.system.read` sieht im Reiter „Hinzufügen“ den Satz „keine Berechtigung“ statt Katalogdaten.
- Hinzufügen (`module-catalog.tsx` `InstallDialog`): Fremdanbieter-Warnung (`ThirdPartyWarning`), Herausgeber, Rechte, Anschriften-Häkchen (`install()` bricht bei `waiting` ab, `addressConsent` nur mit `askAddress`), Gäste, Kasse und Rollenvorschläge sind gegenüber dem entfernten `AddModuleDialog` gleichwertig. `inFlight` verhindert Doppelklicks. Bei `catalog_differs` wird neu geladen, ein entfallener Eintrag hat keinen Knopf mehr. Die Zustimmung wird beim Wechsel des Moduls zurückgesetzt.
- „Alle Module sichern“ (`admin-backup.tsx:147`, `backup-all-modules.tsx`) erscheint nur mit `grantsHave(grants, RIGHT_MODULES_MANAGE)`. Der Ablauf ist Rückfrage, dann `withReauth(backupAllModules)`. Gesperrt ist es am Handy, bei laufendem Auftrag und bei nicht erreichbarer Modulverwaltung. Der Menüeintrag auf der Modulseite navigiert nur (nur `mayManage`).
- Technische Angaben und `ServerDetails` sind nur statische Locale-Texte (Befehle/Pfade, die vorher schon für dasselbe Publikum sichtbar waren). Es gibt keine Schlüssel, Tokens oder Interna aus Serverantworten. Speicher und Rechenzeit sieht derselbe Personenkreis wie bisher.
- Rendering: `name` und `summary` gehen nur als Text hinein, kein `dangerouslySetInnerHTML` in den neuen Bauteilen. Die Navigation läuft über `encodeURIComponent` (`moduleDetailPath`). Es gibt keine neuen Abhängigkeiten und keine CSP-Änderung.
- DSGVO: Es kommen keine personenbezogenen Daten und keine Logs dazu.
- Tests: `vitest` für admin-modules*, admin-backup und modules-plain-words liefen grün (10 Dateien, 285 Tests).

Urteil: OK
