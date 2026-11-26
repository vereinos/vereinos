package receiptmail

// The subject and text of the mail "receipt ready", in German and
// English: the core sends the language of the member's account and adds
// the footer with module and club. They name no amount, no number, no
// name and carry no attachment; only the hint and the link. This is the
// only place of the wording (Mensch-Prüfpunkt 1 of S5-ii).

// Subject is the subject per language.
func Subject() map[string]string {
	return map[string]string{
		"de": "Deine Zuwendungsbestätigung liegt bereit",
		"en": "Your donation receipt is ready",
	}
}

// Text is the text per language with the link to "Meine Spenden" at
// moduleURL (VOS_MODULE_URL, without trailing slash).
func Text(moduleURL string) map[string]string {
	link := moduleURL + "/mine"
	return map[string]string{
		"de": "Hallo,\n\nder Verein hat dir eine Zuwendungsbestätigung ausgestellt.\n\n" +
			"Eine Abschrift für deine Unterlagen findest du nach der Anmeldung unter „Meine Spenden“:\n" + link + "\n\n" +
			"Das unterschriebene Original bekommst du vom Verein.",
		"en": "Hello,\n\nthe club has issued a donation receipt for you.\n\n" +
			"After signing in, you can view a copy for your records under “My donations”:\n" + link + "\n\n" +
			"The club will give you the signed original.",
	}
}
