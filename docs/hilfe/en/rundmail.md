# Club mail

Under **Administration → Club mail** you write to all members of a department (with its sub-departments), of a group or – as a mandatory notice – to all members. You need the right **Send club mail**. If you have it for one department only, you can only write to it and its sub-departments. Groups need the right for the whole club.

## Writing {#schreiben}

How it works:

1. Choose the department or group.
2. Write subject and text. Plain text only, no pictures or attachments.
3. Look at the preview: how many members get the club mail, how many lack an address and how many have unsubscribed. Only **Send** sends anything. VereinOS then asks for your passkey or code once more.

Every member gets an email of their own, nobody sees the addresses of the others. Members who have left get nothing. VereinOS sends as fast as set under [How fast VereinOS sends](/hilfe/e-mail#drosselung) (otherwise 20 emails per minute), so with many recipients it takes a while. If the server is briefly in trouble, VereinOS tries again later; the list then shows from when. At the bottom of the page you see how far sending has got, and you can pause or cancel it. If sending is aborted, all emails not yet sent count as failed; the numbers can then add up to more than the recipients at the start. VereinOS deletes subject and text as soon as sending is over.

## Pause and resume {#anhalten}

If you spot a mistake after sending, press **Pause** at the run. The email going out at that moment still ends, then the club mail waits and is marked **Paused**. **Resume** goes on where it was; nobody gets it twice. If you do not want to send it at all any more, press **Cancel**, which works for a paused club mail as well. Whoever may cancel the club mail may pause and resume it: who sent it, or who has the right **Send club mail** for the whole club. A paused club mail counts towards the at most 3 waiting ones. If it stays paused for 30 days, VereinOS cancels it and deletes subject and text.

## Unsubscribing {#abmelden}

Every club mail ends with a link **Stop getting club mails**. Whoever opens it and presses the button gets no more club mail. Members with an account also turn club mail off and on again themselves under **Account → My data**; only that way can unsubscribing be taken back. At the member you see since when they unsubscribed.

If a member calls or says at training that they want no more club mail, you record it at the member with the right **Change members**: **Unsubscribe from club mail (on the member's request)**. With the right for one department only, this works for all members of that department, also members with an account; they can take it back themselves under **My data**. The member then only gets mandatory notices. Unsubscribing applies to all club mail of the club, including the club mail of other departments. Only someone with the right **Change members** for the whole club can withdraw such an entry of the administration (**Withdraw the unsubscription**, with a fresh confirmation), for instance if it was recorded by mistake. If the member unsubscribed themselves (link or My data), only the member can take it back.

## Mandatory notice {#pflicht}

Invitations to the general meeting and other notices your statutes require must reach all members. If you have the right **Send club mail** for the whole club, turn on **Mandatory notice** and choose **All members**. Then members who unsubscribed from club mail get the email too; the email says why. (The legal basis is the membership under Art. 6(1)(b) GDPR, so unsubscribing does not apply here.) Use this for such notices only: who sends it is in the audit log. Please send the invitation to members without an address the way your statutes say. Before sending, VereinOS tells you how many members unsubscribed and get the notice all the same.

**Mandatory notice to a department.** If the statutes or the department rules require a notice to a department, such as the invitation to the department meeting, this works without the right for the whole club too: only with the right **Send mandatory notices** and only to your departments for which you also have **Send club mail**. The club gives this right deliberately; no role has it by itself. Then the switch **Mandatory notice** appears, and as target there are only these departments, no groups and not **All members**. In the second step you enter the **Basis**, such as “§ 9 department rules”. It is kept in the audit log, so do not write names or other details about people into it. Below the email it then says that the notice comes under the statutes or the department rules. If you have **Send mandatory notices** but for no department together with **Send club mail**, the switch is missing; the page then tells you why.

## On the command line {#kommandozeile}

If you prefer the terminal, for instance the web terminal, send club mail with `vos mail broadcast`. `vos` reads the text from a file (or with `-` from the input), never from the command line. The subject, however, is on the command line and stays in the history of the terminal: so do not write names or other details about people into it. First `vos` shows the same numbers as the preview. It sends only with `--yes`; without `--yes` `vos` sends nothing and ends with exit code 2, and `--dry-run` only shows the numbers. With `--yes` VereinOS asks for your code once more, as in the browser. So better use a file for the text than `-`: once the input holds the text, `vos` cannot read the code from it. `vos mail broadcasts` shows the runs; `vos mail pause`, `resume` and `cancel` pause, resume or cancel one. The same rights and limits apply as in the browser.

## Limits {#grenzen}

You can send at most 5 club mails a day, to at most 2,000 members each, and at most 3 can wait at the same time.

This needs a mailbox of the club, see [Email mailbox](/hilfe/e-mail).
