# Imkerei 2d-iii: Bestandsbuch und Betriebsdaten in der Oberfläche

## Ziel
Imkerinnen und Imker müssen das Bestandsbuch über Tierarzneimittel (Art. 108 VO (EU) 2019/6) vorzeigen können. Druckansicht, CSV und Betriebsdaten gibt es serverseitig schon, aber in der Oberfläche führt kein Weg dorthin, und Betriebsdaten lassen sich nur per API eintragen. Danach gibt es einen Menüeintrag „Bestandsbuch“ mit Jahresauswahl, Links auf Druckansicht und CSV und einem Formular für die eigenen Betriebsdaten.

## Umfang
Nur `web/imkerei/` und die README des Moduls. Kein Go-Code, keine Migration.
- **Recht:** `RIGHT_PRINT = 'imkerei.nachweise.drucken'` in `src/types/index.ts`.
- **Menü** (`src/lib/nav.ts`): neuer Eintrag `{ to: '/medicine-records', labelKey: 'nav.medicineRecords', icon: 'description', right: RIGHT_PRINT }` als letzter Eintrag. `NavIcon` bekommt dafür `'description'` (aus der Liste in `sdk/nav.md`). `activeItem`: `/medicine-records` und alles darunter gehört zu `/medicine-records`. Beschriftung: de „Bestandsbuch“, en „Records“ (jeweils höchstens 12 Zeichen).
- **Seite `/medicine-records`** (`src/pages/medicine-records.tsx`):
  - Auswahl des Kalenderjahres als `<select>`. Die Jahre reichen vom laufenden Jahr in UTC (`getUTCFullYear()`, so prüft auch der Server) sechs Jahre zurück, aber nie vor 2000. Vorbelegt ist das laufende Jahr. Annahme: Sechs Jahre decken die Aufbewahrungsfrist ab.
  - Link „Druckansicht öffnen“ auf `/api/inventory/medicine-records/<Jahr>/print` mit `target="_blank" rel="noopener"`.
  - Link „CSV herunterladen“ auf `/api/inventory/medicine-records/<Jahr>/csv` mit dem Attribut `download`.
  - Beide sind normale `<a>`. Die Oberfläche ruft dafür nichts per `fetch` ab und rendert nichts selbst.
  - Ein Kurztext erklärt, dass gedruckt bzw. als PDF gesichert wird, und zwar über das Browsermenü der Druckansicht.
  - Ein Abschnitt „Betriebsdaten“ zeigt Name, Anschrift und Registriernummer gelesen. Sind alle `null`, steht dort stattdessen der Hinweis, dass der Kopf sonst Linien zum Ausfüllen von Hand trägt. Dazu kommt ein Link „Betriebsdaten bearbeiten“ auf die Formularseite.
- **Seite `/medicine-records/keeper-profile`** (`src/pages/keeper-profile.tsx`):
  - Formular mit Name (bis 200 Zeichen), Anschrift (`<textarea>`, bis 500 Zeichen) und Registriernummer (bis 50 Zeichen), alle freiwillig.
  - Die Prüfung mit zod spiegelt die Regeln des Servers: Längen in Codepoints nach Trim, keine Steuerzeichen außer dem Zeilenumbruch in der Anschrift. Fehlertexte kommen über i18n.
  - „Speichern“ sendet `PUT /api/users/keeper-profile` mit allen drei Feldern (leer wird `null`) und kehrt danach zu `/medicine-records` zurück. „Abbrechen“ führt ohne Speichern zurück.
  - Sind alle Felder leer, ist das Speichern gültig: Der Server löscht dann die Zeile. Ein Hinweis unter dem Formular sagt das.
- **Hooks** (`src/api/hooks.ts`):
  - `useKeeperProfile()` liest mit `GET /api/users/keeper-profile`, Schlüssel `keys.keeperProfile`, mit `gcTime: 0`.
  - `useSaveKeeperProfile()` schreibt per `PUT`, setzt danach den Cache und invalidiert ihn.
  - Typ `KeeperProfile` in `src/types`.
