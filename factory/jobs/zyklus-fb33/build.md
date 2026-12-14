## Runde 1
Commits: 07d798866 docs: document release cycle, support window and security updates
Geändert:
- `docs/versionen.md` (neu): „Für Vereine in Kürze“ (6 Zeilen, ohne CVSS/Branch/Cherry-Pick/Manifest, „Administration“/„Zugang“), Versionsschema, Release-Fenster, Wunschliste und Zyklus, Stabilität der `sdk/`-Verträge, Update ohne Datenverlust, Support-Fenster, Einstufung und Fristen (Tabelle), Hotfix-Weg, Module, Später.
- `SECURITY.md`: „Unterstützte Versionen“ auf Zyklus, Support-Fenster, Stufen und Zielfristen umgestellt, Link auf `docs/versionen.md`; Satz zu Fristen als „Zielfristen, keine Garantie“ gefasst. Signatur, Fingerabdruck, Widerruf unverändert.
- `README.md` („Wie VereinOS entsteht“), `docs/architektur.md` (Abschnitt 8, Punkt „Zyklus“ als Entscheidung vom 2026-12-10), `docs/installation.md` („Release bauen“, Link auf Hotfix-Weg), `docs/module-anbieten.md` („Updates herausgeben“, Link auf Abschnitt Module), `docs/abnahme-debian-vm.md` (Schritt 10, Punkt 5: Update von der ältesten unterstützten Linie ohne Datenverlust): je ein Verweis.
Prüfungen: ./scripts/check – grün (web übersprungen, keine node_modules; reiner Doku-Job). Relative Links und Anker aller geänderten Dateien per Skript gegen Überschriften geprüft: alle vorhanden.
Review-Punkte: – (Runde 1)
Hinweise für Reviewer:
- Abweichung von der Spec im Detail: Die Spec sagt, `scripts/release` und `vos-upgrade` erlauben `N` bis 999. Tatsächlich hat `scripts/release` keine Obergrenze (`(0|[1-9][0-9]*)`), nur `vos-upgrade` (`updateproto.versionPattern`) begrenzt auf 3 Stellen; Stand/Supervisor erlauben bis 9 Stellen. Die Doku nennt beide Regexe und sagt „die strengere Prüfung von `vos-upgrade` lässt N bis 999 zu“.
- Support-Fenster: „neueste Linie bekommt alle Sicherheitsupdates“ ist präzisiert, dass das nach der Einstufung kritisch und hoch sind (mittel/niedrig kommen mit dem Halbjahres-Release), damit kein Widerspruch zur Fristen-Tabelle entsteht.
- Übergang: 2026.12 gilt bis 2027.4.0 als neueste Linie, Sicherheitsupdates heißen `2026.12.5` usw. (abgeleitet aus dem Schema, nicht ausdrücklich in der Spec).
- Ist-Stand gegengeprüft: `preinst` läuft ohne Backup-Schlüssel mit Warnung weiter (installation.md), Supervisor lehnt Modul-Update ohne Schlüssel ab (supervisor.md), automatischer Kern-Rückweg nur über `vos-upgrade`/Transport, nicht bei `apt-get` von Hand.
- Kennzeichnung „noch nicht umgesetzt“: Sprung über zwei Releases, Rückweg nach gelungenem Kern-Update ohne Backup/im Browser, cosign, apt-Repository, Benachrichtigung, Kompatibilitätsbereich im Manifest.
Status: FERTIG

## Runde 2
Commits: 0041b084f docs: add embargo to hotfix path, scope support to core package
Geändert:
- `docs/versionen.md`: Hotfix-Weg mit Schritt „Sperrfrist“ (Fix, `release/YYYY.M`, Fabrik-Job lokal/privat), „zuerst auf main“ entfernt, Veröffentlichung (Push, Tag, Codeberg-Release) als ein gemeinsamer Schritt, Backlog-Eintrag erst danach; Modul-Schritt mit Sperrfrist und ehrlichem Hinweis auf Funktionen in der Modulversion. Support-Fenster: Zusage der vorigen Linie auf das Kern-Paket beschränkt, neuer Absatz „Module auf der vorigen Linie“ (eine Version je Modul im Katalog, Korrektur kommt mit den Funktionen seit der letzten Version, nur ohne neueren Kern, keine Zusage zu `catalog-floor`). „Für Vereine in Kürze“: „am Kern“/„des Kerns“ ergänzt, Sicherung nur „wenn ein Schlüssel für Sicherungen eingerichtet ist“.
- `SECURITY.md`: vorige Linie „für das Kern-Paket“, Übergangslinie 2026.12 (bis 3 Monate nach 2027.4.0), Absatz zu Modul-Korrekturen; „Sicherheitsupdates des Kerns erscheinen getrennt von Funktionsupdates (zu Modulen siehe unten)“, damit kein Widerspruch zum Modul-Absatz entsteht.
Prüfungen: ./scripts/check – grün (web übersprungen, keine node_modules). Neuer Anker `#support-fenster` vorhanden.
Review-Punkte:
- Security 1 (mittel, Sperrfrist): behoben.
- Security 2 (mittel, Support für Module): behoben durch ehrliche Einschränkung (Variante 1), widerspruchsfrei in versionen.md und SECURITY.md.
- Security 3 (niedrig, Sicherung nur mit Schlüssel): behoben.
- Security 4 (niedrig, Übergang 2026.12 in SECURITY.md): behoben.
- Code 1 (niedrig, N bis 999): keine Änderung nötig (Review bestätigt).
- Code 2 (niedrig, „am Kern“): behoben.
Hinweise für Reviewer: Der Satz „Sicherheitsupdates erscheinen getrennt von Funktionsupdates“ in SECURITY.md gilt jetzt ausdrücklich für den Kern; bei Modulen ist die Trennung im Ist-Stand nicht gegeben und so beschrieben.
Status: FERTIG
