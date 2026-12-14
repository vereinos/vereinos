# UI-Review Runde 1

## Befunde
Keine.

Geprüft: `web/imkerei/src/components/planning.tsx` (Knopf „Sammel-Durchsicht starten“ an den Gruppen `overdue`/`today` in `Groups`), `web/imkerei/src/pages/batch/batch-new.tsx` (Vorauswahl über `?hives=`, Hinweis `batch.preselectedDue`), `web/imkerei/src/locales/{de,en}.json` sowie der Browserbericht `.cache/browsercheck/20261103T195051Z` (Exit 0, 4/4 Projekte grün, axe ohne Befund) mit Screenshots.

- **Knopf in der Gruppen-Überschrift:** `flex flex-wrap items-center justify-between gap-2` um Überschrift und Knopf; auf Desktop stehen beide in einer Zeile (Screenshot `desktop-hell/08-...png`), bei 360 px bricht der Knopf unter die Überschrift um (Screenshot `mobile-hell/08-...png`, `mobile-dunkel/08-...png`) – wie in der Spec gefordert.
- **Zielgröße:** `Button variant="outline"` liefert die Standardhöhe der Button-Komponente (≥ 48 px); der Browserbericht führt nur vorhandene Elemente (Skip-Link, Brotkrumen, Checkbox) unter „Ziele < 48 px“, nicht den neuen Knopf.
- **M3-Tokens:** Keine festen Farbwerte oder Inline-Styles im Diff; Button-, Fieldset- und Hinweistext-Klassen nutzen bestehende Tokens (`text-on-surface-variant`, `bg-surface-container-low` usw.), Icon `ClipboardList` aus `lucide-react` wie die übrigen Icons der Datei.
- **Hinweis unter batch-new:** `batch.preselectedDue` erscheint nur bei gesetztem Parameter, ist korrekt in `aria-describedby` der Fieldset verdrahtet (Screenshot `mobile-hell/09-vorauswahl-der-falligen-volker.png` zeigt Volk 1 angekreuzt, Volk 2 nicht, Hinweistext sichtbar).
- **Hell/Dunkel, 360 px/Desktop, axe:** Laut `report.md` des neuesten Browserchecks (`20261103T195051Z`) alle vier Projekte grün, axe ohne Befund; Screenshots bestätigen Kontrast und Layout in beiden Themen.
- **i18n:** Neue Schlüssel `planning.batchStart`, `planning.batchFromGroup`, `batch.preselectedDue` vollständig in de.json und en.json, keine festen Texte im Diff.
- **Zugänglicher Name:** weicht laut Build-Notiz vom Beispiel der Spec ab („… starten mit den Völkern unter ‚Heute‘“ statt „… mit den Völkern unter ‚Heute‘ starten“), nennt aber weiterhin die Gruppe und beginnt mit dem sichtbaren Text (WCAG 2.5.3) – unkritisch.

Urteil: OK
