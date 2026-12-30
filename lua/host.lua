-- What a script runs in, a process of its own: messages come on the standard input and go on the output, each its
-- length on a line and then values: n, t, f, i12; d0.5; s3:abc l2:.. m1:.. or F3; for a function by its number here.
local input, output, exit, clock, load = io.stdin, io.stdout, os.exit, os.clock, load
local next, type, pcall, error, tonumber, tostring, rawlen, rawget, rawset, select, setmetatable =
	next, type, pcall, error, tonumber, tostring, rawlen, rawget, rawset, select, setmetatable
local sub, find, format, concat, mathtype, runes = string.sub, string.find, string.format, table.concat, math.type, utf8.len
local info, hook = debug.getinfo, debug.sethook
output:setvbuf("full")

-- here is the line of the script's that is run, 0 where none is, and refuse an error there, as Lua's own begin
local function here()
	for level = 3, 30 do
		local at = info(level, "Sl")
		if not at or at.short_src == "script" then return at and at.currentline or 0 end
	end
	return 0
end
local function refuse(why)
	local line = here()
	error((line > 0 and "script:" .. line .. ": " or "") .. why, 0)
end

-- The functions told of, by their numbers; and of the tables here which are the settings' own as a script has them,
-- which are views of a value and of which, which are lists, and which hold settings by their names
local funcs, settings, views, lists, nodes = {}, {}, {}, {}, {}
for _, t in next, {settings, views, lists, nodes} do setmetatable(t, {__mode = "k"}) end

