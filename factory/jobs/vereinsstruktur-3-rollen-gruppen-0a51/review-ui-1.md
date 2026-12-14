# UI-Review Runde 1
## Befunde
1. [niedrig] web/app/src/locales/de.json:176 – Der Text nennt "den Vorstand"; Vereine ohne Vorstand (z. B. Abteilungen) könnten verwirren → neutraler "die Vereinsleitung" erwägen.

Geprüft: Es gibt keine neue Oberfläche (kein HTML, CSS, Komponenten). Nur der Fehlerschlüssel invite_rights_changed wird in auth.ts und external.ts abgebildet. Die Texte stehen in de und en, ohne feste Farben oder Inline-Styles. Sie sind kurz genug, damit lange Übersetzungen nichts brechen. Der Test prüft, dass das Formular erhalten bleibt und kein Rohcode erscheint. Sonst ist die Oberfläche nicht betroffen.
Urteil: OK
