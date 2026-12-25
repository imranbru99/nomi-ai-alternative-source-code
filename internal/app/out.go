package app

import (
	"encoding/json"
	"fmt"
	"io"
	"math"
	"slices"
	"strings"
	"time"

	"github.com/imranbru99/nomi-ai-alternative-source-code/internal/platform"
)

func file(c *ctx, name string, v any) error {
	b, err := json.MarshalIndent(v, "", "  ")
	if err != nil {
		return err
	}
	c.W.Header().Set("Content-Type", "application/json; charset=utf-8")
	c.W.Header().Set("Cache-Control", "no-store")
	c.W.Header().Set("Content-Disposition", `attachment; filename="`+name+`.json"`)
	_, err = c.W.Write(b)
	return err
}

func body(c *ctx, v any) error {
	d := json.NewDecoder(io.LimitReader(c.R.Body, 1<<20))
	d.DisallowUnknownFields()
	if err := d.Decode(v); err != nil {
		return platform.UserError("The body is not the JSON object this address expects.")
	}
	return nil
}

// Dot is a point on the map, Line2 a connection between two.
type Dot struct {
	Key, Kind, Name, Short string
	X, Y, R, TX, TY        int
	Anchor                 string
	N                      int
	On, Me                 bool
}

type link struct {
	X1, Y1, X2, Y2 int
	On             bool
	Scope          string
}

const (
	mapW, mapH = 1000, 640
	mapDots    = 46
)

// chart lays out what a person may see. People stand on an inner ring and topics and places on an outer one, always
// in the same order, so that the map does not jump about.
func chart(ms []Memory, me int64, on string) ([]Dot, []link, int) {
	type node struct {
		kind, name string
		n          int
	}
	all := map[string]*node{}
	add := func(key, kind, name string) {
		if all[key] == nil {
			all[key] = &node{kind: kind, name: name}
		}
		all[key].n++
	}
	owner := func(m Memory) string {
		if m.Grp {
			return "group"
		}
		return fmt.Sprintf("p%d", m.User)
	}
	key := func(t Tie) string {
		if t.User != 0 {
			return fmt.Sprintf("p%d", t.User)
		}
		return t.Kind[:1] + ":" + t.Low
	}
	for _, m := range ms {
		k := "person"
		if m.Grp {
			k = "group"
		}
		add(owner(m), k, m.Name)
		for _, t := range m.Ties {
			add(key(t), t.Kind, t.Name)
		}
	}
	self := fmt.Sprintf("p%d", me)
	keys := []string{}
	for k := range all {
		keys = append(keys, k)
	}
	slices.SortFunc(keys, func(a, b string) int {
		if (a == self) != (b == self) {
			if a == self {
				return -1
			}
			return 1
		}
		if d := all[b].n - all[a].n; d != 0 {
			return d
		}
		return strings.Compare(a, b)
	})
	more := max(0, len(keys)-mapDots)
	keys = keys[:min(len(keys), mapDots)]
	in, out := []string{}, []string{}
	for _, k := range keys {
		if k == self {
			continue
		}
		if k == "group" || all[k].kind == "person" {
			in = append(in, k)
		} else {
			out = append(out, k)
		}
	}
	slices.Sort(in)
	slices.Sort(out)
	at := map[string]Dot{}
	put := func(k string, x, y float64) {
		n := all[k]
		d := Dot{Key: k, Kind: n.kind, Name: n.name, Short: platform.Trunc(18, n.name), X: int(x), Y: int(y), R: 9 + min(n.n, 8)*2, N: n.n, On: on == k, Me: k == self, Anchor: "middle"}
		d.TX, d.TY = d.X, d.Y+d.R+17
		at[k] = d
	}
	if all[self] != nil {
		put(self, mapW/2, mapH/2)
	}
	ring := func(ks []string, rx, ry, turn float64) {
		for i, k := range ks {
			a := turn + 2*math.Pi*float64(i)/float64(len(ks))
			x := 1.0
			if len(ks) > 14 && i%2 == 1 { // two rows, so that names do not touch
				x = .82
			}
			put(k, mapW/2+rx*x*math.Cos(a), mapH/2-8+ry*x*math.Sin(a))
		}
	}
	ring(in, 215, 135, -math.Pi/2)
	ring(out, 420, 275, -math.Pi/2+.3)
	ls, seen := []link{}, map[string]bool{}
	for _, m := range ms {
		a, ok := at[owner(m)]
		if !ok {
			continue
		}
		for _, t := range m.Ties {
			b, ok := at[key(t)]
			if !ok || seen[a.Key+">"+b.Key+m.Scope] || a.Key == b.Key {
				continue
			}
			seen[a.Key+">"+b.Key+m.Scope] = true
			ls = append(ls, link{a.X, a.Y, b.X, b.Y, on == a.Key || on == b.Key, m.Scope})
		}
	}
	ds := []Dot{}
	for _, k := range keys {
		ds = append(ds, at[k])
	}
	return ds, ls, more
}

