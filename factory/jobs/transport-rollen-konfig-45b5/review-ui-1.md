# UI-Review Runde 1

## Befunde

Geprüft: `web/app/src/components/transport-roles.tsx` (neu), `terminal-confirm-dialog.tsx`, `pages/admin-transport.tsx`, `lib/transport.ts`, `lib/terminal.ts`, Locales de/en, `web/e2e/flows/core/transport.spec.ts`, sowie der Browsercheck-Bericht `.cache/browsercheck/20261112T100827Z` (4/4 grün, 360 px/Desktop, hell/dunkel, axe ohne Befund) mit Screenshots `03-plan.png`/`04-freigeben.png`/`05-fortschritt.png` in allen vier Varianten.

1. [niedrig] `web/app/src/components/transport-roles.tsx:144` – Die wegfallenden Rechte stehen in `bg-error-container`/`text-on-error-container` (Material-3-Token, kein fester Farbwert) und sind zusätzlich durch den Text „Fallen weg:“ sowie die Kontenzahl „… ({{count}} Konten)“ gekennzeichnet; Information hängt also nicht nur an der Farbe. Screenshots zeigen ausreichenden Kontrast in Hell und Dunkel. Kein Änderungsbedarf, nur zur Nachvollziehbarkeit vermerkt.
2. [niedrig] Mobil-Screenshots (`03-plan.png`, `04-freigeben.png`) zeigen, dass die fixierte Bottom-Navigation die Warnbox optisch überlagert. Das ist laut Hinweis im `build.md` ein bekanntes, nicht neu eingeführtes Artefakt des Ganzseiten-Screenshots (keine echte Überlappung, axe/Overflow ohne Befund) – kein eigener Befund dieser Runde.
3. [niedrig] Rollenname/Rechte-Listeneinträge nutzen `wrap-anywhere` bzw. `<code className="font-mono">`; bei 360 px brechen lange Rollennamen und Rechte-IDs laut Screenshots sauber um, keine horizontale Rolle sichtbar.

Weitere Prüfpunkte ohne Befund:
- Komponente wiederverwendet bestehende Primitiven (Listen, `Dialog`, `boxClass`), keine neu gebauten UI-Bausteine, keine Inline-Styles oder Hex-Farben (Grep ergebnislos).
- Live-Region: `setAnnounce(applied.rolesApplied ? t('transport.progress.rolesApplied') : '')` kündigt „Rollen angepasst.“ beim Wechsel zu Schritt 4 an; zusätzlich erscheint der Schritt als eigener Listeneintrag im Fortschritt (Screenshot `05-fortschritt.png`: „1. Rollen angepasst.“), wie in der Spec gefordert.
- Rollenabschnitt im Plan und im Terminal-Bestätigungsdialog zeigen Kontenzahl (`holders`), neue/umbenannte Rollen, hinzukommende/wegfallende Rechte getrennt, mit `aria-labelledby` für die Unterlisten.
- Lange/kontrollzeichenhaltige Rollennamen werden über `roleName`/`escapeHidden` als `\uXXXX` maskiert (Tests `roleName`, `admin-transport.test.tsx`), verhindert Terminal-Verdrehung und zeigt den Namen weiterhin lesbar an.
- Alle neuen Texte liegen unter `transport.*` bzw. `admin.terminal.confirm.*` in de und en, keine festen Strings im Code.
- Browsercheck: einzige Hints sind vorbestehende <48px-Ziele („Zum Inhalt springen“, „Hilfe zum Transport“-Link), nicht Teil dieser Änderung.

Urteil: OK
