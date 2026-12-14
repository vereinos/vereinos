## Runde 1
Status: FERTIG
Commits: 5525a80a testcore: serve group fixture pages on the host of finanzen under test

Ursache (reproduziert mit `./scripts/browsercheck --module finanzen --flow sdk/group`, Exit 1, 0/4, Bericht `.cache/browsercheck/20261126T140035Z` im Worktree): Ist `finanzen` das Modul unter Prüfung, behält es seinen Host `finanzen-test2345`, und die Gruppenseiten der Vorlage (`/group/`, `/group/bericht`) zeigen auf diesen Host – dort antwortete aber das echte Modul (401 auf `/api/me`, keine Überschrift „Kassenbericht“). Der K-F1-Build meldete `--module finanzen --flow sdk/group` in Runde 1 als grün; erst Runde 2 (de1de241) fügte den Schritt „Kassenbericht“ hinzu, der den Anker-Host betritt, und lief danach nur noch mit dem Standardmodul. Bis dahin besuchte der Ablauf nur den Host `gruppentest`, deshalb fiel die Lücke nicht auf. Am Kern und an den Modulen hat sich seitdem nichts geändert.

Behebung (nur Testkern): Ist das Modul unter Prüfung der Namensvetter einer Vorlage, baut `New` einen zweiten Ingress-Proxy (`groupProxy`) für denselben Host mit dem Upstream der Prüfseiten. `Handler` schickt Anfragen an den Host des Moduls unter dem Ingress-Pfad der Vorlage (`/group/…`) dorthin, alles andere wie bisher an das Modul. Weil die Prüfseite ihr Stylesheet unter `/nav.css` lud (2. Lauf: 404/MIME/CSP-Befunde am Anker-Host), liefert die Prüfseite es jetzt auch unter `/group/nav.css` und verweist darauf. Fixtures, Ablauf und `scripts/browsercheck` bleiben unverändert; die feste Gruppe `finanzen` im Kern ebenso.

Geändert:
- `core/cmd/vos-testcore/testcore.go` – `groupProxy`/`groupPath`, Weiche in `Handler`, `isModuleHost`, `Close` schließt beide Proxys.
- `core/cmd/vos-testcore/selftest.go` – Route `GET /group/nav.css`, damit die Prüfseite am Anker-Host nur `/group/…` braucht.
- `core/cmd/vos-testcore/group.go` – Stylesheet `/group/nav.css`, Kommentar zum Verhalten mit `finanzen` unter Prüfung.
- `core/cmd/vos-testcore/group_test.go` – `TestGroupFixturesWithTheAnchorUnderTest` prüft tabellarisch: `/group/`, `/group/bericht` (auch Host in Großbuchstaben) → Prüfseite, `/group/fehlt` → 404, `/` und `/groupe` → Modul, `/group/nav.css` → CSS. Ohne die Änderung an `testcore.go` scheitert der Test.
- `docs/browserpruefung.md` – Abschnitt Menügruppe beschreibt das Verhalten unter `--module finanzen` (AK 5), Zeile `sdk/group` nennt den Schritt „Kassenbericht“.

Prüfungen:
- `./scripts/check` – grün (`# fail 0`, `# skipped 0`; vorher `pnpm install --frozen-lockfile` im Worktree, sonst überspringt check den Web-Teil).
- `./scripts/browsercheck --module finanzen` – grün, 28/28 inkl. `sdk/group` in allen vier Projekten (`20261126T140504Z`). (AK 1)
- `./scripts/browsercheck` – grün, 120/120, 148 Tests (`20261126T140641Z`). (AK 2)
- `./scripts/browsercheck --module spenden` – grün, 36/36 (`20261126T141238Z`). (AK 2)
- `./scripts/browsercheck --core` – grün, 156/156, 248 Tests (`20261126T141534Z`). (AK 3)
- Alle Läufe nacheinander, keine Zeitüberschreitung, keine Wiederholung nötig.

Review-Punkte: – (Runde 1)

Hinweise für Reviewer:
- Nur das Testkern-Image der Browserprüfung ist betroffen (kein Release-Bestandteil); kein Produktivcode, kein Modul, nichts unter `packaging/`.
- Annahme: Das echte Modul `finanzen` bietet unter `/group/` nichts an (geprüft per grep). Ein künftiges Modul mit `provides.group` (F9) unter eigener ID kollidiert nicht; nur ein Modul mit der ID einer Vorlage bekommt die Weiche. Steht in `docs/browserpruefung.md`.
- Der zweite Proxy ist bewusst ein eigenes `ingress.New`, damit Identitäts-Header, CSP und Fehlerseiten genauso entstehen wie bei den anderen Prüfseiten, ohne `core/internal/ingress` anzufassen.
