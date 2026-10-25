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

## Test email {#test}

Under "Send a test email" you enter an address VereinOS sends a short, neutral message to. If it arrives, the mailbox works. Check the spam folder too. You can send up to five test emails per hour.

The test email uses the **saved** details. If you changed something, save first. Before the first save there is no test email yet.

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