// about reports whether a memory hangs on a point of the map.
func about(m Memory, on string) bool {
	if on == "group" && m.Grp || on == fmt.Sprintf("p%d", m.User) && !m.Grp {
		return true
	}
	return slices.ContainsFunc(m.Ties, func(t Tie) bool {
		return t.User != 0 && on == fmt.Sprintf("p%d", t.User) || t.User == 0 && on == t.Kind[:1]+":"+t.Low
	})
}

type keptOut struct {
	Text   string   `json:"text"`
	Scope  string   `json:"who_may_hear_it"`
	Room   string   `json:"room,omitempty"`
	Topics []string `json:"topics,omitempty"`
	Places []string `json:"places,omitempty"`
	Since  string   `json:"since,omitempty"`
}

const format = "earshot-memories/1"

type bag struct {
	Format   string    `json:"format"`
	Memories []keptOut `json:"memories"`
	Written  []Row     `json:"messages,omitempty"`
	Likes    []string  `json:"interests,omitempty"`
	Rounds   []Row     `json:"round_entries,omitempty"`
}

func outward(m Memory) keptOut {
	k := keptOut{Text: m.Text, Scope: map[string]string{OnlyMe: "only me", ThisRoom: "one room", Everyone: "everyone"}[m.Scope], Room: m.RoomName, Since: time.Unix(m.Created, 0).UTC().Format("2006-01-02")}
	for _, t := range m.Ties {
		switch t.Kind {
		case "topic":
			k.Topics = append(k.Topics, t.Name)
		case "place":
			k.Places = append(k.Places, t.Name)
		}
	}
	return k
}

