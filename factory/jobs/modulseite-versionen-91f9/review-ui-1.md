# UI-Review Runde 1
## Befunde
1. [niedrig] web/app/src/components/module-card.tsx:348 – Die Versionszeile hat keinen Umbruchschutz. Bei Modulen fremder Anbieter mit langen Versionsangaben ohne Leerzeichen (etwa SemVer mit Build-Metadaten) könnte die Zeile auf 360 px aus der Karte ragen. Kalenderversionen sind kurz, das Problem ist also theoretisch. → `break-words` bzw. `[overflow-wrap:anywhere]` an das `<p>` hängen.
2. [niedrig] web/app/src/pages/admin-modules.tsx:1056 – Der Badge ist `min-h-4` (16 px), seine Schrift ist `text-label-small` (11 px, Zeilenhöhe 16 px). Das ist die M3-Größe für „large badge“ und passt zur Vorgabe. Weil das Element `aria-hidden` ist und `bg-error`/`on-error` nutzt, hängt die Information nicht an der Farbe (Zahl plus aria-label „Updates, n verfügbar“). Kein Handlungsbedarf, nur zur Kenntnis.

Geprüft und in Ordnung:
- **Material 3:** nur Tokens. `bg-error`/`text-on-error` sind in web/ui/src/tokens.css:97–98 definiert. `variant="secondary"` führt zu `secondary-container`/`on-secondary-container` (M3 tonal), `text-body-small`, `text-on-surface-variant` und `text-label-small` kommen aus der Typo-Skala. Es gibt keine festen Farben und keine Inline-Styles. `Button`, `Tabs` und `wrapButtonClass` werden wiederverwendet.
- **Responsiv:** Die Reiterzeile in `Tabs` hat `overflow-x-auto` und `whitespace-nowrap`, der Badge bricht sie nicht um. Die Reiter behalten `min-h-12`, „Zum Update“ bricht weiter über `wrapButtonClass` um. Im Browsercheck war 360 px grün.
- **Hell/Dunkel:** Der Browsercheck `--core` (20261208T132127Z) war in desktop/mobile × hell/dunkel mit 172/172 grün, auch beim Ablauf core/module-update mit Badge. Laut build.md meldete axe keinen Kontrastbefund. error/on-error und secondary-container/on-secondary-container sind M3-Paare, die für AA ausgelegt sind.
- **Barrierefreiheit:** Den axe-Befund `label-content-name-mismatch` hat das Leerzeichen vor dem Badge behoben. Der sichtbare Text „Updates“ steckt im Namen „Updates, 1 verfügbar“. Der Fokus der Schaltfläche, `aria-disabled` und `aria-describedby` sind unverändert.
- **PWA:** keine neuen Ressourcen, keine externen Schriften.
- **Sprachen:** `modules.hint.update` ist ein Satz, der frei umbricht. Andere Sprachen fallen auf en zurück. `updatesDot` ist aus de und en entfernt, in anderen Sprachdateien stand er nicht.

Urteil: OK
