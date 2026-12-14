# README für Vereine
## Ziel
Wer im Vorstand eines Vereins auf das bald öffentliche Repository (codeberg.org/oerm/vereinos) stößt, findet heute oben einen Stand-Hinweis und technische Begriffe, aber keine Antwort auf „Was bringt uns das, was brauchen wir, sind unsere Daten sicher?“. Danach beantwortet ein kurzer Abschnitt in Alltagssprache genau das, ermutigend und ehrlich, und SECURITY.md sagt offen, wie schnell ein ehrenamtlicher Maintainer reagieren kann.

## Umfang
Nur `README.md` und `SECURITY.md`, Deutsch, keine Migration, kein Code.

**README.md** – neuer Abschnitt direkt unter dem Einleitungssatz, vor „Idee“ (Arbeitstitel „Für Vereine“, höchstens ~40 Zeilen), Unterpunkte:
1. **Was VereinOS dem Verein abnimmt** – Nutzen zuerst, aus dem Bestand belegt: Mitglieder, Rollen und Anmeldung mit Passkey, Module zum Zuschalten (Imkerei, Chat, Beiträge/SEPA, Spenden, Finanzen), Kalender, DSGVO-Werkzeuge (Auskunft, Löschung, Verarbeitungsverzeichnis), Import/Export, nächtliche verschlüsselte Backups. Kernbotschaft: einfach (Bedienung im Browser und als App, Assistenten), sehr sicher (Belege kurz: Passkeys statt Passwörter, verschlüsselte Backups, deren Schlüssel nie auf dem Server liegt, Module voneinander getrennt, signierte Releases, Updates mit Rückweg), kostengünstig (Open Source unter EUPL, keine Lizenzkosten; eigener kleiner Server oder günstiger Mietserver).
2. **Was man braucht** – Server oder Mietserver (VPS) mit Debian 13, mindestens 2 GB Arbeitsspeicher (docs/installation.md; empfohlen für Kern + 5 Module laut architektur.md: 2 vCPU, 4 GB), eine eigene Domain, eine Person, die einmal die Installation anstößt (ein Befehlsblock, Anleitung verlinkt); danach alles im Browser. Keine Preise und keine Anbieter nennen (nicht im Repo belegt); allgemein „kleiner Mietserver, wie ihn viele Anbieter günstig anbieten“.
3. **Eure Daten bleiben beim Verein** – Daten liegen auf dem eigenen Server, keine Cloud-Bindung, keine Tracker; Export jederzeit; Backups verschlüsselt, optional außer Haus (WebDAV); läuft weiter, auch wenn das Projekt ruht (Software liegt auf dem eigenen Server, Code offen unter EUPL).
4. **Was schon geht / was als Nächstes kommt** – ersetzt den bisherigen Stand-Kasten inhaltlich gleichwertig, aber sachlich-positiv: schon da = Kern und die fünf Module laufen auf einem Testsystem, installierbar ab **2026.12.3**, Module im Browser installieren, aktualisieren und zurücknehmen; als Nächstes = erste Erfahrungen in echten Vereinen (noch nicht erprobt – offen sagen), Wiederherstellen eines Backups im Browser (heute per Befehl, docs/backup.md), Teile des Transports Test → Produktion; Hinweis, dass sich Datenformate bis zur ersten stabilen Version noch ändern können. Link auf Fahrplan und Backlog bleibt.
5. **Wie VereinOS entsteht** – KI-Herkunft als transparenter Prozess: Jede Änderung beginnt mit einer schriftlichen Spezifikation, wird mit KI (Claude Code) gebaut, von mehreren getrennten Prüfungen (Sicherheit, Bedienung, Oberfläche, Code) begutachtet, mit automatischen Tests geprüft und vom Maintainer nachgeprüft und auf einer Test-VM ausprobiert. Nachlesbar im Repo: `factory/README.md` (Ablauf), `factory/backlog.md` (jeder gemergte Job mit Commit und Prüfhinweisen), `factory/nachpruefung.md`, `.claude/agents/` (Anweisungen der Prüfer). Annahme: Spec- und Review-Dateien je Job (`factory/jobs/`) sind nicht in Git – der Text darf das nicht behaupten.

