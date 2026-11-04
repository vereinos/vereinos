# Record of processing activities

Every club that processes personal data must keep a record of its processing activities and show it to the supervisory authority on request (Art. 30 GDPR). VereinOS puts it together for you: under "Administration → Record of processing". You need the right "Handle data protection requests" for it.

## What it contains {#inhalt}

- **Core:** everything VereinOS processes itself, such as members, accounts, audit log, inbox, backups, access reports and erasures.
- **Modules:** every installed module describes its processings itself. VereinOS asks them anew every time the page opens.
- **Per processing:** purpose, data subjects, data categories, legal basis, recipients, categories of recipients, transfers to third countries (country, recipient, safeguard such as an adequacy decision), retention and storage. Modules can also name measures of their own.
- **Older modules:** a module that does not yet report categories of recipients, transfers to third countries and measures of its own carries the note "Details are missing". This is no error; a newer version of the module adds them. Until then, add them by hand to the printout if you need them.
- **Measures:** what VereinOS does to protect the data, such as encryption, sign-in with passkey, rights, audit log and encrypted backups.

Names of members or accounts are not in it. The head holds only the name of the club and the details of the controller you enter yourselves (see below).

## When a module is missing {#fehlende-module}

If a module does not answer in time or gives no valid details, the page names it at the top in a warning. Its processings are then missing from the record. Check under "Administration → Modules" whether it is running, then reload the page. If the error stays, report it to the provider of the module.

## Details of the controller {#verantwortlicher}

The record includes the name and contact of the club, its representation (the board) and, if you have one, the data protection officer. If any of it is missing, the page shows a note at the top listing the missing details.

- Choose **Add details** (once everything is filled in: **Edit details**). A form opens.
- Enter the **address**, the **representation** (for example the board members with their role) and the **contact** (email address or phone). Address and representation may have several lines.
- For the **data protection officer**, choose "Designated" and enter name and contact, or "Not designated". The record then says "No data protection officer designated".
- **Save** puts the details on the page, in the printout and in the downloads. **Cancel** closes the form without changing anything; the note then stays until you add the details.

You change the name of the club in the club settings. Whatever you have not entered yet appears as a blank line in the printout and the Markdown file, to fill in by hand.

The details name persons. Only authorised people can see them, and VereinOS overwrites them with every change. Who changed which detail and when is in the audit log, without the content.

## Print and download {#herunterladen}

- **Print** prints the page without navigation, easy to read on paper or as a PDF.
- **Markdown** is a text file you can edit further in any editor.
- **JSON** holds the same details in machine-readable form, for example for data protection software.

The record shows the state at the time of the call. The page gives the time in your time zone, the files in UTC (Coordinated Universal Time). Keep a dated printout or file if you want to prove a state. Every download is in the audit log.

## What you add yourselves {#ergaenzen}

VereinOS only knows what happens in VereinOS. Add yourselves what the club does outside of it, such as paper lists, a spreadsheet of the treasurer, contracts with service providers or lockable cabinets. Data protection authorities offer templates, for example the [Bavarian Data Protection Commissioner](https://www.datenschutz-bayern.de).
