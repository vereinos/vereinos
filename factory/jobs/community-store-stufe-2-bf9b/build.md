## Runde 1
Status: FERTIG
Commits: 9f8f1bce Filter modules by origin and add a guide for publishers
Geändert:
- `web/app/src/components/module-origin-filter.tsx` (neu): Chip-Reihe „Herkunft“ (`role="group"`, Knöpfe mit `aria-pressed`, Haken wie M3-Filter-Chip, `flex-wrap`), „<n> von <m> Modulen“ unter aktivem Filter; Helfer `originsOf` (VereinOS zuerst, Rest alphabetisch, nur `isPublisher`) und `activeOrigin` (nur bei ≥ 2 Herkünften und vorhandener Herkunft).
- `web/app/src/pages/admin-modules.tsx`: Hook `useModuleOrigin` neben `useModuleTab` (setzt `{tab, from}` bzw. nur `{tab}`, Eintrag in der Historie); Reiter **Installiert** filtert über `publisherOf(m)`, Module ohne bekannte Herkunft nur unter „Alle“; Reiter-Zahlen unverändert.
- `web/app/src/components/module-catalog.tsx`: Props `origin`/`onOrigin`, filtert die verfügbaren Einträge nach `entry.publisher`; ohne `onOrigin` (Fallback im Reiter Updates) kein Filter.
- `web/app/src/locales/{de,en}.json`: `modules.origin.*` (label, all, vereinos, shown_one/_other).
- `web/app/src/pages/admin-modules-origin.test.tsx` (neu): AK 1–5 (Installiert, Hinzufügen, Aufruf mit `from`, ungültige/fremde `from`, Updates ignoriert, nur eine Herkunft, Reiterwechsel, Zurück) plus Tabellentests der Helfer.
- `web/e2e/flows/core/modul-herkunft.spec.ts` (neu) und Zeile in `docs/browserpruefung.md`: Filter bei 360 px/Desktop, hell/dunkel, mit 31 Zeichen langem Kurznamen; prüft zusätzlich `scrollWidth <= clientWidth` der Chip-Gruppe.
- `docs/module-anbieten.md` (neu): Anleitung für Anbieter mit allen Abschnitten der Spec, Beispiele mit `acme`, Regeln per Link auf `supervisor-schnittstelle.md#kataloge-dritter`.
- Verweise: `CONTRIBUTING.md` („Neues Modul“), `sdk/pflicht-endpunkte.md` (Ende der Einleitung), `docs/supervisor-schnittstelle.md#kataloge-dritter`, `docs/hilfe/{de,en}/module-anbieter.md` (Satz zum Filter in der Einleitung, neuer Abschnitt `{#anbieten}` mit Codeberg-Link wie `backup.md`); `docs/hilfe/hilfe_test.go` verlangt den Anker `anbieten`.
Prüfungen: ./scripts/check – grün. `./scripts/browsercheck --core --flow core/modul-herkunft`, `core/module-aktionen`, `core/modul-anbieter` – je 4/4 grün (Exit 0, keine axe-Befunde, kein Überlauf).
Review-Punkte: – (Runde 1)
Hinweise für Reviewer:
- Ein Klick auf den schon gewählten Chip hebt den Filter auf (wie die Quellen-Chips im Kalender).
- `useModuleOrigin` nimmt den Reiter aus der URL (nicht den für Konten ohne `core.modules.manage` umgebogenen); ohne dieses Recht gibt es keinen Katalog und damit keine Herkünfte, also keine Chips.
- Die Anleitungsbeispiele sind geprüft: das Beispiel-`module.json` mit `vos module validate`, `jq`-Aufbau, `ssh-keygen -Y sign` und `-Y verify` mit der gezeigten `allowed_signers`-Zeile mit einem Wegwerf-Schlüssel (nicht eingecheckt). Der `buildx`-Befehl ist nicht ausgeführt worden.
- Die Zahl „<n> von <m>“ ist kein Live-Bereich; der Zustand wird über `aria-pressed` angesagt.

## Runde 2
Status: FERTIG
Commits: c4900a0b Keep "All" from adding history; extend publisher guide
Geändert:
- `web/app/src/components/module-origin-filter.tsx` – ein Klick auf das schon gewählte „Alle“ ruft `onSelect` nicht mehr auf, also kein doppelter Eintrag in der Historie.
- `web/app/src/pages/admin-modules-origin.test.tsx` – Test: „Alle“ zweimal, danach führt Zurück direkt zu `from=acme`.
- `docs/module-anbieten.md` – unter „Voraussetzungen“ Datenschutzpflichten (keine personenbezogenen Daten in Logs, Zweck und Löschfrist über `/vos/records`, Pseudonymisierung vor KI-Aufrufen, nur nötige `permissions`), VereinOS-Checkout mit Go oder Docker für `vos module validate`, BuildKit 0.13 für `rewrite-timestamp`; beim Image `docker login` und „öffentlich ziehbar“; unter „Hosten“ 512 Zeichen und 30 s entfernt, stattdessen Verweis auf den maßgeblichen Abschnitt; unter „Schlüsselwechsel“ Verlust und Diebstahl getrennt (Diebstahl: Abo sofort beenden, bis zum neuen Eintrag keine Updates annehmen; der alte Schlüssel gilt bis dahin).
- `docs/hilfe/de/module-anbieter.md` – Einleitungssatz unpersönlich statt „du“, passend zum „ihr/euer“ des Absatzes.
Prüfungen: ./scripts/check – grün. `./scripts/browsercheck --core --flow core/modul-herkunft` – 4/4 grün (Exit 0; „axe ungeprüft 1“ nur als Hinweis wie in Runde 1).
Review-Punkte:
- security 1 (Datenschutz im Modul) – behoben.
- security 2 (Verlust vs. Diebstahl des Schlüssels) – behoben.
- code 1 (512 Zeichen/30 s doppelt) – behoben, Verweis auf supervisor-schnittstelle.md.
- code 2 (`publisherOf` zweimal je Render) – nicht übernommen: optional, bei höchstens 200 Einträgen ohne Wirkung.
- code 3 (Klick auf gewählten Chip hebt Filter auf) – nur zur Kenntnis, unverändert.
- ui 1 (`Chip` als gemeinsamen `FilterChip` nach `web/ui`) – bewusst nicht in dieser Runde: berührt auch `calendar.tsx` und gehört in einen eigenen kleinen Umbau.
- ui 2 / ux 3 („Alle“ erneut erzeugt Historie-Eintrag) – behoben, mit Test.
- ui 3 (axe ungeprüft) – nur zur Kenntnis.
- ux 1 (Checkout für `vos module validate`) – behoben.
- ux 2 (`docker login`, öffentlich ziehbar, BuildKit-Version) – behoben; der `buildx`-Befehl wurde weiterhin nicht ausgeführt, BuildKit 0.13 ist die Version, die `rewrite-timestamp` eingeführt hat.
- ux 4 (Anrede in der Hilfe) – behoben.
Hinweise für Reviewer: Die Clone-Adresse in module-anbieten.md ist dieselbe wie in README.md (`codeberg.org/oerm/vereinos.git`). Nur der Chip „Alle“ ist jetzt ohne Wirkung, wenn er schon gewählt ist; ein ungültiges `from` in der Adresse wird wie bisher nicht angefasst.
