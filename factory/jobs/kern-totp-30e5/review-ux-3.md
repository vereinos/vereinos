# UX-Review Runde 3

## Befunde

Geprüft wurde ausschließlich Commit `c501c75` (Texte und Doppelklick-Schutz im Web), gegen die zwei Befunde aus `review-ux-2.md`.

**Befund 1 (Runde 2, mittel) – `codeLocked` unterstellt falsche Codes:** Erledigt. `auth.error.codeLocked` ist jetzt neutral formuliert („Gerade gab es zu viele Versuche mit Codes. Bitte warte 15 Minuten oder bestätige mit deinem Passkey.“ / englisches Gegenstück), unterstellt keinen falschen Code mehr und nennt eine konkrete Handlung. Zusätzlich gibt es einen eigenen Text `auth.security.totp.codeLocked` im Einrichtungsdialog, der statt des Passkey-Hinweises auf „App dann erneut einrichten“ verweist. Das ist eine begründete, sinnvolle Abweichung von meinem ursprünglichen Vorschlag (ein einziger Text hätte im Einrichtungsdialog in die Irre geführt, da dort kein Passkey zur Verfügung steht und die Zeremonie nach 10 Minuten ohnehin abläuft) und ist im Commit sowie in `build.md` nachvollziehbar begründet. Beide Texte liegen vollständig in de/en vor, Tests (`security.test.tsx`) prüfen Wortlaut und Abwesenheit von „falsch“.

**Befund 2 (Runde 2, niedrig) – Doppelklick/fehlendes Feedback:** Erledigt. Der Schutz läuft jetzt über eine `useRef`-Flagge (`inFlight`), die synchron vor dem nächsten Render greift, statt nur über den State `busy`; ein zweiter Klick im selben Tick sendet nachweislich keine zweite Anfrage (Test: zwei Klicks im selben `act`, genau 1 POST). Während der Prüfung zeigt der ausgelöste Button sichtbar „Wird geprüft …“ samt Spinner (`motion-safe`-Animation), der jeweils andere Button wird zusätzlich abgeblendet (`opacity-38`, Muster aus `member-form.tsx`), beide bleiben `aria-disabled` (nicht `disabled`) und behalten den Fokus; eine stille `aria-live="polite"`-Region sagt „Wird geprüft …“ an. Das deckt genau die im letzten Review beschriebene Doppel-Tipp-Situation ab, die zur 429-Falle aus Befund 1 beitragen konnte.

Keine neuen Befunde zu Texten, Zuständen oder Oberfläche in diesem Commit. Der CLI-Teil (`vos-core recover` etc.) ist von diesem Commit nicht berührt.

Urteil: OK
