package app

import (
	"fmt"
	"slices"

	"github.com/imranbru99/nomi-ai-alternative-source-code/internal/platform"
)

var reasons = []string{"unkind", "spam", "private things of others", "sexual content", "something else"}

func decide(t store, ws, by, about int64, action, reason string) error {
	_, err := t.Insert("decisions", Row{"workspace_id": ws, "user_id": by, "about": about, "action": action, "reason": reason, "created_at": platform.Now()})
	return err
}

var power = map[string]int{"viewer": 1, "editor": 2, "manager": 3, "owner": 4}

func (s *service) careRoutes() {
	a, db := s.a, s.a.DB
	a.Member("GET /app/messages/{id}/report", "viewer", func(c *ctx) error {
		m, err := db.One("SELECT g.*,r.name AS room,r.kind FROM messages g JOIN rooms r ON r.id=g.room_id WHERE g.id=? AND g.state='shown' AND r.workspace_id=? AND "+opens, c.ID("id"), c.WSID(), c.UID())
		if err != nil {
			return err
		}
		if m == nil {
			return platform.ErrNotFound
		}
		names, _ := people(db, c.WSID())
		m["Name"] = called(names, m.I("user_id"))
		if m.S("origin") != "person" {
			m["Name"] = s.hostName(db, c.WSID())
		}
		return c.Render("report", Row{"Title": "Report a message", "M": m, "Reasons": reasons})
	})
	a.Member("POST /app/messages/{id}/report", "viewer", func(c *ctx) error {
		if !slices.Contains(reasons, c.F("reason")) {
			return platform.UserError("Choose a reason.")
		}
		if len([]rune(c.F("note"))) > 500 {
			return platform.UserError("Keep the note under 500 characters.")
		}
		var in int64
		if err := s.tx(func(t store) error {
			m, err := t.One("SELECT g.* FROM messages g JOIN rooms r ON r.id=g.room_id WHERE g.id=? AND g.state='shown' AND r.workspace_id=? AND "+opens, c.ID("id"), c.WSID(), c.UID())
			if err != nil {
				return err
			}
			if m == nil {
				return platform.ErrNotFound
			}
			in = m.I("room_id")
			about := m.I("user_id")
			if m.S("origin") != "person" {
				about = 0
			}
			return t.Run("INSERT OR IGNORE INTO reports(workspace_id,message_id,user_id,about,reason,note,text,created_at) VALUES(?,?,?,?,?,?,?,?)", c.WSID(), m.I("id"), c.UID(), about, c.F("reason"), c.F("note"), m.S("text"), platform.Now())
		}); err != nil {
			return err
		}
		ms, _ := db.All("SELECT user_id FROM members WHERE workspace_id=? AND role IN('manager','owner') AND user_id<>?", c.WSID(), c.UID())
		for _, m := range ms {
			a.Notify(m.I("user_id"), "A message was reported", "/app/care")
		}
		return c.Go(fmt.Sprintf("/app/rooms/%d#end", in), "Thank you. The managers see this message and your note.")
	})
	a.Member("GET /app/care", "manager", func(c *ctx) error {
		rs, err := db.All("SELECT p.*,g.state,r.name AS room FROM reports p LEFT JOIN messages g ON g.id=p.message_id LEFT JOIN rooms r ON r.id=g.room_id AND r.kind='open' WHERE p.workspace_id=? ORDER BY p.id DESC LIMIT 100", c.WSID())
		if err != nil {
			return err
		}
		names, ps := people(db, c.WSID())
		host := s.hostName(db, c.WSID())
		for _, r := range rs {
			r["By"], r["About"] = called(names, r.I("user_id")), called(names, r.I("about"))
			r["Can"] = false
			if r.I("about") == 0 {
				r["About"] = host + ", the host"
			}
		}
		ds, err := db.All("SELECT * FROM decisions WHERE workspace_id=? ORDER BY id DESC LIMIT 200", c.WSID())
		if err != nil {
			return err
		}
		for _, d := range ds {
			d["By"], d["About"] = called(names, d.I("user_id")), called(names, d.I("about"))
			if d.I("about") == 0 {
				d["About"] = host + ", the host"
			}
		}
		can := []Row{}
		for _, p := range ps {
			if power[p.S("role")] < power[c.Role] && p.I("id") != c.UID() {
				p["Until"] = db.Int("SELECT until FROM mutes WHERE workspace_id=? AND user_id=? AND until>?", c.WSID(), p.I("id"), platform.Now())
				can = append(can, p)
			}
		}
		return c.Render("reports", Row{"Title": "Care", "Reports": rs, "Decisions": ds, "People": can})
	})
	reason := func(c *ctx) (string, error) {
		r := c.F("reason")
		if n := len([]rune(r)); n < 3 || n > 300 {
			return "", platform.UserError("Give a reason of 3 to 300 characters. The person concerned can read it.")
		}
		return r, nil
	}
	// A report ends with a decision. The copy of the message that came with it is erased then.
	a.Member("POST /app/care/reports/{id}/{do}", "manager", func(c *ctx) error {
		why, err := reason(c)
		if err != nil {
			return err
		}
		do := c.R.PathValue("do")
		if do != "hide" && do != "leave" {
			return platform.ErrNotFound
		}
		var in int64
		if err := s.tx(func(t store) error {
			r, err := t.One("SELECT * FROM reports WHERE id=? AND workspace_id=?", c.ID("id"), c.WSID())
			if err != nil {
				return err
			}
			if r == nil {
				return platform.ErrNotFound
			}
			if r.I("about") == c.UID() {
				return platform.UserError("This is about you, so somebody else decides.")
			}
			if do == "hide" {
				if role, _ := t.One("SELECT role FROM members WHERE workspace_id=? AND user_id=?", c.WSID(), r.I("about")); role.S("role") == "owner" && c.Role != "owner" {
					return platform.ErrForbidden
				}
				in = t.Int("SELECT room_id FROM messages WHERE id=?", r.I("message_id"))
				if err := withdraw(t, r.I("message_id"), "hidden", ""); err != nil && err != platform.ErrNotFound {
					return err
				}
				if err := t.Run("DELETE FROM memories WHERE message_id=? AND state='offered'", r.I("message_id")); err != nil {
					return err
				}
			}
			if err := t.Run("DELETE FROM reports WHERE message_id=? AND workspace_id=?", r.I("message_id"), c.WSID()); err != nil {
				return err
			}
			return decide(t, c.WSID(), c.UID(), r.I("about"), map[string]string{"hide": "message hidden", "leave": "message left as it is"}[do], why)
		}); err != nil {
			return err
		}
		if in != 0 {
			s.tell(in)
		}
		return c.Go("/app/care", "Decided and noted.")
	})
	a.Member("POST /app/care/people/{id}/{do}", "manager", func(c *ctx) error {
		why, err := reason(c)
		if err != nil {
			return err
		}
		id, do := c.ID("id"), c.R.PathValue("do")
		hours := Row{"n": c.F("hours")}.I("n")
		if do == "mute" && !slices.Contains([]int64{1, 24, 168, 720}, hours) {
			return platform.UserError("Choose how long.")
		}
		if err := s.tx(func(t store) error {
			m, err := t.One("SELECT role FROM members WHERE workspace_id=? AND user_id=?", c.WSID(), id)
			if err != nil {
				return err
			}
			if m == nil {
				return platform.ErrNotFound
			}
			if power[m.S("role")] >= power[c.Role] {
				return platform.ErrForbidden
			}
			switch do {
			case "mute":
				if err := t.Run("INSERT INTO mutes(workspace_id,user_id,until) VALUES(?,?,?) ON CONFLICT(workspace_id,user_id) DO UPDATE SET until=excluded.until", c.WSID(), id, platform.Now()+hours*3600); err != nil {
					return err
				}
				return decide(t, c.WSID(), c.UID(), id, fmt.Sprintf("muted for %d hours", hours), why)
			case "unmute":
				if err := gone(t.Changed("DELETE FROM mutes WHERE workspace_id=? AND user_id=?", c.WSID(), id)); err != nil {
					return err
				}
				return decide(t, c.WSID(), c.UID(), id, "may write again", why)
			case "remove":
				if err := decide(t, c.WSID(), c.UID(), id, "removed from the group", why); err != nil {
					return err
				}
				return gone(t.Changed("DELETE FROM members WHERE workspace_id=? AND user_id=?", c.WSID(), id))
			}
			return platform.ErrNotFound
		}); err != nil {
			return err
		}
		if do == "remove" {
			c.Audit("team.remove", c.R.PathValue("id"))
		} else {
			a.Notify(id, "A manager made a decision that concerns you", "/app/welcome#decisions")
		}
		s.tellAll(c.WSID())
		return c.Go("/app/care", "Decided and noted.")
	})
}
