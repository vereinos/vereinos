## Runde 1
Status: FEHLGESCHLAGEN
Commits: 17740281 spenden: join menu group "Finanzen", suggest role kassenpruefer
Geändert:
- modules/spenden/module.json – Version 2026.11.19, Rollenvorschlag `kassenpruefer` (nur `spenden.lesen`, Name wie in finanzen), `provides.group` finanzen mit „Spenden“ `/`, `drop`, order 10.
- web/spenden/src/components/app-nav.tsx – `MENU_GROUP = 'finanzen'`, `group` am `<vos-nav>` und im JSX-Typ.
- web/spenden/src/lib/nav.ts – `NAV_ICONS` als Liste (Typ `NavIcon` daraus), um `drop` ergänzt, damit der Vitest das Symbol zur Laufzeit prüfen kann.
- web/spenden/src/group.test.tsx – neu: Manifest/`app.name`, Rollenvorschlag gegen finanzen-Manifest, `group="finanzen"` auf allen 10 Seiten, kein Menü ohne `spenden.lesen`, Ersetzen von `/` durch „Spenden“ und `aria-current` auf `/` und `/donors` mit dem echten `<vos-nav>`.
- web/spenden/package.json, web/pnpm-lock.yaml – `@vereinos/topbar` als Workspace-devDependency (wie web/finanzen) für den echten `<vos-nav>` im Vitest; keine externe Abhängigkeit. Das Dockerfile von spenden kopiert web/topbar/package.json schon.
- web/e2e/flows/spenden/steps.ts – `menu()` über `vos-nav[group="finanzen"]`, `GROUP`/`GROUP_TEST`; `signIn` und `openMenuEntry` warten, bis das Menü „Finanzen“ heißt (sonst Wettlauf mit dem Umsortieren); Startseite über `app.name` statt `nav.donations`.
- web/e2e/flows/spenden/einrichtung.spec.ts, bestaetigung.spec.ts, mine.spec.ts – nur Menü-Stellen angepasst („Zuwendungen“ heißt im Gruppenmenü „Spenden“; „Bestätigungen“ liegt unter „Mehr“; „kein Menü“ prüft `vos-nav`).
- web/e2e/flows/spenden/gruppe.spec.ts – neu (AK 5), mit `pageFetch` für `/api/me` (`self`).
- modules/spenden/README.md – Rechte-Tabelle um Kassenprüfer, Abschnitt „Menügruppe und Kernversion“ mit Satz für den Release-Hinweis.
- docs/hilfe/{de,en}/spenden.md – Punkte „Menü Finanzen“ und „Kassenprüfung“ im Abschnitt Vereinskasse; dafür zwei Absätze unter Einstellungen zusammengelegt, beide Seiten bleiben bei 60 Zeilen.
Prüfungen:
- ./scripts/check – grün („✓ all checks passed“, „# skipped 0“, Modul-Manifeste geprüft).
- ./scripts/browsercheck --module spenden – rot, Exit 1, 44/48 (.cache/browsercheck/20261130T134318Z). Alle Abläufe spenden/* einschließlich spenden/gruppe in allen 4 Projekten grün, sdk/nav und sdk/selfservice grün. Rot ist nur **sdk/group** (alle 4 Projekte): Das Menü der Prüfseite zeigt jetzt richtig „Kassenbuch, Kassenbericht, Gruppentest, **Spenden**, Notizen“; der Ablauf `web/e2e/flows/sdk/group.spec.ts` erwartet aber nur die Seiten der Vorlagen (er kennt außer `--module finanzen` kein Modul der Gruppe).
Woran es scheitert: Die nötige Anpassung liegt in `web/e2e/flows/sdk/group.spec.ts`, außerhalb des freigegebenen Umfangs (Manifest, web/spenden, flows/spenden/gruppe.spec.ts, README, Hilfe). Mein Versuch, die Datei zu ändern, wurde abgelehnt; ich habe sie nicht geändert. Vorschlag (klein, gilt auch für beitraege B9-ii): eine Tabelle der Gruppen-Seiten des geprüften Moduls (`spenden: { name: 'Spenden', pages: { Spenden: `${env.moduleURL}/` } }`), mit „Gruppentest“ nach Name sortiert hinter die Ankerseiten einreihen; `labels` und `hrefs` daraus bilden. Für spenden bleiben es 5 Ziele, kein „Mehr“.
Review-Punkte: – (Runde 1)
Hinweise für Reviewer:
- Mit den Vorlagen des Testkerns hat das Gruppenmenü unter spenden 9 Ziele: die 4 Gruppenseiten in der Leiste, alle eigenen Einträge unter „Mehr“ (Fotos: screenshots/spenden/gruppe/*/menugruppe/02-…mehr.png, 03-menu-mit-gruppe.png). In echten Installationen mit Kasse + Spenden sind es Kassenbuch, Spenden, Spender, Bestätigungen, Mehr.
- docs/datenschutz/spenden.md unverändert: Die Empfänger-Spalte nennt Rechte, nicht Rollen; „Betroffene“ nennt nur Konten, die schreiben.

