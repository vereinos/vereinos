# UX-Review Runde 2

Geprüft: Commit 6610a32b (CONTRIBUTING.md, README.md, docs/abnahme-debian-vm.md, docs/installation.md, de.json/en.json `desk.ip` und `desk.records.hint`). Assistent, Zustände und CLI sind nicht betroffen. Es gibt keine neuen i18n-Schlüssel, und de/en bleiben vollständig.

Alle Befunde aus Runde 1 sind sauber umgesetzt:
- 1/2: Die Beispieladressen sind jetzt reserviert und haben eine vertraute Endung (`.example.org`).
- 3: In CONTRIBUTING Punkt 4 steht jetzt klar, dass CLAUDE.md auch für Menschen gilt, mit Verweis auf den Abschnitt „Konventionen“.
- 4: Unter „Images per Digest“ steht ein Satz, dass der Abschnitt vor allem den Maintainer betrifft. Die Anker bleiben erhalten.
- 5: Die verwirrende Klammer im README ist weg.
- 6: Der Satz in Schritt 10 liest sich jetzt flüssig. Der ergänzte `chmod`-Zielwert macht den Schritt besser wiederholbar.
- 7: „Neu nach 2026.11.6“ ist gestrichen. Der Hinweis bleibt und ist neutral gefasst.

## Befunde
1. [niedrig] `de.json` `desk.ip.text`/`steps.set` und `desk.records.hint`: Im Deutschen dient dieselbe Beispieladresse `verein.example.org` einmal als eigene Domain und einmal als Subdomain. Als eigene Domain gehören dazu die Namen „@“ und „*“, als Subdomain die Namen „verein“ und „*.verein“. Wer beide Texte liest, könnte kurz zweifeln, welche Namen für ihn gelten. Das Englische trennt die Fälle schon (`myclub.example.org` gegenüber `club.example.org`). → Bei Gelegenheit für `text`/`set` eine eigene Domain wie `meinverein.example.org` nehmen und `verein.example.org` für die Unteradresse in `get` und `hint` lassen. Der Unterschied ist gering und blockiert nicht.

Urteil: OK
