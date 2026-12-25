package app

import (
	"encoding/json"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/imranbru99/nomi-ai-alternative-source-code/internal/agent"
	"github.com/imranbru99/nomi-ai-alternative-source-code/internal/platform"
)

// roomsOf lists the rooms a person can open. A corner is the private place of one person and the host.
func (s *service) roomsOf(db reader, ws, uid int64, corner bool) []Row {
	rs, _ := db.All("SELECT r.*,(SELECT COUNT(*) FROM messages g WHERE g.room_id=r.id AND g.user_id<>?1 AND g.state='shown' AND g.id>COALESCE((SELECT message_id FROM seen e WHERE e.room_id=r.id AND e.user_id=?1),0)) AS fresh,(SELECT MAX(created_at) FROM messages g WHERE g.room_id=r.id) AS last_at FROM rooms r WHERE r.workspace_id=?2 AND (r.kind<>'own' OR ?3) AND (r.kind='open' OR EXISTS(SELECT 1 FROM seats i WHERE i.room_id=r.id AND i.user_id=?1)) ORDER BY r.kind='own' DESC,r.closed,r.name,r.id", uid, ws, corner)
	return rs
}

func (s *service) hostName(db reader, ws int64) string {
	r, _ := db.One("SELECT name FROM hosts WHERE workspace_id=?", ws)
	if r == nil {
		return "Sam"
	}
	return r.S("name")
}

// corner opens the private place of a person and the host.
func corner(t store, ws, uid int64) (int64, error) {
	if id := t.Int("SELECT id FROM rooms WHERE workspace_id=? AND user_id=? AND kind='own'", ws, uid); id != 0 {
		return id, nil
	}
	id, err := t.Insert("rooms", Row{"workspace_id": ws, "user_id": uid, "kind": "own", "name": "My corner", "about": "Only you and the host. What you say here never reaches another room.", "created_at": platform.Now()})
	if err != nil {
		return 0, err
	}
	return id, t.Run("INSERT INTO seats(room_id,user_id,at) VALUES(?,?,?)", id, uid, platform.Now())
}

// quiet reports whether a time of day lies in the quiet hours, which may run over midnight.
func quiet(from, to, now string) bool {
	if from == "" || to == "" || from == to {
		return false
	}
	if from < to {
		return now >= from && now < to
	}
	return now >= from || now < to
}

// speaks decides whether the host answers a message, and says why. It is a rule, not a mood.
func speaks(r Row, addressed, question bool, last, now int64, clock string) (bool, string) {
	switch {
	case r.S("kind") == "own":
		return true, "You wrote to it in your corner."
	case r.S("speaks") == "never":
		return false, "The host only listens in this room."
	case addressed:
		return true, "It was called by name."
	case r.S("speaks") != "open":
		return false, "It speaks here only when somebody calls its name."
	case !question:
		return false, "Nobody asked a question."
	case quiet(r.S("quiet_from"), r.S("quiet_to"), clock):
		return false, "These are quiet hours."
	case now-last < r.I("every_min")*60:
		return false, fmt.Sprintf("It answers open questions at most every %d minutes.", r.I("every_min"))
	}
	return true, "Somebody asked the room a question, and it had been silent long enough."
}

// Line is one message as a person sees it.
type Line struct {
	ID, User, Round            int64
	Name, Origin, Text, State  string
	Reason, Time, Day, Why     string
	Mine, Fresh, Host, Suggest bool
	Offer                      *Memory
	Ask                        int64
}

func (s *service) agreed(db reader, ws, uid int64) bool {
	return db.Int("SELECT COUNT(*) FROM joined WHERE workspace_id=? AND user_id=? AND rules_n>=(SELECT COALESCE((SELECT rules_n FROM house WHERE workspace_id=?1),1))", ws, uid) > 0
}

func clockTime(s string) (string, error) {
	if s == "" {
		return "", nil
	}
	t, err := time.Parse("15:04", s)
	if err != nil {
		return "", platform.UserError("Write quiet hours like 22:00.")
	}
	return t.Format("15:04"), nil
}