-- What is said. A value is no deeper than deepMost and has no more parts than partsMost, one for each 64 bytes of a
-- text; where is the place in it that is said, and taken whether a function may be.
local deepMost, partsMost = 32, 1 << 14
local out, n, parts, where, taken
local function put(s) n = n + 1 out[n] = s end
local function many() error({why = "it holds more than any setting does"}, 0) end
local function wrong(why, deep) error({why = concat(where, ": ", 1, deep) .. (deep > 0 and ": " or "") .. why}, 0) end
local function encode(v, deep)
	local is = type(v)
	parts = parts - 1 - (is == "string" and #v // 64 or 0)
	if parts < 0 then many() end
	if is == "string" then
		if not runes(v) then wrong("it is no text, as its bytes are no UTF-8", deep) end
		put("s" .. #v .. ":") put(v)
	elseif is == "number" then put(mathtype(v) == "integer" and format("i%d;", v) or format("d%.17g;", v))
	elseif is == "boolean" then put(v and "t" or "f")
	elseif is == "nil" then put("n")
	elseif is == "function" and taken then
		funcs[#funcs + 1] = v
		put("F" .. #funcs .. ";")
	elseif is ~= "table" then wrong("it is a " .. is, deep)
	elseif settings[v] then wrong("it is a table of the settings': name what is in it that is meant", deep)
	else
		v = views[v] or v
		if deep == deepMost then error({why = "its tables lie more than " .. deepMost .. " deep, or in themselves"}, 0) end
		local size, count = rawlen(v), 0
		for k in next, v do
			count = count + 1
			if count > partsMost then many() end
			if size == 0 and type(k) ~= "string" or size > 0 and mathtype(k) ~= "integer" then
				wrong("it is neither a list nor a table of names", deep)
			end
		end
		if size > 0 and count ~= size then wrong("it is neither a list nor a table of names", deep) end
		put((size > 0 and "l" or "m") .. count .. ":")
		for i = 1, size do
			where[deep + 1] = "[" .. i .. "]"
			encode(rawget(v, i), deep + 1)
		end
		if size == 0 then
			for k, e in next, v do
				encode(k, deep)
				where[deep + 1] = k
				encode(e, deep + 1)
			end
		end
	end
end
local function send(kind, ...)
	out, n, parts, where = {kind}, 1, partsMost, {}
	for i = 1, select("#", ...) do encode((select(i, ...)), 0) end
	local all = concat(out)
	output:write(#all, "\n", all)
end

-- What is heard, from at on in text. With the input at its end, as the program is gone, so does this end.
local text, at
local function upto(mark)
	local from, stop = at, find(text, mark, at, true)
	at = stop + 1
	return sub(text, from, stop - 1)
end
local function decode()
	local k = sub(text, at, at)
	at = at + 1
	if k == "n" then return nil elseif k == "t" then return true elseif k == "f" then return false
	elseif k == "i" or k == "d" then return tonumber(upto(";"))
	elseif k == "F" then return funcs[tonumber(upto(";"))]
	end
	local size, t = tonumber(upto(":")), {}
	if k == "s" then
		at = at + size
		return sub(text, at - size, at - 1)
	end
	lists[t] = k == "l" or nil
	for i = 1, size do
		local name = i
		if k == "m" then name = decode() end
		t[name] = decode()
	end
	return t
end
local function receive()
	output:flush()
	local size = input:read("n", 1)
	text, at = size and input:read(size), 1
	if not text then exit(0) end
end

-- A list of the settings is given as a view of it, as it is set whole alone and else a change of it went nowhere
local function each(of, names)
	return function(_, k)
		k = next(names, k)
		if k ~= nil then return k, of[k] end
	end
end
local function view(v)
	if type(v) ~= "table" then return v end
	local p = {}
	views[p] = v
	return setmetatable(p, {__metatable = false, __index = function(_, k) return view(v[k]) end, __len = function() return #v end,
		__pairs = function() return each(p, v) end, __newindex = function() refuse("a list is set whole, and not by what is in it") end})
end

-- again is what a pcall of this file's caught, raised for the script: what cannot be said, or an error with its line
local function again(why, of)
	if type(why) == "table" then refuse(of .. why.why) end
	error(why, 0)
end

-- node is a value as it stands among the settings: a table with names in it holds one by each
local function node(v)
	if type(v) ~= "table" or views[v] or rawlen(v) > 0 or next(v) == nil then return views[v] or v end
	local t = {}
	nodes[t] = true
	for name, e in next, v do t[name] = node(e) end
	return t
end

-- given are the globals of Lua's that a script has, each but where a setting has its name, and the program's own one;
-- withheld those that it is told it has not
local given, withheld = {}, {}
for _, k in next, {"assert", "error", "getmetatable", "ipairs", "math", "next", "pairs", "pcall", "rawequal", "rawget", "rawlen",
	"select", "setmetatable", "string", "table", "tonumber", "tostring", "type", "utf8", "xpcall"} do given[k] = _G[k] end
for _, k in next, {"_G", "_VERSION", "collectgarbage", "coroutine", "debug", "dofile", "io", "load", "loadfile", "os", "package",
	"print", "require", "warn"} do withheld[k] = true end
string.dump = nil
function given.rawset(t, k, v)
	if settings[t] or views[t] then refuse("a setting is set by its name") end
	return rawset(t, k, v)
end

-- proxy is the table of settings at a path: what the script set there, over, and beneath it what stands without that
local function proxy(path, under, over)
	local function to(k)
		if type(k) ~= "string" then
			refuse((path[1] and concat(path, ".") or "the settings") .. ": a setting has a name, and no " .. type(k))
		elseif #k > 256 then
			refuse(sub(k, 1, 64) .. "... is no setting")
		end
		local p = {}
		for i = 1, #path do p[i] = path[i] end
		p[#p + 1] = k
		return p
	end
	local function index(_, k)
		local path, a, b = to(k), over[k], under and under[k]
		local names = type(b) == "table" and not lists[b]
		if a ~= nil and not nodes[a] then return view(a) end
		if a or names then
			if not a then
				a = {}
				nodes[a], over[k] = true, a
			end
			return proxy(path, names and b or nil, a)
		end
		if b ~= nil then return view(b) end
		if path[2] then
			if not under or next(under) == nil then return nil end -- a table of any names, and of this not yet
		elseif given[k] ~= nil then
			return given[k]
		elseif withheld[k] then
			refuse(k .. " is not there for a script")
		end
		refuse(concat(path, ".") .. " is no setting")
	end
	local p = {}
	settings[p] = true
	return setmetatable(p, {__metatable = false, __index = index,
		__pairs = function()
			local names = {}
			for _, t in next, {under or {}, over} do
				for k in next, t do names[k] = true end
			end
			return each(p, names)
		end,
		__newindex = function(_, k, v)
			local path, b = to(k), under and under[k]
			if v == nil then refuse(concat(path, ".") .. ": it is nil") end
			taken = true
			local ok, why = pcall(send, "S", path, here(), v)
			taken = false
			if not ok then again(why, concat(path, ".") .. ": ") end
			v = node(v)
			if nodes[v] and type(b) == "table" and next(b) ~= nil and nodes[over[k] or v] and over[k] then
				for name, e in next, v do over[k][name] = e end
			else
				over[k] = v
			end
		end})
end

-- run runs f, and says what it gave or what is wrong. Past its time by this process's own it has an error, by which its
-- line is known; one that lets no error through is ended by the program, or by itself with that gone.
local most, begun
local function late()
	local took = clock() - begun
	if took > 4 * most then exit(1) end
	if took > most then refuse("it takes too long") end
end
local function answer(ok, ...)
	hook()
	taken = false
	local why = ...
	if ok then
		ok, why = pcall(send, "R", ...)
		why = not ok and "it gives no setting: " .. (type(why) == "table" and why.why or tostring(why))
	end
	if not ok then send("E", type(why) == "string" and sub(why, 1, 1024) or "it raises a " .. type(why)) end
end
local function run(f, ...)
	begun = clock()
	hook(late, "", 100000)
	answer(pcall(f, ...))
end

receive()
local base, global, calls, src
most, base, global, calls, src = decode(), decode(), decode(), decode(), decode()
local own = {}
for _, name in next, calls do
	own[name] = function(...)
		local ok, why = pcall(send, "C", name, ...)
		if not ok then again(why, "") end
		receive()
		why = decode()
		if why then refuse(why) end
	end
end
given[global] = own
local f, why = load(src, "=script", "t", proxy({}, base, {}))
base, src = nil, nil
if f then run(f) else send("E", why) end
while true do
	receive()
	run(decode(), decode())
end
