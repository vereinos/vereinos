# UI-Review Runde 2
## Befunde
Der mittlere Befund aus Runde 1 (Esc bei Maus-Hover) ist behoben. Der niedrige Befund 2 (Tastaturfokus und Mausbewegung) ist ebenfalls behoben.

1. [niedrig] web/ui/src/components/tooltip.tsx:145 – Der Listener fängt Escape bei jedem Fokus ab, auch wenn ein offenes Menü oder ein Dialog Escape sonst selbst bearbeitet. Das ist gewollt: Das erste Esc schließt nur die Kurzhilfe, das zweite erreicht Dialog oder Menü. Dasselbe gilt für Escape mit Modifikatoren. Kein Handlungsbedarf.

## Geprüft
- Lebensdauer: Der Listener (`document`, Capture) wird im Layout-Effekt nur gesetzt, solange `open` gilt. Das Cleanup entfernt ihn mit denselben Argumenten (`true`) zusammen mit `scroll` und `resize`. `hide` ist über `useCallback([clear])` stabil, daher setzt der Effekt den Listener nicht unnötig neu. Beim Unmount läuft `hide` und das Cleanup. Es ist nie mehr als eine Kurzhilfe offen (`closeOpen`), also höchstens ein Listener.
- Dialog: `stopPropagation` und `preventDefault` in der Capture-Phase verhindern das native `cancel` des `<dialog>` und den React-`onCancel`. Der Test deckt das ab: Fokus im Feld, Hover, Esc schließt nur die Kurzhilfe, zweites Esc erreicht den Außenhandler.
- Menü: Es gibt keinen Esc-Handler außerhalb von `tooltip.tsx` in `web/`, Dialoge laufen über natives `cancel`. Ein Menü-Handler per React-`onKeyDown` käme beim ersten Esc ebenfalls nicht an, beim zweiten schon. Der Knopf-`onKeyDown` ist entfernt, es gibt keinen doppelten Pfad. `onClick` ruft `hide`, deshalb bleibt beim Öffnen eines Menüs keine Kurzhilfe darüber stehen.
- Tastaturfokus: `leave()` und die Kurzhilfe-`onPointerLeave` schließen nicht, solange der Knopf `:focus-visible` hat (Test „stays open while the button has the keyboard focus“). Esc schließt auch dann über den Document-Listener, und `blur` schließt weiterhin.
- Label-Modus ohne Namen rendert nichts und gibt `children` zurück. Die Hooks stehen davor, es entsteht kein Hook-Reihenfolgefehler.
- Die Textänderungen sind reine i18n-Texte ohne Layout-Eingriff. Der Knopf „Aktualisieren“ hat die Zeit nur noch in der Kurzhilfe. Das ist auf Touch kein Verlust der Pflichtinformation.
Urteil: OK