- **Routen** in `src/app.tsx`. Wer `RIGHT_PRINT` nicht hat, bekommt auf beiden Seiten die vorhandene Ansicht für „kein Zugriff“ bzw. den 403-Fehlerzustand (`ErrorView`). Ein Menüeintrag erscheint dann nicht.
- **Ohne Netz** (`useOnline`/`useOfflineReason`):
  - Auf `/medicine-records` sind Druck- und CSV-Link als deaktivierte Schaltflächen dargestellt. Das bedeutet: kein `href`, dazu `aria-disabled` und `aria-describedby` auf den Grund `offline.reason`.
  - Betriebsdaten werden nicht geladen, sondern durch den Grund ersetzt.
  - Im Formular ist „Speichern“ aus, mit demselben Grund. Nichts geht in die Warteschlange.
- **i18n:** alle Texte in `src/locales/de.json` und `en.json`.
- **README:** `modules/imkerei/README.md` wird ergänzt, und zwar im Absatz „Seit 2d-iii …“ im Überblick und im Abschnitt Oberfläche. Der Satz „Übergang: bis zur Oberfläche … nur die API“ unter Druckansicht wird entfernt bzw. angepasst.

## Nicht im Umfang
- Bestandsbuch-Tabelle in der Oberfläche (`GET …/medicine-records?from&to`) und eigene Druckansicht in React.
- Lager-Oberfläche (eigener Job `imkerei-lager-ui`) und Tierärztin/Tierarzt-Feld.
- Andere Nachweise aus Stockkarte (Bestandsregister, Wanderschild, Stockkarte drucken).
- Änderungen an Druckansicht, CSV oder `keeper-profile` im Go-Backend.
- Offline-Kopie der Betriebsdaten oder des Bestandsbuchs.

## Akzeptanzkriterien
1. `nav.test.ts` (Tabelle angepasst): `[READ, PRINT]` ergibt die vier bisherigen Einträge und zuletzt `/medicine-records` mit Symbol `description`; `[READ]` und `[READ, WRITE]` ohne ihn; `[PRINT]` allein genau `['/medicine-records']`; `[]` und `[WRITE]` nichts.
2. `activeItem('/medicine-records')` und `activeItem('/medicine-records/keeper-profile')` liefern `/medicine-records`. Die Beschriftungen in de und en haben höchstens 12 Zeichen. Dafür gibt es einen bestehenden oder neuen Test über alle `nav.*`-Labels der Einträge.
3. Ein vitest mit Fake-Server, Recht drucken und Jahr 2026 (UTC) prüft:
   - Die Seite zeigt das Jahr 2026 vorbelegt.
   - Der Link der Druckansicht hat `href="/api/inventory/medicine-records/2026/print"`, `target="_blank"` und `rel` enthält `noopener`.
   - Der CSV-Link hat `href="/api/inventory/medicine-records/2026/csv"` und `download`.
   - Nach Auswahl von 2024 zeigen beide Links auf 2024.
   - Die Auswahl enthält kein Jahr nach 2026 und keines vor 2020.
4. Kurz vor Neujahr gilt das UTC-Jahr: Bei Gerätezeit 2027-01-01T00:30+01:00 (UTC noch 2026) ist 2026 das jüngste wählbare Jahr.
5. Ohne Betriebsdaten (alle `null`) zeigt die Seite den Hinweis auf die Linien zum Ausfüllen. Mit Daten zeigt sie Name, mehrzeilige Anschrift und Registriernummer.
6. Formular:
   - Eingabe von Name, zweizeiliger Anschrift und Registriernummer, dann „Speichern“. Der Fake-Server erhält einen `PUT` mit genau `{name,address,registrationNumber}`, die Anschrift mit `\n`. Danach ist `/medicine-records` mit den neuen Werten zu sehen.
   - Leere Felder werden als `null` gesendet.
   - Ein Name mit 201 Zeichen zeigt den Längenfehler und sendet nichts.
   - Antwortet der Server mit `400`, erscheint `MutationError`.