## Runde 2
Status: FERTIG
Commits: 0e632fbc Merge branch 'main' into factory/spenden-s7-ii-gruppe-7af9 · 43fa8b8a spenden: document what the auditor reads, group flow with spenden
Geändert:
- Merge mit main (B9-ii) ohne Konflikte; `pnpm install` danach „Already up to date“, Lock unverändert.
- web/e2e/flows/sdk/group.spec.ts – `memberPages` mit Namen je Modul, Eintrag `spenden` ergänzt; Modul und „Gruppentest“ werden wie im Kern nach dem Namen in Kleinbuchstaben sortiert („Beiträge“ vor, „Spenden“ hinter „Gruppentest“). Die Änderung ging diesmal durch.
- docs/browserpruefung.md – Zeile `spenden/gruppe` neu, Zeile `sdk/group` um `--module spenden` ergänzt.
- docs/hilfe/{de,en}/spenden.md – Punkt „Kassenprüfung“/„Audit“ vollständig (siehe Liste unten), Übernahme erweitert eine bestehende Rolle für alle Inhaber, Verwaltung sieht die Zahl der Inhaber vorher; je 60 Zeilen.
- modules/spenden/README.md – Punkt „Rollenvorschlag Kassenprüfer“ mit jeder lesenden Route und ihren Daten, Erweitern bestehender Rollen, was verschlossen bleibt.
- docs/datenschutz/spenden.md – Absatz „Empfänger, Rollenvorschlag (S7-ii)“.
- modules/spenden/internal/api/rolehints_test.go – neu: `TestManifestRoleHints` (alle vier Vorschläge, Name von `kassenpruefer` aus finanzen) und `TestRolesDocumented` (Routen mit `spenden.lesen` genau = `readRoutes`, jede im README genannt; Kernaussagen in Hilfe de/en, README, Verarbeitungsverzeichnis; Hilfe ≤ 60 Zeilen).
Routen mit `spenden.lesen` (aus `routes()` in modules/spenden/internal/api/server.go) und ihre personenbezogenen Daten:
- `GET /api/settings` – Vereinsdaten mit Name der unterzeichnenden Person (`signer_name`), Rolle für Hinweise, Stand von Sicherung und Wiederherstellung.
- `GET /api/exemptions`, `GET /api/exemptions/status` – Bescheide und ihr Zustand, ohne Personenbezug.
- `GET /api/donors`, `GET /api/donors/{id}` – Art; externe Spender mit Namen im Klartext und nur Postleitzahl und Ort (Straße nie); Mitglieder nur als Pseudonym (`member`), in der Oberfläche „Mitglied“ – Namen lädt die Seite nur mit `spenden.verwalten` aus `GET /api/members`; Sperrvermerk, Anlegedatum, Zahl der Zuwendungen.
- `GET /api/donations` – je Spender Tag, Betrag, Zahlart, Zweckbindung (Freitext), Antworten zu Gegenleistung und Pflichtzahlung, Storno mit Grund-Code, Herkunft (Import), Abdeckung („Bestätigt Nr. …“/Nachweis); bei Sachspenden entschlüsselt Bezeichnung, Alter, Zustand, Kaufpreis, Grundlage und Notiz der Wertermittlung (mögliche Art.-9-Daten).
- `GET /api/receipts` – Nummer, Art, Spender, Tag, Betrag, Zustand, Herkunft der Anschrift, Prüfwert-Anfang, Ersatzbezug; kein Doppel, kein Empfänger.
- `GET /api/receipts/numbers`, `GET /api/receipts/numbers/print` – Nummernliste mit Tag, Art, Zustand, Betrag, Ersatzbezug, Lücken, Zustand der Kette; als Druckseite; keine Namen.
- `GET /api/simple-proofs` – Zuwendung, Spender, Tag, Prüfwert-Anfang; kein Inhalt.
- Nur mit Sitzung (nicht über die Rolle): `GET /api/me`, `GET /api/my`, `POST /api/my/receipts/{id}/copy` – eigene Daten.
- Keine CSV-Ausgabe. Verschlossen: `GET /api/donors/{id}/address`, alle Vorschauen, Ausstellen, Drucke und Zweitschriften (`spenden.bestaetigen`), `GET /api/members` und Import (`spenden.verwalten`), Einrichtung (`spenden.einrichten`), jedes Schreiben.
- Rollen-Übernahme (core/internal/modules/rolehints.go): Gibt es `kassenpruefer` schon, ist der Zustand `extend`; der Katalog nennt `holders`, die Übernahme ergänzt die Rechte der bestehenden Rolle, alle Inhaber haben sie sofort.
Prüfungen (auf 43fa8b8a):
- ./scripts/check – grün („✓ all checks passed“, „# skipped 0“).
- ./scripts/browsercheck --module spenden – grün, Exit 0, 48/48 (je Projekt 12/12), 52 Tests bestanden plus der absichtlich gescheiterte Selbsttest; sdk/group grün; keine `networkidle`-Hinweise; Ordner .cache/browsercheck/20261130T151811Z, 108 s.
Review-Punkte: – (keine Reviews zu Runde 1; Auftrag des Koordinators umgesetzt)
Hinweise für Reviewer: Version bleibt spenden 2026.11.19. Kein Server-Code geändert; der neue Go-Test liest nur `routes()` und die Texte.
