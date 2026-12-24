# The wire

What a client and the server say to each other. Package `wire` holds the
messages and their bytes.

## The socket

A Unix stream socket at `config.Socket()`: `$XDG_RUNTIME_DIR/alterm/server.sock`,
or with no runtime directory set, `alterm-<uid>/server.sock` under the system's
temporary one. Both ends are one user's processes on one machine: the server
makes the directory the user's alone and checks the user of whoever connects.

## Frames

A frame is a length, a type and a payload:

```
offset  size  field
0       4     n, the bytes that follow, little-endian: 1 to 16 MiB
4       1     the message's type
5       n-1   its payload
```

Every number in a payload is little-endian. Cells cross as they lie in memory,
twelve bytes each, and their extras eight, which a `Hello` checks: it carries a
known cell and a known extra beside the version, 6, and a peer that lays either
out otherwise, or speaks another version, is refused. The version is told of one refused, so
a client knows an older server from a newer.

A frame of type 255 is no message, and none will be of that type: it asks a server, in the
place of a `Hello`, to become another binary, its sessions kept ([server.md](server.md)), and
answers it. The two may speak any versions, so its payload is one between all of them: `altm`,
a word of one byte and a text up to its end. 1 asks, by the binary's whole path; 2 refuses,
and says why; 3 says what was done. The server's `Hello` comes ahead of the answer, whatever
its version. Words 4 to 8 pass between a server and its stand-in, and one that either does not
know it refuses.

## Messages

To the server:

- `Hello`: first, each way.
- `Attach`: join a session, or with session 0 start one: a command in a
  directory, the user's shell with none. It carries the client's size.
- `Detach`, `Kill`: leave a session, which goes on; end it.
- `Resize`: the client's size, which the session takes once that client types.
- `Input`: a key, a pointer event, a paste or a focus change, as an event. The
  server sends the program its bytes as the modes that program set ask. A key
  goes in full, as terminal's `Event` has it: unshifted, with Shift and in the
  base layout, its text, every modifier, its action, and `Report`, which says so.
- `Ack`: an update is drawn.
- `History`: rows asked for, numbered as a core numbers them.
- `List`: the sessions asked for.
- `Fetch`: a session's link by its number, a selection, its colors, or its
  clusters from one on.
- `Search`: the match of a text nearest a cell, back or forth, by the client's own
  number: the text 1,024 bytes at most, the cell a `Spot`, its row numbered as with
  `Lines` sent to history.

To the client:

- `Attached`: the session an `Attach` joined, and its size.
- `Update`: the lines the screen scrolled by, the rows that changed, the state
  and the rows that wrap, and the extras of the rows changed that may hold one.
  `Update.Parse` reads one into an update a receiver keeps, allocating nothing,
  and `Update.Apply` and `ApplyExtras` bring a client's copy of the cells and
  of their extras up to date.
- `Rows`: the answer to a `History`, with the `Lines` the core had sent to
  history as it numbered them, which places them while output flows, and the
  extras of its rows that may hold one beside their cells.
- `Fetched`: the answer to a `Fetch`, and sent only so: a link's URI, empty
  where the session holds no link of that number; a selection's bytes with the
  `Copies` it was put at; the 258 colors `Palette` gives, four bytes each, with
  the state's `Colors`; the clusters from the one asked for on that fit 32 KiB,
  each a byte of its length and its runes, with the state's `Clusters`, so a
  client asks on from where an answer ends.
- `Found`: the answer to a `Search`, by its number: whether there is a match, and the
  `Spot`s of its first cell and its last, their rows numbered as with `Lines`.
- `Title`, `Sessions`, `Exited`, `Error`.

A client places history's rows by `State.Lines`, row `y` line `Lines + y`. A
resize that changes the width, or a height that brings lines back from history,
numbers every row anew by adding 2^32, so rows a client holds are behind the
oldest line held after it: it drops them and asks again. That aside, `Lines`
moves with the screen's top, so a client knows how far that went however many
resizes an update gathers, and places an answer numbered after the state it has.

## A search

- A `Spot` is a row and an X, four bytes each and signed, in a `Search` and a `Found`
  alike. X is the row's column; -1 is before its first cell, so a match that begins in
  that cell is after it; and the session's width, or more, is past its last. A `Found`
  gives columns alone.
- A match that begins at the cell searched from is passed over: back, the last that
  begins before it is found, though it may run past it, and forth the first after it.
- The text is matched with the session's lines as a copy of them has them, history and
  the screen as one, or the alternate screen alone where that shows: rows that wrap are
  joined, an erased cell before a row's last rune is a space, and one after it nothing.
  Letters match in either case, as Unicode folds one to one, unless the text holds a
  capital. The search does not go round.
- A client has one search at most. A later one ends it, as do one of no text, a `Detach`
  from its session and the end of the connection, and it is then not answered; any other
  is, once. Its number tells a client the answer to one it has ended since.
- Where a `Found` numbers the rows anew since the `Search`, by `Lines`, the search was cut
  short: the client asks again from where its cursor is once the update that numbers them
  so has come.

## A session's flow

- An `Attach` is answered by an `Attached` and an `Update` of every row, the
  session as it was joined: a new one's program is read only after, so what that
  update counts was set before the client came, and what the next counts since.
- An update goes where rows changed or the state alone moved: a cursor, a mode,
  a count. A session no byte reaches sends nothing.
- The server sends a session's next `Update` to a client only once that client
  acknowledged the one before, so one is in flight: what changes meanwhile is
  gathered into the next. A slow client is sent fewer frames, each whole, and
  none queue.
- While the program holds a synchronized update open, the server holds the
  session's updates until it closes or a bound passes.
- A session whose program ended answers the clients attached to it until each is
  sent its `Exited`, and is kept for no other. That goes once the client was sent the
  last rows and state and can have no selection left to ask for: an update that counts
  one is followed by two more to acknowledge, of no rows where none changed, and so is
  a selection `Fetched`. A client asks behind the `Ack` of the first, or, with a
  `Fetch` out, of the next, and its terminal has a selection before its next `Ack`.
- Ten seconds after the end the `Exited` goes whatever the client did not take, so one
  that acknowledges or reads nothing keeps the session no longer.

## What is refused

A frame of no length, of no type or past 16 MiB; a payload cut short or with
bytes left over; an `Update` whose marks lie off its screen, whose extras are of
rows it does not mark, or whose cells and extras are not its marked rows'; a
`Rows` whose extras are of rows it does not hold; a `Search` whose text is past 1,024
bytes, is not UTF-8 or holds a control character. A peer that sends one is
disconnected.
