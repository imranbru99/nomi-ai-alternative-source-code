package app

import (
	"encoding/json"
	"fmt"
	"log/slog"
	"math/rand/v2"
	"slices"
	"strings"
	"time"

	"github.com/imranbru99/nomi-ai-alternative-source-code/internal/platform"
)

// Rounds run by rules and never need a model.
const (
	Question = "question" // everyone answers one question
	Tales    = "tales"    // two truths and a tale: the others guess the tale
	Quiz     = "quiz"     // the group's own questions
	Vote     = "vote"     // choose a book, a film or an outing
)

var roundNames = map[string]string{Question: "Question round", Tales: "Two truths and a tale", Quiz: "Quiz", Vote: "Vote"}

// Item is one question or one choice of a round. Right is the place of the right answer.
type Item struct {
	Text    string   `json:"text"`
	Choices []string `json:"choices,omitempty"`
	Right   int      `json:"right,omitempty"`
	Why     string   `json:"why,omitempty"`
}

// Entry is what one person gave to a round.
type Entry struct {
	Text  string   `json:"text,omitempty"`
	Tales []string `json:"tales,omitempty"`
	Tale  int      `json:"tale,omitempty"`
	Picks []int    `json:"picks,omitempty"`
}

func parse[T any](s string) T {
	var v T
	_ = json.Unmarshal([]byte(s), &v)
	return v
}

func pack(v any) string { b, _ := json.Marshal(v); return string(b) }

// open starts a round and says so in its room.
func (s *service) openRound(t store, r Row, uid int64, kind string, days int64, title string, items []Item) (int64, error) {
	if t.Int("SELECT COUNT(*) FROM rounds WHERE room_id=? AND status='open'", r.I("id")) >= 5 {
		return 0, platform.UserError("Five rounds are open in this room. Let one end first.")
	}
	now := platform.Now()
	id, err := t.Insert("rounds", Row{"workspace_id": r.I("workspace_id"), "room_id": r.I("id"), "user_id": uid, "kind": kind, "title": title, "doc": pack(items), "closes_at": now + days*86400, "created_at": now})
	if err != nil {
		return 0, err
	}
	_, err = put(t, r.I("id"), 0, "rule", roundNames[kind]+": "+title, id)
	return id, err
}

// card takes the question that has rested longest.
func card(t store, ws int64) (string, error) {
	c, err := t.One("SELECT id,text FROM cards WHERE workspace_id=? ORDER BY COALESCE(used_at,0),id LIMIT 1", ws)
	if err != nil {
		return "", err
	}
	if c == nil {
		return "", platform.UserError("Write some question cards first, or type a question.")
	}
	return c.S("text"), t.Run("UPDATE cards SET used_at=? WHERE id=?", platform.Now(), c.I("id"))
}

// score lists what a round has come to.
type score struct {
	Name  string
	N     int
	Of    int
	Share int
}

// result counts a round. Before it is closed nobody sees it, so that nobody follows the crowd.
func (s *service) result(db reader, r Row, names map[int64]string) ([]score, error) {
	es, err := db.All("SELECT * FROM entries WHERE round_id=? ORDER BY id", r.I("id"))
	if err != nil {
		return nil, err
	}
	items, out := parse[[]Item](r.S("doc")), []score{}
	switch r.S("kind") {
	case Vote:
		n := make([]int, len(items))
		for _, e := range es {
			for _, p := range parse[Entry](e.S("doc")).Picks {
				if p >= 0 && p < len(n) {
					n[p]++
				}
			}
		}
		for i, x := range items {
			out = append(out, score{Name: x.Text, N: n[i], Of: len(es)})
		}
	case Quiz:
		for _, e := range es {
			k := 0
			for i, p := range parse[Entry](e.S("doc")).Picks {
				if i < len(items) && p == items[i].Right {
					k++
				}
			}
			out = append(out, score{Name: called(names, e.I("user_id")), N: k, Of: len(items)})
		}
	case Tales: // a point for each tale found, and one for each person who believed yours
		pts := map[int64]int{}
		for _, e := range es {
			pts[e.I("user_id")] += 0
			ms, err := db.All("SELECT user_id,val FROM marks WHERE entry_id=?", e.I("id"))
			if err != nil {
				return nil, err
			}
			for _, m := range ms {
				if int(m.I("val")) == parse[Entry](e.S("doc")).Tale {
					pts[m.I("user_id")]++
				} else {
					pts[e.I("user_id")]++
				}
			}
		}
		for u, k := range pts {
			out = append(out, score{Name: called(names, u), N: k})
		}
	}
	top := 1
	for _, x := range out {
		top = max(top, x.N, x.Of)
	}
	for i := range out {
		out[i].Share = out[i].N * 100 / top
	}
	slices.SortStableFunc(out, func(a, b score) int {
		if a.N != b.N {
			return b.N - a.N
		}
		return strings.Compare(a.Name, b.Name)
	})
	return out, nil
}

