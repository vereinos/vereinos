# UX-Review Runde 2
Geprüft: Commit 0d360762 (docs/hilfe/de+en finanzen-abschluss.md, closing.tsx nur Klassen), build.md "Runde 2", Befunde 1 und 2 aus review-ux-1.md, Menünamen in web/app/src/locales/{de,en}.json.

## Befunde
1. [behoben] Befund 1 (Ort fehlt) – Die Hilfe nennt jetzt "Verwaltung → Verein → Verein einrichten", Schritt "Dein Verein", Feld "Name des Vereins". Die Begriffe stimmen mit den Texten der Oberfläche überein (clubWizard.menu, .club.title, .club.nameLabel; en: "Set up the club", "Your club", "Name of the club"). Der Satz sagt auch, was bei fehlendem Namen zu tun ist ("bitte die Administration, das zu prüfen").
2. [behoben] Befund 2 (Klammersatz) – Der Satz mit "Kern-Release" und "2026.11.14" ist weg. Jetzt steht dort "Das gilt, sobald VereinOS auf dem Server aktualisiert ist; bis dahin fehlt der Name auf den Ausdrucken." Das ist ein ganzer Satz ohne Jargon, de und en sind gleichwertig.
3. [OK] Kassenwartin ohne Verwaltungsrechte – Die Hilfe schreibt "Den Namen trägt die Administration ... ein" und "bitte die Administration". Die Kassenwartin wird also nicht in einen Bereich geschickt, den sie nicht sieht. Sie weiß, an wen sie sich wendet, und der Weg für die Administration ist genau beschrieben.
4. [niedrig] de/en finanzen-abschluss.md – Der Absatz ist lang (Drucken, Kassenbericht, Kassenprüfung, Vereinsname in einem Block). → Bei Gelegenheit den Vereinsnamen als eigenen kurzen Absatz abtrennen. Kein Blocker.
5. [niedrig] Ebenda – Die Hilfe geht nicht davon aus, dass die Menüebene "Verein" in der Oberfläche genau so heißt. Der Menüpfad wurde nur gegen "Verein einrichten" geprüft, nicht gegen die Gruppenüberschrift. → Beim nächsten Browsercheck die Gruppenbezeichnung gegenlesen. Kein Blocker.
6. [OK] closing.tsx – Nur ein doppeltes `hidden print:block` entfernt; der Wrapper trägt es weiter. Keine sichtbare Änderung, keine neuen Texte.

Urteil: OK
