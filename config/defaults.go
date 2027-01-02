// Code generated from alterm.toml.default by TestTheDefaultsAreTheSettingsFile. DO NOT EDIT.

package config

func ownAs() (file, loose) {
	return file{Features: struct {
			Groups      bool "toml:\"groups\""
			Tabs        bool "toml:\"tabs\""
			Panes       bool "toml:\"panes\""
			Strip       bool "toml:\"strip\""
			Sessions    bool "toml:\"sessions\""
			Passthrough bool "toml:\"passthrough\""
		}{Groups: true, Tabs: true, Panes: true,
			Strip: true, Sessions: true, Passthrough: false}, Window: struct {
			Frontend     string "toml:\"frontend\""
			Maximized    bool   "toml:\"maximized\""
			TextSize     int    "toml:\"text_size\""
			ZoomModifier string "toml:\"zoom_modifier\""
			VSync        bool   "toml:\"vsync\""
		}{Frontend: "auto", Maximized: false, TextSize: 24, ZoomModifier: "ctrl", VSync: true}, Fonts: struct {
			Fallback []string "toml:\"fallback\""
			System   bool     "toml:\"system\""
		}{Fallback: []string{}, System: true}, Session: struct {
			Shell   string "toml:\"shell\""
			History int    "toml:\"history\""
			Bell    bool   "toml:\"bell\""
		}{Shell: "", History: 100000, Bell: true}, Clipboard: struct {
			ProgramCopy  bool "toml:\"program_copy\""
			ProgramPaste bool "toml:\"program_paste\""
			Kept         int  "toml:\"kept\""
			KeptBytes    int  "toml:\"kept_bytes\""
		}{ProgramCopy: true, ProgramPaste: false, Kept: 0, KeptBytes: 1048576}, Pointer: struct {
			Nested   string "toml:\"nested\""
			Modifier string "toml:\"modifier\""
		}{Nested: "terminal", Modifier: "shift"}, Programs: map[string]program{},
			Keys: struct {
				Prefix     string   "toml:\"prefix\""
				Nested     bool     "toml:\"nested\""
				NestedForm string   "toml:\"nested_form\""
				Repeats    []string "toml:\"repeats\""
				RepeatTime int      "toml:\"repeat_time\""
				TapTime    int      "toml:\"tap_time\""
				Group      spelled  "toml:\"group\""
				Tab        spelled  "toml:\"tab\""
				Show       spelled  "toml:\"show\""
				Pane       spelled  "toml:\"pane\""
				Layout     spelled  "toml:\"layout\""
				Send       spelled  "toml:\"send\""
				Pin        spelled  "toml:\"pin\""
				View       spelled  "toml:\"view\""
				Shell      spelled  "toml:\"shell\""
				Clipboard  spelled  "toml:\"clipboard\""
				Window     spelled  "toml:\"window\""
				Alterm     spelled  "toml:\"alterm\""
				Program    spelled  "toml:\"program\""
				List       spelled  "toml:\"list\""
				Text       spelled  "toml:\"text\""
				Select     spelled  "toml:\"select\""
			}{Prefix: "`", Nested: true, NestedForm: "full", Repeats: []string{}, RepeatTime: 700, TapTime: 500, Group: spelled{"close": []string{"prefix X"},
				"find": []string{"prefix g"},
				"last": []string{"prefix S"},
				"name": []string{"prefix $"},
				"new":  []string{"prefix C"},
				"next": []string{"alt_down", "prefix )"},
				"prev": []string{"alt_up", "prefix ("}}, Tab: spelled{"close": []string{"prefix &"},
				"last":       []string{"prefix l"},
				"move_group": []string{"prefix G"},
				"move_next":  []string{""},
				"move_prev":  []string{""},
				"name":       []string{"prefix ,"},
				"new":        []string{"prefix c", "ctrl_shift_t"},
				"next":       []string{"prefix n", "alt_right"},
				"prev":       []string{"prefix p", "alt_left"}}, Show: spelled{"tab_1": []string{"alt_1"},
				"tab_10": []string{"alt_0"},
				"tab_2":  []string{"alt_2"},
				"tab_3":  []string{"alt_3"},
				"tab_4":  []string{"alt_4"},
				"tab_5":  []string{"alt_5"},
				"tab_6":  []string{"alt_6"},
				"tab_7":  []string{"alt_7"},
				"tab_8":  []string{"alt_8"},
				"tab_9":  []string{"alt_9"}}, Pane: spelled{"close": []string{"prefix x"},
				"fill":        []string{"prefix z"},
				"focus_down":  []string{"alt_j"},
				"focus_left":  []string{"alt_h"},
				"focus_right": []string{"alt_l"},
				"focus_up":    []string{"alt_k"},
				"interrupt":   []string{""},
				"menu":        []string{"prefix >"},
				"pass":        []string{"prefix i"},
				"respawn":     []string{""},
				"split_down":  []string{"prefix -"},
				"split_right": []string{"prefix \\"},
				"sync":        []string{"prefix a"}}, Layout: spelled{"below": []string{"prefix b"},
				"beside":       []string{"prefix v"},
				"border_down":  []string{"ctrl_alt_j"},
				"border_left":  []string{"ctrl_alt_h"},
				"border_right": []string{"ctrl_alt_l"},
				"border_up":    []string{"ctrl_alt_k"},
				"main":         []string{"prefix m"},
				"rotate":       []string{"alt_r"},
				"swap_down":    []string{"prefix J"},
				"swap_left":    []string{"prefix H"},
				"swap_right":   []string{"prefix L"},
				"swap_up":      []string{"prefix K"},
				"tiled":        []string{"prefix t"}}, Send: spelled{"group": []string{"prefix @"},
				"new":    []string{"prefix !"},
				"next":   []string{"alt_shift_right"},
				"prev":   []string{"alt_shift_left"},
				"tab_1":  []string{"alt_!"},
				"tab_10": []string{"alt_)"},
				"tab_2":  []string{"alt_@"},
				"tab_3":  []string{"alt_#"},
				"tab_4":  []string{"alt_$"},
				"tab_5":  []string{"alt_%"},
				"tab_6":  []string{"alt_^"},
				"tab_7":  []string{"alt_&"},
				"tab_8":  []string{"alt_*"},
				"tab_9":  []string{"alt_("}}, Pin: spelled{"pane_1": []string{"prefix 1"},
				"pane_10": []string{"prefix 0"},
				"pane_2":  []string{"prefix 2"},
				"pane_3":  []string{"prefix 3"},
				"pane_4":  []string{"prefix 4"},
				"pane_5":  []string{"prefix 5"},
				"pane_6":  []string{"prefix 6"},
				"pane_7":  []string{"prefix 7"},
				"pane_8":  []string{"prefix 8"},
				"pane_9":  []string{"prefix 9"},
				"toggle":  []string{"prefix M"}}, View: spelled{"line_down": []string{"prefix down", "ctrl_shift_down"},
				"line_up":      []string{"prefix up", "ctrl_shift_up"},
				"live":         []string{"prefix end", "shift_end"},
				"page_down":    []string{"prefix page_down"},
				"page_up":      []string{"prefix page_up", "alt_page_up"},
				"search_back":  []string{"ctrl_shift_f"},
				"search_forth": []string{"prefix /"},
				"select":       []string{"prefix [", "ctrl_shift_space", "alt_page_down"},
				"top":          []string{"prefix home", "shift_home"}}, Shell: spelled{"command_copy": []string{""},
				"command_select": []string{""},
				"failed_prev":    []string{"prefix e"},
				"output_copy":    []string{"prefix o"},
				"output_select":  []string{""},
				"prompt_next":    []string{"ctrl_shift_page_down"},
				"prompt_prev":    []string{"ctrl_shift_page_up"}}, Clipboard: spelled{"copy": []string{"prefix y", "ctrl_shift_c"},
				"list":          []string{"prefix #"},
				"paste":         []string{"prefix ]", "ctrl_shift_v"},
				"paste_primary": []string{"prefix }", "shift_insert"}}, Window: spelled{"fullscreen": []string{"prefix f"},
				"zoom_in":    []string{"prefix =", "ctrl_=", "ctrl_+"},
				"zoom_out":   []string{"ctrl_-"},
				"zoom_reset": []string{"ctrl_0"}}, Alterm: spelled{"cursor_find": []string{"ctrl_ctrl"},
				"detach": []string{"prefix d"},
				"keys":   []string{"prefix ?", "prefix :", "f1"},
				"list":   []string{"prefix s"},
				"reload": []string{"prefix r"}}, Program: spelled{}, List: spelled{"bottom": []string{"end"},
				"change":    []string{"f2"},
				"choose":    []string{"enter"},
				"copy":      []string{"y"},
				"down":      []string{"down", "j"},
				"leave":     []string{"escape", "q"},
				"page_down": []string{"page_down"},
				"page_up":   []string{"page_up"},
				"top":       []string{"home"},
				"up":        []string{"up", "k"}}, Text: spelled{"erase": []string{"backspace"},
				"leave": []string{"escape"},
				"take":  []string{"enter"}}, Select: spelled{"command_copy": []string{""},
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
				"word_forth":     []string{"w", "ctrl_right"}}}, Line: struct {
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
			}{Every: 60, History: 0, Programs: map[string][]Again{}},
			Strip: stripped[[]piece]{Row: "always", At: "foot", Align: "left", Style: "#a9b1d6 on #262626", Left: []piece{}, Tab: texted{Text: " {number}{ title}{marks} ", Style: "#87d7d7", When: ""}, Shown: texted{Text: "", Style: "#000000 on #87d787", When: ""}, Bell: styled{Style: ""}, Unseen: styled{Style: "bold #ff8787"}, Ended: marked{Mark: "*", Style: "#9ece6a"}, Failed: marked{Mark: "x", Style: "#f7768e"}, Synced: marked{Mark: "=", Style: "bold #ffffff on #cd0000"}, Hidden: marked{Mark: "*", Style: "bold #000000 on #d7af00"}, Right: []piece{}}, Panes: struct {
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
				Selection string   "toml:\"selection\""
				Label     []string "toml:\"label\""
				Step      int      "toml:\"step\""
			}{Line: ruled{Kind: "light", Style: "#444b6a"}, Focused: struct {
				Kind   string "toml:\"kind\""
				Nested string "toml:\"nested\""
				Style  string "toml:\"style\""
			}{Kind: "band", Nested: "", Style: "bold #00ffff"}, Mark: "none", Arrows: struct {
				Up    string "toml:\"up\""
				Down  string "toml:\"down\""
				Left  string "toml:\"left\""
				Right string "toml:\"right\""
			}{Up: "", Down: "", Left: "", Right: ""}, Dim: false, Ground: "#202030", Unfocused: "", PromptFailed: struct {
				Ground string "toml:\"ground\""
			}{Ground: "#3b1219"}, Selection: "#1a1b26 on #f5c2e7", Label: []string{}, Step: 5}, Overlay: struct {
				Border   ruled  "toml:\"border\""
				Text     string "toml:\"text\""
				Muted    string "toml:\"muted\""
				Accent   string "toml:\"accent\""
				Key      string "toml:\"key\""
				Selected string "toml:\"selected\""
				Input    string "toml:\"input\""
				Thumb    string "toml:\"thumb\""
				Track    string "toml:\"track\""
				Shadow   string "toml:\"shadow\""
			}{Border: ruled{Kind: "rounded", Style: "#7aa2f7"}, Text: "#c0caf5 on #1f2335", Muted: "#9aa5ce", Accent: "bold #7dcfff", Key: "bold #e0af68", Selected: "on #2e3c64", Input: "on #292e42", Thumb: "#7aa2f7", Track: "#3b4261", Shadow: "#414868 on #15161e"}, Cursor: struct {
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
				Select          inked  "toml:\"select\""
				Typing          inked  "toml:\"typing\""
				Find            struct {
					Pane  string "toml:\"pane\""
					Lines string "toml:\"lines\""
					Time  int    "toml:\"time\""
				} "toml:\"find\""
			}{Color: "", Block: drawn{Color: "#9ece6a", As: ""}, Underline: drawn{Color: "", As: ""}, Bar: drawn{Color: "#7dcfff", As: ""}, Shape: "bar", Blink: "program", BlinkTime: 530, BlinkRest: 15, PaneUnfocused: shaped{Shape: "none", Color: ""}, WindowUnfocused: shaped{Shape: "", Color: ""}, Select: inked{Color: "#bb9af7"}, Typing: inked{Color: "#ff9e64"}, Find: struct {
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
			}{Foreground: "#a9b1d6", Background: "#1a1b26", Palette: []string{"#32344a", "#f7768e", "#9ece6a", "#e0af68", "#7aa2f7", "#ad8ee6", "#449dab", "#787c99", "#444b6a", "#ff7a93", "#b9f27c", "#ff9e64", "#7da6ff", "#bb9af7", "#0db9d7", "#acb0d0"}}},
		loose{Features: struct {
			Groups      bool "toml:\"groups\""
			Tabs        bool "toml:\"tabs\""
			Panes       bool "toml:\"panes\""
			Strip       bool "toml:\"strip\""
			Sessions    bool "toml:\"sessions\""
			Passthrough bool "toml:\"passthrough\""
		}{Groups: true, Tabs: true, Panes: true,
			Strip: true, Sessions: true, Passthrough: false}, Window: struct {
			Frontend     string "toml:\"frontend\""
			Maximized    bool   "toml:\"maximized\""
			TextSize     int    "toml:\"text_size\""
			ZoomModifier string "toml:\"zoom_modifier\""
			VSync        bool   "toml:\"vsync\""
		}{Frontend: "auto", Maximized: false, TextSize: 24, ZoomModifier: "ctrl", VSync: true}, Fonts: struct {
			Fallback any  "toml:\"fallback\""
			System   bool "toml:\"system\""
		}{Fallback: []any{}, System: true}, Session: struct {
			Shell   string "toml:\"shell\""
			History int    "toml:\"history\""
			Bell    bool   "toml:\"bell\""
		}{Shell: "", History: 100000, Bell: true}, Clipboard: struct {
			ProgramCopy  bool "toml:\"program_copy\""
			ProgramPaste bool "toml:\"program_paste\""
			Kept         int  "toml:\"kept\""
			KeptBytes    int  "toml:\"kept_bytes\""
		}{ProgramCopy: true, ProgramPaste: false, Kept: 0, KeptBytes: 1048576}, Pointer: struct {
			Nested   string "toml:\"nested\""
			Modifier string "toml:\"modifier\""
		}{Nested: "terminal", Modifier: "shift"}, Programs: any(nil),
			Keys: struct {
				Prefix     string "toml:\"prefix\""
				Nested     bool   "toml:\"nested\""
				NestedForm string "toml:\"nested_form\""
				Repeats    any    "toml:\"repeats\""
				RepeatTime int    "toml:\"repeat_time\""
				TapTime    int    "toml:\"tap_time\""
				Group      any    "toml:\"group\""
				Tab        any    "toml:\"tab\""
				Show       any    "toml:\"show\""
				Pane       any    "toml:\"pane\""
				Layout     any    "toml:\"layout\""
				Send       any    "toml:\"send\""
				Pin        any    "toml:\"pin\""
				View       any    "toml:\"view\""
				Shell      any    "toml:\"shell\""
				Clipboard  any    "toml:\"clipboard\""
				Window     any    "toml:\"window\""
				Alterm     any    "toml:\"alterm\""
				Program    any    "toml:\"program\""
				List       any    "toml:\"list\""
				Text       any    "toml:\"text\""
				Select     any    "toml:\"select\""
			}{Prefix: "`", Nested: true, NestedForm: "full", Repeats: []any{}, RepeatTime: 700, TapTime: 500, Group: any(nil), Tab: any(nil), Show: any(nil), Pane: any(nil), Layout: any(nil), Send: any(nil), Pin: any(nil), View: any(nil), Shell: any(nil), Clipboard: any(nil), Window: any(nil), Alterm: any(nil), Program: any(nil), List: any(nil), Text: any(nil), Select: any(nil)}, Line: struct {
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
			}{Every: 60, History: 0, Programs: any(nil)},
			Strip: stripped[any]{Row: "always", At: "foot", Align: "left", Style: "#a9b1d6 on #262626", Left: []any{}, Tab: texted{Text: " {number}{ title}{marks} ", Style: "#87d7d7", When: ""}, Shown: texted{Text: "", Style: "#000000 on #87d787", When: ""}, Bell: styled{Style: ""}, Unseen: styled{Style: "bold #ff8787"}, Ended: marked{Mark: "*", Style: "#9ece6a"}, Failed: marked{Mark: "x", Style: "#f7768e"}, Synced: marked{Mark: "=", Style: "bold #ffffff on #cd0000"}, Hidden: marked{Mark: "*", Style: "bold #000000 on #d7af00"}, Right: []any{}}, Panes: struct {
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
				Selection string "toml:\"selection\""
				Label     any    "toml:\"label\""
				Step      int    "toml:\"step\""
			}{Line: ruled{Kind: "light", Style: "#444b6a"}, Focused: struct {
				Kind   string "toml:\"kind\""
				Nested string "toml:\"nested\""
				Style  string "toml:\"style\""
			}{Kind: "band", Nested: "", Style: "bold #00ffff"}, Mark: "none", Arrows: struct {
				Up    string "toml:\"up\""
				Down  string "toml:\"down\""
				Left  string "toml:\"left\""
				Right string "toml:\"right\""
			}{Up: "", Down: "", Left: "", Right: ""}, Dim: false, Ground: "#202030", Unfocused: "", PromptFailed: struct {
				Ground string "toml:\"ground\""
			}{Ground: "#3b1219"}, Selection: "#1a1b26 on #f5c2e7", Label: []any{}, Step: 5}, Overlay: struct {
				Border   ruled  "toml:\"border\""
				Text     string "toml:\"text\""
				Muted    string "toml:\"muted\""
				Accent   string "toml:\"accent\""
				Key      string "toml:\"key\""
				Selected string "toml:\"selected\""
				Input    string "toml:\"input\""
				Thumb    string "toml:\"thumb\""
				Track    string "toml:\"track\""
				Shadow   string "toml:\"shadow\""
			}{Border: ruled{Kind: "rounded", Style: "#7aa2f7"}, Text: "#c0caf5 on #1f2335", Muted: "#9aa5ce", Accent: "bold #7dcfff", Key: "bold #e0af68", Selected: "on #2e3c64", Input: "on #292e42", Thumb: "#7aa2f7", Track: "#3b4261", Shadow: "#414868 on #15161e"}, Cursor: struct {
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
				Select          inked  "toml:\"select\""
				Typing          inked  "toml:\"typing\""
				Find            struct {
					Pane  string "toml:\"pane\""
					Lines string "toml:\"lines\""
					Time  int    "toml:\"time\""
				} "toml:\"find\""
			}{Color: "", Block: drawn{Color: "#9ece6a", As: ""}, Underline: drawn{Color: "", As: ""}, Bar: drawn{Color: "#7dcfff", As: ""}, Shape: "bar", Blink: "program", BlinkTime: 530, BlinkRest: 15, PaneUnfocused: shaped{Shape: "none", Color: ""}, WindowUnfocused: shaped{Shape: "", Color: ""}, Select: inked{Color: "#bb9af7"}, Typing: inked{Color: "#ff9e64"}, Find: struct {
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
			}{Foreground: "#a9b1d6", Background: "#1a1b26", Palette: []any{"#32344a", "#f7768e", "#9ece6a", "#e0af68", "#7aa2f7", "#ad8ee6", "#449dab", "#787c99", "#444b6a", "#ff7a93", "#b9f27c", "#ff9e64", "#7da6ff", "#bb9af7", "#0db9d7", "#acb0d0"}}}
}
