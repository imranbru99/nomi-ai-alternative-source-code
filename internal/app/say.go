package app

import (
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/imranbru99/nomi-ai-alternative-source-code/internal/platform"
)

// mayWrite says why a person cannot write in a room, or nothing.
func (s *service) mayWrite(db reader, c *ctx, r Row) error {
	switch {
	case !s.agreed(db, c.WSID(), c.UID()):
		return platform.UserError("Read and accept the house rules first. They are under Welcome.")
	case r.B("closed"):
		return platform.UserError("This room is closed. It can still be read.")
	case r.S("kind") != "own" && c.Role == "viewer":
		return platform.UserError("Your role is reading only. A manager can change it.")
	}
	if u := db.Int("SELECT until FROM mutes WHERE workspace_id=? AND user_id=?", c.WSID(), c.UID()); u > platform.Now() && r.S("kind") != "own" {
		return platform.UserError("A manager muted you in the rooms until " + time.Unix(u, 0).UTC().Format("2 January 15:04") + " UTC. The reason is under Rules.")
	}
	return nil
}

// put stores a message of a person or a sentence that the host says by rule.
func put(t store, room, uid int64, origin, text string, round int64) (int64, error) {
	return t.Insert("messages", Row{"room_id": room, "user_id": uid, "origin": origin, "text": text, "low": strings.ToLower(text), "round_id": round, "created_at": platform.Now()})
}

const nature = "I am software. I am not a person, I have no feelings, and nobody is typing for me. My answers come from a language model and from a few fixed rules, and they can be wrong. What I may remember about you is on the page “What it knows”."

// say stores what a person writes and decides whether the host answers.
func (s *service) say(c *ctx, id int64, text string) (int64, error) {
	ws, uid := c.WSID(), c.UID()
	text = strings.TrimSpace(strings.ToValidUTF8(strings.ReplaceAll(text, "\r", ""), ""))
	if len(words(text)) == 0 && strings.TrimSpace(hidden.Replace(text)) == "" {
		return 0, platform.UserError("Write something first.")
	}
	if len([]rune(text)) > 4000 {
		return 0, platform.UserError("One message has room for 4,000 characters.")
	}
	if !s.a.Allow(fmt.Sprintf("say:%d", uid), 60, time.Minute) {
		return 0, platform.UserError("That was a lot at once. Please wait a moment.")
	}
	ready := s.model(ws).Ready()
	var mid int64
	err := s.tx(func(t store) error {
		r, err := room(t, ws, uid, id)
		if err != nil {
			return err
		}
		if err := s.mayWrite(t, c, r); err != nil {
			return err
		}
		h := s.house(t, ws)
		if err := h.allowed(text); err != nil {
			return err
		}
		host := s.hostName(t, ws)
		called := mentions(text, host) || r.S("kind") == "own"
		if called && courting.MatchString(hidden.Replace(text)) {
			return noCourting
		}
		if mid, err = put(t, id, uid, "person", text, 0); err != nil {
			return err
		}
		if err := t.Run("INSERT INTO seen(room_id,user_id,message_id) VALUES(?,?,?) ON CONFLICT(room_id,user_id) DO UPDATE SET message_id=MAX(message_id,excluded.message_id)", id, uid, mid); err != nil {
			return err
		}
		if inDanger(text) { // software does not answer this, and nothing is offered for keeping
			return nil
		}
		if err := s.offer(t, ws, uid, mid, text); err != nil {
			return err
		}
		if called && asksNature.MatchString(text) {
			_, err := put(t, id, 0, "rule", nature, 0)
			return err
		}
		last := t.Int("SELECT MAX(COALESCE((SELECT MAX(created_at) FROM messages WHERE room_id=?1 AND origin='host'),0),COALESCE((SELECT MAX(created_at) FROM asks WHERE room_id=?1 AND kind='answer' AND status IN('waiting','asking','void')),0))", id)
		yes, why := speaks(r, called, strings.ContainsAny(text, "?？؟"), last, platform.Now(), h.local(time.Now()).Format("15:04"))
		if !yes || !ready {
			return nil
		}
		return ask(t, ws, id, uid, mid, why)
	})
	if err != nil {
		return 0, err
	}
	nudge(s.wake)
	s.tell(id)
	return mid, nil
}

// offer notes one thing that the writer may want to have remembered. It counts only after a yes.
func (s *service) offer(t store, ws, uid, mid int64, text string) error {
	if t.Int("SELECT offers FROM joined WHERE workspace_id=? AND user_id=?", ws, uid) == 0 {
		return nil
	}
	x, tieTo, ok := offered(text)
	low := strings.ToLower(x)
	if !ok || t.Int("SELECT COUNT(*) FROM memories WHERE workspace_id=? AND user_id=? AND low=?", ws, uid, low) > 0 || t.Int("SELECT COUNT(*) FROM memories WHERE workspace_id=? AND user_id=? AND state='offered'", ws, uid) >= 20 {
		return nil
	}
	now := platform.Now()
	id, err := t.Insert("memories", Row{"workspace_id": ws, "user_id": uid, "scope": OnlyMe, "text": x, "low": low, "message_id": mid, "state": "offered", "created_at": now, "updated_at": now})
	if err != nil {
		return err
	}
	d := Draft{Text: x}
	switch tieTo.Kind {
	case "topic":
		d.Topics = []string{tieTo.Name}
	case "place":
		d.Places = []string{tieTo.Name}
	}
	return tie(t, ws, id, uid, d)
}

