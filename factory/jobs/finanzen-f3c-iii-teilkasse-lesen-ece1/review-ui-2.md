# UI-Review Runde 2
Geprüft: `git show 1bc7b18f -- web/`, Screenshots teilkasse-lesen (mobile hell/dunkel, desktop dunkel gesehen), Alert-Komponente (setzt keine eigene Rolle).

## Befunde
1. [niedrig] web/finanzen/src/pages/ledger.tsx:~228 – Die Live-Region `role="status"` ist bei Teilkassen-Sitzungen immer im DOM und füllt sich erst beim Kassenwechsel; das ist richtig gelöst (Hinweis wird angesagt). Beim ersten Laden einer fremden Kasse wird der Text aber evtl. nicht angesagt, weil die Region mit Inhalt entsteht → nicht blockierend, kein Handlungsbedarf.
2. [niedrig] ledger.tsx:~190 – Chip-Zusatz „deine“ steht in `text-label-medium` (kleiner als der Chip-Text) in der Chip-Farbe (on-surface-variant bzw. on-secondary-container): Kontrast in Hell/Dunkel ausreichend (Screenshots). Auf dem gewählten Chip bleibt die Kombination Token-konform → optional gleiche Größe wie Chip-Text, wenn Finnisch/Griechisch-Zusatz länger wird.
3. [niedrig] ledger.tsx:~233 – Der Hinweis-Block steht unter Anfangs-/Endbestand und bei 360 px unterhalb des Sichtbereichs; nach Chipwechsel sieht man ihn nicht ohne Scrollen (er wird aber angesagt) → optional vor die Bestandszeilen setzen. Nicht blockierend.

## Bewertung
- Chips (360 px): „L0 · Lesekasse 0 [Stift] deine“ passt in eine Zeile, Chips brechen sauber um (flex-wrap), kein horizontaler Überlauf; Höhe min-h-12 (≥ 48 px); Fokusring unverändert (outline-3, ring-Token). Desktop dunkel: bis zu vier eigene Chips plus K1 in drei Zeilen, ordentlich.
- Zugänglicher Name: Stift ist `aria-hidden`, „, “ als sr-only, Name „Code · Name, deine“; Information steht als Text, nicht nur über Farbe oder Symbol; Auswahl über aria-pressed.
- Hinweis-Block: Alert mit Token-Farben, Auge-Symbol dekorativ, Hilfe-Symbol (iconOnly mit Label) direkt am Textende, umbricht mit dem Text (mobile hell). „Zu meiner Kasse“ als Standard-Button (≥ 48 px), nur bei genau einer eigenen Kasse.
- NoOwnCashBox / Kassenbuch-Hinweis: neutrale Variante statt destructive, `role="status"`, „Wird geladen …“ plus aria-busy, Knopf während des Ladens deaktiviert; damit sind Befunde 1, 3 und 4 aus Runde 1 erledigt; Befund 2 (Chips markieren) erledigt.
- Material 3: nur Tokens und Komponenten aus @vereinos/ui, keine festen Farben, keine Inline-Styles; Texte in de + en. Symbole aus lucide (lokal gebündelt), keine externen Ressourcen.
- Sprachen: Zusatz ist ein kurzer Einzelwert; Chips umbrechen per flex-wrap, lange Übersetzungen (fi) sprengen das Layout nicht, da Hinweistext in `<p>` frei umbricht.

Urteil: OK
