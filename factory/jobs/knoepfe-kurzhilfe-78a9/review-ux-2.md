# UX-Review Runde 2

Geprüft: `hint.*` und `modules.refreshButton` in `de.json` und `en.json`, gegen review-ux-1.md und die Texttabelle in build.md Runde 2. Wörter nach Leerzeichen gezählt. Alle 18 Texte haben höchstens 13 Wörter. Die Texte stimmen mit der Tabelle überein. Die Belege im Code stehen in build.md und wurden dort nachvollzogen, nicht neu geprüft.

## Die fünf mittleren Befunde aus Runde 1
1. lock: behoben. de hat 12 Wörter, nennt Folge und Rückweg. en ist inhaltsgleich.
2. delete: behoben. Der Satz hat ein Subjekt („Löscht den Zugang endgültig“) und trennt Zugang und Mitgliedschaft.
3. roles.delete: behoben. „Nicht rückgängig“ steht drin, „wie viele“ stimmt mit dem Dialog überein (`roles.delete.holders`, laut build.md).
4. Trennen: behoben. unbindGroup und releaseRole sind gleich aufgebaut und nennen Folge und Rückweg. Die 13 Wörter sind begründet: „Wer sie nur …“ wäre unklar. Die Ausnahme ist in Ordnung.
5. Begriffe Kurzhilfe/Dialog: „Anmeldungen“ und „sign-ins“ sind einheitlich. Erledigt.

## Befunde
1. [niedrig] `hint.accounts.invite` – Die Begründung für „noch ohne Funktionen“ ist stichhaltig, denn Gruppenfunktionen gelten sofort. Die 7 Tage sind ein sinnvoller Ersatz. Kein Handlungsbedarf.
2. [niedrig] `hint.modules.refresh` – Der Text bleibt, weil er das Verhalten beschreibt. „Zustand“ ist zwar leicht technisch, aber verständlich, und der Knopf heißt „Aktualisieren“. Optional: „Lädt die Module neu.“ Kein Muss.
3. [niedrig] en `accounts.invite` und `accounts.delete` – Mit 13 Wörtern liegen beide an der Grenze, bleiben aber knapp und klar. Sie dürfen so bleiben.
4. [niedrig] en „account“ für Zugang – Die Wortwahl ist einheitlich (invite, delete). Passt.
5. [niedrig] de `helpers.invite` – nennt weiterhin die Folge, ohne Rückweg. Das ist unkritisch, denn der Knopf lädt nur ein. Belassen.

Zustände, Vokabular (Funktion, Zugang, Person) und Texte über i18n (de und en vollständig, gleiche Schlüssel) sind in Ordnung. Das einzige Fachwort ist „Passkeys“ in `helpers.reset`. Dort ist es unvermeidbar, weil der Dialog es erklärt.

Urteil: OK