7. Ohne `imkerei.nachweise.drucken`: Kein Menüeintrag. Ein direkter Aufruf beider Routen zeigt den 403-Zustand, `keeper-profile` wird nicht abgefragt bzw. nicht angezeigt.
8. Ohne Netz:
   - Die Links haben kein `href` und sind mit dem Grund verknüpft (`aria-describedby`).
   - „Speichern“ ist aus.
   - Es entsteht kein Eintrag in der Warteschlange.
   - Es wird nichts in `localStorage`/IndexedDB geschrieben, auch keine Formular-Entwürfe.
9. `sw.test.ts` (neuer Fall) prüft: `/api/inventory/medicine-records/2026/print` als `navigate` und `…/csv` werden vom Service Worker nicht beantwortet (`strategy` ist `null`). Der neue Tab bekommt also die Seite des Servers, nicht die App-Hülle.
10. `no-fixed-colors.test.ts`, `i18n.test.tsx` (de/en vollständig) und `./scripts/check` sind grün.

## Sicherheit & Datenschutz
- **Rechte:** Das Recht prüft der Server (`403`). Die Oberfläche blendet Menü und Seiten nur aus. Druck, CSV und Betriebsdaten sind immer die eigenen (`owner_sub` der Sitzung). Helfer sehen nie fremde Betriebsdaten, und die UI bietet keinen Parameter für eine andere Person an.
- **Personenbezogene Daten:**
  - Name und Anschrift (oft der Wohnort) liegen nur im Speicher von React Query (`gcTime: 0`). Sie gehen nicht in die Offline-Kopie, nicht in `drafts.ts`, nicht in die Warteschlange und nicht in Logs oder `console`.
  - Auch Fehlermeldungen nennen keine Werte.
  - Löschfrist wie im Backend: Die Person löscht durch Leeren aller Felder, sonst `/vos/erase`.
- **Schreiben:** Schreibende Aufrufe laufen über den vorhandenen `request` mit `Content-Type: application/json` und dem gleichen Origin.
- **Links:** Sie sind feste Pfade auf derselben Origin, das Jahr kommt nur aus der Auswahlliste (Zahl). `rel="noopener"` beim neuen Tab.
- **Modulgrenzen:** Es werden nur Endpunkte des eigenen Moduls genutzt, keine Kern-Pakete.

## Bedienung
- Kein Assistent: Es sind eine Seite und ein Formular mit „Speichern“ und „Abbrechen“.
- Material-3-Tokens aus `web/ui`, Komponenten wie `treatment-products.tsx` (`PageHeader`, `Field`, `Button`).
- Links als Schaltflächen gestaltet, auf dem Handy untereinander mit mindestens 48 px Zielgröße.
- Texte über i18n (de, en), etwa „Bestandsbuch über Tierarzneimittel“, „Jahr“, „Druckansicht öffnen“, „CSV herunterladen“, „Betriebsdaten“, „Betriebsdaten bearbeiten“ und „Fehlt etwas, steht im Ausdruck eine Linie zum Ausfüllen von Hand.“

## Vorbild
Stockkarte `apps/frontend/src/pages/compliance/documents-page.tsx`: Jahresauswahl mit Link auf die Druckansicht und Hinweis auf fehlende Betriebsdaten. Dazu `holding-page.tsx` als eigenes Formular für die Betriebsdaten. Wir übernehmen Aufbau und Felder. Wir übernehmen nicht die anderen Nachweise und nicht das React-Rendering des Drucks, denn der Druck kommt vom Server.

## Später
- Tabelle der Einträge eines Jahres in der Oberfläche, mit Markierung gesperrter Einträge.
- Weitere Nachweise (Bestandsregister, Wanderschild, Stockkarte eines Volks).
- Feld Tierärztin/Tierarzt, sobald das Backend es erfasst.
