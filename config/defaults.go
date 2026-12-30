// Code generated from alterm.toml by TestTheDefaultsAreTheSettingsFile. DO NOT EDIT.

package config

func ownAs() (file, loose) {
	return file{Frontend: "auto", Maximized: false, VSync: true, TextSize: 24, FallbackFonts: []string{}, SystemFonts: true, Pointer: "terminal", PointerModifier: "shift", ZoomModifier: "ctrl", KeyForm: "full", NestedChords: false, Shell: "", History: 100000, ProgramCopy: true, ProgramPaste: false, Bell: true, Prefix: "ctrl_b", TapTime: 500, Repeats: []string{}, RepeatTime: 700,
			Bindings: spelled{"border_down": []string{""},
				"border_left":    []string{""},
				"border_right":   []string{""},
				"border_up":      []string{""},
				"command_copy":   []string{""},
				"command_select": []string{""},
				"copy":           []string{"y"},
				"copy_list":      []string{""},
				"cursor_find":    []string{""},
				"detach":         []string{"d"},
				"failed_prev":    []string{""},
				"fill":           []string{""},
				"focus_down":     []string{""},
				"focus_left":     []string{""},
				"focus_right":    []string{""},
				"focus_up":       []string{""},
				"fullscreen":     []string{"f"},
				"group_end":      []string{""},
				"group_find":     []string{""},
				"group_last":     []string{""},
				"group_name":     []string{""},
				"group_new":      []string{""},
				"group_next":     []string{""},
				"group_prev":     []string{""},
				"kill":           []string{"&"},
				"layout_below":   []string{""},
				"layout_beside":  []string{""},
				"layout_main":    []string{""},
				"layout_tiled":   []string{""},
				"line_down":      []string{"down"},
				"line_up":        []string{"up"},
				"list":           []string{"s"},
				"list_choose":    []string{"enter"},
				"list_leave":     []string{"escape"},
				"live":           []string{"end"},
				"move_group":     []string{""},
				"move_next":      []string{""},
				"move_prev":      []string{""},
				"new":            []string{"c"},
				"next":           []string{"n"},
				"output_copy":    []string{""},
				"output_select":  []string{""},
				"page_down":      []string{"page_down"},
				"page_up":        []string{"page_up"},
				"paste":          []string{"]"},
				"paste_primary":  []string{"}"},
				"prev":           []string{"p"},
				"prompt_next":    []string{""},
				"prompt_prev":    []string{""},
				"reload":         []string{""},
				"rotate":         []string{""},
				"search_back":    []string{"?"},
				"search_forth":   []string{"/"},
				"select":         []string{"[", "space"},
				"send_1":         []string{""},
				"send_10":        []string{""},
				"send_2":         []string{""},
				"send_3":         []string{""},
				"send_4":         []string{""},
				"send_5":         []string{""},
				"send_6":         []string{""},
				"send_7":         []string{""},
				"send_8":         []string{""},
				"send_9":         []string{""},
				"send_group":     []string{""},
				"send_new":       []string{""},
				"send_next":      []string{""},
				"send_prev":      []string{""},
				"split_down":     []string{""},
				"split_right":    []string{""},
				"swap_down":      []string{""},
				"swap_left":      []string{""},
				"swap_right":     []string{""},
				"swap_up":        []string{""},
				"sync":           []string{""},
				"tab_1":          []string{""},
				"tab_10":         []string{""},
				"tab_2":          []string{""},
				"tab_3":          []string{""},
				"tab_4":          []string{""},
				"tab_5":          []string{""},
				"tab_6":          []string{""},
				"tab_7":          []string{""},
				"tab_8":          []string{""},
				"tab_9":          []string{""},
				"tab_close":      []string{""},
				"tab_last":       []string{""},
				"tab_name":       []string{""},
				"text_erase":     []string{"backspace"},
				"text_leave":     []string{"escape"},
				"text_take":      []string{"enter"},
				"top":            []string{"home"},
				"zoom_in":        []string{"="},
				"zoom_out":       []string{"-"},
				"zoom_reset":     []string{"0"}}, Chords: spelled{"border_down": []string{""},
				"border_left":    []string{""},
				"border_right":   []string{""},
				"border_up":      []string{""},
				"command_copy":   []string{""},
				"command_select": []string{""},
				"copy":           []string{"ctrl_shift_c"},
				"copy_list":      []string{""},
				"cursor_find":    []string{""},
				"detach":         []string{""},
				"failed_prev":    []string{""},
				"fill":           []string{""},
				"focus_down":     []string{""},
				"focus_left":     []string{""},
				"focus_right":    []string{""},
				"focus_up":       []string{""},
				"fullscreen":     []string{""},
				"group_end":      []string{""},
				"group_find":     []string{""},
				"group_last":     []string{""},
				"group_name":     []string{""},
				"group_new":      []string{""},
				"group_next":     []string{""},
				"group_prev":     []string{""},
				"kill":           []string{""},
				"layout_below":   []string{""},
				"layout_beside":  []string{""},
				"layout_main":    []string{""},
				"layout_tiled":   []string{""},
				"line_down":      []string{"ctrl_shift_down"},
				"line_up":        []string{"ctrl_shift_up"},
				"list":           []string{""},
				"list_choose":    []string{""},
				"list_leave":     []string{""},
				"live":           []string{"shift_end"},
				"move_group":     []string{""},
				"move_next":      []string{""},
				"move_prev":      []string{""},
				"new":            []string{"ctrl_shift_t"},
				"next":           []string{"ctrl_tab"},
				"output_copy":    []string{""},
				"output_select":  []string{""},
				"page_down":      []string{"shift_page_down"},
				"page_up":        []string{"shift_page_up"},
				"paste":          []string{"ctrl_shift_v"},
				"paste_primary":  []string{"shift_insert"},
				"prev":           []string{"ctrl_shift_tab"},
				"prompt_next":    []string{""},
				"prompt_prev":    []string{""},
				"reload":         []string{""},
				"rotate":         []string{""},
				"search_back":    []string{"ctrl_shift_f"},
				"search_forth":   []string{""},
				"select":         []string{"ctrl_shift_space"},
				"send_1":         []string{""},
				"send_10":        []string{""},
				"send_2":         []string{""},
				"send_3":         []string{""},
				"send_4":         []string{""},
				"send_5":         []string{""},
				"send_6":         []string{""},
				"send_7":         []string{""},
				"send_8":         []string{""},
				"send_9":         []string{""},
				"send_group":     []string{""},
				"send_new":       []string{""},
				"send_next":      []string{""},
				"send_prev":      []string{""},
				"split_down":     []string{""},
				"split_right":    []string{""},
				"swap_down":      []string{""},
				"swap_left":      []string{""},
				"swap_right":     []string{""},
				"swap_up":        []string{""},
				"sync":           []string{""},
				"tab_1":          []string{""},
				"tab_10":         []string{""},
				"tab_2":          []string{""},
				"tab_3":          []string{""},
				"tab_4":          []string{""},
				"tab_5":          []string{""},
				"tab_6":          []string{""},
				"tab_7":          []string{""},
				"tab_8":          []string{""},
				"tab_9":          []string{""},
				"tab_close":      []string{""},
				"tab_last":       []string{""},
				"tab_name":       []string{""},
				"text_erase":     []string{""},
				"text_leave":     []string{""},
				"text_take":      []string{""},
				"top":            []string{"shift_home"},
				"zoom_in":        []string{"ctrl_=", "ctrl_+"},
				"zoom_out":       []string{"ctrl_-"},
				"zoom_reset":     []string{"ctrl_0"}}, Select: spelled{"command_copy": []string{""},
				"command_select": []string{""},
				"copy":           []string{"y", "enter"},
				"drop":           []string{"escape"},
				"failed_prev":    []string{""},
				"half_page_down": []string{"ctrl_d"},
				"half_page_up":   []string{"ctrl_u"},
				"leave":          []string{"q"},
				"left":           []string{"h", "left"},
				"line_down":      []string{"j", "down"},
				"line_end":       []string{"$", "end"},
				"line_first":     []string{"^", "_"},
				"line_start":     []string{"0", "home"},
				"line_up":        []string{"k", "up"},
				"live":           []string{"G", "ctrl_end"},
				"output_copy":    []string{""},
				"output_select":  []string{""},
				"page_down":      []string{"ctrl_f", "page_down"},
				"page_up":        []string{"ctrl_b", "page_up"},
				"prompt_next":    []string{"]"},
				"prompt_prev":    []string{"["},
				"right":          []string{"l", "right"},
				"search_back":    []string{"?"},
				"search_forth":   []string{"/"},
				"search_next":    []string{"n", "f3"},
				"search_prev":    []string{"N", "shift_f3"},
				"select_cells":   []string{"v", "space"},
				"select_lines":   []string{"V"},
				"top":            []string{"g", "ctrl_home"},
				"view_bottom":    []string{"L"},
				"view_middle":    []string{"M"},
				"view_top":       []string{"H"},
				"word_back":      []string{"b", "ctrl_left"},
				"word_end":       []string{"e"},
				"word_forth":     []string{"w", "ctrl_right"}}, Programs: map[string]program{}, Line: struct {
				Edit      string "toml:\"edit\""
				Begins    string "toml:\"begins\""
				Clipboard bool   "toml:\"clipboard\""
				Cursor    struct {
					Insert  string "toml:\"insert\""
					Command string "toml:\"command\""
					Visual  string "toml:\"visual\""
					Replace string "toml:\"replace\""
				} "toml:\"cursor\""
				Insert  spelled "toml:\"insert\""
				Command spelled "toml:\"command\""
			}{Edit: "shell", Begins: "insert", Clipboard: false, Cursor: struct {
				Insert  string "toml:\"insert\""
				Command string "toml:\"command\""
				Visual  string "toml:\"visual\""
				Replace string "toml:\"replace\""
			}{Insert: "bar", Command: "block", Visual: "block", Replace: "underline"}, Insert: spelled{"complete": []string{"tab"},
				"enter":        []string{"enter"},
				"eof":          []string{"ctrl_d"},
				"history_next": []string{"down"},
				"history_prev": []string{"up"},
				"interrupt":    []string{"ctrl_c"},
				"redraw":       []string{"ctrl_l"},
				"row_new":      []string{"alt_enter"},
				"search":       []string{"ctrl_r"}}, Command: spelled{"complete": []string{""},
				"enter":        []string{"enter"},
				"eof":          []string{"ctrl_d"},
				"history_next": []string{"j", "down"},
				"history_prev": []string{"k", "up"},
				"interrupt":    []string{"ctrl_c"},
				"redraw":       []string{"ctrl_l"},
				"row_new":      []string{""},
				"search":       []string{"/", "?"}}}, Vi: struct {
				Insert  spelled "toml:\"insert\""
				Command spelled "toml:\"command\""
				Visual  spelled "toml:\"visual\""
				Object  spelled "toml:\"object\""
			}{Insert: spelled{"command": []string{"escape"},
				"delete":     []string{"delete"},
				"erase":      []string{"backspace", "ctrl_h"},
				"erase_line": []string{"ctrl_u"},
				"erase_word": []string{"ctrl_w"},
				"left":       []string{"left"},
				"line_end":   []string{"end"},
				"line_start": []string{"home"},
				"literal":    []string{"ctrl_v"},
				"register":   []string{""},
				"right":      []string{"right"},
				"row_down":   []string{"down"},
				"row_up":     []string{"up"},
				"word_back":  []string{"ctrl_left"},
				"word_forth": []string{"ctrl_right"}}, Command: spelled{"again": []string{"."},
				"append":              []string{"a"},
				"append_end":          []string{"A"},
				"blank_word_back":     []string{"B"},
				"blank_word_end":      []string{"E"},
				"blank_word_end_back": []string{"g E"},
				"blank_word_forth":    []string{"W"},
				"bottom":              []string{"G"},
				"change":              []string{"c"},
				"change_one":          []string{"s"},
				"change_row":          []string{"S"},
				"change_to_end":       []string{"C"},
				"column":              []string{"|"},
				"copy":                []string{"y"},
				"copy_to_end":         []string{"Y"},
				"count":               []string{"0", "1", "2", "3", "4", "5", "6", "7", "8", "9"},
				"delete":              []string{"d"},
				"delete_one":          []string{"x", "delete"},
				"delete_one_back":     []string{"X"},
				"delete_to_end":       []string{"D"},
				"find_again":          []string{";"},
				"find_back":           []string{"F"},
				"find_forth":          []string{"f"},
				"find_other":          []string{","},
				"insert":              []string{"i"},
				"insert_first":        []string{"I"},
				"join":                []string{"J"},
				"leave":               []string{"escape"},
				"left":                []string{"h", "left", "backspace"},
				"line_end":            []string{"$", "end"},
				"line_first":          []string{"^", "_"},
				"line_start":          []string{"home"},
				"lower":               []string{"g u"},
				"open_above":          []string{"O"},
				"open_below":          []string{"o"},
				"pair":                []string{"%"},
				"put_ahead":           []string{"P"},
				"put_behind":          []string{"p"},
				"redo":                []string{"ctrl_r"},
				"register":            []string{"\""},
				"replace":             []string{"R"},
				"replace_one":         []string{"r"},
				"right":               []string{"l", "right", "space"},
				"row_down":            []string{"j", "down"},
				"row_up":              []string{"k", "up"},
				"swap_case":           []string{"g ~"},
				"swap_case_one":       []string{"~"},
				"till_back":           []string{"T"},
				"till_forth":          []string{"t"},
				"top":                 []string{"g g"},
				"undo":                []string{"u"},
				"upper":               []string{"g U"},
				"visual":              []string{"v"},
				"visual_again":        []string{"g v"},
				"visual_rows":         []string{"V"},
				"word_back":           []string{"b", "ctrl_left"},
				"word_end":            []string{"e"},
				"word_end_back":       []string{"g e"},
				"word_forth":          []string{"w", "ctrl_right"}}, Visual: spelled{"change": []string{"c", "s"},
				"change_rows": []string{"C", "S", "R"},
				"copy_rows":   []string{"Y"},
				"delete":      []string{"d", "x", "delete"},
				"delete_rows": []string{"D", "X"},
				"leave":       []string{"escape"},
				"lower":       []string{"u"},
				"other_end":   []string{"o"},
				"swap_case":   []string{"~"},
				"upper":       []string{"U"}}, Object: spelled{"around_angles": []string{"a <", "a >"},
				"around_back_quotes":   []string{"a `"},
				"around_blank_word":    []string{"a W"},
				"around_braces":        []string{"a {", "a }", "a B"},
				"around_brackets":      []string{"a [", "a ]"},
				"around_double_quotes": []string{"a \""},
				"around_parens":        []string{"a (", "a )", "a b"},
				"around_single_quotes": []string{"a '"},
				"around_word":          []string{"a w"},
				"inner_angles":         []string{"i <", "i >"},
				"inner_back_quotes":    []string{"i `"},
				"inner_blank_word":     []string{"i W"},
				"inner_braces":         []string{"i {", "i }", "i B"},
				"inner_brackets":       []string{"i [", "i ]"},
				"inner_double_quotes":  []string{"i \""},
				"inner_parens":         []string{"i (", "i )", "i b"},
				"inner_single_quotes":  []string{"i '"},
				"inner_word":           []string{"i w"}}}, On: struct {
				Back      string "toml:\"back\""
				BackAfter int    "toml:\"back_after\""
				Focus     string "toml:\"focus\""
				Ended     string "toml:\"ended\""
			}{Back: "", BackAfter: 600, Focus: "", Ended: ""}, Restore: struct {
				Every    int                "toml:\"every\""
				History  int                "toml:\"history\""
				Programs map[string][]Again "toml:\"programs\""
			}{Every: 60, History: 0, Programs: map[string][]Again{}}, Copies: struct {
				Kept  int "toml:\"kept\""
				Bytes int "toml:\"bytes\""
			}{Kept: 0, Bytes: 1048576},
			Strip: stripped[[]piece]{Row: "always", At: "foot", Align: "left", Style: "", Left: []piece{}, Tab: texted{Text: " {number}{ title}{marks} ", Style: "", When: ""}, Shown: texted{Text: "", Style: "", When: ""}, Bell: styled{Style: ""}, Unseen: styled{Style: ""}, Ended: marked{Mark: "", Style: ""}, Failed: marked{Mark: "", Style: ""}, Synced: marked{Mark: "=", Style: "bold #ffffff on #cd0000"}, Right: []piece{}}, Panes: struct {
				Line    ruled "toml:\"line\""
				Focused struct {
					Kind   string "toml:\"kind\""
					Nested string "toml:\"nested\""
					Style  string "toml:\"style\""
				} "toml:\"focused\""
				Mark   string "toml:\"mark\""
				Arrows struct {
					Up    string "toml:\"up\""
					Down  string "toml:\"down\""
					Left  string "toml:\"left\""
					Right string "toml:\"right\""
				} "toml:\"arrows\""
				Dim          bool   "toml:\"dim\""
				Ground       string "toml:\"ground\""
				Unfocused    string "toml:\"ground_unfocused\""
				PromptFailed struct {
					Ground string "toml:\"ground\""
				} "toml:\"prompt_failed\""
				Label []string "toml:\"label\""
				Step  int      "toml:\"step\""
			}{Line: ruled{Kind: "light", Style: ""}, Focused: struct {
				Kind   string "toml:\"kind\""
				Nested string "toml:\"nested\""
				Style  string "toml:\"style\""
			}{Kind: "", Nested: "", Style: "#00cd00"}, Mark: "none", Arrows: struct {
				Up    string "toml:\"up\""
				Down  string "toml:\"down\""
				Left  string "toml:\"left\""
				Right string "toml:\"right\""
			}{Up: "", Down: "", Left: "", Right: ""}, Dim: false, Ground: "", Unfocused: "", PromptFailed: struct {
				Ground string "toml:\"ground\""
			}{Ground: ""}, Label: []string{}, Step: 5}, Cursor: struct {
				Color           string "toml:\"color\""
				Block           drawn  "toml:\"block\""
				Underline       drawn  "toml:\"underline\""
				Bar             drawn  "toml:\"bar\""
				Shape           string "toml:\"shape\""
				Blink           string "toml:\"blink\""
				BlinkTime       int    "toml:\"blink_time\""
				BlinkRest       int    "toml:\"blink_rest\""
				PaneUnfocused   shaped "toml:\"pane_unfocused\""
				WindowUnfocused shaped "toml:\"window_unfocused\""
				Find            struct {
					Pane  string "toml:\"pane\""
					Lines string "toml:\"lines\""
					Time  int    "toml:\"time\""
				} "toml:\"find\""
			}{Color: "", Block: drawn{Color: "", As: ""}, Underline: drawn{Color: "", As: ""}, Bar: drawn{Color: "", As: ""}, Shape: "", Blink: "program", BlinkTime: 530, BlinkRest: 15, PaneUnfocused: shaped{Shape: "none", Color: ""}, WindowUnfocused: shaped{Shape: "", Color: ""}, Find: struct {
				Pane  string "toml:\"pane\""
				Lines string "toml:\"lines\""
				Time  int    "toml:\"time\""
			}{Pane: "#1c2630", Lines: "#6b5300", Time: 500}}, Links: struct {
				Modifier string   "toml:\"modifier\""
				Schemes  []string "toml:\"schemes\""
				Opener   []string "toml:\"opener\""
			}{Modifier: "ctrl", Schemes: []string{"http", "https"}, Opener: []string{"xdg-open"}}, Colors: struct {
				Foreground string   "toml:\"foreground\""
				Background string   "toml:\"background\""
				Palette    []string "toml:\"palette\""
			}{Foreground: "#c0c0c0", Background: "#000000", Palette: []string{"#000000", "#cd0000", "#00cd00", "#cdcd00", "#0000ee", "#cd00cd", "#00cdcd", "#e5e5e5", "#7f7f7f", "#ff0000", "#00ff00", "#ffff00", "#5c5cff", "#ff00ff", "#00ffff", "#ffffff"}}},
		loose{Frontend: "auto", Maximized: false, VSync: true, TextSize: 24, FallbackFonts: []any{}, SystemFonts: true, Pointer: "terminal", PointerModifier: "shift", ZoomModifier: "ctrl", KeyForm: "full", NestedChords: false, Shell: "", History: 100000, ProgramCopy: true, ProgramPaste: false, Bell: true, Prefix: "ctrl_b", TapTime: 500, Repeats: []any{}, RepeatTime: 700,
			Bindings: any(nil), Chords: any(nil), Select: any(nil), Programs: any(nil), Line: struct {
				Edit      string "toml:\"edit\""
				Begins    string "toml:\"begins\""
				Clipboard bool   "toml:\"clipboard\""
				Cursor    struct {
					Insert  string "toml:\"insert\""
					Command string "toml:\"command\""
					Visual  string "toml:\"visual\""
					Replace string "toml:\"replace\""
				} "toml:\"cursor\""
				Insert  any "toml:\"insert\""
				Command any "toml:\"command\""
			}{Edit: "shell", Begins: "insert", Clipboard: false, Cursor: struct {
				Insert  string "toml:\"insert\""
				Command string "toml:\"command\""
				Visual  string "toml:\"visual\""
				Replace string "toml:\"replace\""
			}{Insert: "bar", Command: "block", Visual: "block", Replace: "underline"}, Insert: any(nil), Command: any(nil)}, Vi: struct {
				Insert  any "toml:\"insert\""
				Command any "toml:\"command\""
				Visual  any "toml:\"visual\""
				Object  any "toml:\"object\""
			}{Insert: any(nil), Command: any(nil), Visual: any(nil), Object: any(nil)}, On: struct {
				Back      string "toml:\"back\""
				BackAfter int    "toml:\"back_after\""
				Focus     string "toml:\"focus\""
				Ended     string "toml:\"ended\""
			}{Back: "", BackAfter: 600, Focus: "", Ended: ""}, Restore: struct {
				Every    int "toml:\"every\""
				History  int "toml:\"history\""
				Programs any "toml:\"programs\""
			}{Every: 60, History: 0, Programs: any(nil)}, Copies: struct {
				Kept  int "toml:\"kept\""
				Bytes int "toml:\"bytes\""
			}{Kept: 0, Bytes: 1048576},
			Strip: stripped[any]{Row: "always", At: "foot", Align: "left", Style: "", Left: []any{}, Tab: texted{Text: " {number}{ title}{marks} ", Style: "", When: ""}, Shown: texted{Text: "", Style: "", When: ""}, Bell: styled{Style: ""}, Unseen: styled{Style: ""}, Ended: marked{Mark: "", Style: ""}, Failed: marked{Mark: "", Style: ""}, Synced: marked{Mark: "=", Style: "bold #ffffff on #cd0000"}, Right: []any{}}, Panes: struct {
				Line    ruled "toml:\"line\""
				Focused struct {
					Kind   string "toml:\"kind\""
					Nested string "toml:\"nested\""
					Style  string "toml:\"style\""
				} "toml:\"focused\""
				Mark   string "toml:\"mark\""
				Arrows struct {
					Up    string "toml:\"up\""
					Down  string "toml:\"down\""
					Left  string "toml:\"left\""
					Right string "toml:\"right\""
				} "toml:\"arrows\""
				Dim          bool   "toml:\"dim\""
				Ground       string "toml:\"ground\""
				Unfocused    string "toml:\"ground_unfocused\""
				PromptFailed struct {
					Ground string "toml:\"ground\""
				} "toml:\"prompt_failed\""
				Label any "toml:\"label\""
				Step  int "toml:\"step\""
			}{Line: ruled{Kind: "light", Style: ""}, Focused: struct {
				Kind   string "toml:\"kind\""
				Nested string "toml:\"nested\""
				Style  string "toml:\"style\""
			}{Kind: "", Nested: "", Style: "#00cd00"}, Mark: "none", Arrows: struct {
				Up    string "toml:\"up\""
				Down  string "toml:\"down\""
				Left  string "toml:\"left\""
				Right string "toml:\"right\""
			}{Up: "", Down: "", Left: "", Right: ""}, Dim: false, Ground: "", Unfocused: "", PromptFailed: struct {
				Ground string "toml:\"ground\""
			}{Ground: ""}, Label: []any{}, Step: 5}, Cursor: struct {
				Color           string "toml:\"color\""
				Block           drawn  "toml:\"block\""
				Underline       drawn  "toml:\"underline\""
				Bar             drawn  "toml:\"bar\""
				Shape           string "toml:\"shape\""
				Blink           string "toml:\"blink\""
				BlinkTime       int    "toml:\"blink_time\""
				BlinkRest       int    "toml:\"blink_rest\""
				PaneUnfocused   shaped "toml:\"pane_unfocused\""
				WindowUnfocused shaped "toml:\"window_unfocused\""
				Find            struct {
					Pane  string "toml:\"pane\""
					Lines string "toml:\"lines\""
					Time  int    "toml:\"time\""
				} "toml:\"find\""
			}{Color: "", Block: drawn{Color: "", As: ""}, Underline: drawn{Color: "", As: ""}, Bar: drawn{Color: "", As: ""}, Shape: "", Blink: "program", BlinkTime: 530, BlinkRest: 15, PaneUnfocused: shaped{Shape: "none", Color: ""}, WindowUnfocused: shaped{Shape: "", Color: ""}, Find: struct {
				Pane  string "toml:\"pane\""
				Lines string "toml:\"lines\""
				Time  int    "toml:\"time\""
			}{Pane: "#1c2630", Lines: "#6b5300", Time: 500}}, Links: struct {
				Modifier string "toml:\"modifier\""
				Schemes  any    "toml:\"schemes\""
				Opener   any    "toml:\"opener\""
			}{Modifier: "ctrl", Schemes: []any{"http", "https"}, Opener: []any{"xdg-open"}}, Colors: struct {
				Foreground string "toml:\"foreground\""
				Background string "toml:\"background\""
				Palette    any    "toml:\"palette\""
			}{Foreground: "#c0c0c0", Background: "#000000", Palette: []any{"#000000", "#cd0000", "#00cd00", "#cdcd00", "#0000ee", "#cd00cd", "#00cdcd", "#e5e5e5", "#7f7f7f", "#ff0000", "#00ff00", "#ffff00", "#5c5cff", "#ff00ff", "#00ffff", "#ffffff"}}}
}
