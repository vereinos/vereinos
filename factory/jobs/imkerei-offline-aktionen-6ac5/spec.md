# Imkerei W2: Aktionen und Ernte-Entwurf ohne Netz

## Ziel
Wer am Stand ohne Netz füttert, behandelt oder eine andere Aktion ohne Durchsicht festhält, kann das heute nicht speichern (`hive-actions.tsx`, `action-form.tsx`: „Behandlungen nur mit Netz“). Dasselbe gilt für den Ernte-Entwurf. Danach landen beide in der vorhandenen Warteschlange (Kontobindung, 14 Tage). Der Server nimmt sie über eine Kennung aus dem Browser genau einmal an und prüft sie dabei wie online. Scheitert eine Prüfung, steht das verständlich unter `/queue`.

## Umfang
- **Migration `0020_offline_create.sql`** (Modul): `actions` bekommt `client_id TEXT`, `client_hash TEXT`, `UNIQUE (created_by, client_id)` und `CHECK ((client_id IS NULL) = (client_hash IS NULL))`. `harvests` bekommt dieselben Spalten mit `UNIQUE (apiary_id, client_id)`. Annahme: Wir nehmen den Stand statt einer Kontokennung, weil `harvests` keinen Verfasser speichert. So entsteht kein neuer Personenbezug, und zufällige UUIDs stoßen auch bei mehreren Helfern nicht zusammen.
- **Store** nach dem Muster von `CreateSale` (`store/sales.go`): `CreateAction` und `CreateHarvest` nehmen optional `ClientID`. Gibt es dieselbe Kennung schon und ist der Fingerabdruck des Inhalts gleich, kommt der bestehende Datensatz zurück, ohne erneute Buchung. Bei anderem Inhalt kommt `errClientIDReused`. Die Prüfung der Rechte (`writableHive`/`requireRole` mit EDITOR) läuft **vor** der Suche nach der Kennung. Für neue Datensätze laufen alle Prüfungen unverändert: `validAction`, `resolveDetails` (Mittel, Futtersorte), `bookConsumption` (Lagerabgang mit Charge) und der Status des Volks.
- **API**: `POST /api/actions` und `POST /api/harvests` nehmen das Feld `clientId` (UUID). Neu angelegt gibt `201`, eine Wiederholung `200` mit demselben Körper. Dieselbe Kennung mit anderem Inhalt gibt `409 client_id_reused`. Ohne `clientId` bleibt alles wie bisher. Der Header `X-Imkerei-Account` gilt wie bei allen `/api`-Routen.
- **Warteschlange** (`web/imkerei/src/lib/queue.ts`, `save.ts`, `sync.ts`): neue Arten `action.create` und `harvest.create`. `clientId` ist die Kennung des Eintrags (wie bei `sale.create`). Gruppe bei Aktionen ist die `hiveId`, bei der Ernte `harvest:<apiaryId>`.
- **Oberfläche Aktionen**: `HiveActions` speichert ohne Netz über die Warteschlange. Die Liste zeigt wartende Aktionen mit Hinweis „wartet“ (Muster der wartenden Durchsichten). Im Dialog für eigenständige Aktionen fällt die Sperre `treatmentOffline` weg. Der Dialog innerhalb einer Durchsicht bleibt online-only (eigener Prop). Ohne Netz wird die Charge frei eingegeben, ohne Vorschläge.
- **Neuer Schnappschuss** `treat:<apiaryId>`: Behandlungsmittel des Stands mit `{id, name, unit, withdrawalPeriodDays}`, ohne Bestände und ohne Chargen. Er wird zusammen mit `feed:` geladen und gelöscht (`offline.ts`) und nur bei Schreibrecht behalten (`useKeepable`). Die Frist beträgt 7 Tage.
- **Oberfläche Ernte**: Den Ernte-Assistenten (`harvest-wizard.tsx`) kann man ohne Netz aus dem Schnappschuss `hives:<apiaryId>` ausfüllen. „Speichern“ legt dann einen `harvest.create` in die Warteschlange. Danach führt die Seite zur Stand-Ernteliste mit dem Hinweis „Ernte wartet auf Übertragung“. Gewicht, Abschluss und die Detailseite gibt es weiterhin nur mit Netz.
- **Konflikte**: In `/queue` zeigen `409 client_id_reused` und `400`/`404`/`422` aus den Prüfungen (Mittel unbekannt, Futtersorte unbekannt, Volk weg, kein Recht) je einen eigenen Text. Angeboten werden „Bearbeiten“ (öffnet den Dialog mit dem Inhalt des Eintrags) und „Verwerfen“. Wartezeit-Konflikte rechnet der Server beim Lesen der Ernte (`loadConflicts`). Sie erscheinen nach der Übertragung wie online auf der Ernte-Seite.
- `/vos/records` `offline-queue`: Zweck um eigenständige Aktionen (auch Behandlungen und Fütterungen) und Ernte-Entwürfe ergänzen, außerdem den Schnappschuss `treat:` aufnehmen.
- Modulversion `2026.11.18` in `modules/imkerei/module.json`. Den Pin `imkerei` in `packaging/module-images.json` entfernen. i18n de+en.

