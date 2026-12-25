package app

import (
	"fmt"
	"regexp"
	"slices"
	"strings"

	"github.com/imranbru99/nomi-ai-alternative-source-code/internal/platform"
)

// Who may hear a memory. The person it is about decides, for each one.
const (
	OnlyMe   = "me"   // only this person and the host, in their own corner
	ThisRoom = "room" // everyone in one room
	Everyone = "all"  // every room of the group
)

// may limits memories to those a person can see: their own, and those that others share with a room the person can
// open or with everyone. The two marks are the person, twice.
const may = "(m.user_id=? AND (m.grp=0 OR m.state='held') OR m.state='kept' AND (m.scope='all' OR (m.scope='room' AND EXISTS(SELECT 1 FROM rooms r WHERE r.id=m.room_id AND " + opens + "))))"

// Tie links a memory to a person, a topic or a place.
type Tie struct {
	Kind, Name, Low string
	User            int64
}

// Memory is one thing the host may know.
type Memory struct {
	ID, User, Room, Message, By int64
	Grp                         bool
	Scope, Text, State          string
	Name, RoomName              string
	Ties                        []Tie
	Created, Updated            int64
}

// Heard says who may hear it, in words.
func (m Memory) Heard() string {
	switch {
	case m.Scope == Everyone:
		return "Everyone here"
	case m.Scope == ThisRoom && m.RoomName != "":
		return "The room " + m.RoomName
	case m.Scope == ThisRoom:
		return "One room"
	}
	return "Only me"
}

func (s *service) memories(db reader, ws int64, where string, args ...any) ([]Memory, error) {
	rs, err := db.All("SELECT m.*,COALESCE((SELECT name FROM rooms x WHERE x.id=m.room_id),'') AS room_name FROM memories m WHERE m.workspace_id=? AND "+where, append([]any{ws}, args...)...)
	if err != nil {
		return nil, err
	}
	names, _ := people(db, ws)
	out, at := []Memory{}, map[int64]int{}
	for i, r := range rs {
		m := Memory{ID: r.I("id"), User: r.I("user_id"), Room: r.I("room_id"), Message: r.I("message_id"), By: r.I("by_user"), Grp: r.B("grp"), Scope: r.S("scope"), Text: r.S("text"), State: r.S("state"), RoomName: r.S("room_name"), Name: called(names, r.I("user_id")), Created: r.I("created_at"), Updated: r.I("updated_at")}
		if m.Grp {
			m.Name = "The group"
		}
		at[m.ID] = i
		out = append(out, m)
	}
	ts, err := db.All("SELECT t.* FROM ties t JOIN memories m ON m.id=t.memory_id WHERE m.workspace_id=? AND "+strings.SplitN(where, " ORDER BY", 2)[0]+" ORDER BY t.kind,t.name", append([]any{ws}, args...)...)
	if err != nil {
		return nil, err
	}
	for _, t := range ts {
		if i, ok := at[t.I("memory_id")]; ok {
			n := t.S("name")
			if u := t.I("user_id"); u != 0 {
				n = called(names, u)
			}
			out[i].Ties = append(out[i].Ties, Tie{t.S("kind"), n, t.S("low"), t.I("user_id")})
		}
	}
	return out, nil
}

// hears returns what the host may use in a room. This is the only place where memories are chosen for a request,
// so a private memory cannot reach a group by asking the model nicely: it is simply not there.
func (s *service) hears(db reader, r Row) ([]Memory, error) {
	if r.S("kind") == "own" {
		return s.memories(db, r.I("workspace_id"), "m.state='kept' AND (m.scope='all' OR (m.user_id=? AND m.grp=0)) ORDER BY m.id", r.I("user_id"))
	}
	return s.memories(db, r.I("workspace_id"), "m.state='kept' AND (m.scope='all' OR (m.scope='room' AND m.room_id=?)) ORDER BY m.id", r.I("id"))
}

// Draft is a memory before it is stored.
type Draft struct {
	About         int64 // 0 is the group
	Text, Scope   string
	Room, Message int64
	Topics        []string
	Places        []string
}

