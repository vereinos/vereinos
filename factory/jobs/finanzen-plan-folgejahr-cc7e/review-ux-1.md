# UX-Review Runde 1
## Befunde
Foto (360 px hell) angesehen: Auswahl "2027 (noch nicht eröffnet)", darunter Hinweis, dann "Haushaltsplan aufstellen". Klar lesbar, nichts abgeschnitten, kein Überlauf. Die Option ist ohne Öffnen der Liste erkennbar, das Folgejahr ist nie vorausgewählt. Ein Kassenwart erfährt aus dem Hinweis, was geht (aufstellen, beschließen) und was nicht (Buchungen, Übersicht, Soll und Ist). Texte de und en laufen über i18n, Begriffe stimmen mit der Oberfläche überein ("eröffnet", "Soll und Ist"). Leser sehen die Seite, Nicht-Berechtigte bekommen den bestehenden Hinweis "mayNot". Hilfe de und en bleiben bei 60 Zeilen.

1. [niedrig] docs/hilfe/de/finanzen-haushalt.md, Zeile "Aufstellen" – "Es steht als „… (noch nicht eröffnet)“ in der Auswahl": "Es" bezieht sich grammatisch auf "den Plan", gemeint ist das Jahr → "Das Jahr steht als „… (noch nicht eröffnet)“ in der Auswahl." Englisch ist in Ordnung.
2. [niedrig] Hinweistext `budget.notOpenedNote` – nennt den Kassenbericht nicht und sagt nicht, dass der Plan nach dem Eröffnen unverändert weitergilt. Beides ist verständlich, aber ein Kassenwart könnte nach dem Eröffnen fragen, ob er neu anfangen muss → bei Gelegenheit ergänzen: "Nach der Eröffnung gilt der Plan unverändert weiter." (Hilfe oder Hinweis; Seitengrenze 60 Zeilen beachten.)
3. [niedrig] Auffindbarkeit – Das Folgejahr erreicht man nur über die Jahr-Auswahl der Planseite, die Übersicht listet es nicht (bewusst so entschieden). Die Hilfe erklärt den Weg, die Spezifikation führt den Link "Plan für {Jahr+1}" unter "Später" → dort weiterverfolgen.
4. [niedrig] Nach dem Eröffnen – Der Plan erscheint als gewöhnlicher Plan, die Option "(noch nicht eröffnet)" rückt auf das nächste Jahr, Soll und Ist erscheint in der Übersicht. Das ist schlüssig und in Abschnitt 14 der Verfahrensdoku beschrieben. Ein eigener Hinweis ist laut Entscheidung 2 nicht vorgesehen.

Zustände: leer (Karte "noch keinen Haushaltsplan", Angebot übernehmen oder leer aufstellen), ohne Geschäftsjahr (keine Option), ohne Rechte, Leser: bedacht. Kein Assistent nötig, daher kein "Später"/"Jetzt nicht".

Urteil: OK
