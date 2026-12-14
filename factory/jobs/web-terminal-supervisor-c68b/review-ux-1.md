# UX-Review Runde 1

## Befunde
1. [niedrig] `core/cmd/vos/supervisor.go:194,264` – „%q is no module ID“ ist ungewöhnliches Englisch (klingt wie eine Übersetzung von „ist keine“); im übrigen `vos`-Code heißt es durchgängig „is not …“ (z. B. `manifest.go: "is not in provides.rights"`). → Auf „%q is not a module ID“ ändern, für Konsistenz mit dem Rest der CLI.
2. [niedrig] `docs/cli.md` (Abschnitt „vos-supervisor im Web-Terminal“) – die Tabelle nennt den Hinweis auf stderr bei `supervisor: off|unavailable` nur bei `list`, der Code (`supervisorHint`) gibt ihn aber auch bei `status <id>` aus (vom Bauagenten selbst in den Hinweisen für Reviewer vermerkt). Wer nur die Doku liest, wundert sich über die zusätzliche Zeile bei `status`. → Zweite Tabellenzeile ergänzen oder einen gemeinsamen Satz nach der Tabelle einfügen.
3. [niedrig] `core/cmd/vos/supervisor.go:301` – „no module backups found“ erscheint nur bei `backup list`, nicht aber bei `list` mit leerer Modulliste (dort nur die Kopfzeile ohne Hinweis). Kleine Inkonsistenz, aber unkritisch: eine leere Modulliste ist ein seltener Grenzfall und die Kopfzeile allein ist für Admins verständlich.

## Würdigung
- Die Positivliste ist bewusst klein (list, status, backup list, help) und deckt genau das ab, was Admins ohne SSH am Handy/im Terminal brauchen – keine doppelten Eingaben, sinnvolle Defaults (`backup list` ohne ID zeigt alle).
- Fehlermeldungen sind durchweg handlungsleitend: „not allowed: this needs the right core.system.read or core.modules.manage; ask an administrator“, „the core cannot reach the supervisor right now; try again later“, „module <id> is not installed“. Das passt zur Zielgruppe (ehrenamtliche Admins, selten im System).
- Gesperrte und „noch nicht“ verfügbare Befehle erklären den Unterschied verständlich und verweisen auf den richtigen Weg (Modulübersicht im Browser bzw. Browser/SSH), ohne Fachjargon über das Nötigste hinaus (`supervisor_socket` ist technisch, aber als Admin-CLI-Kontext vertretbar und bereits bestehender Stil).
- Zustände „ohne Supervisor“ (off), „nicht erreichbar“ (unavailable) und „ohne Rechte“ (403) sind alle mit klarem Text abgedeckt; „leer“ ist für `backup list` abgedeckt, für `list` nur implizit über die leere Tabelle (siehe Befund 3). Eine Oberfläche/Assistent mit „Später“/„Jetzt nicht“ ist hier nicht einschlägig, da es sich um eine reine Lese-CLI ohne mehrstufigen Workflow handelt.
- CLI-Texte sind bewusst englisch, wie der Rest von `vos`; das i18n-Gebot aus `CLAUDE.md` gilt laut dortiger Formulierung für die Oberfläche, nicht für die CLI – kein Verstoß.
- Doku (`docs/cli.md`, `docs/supervisor.md`) verwendet dieselben Begriffe wie die CLI-Hilfe (Positivliste, Noch-nicht-Liste, Sperrliste, Exit-Codes) und ist in sich stimmig bis auf Befund 2.

Urteil: OK
