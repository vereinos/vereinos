# KI einrichten

VereinOS kann in Assistenten eine KI um einen **Vorschlag** bitten, etwa welche Spalte einer Mitgliederliste wohin gehört. Die KI entscheidet nichts: Wirksam wird erst, was ein Mensch bestätigt. Ab Werk ist sie aus. Du richtest sie unter „Verwaltung → Verein → KI“ ein; dafür brauchst du das Recht „KI einrichten“.

Beim Speichern, beim Testen und beim Entfernen fragt VereinOS noch einmal nach deinem Passkey oder Code. Die Einrichtung legt fest, wohin Daten des Vereins gehen.

## Dienst {#dienst}

- **Adresse:** Die Basis-URL des Dienstes, etwa `https://api.mistral.ai/v1`. Der Dienst muss die Schnittstelle von OpenAI anbieten, wie llama.cpp, Ollama, vLLM oder Mistral. Der Rechnername darf keine Umlaute enthalten; einen Namen mit Umlauten gibst du in der Form `xn--…` (Punycode) ein.
- **Modell:** Der Name, wie ihn der Dienst nennt.
- **Aufgaben:** Nur angehakte Aufgaben gehen an die KI. Was hinausgeht, ist pseudonymisiert: Namen und Werte gehen nie im Klartext hinaus.

## Wo verarbeitet wird {#ort}

- **Im eigenen Netz:** Der Dienst läuft auf einem Rechner oder Server des Vereins, etwa llama.cpp. Die Adresse muss dann im eigenen Netz liegen (z. B. `http://192.168.1.20:8080/v1`). Kein Dritter bekommt Daten.
- **Bei einem Anbieter:** Gib das Land an, in dem der Anbieter die Daten verarbeitet, und seinen Namen. Beides steht im Verarbeitungsverzeichnis. Für einen Anbieter im Internet geht nur `https://`.

## Außerhalb von EU und EWR {#drittland}

Liegt das Land außerhalb von EU und EWR, ist die Übermittlung nur mit einer Garantie erlaubt:

- **Angemessenheitsbeschluss:** Die EU-Kommission hat für das Land oder den Anbieter entschieden, dass dort ein angemessenes Datenschutzniveau besteht.
- **Standardvertragsklauseln:** Der Verein hat mit dem Anbieter die Klauseln der EU-Kommission vereinbart.

Ob die Garantie trägt, prüft der Verein. VereinOS übernimmt deine Angabe ins Verarbeitungsverzeichnis.

## Auftragsverarbeitung {#auftragsverarbeitung}

Ein Anbieter verarbeitet Daten im Auftrag des Vereins. Dafür braucht es einen Vertrag nach Art. 28 DSGVO, den viele Anbieter zum Abschluss anbieten. Liegt er vor, hake „Auftragsverarbeitungsvertrag liegt vor“ an. Das Verarbeitungsverzeichnis vermerkt, ob es einen gibt.

## Schlüssel {#schluessel}

Das Feld für den API-Schlüssel bleibt nach dem Speichern leer; „Gesetzt“ zeigt, dass einer gespeichert ist. Lässt du es leer, bleibt er. „Schlüssel entfernen“ löscht ihn beim Speichern.

Änderst du die Adresse so, dass sie auf einen anderen Dienst zeigt (anderer Rechnername, Port oder `http`/`https`), nimmt VereinOS den gespeicherten Schlüssel nicht mit. Gib dann den Schlüssel für den neuen Dienst ein oder entferne ihn. So geht ein Schlüssel nie an einen fremden Dienst.

## Verbindung testen {#test}

Der Test schickt einen festen Text ohne Personenbezug an den gespeicherten Dienst. Bei einem Anbieter kann das Kosten verursachen.

- **Keine Antwort in 60 Sekunden:** Der Dienst ist langsam oder hängt. Ein kleiner Rechner braucht manchmal länger.
- **Nicht erreichbar oder Fehler:** Adresse, Modell oder Schlüssel stimmen nicht, oder der Dienst lehnt ab, etwa weil das Guthaben aufgebraucht ist.
- **Unerwartete Antwort:** Der Dienst hat geantwortet, aber nicht wie erwartet. Prüfe das Modell.
- **Schlüssel nicht lesbar:** Nach einer Neuinstallation ohne die alten Schlüssel. Gib ihn neu ein und speichere.

## Vorschlag beim Import {#import}

Ist die Aufgabe „Import: Spalten einer Mitgliederliste zuordnen“ angehakt, zeigt der Import der Mitgliederliste im Schritt „Spalten zuordnen“ den Knopf „Vorschlag holen“. Erst der Knopf schickt etwas an die KI: die Spaltenüberschriften und von höchstens 5 Zeilen nur die Form der Werte (aus „Anna“ wird `Aaaa`), nie die Werte selbst.

- **„Die erste Zeile enthält Spaltenüberschriften“:** Ohne Haken ersetzt VereinOS jede Überschrift, die es nicht kennt, durch einen Platzhalter; die KI ordnet dann nur nach der Form der Werte zu. Mit Haken gehen Überschriften wie „Mitgliedsnummer“ lesbar hinaus, sodass die KI mehr erkennt. Sieht die erste Zeile trotzdem nach Daten aus (etwa mit einem Datum), wird weiter alles ersetzt. Namen von Mitgliedern in Überschriften ersetzt VereinOS immer.
- **„Vorschlag der KI“** steht an jedem Feld, das die KI vorbelegt hat, bis du es änderst. Felder, die die KI nicht nennt, bleiben, wie sie sind. Prüfe die Zuordnung: Übernommen wird erst, was du mit „Weiter“, in der Vorschau und beim Import bestätigst.
- Ohne Antwort in 60 Sekunden, bei einem Fehler des Dienstes oder einer unbrauchbaren Antwort bleibt die Zuordnung unverändert; du ordnest die Spalten dann selbst zu.
