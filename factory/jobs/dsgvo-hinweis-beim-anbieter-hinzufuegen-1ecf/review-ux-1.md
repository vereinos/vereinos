# UX-Review Runde 1

Geprüft: Diff von 3553530a3 und der Screenshot des Assistenten (mobile-hell, `03-assistent-erklarung.png`). Der Hinweis steht an der vorgesehenen Stelle und ist bei 360 px lesbar. „Später“, „Jetzt nicht“ und „Weiter“ sind sichtbar, es gibt keinen neuen Schritt. Die Texte laufen über i18n (de + en) und verwenden dieselben Begriffe wie beim KI-Anbieter. CLI und Zustände sind nicht betroffen.

## Befunde
1. [niedrig] `modules.publishers.wizard.explain.privacy` (de + en) – Der Punkt nennt die Pflicht, aber nicht den nächsten Handgriff. Die Hilfe sagt „Klärt das mit dem Anbieter“. Er ist zudem der längste Punkt der Liste, am Handy 7 Zeilen. → Bei Gelegenheit kürzen und mit einer Handlung enden, z. B. „Für die Daten eurer Mitglieder bleibt euer Verein verantwortlich. Meist braucht ihr mit dem Anbieter einen Vertrag zur Auftragsverarbeitung (Art. 28 DSGVO). Fragt ihn danach.“
2. [niedrig] `docs/hilfe/{de,en}/module-anbieter.md`, Abschnitt `#abonnieren` – Um die 60-Zeilen-Grenze zu halten, wurde der Absatz zu **Später**/**Jetzt nicht** an den Absatz über Fingerabdruck und Passkey angehängt. Der so entstandene Block ist für seltene Nutzer am Handy schwer zu überfliegen. → Wieder als eigenen Absatz setzen und die Zeilen anderswo sparen, oder die Grenze in einem eigenen Schritt überdenken.
3. [niedrig] `docs/hilfe/{de,en}/module-anbieter.md`, erster Satz unter `#abonnieren` – Der Ort des Reiters und der Vertragshinweis stehen in einem Satz mit Semikolon. Der Hilfe-Link des Assistenten führt genau auf diesen Anker. → Zwei Sätze daraus machen, z. B. „Klärt vorher den Datenschutz mit dem Anbieter, siehe [Datenschutz](#datenschutz).“
4. [niedrig] `docs/hilfe/en/module-anbieter.md`, Abschnitt „Data protection“ – In „before you add it“ kann „it“ als der Vertrag gelesen werden. → „before you add the publisher“.

Urteil: OK