// closeRound ends a round and tells the room how it went.
func (s *service) closeRound(t store, id int64) error {
	n, err := t.Changed("UPDATE rounds SET status='closed',closes_at=MIN(closes_at,?) WHERE id=? AND status='open'", platform.Now(), id)
	if err != nil || n == 0 { // somebody else was faster
		return err
	}
	r, err := t.One("SELECT * FROM rounds WHERE id=?", id)
	if err != nil {
		return err
	}
	names, _ := people(t, r.I("workspace_id"))
	sc, err := s.result(t, r, names)
	if err != nil {
		return err
	}
	n = t.Int("SELECT COUNT(*) FROM entries WHERE round_id=?", id)
	msg := fmt.Sprintf("“%s” is over. ", r.S("title"))
	best := []string{}
	for _, x := range sc {
		if x.N > 0 && x.N == sc[0].N {
			best = append(best, x.Name)
		}
	}
	switch {
	case n == 0:
		msg += "Nobody took part this time, and that is fine."
	case r.S("kind") == Question:
		msg += fmt.Sprintf("Answers to read: %d.", n)
	case len(best) == 0:
		msg += "There is no winner."
	case r.S("kind") == Vote:
		msg += "Most votes: " + strings.Join(best, ", ") + "."
	default:
		msg += "Most points: " + strings.Join(best, ", ") + "."
	}
	_, err = put(t, r.I("room_id"), 0, "rule", msg, id)
	return err
}

func (s *service) closeRounds() {
	rs, _ := s.a.DB.All("SELECT id,room_id FROM rounds WHERE status='open' AND closes_at<=? LIMIT 100", platform.Now())
	for _, r := range rs {
		if err := s.tx(func(t store) error { return s.closeRound(t, r.I("id")) }); err != nil {
			slog.Error("round not closed", "round", r.I("id"), "err", err)
			continue
		}
		s.tell(r.I("room_id"))
	}
}

// weekly opens the question of the week in every group that wants one, once on its day.
func (s *service) weekly(now time.Time) {
	hs, _ := s.a.DB.All("SELECT workspace_id FROM house WHERE weekday>=0")
	for _, x := range hs {
		ws := x.I("workspace_id")
		var in int64
		err := s.tx(func(t store) error {
			h := s.house(t, ws)
			day := h.local(now)
			if int64(day.Weekday()) != h.Weekday || day.Format("2006-01-02") == h.WeekDone {
				return nil
			}
			if err := t.Run("UPDATE house SET week_done=? WHERE workspace_id=?", day.Format("2006-01-02"), ws); err != nil {
				return err
			}
			r, err := t.One("SELECT * FROM rooms WHERE id=? AND workspace_id=? AND kind='open' AND closed=0", h.WeekRoom, ws)
			if err != nil || r == nil {
				return err
			}
			q, err := card(t, ws)
			if err != nil {
				return nil // no cards yet
			}
			if _, err = s.openRound(t, r, 0, Question, 6, q, []Item{{Text: q}}); err != nil {
				if isUser(err) {
					return nil
				}
				return err
			}
			in = r.I("id")
			return nil
		})
		if err != nil {
			slog.Error("question of the week not opened", "workspace", ws, "err", err)
		}
		if in != 0 {
			s.tell(in)
		}
	}
}

