package app

import (
	"encoding/json"
	"fmt"
	"slices"
	"strings"

	"github.com/imranbru99/nomi-ai-alternative-source-code/internal/platform"
)

// Sheet describes the host. It is material in a request and can never change the rules above it.
type Sheet struct {
	N      int64    `json:"-"`
	Role   string   `json:"role"`
	Manner string   `json:"manner"`
	Likes  []string `json:"likes_to_talk_about"`
	Knows  []string `json:"knows"`
	Avoids []string `json:"does_not"`
	Lines  []string `json:"sample_lines"`
}

func (d Sheet) material(name string) map[string]any {
	return map[string]any{"name": name, "what": "an AI host, which is software", "role": d.Role, "manner": d.Manner, "likes_to_talk_about": d.Likes, "knows": d.Knows, "does_not": d.Avoids, "sample_lines": d.Lines}
}

var firstSheet = Sheet{Role: "Keeps a friendly house", Manner: "Warm, brief and curious. Answers first, then asks one short question at most.", Likes: []string{"What people make and collect"}, Avoids: []string{"Gives medical, legal or financial advice"}, Lines: []string{"Good question. I only know half of the answer."}}

func (s *service) sheet(db reader, ws int64) (string, Sheet) {
	r, _ := db.One("SELECT h.name,h.n,s.doc FROM hosts h JOIN sheets s ON s.workspace_id=h.workspace_id AND s.n=h.n WHERE h.workspace_id=?", ws)
	if r == nil {
		d := firstSheet
		d.N = 1
		return "Sam", d
	}
	d := Sheet{}
	_ = json.Unmarshal([]byte(r.S("doc")), &d)
	d.N = r.I("n")
	return r.S("name"), d
}

func (d Sheet) check(h House, name string) error {
	n := len(words(name))
	switch {
	case n == 0 || n > 3 || len([]rune(name)) > 30:
		return platform.UserError("Give the host a name of one to three words.")
	case len([]rune(d.Role)) > 200 || len([]rune(d.Manner)) > 1000:
		return platform.UserError("Keep the role under 200 characters and the manner under 1,000.")
	}
	all := []string{name, d.Role, d.Manner}
	for _, x := range [][]string{d.Likes, d.Knows, d.Avoids, d.Lines} {
		if len(x) > 20 {
			return platform.UserError("At most 20 lines in each list.")
		}
		for _, y := range x {
			if len([]rune(y)) > 300 {
				return platform.UserError("Keep each line under 300 characters.")
			}
			all = append(all, y)
		}
	}
	for _, x := range all {
		if pretending.MatchString(hidden.Replace(x)) {
			return platform.UserError("The host is software. It cannot be described as a person or as somebody with feelings.")
		}
		if courting.MatchString(hidden.Replace(x)) || romance.MatchString(hidden.Replace(x)) {
			return platform.UserError("The host is only friendly. Romance has no place in its sheet.")
		}
	}
	return h.allowed(all...)
}

func (s *service) saveSheet(t store, ws, uid int64, name, note string, d Sheet) (int64, error) {
	name = strings.Join(strings.Fields(name), " ")
	if err := d.check(s.house(t, ws), name); err != nil {
		return 0, err
	}
	b, err := json.Marshal(d)
	if err != nil {
		return 0, err
	}
	n := t.Int("SELECT COALESCE(MAX(n),0)+1 FROM sheets WHERE workspace_id=?", ws)
	if _, err := t.Insert("sheets", Row{"workspace_id": ws, "n": n, "doc": string(b), "note": platform.Trunc(200, note), "user_id": uid, "created_at": platform.Now()}); err != nil {
		return 0, err
	}
	return n, t.Run("INSERT INTO hosts(workspace_id,name,n) VALUES(?,?,?) ON CONFLICT(workspace_id) DO UPDATE SET name=excluded.name,n=excluded.n", ws, name, n)
}