// care answers a text that reads as if its writer may be in danger. It is shown at once and kept nowhere: not in
// the room, not in a log, not for managers. The writer can still decide to send it.
func (s *service) care(c *ctx, back, text string) error {
	c.W.Header().Set("Cache-Control", "no-store")
	return c.Render("care", Row{"Title": "Before this goes on", "Help": s.house(s.a.DB, c.WSID()).help(), "Back": back, "Action": c.R.URL.Path, "Text": text})
}

// withdraw takes a message away. Answers that repeated it go with it, through the rules of the database.
func withdraw(t store, id int64, state, reason string) error {
	return gone(t.Changed("UPDATE messages SET text='',low='',state=?,reason=? WHERE id=? AND state='shown'", state, reason, id))
}

// Missed is what happened in a room since a person last looked, counted by rules.
type Missed struct {
	Total     int
	Writers   []Row
	Questions []Line
	Named     []Line
	Topics    []string
	Rounds    []Row
	Since     int64
}

func (s *service) missed(db reader, r Row, uid, since int64) (Missed, error) {
	m := Missed{Since: since}
	ws := r.I("workspace_id")
	ms, err := db.All("SELECT * FROM (SELECT * FROM messages WHERE room_id=? AND id>? AND state='shown' ORDER BY id DESC LIMIT 2000) ORDER BY id", r.I("id"), since)
	if err != nil {
		return m, err
	}
	names, ps := people(db, ws)
	host, me := s.hostName(db, ws), names[uid]
	first := ""
	if f := strings.Fields(me); len(f) > 0 {
		first = f[0]
	}
	n, topics := map[int64]int{}, map[string]int{}
	for _, x := range ms {
		if x.I("user_id") == uid && x.S("origin") == "person" {
			continue
		}
		m.Total++
		l := Line{ID: x.I("id"), Name: called(names, x.I("user_id")), Text: platform.Trunc(240, x.S("text")), Host: x.S("origin") != "person"}
		if l.Host {
			l.Name = host
		} else {
			n[x.I("user_id")]++
			for _, w := range telling(x.S("text")) {
				if len([]rune(w)) >= 5 {
					topics[w]++
				}
			}
			if strings.ContainsAny(x.S("text"), "?？؟") {
				m.Questions = append(m.Questions, l)
			}
		}
		if mentions(x.S("text"), me) || first != "" && named(x.S("text"), first, ps) {
			m.Named = append(m.Named, l)
		}
	}
	m.Questions = m.Questions[max(0, len(m.Questions)-8):]
	m.Named = m.Named[max(0, len(m.Named)-8):]
	for u, k := range n {
		m.Writers = append(m.Writers, Row{"Name": called(names, u), "N": k})
	}
	slices.SortFunc(m.Writers, func(a, b Row) int {
		if d := b.I("N") - a.I("N"); d != 0 {
			return int(d)
		}
		return strings.Compare(a.S("Name"), b.S("Name"))
	})
	for w, k := range topics {
		if k > 1 {
			m.Topics = append(m.Topics, w)
		}
	}
	slices.SortFunc(m.Topics, func(a, b string) int {
		if d := topics[b] - topics[a]; d != 0 {
			return d
		}
		return strings.Compare(a, b)
	})
	m.Topics = m.Topics[:min(len(m.Topics), 8)]
	m.Rounds, err = db.All("SELECT id,title,status FROM rounds WHERE room_id=? AND (status='open' OR id IN(SELECT round_id FROM messages WHERE room_id=? AND id>?)) ORDER BY id DESC LIMIT 10", r.I("id"), r.I("id"), since)
	return m, err
}