func (s *service) outRoutes() {
	a, db := s.a, s.a.DB
	a.Member("GET /app/map", "viewer", func(c *ctx) error {
		ms, err := s.memories(db, c.WSID(), "m.state='kept' AND "+may+" ORDER BY m.id DESC LIMIT 1500", c.UID(), c.UID())
		if err != nil {
			return err
		}
		if c.F("mine") == "1" {
			ms = slices.DeleteFunc(ms, func(m Memory) bool { return m.Grp || m.User != c.UID() })
		}
		on := c.F("on")
		ds, ls, more := chart(ms, c.UID(), on)
		some := []Memory{}
		for _, m := range ms {
			if (on == "" || about(m, on)) && len(some) < 60 {
				some = append(some, m)
			}
		}
		name := ""
		for _, d := range ds {
			if d.On {
				name = d.Name
			}
		}
		return c.Render("map", Row{"Title": "Map", "Dots": ds, "Links": ls, "More": more, "Rows": some, "On": on, "Name": name, "OnlyMine": c.F("mine") == "1", "All": len(ms), "Host": s.hostName(db, c.WSID()), "W": mapW, "H": mapH})
	})
	a.Member("GET /app/mine.json", "viewer", func(c *ctx) error {
		ws, uid := c.WSID(), c.UID()
		ms, err := s.memories(db, ws, "m.user_id=? AND m.grp=0 AND m.state<>'offered' ORDER BY m.id", uid)
		if err != nil {
			return err
		}
		b := bag{Format: format, Memories: []keptOut{}}
		for _, m := range ms {
			b.Memories = append(b.Memories, outward(m))
		}
		if b.Written, err = db.All("SELECT r.name AS room,g.text,datetime(g.created_at,'unixepoch') AS at FROM messages g JOIN rooms r ON r.id=g.room_id WHERE r.workspace_id=? AND g.user_id=? AND g.origin='person' AND g.state='shown' ORDER BY g.id", ws, uid); err != nil {
			return err
		}
		if b.Rounds, err = db.All("SELECT o.title AS round,e.doc AS entry FROM entries e JOIN rounds o ON o.id=e.round_id WHERE o.workspace_id=? AND e.user_id=? ORDER BY e.id", ws, uid); err != nil {
			return err
		}
		is, _ := db.All("SELECT name FROM interests WHERE workspace_id=? AND user_id=? ORDER BY name", ws, uid)
		for _, i := range is {
			b.Likes = append(b.Likes, i.S("name"))
		}
		return file(c, "my-earshot", b)
	})
	// Memories come back for the person who brings them, and only for themselves until they say more.
	a.Member("POST /app/memories/import", "viewer", func(c *ctx) error {
		f, _, err := c.R.FormFile("file")
		if err != nil {
			return platform.UserError("Choose a file.")
		}
		defer f.Close()
		b := bag{}
		if json.NewDecoder(io.LimitReader(f, 1<<20)).Decode(&b) != nil || b.Format != format {
			return platform.UserError("This is not a file that was saved here.")
		}
		if len(b.Memories) > 500 {
			return platform.UserError("At most 500 memories at a time.")
		}
		n := 0
		if err := s.tx(func(t store) error {
			for _, m := range b.Memories {
				d := Draft{About: c.UID(), Text: m.Text, Scope: OnlyMe, Topics: m.Topics, Places: m.Places}
				if t.Int("SELECT COUNT(*) FROM memories WHERE workspace_id=? AND user_id=? AND grp=0 AND low=?", c.WSID(), c.UID(), strings.ToLower(strings.Join(strings.Fields(m.Text), " "))) > 0 {
					continue
				}
				if _, _, err := s.remember(t, c, d); err != nil {
					return err
				}
				n++
			}
			return nil
		}); err != nil {
			return err
		}
		return c.Go("/app/memories", fmt.Sprintf("Brought in: %d. For now only you and your corner can hear them.", n))
	})
	// What belongs to the group: open rooms, notes about the group, the host. Nothing that a person shared about
	// themselves is in it, and neither are private rooms or corners. Those can only be exported by their owners.
	a.Member("GET /app/group.json", "manager", func(c *ctx) error {
		ws := c.WSID()
		name, d := s.sheet(db, ws)
		h := s.house(db, ws)
		names, _ := people(db, ws)
		out := Row{"format": "earshot-group/1", "group": c.WS.S("name"), "about": h.About, "house_rules": h.Rules, "host": Row{"name": name, "sheet": d}}
		ns, err := s.memories(db, ws, "m.grp=1 AND m.state='kept' AND (m.scope='all' OR m.room_id IN(SELECT id FROM rooms WHERE kind='open')) ORDER BY m.id")
		if err != nil {
			return err
		}
		notes := []keptOut{}
		for _, m := range ns {
			notes = append(notes, outward(m))
		}
		out["notes"] = notes
		rs, err := db.All("SELECT id,name,about FROM rooms WHERE workspace_id=? AND kind='open' ORDER BY id", ws)
		if err != nil {
			return err
		}
		for _, r := range rs {
			ms, err := db.All("SELECT user_id,origin,text,created_at FROM messages WHERE room_id=? AND state='shown' ORDER BY id", r.I("id"))
			if err != nil {
				return err
			}
			xs := []Row{}
			for _, m := range ms {
				who := called(names, m.I("user_id"))
				if m.S("origin") != "person" {
					who = name + " (AI host)"
				}
				xs = append(xs, Row{"who": who, "text": m.S("text"), "at": m.I("created_at")})
			}
			r["messages"] = xs
			delete(r, "id")
		}
		out["rooms"] = rs
		c.Audit("group.export", "")
		return file(c, "group", out)
	})
	a.Member("POST /app/cards/lines", "editor", func(c *ctx) error { return s.bring(c, "cards") })
	a.Member("POST /app/quizcards/lines", "editor", func(c *ctx) error { return s.bring(c, "quizcards") })
}

