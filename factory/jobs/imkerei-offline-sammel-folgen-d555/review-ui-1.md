# UI-Review Runde 1

## Befunde

Betroffene Oberflächen-Änderungen: `web/imkerei/src/pages/queue.tsx` (Ladehinweis in `EditConflict`), `web/imkerei/src/components/queue-status.tsx` (Chip nicht auf `/queue`), `web/imkerei/src/pages/inspection-form.tsx` (Link zurück auf gesperrter Bearbeiten-Seite), dazu Textänderungen in `de.json`/`en.json`.

- Ladehinweis (`queue.tsx:170-172`): `<p role="status" className="text-body-medium text-on-surface-variant w-full empty:hidden">` nutzt bestehende Design-Tokens, keine festen Farben/Inline-Styles. Durch `empty:hidden` bleibt die Live-Region beim Verlassen des Ladezustands leer und unauffällig, passend zum bestehenden Muster bei `queue.loadFailed`. Test `edit-offline.test.tsx` deckt Erscheinen/Verschwinden ab.
- Chip-Unterdrückung auf `/queue` (`queue-status.tsx:15,25`): `useLocation().pathname === '/queue'` filtert den Link korrekt aus; die äußere `aria-live="polite"`-Hülle bleibt erhalten (Anforderung „Live-Region bleibt“), Chip selbst verschwindet vollständig inkl. Fokusziel – kein verwaistes, leeres `<Link>`. Tests (`offline.test.tsx`, `offline.spec.ts`) wurden sinnvoll angepasst, damit die Prüfung nicht trivial wird.
- Link zurück (`inspection-form.tsx:645-651`): wiederverwendet dieselbe Klasse wie der bestehende „Zur Warteschlange“-Link (`text-primary inline-flex min-h-12 items-center underline underline-offset-4`) – Bedienelement bleibt ≥48 px hoch, Fokusreihenfolge unauffällig, Linktext ist aussagekräftig (kein „hier klicken“). Verzweigung `foreign && unsent` ist durch Tests (`unsent-offline.test.tsx`, `edit-offline.test.tsx`) belegt und stimmt mit der Spec überein.
- Neue i18n-Schlüssel (`backToInspection`, `backToHive`, `loadingCurrent`, überarbeitete `discardGroupText_*`) sind in de und en vorhanden, kurz und verständlich, keine Information nur über Farbe oder Icon.
- Keine festen Farbwerte, keine neuen Komponenten statt Wiederverwendung, keine CDN-/Schriftreferenzen hinzugefügt. Responsive/Dark-Mode nicht berührt (reine Textknoten/Links in bestehenden Containern).

Keine Befunde mit Einstufung „hoch“ oder „mittel“.

Urteil: OK
