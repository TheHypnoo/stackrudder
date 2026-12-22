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

Anyone can create projects and documents and read everything. Only admins can
edit and delete.

## Errors

- `docs.ErrNotFound`: no such user, project or document.
- `docs.ErrExists`: the ID is taken.
- `docs.ErrInvalid`: an empty ID, name or title.
- `docs.ErrDenied`: the actor may not do this.
