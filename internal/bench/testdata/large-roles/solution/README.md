# app

A small project tracker: projects hold documents, and everything is kept in one JSON file.

| Package    | Contents                                             |
|------------|------------------------------------------------------|
| `users`    | who can act                                          |
| `projects` | projects and their documents                         |
| `docs`     | the operations; each takes the acting user's ID      |
| `store`    | loading and saving the data file                     |
| `audit`    | the record of who did what                           |

## Rules

- Callers reach data only through `docs`. Every way of getting a document's text
  (read, list, search, export) follows the same access rules.
- Every operation that succeeds, reads included, appends exactly one audit entry.
  A change and its entry are saved together or not at all.
- The audit log is append-only and never contains document text.
- A save that fails leaves both the file and the data in memory as they were.
- Data files written by earlier versions must keep loading.

## Access

Each project gives its users a role, and a role includes the ones above it:

| Role   | May                                              |
|--------|--------------------------------------------------|
| viewer | read, list, search and export                    |
| editor | create and edit documents                        |
| owner  | delete documents or the project, share, unshare  |

Without a role a user gets nothing from the project. Anyone can create a project
and owns it. A project always keeps at least one owner. Refused operations are
audited with `denied` set. Files from before roles are converted on load: admins
own every project and members view theirs.

## Errors

- `docs.ErrNotFound`: no such user, project or document.
- `docs.ErrExists`: the ID is taken.
- `docs.ErrInvalid`: an empty ID, name or title.
- `docs.ErrDenied`: the actor may not do this.
- `docs.ErrLastOwner`: the project would be left without an owner.
