# Modul Imkerei

Bestandsführung für Imkerinnen und Imker. Entsteht aus [Stockkarte](https://codeberg.org/oerm/stockkarte) (TypeScript: NestJS, React, Prisma).

Schritte zur Übernahme (siehe `factory/backlog.md`):

1. Anmeldung über den Kern (OIDC) statt eigener Konten; Better Auth wird OIDC-Client.
2. Halter und Helfer aus den Mitgliedern des Kerns (`core.members.read`), nicht doppelt gespeichert.
3. Rechte `imkerei.*` aus dem Kern statt eigener Admin-Rollen.
4. Pflicht-Endpunkte `/vos/health`, `/vos/export`, `/vos/erase`, `/vos/records`.
5. Oberfläche hinter dem Ingress des Kerns (Pfad-Präfix), Design-Tokens aus `web/ui`.
6. Transportweg, MCP und KI-Aufrufe wandern in den Kern (Supervisor, MCP-Gateway, KI-Gateway).

Bis dahin läuft Stockkarte eigenständig weiter.
