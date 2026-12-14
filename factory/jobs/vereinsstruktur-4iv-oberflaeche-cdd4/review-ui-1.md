# UI-Review Runde 1
## Befunde
1. [niedrig] web/app/src/components/invite-dialog.tsx (Hinweis addressFromScope) – Hinweis nutzt `tertiary-container`-Tokens, korrekt; Kontrast des Paars ist in M3 AA-tauglich, aber nicht per Test belegt → axe im Browsercheck deckt es ab (grün), nichts zu tun.
2. [niedrig] web/app/src/pages/member-new.tsx – Bei Bereichsschreibenden mit einer einzigen Abteilung ist das Feld vorausgewählt, aber weiterhin als Auswahl bedienbar; sinnvoll, da Feldfehler und Beschriftung „Abteilung (Pflicht)“ einheitlich bleiben → optional.
3. [niedrig] web/app/src/pages/member-edit.tsx – 403-Meldung und Leseansicht-Satz erscheinen als Text, nicht nur über Farbe; Fehlerfelder haben `aria-invalid`/`aria-describedby` → in Ordnung.

Geprüft ohne Beanstandung: Nur Token-Klassen (`bg-tertiary-container`, `text-error`, `rounded-medium`), keine festen Farben oder Inline-Styles; bestehende Komponenten (`MemberForm`, `DepartmentFields`, `SelectField`, `HelpLink`) wiederverwendet; Select mit Label, `required`, `aria-invalid`, `aria-describedby`, Fehlertext unter dem Feld; eine Spalte, keine neuen festen Breiten; Hinweis mit `role="note"`; keine externen Ressourcen; neue Texte in de und en (Schlüssel für Fehlertexte vorhanden), Texte umbrechen frei. Browsercheck (360 px/Desktop, hell/dunkel, axe) laut build.md grün für beide Abläufe.
Urteil: OK
