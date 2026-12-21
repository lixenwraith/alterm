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
twelve bytes each, which a `Hello` checks: it carries a known cell beside the
version, and a peer that lays it out otherwise, or speaks another version, is
refused.

## Messages

To the server:

- `Hello`: first, each way.
- `Attach`: join a session, or with session 0 start one: a command in a
  directory, the user's shell with none. It carries the client's size.
- `Detach`, `Kill`: leave a session, which goes on; end it.
- `Resize`: the client's size, which the session takes once that client types.
- `Input`: a key, a pointer event, a paste or a focus change, as an event. The
  server sends the program its bytes as the modes that program set ask.
- `Ack`: an update is drawn.
- `History`: rows asked for, numbered as a core numbers them.
- `List`: the sessions asked for.

To the client:

- `Attached`: the session an `Attach` joined, and its size.
- `Update`: the lines the screen scrolled by, the rows that changed, the state
  and the rows that wrap. `Update.Parse` reads one into an update a receiver
  keeps, allocating nothing, and `Update.Apply` brings a client's copy up to
  date.
- `Rows`: the answer to a `History`, with the `Lines` the core had sent to
  history as it numbered them, which places them while output flows.
- `Title`, `Sessions`, `Exited`, `Error`.

## A session's flow

- An `Attach` is answered by an `Attached` and an `Update` of every row.
- The server sends a session's next `Update` to a client only once that client
  acknowledged the one before, so one is in flight: what changes meanwhile is
  gathered into the next. A slow client is sent fewer frames, each whole, and
  none queue.
- While the program holds a synchronized update open, the server holds the
  session's updates until it closes or a bound passes.

## What is refused

A frame of no length, of no type or past 16 MiB; a payload cut short or with
bytes left over; an `Update` whose marks lie off its screen or whose cells are
not its marked rows'. A peer that sends one is disconnected.
