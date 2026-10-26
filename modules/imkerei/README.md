# Modul Imkerei

Bestandsführung für Imkerinnen und Imker. Entsteht aus [Stockkarte](https://codeberg.org/oerm/stockkarte) (TypeScript: NestJS, React, Prisma).

Entscheidung 2026-10-26: Das Backend entsteht **neu in Go** (wie Kern und Chat), mit Stockkarte als fachlicher Vorlage für Datenmodell, Regeln und Nachweise. Die React-Oberfläche von Stockkarte wird übernommen und entschlackt. Was der Kern schon kann, baut das Modul nicht nach: Konten und Anmeldung (OIDC des Kerns), Mitglieder, Rechte (`imkerei.*`), Mail, Benachrichtigungen, KI-Gateway, Backup, Transportweg, Monitoring.

Etappen (siehe `factory/backlog.md`):

1. Go-Backend mit Anmeldung über den Kern, Haltern und Helfern aus den Mitgliedern, Pflicht-Endpunkten; Stände, Völker, Durchsichten, Behandlungen, Bestandsbuch.
2. Oberfläche aus Stockkarte, entschlackt, mit Design-Tokens aus `web/ui` und der oberen Leiste des Kerns.
3. Lager, Honig, Verkauf, alle Nachweise, Kalender, Königinnen, Ernten.
4. KI-Funktionen über das KI-Gateway des Kerns; Umzug bestehender Stockkarte-Daten.

Bis dahin läuft Stockkarte eigenständig weiter.
