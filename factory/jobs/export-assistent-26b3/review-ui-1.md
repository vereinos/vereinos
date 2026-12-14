# UI-Review Runde 1

## Befunde
1. [niedrig] `web/app/src/pages/admin-export.tsx:220,247,268,289,309` – Die Radio-/Checkbox-Eingaben selbst sind nur 20×20 px (`size-5`); die Browserprüfung meldet das als Hinweis (< 48 px) auf Mobil. Die klickbare Zeile (`optionClass`, `min-h-12`) erreicht 48 px, das Ziel ist also praktisch erreichbar, nur das native Eingabeelement nicht. Entspricht dem bestehenden Muster im Einrichtungsassistenten, kein neues Problem dieser Änderung → nur falls ohnehin mal global überarbeitet wird, sonst kein Handlungsbedarf.

## Prüfung im Detail
- **Material 3:** Alle Abstände/Farben/Formen über Tokens (`text-body-large`, `text-on-surface-variant`, `bg-surface-container-low`, `rounded-large`, `accent-primary` usw.), keine festen Farbwerte oder Inline-Styles gefunden. `Button`, `PageHeading`, `Forbidden`, `ReauthCancelled`/`useReauth` aus bestehenden Komponenten wiederverwendet, kein Neubau.
- **Responsiv:** Screenshots (360 px mobil, Desktop, hell/dunkel) zeigen sauberes Umbrechen von Text und Buttons (`flex-wrap`, `wrapButtonClass`), keine horizontale Rolle, Layout nutzt auf Desktop die `max-w-3xl`-Spalte sinnvoll.
- **Hell/Dunkel:** Browserprüfung grün in allen vier Ansichten (core/export: 4/4), keine axe-Befunde; Screenshots zeigen ausreichenden Kontrast in beiden Themen.
- **Barrierefreiheit:** Schritte als `fieldset`/`legend`, Fortschritt per `aria-live="polite"`, neue Überschrift pro Schritt zieht Fokus (Kommentar im Code), Fehler-/Status-Meldungen mit `role`/`aria-live`, Spaltenfehler über `aria-describedby` verknüpft, Radiogruppen mit Namen, Download-Icon `aria-hidden`. Kein Informationsgehalt nur über Farbe (Checkbox-Haken + Text, Fehler zusätzlich als Text).
- **PWA:** Keine externen Schriften/CDNs, nur `lucide-react` (bereits genutzt), Download läuft über denselben Origin (`/api/v1/club-export`), `no-store` serverseitig laut Spec.
- **Sprachen:** de/en vollständig und deckungsgleich (`clubExport.*` Schlüssel geprüft, keine fehlenden Keys in beide Richtungen). Lange deutsche Texte (z. B. `membersHint`, `column.id`, `sep.semicolon`) brechen in den Screenshots sauber um, keine `truncate`/feste Breiten, die Überlauf verursachen würden.
- **Browserprüfung-Bericht** (`.cache/browsercheck/20261109T094328Z/report.md`): Exit 0, core/export 4/4 grün (desktop/mobil × hell/dunkel), keine axe-Fehler; einzige Hinweise sind der globale „Zum Inhalt springen“-Link (bestehend, nicht Teil dieser Änderung) und der oben genannte 20-px-Input-Hinweis.

Urteil: OK