func (d *Draft) check(h House) error {
	d.Text = strings.Join(strings.Fields(d.Text), " ")
	switch {
	case d.Text == "":
		return platform.UserError("Write down what may be remembered.")
	case len([]rune(d.Text)) > 400:
		return platform.UserError("One memory has room for 400 characters. Make two of it.")
	case !slices.Contains([]string{OnlyMe, ThisRoom, Everyone}, d.Scope):
		return platform.UserError("Choose who may hear it.")
	case len(d.Topics)+len(d.Places) > 8:
		return platform.UserError("At most 8 topics and places for one memory.")
	}
	if inDanger(d.Text) {
		return platform.UserError("This is not kept. " + h.help())
	}
	for _, x := range append(slices.Clone(d.Topics), d.Places...) {
		if len([]rune(x)) > 60 {
			return platform.UserError("Topics and places have room for 60 characters.")
		}
	}
	return h.allowed(append(append([]string{d.Text}, d.Topics...), d.Places...)...)
}

// place checks that the person may use the room of a draft and clears a room that is not needed.
func (d *Draft) place(db reader, ws, uid int64) error {
	if d.Scope != ThisRoom {
		d.Room = 0
		return nil
	}
	r, err := room(db, ws, uid, d.Room)
	if err != nil {
		return platform.UserError("Choose a room that you can open.")
	}
	if r.S("kind") == "own" { // a corner has one listener
		d.Scope, d.Room = OnlyMe, 0
	}
	return nil
}

// tie finds people of the group in a memory and stores its links.
func tie(t store, ws, id int64, about int64, d Draft) error {
	if err := t.Run("DELETE FROM ties WHERE memory_id=?", id); err != nil {
		return err
	}
	put := func(kind, name string, user int64) error {
		low := strings.Join(words(name), " ")
		if user != 0 {
			low = fmt.Sprintf("#%d", user)
		}
		if low == "" {
			return nil
		}
		return t.Run("INSERT OR IGNORE INTO ties(memory_id,kind,name,low,user_id) VALUES(?,?,?,?,?)", id, kind, name, low, user)
	}
	_, ps := people(t, ws)
	for _, p := range ps {
		first := strings.Fields(p.S("name"))
		if p.I("id") != about && (mentions(d.Text, p.S("name")) || len(first) > 0 && len([]rune(first[0])) > 2 && named(d.Text, first[0], ps)) {
			if err := put("person", "", p.I("id")); err != nil {
				return err
			}
		}
	}
	for _, x := range d.Topics {
		if err := put("topic", x, 0); err != nil {
			return err
		}
	}
	for _, x := range d.Places {
		if err := put("place", x, 0); err != nil {
			return err
		}
	}
	return nil
}

// named reports whether a first name stands in a text with a capital letter and belongs to one member only.
func named(text, first string, ps []Row) bool {
	n := 0
	for _, p := range ps {
		if f := strings.Fields(p.S("name")); len(f) > 0 && strings.EqualFold(f[0], first) {
			n++
		}
	}
	if n != 1 {
		return false
	}
	for _, w := range strings.FieldsFunc(text, func(r rune) bool { return strings.ContainsRune(" ,.;:!?()\"“”'’@\t\n", r) }) {
		if w == first {
			return true
		}
	}
	return false
}

