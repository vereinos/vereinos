# UX-Review Runde 1

Geprüft: CLI-Meldungen, Usage/Hilfe von `vos-core`, `vos-supervisor`, `vos`; `docs/cli.md`, `docs/konfiguration.md`, `docs/supervisor.md`, `docs/installation.md` (Fehlersuche). Teil B (`modcall.Verify`, `sdk/pflicht-endpunkte.md`) ist reine Entwickler-/Modul-Dokumentation ohne Oberfläche für Vereinsadmins – dort nicht betroffen.

## Befunde

1. [niedrig] `core/cmd/vos-core/main.go`, `dispatch` – Bei `vos-core version x` oder `vos-core --foo` lautet die Meldung „unknown command "version"“ bzw. „"--foo"“, obwohl `version` ein gültiger Befehl ist (nur mit einem Argument zu viel) und `--foo` eher eine Option als ein „Befehl“ ist. Die direkt angezeigte Usage listet `vos-core version` als gültig auf – ein wenig linuxerfahrener Vorstand könnte das als Widerspruch lesen („Ist version jetzt kaputt?“). Entspricht Spec/AK 1 wortwörtlich, daher hier nur als Beobachtung für eine spätere Formulierung (z. B. „too many arguments“ für den Fall mit bekanntem Befehlsnamen) vermerkt, nicht als Blocker.
2. [niedrig] `core/cmd/vos/main.go` (unveränderter Default-Zweig) vs. `core/cmd/vos-core/main.go` – `vos-core` nennt bei einem unbekannten Befehl jetzt explizit `vos-core: unknown command "<x>"`, `vos` zeigt bei genau demselben Fall nur die reine Usage ohne einen solchen Satz. Beide enden mit Exit 2 und Hilfe, wirken aber unterschiedlich „freundlich“ – für Admins, die zwischen beiden Werkzeugen wechseln, eine kleine Inkonsistenz. Liegt an `vos/main.go`, unverändert in diesem Job, und ist durch den Punkt „Gemeinsame --help-Regel für Unterbefehle aller drei Programme“ im Abschnitt „Später“ der Spec bereits als bekannte, bewusst verschobene Lücke erfasst.
3. [niedrig] `coreUsage`, Zeile zu `oidc-client` – „sign-in through the core for modules“ nutzt das Substantiv „sign-in“ anstelle des Verbs „sign in“; rein sprachliche Kleinigkeit, keine Verständnisgefahr.

Alles Weitere überzeugt für die Zielgruppe (ehrenamtliche, wenig linuxerfahrene Admins):
- `version`/`help` laufen ohne Konfiguration, Log oder Lock (geprüft per Kindprozess-Test) – kein Risiko, einen laufenden Kern zu stören, nur um die Version zu sehen.
- Einheitliche Exit-Codes (0 Erfolg, 2 falscher Aufruf) über alle drei Programme, wie in `docs/cli.md`, `docs/konfiguration.md`, `docs/supervisor.md` beschrieben; `RestartPreventExitStatus=2` bleibt gültig.
- Die neue `coreUsage` ist auf einen Blick lesbar (Befehl, kurze Erklärung, Exit-Codes am Ende) und verweist korrekt auf `docs/konfiguration.md` nach bestehendem Muster (`docs/ingress.md`, `docs/tls.md` etc. werden im selben Stil referenziert).
- `docs/installation.md` bekommt genau die Zeile, die ein Admin in der Fehlersuche braucht („Welche Version läuft? vos-core --version“), knapp und handlungsorientiert.
- Fehlertext bei unbekanntem Befehl wiederholt nur das eingegebene Argument, keine Umgebungs- oder Konfigurationsdaten – nichts Sensibles im Klartext.
- Texte bewusst englisch in der CLI (Projektkonvention, in `docs/cli.md` dokumentiert) und deutsch in der Doku – keine i18n-Lücke, da CLI-Ausgaben laut Projektkonvention nicht übersetzt werden.
- „Assistent“-Kriterium (Später/Jetzt nicht) ist hier nicht einschlägig: Es gibt keinen mehrstufigen geführten Prozess, nur einzelne Befehlsaufrufe.

Urteil: OK
