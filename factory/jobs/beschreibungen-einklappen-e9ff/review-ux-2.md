# UX-Review Runde 2
## Befunde
Geprüft: Commit 5345e8e7f (`git diff main...HEAD`, build.md Abschnitt Runde 2) gegen die vier mittleren Befunde aus Runde 1.

1. [behoben] Rechte beim Vergeben (`step-roles.tsx`, `role-template-card.tsx`) – `RightSentenceList` ist nur noch auf `roles.tsx` (Funktionsdetail) und `who-may-what.tsx` (Nachschlagen) mit `collapsible` verwendet. Im Assistenten und in den Vorlagenkarten steht die Liste ganz. Ein Test deckt das ab. In den Nachschlageseiten heißt der Knopf jetzt „Alle Rechte anzeigen“ / „Weniger Rechte anzeigen“ (de/en).
2. [behoben] Intros im Installationsassistenten – `module-ledger` und `module-guest-rights` haben die Prop `fold`, der Assistent übergibt `fold={false}`. Katalog und Detailansicht klappen weiter ein, das ist vertretbar. `module-role-hints` ist wieder `<p>` und steht immer vor einer Entscheidung.
3. [behoben] `transport.config.intro` ist wieder `<p>`, die Handlungsanweisung ist sichtbar. Dasselbe gilt für Geräte (`devices`) und MCP-Verbindungen.
4. [behoben] Eindeutiger Knopfname – `aria-describedby` zeigt auf den Text, den der Knopf öffnet. Der Name bleibt kurz. Der Knopf steht nicht mehr im `<label>` von step-roles, weil dort nichts mehr einklappt. `min-w-12` ist ergänzt.
5. [niedrig] `accounts.access.intro` („… zunächst ohne Rechte. Funktionen vergibst du danach hier auf dieser Seite.“) und `auth.security.external.intro` (Datenschutzsatz „VereinOS erfährt dabei nur eine Kennung …“) stehen im zweiten Satz und können am Handy einklappen. Beide sind Erklärung auf Seiten zum Nachlesen, keine Entscheidung im Dialog. Beim Einklappen zu belassen ist vertretbar. Nach dem Test erneut bewerten.
6. [niedrig] Neu eingeklappt wird sonst nichts Wichtiges. Geprüft wurden die übrigen Intros: Szenario, Gruppen, Kopieren, Sicherheit (Passkey, TOTP, CLI), Struktur-Transport, Anbieter und Modulpersonen. Es sind Erklärungen und keine Warnungen oder Folgen. Warnungen mit `role` und Dialogtexte bleiben unangetastet. Leere, Lade- und Fehlerzustände sind unverändert. Der Zustand wird weiter nicht gemerkt, das ist laut Spec „Später“.

Positiv: Messung statt Textlänge, Druck zeigt alles, Fokus klappt auf, Texte über i18n (de/en), Browsercheck laut build.md in allen fünf betroffenen Abläufen grün.

Urteil: OK