// remember stores a memory. Something about another member waits until that person agrees.
func (s *service) remember(t store, c *ctx, d Draft) (int64, bool, error) {
	ws, uid := c.WSID(), c.UID()
	if err := d.check(s.house(t, ws)); err != nil {
		return 0, false, err
	}
	names, _ := people(t, ws)
	r := Row{"workspace_id": ws, "user_id": d.About, "created_at": platform.Now(), "updated_at": platform.Now(), "state": "kept"}
	wait := false
	switch {
	case d.About == 0:
		if !c.Can("editor") {
			return 0, false, platform.ErrForbidden
		}
		if d.Scope == OnlyMe {
			return 0, false, platform.UserError("Something about the group is for a room or for everyone.")
		}
		if err := d.place(t, ws, uid); err != nil {
			return 0, false, err
		}
		if d.Scope == OnlyMe {
			return 0, false, platform.UserError("Your corner is no place for something about the group. Choose another room.")
		}
		r["grp"], r["user_id"] = 1, uid
	case d.About != uid:
		if _, ok := names[d.About]; !ok {
			return 0, false, platform.ErrNotFound
		}
		// who may hear it is not for the person who suggests it
		wait, d.Scope, d.Room, d.Message = true, OnlyMe, 0, 0
		r["state"], r["by_user"] = "offered", uid
		if t.Int("SELECT COUNT(*) FROM memories WHERE workspace_id=? AND user_id=? AND by_user=? AND state='offered'", ws, d.About, uid) >= 5 {
			return 0, false, platform.UserError("Five suggestions of yours are waiting for an answer already.")
		}
	default:
		if err := d.place(t, ws, uid); err != nil {
			return 0, false, err
		}
	}
	if d.Message != 0 && t.Int("SELECT COUNT(*) FROM messages WHERE id=? AND user_id=? AND state='shown'", d.Message, uid) == 0 {
		return 0, false, platform.ErrNotFound
	}
	if t.Int("SELECT COUNT(*) FROM memories WHERE workspace_id=? AND user_id=?", ws, r.I("user_id")) >= 2000 {
		return 0, false, platform.UserError("There is room for 2,000 memories. Erase some that you no longer need.")
	}
	r["scope"], r["room_id"], r["text"], r["low"], r["message_id"] = d.Scope, d.Room, d.Text, strings.ToLower(d.Text), d.Message
	id, err := t.Insert("memories", r)
	if err != nil {
		return 0, false, err
	}
	return id, wait, tie(t, ws, id, d.About, d)
}

// an offer comes from simple sentences about the writer. Nothing is kept until the writer says yes.
type pattern struct {
	re         *regexp.Regexp
	verb, kind string
}

var offers = []pattern{
	{regexp.MustCompile(`(?i)\bi(?:'ve| have)? (?:really |just |also )?(?:like|love|enjoy|adore) ([^.!?,;:\n]{3,60})`), "Likes", "topic"},
	{regexp.MustCompile(`(?i)\bi(?:'m|’m| am) (?:really |totally |very much )?into ([^.!?,;:\n]{3,60})`), "Likes", "topic"},
	{regexp.MustCompile(`(?i)\bi (?:also |still |sometimes )?play (?:the )?([^.!?,;:\n]{3,60})`), "Plays", "topic"},
	{regexp.MustCompile(`(?i)\bi (?:also )?collect ([^.!?,;:\n]{3,60})`), "Collects", "topic"},
	{regexp.MustCompile(`(?i)\bi(?:'m|’m| am) learning ([^.!?,;:\n]{3,60})`), "Is learning", "topic"},
	{regexp.MustCompile(`(?i)\bi (?:now )?live (?:in|near) ([^.!?,;:\n]{2,50})`), "Lives in", "place"},
	{regexp.MustCompile(`(?i)\bi(?:'ve| have)? (?:just )?moved to ([^.!?,;:\n]{2,50})`), "Lives in", "place"},
	{regexp.MustCompile(`(?i)\bi(?:'m| am|’m| come) from ([^.!?,;:\n]{2,50})`), "Comes from", "place"},
	{regexp.MustCompile(`(?i)\bmy birthday is (?:on )?([^.!?,;:\n]{3,40})`), "Birthday:", ""},
}

var (
	cutAt   = regexp.MustCompile(`(?i)\s+(and|but|because|so|when|if|with|since|though|although|while|which|that|as|too|very much|a lot|these days|at the moment|now|right now|again)\b.*$`)
	learnTo = regexp.MustCompile(`(?i)^(how )?to `)
	noOne   = regexp.MustCompile(`(?i)^(it|this|that|these|those|them|him|her|you|your|the (idea|way|look|sound)|how|what|to\b|my\b|being\b|when)`)
	notYet  = regexp.MustCompile(`(?i)\b(would|used to|don't|do not|don’t|never|if) (like|love|enjoy|play|live|collect)`)
)

// offered finds one thing worth keeping in a message, or nothing. Delicate subjects are left alone.
func offered(text string) (string, Tie, bool) {
	if delicate.MatchString(hidden.Replace(text)) || notYet.MatchString(text) || strings.Contains(text, "?") {
		return "", Tie{}, false
	}
	for _, p := range offers {
		m := p.re.FindStringSubmatch(text)
		if m == nil {
			continue
		}
		x := strings.Trim(strings.TrimSpace(cutAt.ReplaceAllString(m[1], "")), "\"'“”’ ")
		name := learnTo.ReplaceAllString(x, "")
		if n := len(strings.Fields(name)); n == 0 || n > 6 || noOne.MatchString(name) || len(words(name)) == 0 || p.verb != "Is learning" && name != x {
			continue
		}
		return p.verb + " " + x, Tie{Kind: p.kind, Name: name}, true
	}
	return "", Tie{}, false
}