func (s *service) roundRoutes() {
	a, db := s.a, s.a.DB
	load := func(t reader, c *ctx) (Row, Row, error) {
		r, err := t.One("SELECT * FROM rounds WHERE id=? AND workspace_id=?", c.ID("id"), c.WSID())
		if err != nil {
			return nil, nil, err
		}
		if r == nil {
			return nil, nil, platform.ErrNotFound
		}
		rm, err := room(t, c.WSID(), c.UID(), r.I("room_id"))
		return r, rm, err
	}
	a.Member("GET /app/rounds", "viewer", func(c *ctx) error {
		rs, err := db.All("SELECT o.*,r.name AS room,(SELECT COUNT(*) FROM entries e WHERE e.round_id=o.id) AS n,(SELECT COUNT(*) FROM entries e WHERE e.round_id=o.id AND e.user_id=?) AS mine FROM rounds o JOIN rooms r ON r.id=o.room_id WHERE o.workspace_id=? AND "+opens+" ORDER BY o.status='open' DESC,o.id DESC LIMIT 100", c.UID(), c.WSID(), c.UID())
		if err != nil {
			return err
		}
		for _, r := range rs {
			r["Kind"] = roundNames[r.S("kind")]
		}
		return c.Render("rounds", Row{"Title": "Rounds", "Rows": rs, "Write": c.Can("editor"), "Rooms": s.roomsOf(db, c.WSID(), c.UID(), false), "In": Row{"n": c.F("room")}.I("n"),
			"Cards": db.Int("SELECT COUNT(*) FROM cards WHERE workspace_id=?", c.WSID()), "Quiz": db.Int("SELECT COUNT(*) FROM quizcards WHERE workspace_id=?", c.WSID()), "Shelf": db.Int("SELECT COUNT(*) FROM shelf WHERE workspace_id=?", c.WSID())})
	})
	a.Member("POST /app/rounds", "editor", func(c *ctx) error {
		kind, days, title := c.F("kind"), Row{"n": c.F("days")}.I("n"), strings.Join(strings.Fields(c.F("title")), " ")
		if roundNames[kind] == "" {
			return platform.UserError("Choose a kind of round.")
		}
		if days < 1 || days > 30 {
			return platform.UserError("A round lasts between 1 and 30 days.")
		}
		if len([]rune(title)) > 300 {
			return platform.UserError("Keep the title under 300 characters.")
		}
		if inDanger(title) {
			return s.care(c, "/app/rounds", title)
		}
		var id, in int64
		if err := s.tx(func(t store) error {
			r, err := room(t, c.WSID(), c.UID(), Row{"n": c.F("room")}.I("n"))
			if err != nil {
				return platform.UserError("Choose a room.")
			}
			if r.S("kind") == "own" {
				return platform.UserError("A round needs more than one person. Choose another room.")
			}
			if err := s.mayWrite(t, c, r); err != nil {
				return err
			}
			if err := s.house(t, c.WSID()).allowed(title); err != nil {
				return err
			}
			items := []Item{}
			switch kind {
			case Question:
				if title == "" {
					if title, err = card(t, c.WSID()); err != nil {
						return err
					}
				}
				items = append(items, Item{Text: title})
			case Tales:
				if title == "" {
					title = "Which of my three sentences is not true?"
				}
			case Quiz:
				qs, err := t.All("SELECT * FROM quizcards WHERE workspace_id=? ORDER BY RANDOM() LIMIT 5", c.WSID())
				if err != nil {
					return err
				}
				if len(qs) == 0 {
					return platform.UserError("Write some quiz questions first.")
				}
				for _, q := range qs {
					ch := keep([]string{q.S("answer"), q.S("wrong"), q.S("also")})
					rand.Shuffle(len(ch), func(i, j int) { ch[i], ch[j] = ch[j], ch[i] })
					items = append(items, Item{Text: q.S("text"), Choices: ch, Right: slices.Index(ch, strings.TrimSpace(q.S("answer"))), Why: q.S("why")})
				}
				if title == "" {
					title = fmt.Sprintf("Questions from this group: %d", len(items))
				}
			case Vote:
				want := c.F("shelf")
				xs, err := t.All("SELECT title,by,kind FROM shelf WHERE workspace_id=? AND (?='' OR kind=?) ORDER BY id DESC LIMIT 12", c.WSID(), want, want)
				if err != nil {
					return err
				}
				if len(xs) < 2 {
					return platform.UserError("Put at least two titles of this kind on the shelf first.")
				}
				for _, x := range xs {
					n := x.S("title")
					if x.S("by") != "" {
						n += ", " + x.S("by")
					}
					items = append(items, Item{Text: n})
				}
				if title == "" {
					title = "What shall we do together next?"
				}
			}
			in = r.I("id")
			id, err = s.openRound(t, r, c.UID(), kind, days, title, items)
			return err
		}); err != nil {
			return err
		}
		s.tell(in)
		return c.Go(fmt.Sprintf("/app/rounds/%d", id), "The round is open.")
	})
	a.Member("GET /app/rounds/{id}", "viewer", func(c *ctx) error {
		r, rm, err := load(db, c)
		if err != nil {
			return err
		}
		names, _ := people(db, c.WSID())
		items := parse[[]Item](r.S("doc"))
		es, err := db.All("SELECT * FROM entries WHERE round_id=? ORDER BY id", r.I("id"))
		if err != nil {
			return err
		}
		closed := r.S("status") == "closed"
		d := Row{"Title": r.S("title"), "R": r, "Kind": roundNames[r.S("kind")], "Room": rm, "Closed": closed, "N": len(es), "By": called(names, r.I("user_id")), "Write": s.mayWrite(db, c, rm) == nil, "Host": s.hostName(db, c.WSID()), "End": !closed && (r.I("user_id") == c.UID() || c.Can("manager"))}
		if r.I("user_id") == 0 {
			d["By"] = d["Host"]
		}
		rows := []Row{}
		for _, e := range es {
			x := parse[Entry](e.S("doc"))
			mine := e.I("user_id") == c.UID()
			if mine {
				d["Mine"] = x
			}
			row := Row{"id": e.I("id"), "Name": called(names, e.I("user_id")), "Mine": mine, "E": x, "Guess": int64(-1)}
			if m, _ := db.One("SELECT val FROM marks WHERE entry_id=? AND user_id=?", e.I("id"), c.UID()); m != nil {
				row["Guess"] = m.I("val")
			}
			rows = append(rows, row)
		}
		// Answers to a question can be read after giving one, or when the round is over.
		switch r.S("kind") {
		case Question:
			if closed || d["Mine"] != nil {
				d["Entries"] = rows
			}
		case Tales:
			for _, x := range rows { // the tale itself stays hidden until the end
				if !closed && !x["Mine"].(bool) {
					e := x["E"].(Entry)
					e.Tale = -1
					x["E"] = e
				}
			}
			d["Entries"] = rows
		}
		if !closed {
			for i := range items {
				items[i].Right, items[i].Why = -1, ""
			}
		} else if d["Scores"], err = s.result(db, r, names); err != nil {
			return err
		}
		d["Items"] = items
		return c.Render("round", d)
	})
	a.Member("POST /app/rounds/{id}", "viewer", func(c *ctx) error {
		text := c.F("text") + " " + c.F("a") + " " + c.F("b") + " " + c.F("c")
		if inDanger(text) && c.F("sure") != "1" {
			return s.care(c, "/app/rounds/"+c.R.PathValue("id"), c.F("text"))
		}
		if err := s.tx(func(t store) error {
			r, rm, err := load(t, c)
			if err != nil {
				return err
			}
			if err := s.mayWrite(t, c, rm); err != nil {
				return err
			}
			if r.S("status") != "open" || r.I("closes_at") <= platform.Now() {
				return platform.UserError("This round is over.")
			}
			h, items, e := s.house(t, c.WSID()), parse[[]Item](r.S("doc")), Entry{}
			switch r.S("kind") {
			case Question:
				e.Text = c.F("text")
				if e.Text == "" || len([]rune(e.Text)) > 1000 {
					return platform.UserError("Write an answer of up to 1,000 characters.")
				}
				if err := h.allowed(e.Text); err != nil {
					return err
				}
			case Tales:
				e.Tales, e.Tale = []string{c.F("a"), c.F("b"), c.F("c")}, int(Row{"n": c.F("tale")}.I("n"))
				if e.Tale < 0 || e.Tale > 2 {
					return platform.UserError("Mark the sentence that is not true.")
				}
				for _, x := range e.Tales {
					if x == "" || len([]rune(x)) > 200 {
						return platform.UserError("Write three sentences of up to 200 characters.")
					}
				}
				if err := h.allowed(e.Tales...); err != nil {
					return err
				}
				if t.Int("SELECT COUNT(*) FROM marks m JOIN entries e ON e.id=m.entry_id WHERE e.round_id=? AND e.user_id=?", r.I("id"), c.UID()) > 0 {
					return platform.UserError("Somebody has guessed already, so your sentences stay as they are.")
				}
			case Quiz:
				if t.Int("SELECT COUNT(*) FROM entries WHERE round_id=? AND user_id=?", r.I("id"), c.UID()) > 0 {
					return platform.UserError("You gave your answers already.")
				}
				for i, x := range items {
					v := c.F(fmt.Sprintf("q%d", i))
					n := Row{"n": v}.I("n")
					if v == "" || n < 0 || int(n) >= len(x.Choices) {
						return platform.UserError("Answer every question. A guess is fine.")
					}
					e.Picks = append(e.Picks, int(n))
				}
			case Vote:
				_ = c.R.ParseForm()
				for _, v := range c.R.PostForm["pick"] {
					n := int(Row{"n": v}.I("n"))
					if n >= 0 && n < len(items) && !slices.Contains(e.Picks, n) {
						e.Picks = append(e.Picks, n)
					}
				}
				if len(e.Picks) == 0 {
					return platform.UserError("Choose at least one.")
				}
			}
			return t.Run("INSERT INTO entries(round_id,user_id,doc,at) VALUES(?,?,?,?) ON CONFLICT(round_id,user_id) DO UPDATE SET doc=excluded.doc", r.I("id"), c.UID(), pack(e), platform.Now())
		}); err != nil {
			return err
		}
		return c.Go("/app/rounds/"+c.R.PathValue("id"), "Noted.")
	})
	a.Member("POST /app/rounds/{id}/{do}", "viewer", func(c *ctx) error {
		var in int64
		msg := ""
		if err := s.tx(func(t store) error {
			r, rm, err := load(t, c)
			if err != nil {
				return err
			}
			switch c.R.PathValue("do") {
			case "guess":
				if err := s.mayWrite(t, c, rm); err != nil {
					return err
				}
				v := Row{"n": c.F("tale")}.I("n")
				if r.S("status") != "open" || r.S("kind") != Tales || c.F("tale") == "" || v < 0 || v > 2 {
					return platform.UserError("Choose one of the three sentences while the round is open.")
				}
				n, err := t.Changed("INSERT OR IGNORE INTO marks(entry_id,user_id,val) SELECT id,?,? FROM entries WHERE id=? AND round_id=? AND user_id<>?", c.UID(), v, Row{"n": c.F("entry")}.I("n"), r.I("id"), c.UID())
				if err == nil && n == 0 {
					err = platform.UserError("One guess for each person.")
				}
				msg = "Your guess is noted."
				return err
			case "back": // a person takes their entry out again
				if r.S("kind") == Quiz && r.S("status") == "open" {
					return platform.UserError("Answers of a quiz can be taken out when it is over.")
				}
				msg = "Taken out."
				return gone(t.Changed("DELETE FROM entries WHERE round_id=? AND user_id=?", r.I("id"), c.UID()))
			case "end":
				if r.I("user_id") != c.UID() && !c.Can("manager") {
					return platform.ErrForbidden
				}
				in, msg = r.I("room_id"), "The round is over."
				return s.closeRound(t, r.I("id"))
			}
			return platform.ErrNotFound
		}); err != nil {
			return err
		}
		if in != 0 {
			s.tell(in)
		}
		return c.Go("/app/rounds/"+c.R.PathValue("id"), msg)
	})
}

func zoneOK(z string) bool {
	if z == "" || z == "Local" {
		return false
	}
	_, err := time.LoadLocation(z)
	return err == nil
}
