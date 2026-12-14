# Gastkonten Job 5: Imkerei auf den Helfer-Vertrag umstellen

## Ziel
Eine Halterin kann einen Stand heute nur an Personen aus dem Mitgliederverzeichnis freigeben; ihr Ehemann oder ein befreundeter Nicht-Imker fehlt. Danach zeigt „Helfer hinzufügen“ zuerst ihre eigenen Helfer aus *Konto → Meine Helfer* (Mitglieder und Gäste), Freigaben an diese Helfer überleben den Abgleich, und ein Konto, das nur das neue Gast-Recht `imkerei.helfen` hat, sieht ausschließlich die Stände, die ihm freigegeben sind.

## Umfang
**Manifest** (`modules/imkerei/module.json`): Version **2026.11.8** (Festlegung Orchestrator, gleich wie rollen-seite-44ff; Merge-Konflikt trivial). `permissions` = `["core.members.read", "core.helpers.read"]`. Neues Recht `imkerei.helfen` in `provides.rights`, `provides.guest_rights: ["imkerei.helfen"]`, `right_names` de „An freigegebenen Ständen mitarbeiten“ / en „Help at shared apiaries“. `right_requires`: kein Eintrag für `imkerei.helfen` (steht für sich); liegt `right_requires` aus rollen-seite-44ff beim Bau schon auf main, bleibt es unverändert. Keine neue `role_hints`. Eintrag `imkerei` aus `packaging/module-images.json` entfernen (Pin bis zum nächsten Release). `internal/api/mcptool_test.go` auf die neue Version.

**Verzeichnis** (`internal/directory`): Der Client holt neben `/api/v1/module/members` auch `GET /api/v1/module/helpers` (`vos-helpers.v1`, eigener ETag, gleiche Zeitlimits/Body-Grenze). Ein `Snapshot` enthält beide; er ist nur frisch, wenn **beide** Abrufe gelungen sind (sonst `ErrUnavailable`, fail-closed wie heute; Annahme: Kern liefert beide oder keins). Neu am Snapshot: `Helpers(host)` (Paare mit diesem Host, je `sub` einmal, nach Name sortiert), `Allowed(host, sub)` = `sub` im Mitgliederverzeichnis **oder** Paar `(host, sub)`; `Name(sub)` sucht zuerst in Mitgliedern, dann in Helfern. `Find` wird `FindFor(host, sub)` (erzwungener Neuabruf wie bisher höchstens alle 30 s). Antwort optional mit `vosconform.ValidateHelpers` im Test prüfen.

**Abgleich** (`store.Reconcile`, `api.ReconcileShares`): `present` wird `func(owner, sub string) bool` = `Allowed(owner, sub)`; eine Freigabe zählt, wenn Mitglied oder Helfer-Paar mit der Halterin des Stands. Fristen unverändert (30 Tage `missing_since`). Für Verfasser (`unlinkMissingAuthors`) gilt `sub` als vorhanden, wenn es in einem der beiden Verzeichnisse steht.

**API:**
- `GET /api/directory` (Recht weiter `schreiben`): `{"helpers":[{"userId","name","guest"}],"members":[{"userId","name"}]}`; `helpers` = Paare mit Aufrufer als Host; `members` ohne Aufrufer und ohne die schon in `helpers` stehenden `sub`.
- `POST /api/apiaries/{id}/members`: erlaubt, wenn `Allowed(Halter-sub, userId)`; Gast eines anderen Gastgebers oder unbekannt → `400` (eine Meldung für beide Fälle, verrät nichts über fremde Paare).
- **Recht `imkerei.helfen`:** `store.Actor` bekommt `SharesOnly bool` (Nullwert = heutiges Verhalten); `accessCTE` lässt dann die `OWNER`-Zeile weg. Zentral in `apiWith`: hat das Konto das Methoden-Recht (`lesen` für GET/HEAD, `schreiben` sonst), gilt alles wie heute; sonst nur mit `imkerei.helfen` **und** nur auf freigegebenen Routen, dann mit `SharesOnly`. Was am Stand geht, bestimmt die Rolle `EDITOR`/`VIEWER` im Store. Freigegebene Routen: `GET /api/apiaries`, `GET /api/apiaries/{id}`, alles unter `/api/hives`, `/api/inspections`, `/api/actions`, `/api/harvests`, `/api/batch-inspections`, `/api/quick-checks`, `GET /api/today/round/{apiaryId}`, `GET /api/frame-sizes`, `GET /api/veterinary-medicines`, `GET /api/apiaries/{id}/members`, `DELETE …/members/me`, `GET /api/apiaries/{id}/treatment-lots`, `GET /api/users/feed-types` und `GET /api/treatment-products` **nur mit** `apiaryId`. Alles andere (Stand anlegen/ändern/löschen, Freigaben verwalten, Lager, eigene Futtersorten/Mittel, Bestandsbuch, Betriebsdaten, Ortssuche, Verzeichnis) → `403`. `GET /api/me` liefert die Rechte wie bisher.
- ID-Token mit `vos_guest: true` und `vos_rights: ["imkerei.helfen"]` wird angenommen (Claim ignoriert, keine Sonderbehandlung); falls `vosauthtest` keine Zusatz-Claims kann, additiv ergänzen.