func (s *service) roomRoutes() {
	a, db := s.a, database{s.a.DB}
	form := func(c *ctx) (Row, error) {
		r := Row{"name": strings.Join(strings.Fields(c.F("name")), " "), "about": c.F("about"), "speaks": c.F("speaks"), "every_min": Row{"n": c.F("every_min")}.I("n")}
		if n := len([]rune(r.S("name"))); n == 0 || n > 60 {
			return nil, platform.UserError("Give the room a name of up to 60 characters.")
		}
		if len([]rune(r.S("about"))) > 500 {
			return nil, platform.UserError("Say what the room is for in up to 500 characters.")
		}
		if !slices.Contains([]string{"named", "open", "never"}, r.S("speaks")) {
			return nil, platform.UserError("Choose when the host speaks.")
		}
		if r.S("speaks") != "open" {
			r["every_min"] = int64(60)
		}
		if n := r.I("every_min"); n < 5 || n > 10080 {
			return nil, platform.UserError("Choose between 5 minutes and one week.")
		}
		var err error
		if r["quiet_from"], err = clockTime(c.F("quiet_from")); err != nil {
			return nil, err
		}
		if r["quiet_to"], err = clockTime(c.F("quiet_to")); err != nil {
			return nil, err
		}
		return r, s.house(db, c.WSID()).allowed(r.S("name"), r.S("about"))
	}
	// keeps says who looks after a room: its maker, and in open rooms the managers too.
	keeps := func(c *ctx, r Row) bool {
		return r.S("kind") != "own" && c.Can("editor") && (r.I("user_id") == c.UID() || r.S("kind") == "open" && c.Can("manager"))
	}
	a.Member("GET /app/rooms", "viewer", func(c *ctx) error { return c.Go("/app", "") })
	a.Member("GET /app/rooms/add", "editor", func(c *ctx) error {
		_, ps := people(db, c.WSID())
		return c.Render("roomform", Row{"Title": "New room", "Host": s.hostName(db, c.WSID()), "R": Row{"speaks": "named", "every_min": int64(60), "kind": "open"}, "People": ps, "Zone": s.house(db, c.WSID()).Zone})
	})
	a.Member("POST /app/rooms", "editor", func(c *ctx) error {
		if !s.agreed(db, c.WSID(), c.UID()) {
			return c.Go("/app/welcome", "Please read the house rules first.")
		}
		r, err := form(c)
		if err != nil {
			return err
		}
		if db.Int("SELECT COUNT(*) FROM rooms WHERE workspace_id=? AND kind<>'own'", c.WSID()) >= 300 {
			return platform.UserError("There is space for 300 rooms.")
		}
		r["kind"], r["workspace_id"], r["user_id"], r["created_at"] = "open", c.WSID(), c.UID(), platform.Now()
		if c.F("private") == "1" {
			r["kind"] = "private"
		}
		var id int64
		names, _ := people(db, c.WSID())
		invited := []int64{}
		if err := s.tx(func(t store) error {
			if id, err = t.Insert("rooms", r); err != nil || r.S("kind") == "open" {
				return err
			}
			for _, v := range append([]string{fmt.Sprint(c.UID())}, c.R.PostForm["who"]...) {
				if n := (Row{"n": v}).I("n"); names[n] != "" {
					if err := t.Run("INSERT OR IGNORE INTO seats(room_id,user_id,at) VALUES(?,?,?)", id, n, platform.Now()); err != nil {
						return err
					}
					if n != c.UID() {
						invited = append(invited, n)
					}
				}
			}
			return nil
		}); err != nil {
			return err
		}
		for _, n := range invited {
			a.Notify(n, "You have a seat in a private room", fmt.Sprintf("/app/rooms/%d", id))
		}
		s.tellAll(c.WSID())
		return c.Go(fmt.Sprintf("/app/rooms/%d", id), "The room is open.")
	})
	a.Member("GET /app/rooms/{id}", "viewer", func(c *ctx) error { return s.showRoom(c, keeps) })
	a.Member("GET /app/rooms/{id}/set", "editor", func(c *ctx) error {
		r, err := room(db, c.WSID(), c.UID(), c.ID("id"))
		if err != nil {
			return err
		}
		if !keeps(c, r) {
			return platform.ErrForbidden
		}
		_, ps := people(db, c.WSID())
		in := db.idsOf("SELECT user_id FROM seats WHERE room_id=?", r.I("id"))
		for _, p := range ps {
			p["In"] = in[p.I("id")]
		}
		return c.Render("roomform", Row{"Title": r.S("name"), "Host": s.hostName(db, c.WSID()), "R": r, "People": ps, "Zone": s.house(db, c.WSID()).Zone})
	})
	a.Member("POST /app/rooms/{id}/set", "editor", func(c *ctx) error {
		r, err := room(db, c.WSID(), c.UID(), c.ID("id"))
		if err != nil {
			return err
		}
		if !keeps(c, r) {
			return platform.ErrForbidden
		}
		n, err := form(c)
		if err != nil {
			return err
		}
		names, _ := people(db, c.WSID())
		added := []int64{}
		if err := s.tx(func(t store) error {
			if err := t.Run("UPDATE rooms SET name=?,about=?,speaks=?,every_min=?,quiet_from=?,quiet_to=? WHERE id=?", n["name"], n["about"], n["speaks"], n["every_min"], n["quiet_from"], n["quiet_to"], r.I("id")); err != nil || r.S("kind") != "private" {
				return err
			}
			want := map[int64]bool{r.I("user_id"): true}
			for _, v := range c.R.PostForm["who"] {
				if n := (Row{"n": v}).I("n"); names[n] != "" {
					want[n] = true
				}
			}
			have, err := t.All("SELECT user_id FROM seats WHERE room_id=?", r.I("id"))
			if err != nil {
				return err
			}
			for _, h := range have {
				if !want[h.I("user_id")] {
					if err := t.Run("DELETE FROM seats WHERE room_id=? AND user_id=?", r.I("id"), h.I("user_id")); err != nil {
						return err
					}
				}
				delete(want, h.I("user_id"))
			}
			for u := range want {
				if err := t.Run("INSERT OR IGNORE INTO seats(room_id,user_id,at) VALUES(?,?,?)", r.I("id"), u, platform.Now()); err != nil {
					return err
				}
				added = append(added, u)
			}
			return nil
		}); err != nil {
			return err
		}
		for _, n := range added {
			a.Notify(n, "You have a seat in a private room", fmt.Sprintf("/app/rooms/%d", r.I("id")))
		}
		s.tell(r.I("id"))
		return c.Go(fmt.Sprintf("/app/rooms/%d", r.I("id")), "Saved.")
	})
	a.Member("POST /app/rooms/{id}/{do}", "viewer", func(c *ctx) error {
		r, err := room(db, c.WSID(), c.UID(), c.ID("id"))
		if err != nil {
			return err
		}
		id := r.I("id")
		switch do := c.R.PathValue("do"); do {
		case "leave":
			if r.S("kind") != "private" {
				return platform.UserError("Only a private room can be left.")
			}
			if err := s.tx(func(t store) error {
				if err := t.Run("DELETE FROM seats WHERE room_id=? AND user_id=?", id, c.UID()); err != nil {
					return err
				}
				next := t.Int("SELECT user_id FROM seats WHERE room_id=? ORDER BY at,user_id LIMIT 1", id)
				if next == 0 {
					return t.Run("DELETE FROM rooms WHERE id=?", id)
				}
				return t.Run("UPDATE rooms SET user_id=? WHERE id=? AND user_id=?", next, id, c.UID())
			}); err != nil {
				return err
			}
			s.tell(id)
			return c.Go("/app", "You left the room. What it knew about you there is for you alone again.")
		case "close", "open", "delete":
			if !keeps(c, r) {
				return platform.ErrForbidden
			}
			if do == "delete" {
				if err := gone(db.Changed("DELETE FROM rooms WHERE id=?", id)); err != nil {
					return err
				}
				c.Audit("room.delete", c.R.PathValue("id"))
				s.tellAll(c.WSID())
				return c.Go("/app", "The room and everything written in it are gone.")
			}
			if _, err := db.Run("UPDATE rooms SET closed=? WHERE id=?", do == "close", id); err != nil {
				return err
			}
			s.tell(id)
			return c.Go(fmt.Sprintf("/app/rooms/%d", id), map[string]string{"close": "The room can be read, and nobody writes in it any more.", "open": "People can write again."}[do])
		case "clear": // a person empties their own corner
			if r.S("kind") != "own" {
				return platform.ErrForbidden
			}
			if err := s.tx(func(t store) error {
				if err := t.Run("UPDATE asks SET status='void' WHERE room_id=? AND status='asking'", id); err != nil {
					return err
				}
				for _, q := range []string{"DELETE FROM asks WHERE room_id=? AND status<>'void'", "DELETE FROM memories WHERE state='offered' AND message_id IN(SELECT id FROM messages WHERE room_id=?)", "DELETE FROM messages WHERE room_id=?"} {
					if err := t.Run(q, id); err != nil {
						return err
					}
				}
				return nil
			}); err != nil {
				return err
			}
			s.tell(id)
			return c.Go(fmt.Sprintf("/app/rooms/%d", id), "Your corner is empty. Memories you agreed to are still under “What it knows”.")
		}
		return platform.ErrNotFound
	})
	// what the host was given for its answers, word for word
	a.Member("GET /app/rooms/{id}/sent", "viewer", func(c *ctx) error {
		r, err := room(db, c.WSID(), c.UID(), c.ID("id"))
		if err != nil {
			return err
		}
		rs, err := db.All("SELECT * FROM asks WHERE room_id=? AND (kind<>'missed' OR user_id=?) ORDER BY id DESC LIMIT 60", r.I("id"), c.UID())
		if err != nil {
			return err
		}
		names, _ := people(db, c.WSID())
		for _, x := range rs {
			x["By"] = called(names, x.I("user_id"))
			ms := []agent.Message{}
			if json.Unmarshal([]byte(x.S("prompt")), &ms) == nil {
				x["Messages"] = ms
			}
		}
		hs, err := s.hears(db, r)
		if err != nil {
			return err
		}
		return c.Render("sent", Row{"Title": r.S("name"), "R": r, "Tab": "sent", "Rows": rs, "Hears": hs, "Host": s.hostName(db, c.WSID()), "Keeps": keeps(c, r), "Model": s.model(c.WSID()).Ready()})
	})
}

