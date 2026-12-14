# Wortwahl Funktion/Zugang – Etappe 1: Texte des Kerns aus Go und obere Leiste

## Ziel
Die Kern-Oberfläche (web/app) sagt schon „Funktion“ und „Zugang“, aber Einladungsmail, Auskunftsbericht, Verarbeitungsverzeichnis, eine Push-Mitteilung und die obere Leiste sagen noch „Konto“ und „Rolle“. Menschen lesen dann im selben Verein zwei Wörter für dieselbe Sache. Nach diesem Job spricht alles, was der Kern selbst erzeugt, die Sprache der Oberfläche, und ein Test hält das so. Kein Modul-Image ändert sich.

## Umfang
Inventar (Stand Worktree, Regeln wie `web/app/src/vocabulary.test.ts`; Englisch behält „role“/„account“, nur „admin“/„board“ für Rechtevergabe sind verboten):
1. `core/internal/i18n/locales/de.json` (en nur, wo eine Regel greift) – **ändern**:
   - `mail.invite.intro`/`introNoClub`: „dein Konto … anlegen“ → „deinen Zugang zu {{club}} einrichten“ / „deinen Zugang zu VereinOS einrichten“.
   - `dataexport.sections.core`: „(Konto, …)“ → „(Zugang, …)“; `dataexport.noAccount`: „Kein Zugang – nur Module, die Mitglieder auch ohne Zugang kennen …“.
   - `dataexport.sections.scoped_roles`, `dataexport.count.scoped_roles`: „Funktionen mit Geltungsbereich (Funktion und Abteilung)“.
   - TOM-Text „Rollen und Rechte: …“ → „Funktionen und Rechte: …“.
   - Push-Text zum Passkey eines Gasts: „unter Konto → Meine Helfer“ → „unter Mein Zugang → Meine Helfer“ (Menü `settings-menu.tsx`: `auth.account.title` „Mein Zugang“, darunter `helpers.menu`; beim Bau gegenprüfen).
   - **Lassen** (echter Vorstand/Verantwortlicher): `ropa.representation`, `dataexport.contactText`, `dataexport.sstatus.error`; en „board“ an denselben Stellen; `…admin` „For administrators: vos-core ingress …“ (Betreiber des Servers).
2. `core/internal/records/records.go` (Verarbeitungsverzeichnis, in der Oberfläche sichtbar) – nur `De`: „Konto/Kontos/Konten“ im Sinn von Zugang → „Zugang/Zugangs/Zugänge“ (≈ 65 Stellen), „Rolle(n)“ → „Funktion(en)“ (≈ 14). **Lassen:** „Vorstand“ als Empfänger/Erfasser beim Postfach und „Vorstandsmitglieder (§ 26 BGB)“ (wie Ausnahme `inbox.*`/`records.*` in web/app); Zusammensetzungen wie „Kontokennung“ → „Zugangskennung“ ändern, wo es um den VereinOS-Zugang geht. `En` bleibt.
3. `web/topbar/src/locales/de.json` `security`: „Konto und Sicherheit“ → „Zugang und Sicherheit“; `web/topbar/src/topbar.test.ts` Zeile ~638 anpassen. Die Module kopieren nur `web/topbar/package.json` ins Image (Dockerfile.inputs) – kein Digest ändert sich.
4. `core/cmd/vos-core/recover.go` `guestHint`: Menüpfad „(Konto → Meine Helfer → …)“ → „(Mein Zugang → Meine Helfer → …)“; Rest englisch und CLI-Wortwahl bleibt.
5. Goldene Dateien und Tests mit festen Texten nachziehen: `core/internal/invitemail/testdata/invite-de*.golden.txt`, `core/internal/dataexport/testdata/report-*-de.golden.html`, `core/internal/dataexport/sections_test.go:158`, `export_test.go:431`, `core/cmd/vos-core/dataexport_wiring_test.go:219` (falls betroffen), `records_test.go` falls Texte geprüft werden.
6. **Vokabeltest Go** neu: `core/internal/i18n/vocabulary_test.go` prüft alle Texte aus `locales/de.json` und `en.json` (rekursiv) mit denselben Mustern wie `docs/hilfe/vocabulary_test.go` (Kommentar: „match web/app/src/vocabulary.test.ts“), Ausnahmen je Schlüssel mit Begründung, veraltete Ausnahmen lassen den Test scheitern (gleiches Muster wie web/app). `core/internal/records/vocabulary_test.go` läuft per Reflection über alle `Text{De,En}` von `records.Core()` (bzw. der exportierten Quelle) mit denselben Regeln; Ausnahme „Vorstand“ nur für die benannten Postfach-/§‑26‑Einträge.
7. **Vokabeltest web/topbar:** `web/app/src/vocabulary.test.ts` zusätzlich über `web/topbar/src/locales/{de,en}.json` laufen lassen (Mindestanzahl je Datei getrennt, die Grenze `> 1000` gilt nur für web/app).
8. **Bewusst lassen:** technische Schlüssel und API-Felder (`role_key`, `role_name`, `account_id`, `accounts`, `roles`, JSON-Dateinamen im Export – die Spaltenköpfe der Exportdatei sind Schlüssel, die Oberfläche zeigt schon „Funktion“/„Zugangs-ID“), API-Fehler (nur Codes, Texte macht die Oberfläche), CLI-Ausgaben (`core/cmd/vos/*`, „role“), Entwicklerdoku (`docs/*.md` außer `docs/hilfe`, inkl. `docs/datenschutz/*`, `sdk/`), `core/cmd/vos-testcore` (Werkzeug für Modulentwickler), Logs, Kommentare, Modul-Manifeste (vorgeschlagene Funktion „Vorstand“ ist ein Funktionsname; „Konten“ in Rechte-Namen der Kasse sind Kassenkonten; MCP-Werkzeugbeschreibungen der Imkerei richten sich an KI-Anwendungen).