// bring adds many question cards at once: one question in each line, and for a quiz the answers behind bars.
func (s *service) bring(c *ctx, to string) error {
	ls := rows(c.F("lines"))
	if len(ls) == 0 || len(ls) > 200 {
		return platform.UserError("Write between 1 and 200 lines.")
	}
	h := s.house(s.a.DB, c.WSID())
	if err := s.tx(func(t store) error {
		for i, l := range ls {
			r := Row{"workspace_id": c.WSID(), "created_by": c.UID(), "created_at": platform.Now()}
			if to == "cards" {
				r["text"] = l
			} else {
				p := strings.Split(l, "|")
				for j := range p {
					p[j] = strings.TrimSpace(p[j])
				}
				if len(p) < 3 || len(p) > 4 || p[0] == "" || p[1] == "" || p[2] == "" || p[1] == p[2] {
					return platform.UserError(fmt.Sprintf("Line %d: write question | right answer | wrong answer.", i+1))
				}
				r["text"], r["answer"], r["wrong"], r["also"], r["why"] = p[0], p[1], p[2], "", ""
				if len(p) == 4 {
					r["also"] = p[3]
				}
			}
			if len([]rune(l)) > 500 {
				return platform.UserError(fmt.Sprintf("Line %d is longer than 500 characters.", i+1))
			}
			if err := h.allowed(l); err != nil {
				return err
			}
			if _, err := t.Insert(to, r); err != nil {
				return err
			}
		}
		return nil
	}); err != nil {
		return err
	}
	return c.Go("/app/rounds", fmt.Sprintf("Added: %d.", len(ls)))
}

// apiRoutes offers open rooms and notes about the group. Memories of people, corners and private rooms are not
// available over the API, for no key and no role.
func (s *service) apiRoutes() {
	a, db := s.a, s.a.DB
	shared := func(c *ctx) (Row, error) {
		r, err := db.One("SELECT * FROM rooms WHERE id=? AND workspace_id=? AND kind='open'", c.ID("id"), c.WSID())
		if err == nil && r == nil {
			err = platform.ErrNotFound
		}
		return r, err
	}
	a.API("GET /api/v1/rooms", "viewer", func(c *ctx) error {
		rs, err := db.All("SELECT id,name,about,speaks AS host_speaks,closed FROM rooms WHERE workspace_id=? AND kind='open' ORDER BY id", c.WSID())
		if err != nil {
			return err
		}
		for _, r := range rs {
			r["closed"] = r.B("closed")
		}
		return c.JSON(200, Row{"data": rs})
	})
	a.API("GET /api/v1/rooms/{id}/messages", "viewer", func(c *ctx) error {
		r, err := shared(c)
		if err != nil {
			return err
		}
		ms, err := db.All("SELECT id,user_id,origin,text,created_at FROM messages WHERE room_id=? AND state='shown' AND id>? ORDER BY id LIMIT 200", r.I("id"), Row{"n": c.F("after")}.I("n"))
		if err != nil {
			return err
		}
		names, _ := people(db, c.WSID())
		for _, m := range ms {
			m["ai"] = m.S("origin") != "person"
			m["who"] = called(names, m.I("user_id"))
			if m["ai"] == true {
				m["who"] = s.hostName(db, c.WSID())
			}
			delete(m, "user_id")
			delete(m, "origin")
		}
		return c.JSON(200, Row{"data": ms})
	})
	a.API("POST /api/v1/rooms/{id}/messages", "editor", func(c *ctx) error {
		r, err := shared(c)
		if err != nil {
			return err
		}
		in := struct {
			Text string `json:"text"`
			Sure bool   `json:"send_anyway"`
		}{}
		if err := body(c, &in); err != nil {
			return err
		}
		if inDanger(in.Text) && !in.Sure {
			return c.JSON(422, Row{"error": "This reads as if somebody may be in danger. It was not stored.", "help": s.house(db, c.WSID()).help()})
		}
		id, err := s.say(c, r.I("id"), in.Text)
		if err != nil {
			return err
		}
		return c.JSON(201, Row{"id": id})
	})
	a.API("GET /api/v1/notes", "viewer", func(c *ctx) error {
		ms, err := s.memories(db, c.WSID(), "m.grp=1 AND m.state='kept' AND m.scope='all' ORDER BY m.id")
		if err != nil {
			return err
		}
		out := []keptOut{}
		for _, m := range ms {
			out = append(out, outward(m))
		}
		return c.JSON(200, Row{"data": out})
	})
}
