# Code-Review Runde 2
Prüfungen: ./scripts/check – grün (Exit 0, „all checks passed“). Ausgeführt im WT auf 7dc12d0b: Merge von main in ef9f4448. Der Merge bringt nur `scripts/catalog-sign`, den floor_tag-Test und `factory/backlog.md`. Die geprüften Commits dc05b503, 248d8f9c und ef9f4448 bleiben dabei unverändert. `./scripts/browsercheck --core` (.cache/browsercheck/20261207T105511Z): Exit 0, 160/160 grün in allen vier Projekten, 264 Tests.

Abgleich mit den niedrigen Befunden aus Runde 1 (Diff dc05b503~1..ef9f4448):
- UX 1: Der Modulname auf der Karte ist jetzt ein `Link` auf `moduleDetailPath(id)`. Er bleibt im h2, damit `aria-labelledby` der Karte weiter stimmt. Das 48-px-Ziel (`-my-3 min-h-12`) vergrößert die Kopfzeile nicht. Ein Test prüft den Link (href, Text).
- UX 2 / UI 1: `elapsed()` gibt ab 3600 s `null` zurück, die Leiste zeigt dann `modules.job.sinceHour` (de/en). Ein tabellengetriebener Test deckt die Grenzen 3599/3600, eine vorgehende Serveruhr und einen unlesbaren Start ab. Die e2e-Fixtures setzen jetzt ein frisches `started_at`.
- UX 3 / UI 2: Der Knopf „Aktualisieren“ wird über die Prop `aside` im Kopf der Detailseite gezeigt. Der alte Knopf unter der Seite ist entfernt. Getestet über `header button[data-refresh]`.
- UX 4: Die Karten im Raster stehen jetzt mit `items-start`, auf der Übersicht und im Katalog.
- UX 5, UX 6: Der i18n-Text ist angeglichen. `PermissionList` hat die Prop `label={false}`, nur die Detailseite nutzt sie, der Standard bleibt `true`. Getestet.
- UX 7 / Code 3: Die Hilfe-Texte (de/en) sind angepasst, die Anker bleiben gleich.
- UI 3: Das Menü der Karte hat `-my-2 -me-2`. `ActionMenu` reicht `className` schon durch.
- UI 4: `heading(name, id)` hängt die ID an das h1, `PageHeading` nimmt `id` schon an. Getestet.
- Code 2: Die Datensicherungsseite reicht `refreshKey={report}` an die Sicherung aller Module weiter. Bei jedem neuen Bericht wird `look()` neu ausgeführt, die alte Abfrage wird abgebrochen (AbortController). Ein Fehler bei einer späteren Abfrage setzt einen schon bekannten Zustand nicht auf „off“ zurück. Ein Test deckt das ab (erste Abfrage 503, nach Aktualisieren entsperrt).
- UI 5, Code 1: Wie beauftragt liegen gelassen.
- ef9f4448: Nur die Ablaufprüfung ändert sich (scrollIntoView mit `block: 'start'`, dazu `toBeInViewport`), der Produktcode bleibt unverändert.

Es gibt keine neuen Abhängigkeiten und keinen toten Code. Alle Texte laufen über i18n, die Kommentare sind auf Englisch und erklären das Warum.

## Befunde
1. [niedrig] web/app/src/components/backup-all-modules.tsx:64 – Ist der eigene Auftrag fertig, fragt die Abfrage im Intervall die Aufträge ab. Danach löst `onDone` → `refresh()` → ein neuer `report` über `refreshKey` eine zweite `getJobs`-Abfrage aus. Das ist harmlos, es kommt nur einmal je Auftrag vor. → Kann bleiben.
2. [niedrig] web/app/src/locales/de.json (`modules.backupAllDialog.text`) – Der Text der Rückfrage nennt weiterhin SQLite/PostgreSQL, wie in build.md angegeben. Das war kein Befund in Runde 1. → Bei Gelegenheit an die Hilfe angleichen („Module mit eigener Datenbank-Software“).

Urteil: OK
