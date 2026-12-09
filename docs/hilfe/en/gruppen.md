# Groups

**Groups** bring members together, across the departments. There are two kinds, and one cannot turn into the other:

- **By hand:** you add members one by one and remove them again, such as the coaches or the board.
- **By rule:** who belongs follows from the [departments](/hilfe/abteilungen) and their fee types, such as “Youth football”. When a membership changes, the group changes with it.

You find them under **Administration → Structure → Groups**. To look at them you need the right “View groups”, to change them “Manage groups”.

## Setting up {#einrichten}

While the club has no groups, the page **Groups** offers the assistant **Set up groups**. It asks what you need the group for (by hand or by rule), for the name, then for the members or the rule, and creates the group. “Later” asks again on your next visit, “Not now” asks no more in this browser. You start the assistant again from the menu (three dots) of the page. A group by rule needs departments first.

VereinOS suggests the **key** from the name, such as `youth-football`. You rarely need it; change it under **More**.

## Groups by hand {#von-hand}

On the page of a group, **Add member** adds an active member; the search finds it by given or family name. **Remove** takes it out again, without a history. On the page of a member, the section **Groups** does the same with **Add to group**. A member who leaves the club no longer counts.

## Groups by rule {#regel}

A rule has up to 20 lines. Each line names a department, if you like **with sub-departments** or with exactly one **fee type** (not both). A member belongs when one of the lines applies today. Below the rule you see how many members it applies to today, before you save it. Nobody can be added to a group by rule by hand; on the page of a member it shows “by rule”.

A department or fee type that a rule names cannot be deleted. Change the rule first.

## List of people {#filter}

The number next to a group opens the list of [people](/hilfe/personen#filter) with the filter **Group**. It combines with every other filter.

## Print and export {#drucken}

In the menu (three dots) of a group, **Print** opens a print view: the name of the group, today's date and all members by family name, with an empty column “Signature/note”, for instance as an attendance list for training. **Print** opens the print dialog of the browser, where you can also save a PDF. Navigation and buttons do not appear on paper.

Under **Administration → Export** there are the kinds **Groups** (name, kind, rule, number of members today) and **Group members** (one row per group and member, as of today) as XLSX, CSV or JSON, for instance for the association. The member list has the column **Groups** there. You need “View groups” and “Read members”; the export is recorded in the audit log.

On the command line, `vos groups list` shows all groups with key, name, kind and number, `vos groups members <key>` the members of a group; `vos export groups` and `vos export group-members` download the same files as the browser.

## Roles of the group {#rollen}

Roles can be connected to a group: then every account of a member of the group holds these roles (see [Roles through groups](/hilfe/rollen#gruppen)). The page of a group lists them under **Roles of this group**, by name with a link if you have the right “See roles”, otherwise only as a number. With the right to give roles you connect another role here with **Connect a role** (never administration) or disconnect one with **Disconnect**; the dialog says how many members this affects, for a group by rule also all future ones. Otherwise this happens on the page of the role.

Because such a group hands out rights, on a phone everything that moves rights is locked for it: changing the rule, adding or removing members and deleting the group (see [Only on a computer](/hilfe/am-computer)). Renaming and changing the key stay open. Groups without a role are not locked on a phone.

## Data protection {#datenschutz}

Being in a group is personal data. Some names hint at health, such as “Heart sports”; choose names and rights with care. Addresses only hold the id of a group, never its name. The audit log names ids only. Printouts and export files contain names: keep them safe and destroy or delete them when they are no longer needed. The preview of a rule gives a number only and needs the right “Manage groups”. More is in the [record of processing activities](/hilfe/verarbeitungsverzeichnis).