func (s *service) memoryRoutes() {
	a, db := s.a, database{s.a.DB}
	draft := func(c *ctx) Draft {
		return Draft{Text: c.F("text"), Scope: c.F("scope"), Room: Row{"n": c.F("room")}.I("n"), Message: Row{"n": c.F("message")}.I("n"), Topics: list(c.F("topics")), Places: list(c.F("places"))}
	}
	back := func(c *ctx, to string) string {
		if n := (Row{"n": c.F("back")}).I("n"); n > 0 {
			return fmt.Sprintf("/app/rooms/%d#end", n)
		}
		return to
	}
	a.Member("GET /app/memories", "viewer", func(c *ctx) error {
		ws, uid := c.WSID(), c.UID()
		mine, err := s.memories(db, ws, "m.user_id=? AND m.grp=0 ORDER BY m.id DESC", uid)
		if err != nil {
			return err
		}
		// others who named this person in something the person can see
		naming, err := s.memories(db, ws, "m.user_id<>? AND m.state='kept' AND EXISTS(SELECT 1 FROM ties t WHERE t.memory_id=m.id AND t.user_id=?) AND "+may+" ORDER BY m.id DESC", uid, uid, uid, uid)
		if err != nil {
			return err
		}
		names, ps := people(db, ws)
		wait, kept, held := []Row{}, []Memory{}, []Memory{}
		n := Row{OnlyMe: int64(0), ThisRoom: int64(0), Everyone: int64(0)}
		for _, m := range mine {
			switch m.State {
			case "offered":
				from := ""
				if m.By != 0 {
					from = called(names, m.By)
				}
				wait = append(wait, Row{"M": m, "From": from})
			case "held":
				held = append(held, m)
			default:
				n[m.Scope] = n.I(m.Scope) + 1
				if f := c.F("show"); f == "" || f == m.Scope {
					kept = append(kept, m)
				}
			}
		}
		j, _ := db.One("SELECT * FROM joined WHERE workspace_id=? AND user_id=?", ws, uid)
		return c.Render("memories", Row{"Title": "What " + s.hostName(db, ws) + " knows about you", "Host": s.hostName(db, ws), "Wait": wait, "Kept": kept, "Held": held, "Naming": naming, "Counts": n, "All": len(mine), "Show": c.F("show"), "Rooms": s.roomsOf(db, ws, uid, true), "People": ps, "Offers": j == nil || j.B("offers")})
	})
	a.Member("GET /app/notes", "viewer", func(c *ctx) error {
		ms, err := s.memories(db, c.WSID(), "m.grp=1 AND "+may+" ORDER BY m.id DESC", c.UID(), c.UID())
		if err != nil {
			return err
		}
		names, _ := people(db, c.WSID())
		out := []Row{}
		for _, m := range ms {
			out = append(out, Row{"M": m, "By": called(names, m.User), "Mine": m.User == c.UID() || c.Can("manager")})
		}
		return c.Render("notes", Row{"Title": "About the group", "Host": s.hostName(db, c.WSID()), "Rows": out, "Rooms": s.roomsOf(db, c.WSID(), c.UID(), false), "Write": c.Can("editor")})
	})
	// Readers can keep, narrow and erase what is about them too: it is their own.
	a.Member("POST /app/memories", "viewer", func(c *ctx) error {
		d := draft(c)
		d.About = c.UID()
		if v := c.F("about"); v == "group" {
			d.About = 0
		} else if n := (Row{"n": v}).I("n"); n != 0 {
			d.About = n
		}
		var wait bool
		err := s.tx(func(t store) error {
			var err error
			_, wait, err = s.remember(t, c, d)
			return err
		})
		if err != nil {
			return err
		}
		if wait {
			a.Notify(d.About, "Somebody suggests a memory about you. It waits for your yes or no.", "/app/memories")
			return c.Go("/app/memories", "Sent. It counts only if that person agrees, and only they decide who may hear it.")
		}
		if d.About == 0 {
			return c.Go(back(c, "/app/notes"), "Kept.")
		}
		return c.Go(back(c, "/app/memories"), "Kept.")
	})
	a.Member("POST /app/memories/offers", "viewer", func(c *ctx) error {
		if err := gone(db.Changed("UPDATE joined SET offers=? WHERE workspace_id=? AND user_id=?", c.F("offers") == "1", c.WSID(), c.UID())); err != nil {
			return platform.UserError("Read the house rules first.")
		}
		if c.F("offers") != "1" {
			_, _ = db.Run("DELETE FROM memories WHERE workspace_id=? AND user_id=? AND state='offered' AND by_user=0", c.WSID(), c.UID())
			return c.Go("/app/memories", "You will not be asked any more. You can still write something down yourself.")
		}
		return c.Go("/app/memories", "You will be asked when a message holds something worth keeping.")
	})
	a.Member("POST /app/memories/forget", "viewer", func(c *ctx) error {
		if c.F("sure") != "1" {
			return platform.UserError("Tick the box to erase everything about you.")
		}
		n, err := db.Changed("DELETE FROM memories WHERE workspace_id=? AND user_id=? AND grp=0", c.WSID(), c.UID())
		if err != nil {
			return err
		}
		s.tellAll(c.WSID())
		return c.Go("/app/memories", fmt.Sprintf("Erased: %d. Answers that repeated them are gone too.", n))
	})
	one := func(c *ctx) (Memory, error) {
		ms, err := s.memories(db, c.WSID(), "m.id=? AND "+may, c.ID("id"), c.UID(), c.UID())
		if err == nil && len(ms) == 0 {
			err = platform.ErrNotFound
		}
		if err != nil {
			return Memory{}, err
		}
		return ms[0], nil
	}
	// rules says who may change a memory: the person it is about, or for the group its writer and the managers.
	rules := func(c *ctx, m Memory) bool {
		return m.User == c.UID() && !m.Grp || m.Grp && (m.User == c.UID() && c.Can("editor") || c.Can("manager"))
	}
	a.Member("GET /app/memories/{id}", "viewer", func(c *ctx) error {
		m, err := one(c)
		if err != nil {
			return err
		}
		d := Row{"Title": "One memory", "M": m, "Mine": rules(c, m), "Named": slices.ContainsFunc(m.Ties, func(t Tie) bool { return t.User == c.UID() }), "Host": s.hostName(db, c.WSID()), "Rooms": s.roomsOf(db, c.WSID(), c.UID(), !m.Grp)}
		if m.Message != 0 {
			// the source is shown only to people who can open its room
			if g, _ := db.One("SELECT g.*,r.name AS room FROM messages g JOIN rooms r ON r.id=g.room_id WHERE g.id=? AND g.state='shown' AND r.workspace_id=? AND "+opens, m.Message, c.WSID(), c.UID()); g != nil {
				d["From"] = g
			}
		}
		if d["Mine"] == true && !m.Grp {
			as, err := db.All("SELECT a.id,a.created_at,u.said,r.id AS room_id,r.name AS room,r.kind,"+opens+" AS open FROM used u JOIN asks a ON a.id=u.ask_id JOIN rooms r ON r.id=a.room_id WHERE u.memory_id=? AND a.status='done' ORDER BY a.id DESC LIMIT 30", c.UID(), m.ID)
			if err != nil {
				return err
			}
			d["Uses"] = as
		}
		names := func(kind string) string {
			out := []string{}
			for _, t := range m.Ties {
				if t.Kind == kind {
					out = append(out, t.Name)
				}
			}
			return strings.Join(out, ", ")
		}
		d["Topics"], d["Places"] = names("topic"), names("place")
		return c.Render("memory", d)
	})
	a.Member("POST /app/memories/{id}", "viewer", func(c *ctx) error {
		m, err := one(c)
		if err != nil {
			return err
		}
		if !rules(c, m) || m.State == "offered" {
			return platform.ErrForbidden
		}
		d := draft(c)
		if d.Scope == "" {
			d.Scope, d.Room = m.Scope, m.Room
		}
		if m.Grp && d.Scope == OnlyMe {
			return platform.UserError("Something about the group is for a room or for everyone.")
		}
		if err := s.tx(func(t store) error {
			if err := d.check(s.house(t, c.WSID())); err != nil {
				return err
			}
			if err := d.place(t, c.WSID(), c.UID()); err != nil {
				return err
			}
			if err := gone(t.Changed("UPDATE memories SET text=?,low=?,scope=?,room_id=?,state='kept',updated_at=? WHERE id=?", d.Text, strings.ToLower(d.Text), d.Scope, d.Room, platform.Now(), m.ID)); err != nil {
				return err
			}
			about := m.User
			if m.Grp {
				about = 0
			}
			if err := tie(t, c.WSID(), m.ID, about, d); err != nil {
				return err
			}
			// a person who asked not to be named must not be named again
			if m.State == "held" && t.Int("SELECT COUNT(*) FROM ties WHERE memory_id=? AND user_id=?", m.ID, m.By) > 0 {
				return platform.UserError("The person who asked not to be named is still named in it.")
			}
			return t.Run("UPDATE memories SET by_user=0 WHERE id=?", m.ID)
		}); err != nil {
			return err
		}
		s.tellAll(c.WSID())
		return c.Go(fmt.Sprintf("/app/memories/%d", m.ID), "Saved. Older answers that no longer fit were taken back.")
	})
	a.Member("POST /app/memories/{id}/{do}", "viewer", func(c *ctx) error {
		m, err := one(c)
		if err != nil {
			return err
		}
		home := "/app/memories"
		if m.Grp {
			home = "/app/notes"
		}
		switch c.R.PathValue("do") {
		case "keep":
			if m.State != "offered" || m.User != c.UID() {
				return platform.UserError("This was answered already.")
			}
			d := Draft{Text: m.Text, Scope: c.F("scope"), Room: Row{"n": c.F("room")}.I("n")}
			if v := c.F("text"); v != "" {
				d.Text = v
			}
			for _, t := range m.Ties {
				if t.Kind == "topic" {
					d.Topics = append(d.Topics, t.Name)
				} else if t.Kind == "place" {
					d.Places = append(d.Places, t.Name)
				}
			}
			if err := s.tx(func(t store) error {
				if err := d.check(s.house(t, c.WSID())); err != nil {
					return err
				}
				if err := d.place(t, c.WSID(), c.UID()); err != nil {
					return err
				}
				if err := gone(t.Changed("UPDATE memories SET state='kept',by_user=0,scope=?,room_id=?,text=?,low=?,updated_at=? WHERE id=? AND state='offered'", d.Scope, d.Room, d.Text, strings.ToLower(d.Text), platform.Now(), m.ID)); err != nil {
					return err
				}
				return tie(t, c.WSID(), m.ID, m.User, d)
			}); err != nil {
				return err
			}
			return c.Go(back(c, home), "Kept.")
		case "no":
			if m.State != "offered" || m.User != c.UID() {
				return platform.UserError("This was answered already.")
			}
			if _, err := db.Run("DELETE FROM memories WHERE id=? AND state='offered'", m.ID); err != nil {
				return err
			}
			return c.Go(back(c, home), "Not kept.")
		case "erase":
			if !rules(c, m) {
				return platform.ErrForbidden
			}
			if err := gone(db.Changed("DELETE FROM memories WHERE id=?", m.ID)); err != nil {
				return err
			}
			s.tellAll(c.WSID())
			return c.Go(home, "Erased, together with answers that repeated it.")
		case "unname":
			if m.State != "kept" || m.User == c.UID() && !m.Grp || !slices.ContainsFunc(m.Ties, func(t Tie) bool { return t.User == c.UID() }) {
				return platform.ErrForbidden
			}
			if err := gone(db.Changed("UPDATE memories SET state='held',by_user=? WHERE id=? AND state='kept'", c.UID(), m.ID)); err != nil {
				return err
			}
			s.tellAll(c.WSID())
			a.Notify(m.User, "Somebody asked not to be named in a memory of yours. It rests until you reword it.", fmt.Sprintf("/app/memories/%d", m.ID))
			return c.Go("/app/memories", "Taken out of use. It comes back only without your name.")
		}
		return platform.ErrNotFound
	})
}

// tellAll refreshes every open room page of a group.
func (s *service) tellAll(ws int64) {
	s.a.Hub.Publish(fmt.Sprintf("ws:%d", ws), "room", Row{"id": 0})
}