**Oberfläche** (`web/imkerei`): `RIGHT_HELP` in `types`; Dialog „Helfer hinzufügen“ (`components/apiary-sharing.tsx`) mit zwei Abschnitten „Meine Helfer“ (Kennzeichen „Gast“ bei `guest`) und „Weitere Mitglieder“, gemeinsame Suche und Radiogruppe; ohne eigene Helfer Hinweis „Du hast noch keine Helfer. Unter Konto → Meine Helfer lädst du Helfer ein, auch ohne Mitgliedschaft.“ mit Link auf `<coreUrl>/konto/helfer`. Minimal für `helfen`-only: Navigation zeigt „Stände“ (und Start leitet dorthin), `lib/permissions.ts` und die Sende-Bedingungen in `lib/sync.ts`/`lib/offline.ts` werten `RIGHT_HELP` an freigegebenen Ständen wie `RIGHT_WRITE` (Rolle entscheidet). Texte de+en (andere Sprachen nach bestehender i18ncheck-Regel).

**vos-testcore:** `GET /api/v1/module/helpers` hinter Client-Secret mit ETag: Anna ist Host von Bernd (Mitglied, `guest:false`) und neuem Gast „Tom Gartenfreund“ (`guest:true`); Clara ist Host eines Gasts „Gina Gast“ (fremdes Paar). Test in `testcore_test.go`, Antwort gegen `vosconform.ValidateHelpers`.

**Doku:** `modules/imkerei/README.md` (Verzeichnis, Freigaben, Rechtetabelle, `imkerei.helfen`), `/vos/records` (Empfänger/Datenarten: Helferverzeichnis, Namen nur im Speicher), `docs/datenschutz/imkerei.md`.

## Nicht im Umfang
Gast-Anmeldung, OIDC-Codes für Gäste und `topbar`-Menü (Job 4b). Eigene Gast-Startseite, Handy-Optimierung und Offline-Schnappschüsse speziell für Gäste. Neue Rollenvorschläge. Änderungen am Kern außer `vos-testcore`.

## Akzeptanzkriterien
1. `vos module validate modules/*/module.json` und `vosconform.CheckGuestRights` grün; Manifest hat Version 2026.11.8, `core.helpers.read`, `guest_rights: ["imkerei.helfen"]`, `right_names` de/en; `packaging/module-images.json` ohne `imkerei`.
2. Tabellentest `directory`: Snapshot nur frisch, wenn beide Abrufe `200`/`304`; Fehler am Helfer-Abruf (401, 403, 5xx, Timeout, kaputtes JSON) → `ErrUnavailable`; `Allowed`, `Helpers(host)` (dedupliziert, ohne fremde Paare), `Name` für Gast-`sub`.
3. Store-Test Abgleich: Freigabe an Gast G bei Halterin A bleibt bei Paar `(A,G)`, bekommt `missing_since` ohne Paar, auch wenn Paar `(C,G)` existiert; Freigabe an Mitglied bleibt ohne Paar.
4. API-Test `POST …/members`: eigener Gast `201`; Gast eines anderen Hosts `400`; Mitglied `201`; Verzeichnis nicht frisch `503`.
5. API-Test `GET /api/directory`: Abschnitte wie oben, kein `sub` doppelt, Aufrufer fehlt, fremde Paare fehlen.
6. API-Test Konto mit nur `imkerei.helfen`: Liste enthält nur freigegebene Stände (eigener Stand desselben `sub` fehlt, `GET` darauf `404`); `VIEWER` kann lesen, nicht schreiben (`403`); `EDITOR` legt Durchsicht an; `POST /api/apiaries`, Lager, Bestandsbuch, `GET /api/users/feed-types` ohne `apiaryId`, `/api/directory` → `403`. Konto mit `lesen`+`helfen` ohne `schreiben` kann eigenen Stand nicht ändern.
7. Session-Test: ID-Token mit `vos_guest:true`, `vos_rights:["imkerei.helfen"]` ergibt Sitzung mit genau diesem Recht.
8. vitest: Dialog zeigt „Meine Helfer“ mit Kennzeichen „Gast“ und „Weitere Mitglieder“; ohne Helfer den Hinweis mit Link auf `/konto/helfer`; `helfen`-only sieht Navigation „Stände“ und Schreibknöpfe nur bei `EDITOR`.
9. `./scripts/browsercheck --flow imkerei/freigaben` grün mit erweitertem Ablauf (Tom als Gast wählbar, Gina nicht sichtbar); `./scripts/check` grün.

## Sicherheit & Datenschutz
Freigaben nur im eigenen Paar (Vertragsregel `sdk/kern-erreichen.md`); kein Hinweis, dass ein Gast weitere Gastgeber hat. `helfen` wirkt nur über Freigaben (zentral in `apiWith`, Allowlist statt Blocklist). Helfer-Namen und Paare nur im Arbeitsspeicher, nie in DB, IndexedDB oder Logs (Logs: Status und Anzahl). Fail-closed bei veraltetem Verzeichnis. Löschfristen unverändert; `/vos/erase`/`/vos/export` decken Gast-`sub` wie jedes andere ab.

## Bedienung
Kein Assistent, nur Dialog („Abbrechen“ wie bisher). Alle Texte über i18n, Material-3-Tokens, 360 px zuerst.

## Vorbild
Stockkarte `sharing-tab.tsx` (wie bisher); Abschnittsliste „eigene Kontakte zuerst“ wie Teilen-Dialoge (Nextcloud).

## Später
Job 5b: Gast-Erlebnis in der Imkerei (Startseite freigegebene Stände, Handy zuerst, Offline-Schnappschüsse und Warteschlange für Gäste geprüft, Browserprüfung mit Gast-Sitzung nach Job 4b). Rollenvorschlag „Imkerei-Helfer“ für Mitglieder.
