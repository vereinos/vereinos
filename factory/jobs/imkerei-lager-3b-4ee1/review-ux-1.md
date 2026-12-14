# UX-Review Runde 1

## Befunde
1. [niedrig] `stock-movement-dialog.tsx` – Bei Buchungsart „Korrektur“ und „Verbrauch“ an Material-Posten erscheint weiterhin ein Feld „Charge (optional)“, obwohl Material keine Chargen hat (nur bei Behandlungsmitteln sinnvoll); das Feld bleibt leer anklickbar und verwirrt beim Verbuchen von z. B. Gläsern oder Rähmchen → Feld „Charge (optional)“ bei `category !== 'TREATMENT'` ganz ausblenden statt nur die Pflicht zu entfernen.
2. [niedrig] `stock-item-dialog.tsx`/Anlege-Dialog – Beim Anlegen eines Futter-Postens trägt die Auswahl der Futtersorte den Namen automatisch in das Namensfeld ein, wenn dieses leer ist; ändert die Nutzerin danach die Futtersorte erneut, wird der (schon befüllte) Name nicht mehr nachgezogen, was bei schnellem Ausprobieren zu einem nicht mehr passenden Namen führen kann → unkritisch, da der Name weiter frei editierbar bleibt, aber ein kurzer Hinweistext („Name wird vorgeschlagen, du kannst ihn ändern“) würde Verwirrung vermeiden.

Beide Befunde sind niedrig: Ablauf (Kategorie zuerst, Futtersorte, automatische Abbuchung), Begriffe „Erwerb“/„Zugang“/„Abgang“/„Verbrauch“, Zustände (leer je Kategorie, Filter-Chips, Archiv, Fehler bei Futtersorten-Laden, 403/404 für Helfer/Gast) und i18n (de/en durchgängig) sind sauber umgesetzt. Kein Assistent vorgesehen und auch keiner nötig (Spec: „Kein Assistent“); Dialoge haben „Abbrechen“ wie gefordert.

Urteil: OK
