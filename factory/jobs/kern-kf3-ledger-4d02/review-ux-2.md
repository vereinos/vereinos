# UX-Review Runde 2
Geprüft: `git show b9e98078 -- web/` (`core_ledger_read` in de.json und en.json).

## Befunde
1. [behoben] Personenbezug: Der Text nennt jetzt Datum, Betrag und Art einzelner Buchungen und sagt ausdrücklich, dass sich die Einträge trotz fehlender Namen und Kontodaten auf einzelne Personen beziehen können. Er beruhigt nicht mehr fälschlich. de und en sind inhaltsgleich.
2. [behoben] Jargon: „über den Kern“ ist gestrichen.
3. [behoben] Wozu: „damit sie in der Kasse verbucht werden können“ nennt den Zweck. Quelle (andere Module) und Beispiele bleiben.
4. [niedrig] Länge: de ca. 330 Zeichen, en ca. 320. Das liegt über `core_register_address` (ca. 230), aber im Rahmen der längsten Rechte-Texte (`core_mail_mandatory`, `core_privacy_manage`, `core_mail_broadcast`, je 250 bis 330). Der Text ist in Sätze gegliedert und hat keine langen unteilbaren Wörter. Bei 360 px sind das etwa 8 bis 9 Zeilen, in einer Rechteliste mit Scrollen vertretbar. Kein Handlungsbedarf. Wer sichergehen will, lässt `./scripts/browsercheck` laufen.

Sonst unverändert: Schlüssel stimmt, nichts fest im Code, Prüfprotokoll-Satz entspricht `core_register_address`.

Urteil: OK
