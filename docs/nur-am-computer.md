# Kritische Verwaltungsaktionen nur am Computer

Auf dem Handy zeigt die Oberfläche statt kritischer Verwaltungsaktionen den Hinweis „Bitte am Computer erledigen“. Ein Fehltipp auf kleinem Bildschirm soll den Verein nicht lahmlegen. Lesen bleibt möglich, und der Hinweis sagt das auch („Ansehen kannst du hier weiterhin alles.“). Wer es in der Not doch braucht, öffnet bewusst „Trotzdem in der Desktop-Ansicht öffnen“, und das steht im Prüfprotokoll. Für Nutzer erklärt es die Hilfeseite [`am-computer`](hilfe/de/am-computer.md).

**Eine Bedien-Leitplanke, keine Sicherheitsgrenze.** Der Kern prüft kein Gerät und keinen User-Agent. Wer die Rechte hat, kann jede Aktion weiter per API, CLI oder im Desktop-Modus des Browsers ausführen. Rechteprüfung und frische Bestätigung (Re-Auth) bleiben unverändert.

## Regel

`web/app/src/lib/desktop-only.ts`, `PHONE_QUERY`:

```
(pointer: coarse) and (max-width: 599.98px), (pointer: coarse) and (max-height: 599.98px)
```

Gesperrt ist ein Gerät mit grobem Zeiger (Touch), das in einer Richtung kompakt ist (Material-3-Fenstergröße „compact“, unter 600 px).

| Gerät | Ergebnis | Warum |
|---|---|---|
| Handy hochkant (360 × 780) | gesperrt | Touch, schmal |
| Handy quer (≈ 900 × 400) | gesperrt | Touch, niedrig |
| Tablet quer (1024 × 768) / hochkant (768 × 1024) | frei | in keiner Richtung kompakt |
| schmales Desktop-Fenster mit Maus (500 × 800) | frei | feiner Zeiger |

Die Breite allein würde schmale Desktop-Fenster sperren, `pointer: coarse` allein Tablets. Die Regel läuft über `matchMedia` und wird bei jedem `change` neu ausgewertet (Drehen, Fenstergröße). Fordert der Browser die „Desktop-Website“ an, wird der Viewport breit und die Sperre fällt weg. Das ist gewollt und wird nicht protokolliert.

## Bereiche

Eine feste Liste, gleich in `DESKTOP_ONLY_AREAS` (Oberfläche) und `auth.DesktopViewAreas` (Kern); ein Go-Test vergleicht beide.

