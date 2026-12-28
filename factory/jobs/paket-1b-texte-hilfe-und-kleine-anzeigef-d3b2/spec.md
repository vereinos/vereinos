# Paket 1b: Texte, Hilfe und kleine Anzeigefehler

## Ziel
Vereinsleitungen stolpern über Texte, die etwas Falsches sagen oder den nächsten Schritt verschweigen (acht Zeilen im Backlog, Issue 48, ein Befund aus Job 1a). Danach sagt jede dieser Stellen, was los ist und wie es weitergeht. Es ändern sich nur Texte, Hilfe, Anleitungen und Anzeige.

**Horst-Probe:** Horst ist Lehrer, ehrenamtlich Vorsitzender und ohne IT-Kenntnisse. Er will die Vereinsfarbe ändern, ohne zu fürchten, neu anzufangen, einem Imker Helfer erlauben und wissen, was bei „Braucht eine neuere Version“ zu tun ist. Jeder dieser Wege steht ohne Vorwissen und ohne Serverbefehl in der Oberfläche oder Hilfe; für den Server steht da, wen er bitten soll.

## Umfang
Alle Oberflächen- und Hilfetexte in de + en (nur diese Sprachen sind wählbar).

1. **Modul braucht neueres VereinOS (#33).** An installierten Modulen gibt es Satz und Link schon (`TooNewHint`).
   - Hinzufügen: `TooNewList` (`module-catalog.tsx`) bekommt unter dem Hinweis den Link „So aktualisierst du VereinOS“ (`modules.tooNew.link`) auf `/hilfe/kern-update#einzelner-server`. `TooNewHint` zeigt künftig auf denselben Abschnitt.
   - Reiter „Updates“ (`module-updates.tsx`): Stehen im schon geladenen `tooNew` neuere Versionen **installierter** Module (gleiche ID und gleicher Herausgeber), erscheint je Modul ein Satz („Für {{name}} gibt es Version {{version}}. Sie braucht eine neuere Version von VereinOS.“) mit demselben Link. „Alles aktuell“ (`modules.updates.none`) steht dann nicht daneben. Der Zähler am Reiter bleibt unverändert.
   - Hilfe `kern-update.md`: neuer Abschnitt „Ein einzelner Server“ `{#einzelner-server}`, vor dem Transport-Ablauf: unter Verwaltung → System nachsehen, Backup prüfen, die Person bitten, die den Server betreut (Link zur Installationsanleitung), danach die Version unter Verwaltung → Verein prüfen. Die Einleitung gilt nicht mehr nur für Transporte. `module.md` verweist darauf.
   - `docs/installation.md`, „Update“: vorn ein kurzer Weg mit dem `get.sh`-Befehl der neuen Version, mit der erwarteten Ausgabe aus Punkt 6. Der ausführliche Weg bleibt.
2. **Kachel „Verein einrichten“** (`admin-club.tsx`), nur Texte: Ist der Assistent erledigt (`done` aus `useClubWizard()`), heißt die Kachel „Angaben zum Verein ändern“ / „Change club details“, die Beschreibung sagt, dass sich die Einrichtung öffnet, die bisherigen Angaben eingetragen sind und nichts neu angelegt wird (vorher am Code prüfen, dass das stimmt). Sonst wie heute. Ziel und Verhalten bleiben unverändert; keine neue Seite, keine zweite Kachel. `clubWizard.skipHint`, `clubWizard.resume.dismissed` und `docs/verein.md` nur anpassen, wo sie den Kachelnamen nennen.
3. **Weitere Zugänge** (`accounts.list.intro`): ergänzen um „Gäste lädt ein Mitglied unter Profil und Einstellungen → Meine Helfer ein. Hier kannst du sie sperren, löschen oder Auskunft geben.“ Derselbe Hinweis in `gaeste.md#verwaltung`.
4. **„Helfer einladen“ nur als Hilfe.** `gaeste.md`: neuer Abschnitt „Mitgliedern das Einladen erlauben“ `{#erlauben}`: Gäste zulassen, eigene Funktion anlegen, Recht „Gäste und Helfer einladen“ wählen, speichern, dann mit einer Gruppe verbinden oder einzeln vergeben. Verweis aus `rollen.md`.
5. **Neue Hilfeseite `imkerei-helfer.md`** „Helfer in der Imkerei, Schritt für Schritt“ aus Sicht der Halterin. Teil 1 macht die Verwaltung (Verweis auf Punkt 4), Teil 2 die Halterin: unter Meine Helfer einladen, am Stand unter **Helfer** auf **Helfer hinzufügen**, Person wählen, Freigabe **Ansehen** oder **Bearbeiten**, wieder entfernen. Dazu: Gäste bekommen keine Funktionen, ihre Rechte kommen nur aus Freigaben im Modul. In `HELP_PAGES` (`web/app/src/lib/help.ts`) eintragen, verlinken aus `gaeste.md`, `rollen.md`, `imkerei.md` (alle unter `docs/hilfe/`). Bezeichnungen mit der Oberfläche der Imkerei abgleichen.
6. **`get.sh` und `install.sh` beim Update.** `install.sh` merkt sich vor `apt-get`, ob `vereinos` schon installiert war und in welcher Version.
   - War es installiert, wurde in diesem Lauf keine Adresse neu gesetzt und gibt es keinen Einmal-Code: kurzer Schluss „Aktualisiert auf <Version>“ (bei gleicher Version „VereinOS <Version> ist schon installiert“), dazu „Öffne VereinOS wie gewohnt im Browser“, mit Adresse, wenn `public_url` https ist. Kein DNS-Block, keine DNS-Rückfrage, kein Tunnel, kein „Kein Einmal-Code“, keine „Nächsten Schritte“.
   - Läuft `vos-core` danach nicht, steht dort statt der Erfolgsmeldung der Hinweis auf `journalctl -u vos-core`. Exit-Codes bleiben.
   - Erstinstallation, neu gesetzte Domain und noch offene Einrichtung (Einmal-Code vorhanden) zeigen weiter die heutigen Texte.
   - Die vorhandene Adresse dient bei `--yes` nur der Anzeige. Sie darf nicht in den Zweig laufen, der `public_url`, `tls` oder `trusted_proxies` setzt.
   - `get.sh` sagt „noch keine Domain“ nur, wenn `public_url` keine https-Adresse ist.
7. **Modul hinzufügen, Zeitangabe:** `modules.wizard.duration` heißt „Das Hinzufügen dauert meist 1–2 Minuten, du kannst die Seite dabei verlassen.“ / „Adding usually takes 1–2 minutes; …“. Der Hinweis „bis zu 5 Minuten“ bleibt.
8. **Abnahme-Anleitung und Terminal.** `docs/abnahme-debian-vm.md`, Schritt 7.5: `vos version` statt `vos status`. Schritt 9 ist schon erledigt. Neue Hilfeseite `terminal.md`: wofür das Terminal da ist, wie man es verlässt, die wichtigsten Befehle mit je einem Satz, und dass `vos help` alle Befehle auf Englisch zeigt. In `HELP_PAGES` eintragen, Link auf der Terminal-Seite (`admin-terminal.tsx`).
9. **Horst (#48).** `docs/projektfuehrung.md`, „Feste Regeln“: Jede Entscheidung wird an Horst gemessen (erfundene Figur; Lehrer, ehrenamtlich Vorsitzender, keine IT-Kenntnisse; das Projekt will Arbeit abnehmen, nicht machen), jede Spec enthält eine Horst-Probe: Was will Horst tun, schafft er es ohne Hilfe, was nehmen wir ihm ab? `factory/README.md`, „Regeln“: ein Satz mit Verweis dorthin.
10. **`vos import`** (`core/cmd/vos/import.go`, `editColumns`): „…, such as email if the club has it turned on“. Weicht `docs/import.md` davon ab, dort angleichen.

## Nicht im Umfang
- Rechte, gespeicherte oder nach außen gehende Daten, Endpunkte, Abhängigkeiten, `.claude/`, `modules/`.
- Neue Funktionsvorlage in `core/internal/roles/templates.go`.

## Akzeptanzkriterien
1. Test Katalog: Mit `too_new` steht der Link auf `/hilfe/kern-update#einzelner-server`, ohne `too_new` nicht (de + en).
2. Test „Updates“: Ein installiertes Modul mit neuerer Version in `too_new` zeigt Satz und Link und kein „Alles aktuell“. Ein nicht installiertes Modul oder ein anderer Herausgeber zeigt nichts.
3. Test `admin-club`: Bei `done` steht „Angaben zum Verein ändern“, sonst „Verein einrichten“.
4. `accounts.list.intro` nennt in de + en den Weg über „Meine Helfer“.
6. Die neuen Seiten und Abschnitte gibt es in de + en, höchstens 60 Zeilen je Seite. Alle Links und Anker bestehen die Tests in `docs/hilfe`.
7. Tests `install.sh`: (a) Update mit https-Adresse und `--yes`: „Updated to …“ mit Adresse, ohne „No web address“, „ssh -L“, „No one-time code“ und DNS-Block, kein `config set`; (b) Update ohne Domain: kein Tunneltext; (c) Update mit neu übergebener `--domain`: DNS-Block bleibt; (d) installiert, aber noch nicht eingerichtet: Einmal-Code erscheint; (e) `vos-core` läuft nicht: keine Erfolgsmeldung; (f) die Tests der Erstinstallation bleiben unverändert grün. Deutsch und Englisch.
8. Tests `get.sh`: Mit gesetzter https-Adresse und `--yes` fehlt „no domain yet“, ohne Adresse steht es da.
9. In der Zusammenfassung des Modul-Assistenten steht „Das Hinzufügen dauert …“ (Test angepasst).
10. `vos status` kommt in `docs/` nicht mehr vor. Die Terminal-Seite verlinkt ihre Hilfe (Test).
11. „Horst“ steht in `docs/projektfuehrung.md` und `factory/README.md`.
12. `./scripts/check` und `./scripts/browsercheck --core` sind grün; `git diff main --stat` zeigt nichts unter `modules/`, `.claude/` oder `sdk/`.

## Sicherheit & Datenschutz
Keine neuen Rechte, Daten, Fristen oder Endpunkte. `install.sh` schreibt beim Update keine Konfiguration, die nicht ausdrücklich verlangt wurde, und gibt den Einmal-Code weiter nur im Terminal aus. Signatur- und Prüfsummenprüfung in `get.sh` bleiben unberührt.

## Bedienung
Alle Texte über i18n, einfache kurze Sätze, keine Serverbefehle in der Oberfläche; Ausnahme ist die Terminal-Hilfe für Fachleute. Wörter: Funktion, Zugang, Administration. Die Kachel bei 360 px und am Computer, hell und dunkel, mit Tastatur prüfen; die Überschrift bekommt beim Öffnen den Fokus.

## Später
- Zertifikat sofort bestellen statt bis zu 5 Minuten zu warten: ändert das Verhalten des Kerns und den Verkehr nach außen, steht in der Zeile „Wartezeit sichtbar machen und verkürzen“.
- Ausgabe von `vos help` auf Deutsch: Die Sprache müsste erst in den Terminal-Container gelangen, das ist eine neue Funktion.
- Horst-Probe als fester Abschnitt der Spec-Vorlage: liegt unter `.claude/`, braucht die Freigabe des Maintainers.
- Imkerei nennt den Weg noch „Mein Zugang → Meine Helfer“ statt „Profil und Einstellungen“: Text unter `modules/`, gehört in die nächste Modulversion.
- Eigene Seite „Angaben ändern“ mit Speichern und Abbrechen, dazu „Einrichtungsassistent wiederholen“: neue Oberfläche, kein Textfehler; späteres Paket.
