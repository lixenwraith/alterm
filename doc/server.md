# The server

What `alterm -server` does between its socket and its sessions. Package `server`
holds it, package `pty` the programs it runs; [wire.md](wire.md) holds what it
says.

## Its socket and its life

- The socket's directory is made the user's alone, mode 0700; one that exists
  owned by another user, or that its group or others can reach, is refused. The
  server holds the directory open and locked (`flock`) while it runs, so a second
  server finds it and leaves. A client says nothing to a server in any other: under
  `/tmp`, where there is no `XDG_RUNTIME_DIR`, another user may have made it first.
- Each peer's user is read from the kernel (`SO_PEERCRED` on Linux,
  `LOCAL_PEERCRED` on FreeBSD) and any other user's is closed before a Hello.
- `alterm -server` makes the socket, then starts itself again in a session of its
  own, with no terminal, `/` its directory and nothing open but the socket, the
  lock and `/dev/null`, and returns: a client that ran it can connect at once. The
  copy reads the settings file again, by its whole path. Where a server holds the
  socket already, it returns at once.
- It ends once it holds no session and no client, or ten seconds after it starts
  where no client came; where the last session ended by itself, five seconds after that
  ([below](#as-a-server-ends)). SIGTERM, and SIGHUP where it was not started ignoring that, end it
  in order: what it holds is [kept](#kept-for-the-next-server) first.
- With `[features]` `sessions` off a client that leaves takes along the group it showed, where no other shows that, and
  the last one all there are (`conn.leaves`); and nothing is kept. Which one it shows is where the panes are that it is
  attached to (`conn.shows`): sent to another group, they have it go along with no `Attach`. A command of the command
  line's is no such client. One told to become another binary counts as there for ten seconds more, in which it is back
  once a window shows its group: then it is as gone as any. A server of other messages, which is handed none of the
  clients, waits as long for one to come.
- What a server read of its settings it goes by until it starts again. It tells that to each window that asks for reports
  (`config.Served`): their file, whether sessions are off, and what the file has otherwise by then, which it reads again
  only where that is another by its time or size.

## Sessions

- A session is a program on a pseudo-terminal and a core of `cfg.History` lines.
  Its program is the terminal's foreground job, in a session of its own with the
  terminal as its controlling one, nothing else open, its signals at their
  default though the server ignores some (as under `nohup`),
  `TERM=xterm-256color` and `COLORTERM=truecolor`, and none of what named the
  terminal the server was started in (`TMUX`, `TERM_PROGRAM`). Its terminal takes what is typed for
  UTF-8 (`IUTF8`), so that a program which reads by the line has a letter erased whole: Linux's is
  told to, and FreeBSD's does from the start. `ALTERM_SESSION` is the session's
  number, for a program run in it to ask of that ([wire.md](wire.md#a-pane)), and `ALTERM_OVER`, where
  a key started it, that of the session the key was pressed over.
- On Linux the program leads its session. FreeBSD drops what a terminal holds
  unread as its session's leader exits, so there the server's binary, run again,
  leads it, and the program is its child, in its group: the leader leaves once
  the program has ended and the terminal holds nothing unread (`TIOCDRAIN`), with
  the program's status, and passes it the hang-up that reaches the leader alone.
- The leader's file is found by the path the server was started from, which another
  version may have taken since. A leader's start so names its form: a leader that does not
  know it, and a file that is none, start no session, and the client is told so with the
  command to give. Between versions a leader's end alone holds still.
- One reader a session reads the terminal through Go's poller, so no thread
  waits in a read, and feeds the core 64 KiB at most under the session's lock.
  The core's answers and the clients' input queue for the program, past 1 MiB
  waiting dropped, and a writer sends them as the program takes them.
- The sessions of a tab take the sizes of the client that typed last in any of them, whose
  key, paste or pointer reached the program, or that changed the tab since. One that joins
  keeps them until it does either; one that did takes them again as it joins a pane later.
  One that starts a session has given its tab those before it is answered.
- Its program's end, by its exit or a `Kill`'s hang-up, is sent each client once
  what it is owed is, as an `Exited` with the status a shell reports. The session
  leaves the server's list at the end, and its core is kept by the clients attached
  alone, and by a selection it set ([below](#what-it-tells-of-a-session)). Those it
  answers until each is sent its `Exited`, detaches or leaves, ten seconds at most. A
  client's writer holds no session while it waits on the socket, so one that reads
  nothing keeps none longer, and one with no client goes at once.
- The memory of history's lines let go of, Go would keep for some minutes. Where a session let
  go of 4,096 or more, at history's far end, cleared (ED 3) or as it ended, the server collects
  once and hands it all back to the system, within some two seconds of that session's rest. It
  does so neither while the session writes on nor while all rest.

## Groups, tabs and panes

The server holds [the tree](wire.md#the-tree) (`server/tree.go`), which knows of its panes no
more than their sessions' numbers.

- One lock orders its changes, whoever asks. Each is done whole, or refused with nothing
  done. Each is counted, and a group, a tab and a pane keep the count of the last that they
  were part of: a client is owed those with a later one than it was told as far as. Nothing
  queues for a client that reads nothing, which costs the server that one number.
- A pane put beside another takes half its share: as one more part of the split that one is
  in, where it runs that way, and else in a split of the two.
- One that leaves gives its share to the part before it, or the first to the part after, so no
  other border moves, and its focus to the pane beside it there. A split left with one part is
  that part; one that then runs the way of the split it is in gives that its parts, but where
  one would have no share left.
- A tab closed that was shown gives way to the one shown before it, and where that is gone to
  the one that comes to its place. A pane sent, and a tab moved to another group, is shown
  there. The one pane of a tab goes with that, its number and its name.
- Of two panes swapped in a tab the focus goes with the one that had it. Swapped between two
  tabs, each tab has its focus at the place it had it, as a tab rotated has.
- A place is looked at before the program for it is started, and once more after: one that
  went meanwhile has the program hung up, and the client told.
- A program beside a pane, asked for with no directory, starts where that one's is, asked of the
  kernel then, or where it was told to be last; and at home where that is gone.
- What a script starts and changes, by a connection that says it is one, gives no tab its sizes. A tab in which
  no client typed yet has `nobody` as who did (`server/script.go`), and the first client that shows it is that
  one from then on: so a pane a script made is as large as it is drawn, with no key pressed there.
- A session that a script starts to be seen later (`Stay`) leaves the tab its focus and the pane that fills it,
  and the group the tab it shows.
- A tab laid anew (`layouts`) has splits of new numbers.
- Whether a tab is synced is the tab's (`tab.sync`), and each of its panes tells it, as the wire has a mark to
  spare there that an older client passes over. A pane that comes is in, one that leaves is out. It is on no
  shelf, and a hand-over's list has it off, with the panes told anew: so typing for all never outlives who
  asked for it unseen.
- The group shown last is that of the session a client attached to last, and as a client's
  connection ends the one of its own last: so who closes a terminal finds the group it showed.

### What it tells of a session

The program in its terminal's foreground, that one's directory, the title it set, how many
selections it did, and whether a row changed or its bell rang with no client attached.

- A session is looked at 100 ms after it writes, by when a command typed is the foreground's,
  then a second after the last look for as long as it writes, and once behind its last byte. One
  at rest has no timer, so with all at rest the server sleeps.
- The kernel is asked with nothing held: for the terminal's foreground process group
  (`TIOCGPGRP`, of the master), and for the first argument and the directory of its first
  process, on Linux by `/proc/<pid>/cmdline` and `cwd`, on FreeBSD by `kern.proc.args` and
  `kern.proc.cwd`. A program's name is that argument's last part, so a script has its
  interpreter's.
- Where a pipeline's first program ended no process has the group's number. The last begun of
  those that go on is told of then, until it ends. It is searched for: on Linux from the
  session's first process down, by each one's `children`, and on FreeBSD among all there are
  (`kern.proc.pgrp`). After a search that took more than a millisecond there is none for 5 s,
  and the session is told of as it was until then. On FreeBSD a program started with no shell
  is searched for once, as alterm's leader leads its group.
- What the kernel does not tell stays as it was known last: the directory of a program of
  another user's, as under `sudo`, or one that was removed. Where FreeBSD is set to
  `security.bsd.unprivileged_proc_debug=0` it tells of no directory at all, and each session
  is told of in the one it started in, or in the one its shell says.
- A shell says its directory by OSC 7, and its machine with it. On this machine the kernel's word
  goes before it: that holds for any program, asks nothing of a shell and is taken in by no file
  that `cat` writes. The shell's is taken here only where the kernel has none. Of another machine
  the kernel knows but where `ssh` runs, so there the shell's word is told, with the machine's name
  (`Host`). It holds while the process group is in front that was as it came, which the terminal is
  asked for then: so it ends with the `ssh`, and comes back with one suspended.
- A title is told as that of the process group that had the terminal as it was set, which is asked for then. With another
  in front it is that one's own, or else that of the nearest above it, by who began which (`pty.Above`), that set one,
  and none where none did (`session.entitle`). So one that a far shell set goes with its `ssh`, and is told again with one
  suspended that goes on. The core has the last one set alone, and a program that asks for the title kept meanwhile
  (`CSI 22 t`) needs nothing of it. Of the titles that shells on other machines set, one `ssh` in another, the kernel
  here knows nothing, and they are the first `ssh`'s.
- What a front group's ancestors are is asked only as another comes to the front, and only while a title is held; those of
  groups that ended are let go of then. FreeBSD's `tail` has a process of its own in its group that is init's child, so
  the walk begins at the group's leader, or where that ended at each process that one of another group began.
- A machine is this one by its host name, whole or up to a dot where one of the two has no more, by
  `localhost` and by none. A URI of no `file://`, or a path of more than 1,024 bytes, tells nothing.
- No program is started in a directory of another machine: a split beside such a shell starts where
  its `ssh` runs.
- Of [what its shell said](core.md#a-shells-marks) it tells the last mark and the last command: its
  status, when it began and how long it took. The server reads its clocks once a read has moved a
  mark, and at no other time: a command so took what lay between the reads that brought its `C` and
  its `D`, whatever the shell did between, or the `A` of a shell that said no `D`. Both in one read
  come to 0. How long it took is by a clock that nothing sets and that stands still while the
  machine is suspended, and when it began by the machine's. The last begun is told of for as long as
  the session is, and those before it [while a mark of theirs is held](#a-commands-time).
- With no client attached it notes that a command ended, and whether one of those had a status but 0:
  the last one's is the state's, and those of any before it in the same read are asked of the core.
- Of a command its shell said the line of, that is asked of the core by the command's number, and is no part of
  what the tree tells: a `Look`'s facts have the last one's. It is a program's bytes, of any length up to 64 KiB
  ([wire.md](wire.md#a-commands-line)), and lies in no file: what is [kept](#what-it-holds) are the lines of the
  screen.
- A shell in a session's shell, over SSH as well, that has marks of its own is told of as the one
  shell: its commands are the session's, and the time of the `ssh` that brought it is lost.
- A client that sends a `Look` is told all this as it is then: the kernel is asked anew, and what the
  program wrote before is fed first. `Settled` says so: a poll of the terminal finds nothing more, and
  the session's reader waits. With eight processes spinning on four cores 3 asks in 400 were ahead
  of the `D` before them, and with that none of 1,900. A program that writes on without end holds an
  answer 100 ms.
- A session whose program set a selection and ended is kept 10 s where a client reads the tree,
  which may fetch that yet, and is told of once more where it had not told of the selection.

### What is typed and not shown

A client is told by a mode of its state that a program reads by the line with no echo (`ICANON` with no `ECHO`), as it does
a password: so none shows what is typed there, nor keeps it for a shell's line. A master tells of its terminal's
settings, and neither kernel says that they changed, so the server asks (`session.inputs`), one system call each time:

- as the reader has read all there is and is about to wait (`pty.ErrInput`). `sudo`, `ssh`, `su`, and `read -s` with a
  prompt, turn the echo off ahead of their prompt, so the client has that a frame behind the prompt at the latest;
- with the look behind what was written, 100 ms on, which finds who turns it off behind the last byte: zsh's `read -s` does
  1.3 ms behind, and 4 on FreeBSD in qemu. That look comes once a second at most, but where a shell's prompt was marked last and
  the terminal shows what is typed by the line: a program that prints a prompt's marks may read a password next, so there
  it comes 100 ms behind whatever is written, and once more with nothing written since;
- as something is typed, and as a client attaches or asks for the facts, for a program that turned it off long after it wrote.

At rest nothing asks. What no client is told:

- of a password asked for behind an `ssh`: the terminal here hands on each key for as long as that runs, and only the far
  one's settings say that nothing is shown;
- of one that is read by each key: fish's `read -s`, `sudo` with `pwfeedback`, a pinentry;
- that a program turned the echo off with nothing written, until something is typed, or asked.

A game or an editor has its terminal hand on each key, and is told of as nothing new. At 240x66, `bench`'s `frames` played 60
times a second, 493 KB each:

```
                              before      copy      this
system calls a second         13,060               13,300
  of them this one                                     63    once a frame, as the reader waits for the next
wake-ups a second       4,130, 4,300  4,220, 4,050  4,120, 4,110
CPU, ms a second            293, 288    292, 285    280, 288
```

- It takes 0.25 us beside the 0.3 of the read it follows that finds nothing: 15 us a second. The look behind what was
  written is the one a second there was. At 80 by 24 it is 62 of 3,180 calls. A program that writes as fast as it is read,
  as `bench` has it by itself, never has the reader wait, and is looked at 3 times a second.

### A command's time

A `Found` tells of a command found in history when it began and how long it took. The core says which
command a mark is of, by a number that goes with the mark wherever lines go
([core.md](core.md#a-shells-marks)), and the server has the times by that number, one after another.

- A command is 16 bytes there. The list grows by half; before it does, it lets go of the commands from
  before the first whose `C` is in history, and of all but as many as the session has lines. As each
  has a line of its own, none is let go of that a mark is found of: but where a program moved the
  cursor up among prompts, so that history has them out of their order, one may be, and is then told
  with no time. Of 100,000 lines, the default, that is 1.6 MB at the most, with a command in each line.
- What a mark takes in the core is [there](core.md#what-a-line-of-history-takes).
- The end of a failed command is found by one pass over the marks between, under the session's lock:
  40,000 commands back that is 0.3 ms.

A million lines of words at 161 columns, one line in ten a prompt and its command with their four
marks, that `cat` writes to a session which keeps them all: the server's resident size, medians of
three.

```
MiB                          before    this
with the marks                 70.6    75.0
the same lines with none       62.6    62.7
```

That is 46 bytes a command, or 4.6 a line. A line of a session whose shell has no marks costs nothing.

## Colors, and the selections

- A program that asks for a color is answered by the core as it reads the question, so that the answer
  comes ahead of those to what is asked behind it, as Neovim and fish count on. So the core is told
  beforehand of the terminal: its colors by the client that typed last in the tab, as that one says or
  as another begins to type, and by the settings' `[colors]` where that one said none, or none typed
  yet. A client that leaves is the last until another types.
- A program that asked for it by mode 2031 is told as those change, ahead of what the client types: so
  Neovim's background follows a client whose settings are read again, and one of other colors that is typed at.
- With them it is told what a program may do with the system's selections, as the server's settings have
  it: `program_copy`, by which it tells a program that one can be set, and `program_paste`.
- Where that is off a question for a selection never reaches the server. Where it is on the client that
  typed last in the pane is asked, if it said that it answers, and else the core is given nothing for
  it at once; so it is as a client asked leaves the session.
- What a client answers goes to the program while the process group that asked is still in front. Over
  SSH that is the `ssh`, whatever runs at its far end.

## A server updated

`alterm update server` has the server that runs become the alterm that asks, its sessions kept,
and `alterm update` has its [clients](#its-clients-updated) follow. It
is the same process with another binary in it, by exec(2): its programs stay its children,
whose status it alone is told, and the socket and its lock are never let go of, so no other
server can take them. Its environment is the one it had, of which every later program's is
made; the settings file is read again, by the path it was read by; and a session keeps the
bound of history it was made with. In order:

- The ask stands in the place of a client's `Hello` ([wire.md](wire.md)) and names the binary
  by its whole path. Who reaches the socket is the user, for whom an `Attach` runs any
  program already.
- The binary is started beside the server as its stand-in, `alterm -server stand-in`, and
  has to say so within 5 s. A file that is not there, is no alterm or is one of before
  v0.21.0 is refused here, with nothing held.
- The server holds. Each of its goroutines is inside of a gate but while it waits, and stops
  as it would wait next: no byte is then between a terminal and its core. What programs write
  waits in their terminals, and one that ends is reaped by whoever goes on.
- Each core is saved ([core.md](core.md#a-saved-core)) in a file of memory that has no name
  (`memfd_create`, on FreeBSD `shm_open2` of `SHM_ANON`) and so no reader but who is handed
  its descriptor, and beside them a list of the sessions, the clients and the tree.
- The stand-in makes the whole server of what was saved, but for the descriptors, and says
  that it could, or why not.
- A client stays where the new binary speaks its version of the messages, as the stand-in
  said when it started. Its connection is listed as the hold left it: the bytes read and not
  acted on; those still to go, a frame's rest first; a search, which begins again; and at
  each session its size, the rows, the state, whether it is owed the title, and the end, and the
  update it is to acknowledge; and what it was told of the tree. A session killed or ended
  crosses too while a client is to be told of its end, or may fetch a selection it set. The
  client is told nothing of all this, and is not drawn anew.
- The list has the title that is told and the group in front, and no other's: the new server takes that for the group's
  own. So the title goes with that program there too, and a shell's own from before is there again once it sets it.
- Where the versions differ no client can stay. One that knows a `Become` is told to become the binary
  too, `alterm update server` or not, and its next `Hello` waits until that serves; any other is told why
  it is let go of. What either had typed until then is its program's. One whose connection the new server
  cannot have is told why.
- So an update leaves no client of another version at a server. One that is started then, or
  before the server is updated, finds a `Hello` of another version and ends: the newer of the two
  names `alterm update`, and the older says that the server is another version of alterm
  (`TestAnOlderAltermAndThisOneTakeEachOthersPlace`).
- A client that stays may be of another build than the new server, or that be the one it was started
  with again: it is said to it by a [`Hello`](wire.md#which-alterm-it-is), where it asked.
- The stand-in is sent every descriptor, and the server becomes the binary, where the file is
  the one the stand-in was started from still. `alterm -server handed <n>` names the memory
  by its descriptor, and the list there the rest: nothing is said in the environment.
- The new server makes the sessions, and tells the stand-in, which leaves. Only then is a
  terminal read again, and whoever asked is answered.

Between versions hold the words, a saved core's form, the list, of which `testdata` keeps one
of each version, and the leader's end. The list is of version 6:

- It has the tree, whose walk (`tree.walk`) hangs on nothing else of it, what that tells of each
  session, and beside those each one's program as it was started, its arguments and all, and
  the directory it was started in, which nothing here reads yet.
- It has each session's commands' times, the colors its core was told, and what there was to tell of
  the sessions kept; and of a client the colors it draws in, that it answers for a selection, the
  questions it was asked and did not answer yet, and how much of what is to tell it heard.
- It has the pins. With none it is written as of version 5, which is all else of it: so an update goes back to an alterm of
  before v0.56.0 until a pane is pinned, and is refused from then on. A client is not said to have asked for them, but asks
  again by a new `Watch`, as it is told that another alterm serves.
- It has of a client the cursor's color and the count of an editor's lines it was told in each session, whether it
  hears which alterm serves and of such lines, and the cells it asked for that it was not told of yet. The lines
  themselves are in no saved core: those a client was still to be sent lie among its own bytes, and the next server
  counts from 0.
- Version 4, of an alterm of v0.38.0 to v0.40.1, had none of those. It is written for an alterm whose messages are
  of version 9, and each core's parts from `PartLines` down are left out for it: so going back to such a one, and
  on again, loses the lines of commands and where the rows of other widths went, and has a program that asked to be
  told of its colors told no more.
- Version 3, of an alterm of v0.32.0 to v0.37.0, had nothing of the commands' times, the colors and the questions. It
  is written for an alterm whose messages are of version 8, and each core's parts from `PartLate` down are left out for it: so going
  back to such a one, and on again, loses the times of all commands but the last.
- Version 2, of an alterm of v0.26.0 to v0.31.0, had nothing of a shell's marks. It is written for
  an alterm whose messages are of version 7, and each core's parts below 0
  ([core.md](core.md#a-saved-core)) are left out for it: so an update goes back to such a
  one, its sessions kept, and only their marks, and the last command's status and time, are gone.
- Version 1, of an alterm as far as v0.25.0, had none of this. It is read, each session then in
  a tab of its own in the group `main`, and written for an alterm whose messages are of version
  6: that one keeps the sessions, and the tree is gone.

What a failure leaves:

- Up to the exec, whether the new binary ends, is silent, for 5 s as it starts and for 10 s
  and ten times what saving took as it loads, or refuses: the server, going on as it was.
- An exec that fails: the server again, its clients gone where the versions differ, as they
  were told by then, and one that became the binary ends at a server of other messages.
- After it, where the new server ends before it serves, or in 10 s and ten times what the
  stand-in took to load does neither: the stand-in, which ends it and serves in its place,
  from the same memory, terminals and connections. The programs are not its children, so it
  sees each end and not its status, which it tells as -1. No signal tells it of an end: it
  looks ten times a second until the last of those programs has ended, whatever replaces it
  meanwhile, and so wakes at rest, where any other server sleeps. On Linux that is 50 wakeups
  and 1.5 ms of CPU a second, with one session or with ten.
- Nothing, where the stand-in is lost as well: as when a server is killed, every program is
  hung up.

As the stand-in loads, two processes hold cores. Where memory runs out then Linux ends the
stand-in and not the server, as it asked to be the one (`oom_score_adj`); FreeBSD takes no
word of that and ends the largest.

### Its clients updated

`alterm update` asks twice: the server that runs to become the binary, and then the server that this made to have its
clients become it too. `alterm update client` is the second alone, and asks it only of a server whose `Hello` names the
very build that asks.

- Each client that said by its `Watch` that it follows is sent a `Become` with the path, by its writer as a change of the
  tree is, and [begins again](client.md#reaching-the-server). Two are not: one whose `Hello` to this server named this build
  (`wire.Same`), which is that already, but where the build has no name or files changed since its commit; and one that
  knows no `Become`, from before v0.54.0. The answer says how many there are of each.
- Where sessions end with their window, one told so counts as there for 10 s, or until a window comes to its group: that one
  is it, though the server may see it come before it sees it leave (`conn.leaves`).
- A server knows which alterm a client is from its `Hello` alone, which another server heard of one that stayed: so that
  one always begins again.
- That a client follows goes along to the next server as a tab of number 0 among those it typed in last, as a list of
  version 5 has no place for it: an alterm of before reads that and passes over it.

## Kept for the next server

A server that starts where none runs brings back the groups, tabs and panes the last one had, each
pane a new shell (`server/shelf.go`, `server/restore.go`). A server that takes another's place brings
back nothing, as it has that one's sessions, and keeps them from then on.

### Where it lies

- In `$XDG_STATE_HOME/alterm`, or `~/.local/state/alterm`, in a directory named for the socket's, each
  `/` a `%` and each `%` two: so two servers of a user, on two sockets, have two, and tests' and a
  user's never meet. It is the user's alone, mode 0700, and refused where it is not.
- The server holds it locked (`flock`) as it does the socket's. That one's lock is not enough: a
  logout may take a runtime directory from under a server that lives, and the next makes another.
  A second server so finds the shelf taken, keeps nothing, and says so. The lock is taken anew by a
  server that takes another's place, as the one before let go of it by its exec(2).
- `sessions` is the layout; `<number>.lines` a session's lines, where `history` asks for them;
  `sessions.last` the layout as this server found it. Each is written beside itself, synced and
  renamed (`lixenwraith/config`'s `FileStore`), mode 0600: a disk that is full, or a save cut short,
  leaves the file from before. The server tells of that once, and tries again after `every`.

### What it holds

The layout is `altk`, the version of its form, the time, whether the server was told to end then, the
last session's number, each session's number, size, directory and foreground program by name, none for
[a shell at its prompt](#what-a-panes-shell-is), that one's arguments where a line of the settings
[has them typed again](#a-programs-arguments), the tree, and a CRC-32 of it all. For the owner's four
groups, of 70 panes, that is 9 KB.

- It is no hand-over's list: that is descriptors, processes and clients' places, true for one process,
  read from memory that no other can write, and of another version as often as the messages are. The
  two share `tree.walk`, so that a change of the tree's fields makes the next version of both;
  `testdata` keeps a layout of each version. The third has the pins, and one with none is written as the second.
- It is taken for hostile. It is read as far as 4,096 sessions with every name at its longest take, by
  the version that this alterm writes, 2, or the one before, which had no arguments, and refused whole
  unless `tree.holds` finds it a tree that
  the changes there are can lead to. The sum is no defense, but has a byte cut or changed by accident
  refused.
- It has nothing run: a program's name is looked up in the settings, by which alone it is run again,
  and its arguments are held to them. A file a line there names (`Session.vim`), which that program may take
  orders from, counts only where both it and a link to it are the user's.
- The sizes hold until a client shows a tab, which gives it its own. Past 4 Mi cells in all each
  screen is 80 by 24, so no file takes all memory by them.
- Lines are text in UTF-8, a line feed behind each line however many rows it wraps over, and a byte 1
  with the colors and attributes ahead of each run in others than the terminal's own. No other control
  character is taken, so what a file has the new core do is show text. They are no saved core
  ([core.md](core.md#a-saved-core)): that is had only with its session held for all of it, 26 ms for
  100,000 lines at worst, is whole or nothing, and would bring back a dead program's modes.
- With a program on the alternate screen they go on from history to the main screen behind it, as far as that is
  written: what the shell showed as the program was started.
- Left out of them are where links lead and an underline's color; and what a program concealed (SGR 8), in whose place
  are spaces, so that it lies in no file and no later server shows it.

### A program's arguments

- The kernel is asked for them as it is for the program's name, of a shell, and of one alone that has a line
  with `args` or `"{args}"` in `[restore.programs]`, and they are kept only where one of those takes them. So the file
  holds no word of any other command line.
- With them goes the directory of the process that began the program (`pty.Begun`), a shell's most often, in the place of
  the program's own: a file it was given is named from there, and an editor may go elsewhere.
- What takes them is `config.Again.Fits`, as they are asked for and again as the file is read: as many as the
  line has expressions, each matched whole; none past 1,024 bytes, nor all past 4,096; no control character
  and nothing that is no UTF-8; and none that begins with a dash but where its expression does. With `"{args}"` there is
  no expression, and any 64 within those bounds are taken, a dash ahead of them too.
- They are typed as every word of `run` is (`quoted`): as it is where it is of letters, digits and `_+:,./-`
  alone, and else in single quotes, a single quote and a backslash of its own each outside of them behind a
  backslash. That is one word to sh, bash, zsh and fish alike, `!`, `$` and a space in it among them; a tab or a
  line's end, which a line editor acts on in quotes too, is in none that is typed.
- `TestArgumentsThatNoLineTakesAreNeverTyped` has each byte of a file be every other one, its sum made good, and
  `TestAnArgumentReachesTheProgramAsItWas` types nineteen words of such to each shell at its prompt.

### When it is saved

- A change of the tree, or of what [that tells](#what-it-tells-of-a-session), sets a timer: for a second
  later, or for `every` after the last save where that is more. With all at rest none is set, so
  saving wakes a server at rest never. A layout that is as it was written last is not written.
- A save asks the kernel for each session's program and directory as it is made, whatever set it off.
  A `cd` in a pane that no client shows sets one off as any does: the shell writes its next prompt, the
  session is looked at 100 ms later, and the tree tells another directory. One that writes nothing, a
  program's own, sets off none, and is kept with the next, the last at the latest.
- The save's file is written with nothing held. Lines are read as a search reads them, 256 rows at a
  step and with a rest between two while the program writes, of those sessions alone that wrote since.
  Where a program writes so fast that history lets go of lines ahead of the save, as `yes` does, the last
  1,600 or so are read in one step instead.

### As a server ends

- Told to end, it saves at once, the layout ahead of any lines, and marks it so. A shell that ends between
  the two, and a program that is gone from in front of its shell by then, count as there, as they were told
  to end too.
- Killed, or lost with the machine, it leaves the last save, which has no such mark.
- With its last session it takes the files away: the next server starts with none.

A machine that goes down ends the shells and the server in any order, and nothing of a shell's end says
why: hung up, bash dies of the signal, zsh exits with 1 and fish with 0. So one that ends by itself, and
not by a client's `Kill` or `Change`, counts as there for five seconds:

- The layout as it was ahead of the end is held in memory for as long, one each quarter of a second at
  most. Told to end meanwhile, the server keeps the oldest of those, with what lives on as it is by then.
- No save by the clock is made meanwhile, so that the file has the session yet: that holds what a
  server killed, and not told, leaves.
- With the last session gone the server stays for that long, its socket and its lock with it, and only
  then takes the files away and ends. A client that comes meanwhile has it start a new session.
- So who ends his last shell is brought back nothing, unless the machine goes down within the five
  seconds: then he is brought back that one.

### As one starts

- It answers a client's connection at once, and what that asks once all is brought back: a client shows
  nothing until then, and then all of it.
- The file is renamed `sessions.last` before it is read. A server that it ends so leaves the next one
  nothing to try again, which says where the file is and starts with no session; a file that is refused
  stays the same way. As soon as all is back it is saved anew.
- Each shell is the settings', or the user's, in its pane's directory, or at home where no program can
  start there. One that does not start has its pane taken out. Where none does, as with a `shell` that is
  no program, the file is put back for the next start.
- With `-anyway`, as a client starts it whose settings are refused, a server goes by what is left of them
  (`config.LoadRest`). Where those of `[restore]` are refused it does not open the shelf at all: with `every` 0 for want
  of a better it would empty it, and with `history` 0 take the lines away. It says that the file waits, and refuses to be
  replaced while that is there (`server.waiting`).
- Ahead of the shell its core is fed the lines that were kept, and one of the server's own: from when
  they are, whether the server was ended, and what the pane lost. What a shell writes in its first five
  seconds is no output unseen.
- A program's line is typed as soon as a shell takes keys as they come (`ICANON` is off, which a master
  tells of), ten seconds at most: typed ahead of that it would show twice, or be the answer to what the
  shell asks as it starts. The shell has read one for 50 ms by then, as a file of its own may turn the
  terminal so and then run a program. The words are quoted for sh, bash, zsh, fish and ksh alike; csh, tcsh, nu and
  elvish, which read quotes in ways of their own, are typed a line that has none.
- What was brought back and what was not, and since when nothing can be kept, is told each client once that
  asks for it, for as long as the server is there, with the time it came to be so
  ([wire.md](wire.md#messages)); and once to who asks by the word for it ([wire.md](wire.md#frames)), as
  `alterm ls` does.

### What a pane's shell is

- It is told by the kernel and not by the settings' name, which may be a script's: by the name it runs
  under (`shellNames`), and by arguments that hand it neither a script nor a command (`-c`). So one that a
  script becomes by `exec` and one that it starts beneath itself are alike, and so is one a shell's own file
  goes over to.
- What takes the keys is the program begun last in the terminal's foreground process group, of those that
  hold the terminal: as their standard input, or open beside their three, as fzf has it behind a pipe. A
  script runs its programs in its own group, and so does a shell while it reads its files: a tmux that
  either of them starts is in front there though the group is the script's or the shell's, and is typed
  nothing. Nor is an ssh, nor a script that asks something itself. `alterm ls` says what was in front.
- At its prompt a shell sleeps. One that is yet to start the next program of a file, the terminal turned by
  the one before, does not, however long it waits for a processor.
- A program that a shell's file leaves behind it (`&`) is in the shell's group too, but holds no terminal in
  bash. fish leaves one that does as it first starts, for a second or so, and the line waits for its end.
- `/etc/shells` is no judge: Debian's tmux and screen put themselves there.
- A shell at its prompt is kept with no name, and nothing is said of it: the pane has another. One that ran
  a script is kept by its name, and so is any other program, though the settings' script may start it again.

## Updates

- Each client is owed, for each session, the rows changed since its last update
  and the lines scrolled since, and the state where it moved since: a cursor, a
  mode or a count with no row is an update of no rows. A scroll moves the marks
  up with the rows, so a row changed and then scrolled is owed where it lies. A
  session whose program writes nothing owes nothing.
- An update reads the owed rows from the core as it is made, and the extras of
  those the core marks as holding any. One is in flight a client: the next goes
  once an `Ack` names it, carrying all that changed meanwhile, so a client that
  never acknowledges is sent nothing more and costs its marks alone.
- A line that a shell's editor holds goes to each client that asked for those as it is said, ahead of the next
  update, whose state counts it: what a client was sent is known by that count, and the core has the last eight, so
  nothing is kept for a client that is slow. Who did not ask is not woken for one.
- A screen is no larger than an update of every row, each cell with its extras,
  carries in a frame.
- While the program holds a synchronized update open (mode 2026) the updates
  wait, up to 150 ms.

## Fetches

A `Fetch` is answered from the core under the session's lock, as the reader
answers a `History`: a link's URI, a selection with the count it was put at,
or the colors the program set. A link no longer held, and a kind no `Fetch`
names, are answered with no bytes.

## Searches

- A search reads the core on a goroutine of its own, one a client, which ends once the
  client has none. It copies 256 rows at most, and no more than 32,768 cells, under the
  session's lock, and matches them once it has let that go: between two of its steps the
  program's writes are fed, input typed and updates made.
- While the program writes, a client's steps are 0.4 ms apart at least, those of one search
  and the next alike. A session that finds its lock held sleeps, to be woken costs it more
  than the step it waited for, and the search, awake, has the lock again first: with no
  rest one on a core of its own took a program from 65 MB/s of text to 19. A session that
  is asleep has not been fed, so a step is told of a writer by the one before it too.
- Forth it goes to the newest line there was as it began, so that a program which writes
  faster than it reads keeps none going; back, to the oldest held as it comes there.
- A later search ends the one before at the step it is in, and so does the client leaving.
  One in a session let go of, its program ended, ends as unanswered: the client is told
  of that by its `Exited`.
- What a cell is to a search, and where it lies in a text, is `view.Search`'s alone. That
  is handed rows and knows of no session, and each rune costs it as much whatever the
  text: Knuth, Morris and Pratt's automaton, which a wrap or a step's end does not reset.
- The text is laid in cells as a core lays it. A cell matches one of the text's where their
  first runes do and each rune that joins the text's is among those that join it: `e` finds
  an e with any mark, and one typed with its mark an e with that mark. The automaton needs
  letters that match alike wherever they match at all, so it goes by the first runes, and a
  bit for each cell of the text beside it says whether a match as far as there lacks a mark.
- Text and cells are read in one form, by Unicode's canonical decompositions: é is an e with its
  mark whether it was written as one rune or as two, on either side, and й an и with its own. A
  syllable of Hangul is one letter, however written. Those tables, `golang.org/x/text/unicode/norm`,
  are 119 KB of the build that is the terminal alone, and font brings them into the other.
- A session keeps each cluster's runes as it is made, and a step takes them under the lock
  and reads its rows by them outside it.

### By an expression

`view.Expression` is handed rows as `view.Search` is, by the same steps, and knows as little of a session. Go's `regexp`
reads forth alone, and what `^`, `$` and `\b` match hangs on what is beside, so a line is had whole before it is matched:

- The rows of a line that wraps are held from one step to the next until its first or its last has come; most steps hold
  whole lines, and match each by itself. Forth it begins at the first row of the line it is in, back at the last.
- A line may be every row of a history, and 65,536 cells are the most that are held. A longer one is parted at each row whose
  number is a multiple of as many as make that, so that back and forth, from wherever, have the same parts.
- What it matches with is made with the session let go of, and of half as many rows a step as a text's, as the matching
  leaves nothing of the last step's at hand for the next copy: so it holds the session no longer than a text's does.
- The work a character may take is bounded by the expression's size, told before it is compiled (`size`): 1 KiB of text may
  ask for a million instructions. One of the 2,048 that are taken needs 0.8 s to go over a line of 65,536 cells once, a
  usual one 0.1 to 2 us for a row. One that reads on to the line's end behind each match, as `a.*z|a`, goes by the square
  of its length: 4 to 15 s for 32,768 cells. A step is not broken off, so a later search, or `alterm update`, waits that long.
- A hand-over has it as the message that the client sent, ahead of those it sent since: the list is as it was, and an
  alterm of before looks for the text as it stands.

## A cell on a new width

- A `Where` is asked of the core on a goroutine of its own, one a client, by steps: the core reads 512 rows at most
  at one, or 128 whose cells it goes through, and the session is let go of between two, and fed, as between a
  search's. While the program writes, steps are 0.4 ms apart as those are.
- What a step found the core keeps, so that a client that leaves, or another that asks for the same width, loses
  none of it. The questions still open go with a hand-over, and are asked of the new server's core.

## Input

A client's events are sent through terminal's encoders as the modes the program
set ask: keys, which come in full, by `AppendKey` with its cursor-key and keypad
modes and key-protocol flags, a key those cannot say sent as nothing;
pastes by `AppendPaste` bracketed or not, focus by `AppendFocus` with mode 1004
alone, and pointer events by `AppendMouse`, in SGR's form with 1006, only as
1000, 1002 or 1003 ask: presses and releases, drags, every move.

## Measured

Linux, 4 vCPUs of a Xeon at 2.1 GHz, `go test -bench`, the median of five runs.

An update's making at 240x66, `BenchmarkUpdate`, no allocation, on 4 vCPUs of
a Xeon at 2.3 GHz, the v0.6.1 server's test binary, a copy of it as a control
and this one's, in turn twelve rounds, pinned to one core; benchstat's medians
in ns, the bytes an update takes, and callgrind's count of instructions:

```
change          v0.6.1   control   this   bytes/update        instructions
one row            166       204    204   2,975 -> 2,985      3,271 -> 3,490
every row        5,851     6,762  6,171   190,175 -> 190,185  56,245 -> 56,584
a line scrolled    178       191    199   2,975 -> 2,985      3,269 -> 3,484
```

The control read 22 % from the binary it copies, and this one reads within it.
The ten bytes are the state's two counts and the planes' none; the instructions,
some 220 an update, are the planes asked for and the state kept to owe by.

A session's throughput from its terminal's read to its core, `BenchmarkThroughput`:
a program writing 16 MiB of text, words of 1 to 9 letters, one in six colored, in
lines of 20 to 200 columns, at 240x66. v0.3.0's core took 80 % of it in `Feed`,
most of that moving every row at each line feed; v0.4.0's moves row numbers. On
4 vCPUs of a Xeon at 2.3 GHz, the two builds and a copy of the first in turn six
rounds, benchstat's medians in MB/s:

```
client                    v0.3.0   v0.4.0
none                       11.99    44.90
one acknowledging each     11.18    45.98
```

The same with the v0.6.1 server, a copy of it as a control and this one, in
turn twelve rounds, pinned to three cores, MiB/s:

```
client                    v0.6.1   control    this
none                       55.78     56.11   67.30
one acknowledging each     43.79     48.38   51.79
```

This one read faster than both, p ≤ 0.007, as it did in a first run; nothing
in it makes a session faster, so it is read as no slowdown and no gain.

With the tree, against the build before it (v0.25.0) and a copy of that, on 4 vCPUs of a Xeon
at 2.1 GHz, in turn: `BenchmarkUpdate` in sixteen rounds on one core, `BenchmarkThroughput` in
twelve on three, and `bench`'s rows in eight of 64 MiB, each process on a core of its own,
`plain` in fourteen of 128 MiB; benchstat's medians:

```
                                        before      copy      this
an update of one row, ns                   332       297       266
             every row, ns               7,711     7,684     7,694
             a line scrolled, ns           283       334       271
throughput, no client, MiB/s              53.3      52.6      52.6
            one acknowledging each        44.6      43.8      44.9
plain, MiB/s                              96.8      99.9      97.0
styled                                    80.1      79.5      82.4
scroll                                    16.2      16.0      16.3
frames                                     109       101       107
a key to the screen, ms                   0.97      0.95      0.97
idle, wakeups/s                              0         0         0
```

- benchstat finds no change in any row (p ≥ 0.16), and a read of 3 KB takes as many instructions
  to be fed, 161,000, within callgrind's 0.2 %. `plain` had read 8 % under the build before in
  the eight rounds of 64 MiB, and 3 under the copy: hence its fourteen.
- Ten sessions at rest wake the server twice in a minute, whether a client reads the tree or
  none does, as they did before. Where one of them writes ten lines a second it wakes 41 times
  a second for 31, and takes 1.35 ms of CPU a second for 1.0: that is the one look a second, a
  timer that wakes Go's runtime, and not what the kernel is asked.

With a row kept as text and history packed ([core.md](core.md#the-core-in-go)), against the
build before (v0.28.0) and a copy of it, at 2.3 GHz, in turn: `BenchmarkUpdate` in fourteen rounds
on one core and `BenchmarkThroughput` in twelve on three; medians, and `bench`'s rows in
[bench.md](bench.md):

```
                                        before      copy      this
an update of one row, ns                   174       173       175
             every row, ns               5,546     5,552     5,592
             a line scrolled, ns           173       173       174
throughput, no client, MB/s               79.1      85.3     115.8
            one acknowledging each        72.1      73.4      93.8
```

With a shell's marks and each read asking for more by a flag (`Settled`), against the build before
(v0.31.0) and a copy of it, in turn on another machine: `BenchmarkUpdate` in fourteen rounds on one
core and `BenchmarkThroughput` in six on three; `bench`'s rows in eight of 64 MiB, each process on a
core of its own, and `plain` in twenty of 128; medians:

```
                                        before      copy      this
an update of one row, ns                   248       249       247
             every row, ns               7,851     7,835     8,022
             a line scrolled, ns           246       244       258
throughput, no client, MB/s               64.9      67.9      69.2
            one acknowledging each        56.5      59.4      58.9
plain, MB/s                              100.8     100.9     100.9
styled                                    98.2      96.1      97.8
scroll                                    18.6      18.3      19.0
frames                                     111       112       109
a key to the screen, ms                   0.95      0.96      0.93
idle, wakeups/s                              0         0         0
```

- A mark is found among a million lines with a prompt every twenty, 166,000 marks, in 0.08 us where it
  is the last, 0.17 half a million lines back, and 280 where there is none of its kind.
- A program that asks for its session's facts, started for that, has them in 3.5 ms.

With what is told of a client's colors, a command's time and a selection asked for, against v0.36.0,
whose core and server are those of the build before, and a copy of it: instructions under callgrind,
those of `BenchmarkFeed` in millions a pass, of ten passes less one, forty for the last; those of an
update and of a read of 3 KB fed to a session, plain and ahead of it a prompt and a command with their
four marks, of 10,000; and `BenchmarkThroughput` in six rounds in turn, medians:

```
                                        before        copy        this
Feed, plain                              96.66       96.66       96.63
      styled                            243.44      243.44      243.43
      utf8                              529.24      529.26      529.25
      marked                            118.03      118.02      117.08
      frames, plasma                    188.92      188.83      188.80
      frames, scroll                     42.70       42.69       42.67
an update of one row                     3,429       3,425       3,427
             every row                  57,376      57,333      57,380
             a line scrolled             3,423       3,428       3,422
a read of 3 KB fed                     134,160     134,169     134,178
             with a command            139,425     139,436     140,736
throughput, no client, MB/s              102.4       101.3       106.0
            one acknowledging each        89.5        85.6        86.4
```

- A mark is twelve bytes for eight, and takes fewer instructions to lay, as whether its row is full is
  asked of the one mark that says so. A read that ends a command and begins one takes 1,300 more, for the
  times, and the mark looked back to of one that ended unseen.
- Ten sessions at rest, their shells with marks, wake the server twice in a minute, as before.
- What the times take in memory is [above](#a-commands-time).

With what a script asks, against v0.39.1 and a copy of it: `BenchmarkFeed`'s binary is byte for byte the one
before; instructions under callgrind, of six rounds less one of 3,000 to 20,000 each:

```
                                        before        copy        this
a read of 3 KB fed                      56,507      56,510      56,500
an update of one row                     3,423       3,425       3,422
a key typed                                467         467         490
a frame of one row                       3,265       3,266       3,281
           every row                    53,014      53,070      53,046
```

A command of the command line from its start to its end, medians of 101 in ms on a quiet machine, with a client on
the tab of four panes, and tmux 3.4's for the same. `/bin/true` takes 1.09 by itself.

```
                        alterm      tmux
facts                     3.45      2.92    display-message -p
read, a screen            3.51      2.69    capture-pane -p
type                      3.02      2.60    send-keys -l
press                     3.42      2.60    send-keys
focus                     3.42      2.64    select-pane
swap                      3.41      2.85    swap-pane
layout                    3.54      2.86    select-layout
sync                      3.25      2.72    synchronize-panes
split, of true            3.59      4.41    split-window
new -d, of true           3.90      4.71    new-window
ls                        3.44      3.40    list-panes -a
```

- Most of it is the start of a binary of Go and its settings read. The [usage page's](usage.md#panes-by-a-script) tab of four panes, eleven commands and
  three waits for a shell, is there in 0.17 s.
- 100,000 lines of 80 columns are read, and printed, in 0.32 s.
- Ten sessions at rest wake the server twice in a minute, as before.

With what version 10 of the messages has, against v0.40.0 and a copy of it, instructions under callgrind and the
bytes of an update:

```
                        before      copy      this    bytes, before and now
an update of one row     3,427     3,410     3,389      3,002     3,002
          every row     57,330    57,334    57,687    190,202   190,202
          a line up      3,420     3,439     3,383      3,002     3,002
```

- An update of one cell of a screen of 80 columns, its row, is 1,066 bytes as it was. One that tells of another color
  of the cursor is four more, 110 for 106 with no row, and so is one that counts an editor's lines, to a client that
  asked for those: neither count nor color goes with any other.
- An update of every row takes 5 instructions a row more, to ask which screen's that is.
- Where a cell a million rows back went is found in 12 ms where a row is a line, and in 31 where two are, in steps
  that hold the session 5.5 and 7.1 us, the median, and 33 the longest of a thousand; a search's of the same lines hold
  it 12 and 34 (`BenchmarkWhere`, `BenchmarkSearch`). The next cell of that width is told at once or from there on.
- A session drawn over as fast as it takes it, 64 KiB at a time, is fed 1,269 MB/s with no one reading its lines, 1,173
  while cells are looked for so one after another, and 1,143 while a text is (`BenchmarkFedMeanwhile`).
- Ten sessions at rest, their shells with doc/shell.md's lines, wake the server twice in a minute, as before, a client on
  a tab of theirs or none.

What the kernel is asked at a look, `BenchmarkForeground` in `pty`, on a machine of 1,000 processes
beside the session's own; FreeBSD is 15.1 in qemu, which emulates its processors:

```
                                                          us    Linux   FreeBSD, emulated
a shell, or a job whose first program runs                          5                 150
a pipeline whose first program ended, searched for                 15               1,150
the same where the 1,000 processes are the session's own       11,000               1,170
```

- A search on Linux goes by the session's processes and on FreeBSD by the machine's. It is had
  once for a pipeline, as the program it finds is told of until that ends; one of more than a
  millisecond so costs at most 11 ms in five seconds, on a goroutine that holds nothing.

A search of a million lines of 80 columns, `BenchmarkSearch`: its steps alone, on one core, and
how long a step holds the session, the median. The lines are words of 1 to 9 letters, and then
words that begin with a marked letter each, the text sought with one too. The build before
(v0.28.0), a copy of it and this one, medians of five rounds in turn on a quiet machine:

```
                                             ms                  held, us
                                   before  copy  this      before  copy  this
back to the oldest line               179   181   135        20.0  20.7  10.8
back to none                          178   194   135        19.5  21.2  10.9
forth to the newest line              163   169   122        19.2  20.1  10.2
back to the oldest line, marked       343   369   326        19.8  22.6  18.7
back to none, marked                  355   367   340        20.0  24.2  19.6
forth to the newest line, marked      375   405   349        23.7  27.6  22.6
```

- A step unpacks the rows it reads, so a pass takes a third more instructions than over rows kept
  as cells, and a quarter more where they are marked. It takes less time over a long history, a
  tenth of whose bytes it reads. Over one of 10,000 lines it takes what it did, 1.4 ms and 3.1
  marked, and a step holds the session 9 us, and 12 marked, for 9. Where another's thread keeps
  the core busy too, which a copy of cells minds little, that is as much as 13, and 21.
- A row allocates nothing: the allocations are the text's tables and one step's cells, which the
  next takes over.
- While one ran back over a million lines a program wrote a line each time its last was on
  a client's screen: 57,000 to 74,000 of them, each there within 1.2 to 2.8 ms, and the
  search took 1.6 s. With no rest between the steps they were 186 to 276, within 3.6.
- What a program and a key lose to searches without end is in [bench.md](bench.md).
- The dearest text there is, a kilobyte of marked letters over rows of the same one, costs
  34 ns a cell.

With é read in one form, four cells looked at at once, and an expression beside a text, against v0.44.0 and a copy of
it: medians of five rounds in turn on a machine at 2.1 GHz, and millions of instructions under callgrind for the same over
50,000 lines, twice:

```
                                             ms                  held, us         instructions, millions
                                   before  copy  this      before  copy  this      before   copy   this
back to the oldest line               157   155   121        12.2  12.2  11.9
back to none                          156   159   119        12.3  12.2  12.0       227.8  227.8  191.4
forth to the newest line              142   143   116        11.7  11.7  11.6       212.1  212.0  191.2
back to the oldest line, marked       387   394   316        21.7  21.9  21.4
back to none, marked                  390   390   321        21.7  22.3  21.7       371.3  371.2  278.9
forth to the newest line, marked      382   382   315        21.4  21.2  21.1       371.5  371.6  280.0
an expression, back to none                       1,559                    6.9
an expression, forth                              1,564                    6.6
an expression, back to none, marked               2,353                   11.1
an expression, forth, marked                      4,950                   12.8
```

- Most letters differ from their other case in one bit, so a cell takes one test and not two, and a cluster's first rune is
  looked up once. That pays for é: with or without marks a text takes what it did or less in rows of French or of Czech,
  as one that begins with é is looked for by the runes that have that mark, and passes each e. One of Cyrillic or of
  ideographs takes less to match in rows of its own than it did, and one of Latin letters in those rows 16 and 12 % more.
- An update takes the instructions it did, 3,394 of one row for 3,395 and 57,673 of every row for 57,654, and
  `BenchmarkThroughput` reads 73.9 MB/s with no client and 69.5 with one, for 73.7 and 69.8.

The collection that hands memory back, `BenchmarkHandBack`: with thirty sessions of 100,000 lines
at 161 columns, and one that cleared as many, it takes 3.2 ms, and one of the thirty waits at the
longest 0.12 ms for a line to be fed meanwhile, for 0.02 in as long without it. A server whose one
session holds a million lines of 150 characters, 169 MiB, is at 10 three seconds after that is
cleared, and at 9 as soon after it ends beside another. Left to Go it was at 169 past four minutes.

Thirty sessions of 161 columns kept for the next server and brought back, `BenchmarkShelf`, each with
100,000 lines of words, some colored, on 4 vCPUs of a Xeon at 2.6 GHz with a disk that syncs in under a
millisecond; medians of three. A save here has every session's lines anew; one by the clock has those
that wrote:

```
lines kept of each              none     1,000    10,000   100,000
a save, ms                       1.0        50       275     2,230
bytes on disk, MB              0.004       2.4      23.5       234
memory at its peak, MiB        + 0.1       + 2      + 10      + 53
brought back, ms                  15        25        95       800
```

- Of that server's processes as a whole, with bash: told to end by a signal it is gone in 18, 53, 222 and
  662 ms, and the next has its tree for a client 39, 55, 129 and 770 ms after it is started, at 11, 15, 44
  and 362 MiB at most.
- At rest a server of thirty sessions wakes 4 to 6 times a minute, whether it keeps nothing, or keeps them
  each second or each minute.
- With no lines kept a save touches no core: it has a session's lock for as long as its directory is
  copied. While 10,000 of a session's lines are read, over and over, that is fed 4 KiB at a time at 205 MB/s
  for 239, and a read waits 54 us for 40, the 99th of a hundred. A program so fast, twice what a
  pseudo-terminal carries, outruns the save: the one step that reads the last then holds it 1.6 ms.
- While nothing is saved nothing is slower: `BenchmarkFeed`'s binary is the one before, byte for byte;
  callgrind counts 1,416 instructions for a frame of one row and 26,054 for one of every row, for 1,414 and
  26,058, 3,378 for an update of a row, as before, and 133,368 for a read of 3 KB fed, for 133,386; and
  `BenchmarkThroughput` reads 87.0 MB/s with no client and 71.5 with one, for 88.2 and 72.8, where a copy of
  the build before reads 82.2 and 72.6, medians of six rounds in turn.

The server updated to itself, whole, `bench -measure update` ([bench.md](bench.md)): the
longest one of its programs waited for its terminal's answer, from the ask to the server's,
and the memory. The build before (v0.28.0) and this one, medians of six rounds in turn with a
copy of the one before, which is within 4 % of it:

```
                                 ms                     MiB
                         a program  asked to   the server  both at    what
                         waits      answered   before it   the peak   crosses
10 of 10,000 lines at 240
  before                     218        220          530        872      18.5
  this                        32         34           29         75      18.5
1 of 1,000,000 at 80
  before                   2,006      2,010        1,916      3,048      84.8
  this                       215        217           94        273      84.8
```

- Ten sessions of 100,000 lines at 240 columns, filled by the same words, wait 332 ms: the server
  has 198 MiB before it and both 583 at the peak, and 185 cross.
- To make the core of a million such lines, each found sound and copied, takes 67 ms by itself,
  and it is done twice, by the stand-in and by the new server; the rest is the bytes written and
  read and the binary's start. The sessions are saved, and made, side by side, and each one's own
  rows one after another.
- The build before had to fill 12 bytes a column with a core made anew. On FreeBSD 15.1 in qemu,
  which emulates its processors, that took it 3,619 and 41,431 ms; this one is not measured there.
- A server that is not replaced pays nothing: as the hand-over came, `BenchmarkFeed` and
  `BenchmarkUpdate` took the instructions they had within 0.3 % (callgrind), and
  `BenchmarkThroughput` and bench's workloads, keys and idle runs showed no change (p ≥ 0.08).

A session's start, from an `Attach` to the update that first shows `/bin/sh`'s
prompt, the median of four rounds of 60 with the two builds in turn: on FreeBSD
15.1 in qemu under emulation, 133 ms where the shell leads its session and 244 ms
under the leader, which adds a start of Go and a fork; on Linux, 1.4 ms.

A FreeBSD terminal starts at 38400 baud, Linux's, where its own is 9600: its
output queue holds two seconds at its speed. On FreeBSD 15.1 in qemu, 4 MiB that
`cat` writes take a master 2,995 reads at 9600 and 958 at 38400 (Linux: 928).
