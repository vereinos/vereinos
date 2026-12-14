# UI-Review Runde 1
Statische Prüfung (browsercheck nicht gelaufen): role-template-card.tsx, role-holders.tsx, right-sentence-list.tsx, pages/roles.tsx, Locales.

Geprüft und in Ordnung:
- Material 3: nur Token-Klassen (bg-surface-container-low, bg-tertiary-container, text-on-surface-variant, rounded-large/medium/small, text-title-large usw.). Keine festen Farben, keine Inline-Styles (Suche nach style=, Hex, rgb leer). Button, cn, wrapButtonClass wiederverwendet.
- Responsiv: Kartenraster `grid` einspaltig, ab `medium:` zwei Spalten; `wrap-anywhere` auf Namen, Sätzen, Kennungen und Rechte-IDs (Finnisch, lange Wörter, Chinesisch); Links, Summary und Buttons min-h-12 bzw. wrapButtonClass.
- Barrierefreiheit: Karten als section mit aria-labelledby, Überschriftenfolge h1, h2 (Fertige Funktionen / Funktionen des Vereins), h3 (Karten). `details`/`summary` nativ, per Tastatur bedienbar, 48 px hoch. Sichtbare Beschriftung steckt im aria-label (WCAG 2.5.3: „Funktion anlegen: X“, „Ergänzen: X“, „Funktion anpassen: X“). Gesperrte Buttons: aria-disabled bleibt fokussierbar, Grund per aria-describedby. Ladezustand `role=status`, Fehler `role=alert` mit „Erneut versuchen“. Die Rückmeldung nach dem Anlegen liegt in der bestehenden aria-live-Region. Information nie nur über Farbe (Zusatztext statt Farbe, tertiary-container mit Text).
- PWA/Offline: Das Laden der Namen schlägt offline in einen Fehlerzustand mit Wiederholen um, nicht in leere Anzeige. Keine externen Schriften oder CDNs im Diff.
- Hell/Dunkel: ausschließlich on-*-Paare (on-tertiary-container auf tertiary-container, on-surface-variant auf surface-container-low), also Token-Kontrast. Gesperrte Buttons mit opacity-38 entsprechen dem M3-Disabled-Muster (von WCAG ausgenommen).

## Befunde
1. [niedrig] web/app/src/components/role-holders.tsx:~92 – Die Live-Region `<p role="status">` entsteht erst beim Wechsel auf „loading“. Manche Screenreader sprechen neu eingefügte Regionen nicht an. → Region dauerhaft im `details` rendern und nur den Text wechseln.
2. [niedrig] web/app/src/components/role-holders.tsx:~90, pages/roles.tsx (Details-Summary) – Der Fokus des `summary` hängt am Browser-Standard, es gibt keine eigene `focus-visible`-Klasse wie bei den Links. Chrome und Firefox zeigen einen Ring, aber das Token `outline-ring` fehlt. → `focus-visible:outline-3 focus-visible:outline-solid focus-visible:outline-ring rounded-small` ergänzen, damit der Ring in beiden Themen mit 3:1 gesichert ist.
3. [niedrig] web/app/src/components/role-template-card.tsx:~62 – Das Label „Kann:“ und die Gruppentitel sind `<p>`, keine Überschriften oder Listenbeschriftung. Die Gruppen bleiben für Screenreader nur lose verbunden. → optional `aria-label` am `ul` setzen oder Gruppentitel per `aria-labelledby` an die Liste binden.
4. [niedrig] web/app/src/pages/roles.tsx:~320 und role-template-card.tsx:~13, role-holders.tsx:~57 – Der Link-Stil `linkClass` steht dreimal fast gleich im Code. → in eine gemeinsame Konstante oder Komponente auslagern (reine Wartbarkeit).
5. [niedrig] web/app/src/pages/roles.tsx:~100 – Fällt `listRoleTemplates` aus (Netz, Fehler), scheitert die ganze Seite im Promise.all. → die Vorlagen getrennt laden und bei Fehler nur den Block weglassen, damit die Liste der Funktionen offline weiter da ist.

Keine Befunde hoch oder mittel. 360 px, Kontrast im Browser und axe bleiben für `./scripts/browsercheck --core` offen (AC 10).

Urteil: OK
