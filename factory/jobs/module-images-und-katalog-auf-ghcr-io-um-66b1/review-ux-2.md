# UX-Review Runde 2
Geprüft nur Texte (Commit c15972936): `docs/installation.md` Abschnitt „Modul-Images veröffentlichen (Maintainer)“ samt Verweisen (Zeilen 478, 508, 513) und „Für den Release-Lauf (gilt ab Runde 2)“ in `build.md`. Sicht: Maintainer ohne Docker-Erfahrung.

## Stand der Befunde aus Runde 1
Alle neun sind behoben: Login mit erwarteter Ausgabe und dem Hinweis, dass beim Einfügen nichts erscheint. Die Prüfschleife steht im eigenen Block, nennt den Fundort der Modulversion und zeigt die erwartete Ausgabe. Beim Paketnamen-Tippen, bei ausgegrautem „Public“ und beim späten Erscheinen des Pakets gibt es Hinweise. `not found` ist als normal erklärt, bei `denied` steht der Weg inklusive SSO. `docker logout` hat seine Ausgabe. Es gibt eine Fehlerzeile `PROBLEM (digest none, 0 platforms)`. Der `cp`-Befehl steht in `build.md` Schritt 7. Dazu kommt ein Verweis statt der langen Liste. Je Block ein Befehl, Reihenfolge Token → Login → Release → öffentlich → Logout → Prüfung → Token löschen ist lückenlos.

## Befunde
1. [niedrig] installation.md Abschnitt „Modul-Images veröffentlichen“ – Er endet mit „Token löschen“. Der Schritt „Pins übernehmen“ (`cp dist/<version>/module-images.json packaging/module-images.json`, PR, vor `scripts/catalog-sign` mergen) steht nur in `build.md` Schritt 7. In installation.md erscheint er nur beiläufig in der langen Liste (Zeile 509). Wer nur diesen Abschnitt befolgt, übersieht ihn. → Als Schritt 7 mit dem `cp`-Block übernehmen oder am Ende des Abschnitts auf Signieren und Pins verweisen.
2. [niedrig] installation.md Schritt 1 – Der Satz „Nutzt die Organisation Single Sign-On …“ klebt ohne Leerzeile am letzten Listenpunkt und wird in Markdown als dessen Fortsetzung dargestellt (Nachbar-Punkt „Nach dem Hochladen sofort abmelden“). → Leerzeile davor einfügen.
3. [niedrig] Schritt 2 – „Enter, dann Strg+D“ gilt für Linux, macOS und Git Bash. Ohne Hinweis kann es in anderen Windows-Terminals scheitern (dort Strg+Z). Es fehlt auch ein Satz für den Fall, dass die Anmeldung scheitert (`Error response from daemon … unauthorized`, `Cannot connect to the Docker daemon`). → Ein Satz: „Bei einer Fehlermeldung: Docker gestartet? Token richtig kopiert, nicht abgelaufen?“
4. [niedrig] Schritt 3 – Es fehlt ein Hinweis auf die Dauer („mehrere Minuten, Fenster offen lassen“) und darauf, dass `<version>` ein Platzhalter ist, im Gegensatz zu `build.md` mit festem `2026.12.5`. Der Satz „Ein solches `not found` sieht man nur, wenn man selbst nachsieht …“ ist verschachtelt und verwirrt eher. → Kürzen: „Sie sehen davon normalerweise nichts.“
5. [niedrig] Schritt 5 – Die Schleife setzt `release=2026.12.5` fest und nimmt das Layout `  "version": "…",` in `module.json` an. Bei anderer Release-Version oder anderem Format erscheint `PROBLEM (digest none, …)`, obwohl alles stimmt. → Hinweis „`release` an die Version anpassen“ ergänzen.
6. [niedrig] build.md Schritt 5 – Der Fall „anderer Digest als in `dist/`“ (nicht signieren) steht nur in installation.md, nicht in der Kurzliste. → Einen Halbsatz ergänzen.

## Positiv
- Ein Befehl je Block, jeweils mit erwarteter Ausgabe.
- Ehrlicher Text zum `repo`-Bereich des Tokens: eintägige Laufzeit, nur über `--password-stdin`, sofort löschen.
- Fehlerwege sind benannt: `denied`, `unauthorized`, SSO, graues „Public“, privates Paket, abweichender Digest.
- Kein Befehl braucht Docker-Wissen über das Kopieren hinaus.

Urteil: OK
