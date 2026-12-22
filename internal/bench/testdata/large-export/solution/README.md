# app

A small notes app for the terminal: `go run ./cmd/notes <command>`.

    add TITLE [--body TEXT] [--tags a,b]
    edit ID [--title TITLE] [--body TEXT] [--tags a,b]
    delete ID
    show ID
    list
    search WORDS
    tag TAG
    export FILE
    import FILE

## Data

Everything lives in the directory named by NOTES_DIR (default: the current one):
notes.json holds the notes and index.json the search index.

- A title is any non-empty text, a body is any text. A tag is any non-empty text
  without commas; spaces are allowed.
- Notes are private. Every file the app creates with note contents in it is
  readable by its owner only (mode 0600) and is replaced atomically.
- Created and Updated are set by whoever makes the change. The store keeps them
  as given, so a copied note keeps its history.

## Search index

The index is saved on disk and is never rebuilt on start, so every command that
writes a note must update and save it. `Index.Add` only appends: call
`Index.Remove` first when the note may already be indexed.

## Export and import

`export FILE` writes all notes to one Markdown file and `import FILE` reads it
back. The layout of the file is free, but:

- Export followed by import gives back exactly the same notes: ID, title, body,
  tags and both times. This holds for any content, including text that looks
  like the file's own markup or separators, a leading "#", empty bodies,
  unicode and tags with spaces.
- An imported note whose ID already exists replaces it only when its Updated
  time is newer. Otherwise it is skipped. Importing a file twice changes nothing.
- Imported notes are found by `search` and `tag` like any other.