| Bereich | Seite | Gesperrt |
|---|---|---|
| `roles` | `pages/roles.tsx`, `pages/role-edit.tsx` | Anlegen, Bearbeiten, Umbenennen, Löschen; der Editor zeigt über `EditorPage blocked` nur den Hinweis |
| `accounts` | `pages/accounts.tsx` | Sperren, Entsperren, Löschen (`AccountActionButtons`), Rollen vergeben und entziehen (`AccountRoles`); die Auskunft bleibt |
| `modules` | `pages/admin-modules.tsx` | Hinzufügen, Aktualisieren, Entfernen, Starten, Anhalten, Sichern, Anmeldung einrichten, Rollen-Vorschläge, Gäste-Rechte. Frei bleibt „Mitglieder beim Einlesen“: Zurücknehmen soll nicht warten, und dieselbe Erlaubnis gibt es im [Import](import.md#der-assistent-für-listen). Am Handy steht dort „Das geht auch am Handy.“ |
| `transport` | `pages/admin-transport.tsx` | Transport starten, Kern-Update freigeben; Datei wählen und Plan ansehen bleiben |
| `domain` | `pages/domain.tsx` | `DomainSetup` |
| `club` | `pages/admin-club.tsx` | Schalter „Gäste zulassen“; die übrigen Vereinsangaben bleiben |
| `terminal` | `pages/admin-terminal.tsx` | Sitzung öffnen und neu verbinden; eine laufende Sitzung bricht nicht ab. Eigener Hinweistext `desktopOnly.textTerminal`; der Handy-Hinweis `admin.terminal.mobile` erscheint nur ohne Sperrhinweis |
| `members` | `components/member-erase-section.tsx` | Mitglied auf Antrag löschen |
| `backup` | `pages/admin-backup.tsx` | Assistent „Backup einrichten“ (Knopf im Banner); Stand und Tabelle je Teil bleiben |
| `groups` | `pages/admin-group.tsx`, `pages/admin-groups.tsx` | Nur bei Gruppen mit gebundener Rolle (`role_ids` aus `GET /api/v1/groups/{id}`): Regel ändern, Mitglied hinzufügen und entfernen, Löschen. Die Gruppenliste lädt auf dem Handy vor der Lösch-Rückfrage die Gruppe und zeigt bei Rollen den Hinweis statt der Rückfrage. Umbenennen und Schlüssel bleiben frei, sie bewegen keine Rechte. Binden und Lösen auf der Rollenseite sperrt schon `roles` |

## Ausnahme

1. Knopf „Trotzdem in der Desktop-Ansicht öffnen“ (outline, 48 px), dann die Rückfrage „Das wird im Prüfprotokoll vermerkt.“ mit „Öffnen“/„Abbrechen“.
2. `POST /api/v1/auth/desktop-view` mit `{"area":"…"}`.
3. Erst nach `204` setzt die Oberfläche `sessionStorage["vos.desktopView.<area>"] = <Konto-ID>` und entsperrt. Das gilt nur für diesen Tab, diesen Bereich und dieses Konto; ein Eintrag mit fremder Konto-ID zählt nicht. Abmelden löscht alle Einträge.
4. Scheitert der Aufruf, bleibt die Seite gesperrt; der Hinweis zeigt einen Fehlertext und „Erneut versuchen“. „Erneut versuchen“ ruft den Endpunkt sofort wieder auf und überspringt die Rückfrage bewusst: Sie wurde schon bestätigt.

Die Ausnahme schaltet nur die Bedienelemente frei, das Layout bleibt responsiv.

## Kern-Endpunkt

`POST /api/v1/auth/desktop-view` (`core/internal/auth/desktop_view.go`):

- nur mit Sitzung eines Vollkontos. Ohne Sitzung `401`. Ein Gast bekommt ebenfalls `401 unauthenticated`: Die Route steht nicht auf `GuestRoutes`, also zählt seine Sitzung hier nicht (fail-closed, [Gastkonten](konzept-gastkonten.md)).
- `area` aus der Liste, sonst `400 invalid_body`; unbekannte Felder ebenso.
- schreibt `auth.desktop_view` mit Akteur und Ziel `principal/<konto-id>` und Detail `area`, sonst nichts (kein Gerät, kein User-Agent, keine Bildschirmmaße). Löschfrist wie das [Prüfprotokoll](datenschutz/pruefprotokoll.md).
- höchstens 30 Einträge je Konto und Stunde, im Speicher (höchstens 1000 Konten im Blick), darüber `429 too_many` mit `Retry-After` und ohne Eintrag. Dazu gilt das allgemeine Limit für `POST /api/v1/auth/*` je Adresse.
- Antwort `204` ohne Inhalt. Der Endpunkt gewährt keine Rechte.

## Neue Seite sperren

```tsx
const desktop = useDesktopOnly('roles');      // Bereich aus der Liste
…
{mayWrite && desktop.notice}                  // einmal oben
{mayWrite && !desktop.blocked && <Button …/>} // schreibende Bedienelemente weglassen
```

Seiten mit `EditorPage` geben `blocked={desktop.blocked ? <>…{desktop.notice}…</> : undefined}`. Eine eigene Logik je Seite gibt es nicht. Ein neuer Bereich kommt in beide Listen, in die Hilfeseite und hierher.

## Prüfungen

- Vitest: Regel-Matrix mit `matchMedia`-Mock (`src/test/media.ts`, `setDevice`), Ausnahme und Abmelden (`components/desktop-only.test.tsx`), je Seite ein Test „auf dem Handy“. In jsdom ist ohne `setDevice` nichts gesperrt.
- Go: `core/internal/auth/desktop_view_test.go`.
- Browser: `web/e2e/flows/core/am-computer.spec.ts`; die mobilen Abläufe mit gesperrten Aktionen öffnen vorher die Ausnahme (`desktopView` in `web/e2e/src/core.ts`).
