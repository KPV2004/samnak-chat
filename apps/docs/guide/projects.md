# Projects

Projects group tasks and tickets into a board with columns. A project needs the `project` module, which is off unless `MODULES_ENABLED` lists it. See [Configuration](/configuration#modules).

## Create a project

Open **Projects** in the sidebar and choose **New project**. Give it a name and, if you like, a description and a due date. Any member except a guest can create a project. The person who creates it, an owner or an admin can change it.

## The board

Each project has a board with columns. A new project starts with **To do**, **In progress** and **Done**.

- A card is an existing task. It shows the title, the assignee, the due date, the priority and the status.
- New cards go to the bottom of their column.
- Rename, add, reorder and delete columns from the column menu. When you delete a column, choose where its cards go; the last column cannot be deleted.
- Move a card with drag and drop, with **Move to…**, with the up and down buttons, or with the keyboard: focus the card's handle, press Space, use the arrow keys, then press Space again.

## Columns and task status

Each column can be linked to a task status: **To do**, **Doing**, **Done**, or nothing.

- Moving a card into a linked column sets the task's status to the linked one. Moving it into an unlinked column leaves the status alone.
- Changing a task's status somewhere else — the task sheet, **My tasks**, a card in a chat channel — moves the card to the end of the first column linked to that status. If no column is linked to it, the card stays where it is.
- More than one column may link to the same status; the first one by position wins.
- Changing a column's link does not move the cards already in it.

## Open a task

Open a card to see the task. You can change its title, status, assignee, due date and priority, attach files, and link or unlink it from a project.

## Attachments

A task can hold up to 10 files of up to 50 MB each. Files upload before the task is saved, and the task sheet shows progress, a preview and a retry when an upload fails. Removing a file detaches it from the task; it is not deleted from storage.

## Tickets

The **Tickets** tab lists the helpdesk tickets linked to the project that you can already open. A ticket you cannot open does not appear, and the ticket count shows only the tickets visible to you.

## Archive

Archive a project from its card or its header. An archived project opens read-only: you can read the board but not move cards, add tasks or change columns. Use the **All** and **Archived** filter to find it, and **Restore** to bring it back. A guest sees an archived project only when they have work in it.

## Permissions

| Action | Who |
| --- | --- |
| Create a project | Any member except a guest |
| Change or archive a project | Its creator, an owner or an admin |
| Move or edit a task | Whoever may edit that task |
| Link a ticket | An agent of its queue or an admin |
| See a project | Members; a guest sees projects with their own task or a ticket they can open |

Task and ticket counts on a project card and its overview count only the items you can see.