## Nicht im Umfang
- Behandlung innerhalb einer Durchsicht ohne Netz, Bearbeiten und Löschen bestehender Aktionen ohne Netz
- Ernte ohne Netz wiegen, abschließen, bearbeiten oder löschen; Chargen-Vorschläge ohne Netz
- Teilung (SPLIT) und HARVEST-Aktionen ohne Netz

## Akzeptanzkriterien
1. Store-Test (tabellengetrieben): `CreateAction` mit `ClientID` zweimal mit gleichem Inhalt ergibt eine Aktion und **eine** Lagerbewegung. Beim zweiten Mal gibt es `created=false`. Mit anderem Inhalt kommt `errClientIDReused`.
2. Dasselbe gilt für `CreateHarvest`: Bei Wiederholung entstehen keine zweite Ernte und keine doppelten `harvest_hives`.
3. API-Test: Mit `clientId` gibt es `201`, dann `200` mit derselben `id`, bei abweichendem Inhalt `409 client_id_reused`. Eine ungültige UUID gibt `400`. Ohne `clientId` bleibt das Verhalten unverändert.
4. API-Test: Ein Konto ohne Recht bekommt mit einer fremden `clientId` `403`/`404` und erfährt nicht, ob es die Kennung gibt (Rechte vor Kennung). Helfer und Gäste mit EDITOR dürfen anlegen.
5. API-Test: Eine Behandlung mit unbekanntem oder nicht erlaubtem Mittel bekommt mit `clientId` denselben Fehler wie ohne. Bei Erfolg trägt die Lagerbewegung die gesendete Charge.
6. Vitest: Ohne Netz legt `HiveActions` eine Fütterung und eine Behandlung als `action.create` mit `clientId === entry.id` in die Warteschlange. Beide erscheinen in der Liste als „wartet“. Nach dem Abgleich verschwinden sie aus der Warteschlange, und die Liste lädt neu.
7. Vitest: Antwortet der Server beim Abgleich mit `400`/`409`, bekommt der Eintrag den Zustand `conflict`. `/queue` zeigt dann den passenden Text sowie „Bearbeiten“ und „Verwerfen“, und spätere Einträge derselben Gruppe warten.
8. Vitest: Den Ernte-Assistenten kann man ohne Netz aus `hives:` ausfüllen. Er erzeugt `harvest.create`, und eine Wiederholung nach Zeitüberschreitung legt serverseitig nur einen Entwurf an (Testserver mit `clientId`-Prüfung).
9. Schnappschuss `treat:` wird beim Abmelden, bei Kontowechsel und bei Entzug des Schreibrechts gelöscht (Test analog `feed:`).
10. `./scripts/check` ist grün. `./scripts/browsercheck` mit Offline-Ablauf (Netz aus, Fütterung und Ernte-Entwurf erfassen, Netz an, Abgleich) besteht bei 360 px und Desktop, hell und dunkel, ohne axe-Fehler.

## Sicherheit & Datenschutz
- Rechte: Anlegen nur mit EDITOR am Stand (Volk bzw. Stand), geprüft vor der Kennungssuche. Die Kennung ist nur je Verfasser bzw. je Stand eindeutig. Ein fremdes Konto kann sie nicht abfragen.
- `client_id`/`client_hash` enthalten keine Personendaten und gehen mit dem Datensatz unter (Löschen, `/vos/erase`).
- Im Browser liegen wie bisher die Warteschlange (14 Tage) und Schnappschüsse (7 Tage). `treat:` enthält nur Mittelnamen und keine Bestände. Notizen von Aktionen und Ernten liegen nur, solange der Eintrag wartet. Zur Kontobindung gelten die Entscheidungen vom 2026-11-02 und 2026-11-03.
- Modulgrenze: nur Modul-API und Modul-Datenbank, keine Kern-Pakete. Keine Personendaten in Logs.

## Bedienung
- Speichern ohne Netz heißt „Speichern – wird übertragen, sobald Netz da ist“. Es gibt kein eigenes Bestätigungsfenster.
- Konflikttexte sagen, was zu tun ist, z. B. „Das Mittel gibt es auf diesem Stand nicht mehr – bitte ein anderes wählen.“ Alle Texte laufen über i18n (de, en).

## Vorbild
- Eigene Idempotenz bei Verkäufen (`sale.create`, `client_id`/`client_hash` in `0018_sales.sql`). Stockkarte/Hive-Pal haben keine Offline-Erfassung. Den Ablauf übernehmen wir aus den eigenen Etappen 2g.

## Später
- Behandlung innerhalb einer Durchsicht ohne Netz (Sperre in `action-form.tsx` für Durchsichten)
- Eigenständige Aktionen ohne Netz bearbeiten und löschen (mit `ifUpdatedAt` wie bei Durchsichten)
- Wartenden Ernte-Entwurf ohne Netz weiter bearbeiten und wiegen; Chargen-Vorschläge als Schnappschuss