Der Kasten „Keine Rechts- oder Steuerberatung“ bleibt unverändert, steht aber nach dem neuen Abschnitt. Fachbegriffe beim ersten Auftreten in Klammern kurz erklären (VPS, Domain, Passkey, Modul, Open Source). „Idee“, „Installation“, „Mitmachen“, „Lizenz“ bleiben darunter, inhaltlich unverändert.

**SECURITY.md** – unter „Lücken melden“ die Zusage „innerhalb von 72 Stunden“ ersetzen durch eine ehrliche Formulierung: VereinOS wird ehrenamtlich von einem Maintainer betreut; Eingangsbestätigung angestrebt innerhalb weniger Tage (Annahme: „in der Regel innerhalb einer Woche“), Behebung nach Schwere, ernste Lücken zuerst; keine garantierten Fristen. Ein Satz, warum das trotzdem trägt (koordinierte Offenlegung, getrennte Sicherheitsupdates, Updates mit Rückweg). Alles Übrige (Adresse, CRA, Release-Signatur, Fingerabdruck) bleibt Wort für Wort.

## Nicht im Umfang
Englische README, andere Dateien unter `docs/`, CONTRIBUTING.md, Wiki, Screenshots, Logos, Preisvergleiche, neue Zusagen zu Funktionen, die nicht im Backlog oder in docs stehen.

## Akzeptanzkriterien
1. `git diff --stat main` zeigt nur `README.md` und `SECURITY.md`.
2. Der neue Abschnitt steht vor „Idee“ und enthält die fünf Unterpunkte aus „Umfang“; „Installation“, „Mitmachen“ und „Lizenz“ sind inhaltlich unverändert vorhanden.
3. Jede Zahl im neuen Text (2 GB, 2 vCPU/4 GB, Debian 13, 2026.12.3, Modulanzahl) lässt sich in docs/installation.md, docs/architektur.md oder der bisherigen README belegen; keine Euro-Beträge, keine Anbieternamen.
4. Die Aussagen „noch nicht in einem echten Verein erprobt“ und „Datenformate können sich bis zur ersten stabilen Version ändern“ sind weiterhin enthalten, sachlich formuliert, nicht als Warnkasten.
5. „Wiederherstellen eines Backups im Browser“ steht unter „was als Nächstes kommt“, nicht unter „was schon geht“.
6. Der Abschnitt zur Entstehung nennt Spezifikation, mehrere Prüfungen, Tests und Nachprüfung durch den Maintainer und verlinkt nur Dateien, die in Git liegen (`git ls-files` prüfen); nicht `factory/jobs/`.
7. Alle relativen Links in beiden Dateien zeigen auf vorhandene Dateien/Anker (von Hand oder per Skript geprüft).
8. SECURITY.md enthält keine feste Stundenfrist mehr, nennt Ehrenamt und einen Maintainer, und Adresse, Fingerabdruck und Abschnitte CRA/Release-Signatur sind unverändert (`git diff` zeigt dort keine Änderung).
9. Keine Klarnamen, keine persönlichen E-Mail-Adressen; nur die bestehende Projektadresse in SECURITY.md.
10. `./scripts/check` ist grün.

## Sicherheit & Datenschutz
Keine Rechte- oder Datenänderung. Sicherheitsaussagen nur so stark, wie die Doku sie trägt (z. B. „Schlüssel zum Entschlüsseln der Backups liegt nie auf dem Server“ aus docs/backup.md); keine absoluten Versprechen („unhackbar“). Keine personenbezogenen Daten des Maintainers.

## Bedienung
Keine Oberfläche. Ton: Du-/Ihr-Form wie im Feature („eure Daten“) oder neutral – einheitlich im Abschnitt; kurze Sätze, ermutigend, kein Baustellenschild.

## Vorbild
Home Assistant und YunoHost beginnen ihre Startseiten mit Nutzen und Datenhoheit („your data stays at home“), Technik danach; das übernehmen wir in der Reihenfolge.
