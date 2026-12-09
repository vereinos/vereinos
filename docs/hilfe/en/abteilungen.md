# Departments

Multi-sport clubs map their **departments** in VereinOS, such as football, gymnastics or tennis, also with sub-departments such as “Football / Youth”. Each department can have **fee types**, for example “Adults” or “Children”. Members belong to one or more departments, each with a start and an end. You find everything under **Administration → Structure → Departments**; next to them are the [groups](/hilfe/gruppen).

## Set up {#einrichten}

While the club has no departments, the start page of the administration offers the assistant **Set up departments**. It asks for the departments and their fee types and adds them. If there is a basic fee for everyone, add a department “Whole club”: every member belongs to it, and the fee type tells which basic fee they pay. “Later” keeps reminding you, “Not now” hides the reminder. Start the assistant again from the menu (three dots) of the page **Departments**. You need the right “Manage departments and fee types”.

## Maintain departments {#pflegen}

The page shows the departments as a tree, each with its fee types and the number of members in it today; selecting the number opens the list of [people](/hilfe/personen#filter) with this filter. The menu of each department adds a **sub-department** or **fee type**, **renames**, **moves** or **deletes** it. There are at most five levels. Deleting is only possible while a department has no sub-departments, fee types and members; the menu names the reason. Change or delete a fee type through its chip. Amounts do not belong here but in the module Fees.

Below each department, **Lead:** names the people who hold the role department lead for it; a lead of the department above shows there with “via …”. **Appoint department lead** in the menu of the department chooses a person with an account or revokes the lead; several people are possible, for instance as a deputy. If a person has no account yet, set it up on their page first. If the club has no such role yet, VereinOS creates it by itself at the first appointment. You confirm each change once; on a phone it is only possible [on a computer](/hilfe/am-computer).

## Add members {#mitglieder}

The page of a member has the section **Departments**. Add a department with fee type and start there. With **Set up a person** you can choose the department right away; it then applies from the joining date.
- **Change fee type:** the current membership ends the day before, the new one applies from the chosen day. Both stay as a record.
- **End:** when someone leaves the department.
- **Correct:** for typing mistakes only, such as a wrong start.
- **Delete:** only for an entry that should never have been made.

When a member leaves the club, their memberships end on the leaving day by themselves. VereinOS deletes ended memberships after the same retention period as members, see [Record of processing](/hilfe/verarbeitungsverzeichnis).

## As a department leader {#abteilungsleitung}

If you hold a role with “Edit members” for one department only (see [Role for one department only](/hilfe/rollen#abteilung)), you look after the members of your departments yourself:
- **Adding members:** Under **Administration → People → Set up a person** you choose one of your departments right after the name; it is required. If you have only one, it is already chosen. You enter the membership number yourself; there is no suggestion here.
- **Edit a member:** You change name, joining date and the other details on the member’s page, and also their memberships in your departments.

Leaving, groups, access and invitation, delivery, access report, erasure, import and export are not for you: whoever holds the right for the whole club does that.

**Why can a member not be changed?** Then it says “Only someone with the right for the whole club can change this member here.” That is the case when a member is or was also in another department or has an account of their own. VereinOS deliberately does not say which, so that memberships of other departments stay hidden (such as rehabilitation sport). Ask someone with the right for the whole club in that case. An earlier joining date can also only be entered by someone who may see dates of birth.

If someone invites the member later and you entered the email address last, the invitation dialog points this out and does not send the link by email on its own.

## Filter, export and import {#export-import}

The list of people filters by department, with or without sub-departments. Under **Administration → Export** the departments and the memberships are kinds of data of their own, and the member list has a column “Departments”. The **import** of a member list takes the columns “Department” (name or path such as “Football / Youth”) and “Fee type”: new members, and members who have never been in the department, join it from their joining date. The import never adds departments; the preview shows an unknown department as an error with its line.

## Data protection {#datenschutz}

Belonging to a department is personal data. Some departments allow conclusions about health, such as rehabilitation sport; choose names and rights with care. The audit log names identifiers only, never names. The access report of a member contains their memberships.
