/* altcore.h: the core boundary in C. A library with these functions is a core of
 * alterm's, which package core/clib calls from Go. doc/core.md is the contract of both,
 * and core/coretest the suite that holds any such library to it. */
#ifndef ALTCORE_H
#define ALTCORE_H

#include <stddef.h>
#include <stdint.h>

#ifdef __cplusplus
extern "C" {
#endif

/* BEGIN GENERATED: go test ./core -update writes it from Go, whose names its comments have */

/* Cell is a screen cell, terminal's own: twelve bytes, a rune, two colors and
 * the attributes that say how to read them */
struct core_cell {
	uint32_t rune;
	uint8_t fg[3];
	uint8_t bg[3];
	uint16_t attrs;
};

/* Extra is what a cell holds past its twelve bytes, in a plane beside its row,
 * terminal's own: the link it is part of, whose URI Core.Link gives, and its
 * underline's color. Zero is nothing. */
struct core_extra {
	uint32_t link;
	uint8_t under[3];
	uint8_t kind;
};

/* How an Extra's Under is read, by its Kind */
#define CORE_UNDER_TEXT 0 /* the underline takes the text's color */
#define CORE_UNDER_RGB 1 /* Under is the color */
#define CORE_UNDER_INDEX 2 /* Under.R is a palette index */

/* Concealed is a bit of an Extra's Kind that is the core's and not terminal's: the cell's rune is there and is
 * not to be drawn, nor any underline (SGR 8). Whoever hands an Extra on to a terminal takes it out. */
#define CORE_CONCEALED 4

/* A cell's Rune from ClusterFirst on is the number of a grapheme cluster, a rune
 * and those that joined it, whose runes Core.Cluster gives. A core numbers its
 * clusters in the order it makes them, ClusterMost at most: the numbers terminal
 * has past those are a client's own. */
#define CORE_CLUSTER_FIRST 0x110000
#define CORE_CLUSTER_MOST 64512

/* Form is the version of the form Save gives a core in, which doc/core.md lays out,
 * FormLeast the oldest that Load takes, and PartMost the bytes a part has at most. From
 * PartLate down are the parts that a core of before there were any does not take, and from
 * PartLines down those that came later still. */
#define CORE_FORM 1
#define CORE_FORM_LEAST 1
#define CORE_PART_MOST 4194304
#define CORE_PART_LATE -65536
#define CORE_PART_LINES -131072

/* ABI is the version of the boundary in C, which a library answers with: any change to
 * altcore.h makes the next */
#define CORE_ABI 5

/* PaletteLen is how many colors Palette gives, and ColorsLen how many a terminal has, as Own
 * numbers them: Palette's, those of OSC 12 to 19 from 258 on, the cursor's the first, and those
 * of OSC 5 from 266 on */
#define CORE_PALETTE_LEN 258
#define CORE_COLORS_LEN 271

/* Behind is the first row, as Rows numbers them, of the main screen's while the alternate one shows:
 * row Behind+y is its row y, and is erased cells while the main one shows */
#define CORE_BEHIND 65536

/* The selections a program sets, as Clipboard numbers them */
#define CORE_SEL_CLIPBOARD 0 /* OSC 52's c, and its selection named by none */
#define CORE_SEL_PRIMARY 1 /* its p and s */
#define CORE_SELECTIONS 2

/* What a program may do with the system's selections, a bit each, as Own tells a core */
#define CORE_MAY_COPY 1 /* put its own there */
#define CORE_MAY_PASTE 2 /* ask for what is there */

/* The marks a shell prints by OSC 133, as Core.Mark finds them and State has the last */
#define CORE_MARK_PROMPT 1 /* A: its prompt begins */
#define CORE_MARK_LINE 2 /* B: the command line begins */
#define CORE_MARK_OUTPUT 3 /* C: a command begins, and what it prints */
#define CORE_MARK_END 4 /* D: the command ended */
#define CORE_MARK_FAILED 5 /* to Core.Mark alone, a MarkEnd that ended a command with a status but 0 */

/* MarkMost is how many marks a row holds: one more is dropped */
#define CORE_MARK_MOST 255

/* LineMost is the bytes of a command's line that is kept: a longer one is not told of */
#define CORE_LINE_MOST 65536

/* Mark is where a shell's mark stands: before cell X of row Y, or with X the width past its
 * last; the status that MarkEnd gave, -1 where it gave none; and which command it began or
 * ended, by State.Commands as that one began, 0 for none or one not known any more */
struct core_mark {
	int32_t y, x, status;
	uint32_t command;
};

/* EditsHeld is how many of the lines that a shell's editor says a core keeps, the last ones */
#define CORE_EDITS_HELD 8

/* Edit is a line that a shell's editor holds, by State.Edits as it said so, 0 for one the core holds no
 * more; Commands as State's was then; the question, 0 to 9, that it answers, -1 where a line begins; and
 * its cursor in runes, as the shell has it: LineMost at most, past the line's end or not */
struct core_edit {
	uint32_t n, commands;
	int32_t asked, x;
};

/* Place is a cell: X of row Y, as Rows numbers them */
struct core_place {
	int32_t y, x;
};

/* What Where answers */
#define CORE_WHERE_NONE 0 /* the core knows no row that was that */
#define CORE_WHERE_FOUND 1 /* its place now */
#define CORE_WHERE_MORE 2 /* not yet: asked again it goes on from as far as it came */

/* State is what a view and an input encoder read of a core beside its cells.
 * It is laid out as its C struct: fixed-width fields and no pointers. */
struct core_state {
	int32_t cols, rows;
	int32_t cursor_x, cursor_y; /* within the screen */
	int32_t history; /* lines of history held */
	uint32_t modes; /* the modes in force */
	uint64_t lines; /* the screen's top row's line number: row y is line Lines+y */
	/* Titles set, bells rung, colors set or reset, selections set and clusters
	 * made so far */
	uint32_t titles, bells, colors, copies, clusters;
	/* Of what a shell said: the commands begun and the directories told so far, the status
	 * of the last command, -1 while it runs and where it was not told, and the last mark */
	uint32_t commands, dirs;
	int32_t status;
	uint8_t mark; /* MarkPrompt to MarkEnd, 0 for none yet */
	uint8_t keys; /* the key protocol's flags in force */
	uint8_t cursor; /* the cursor's shape as DECSCUSR numbers it, 0 the terminal's own */
	uint8_t asked; /* which selection each of the last eight questions was for, the last's the lowest bit: set for the primary */
	uint32_t asks; /* the questions for a selection so far, but those a program that may not is answered at once */
	uint32_t cursor_color; /* the color the program set for the cursor, OSC 12, as Palette has one, 0 for none */
	uint32_t edits; /* the lines that a shell's editor said it holds so far, which a saved core has none of */
};

/* Mode is the set of modes a program has turned on */
#define CORE_MODE_CURSOR_VISIBLE 0x1 /* DECTCEM, 25 */
#define CORE_MODE_ALT_SCREEN 0x2 /* the alternate screen, 1049 */
#define CORE_MODE_APP_CURSOR 0x4 /* DECCKM, 1: cursor keys as SS3 */
#define CORE_MODE_APP_KEYPAD 0x8 /* DECKPAM */
#define CORE_MODE_BRACKETED_PASTE 0x10 /* 2004 */
#define CORE_MODE_FOCUS_REPORTS 0x20 /* 1004 */
#define CORE_MODE_MOUSE_CLICK 0x40 /* 1000: presses and releases */
#define CORE_MODE_MOUSE_DRAG 0x80 /* 1002: and moves with a button held */
#define CORE_MODE_MOUSE_MOTION 0x100 /* 1003: and every move */
#define CORE_MODE_MOUSE_SGR 0x200 /* 1006: reports in SGR's encoding */
#define CORE_MODE_SYNCHRONIZED 0x400 /* 2026: an update is open, its frame not yet whole */
#define CORE_MODE_REVERSE_SCREEN 0x800 /* DECSCNM, 5: the screen drawn with its colors swapped, its cells as written */

/* Attr represents text attributes, how to read a cell's colors, and whether it
 * holds a wide rune or that rune's second column (bitmask) */
#define CORE_ATTR_NONE 0x0
#define CORE_ATTR_BOLD 0x1
#define CORE_ATTR_DIM 0x2
#define CORE_ATTR_ITALIC 0x4
#define CORE_ATTR_UNDERLINE 0x8 /* a single underline, or the shape AttrUnderlineShape names */
#define CORE_ATTR_BLINK 0x10
#define CORE_ATTR_REVERSE 0x20
#define CORE_ATTR_FG256 0x40 /* Fg.R is 256-color palette index */
#define CORE_ATTR_BG256 0x80 /* Bg.R is 256-color palette index */
#define CORE_ATTR_FG_DEFAULT 0x100 /* Fg is the terminal's own (SGR 39); Fg is ignored */
#define CORE_ATTR_BG_DEFAULT 0x200 /* Bg is the terminal's own (SGR 49); Bg is ignored */
#define CORE_ATTR_STRIKETHROUGH 0x400
#define CORE_ATTR_WIDE 0x2000 /* Rune is drawn in this column and the next, an AttrSpacer */
#define CORE_ATTR_SPACER 0x4000 /* the second column of the wide rune before it; Rune is 0 */

/* An underline's shape, AttrUnderline with the two bits AttrUnderlineShape masks */
#define CORE_ATTR_UNDERLINE_DOUBLE 0x808
#define CORE_ATTR_UNDERLINE_CURLY 0x1008
#define CORE_ATTR_UNDERLINE_DOTTED 0x1808
#define CORE_ATTR_UNDERLINE_SHAPE 0x1800

/* AttrStyle masks only the style bits (excludes color mode flags and width) */
#define CORE_ATTR_STYLE 0x1C3F

/* AttrFgColor and AttrBgColor mask the bits that say how to read Fg and Bg */
#define CORE_ATTR_FG_COLOR 0x140
#define CORE_ATTR_BG_COLOR 0x280
/* END GENERATED */

/* CORE_ABI as the library was built with it. A caller asks this first, and calls nothing
 * else of a library that answers another. */
uint32_t core_abi(void);

/* A core: one terminal's parser and screen, with the lines that scrolled off it. Calls on
 * one come one at a time, from any thread, and calls on two may run at once. A pointer is
 * to the caller's memory, as long as the call says and good until it returns, NULL only
 * where that is nothing. The library keeps none of it, calls nothing back and takes no
 * signal, and a fault in it ends the process. */
struct core;

/* A core of cols by rows, at least 1 each, that keeps up to history lines, at least 0;
 * NULL where there is no memory for one */
struct core *core_new(int32_t cols, int32_t rows, int32_t history);

/* Lets go of a core: no call names it again */
void core_free(struct core *c);

/* Parses the len bytes at p, what the program wrote, and applies them. A sequence cut at
 * their end goes on with the next call's. */
void core_feed(struct core *c, const uint8_t *p, size_t len);

/* Makes the screen cols by rows, at least 1 each */
void core_resize(struct core *c, int32_t cols, int32_t rows);

/* Copies n rows from row y on, core_state's cols cells each. Row 0 is the screen's first
 * and row -1 history's newest line, and those from CORE_BEHIND on are the main screen's while
 * the alternate one shows; any other row is erased cells. So it is in the next three calls. */
void core_rows(struct core *c, struct core_cell *cells, int32_t y, int32_t n);

/* Copies the extras of the same cells */
void core_extras(struct core *c, struct core_extra *extras, int32_t y, int32_t n);

/* Sets (n + 63) / 64 words whole, bit i % 64 of word i / 64 for row y + i: where its text
 * goes on in the row below with no line end between, and where it may hold an extra */
void core_wraps(struct core *c, uint64_t *words, int32_t y, int32_t n);
void core_planes(struct core *c, uint64_t *words, int32_t y, int32_t n);

/* Sets a bit so for each row of the screen that changed since the last call, and returns
 * the lines the main screen moved up into history by since then: the bits are the rows as
 * they lie after that move */
uint32_t core_damage(struct core *c, uint64_t *words);

/* The screen's size, its cursor and the modes the program set */
void core_state(struct core *c, struct core_state *state);

/* Finds the shell's mark of kind, a CORE_MARK_*, that stands nearest to cell x of row y, the
 * last ahead of it where back is not 0 and else the first behind it, and sets at to it: 1,
 * or 0 where there is none and at is all 0 */
int32_t core_mark(struct core *c, uint8_t kind, int32_t y, int32_t x, int32_t back, struct core_mark *at);

/* Finds cell x of row y of the main screen's and history's, as those were numbered while the
 * state's lines was lines, and sets at to where a new width has taken its text: a CORE_WHERE_*, at
 * all 0 but where it is found. It reads as many as rows rows at most, one whose cells it goes through
 * counted as four, and is to be asked again while it answers CORE_WHERE_MORE. Of a row that was the
 * screen's it tells where that would be, had nothing been written there since. */
uint8_t core_where(struct core *c, uint64_t lines, int32_t y, int32_t x, int32_t rows, struct core_place *at);

/* The CORE_PALETTE_LEN colors the program set: the palette's 256, then the terminal's own
 * foreground and background, each 1 << 24 | red << 16 | green << 8 | blue, 0 for none */
void core_palette(struct core *c, uint32_t *words);

/* Tells the core of the terminal it is shown in, for what a program asks of that: the first n
 * of its CORE_COLORS_LEN colors as core_palette has them, n at most as many, 0 and the rest for
 * ones not known; and what the program may do with the system's selections, CORE_MAY_* bits. It
 * holds until the next call, whatever core_load makes of the core. core_replies has the report of a
 * change of the first CORE_PALETTE_LEN where the program asked to be told: the first call is none. */
void core_own(struct core *c, const uint32_t *words, size_t n, uint8_t may);

/* Gives the program the len bytes at p, what its question n for a selection asked for, where
 * that is one of the last eight by the state's asks and not answered yet: with none that nothing
 * is there. core_replies has the answer. */
void core_answer(struct core *c, uint32_t n, const uint8_t *p, size_t len);

/* Each call from here to core_save returns how many bytes it has, and writes them at buf
 * only where cap is as many: where it is fewer it writes none, to be called with room */

/* The URI of link n, as an extra names it, none where the core holds no such link */
size_t core_link(struct core *c, uint32_t n, uint8_t *buf, size_t cap);

/* The runes as UTF-8 of cluster n, a cell's rune from CORE_CLUSTER_FIRST on, none where
 * the core made no such cluster */
size_t core_cluster(struct core *c, uint32_t n, uint8_t *buf, size_t cap);

/* The bytes that answer the program and were not taken yet: written, they are taken */
size_t core_replies(struct core *c, uint8_t *buf, size_t cap);

/* The title the program set */
size_t core_title(struct core *c, uint8_t *buf, size_t cap);

/* The directory the program told last, OSC 7's URI as it came */
size_t core_dir(struct core *c, uint8_t *buf, size_t cap);

/* The line of command n, a mark's or the state's commands of the last, as its shell told it,
 * none where that told none or the core holds it no more. It is a program's bytes, a control
 * character or any other among them. */
size_t core_line(struct core *c, uint32_t n, uint8_t *buf, size_t cap);

/* The text of the n-th line that a shell's editor said, by the state's edits, and at of what else
 * that said of it: all 0 where it is none of the last CORE_EDITS_HELD. It is UTF-8 of CORE_LINE_MOST
 * bytes at most with no NUL, any other control character among it: whoever printed it. */
size_t core_edit(struct core *c, uint32_t n, uint8_t *buf, size_t cap, struct core_edit *of);

/* What the program last put on selection sel, a CORE_SEL_*, and at set the state's copies
 * it was put there at: 0 where it put nothing, and for any other sel */
size_t core_clipboard(struct core *c, int32_t sel, uint8_t *buf, size_t cap, uint32_t *set);

/* Part n, from 0, of the core saved, none past the last: core_load makes of them a core
 * that goes on as this one does. Behind the last go those from -1 down, what a shell said, behind
 * these those from CORE_PART_LATE down, which commands its marks are of and what the program
 * asked, and last those from CORE_PART_LINES down, the lines of its commands. Each of the three
 * may be left out, with those behind it. It changes nothing. */
size_t core_save(struct core *c, int32_t n, uint8_t *buf, size_t cap);

/* Takes a saved core's parts into one just made, in order, and then one of len 0, which
 * says that the last came: 1 where it could, else 0, and then core_free alone may follow */
int32_t core_load(struct core *c, const uint8_t *p, size_t len);

#ifdef __cplusplus
}
#endif

#endif
