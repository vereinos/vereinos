# UX-Review Runde 1

## Befunde
1. [niedrig] `member-edit.tsx` `AccessSection` – Nach „Widerrufen“ im Abschnitt „Zugang zur Verwaltung“ gibt es keinen Hinweistext wie auf `/konten` (dort erscheint `accounts.notice.revoked`). Im Code wird `setStatus(...)` zwar gesetzt, aber erst nachdem `setAccess({ state: 'ready' })` den Zustand auf „kein Zugang“ zurückgesetzt hat – der Status „Einladung widerrufen“ wird trotzdem korrekt live angesagt (aria-live), das ist also nur ein kosmetischer Hinweis, keine Änderung nötig.
2. [niedrig] `invite.tsx` – Beim Zustand „bereits angemeldet“ (`signedIn`) gibt es keinen Link/Hinweis zurück zur Verwaltung, nur „Erst abmelden“. Für eine angemeldete Person, die versehentlich einen Einladungslink für sich selbst öffnet (z. B. Admin testet den eigenen Link), ist das in Ordnung, da genau dieser Fall in Spec/Build dokumentiert und getestet ist (`asks whoever is signed in to sign out first`).
3. [niedrig] `accounts.tsx` – Die Kontenliste zeigt bei fehlendem `core.members.read` „Mit einem Mitglied verknüpft“ ohne Namen; das ist bewusst (Datensparsamkeit) und sprachlich klar, aber für eine Kassiererin ohne Mitgliederrecht bleibt unklar, wer das Konto ist. Das ist jedoch Rechtekonsequenz, keine UX-Lücke – kein Änderungsbedarf.

Alle Kernpunkte sind abgedeckt:
- **Einladen-Ablauf** (`member-edit.tsx` → `AccessSection`): drei klare Zustände (kein Zugang / eingeladen / Konto vorhanden), „Einladen“ bei Austritt ausgeblendet mit Begründungstext (`accounts.access.leftHint`), frische Bestätigung öffnet den vorhandenen Reauth-Dialog statt einer neuen Komponente.
- **Einladungsdialog** (`invite-dialog.tsx`): Link schreibgeschützt mit Fokus-Select, „Link kopieren“ mit Erfolgs-/Fehlertext, QR-Code, Ablaufdatum lokalisiert, deutlicher „nur jetzt“-Hinweis. Entspricht der Spec-Vorgabe wörtlich.
- **Annahme** (`invite.tsx`, `/einladung`): Pflichtfeld Anzeigename mit Pseudonym-Hinweis, Abbrechen während der Passkey-Abfrage, „Passkeys nicht unterstützt“, Fehlerfall „Link ungültig“ mit Hinweis, was zu tun ist (neue Einladung anfragen), Sonderfall „bereits angemeldet“ mit eigenem Abmelde-Knopf. Nach Erfolg einmaliger Willkommenshinweis auf der Sicherheitsseite, der nach Reload nicht wiederkehrt (Router-State wird entfernt).
- **Fehlerfälle:** abgelaufen/benutzt/widerrufen landen einheitlich bei „Link ungültig“ (serverseitig bewusst nicht unterscheidbar, aus Sicherheitsgründen – spec-konform); `member_left`/`has_account`/`reauth_required` haben eigene, klare deutsche/englische Texte mit Handlungsanweisung.
- **Kein Assistent mit „Später“/„Jetzt nicht“:** spec-konform begründet (Annahme ist kein aufschiebbarer Assistent, Link bleibt gültig); kein Verstoß gegen die generelle Assistenten-Konvention, da hier explizit kein Assistent im Sinne der Konvention vorliegt.
- **Texte de/en:** inhaltlich parallel, klar, ohne Fachjargon, durchgängig über i18n; Fehlermeldungen sagen, was zu tun ist (z. B. „Bitte die Person, die dich eingeladen hat, um einen neuen Link“).
- **`/konten`:** Zustände leer (eigener Text „Keine offenen Einladungen“), lädt, Fehler mit „Erneut versuchen“, „forbidden“ (wie bei Mitgliedern), Widerrufen inline. Keine festen Farben, nur Material-3-Tokens.
- **Kein CLI** in diesem Job (laut Spec „Nicht im Umfang“) – nicht geprüft, da nicht Teil der Änderung.

Urteil: OK
