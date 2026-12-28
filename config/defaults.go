// Code generated from alterm.toml by TestTheDefaultsAreTheSettingsFile. DO NOT EDIT.

package config

func ownAs() (file, loose) {
	return file{Frontend: "auto", Maximized: false, VSync: true, TextSize: 24, FallbackFonts: []string{}, Pointer: "terminal", PointerModifier: "shift", ZoomModifier: "ctrl", KeyForm: "full", NestedChords: false, Shell: "", History: 100000, ProgramCopy: true, ProgramPaste: false, Prefix: "ctrl_b", TapTime: 500,
			Bindings: spelled{"border_down": []string{""},
				"border_left":    []string{""},
				"border_right":   []string{""},
				"border_up":      []string{""},
				"command_copy":   []string{""},
				"command_select": []string{""},
				"copy":           []string{"y"},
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
				"line_down":      []string{"down"},
				"line_up":        []string{"up"},
				"list":           []string{"s"},
				"list_choose":    []string{"enter"},
				"list_leave":     []string{"escape"},
				"live":           []string{"end"},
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
				"send_new":       []string{""},
				"send_next":      []string{""},
				"send_prev":      []string{""},
				"split_down":     []string{""},
				"split_right":    []string{""},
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
				"line_down":      []string{"ctrl_shift_down"},
				"line_up":        []string{"ctrl_shift_up"},
				"list":           []string{""},
				"list_choose":    []string{""},
				"list_leave":     []string{""},
				"live":           []string{"shift_end"},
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
				"send_new":       []string{""},
				"send_next":      []string{""},
				"send_prev":      []string{""},
				"split_down":     []string{""},
				"split_right":    []string{""},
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
				"word_forth":     []string{"w", "ctrl_right"}}, Programs: map[string]program{}, Restore: struct {
				Every    int                "toml:\"every\""
				History  int                "toml:\"history\""
				Programs map[string][]Again "toml:\"programs\""
			}{Every: 60, History: 0, Programs: map[string][]Again{}},
			Strip: stripped[[]piece]{Row: "always", At: "foot", Align: "left", Style: "", Left: []piece{}, Tab: texted{Text: " {number}{ title}{marks} ", Style: "", When: ""}, Shown: texted{Text: "", Style: "", When: ""}, Bell: styled{Style: ""}, Unseen: styled{Style: ""}, Ended: marked{Mark: "", Style: ""}, Failed: marked{Mark: "", Style: ""}, Right: []piece{}}, Panes: struct {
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
			}{Up: "", Down: "", Left: "", Right: ""}, Dim: false, Ground: "", PromptFailed: struct {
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
		loose{Frontend: "auto", Maximized: false, VSync: true, TextSize: 24, FallbackFonts: []any{}, Pointer: "terminal", PointerModifier: "shift", ZoomModifier: "ctrl", KeyForm: "full", NestedChords: false, Shell: "", History: 100000, ProgramCopy: true, ProgramPaste: false, Prefix: "ctrl_b", TapTime: 500,
			Bindings: any(nil), Chords: any(nil), Select: any(nil), Programs: any(nil), Restore: struct {
				Every    int "toml:\"every\""
				History  int "toml:\"history\""
				Programs any "toml:\"programs\""
			}{Every: 60, History: 0, Programs: any(nil)},
			Strip: stripped[any]{Row: "always", At: "foot", Align: "left", Style: "", Left: []any{}, Tab: texted{Text: " {number}{ title}{marks} ", Style: "", When: ""}, Shown: texted{Text: "", Style: "", When: ""}, Bell: styled{Style: ""}, Unseen: styled{Style: ""}, Ended: marked{Mark: "", Style: ""}, Failed: marked{Mark: "", Style: ""}, Right: []any{}}, Panes: struct {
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
			}{Up: "", Down: "", Left: "", Right: ""}, Dim: false, Ground: "", PromptFailed: struct {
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
