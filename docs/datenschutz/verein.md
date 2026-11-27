# Verarbeitungsverzeichnis: Vereinsdaten (Kern)

**Vermerk: keine personenbezogenen Daten.** Der Kern speichert über den Verein nur dessen Namen und Farbe sowie den Stand des Einrichtungsassistenten (siehe [Verein](../verein.md)). Das sind Organisationsdaten. Sie beziehen sich auf keine natürliche Person, ein Eintrag im Verarbeitungsverzeichnis nach Art. 30 DSGVO ist dafür nicht nötig. Dieser Vermerk hält fest, warum.

- **Kein Personenbezug:** Der Vereinsname nennt den Verein, keine Person. Wer einen Personennamen als Vereinsnamen einträgt, tut das bewusst; der Name ist ohnehin öffentlich (`GET /api/v1/club` braucht keine Anmeldung).
- **Wer was geändert hat,** steht im [Prüfprotokoll](pruefprotokoll.md) (`club.update`) und folgt dessen Zweck und Frist. Gespeichert werden dort nur die Namen der geänderten Felder, nie Name oder Farbe selbst.
- **Frist:** keine, solange die Installation besteht (Begründung in [Verein](../verein.md)).
- **Logs** enthalten den Vereinsnamen nie.
- **Browser:** Die Oberfläche merkt sich nur die Farbe im `localStorage` (`vereinos.club`).
- **Module** erhalten nur den Namen, über den Rückweg mit `GET /api/v1/module/club` (`vos-club.v1`), ohne Berechtigung, weil er ohnehin öffentlich ist; Farbe und Assistent nicht ([Vereinsname für Module](../verein.md#vereinsname-für-module)). Sie halten ihn nur im Speicher und in der erzeugten Seite, nicht in ihrer Datenbank und nie im Log. Eine neue Datenart entsteht nicht.
