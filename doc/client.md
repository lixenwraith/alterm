# The client

What a client does between the server and the screen a front end opened, the
terminal alterm was started from or a window. Package `client` holds it, `view`
lays out its frames and `config` reads its settings.

## Reaching the server

- A client dials `config.Socket()`. Where nothing answers it starts this
  binary as `alterm -server`, leading a session of its own with no terminal,
  and waits up to 5 s for the socket: a server that ends first is reported in
  its own words, one that never answers by its pid.
- `Hello` each way, then for `alterm` alone a `List`, whose newest session it
  shows or else starts one, then the `Attach`: the screen's size less the
  strip's row, and the directory alterm was started in.

## A frame

- Each session's screen is kept by `Update.Apply`. An update of the session
  shown owes a frame; of another, one whose bell rang marks its tab, and any
  other is acknowledged at once.
- A frame is flushed only while the terminal's `Waits()` is false, and tried
  again every 4 ms while it is true. Every update a frame shows is acknowledged
  once it is flushed, and the server sends a session's next update only then:
  behind a slow terminal the server gathers what changes, and the terminal is
  sent fewer frames, each whole.
- `view` keeps the frame and copies into it the rows an update marks alone; a
  scroll, another session shown, a new size or a list draws it whole.
- The terminal reports the pointer only while the shown program's modes ask,
  so its own selection and wheel work otherwise, and key releases while its
  key flags do; a key the client takes keeps its repeats and release from the
  program. Pastes arrive whole.

## Measured

`BenchmarkFrame` in `client`: an update of the session shown parsed and
applied and the frame composed, at 240x66, its screen 240x65; the terminal's
own diff and encoding left out. Go 1.27.5 on a shared 4-vCPU VM, the median
of six rounds, the two builds in turn:

```
                               each update parsed anew    into one kept
                                  ns/op    allocs/op     ns/op  allocs/op
one row                             531            3       333          0
every row                         13619            3     14205          0
one row, every row composed        4754            3      4607          0
```

- Parsing each update into one the client keeps (`Update.Parse`) takes a
  one-row frame from 531 to 333 ns and its allocations, the message and its
  marks, to none. With every row the copies dominate, and the two builds are
  within the rounds' spread.
- Composing only the rows an update marks takes a one-row frame from 4.6 µs
  to 0.33 µs.