## Nicht im Umfang
Alles unter `modules/**` und `web/<modul>` (Etappen 2 und 3), Migrationen, Umbenennen von Bezeichnern/Routen (`/konto/sicherheit` bleibt), Übersetzungen außer de/en (Weblate), Entwicklerdoku.

## Akzeptanzkriterien
1. `./scripts/check` grün.
2. Einladungsmail de (mit und ohne Vereinsname) enthält „Zugang“ und kein „Konto“ – goldene Dateien zeigen es.
3. Auskunftsbericht de: „Kern: Grunddaten (Zugang, Mitgliedschaft, Prüfprotokoll)“, „Kein Zugang – …“, „Funktionen mit Geltungsbereich …“ – goldene Dateien und Tests angepasst.
4. Neuer Go-Vokabeltest scheitert, wenn man in `core/internal/i18n/locales/de.json` testweise „dein Konto“ oder „Rolle“ einfügt, und scheitert bei einer veralteten Ausnahme (Tabellentest der Prüffunktion wie in web/app).
5. Records-Vokabeltest grün; `records.Core()` enthält im `De`-Text kein `\bKont(o|os|en)\b` und kein „Rolle“ mehr, „Vorstand“ nur an den freigestellten Stellen.
6. Obere Leiste zeigt „Zugang und Sicherheit“; `pnpm test` in web/ grün, der web/app-Vokabeltest deckt web/topbar ab.
7. `git diff --stat main` zeigt keine Datei unter `modules/` oder `web/{finanzen,spenden,chat,beitraege,imkerei}`.

## Sicherheit & Datenschutz
Nur Texte; keine Rechte, Daten, Löschfristen oder Modulgrenzen ändern sich. Das Verarbeitungsverzeichnis ändert nur die Wortwahl, nicht Inhalt, Zweck oder Fristen – beim Umformulieren keine Aussage verschieben. Keine personenbezogenen Daten in Tests außer den vorhandenen Beispielwerten.

## Vorbild
Eigenes: `web/app/src/vocabulary.test.ts` und `docs/hilfe/vocabulary_test.go` (Ausnahmen mit Grund, veraltete Ausnahmen scheitern).

## Später
- **Etappe 2 – Vereinskasse** (`web/finanzen` ≈ 66 × „Rolle“, 4 × „Verwaltung → Rollen/Konten“, „Rollenverwaltung öffnen“, 16 × „Vorstand“ als Rechtevergabe → „Administration“, en 16 × „board“; Go-Texte in `modules/finanzen/internal/approvalnotice`, `api/scope.go` (Mitteilungen), `api/records.go`): Modul finanzen 2026.11.78 → neue Version, neues Image/Digest, Katalog. Danach `keptPhrases` der Kasse in `docs/hilfe/vocabulary_test.go` entfernen und Hilfe-Zitate angleichen; Vokabeltest auf `web/finanzen` ausdehnen (Ausnahmen für Kassen-/Bankkonto per Muster).
- **Etappe 3 – übrige Module:** spenden 2026.11.20 (`settings.role`/`roleHint`, `unknown_role`, „Vorstand“ in roleHint, `api/records.go`; Hilfe-keptPhrase entfernen), chat 2026.11.10 (≈ 15 × „Rolle/Rollengruppe“ → „Funktion/Gruppe für eine Funktion“, `internal/vos/records.go`), beitraege 2026.11.24 („mit deinem Konto protokolliert“, 2 × „frag den Vorstand“ nach Recht), imkerei 2026.11.21 (Konto = Zugang in Offline-Warteschlange ≈ 10 Texte, „Konto → Meine Helfer“; die stand-eigene „Rolle“ Ansehen/Bearbeiten → „Freigabe“, `api/vos.go`-Records). Je Modul neue Version, Image, Katalog. Danach Vokabeltest auf alle `web/*/src/locales` (gemeinsame Regeln, Ausnahmen je Modul).
- E2E-Specs mit Modultexten (`web/e2e/flows/finanzen*`, `chat/sprache`, `imkerei/freigaben`, `beitraege/mandat`) in der jeweiligen Etappe nachziehen.
- `docs/datenschutz/*.md` spiegeln die Records-Texte noch mit „Konto“ – als Entwicklerdoku bewusst gelassen; bei Bedarf eigener Doku-Job.