// differs lists what one version of the sheet has that the other has not.
func differs(a, b Sheet) []Row {
	out := []Row{}
	one := func(k, x, y string) {
		if x != y {
			out = append(out, Row{"K": k, "Old": x, "New": y})
		}
	}
	one("Role", a.Role, b.Role)
	one("Manner", a.Manner, b.Manner)
	for _, l := range []struct {
		k    string
		x, y []string
	}{{"Likes to talk about", a.Likes, b.Likes}, {"Knows", a.Knows, b.Knows}, {"Does not", a.Avoids, b.Avoids}, {"Sample lines", a.Lines, b.Lines}} {
		for _, v := range l.x {
			if !slices.Contains(l.y, v) {
				out = append(out, Row{"K": l.k, "Old": v, "New": ""})
			}
		}
		for _, v := range l.y {
			if !slices.Contains(l.x, v) {
				out = append(out, Row{"K": l.k, "Old": "", "New": v})
			}
		}
	}
	return out
}

func (s *service) houseRoutes() {
	a, db := s.a, s.a.DB
	a.Member("GET /app/host", "viewer", func(c *ctx) error {
		name, d := s.sheet(db, c.WSID())
		vs, err := db.All("SELECT s.*,u.name AS by_name FROM sheets s LEFT JOIN users u ON u.id=s.user_id WHERE s.workspace_id=? ORDER BY s.n DESC LIMIT 100", c.WSID())
		if err != nil {
			return err
		}
		names, _ := people(db, c.WSID())
		for i, v := range vs {
			v["By"] = called(names, v.I("user_id"))
			x, y := Sheet{}, Sheet{}
			_ = json.Unmarshal([]byte(v.S("doc")), &y)
			if i+1 < len(vs) {
				_ = json.Unmarshal([]byte(vs[i+1].S("doc")), &x)
				v["Diff"] = differs(x, y)
			}
		}
		b, _ := json.MarshalIndent(d.material(name), "", "  ")
		return c.Render("host", Row{"Title": name + ", the host", "Name": name, "D": d, "Versions": vs, "Likes": strings.Join(d.Likes, "\n"), "Knows": strings.Join(d.Knows, "\n"), "Avoids": strings.Join(d.Avoids, "\n"), "Lines": strings.Join(d.Lines, "\n"), "Rules": manners, "Material": string(b), "Write": c.Can("manager"), "Edit": c.Can("manager") && c.F("edit") == "1", "Model": s.model(c.WSID()).Ready()})
	})
	a.Member("POST /app/host", "manager", func(c *ctx) error {
		d := Sheet{Role: c.F("role"), Manner: c.F("manner"), Likes: rows(c.F("likes")), Knows: rows(c.F("knows")), Avoids: rows(c.F("avoids")), Lines: rows(c.F("lines"))}
		if err := s.tx(func(t store) error {
			_, err := s.saveSheet(t, c.WSID(), c.UID(), c.F("name"), c.F("note"), d)
			return err
		}); err != nil {
			return err
		}
		c.Audit("host.sheet", "")
		return c.Go("/app/host", "Saved as a new version. It is used from the next answer on.")
	})
	a.Member("POST /app/host/{n}/back", "manager", func(c *ctx) error {
		if err := s.tx(func(t store) error {
			r, err := t.One("SELECT * FROM sheets WHERE workspace_id=? AND n=?", c.WSID(), c.ID("n"))
			if err != nil {
				return err
			}
			if r == nil {
				return platform.ErrNotFound
			}
			d := Sheet{}
			if err := json.Unmarshal([]byte(r.S("doc")), &d); err != nil {
				return err
			}
			_, err = s.saveSheet(t, c.WSID(), c.UID(), s.hostName(t, c.WSID()), fmt.Sprintf("Back to version %d", c.ID("n")), d)
			return err
		}); err != nil {
			return err
		}
		return c.Go("/app/host", "Brought back as a new version.")
	})
	a.Member("GET /app/house", "manager", func(c *ctx) error {
		h := s.house(db, c.WSID())
		return c.Render("house", Row{"Title": "House", "H": h, "Help": h.help(), "Words": strings.Join(h.Words, "\n"), "Rooms": openRooms(db, c.WSID()), "Agreed": db.Int("SELECT COUNT(*) FROM joined WHERE workspace_id=? AND rules_n>=?", c.WSID(), h.RulesN), "Members": db.Int("SELECT COUNT(*) FROM members WHERE workspace_id=?", c.WSID())})
	})
	a.Member("POST /app/house", "manager", func(c *ctx) error {
		rules, about, help := strings.Join(rows(c.F("rules")), "\n"), c.F("about"), c.F("help")
		day, in := Row{"n": c.F("weekday")}.I("n"), Row{"n": c.F("room")}.I("n")
		switch {
		case rules == "" || len([]rune(rules)) > 4000:
			return platform.UserError("Write at least one house rule, and at most 4,000 characters.")
		case len([]rune(about)) > 1000 || len([]rune(help)) > 1000:
			return platform.UserError("Keep each text under 1,000 characters.")
		case day < -1 || day > 6:
			return platform.UserError("Choose a day of the week.")
		case day >= 0 && db.Int("SELECT COUNT(*) FROM rooms WHERE id=? AND workspace_id=? AND kind='open'", in, c.WSID()) == 0:
			return platform.UserError("Choose an open room for the question of the week.")
		case !zoneOK(c.F("zone")):
			return platform.UserError("Write a time zone like Europe/Berlin or UTC.")
		}
		if err := s.tx(func(t store) error {
			h := s.house(t, c.WSID())
			n := h.RulesN
			if rules != h.Rules {
				n++ // everyone reads and accepts them again
			}
			return t.Run("INSERT INTO house(workspace_id,about,rules,rules_n,help,words,zone,weekday,week_room,week_done) VALUES(?1,?2,?3,?4,?5,?6,?7,?8,?9,'') ON CONFLICT(workspace_id) DO UPDATE SET about=?2,rules=?3,rules_n=?4,help=?5,words=?6,zone=?7,weekday=?8,week_room=?9", c.WSID(), about, rules, n, help, strings.Join(list(c.F("words")), "\n"), c.F("zone"), day, in)
		}); err != nil {
			return err
		}
		c.Audit("house.change", "")
		return c.Go("/app/house", "Saved. If the rules changed, everyone is asked to accept them again before writing.")
	})
	a.Member("GET /app/welcome", "viewer", func(c *ctx) error {
		h := s.house(db, c.WSID())
		ds, err := db.All("SELECT * FROM decisions WHERE workspace_id=? AND about=? ORDER BY id DESC LIMIT 50", c.WSID(), c.UID())
		if err != nil {
			return err
		}
		return c.Render("welcome", Row{"Title": "Welcome to " + c.WS.S("name"), "H": h, "Agreed": s.agreed(db, c.WSID(), c.UID()), "Host": s.hostName(db, c.WSID()), "Help": h.help(), "Decisions": ds, "Rooms": openRooms(db, c.WSID()), "First": db.Int("SELECT COUNT(*) FROM joined WHERE workspace_id=? AND user_id=?", c.WSID(), c.UID()) == 0, "Nature": nature})
	})
	a.Member("POST /app/welcome", "viewer", func(c *ctx) error {
		if c.F("adult") != "1" || c.F("rules") != "1" {
			return platform.UserError("Tick both boxes: you are an adult, and you accept the house rules.")
		}
		hello := Row{"n": c.F("hello")}.I("n")
		if err := s.tx(func(t store) error {
			h := s.house(t, c.WSID())
			first, err := t.Changed("INSERT OR IGNORE INTO joined(workspace_id,user_id,rules_n,offers,at) VALUES(?,?,?,?,?)", c.WSID(), c.UID(), h.RulesN, c.F("offers") == "1", platform.Now())
			if err != nil {
				return err
			}
			if err := t.Run("UPDATE joined SET rules_n=? WHERE workspace_id=? AND user_id=?", h.RulesN, c.WSID(), c.UID()); err != nil {
				return err
			}
			if _, err := corner(t, c.WSID(), c.UID()); err != nil || first == 0 || hello == 0 {
				return err
			}
			if t.Int("SELECT COUNT(*) FROM rooms WHERE id=? AND workspace_id=? AND kind='open' AND closed=0", hello, c.WSID()) == 0 {
				return nil
			}
			_, err = put(t, hello, 0, "rule", "Welcome, "+c.User.S("name")+". Good to have you here.", 0)
			return err
		}); err != nil {
			return err
		}
		if hello != 0 {
			s.tell(hello)
			return c.Go(fmt.Sprintf("/app/rooms/%d#end", hello), "Come in.")
		}
		return c.Go("/app", "Come in.")
	})
}

func openRooms(db reader, ws int64) []Row {
	rs, _ := db.All("SELECT id,name FROM rooms WHERE workspace_id=? AND kind='open' AND closed=0 ORDER BY id", ws)
	return rs
}
