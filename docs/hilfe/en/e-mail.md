# Email mailbox

VereinOS can send through a mailbox your club already has. You do not need a mail server of your own. You set up the mailbox under "Administration → Club → Email". You find the login details in the customer menu of your provider, usually under "Email", "Mailbox" or "SMTP".

**SMTP** is the method used to send email. The **server** (also "host" or "outgoing mail") is the address of the computer your provider sends email through, for example `smtp.example.org`.

When you save, remove the setup or send the test email, VereinOS asks for your passkey or code once more. That way nobody with someone else's session can send the password to another server.

## Encryption {#verschluesselung}

VereinOS only sends encrypted and always checks the server's certificate.

- **STARTTLS** is the most common, usually with port **587**.
- **TLS** encrypts from the first byte, usually with port **465**.

When you switch the encryption, the page suggests the usual port. If your provider uses another one, enter theirs.

## Providers {#anbieter}

- **Mailbox at your web host:** The server is usually a name like `smtp.` or `mail.` plus your domain, or a name of the host. The user is often the full email address.
- **Large free email providers** often require an **app password** instead of the normal password, especially when two-step sign-in is turned on there. You create it in the security settings of the account.
- The **sender address** should belong to the mailbox. Many servers reject other senders.
- A mail server of your own in the club network that does not ask for a sign-in works too: leave user and password empty.

The password field stays empty after saving. "Password set" shows that one is stored. If you leave the field empty, it stays unchanged.

## How fast VereinOS sends {#drosselung}

Under **Advanced** you set how many emails VereinOS sends through your mailbox at most per minute (1 to 60, default 20) and per hour (0 means no limit). This counts club mail and mail from modules together. Many providers limit how much a mailbox may send: web hosts often 100 to 500 emails an hour, free email providers often just a few hundred a day. Check your provider's terms and set the hourly limit a little below. A large club mail then takes longer, but your mailbox does not get blocked. The **Preset** above the number fields fills both values for a kind of provider (per minute/per hour, 0 means no limit): own mail server (relay) 60/0, Microsoft 365/Exchange Online 30/0, web host mailbox 10/250, free mail (GMX, web.de, Gmail, Outlook.com) 5/20, so about 480 a day. You save as usual with **Save**. The values are as of 2026; providers change their limits, so check them with your own provider. If the numbers fit no preset, the field shows **Own values**.

If the server is briefly in trouble or slows down (for instance "too many connections"), VereinOS tries the email again later: after 1, 5, 15 and 60 minutes. If the fifth try fails too, the email counts as not delivered. If the whole server is in trouble, VereinOS pauses all sending for at most 5 minutes each time. If only one mailbox is full or only one recipient slows down, only that email waits; the others go on. If the server rejects an address for good, there is no new try.

## Test email {#test}

Under "Send a test email" you enter an address VereinOS sends a short, neutral message to. If it arrives, the mailbox works. Check the spam folder too. You can send up to five test emails per hour.

The test email uses the **saved** details. If you changed something, save first. Before the first save there is no test email yet.

## Invitations by email {#einladungen}

If the mailbox is set up and an email address is stored with the member, the **Invite** dialog (edit member → access to the administration) asks with the switch **Send link by e-mail** whether VereinOS sends the invitation link to that address right away. The switch is on. The email goes out in the background: the dialog first shows **Being sent in the background** and then whether it went out; if the mail server has a short hiccup, VereinOS tries again (as with club mail) and names the time of the next try. If that time has passed or is unknown, it says “soon”. After two minutes the dialog stops asking, sending goes on and the result is in the audit log; the link and QR code are valid all the same. You can close the dialog at any time. It always shows the link and the QR code. If no email went out, the invitation is valid all the same: pass on the link yourself. If you revoke the invitation or create a new link before the email is out, it no longer goes out. If VereinOS restarts meanwhile, it does not go out either, because for security the link is kept in memory only; create a new link then.

VereinOS sends invitations only to the address stored with the member, never to another one. The email names the club, the link and until when it is valid, but not who invited. Invitations count towards **How fast VereinOS sends**. At most 30 invitations per account and 100 in all go out by email per hour; when the limit is reached, the dialog says in how many minutes it works again. If the address is missing, there are two reasons: none is entered at the member (add it there), or the field Email is turned off for the club (the administration turns it on under the member details). **Announce the invitation beforehand,** for instance at training, in the group or by phone. An unexpected email with a link easily looks like phishing, and some people delete it unread.

## Club mail {#rundmail}

How to write to the members of a department or group is under [Club mail](/hilfe/rundmail), including the mandatory notice to all members. Modules such as fee management can write to single members through your mailbox, for instance to announce a direct debit. The module needs the permission **Send e-mails**, which you see when you install it. The module never sees the addresses; VereinOS fills them in only when sending and adds which module the email comes from. Such emails are single notices and also reach members who unsubscribed from club mail. If you remove a module that may send emails, its emails still waiting no longer go out; the dialog for removing says so.

## If it does not work {#fehler}

- **Server unreachable:** server or port are wrong, or a firewall blocks the port.
- **No answer:** the server does not answer in time. Check port and encryption.
- **Server not checked safely:** the server name does not match the server's certificate. Use exactly the name your provider gives.
- **Encryption not supported:** the server cannot do STARTTLS. Choose TLS with port 465 or ask your provider.
- **Sign-in rejected:** user or password wrong. With free email providers often: app password needed.
- **Password cannot be read:** the stored password can no longer be read, e.g. after VereinOS was reinstalled without its old keys. Enter it again and save.
- **Sender rejected:** the sender address does not belong to this mailbox.
- **Recipient rejected:** the test address is wrong or the server does not accept it.
- **Sending did not work:** another error. Try again later. If it keeps failing, ask your provider.