const page = 60

func (s *service) showRoom(c *ctx, keeps func(*ctx, Row) bool) error {
	db, ws, uid := database{s.a.DB}, c.WSID(), c.UID()
	r, err := room(db, ws, uid, c.ID("id"))
	if err != nil {
		return err
	}
	id := r.I("id")
	before := Row{"n": c.F("before")}.I("n")
	at := Row{"n": c.F("at")}.I("n")
	if at > 0 { // open the page around one message
		before = db.Int("SELECT COALESCE(MAX(id),0)+1 FROM (SELECT id FROM messages WHERE room_id=? AND id>=? ORDER BY id LIMIT 30)", id, at)
	}
	if before <= 0 {
		before = 1 << 60
	}
	ms, err := db.All("SELECT * FROM (SELECT g.*,(SELECT a.id FROM asks a WHERE a.answer_id=g.id LIMIT 1) AS ask,(SELECT a.why FROM asks a WHERE a.answer_id=g.id LIMIT 1) AS why FROM messages g WHERE g.room_id=? AND g.id<? ORDER BY g.id DESC LIMIT ?) ORDER BY id", id, before, page+1)
	if err != nil {
		return err
	}
	more := int64(0)
	if len(ms) > page {
		ms = ms[1:]
		more = ms[0].I("id")
	}
	names, ps := people(db, ws)
	host := s.hostName(db, ws)
	was := db.Int("SELECT message_id FROM seen WHERE room_id=? AND user_id=?", id, uid)
	if f := (Row{"n": c.F("was")}).I("n"); f > 0 {
		was = f
	}
	waiting := map[int64]Memory{}
	if os, err := s.memories(db, ws, "m.user_id=? AND m.state='offered' AND m.by_user=0 AND m.message_id>0 ORDER BY m.id", uid); err == nil {
		for _, m := range os {
			waiting[m.Message] = m
		}
	}
	zone, err := time.LoadLocation(c.User.S("timezone"))
	if err != nil {
		zone = time.UTC
	}
	out, day, last, fresh := []Line{}, "", int64(0), false
	for _, m := range ms {
		t := time.Unix(m.I("created_at"), 0).In(zone)
		l := Line{ID: m.I("id"), User: m.I("user_id"), Round: m.I("round_id"), Origin: m.S("origin"), Text: m.S("text"), State: m.S("state"), Reason: m.S("reason"), Time: t.Format("15:04"), Host: m.S("origin") != "person", Ask: m.I("ask"), Why: m.S("why")}
		l.Name, l.Mine = called(names, l.User), l.User == uid && !l.Host
		if l.Host {
			l.Name = host
		}
		if d := t.Format("Monday, 2 January"); d != day {
			l.Day, day = d, d
		}
		if !fresh && was > 0 && l.ID > was && !l.Mine {
			l.Fresh, fresh = true, true
		}
		if o, ok := waiting[l.ID]; ok && l.State == "shown" {
			l.Offer = &o
		}
		last = l.ID
		out = append(out, l)
	}
	if last > 0 && at == 0 && c.F("before") == "" {
		_, _ = db.Run("INSERT INTO seen(room_id,user_id,message_id) VALUES(?,?,?) ON CONFLICT(room_id,user_id) DO UPDATE SET message_id=MAX(message_id,excluded.message_id)", id, uid, last)
	}
	d := Row{"Title": r.S("name"), "R": r, "Tab": "talk", "Lines": out, "More": more, "Was": was, "At": at, "Host": host, "Keeps": keeps(c, r), "Write": s.mayWrite(db, c, r) == nil, "Model": s.model(ws).Ready(), "Fresh": fresh}
	if err := s.mayWrite(db, c, r); err != nil {
		d["WhyNot"] = err.Error()
	}
	if !s.agreed(db, ws, uid) {
		d["Join"] = true
	}
	if a, _ := db.One("SELECT * FROM asks WHERE room_id=? AND kind='answer' ORDER BY id DESC LIMIT 1", id); a != nil && !slices.Contains([]string{"done", "dropped"}, a.S("status")) {
		a["Mine"] = a.I("user_id") == uid
		d["Ask"] = a
	}
	if r.S("kind") == "private" {
		in := db.idsOf("SELECT user_id FROM seats WHERE room_id=?", id)
		ps = slices.DeleteFunc(ps, func(p Row) bool { return !in[p.I("id")] })
	}
	if r.S("kind") != "own" {
		d["People"] = ps
	}
	hs, err := s.hears(db, r)
	if err != nil {
		return err
	}
	// what belongs to this room first, then the newest
	slices.SortStableFunc(hs, func(a, b Memory) int {
		if (a.Scope == Everyone) != (b.Scope == Everyone) {
			if b.Scope == Everyone {
				return -1
			}
			return 1
		}
		return int(b.ID - a.ID)
	})
	d["Knows"], d["Count"] = hs[:min(len(hs), 4)], len(hs)
	if d["Rounds"], err = db.All("SELECT id,title,kind,closes_at FROM rounds WHERE room_id=? AND status='open' ORDER BY id DESC", id); err != nil {
		return err
	}
	return c.Render("room", d)
}