func like(s string) string {
	return "%" + strings.NewReplacer(`\`, `\\`, "%", `\%`, "_", `\_`).Replace(strings.ToLower(s)) + "%"
}

func (s *service) sayRoutes() {
	a, db := s.a, s.a.DB
	a.Member("POST /app/rooms/{id}/say", "viewer", func(c *ctx) error {
		id := c.ID("id")
		if _, err := room(db, c.WSID(), c.UID(), id); err != nil {
			return err
		}
		text := c.F("text")
		if inDanger(text) && c.F("sure") != "1" {
			return s.care(c, fmt.Sprintf("/app/rooms/%d#end", id), text)
		}
		if _, err := s.say(c, id, text); err != nil {
			return err
		}
		return c.Go(fmt.Sprintf("/app/rooms/%d?was=%s#end", id, c.F("was")), "")
	})
	a.Member("POST /app/messages/{id}/take", "viewer", func(c *ctx) error {
		var in, n int64
		if err := s.tx(func(t store) error {
			m, err := t.One("SELECT g.* FROM messages g JOIN rooms r ON r.id=g.room_id WHERE g.id=? AND r.workspace_id=? AND g.user_id=? AND g.origin='person' AND "+opens, c.ID("id"), c.WSID(), c.UID(), c.UID())
			if err != nil {
				return err
			}
			if m == nil {
				return platform.ErrNotFound
			}
			in = m.I("room_id")
			if err := withdraw(t, m.I("id"), "taken", ""); err != nil {
				return err
			}
			n, err = t.Changed("DELETE FROM memories WHERE message_id=? AND (state='offered' OR ?)", m.I("id"), c.F("keep") != "1")
			return err
		}); err != nil {
			return err
		}
		s.tell(in)
		msg := "Taken back."
		if n > 0 {
			msg = "Taken back, together with what was remembered from it."
		}
		return c.Go(fmt.Sprintf("/app/rooms/%d#end", in), msg)
	})
	a.Member("GET /app/rooms/{id}/missed", "viewer", func(c *ctx) error {
		r, err := room(db, c.WSID(), c.UID(), c.ID("id"))
		if err != nil {
			return err
		}
		since := db.Int("SELECT message_id FROM seen WHERE room_id=? AND user_id=?", r.I("id"), c.UID())
		if v := c.F("since"); v != "" {
			since = Row{"n": v}.I("n")
		}
		m, err := s.missed(db, r, c.UID(), since)
		if err != nil {
			return err
		}
		x, _ := db.One("SELECT * FROM asks WHERE room_id=? AND user_id=? AND kind='missed' ORDER BY id DESC LIMIT 1", r.I("id"), c.UID())
		return c.Render("missed", Row{"Title": r.S("name"), "R": r, "Tab": "missed", "M": m, "Ask": x, "Host": s.hostName(db, c.WSID()), "Model": s.model(c.WSID()).Ready()})
	})
	a.Member("POST /app/rooms/{id}/missed", "viewer", func(c *ctx) error {
		if !s.model(c.WSID()).Ready() {
			return noModel
		}
		r, err := room(db, c.WSID(), c.UID(), c.ID("id"))
		if err != nil {
			return err
		}
		since := Row{"n": c.F("since")}.I("n")
		if db.Int("SELECT COUNT(*) FROM messages WHERE room_id=? AND id>? AND state='shown'", r.I("id"), since) == 0 {
			return platform.UserError("There is nothing new to sum up.")
		}
		n, err := db.Changed("INSERT OR IGNORE INTO asks(workspace_id,room_id,user_id,kind,message_id,why,created_at) VALUES(?,?,?,'missed',?,'You asked for a summary.',?)", c.WSID(), r.I("id"), c.UID(), since, platform.Now())
		if err != nil {
			return err
		}
		if n == 0 {
			return platform.UserError("A summary is on its way already.")
		}
		nudge(s.wake)
		return c.Go(fmt.Sprintf("/app/rooms/%d/missed?since=%d", r.I("id"), since), "")
	})
	a.Member("GET /app/search", "viewer", func(c *ctx) error {
		q := c.F("q")
		d := Row{"Title": "Search", "Q": q}
		if len([]rune(q)) >= 2 && len([]rune(q)) <= 100 {
			// one place for the rule who may see what: the same conditions as in the rooms and lists themselves
			ms, err := db.All("SELECT g.id,g.room_id,g.user_id,g.origin,g.text,g.created_at,r.name AS room FROM messages g JOIN rooms r ON r.id=g.room_id WHERE r.workspace_id=? AND g.state='shown' AND g.low LIKE ? ESCAPE '\\' AND "+opens+" ORDER BY g.id DESC LIMIT 50", c.WSID(), like(q), c.UID())
			if err != nil {
				return err
			}
			names, _ := people(db, c.WSID())
			for _, m := range ms {
				m["Name"] = called(names, m.I("user_id"))
				if m.S("origin") != "person" {
					m["Name"] = s.hostName(db, c.WSID())
				}
				m["Text"] = around(m.S("text"), q)
			}
			mem, err := s.memories(db, c.WSID(), "m.low LIKE ? ESCAPE '\\' AND "+may+" ORDER BY m.id DESC LIMIT 50", like(q), c.UID(), c.UID())
			if err != nil {
				return err
			}
			d["Messages"], d["Memories"], d["Asked"] = ms, mem, true
		} else if q != "" {
			d["Short"] = true
		}
		return c.Render("search", d)
	})
}

// around cuts a text near the first place where it holds what was looked for. It compares rune by rune, because
// lower case can change the length of a text.
func around(text, q string) string {
	t, k := []rune(text), []rune(strings.ToLower(q))
	if len(t) <= 220 {
		return text
	}
	at := 0
	for i := range t {
		if strings.HasPrefix(strings.ToLower(string(t[i:min(len(t), i+len(k)+2)])), string(k)) {
			at = i
			break
		}
	}
	from, to := max(0, at-80), min(len(t), max(0, at-80)+220)
	out := string(t[from:to])
	if from > 0 {
		out = "… " + out
	}
	if to < len(t) {
		out += " …"
	}
	return out
}
