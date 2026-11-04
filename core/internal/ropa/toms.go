package ropa

import "codeberg.org/oerm/vereinos/core/internal/records"

// HelpPath is the help page on the register, named at the end of the
// measures.
const HelpPath = "/hilfe/verarbeitungsverzeichnis"

// toms are the technical and organisational measures of the core (Art. 32
// GDPR, Art. 30(1)(g)), one short paragraph each. They describe what the
// core does in every installation; what the club does on top (locks,
// training, contracts) it adds itself.
var toms = []records.Text{
	{
		De: "Verschlüsselte Übertragung: Verbindungen zum Kern laufen über HTTPS (TLS), mit eigenem, automatisch erneuertem Zertifikat oder hinter einem Proxy des Vereins. Module erreicht der Kern nur intern, mit einem signierten Aufruf je Anfrage.",
		En: "Encrypted transfer: connections to the core run over HTTPS (TLS), with its own automatically renewed certificate or behind a proxy of the club. The core reaches modules only internally, with a signed call per request.",
	},
	{
		De: "Anmeldung: mit Passkey und Benutzerverifikation, ohne Passwort, oder über einen externen Anbieter, den der Verein freischaltet. Eine Authenticator-App dient als zweiter Faktor; heikle Änderungen verlangen eine frische Bestätigung mit Passkey oder Code.",
		En: "Sign-in: with a passkey and user verification, without a password, or through an external provider the club enables. An authenticator app serves as second factor; sensitive changes need a fresh confirmation with passkey or code.",
	},
	{
		De: "Rollen und Rechte: Jede Verwaltungsfunktion verlangt ein eigenes Recht, das der Kern bei jeder Anfrage prüft. Module erhalten nur die Rechte aus ihrem Manifest und je Modul verschiedene pseudonyme Kennungen.",
		En: "Roles and rights: every administrative function needs its own right, which the core checks on every request. Modules get only the rights of their manifest and pseudonymous identifiers that differ per module.",
	},
	{
		De: "Prüfprotokoll: Verwaltungsaktionen stehen mit Zeit, Auslöser und Ziel in einem verketteten, gegen Änderung gesicherten Protokoll, ohne Namen und Inhalte.",
		En: "Audit log: administrative actions are recorded with time, actor and target in a chained log secured against changes, without names and contents.",
	},
	{
		De: "Verschlüsselte Backups: Kern und Module werden nachts gesichert und mit age verschlüsselt; der geheime Schlüssel liegt nie auf dem Server. Alte Backups löscht der Kern nach der Frist.",
		En: "Encrypted backups: core and modules are backed up nightly and encrypted with age; the secret key never lies on the server. The core deletes old backups after the retention period.",
	},
	{
		De: "Container-Härtung: Module laufen rootless, mit schreibgeschütztem Dateisystem, ohne Capabilities, mit Speicher- und CPU-Grenzen und ohne Internet, sofern sie es nicht offen anfragen. Jedes Modul hat eine eigene Datenbank.",
		En: "Container hardening: modules run rootless, with a read-only file system, without capabilities, with memory and CPU limits and without internet unless they ask for it openly. Every module has its own database.",
	},
	{
		De: "Löschfristen: Der Kern löscht nach den Fristen dieses Verzeichnisses selbst und gibt endgültige Löschungen an alle Module weiter, bis sie bestätigt sind.",
		En: "Retention periods: the core deletes by the periods of this record itself and passes final erasures on to every module until they are confirmed.",
	},
	{
		De: "Mehr dazu, auch was der Verein selbst ergänzen sollte, steht in der Hilfe unter " + HelpPath + ".",
		En: "More on this, also what the club should add itself, is in the help at " + HelpPath + ".",
	},
}
