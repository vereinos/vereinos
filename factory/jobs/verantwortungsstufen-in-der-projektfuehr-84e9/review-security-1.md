# Security-Review Runde 1
## Befunde
1. [niedrig] docs/projektfuehrung.md:29 – „Anbieter schützen ihren Katalogschlüssel (offline, mit getrenntem Ersatzschlüssel) … Das steht in der Anleitung ‚Module anbieten‘.“ Heute gibt es keinen Ersatzschlüssel: `docs/module-anbieten.md:190` sagt ausdrücklich „Einen Weg, den Schlüssel eines Anbieters zu wechseln, gibt es nicht“, und die Anleitung empfiehlt Passphrase und Sicherung, aber keinen Ersatzschlüssel. Außerdem liefert nicht der aus, der den Schlüssel *verliert*, sondern wer ihn *bekommt*, und installiert wird laut `docs/module-anbieten.md:193` nur mit Zustimmung im Verein. → Der Wortlaut ist freigegeben und bleibt. Damit die Aussage stimmt, muss der Job „Katalogformat mit Ersatzschlüssel“ (2026.12.6, Phase 2) `docs/module-anbieten.md` um Offline-Schlüssel und Ersatzschlüssel ergänzen und den Abschnitt „Schlüsselwechsel und Ende“ anpassen. In die Nachprüfung aufnehmen.
2. [niedrig] docs/projektfuehrung.md:61 – „Das SDK ist ein eigenes Go-Modul (`vereinos.org/vereinos/sdk`)“ steht im Präsens. Heute gibt es nur ein Go-Modul `github.com/vereinos/vereinos` (`go.mod`, kein `sdk/go.mod`), und `docs/architektur.md:121` sagt das auch. Bis Phase 2a (`factory/backlog.md:214`) widersprechen sich die beiden Dokumente. Ein Sicherheitsrisiko entsteht dadurch nicht. → Wortlaut bleibt. Phase 2a muss `docs/architektur.md:121` mit anpassen.

## Ohne Befund geprüft
- Diff ändert nur `docs/architektur.md` und `docs/projektfuehrung.md`. Kein Code, keine Abhängigkeiten, keine Konfiguration.
- Keine Geheimnisse und keine personenbezogenen Daten (Namen, E-Mail-Adressen, interne Hosts) im Diff. Unbedenklich für ein öffentliches Repo.
- „Modulvertrag (`vosconform`)“ als Schutz durch den Kern stimmt: Der Kern prüft Modulantworten zur Laufzeit mit `sdk/vosconform` (`core/internal/dataexport/collect.go:431`, `core/internal/modsetup/modsetup.go:303`).
- „Images per Digest“ stimmt (`docs/supervisor-schnittstelle.md:109`: Pull nur `<image>@<digest>`, Pin aus signiertem Katalog).
- „Rückbau … innerhalb von 7 Tagen“ stimmt (`docs/backup.md:149`, `docs/module-anbieten.md:182`).
- Modulliste der Stufe 2 (beitraege, chat, finanzen, imkerei, spenden) entspricht `modules/`.
- DSGVO-Aussage (Verein bleibt Verantwortlicher, Anbieter meist Auftragsverarbeiter) ist fachlich richtig. Der Hinweis in der Oberfläche ist als „ab 2026.12.6“ ausgewiesen und wird nicht als vorhanden behauptet.
- Die Governance wird nicht aufgeweicht: Kein direkter Push auf `main`, kein `--force`, die Liste „nur Maintainer“ ist erweitert (`sdk/`, `LICENSE`, `SECURITY.md`, `.claude/`). Dass „kein Bypass“ weggefallen ist, wird durch „Wartezeit und Freigaben nach den Regeln des Repos“ abgedeckt.
- „Keine zentrale Freigabe“ widerspricht nicht `docs/architektur.md:5`. Die Kennzeichnung „Nicht von VereinOS“ bleibt.

Urteil: OK
