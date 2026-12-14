# UX-Review Runde 1

## Befunde
1. [niedrig] `web/app/src/pages/roles.tsx` RoleCard – Das Umbenennen-Symbol ist `Type` (Buchstabe „A“-artiges Typografie-Icon), optisch nicht sofort als „umbenennen“ lesbar; ein Stift-mit-Linie oder Text-Cursor-Icon wäre eindeutiger. Reiner Icon-Feinschliff, der Button hat ohnehin ein `aria-label` und sichtbaren Text, daher kein Verständnisproblem.
2. [niedrig] `role-editor.tsx` RightGroupBox – Die Gruppen sind mit `<details open>` immer aufgeklappt gerendert, der Spec-Satz „Die Gruppen lassen sich einklappen“ ist technisch erfüllt (native `<details>`), aber es gibt keinen „Alle zuklappen“-Schnellzugriff bei vielen Modulen; bei nur wenigen Modulen (heute: Kern + Imkerei) unkritisch.
3. [niedrig] `roles.tsx` – Die Fehlermeldung bei doppeltem Laden (`roles.list.error`) bietet „Erneut versuchen“, aber keinen Hinweis, was zu tun ist, wenn es wiederholt fehlschlägt (z. B. Admin kontaktieren). Spec verlangt das nicht explizit; vorhandene Konvention aus anderen Seiten wird übernommen, daher kein eigenständiger Mangel dieses Jobs.

Alle Kernanforderungen sind erfüllt und nutzergerecht umgesetzt:
- **Ablauf:** Anlegen schlägt die Kennung aus dem Namen vor (inkl. Umlaut-Transliteration), bleibt bis zum Speichern änderbar, mit klarem Hinweis „danach fest“. Rechte sind nach Kern/Modul gruppiert, ausgegraute Rechte zeigen sichtbar den Grund „Du hast dieses Recht selbst nicht“. Löschen zeigt die Zahl betroffener Konten (lädt asynchron, mit „wird gezählt …“-Zustand und Fehlerfall), Fokus liegt auf „Abbrechen“, zusätzliche Warnung bei eigener Rolle. Rückmeldungen nach Aktionen sind klare, namentliche Toasts/Statustexte („Die Rolle „X“ ist angelegt. Vergeben kannst du sie bei den Konten.“).
- **Texte:** Durchweg laienverständlich, ohne Fachjargon, Fehlermeldungen sagen konkret, was zu tun ist (z. B. „Kennung schon vergeben. Bitte wähle eine andere.“, „unknownRight“ erklärt den Katalog-Mismatch verständlich). Alle Texte in `locales/de.json`/`en.json`, keine hardcodierten Strings im JSX gefunden.
- **Zustände:** Laden, Fehler, leer (`noRights`), ohne Rechte (lesender Modus, `admin` immer nur lesend mit Hinweis „Eingebaut – alle Rechte“), entfernte Module (eigene „Rechte entfernter Module“-Sektion, nur lesend) und Re-Authentifizierung (`useReauth`) sind alle bedacht.
- **Zugänglichkeit:** `aria-describedby` für Gründe, `aria-live` für Status-/Fehlermeldungen, Fokusführung bei Löschen (`returnFocus`) und bei Feldfehlern (Fokus aufs fehlerhafte Feld) sind vorhanden; Klickflächen laut Build-Bericht ≥48 px, axe laut `browsercheck --core` ohne Befund.
- **Assistent/„Später“/„Jetzt nicht“:** Zu Recht nicht vorhanden – es handelt sich um einen normalen Dialog, kein Einrichtungsassistent; Spec verlangt hier bewusst nur „Abbrechen“, das ist konsistent umgesetzt.
- **Hilfe:** `docs/hilfe/de/rollen.md` und `.../en/rollen.md` sind klar, kurz, ohne Fachjargon, mit festen Anker-IDs, aus Liste, Editor und Löschdialog verlinkt.
- **CLI:** Keine CLI-Ausgaben betroffen (reine API/Oberflächen-Änderung); `vos module validate` nutzt bestehende Fehlermeldungen des Manifest-Validators.

Urteil: OK
