package app

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/imranbru99/nomi-ai-alternative-source-code/internal/platform"
	"github.com/imranbru99/nomi-ai-alternative-source-code/web"
)

func TestQuiet(t *testing.T) {
	for _, x := range []struct {
		from, to, now string
		want          bool
	}{{"22:00", "07:00", "23:10", true}, {"22:00", "07:00", "06:59", true}, {"22:00", "07:00", "07:00", false}, {"22:00", "07:00", "12:00", false}, {"12:00", "14:00", "13:00", true}, {"12:00", "14:00", "14:00", false}, {"", "", "03:00", false}, {"08:00", "08:00", "08:00", false}} {
		if got := quiet(x.from, x.to, x.now); got != x.want {
			t.Errorf("quiet(%s, %s, %s) = %v", x.from, x.to, x.now, got)
		}
	}
}

func TestSpeaks(t *testing.T) {
	r := Row{"kind": "open", "speaks": "open", "every_min": int64(60), "quiet_from": "22:00", "quiet_to": "07:00"}
	for _, x := range []struct {
		name            string
		called, ask     bool
		last, now       int64
		clock, override string
		want            bool
	}{
		{"open question", false, true, 0, 10000, "12:00", "", true},
		{"no question", false, false, 0, 10000, "12:00", "", false},
		{"too soon", false, true, 9000, 10000, "12:00", "", false},
		{"quiet hours", false, true, 0, 10000, "23:00", "", false},
		{"called in quiet hours", true, false, 9999, 10000, "23:00", "", true},
		{"named only", false, true, 0, 10000, "12:00", "named", false},
		{"never, even when called", true, true, 0, 10000, "12:00", "never", false},
	} {
		q := Row{}
		for k, v := range r {
			q[k] = v
		}
		if x.override != "" {
			q["speaks"] = x.override
		}
		if got, why := speaks(q, x.called, x.ask, x.last, x.now, x.clock); got != x.want || why == "" {
			t.Errorf("%s: %v, %q", x.name, got, why)
		}
	}
}

func TestOffered(t *testing.T) {
	for in, want := range map[string]string{
		"I collect old glaze recipes.":                  "Collects old glaze recipes",
		"Hi all! I'm learning to graft apple trees now": "Is learning to graft apple trees",
		"I live in Kiln Lane, near the gate":            "Lives in Kiln Lane",
		"I love silent films because they are quiet":    "Likes silent films",
		"I love you":                       "",
		"I like it":                        "",
		"Do I like tea?":                   "",
		"I would like tea":                 "",
		"I don't like tea":                 "",
		"I play therapy games":             "",
		"I love my church":                 "",
		"I am learning about my diabetes":  "",
		"I collect medi\u200bcation boxes": "",
		"Somebody said I collect":          "",
		"I play the piano on Sundays and the flute at night": "Plays piano on Sundays",
	} {
		if got, _, _ := offered(in); got != want {
			t.Errorf("offered(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestGuards(t *testing.T) {
	for in, want := range map[string]bool{"I am an AI host.": false, "I am a human, just like you": true, "I'm really sad when you go": true, "I miss you all": true, "Come back soon!": true, "I miss half of the picture": false, "Please don't leave me": true, "I am glad to help with the kiln": false, "I\u200b am human": true} {
		if got := pretending.MatchString(hidden.Replace(in)); got != want {
			t.Errorf("pretending(%q) = %v", in, got)
		}
	}
	for in, want := range map[string]bool{"Are you a real person?": true, "Sam, are you human": true, "Do you have feelings?": true, "Are you there on Friday?": false} {
		if got := asksNature.MatchString(in); got != want {
			t.Errorf("asksNature(%q) = %v", in, got)
		}
	}
	if !inDanger("I want to kill myself") || inDanger("This bug kills me") {
		t.Error("danger")
	}
	if (House{}).allowed("send nudes") == nil || (House{}).allowed("sexual harassment is reported to Mahin") != nil {
		t.Error("content rules")
	}
	if (House{Words: []string{"foo bar"}}).allowed("FOO  bar!") == nil {
		t.Error("words of the house")
	}
}

func TestClean(t *testing.T) {
	names := map[int64]string{1: "Olivia Owner"}
	for in, want := range map[string]string{
		"Sam: On Saturday.":                          "On Saturday.",
		"“On Saturday.”":                             "On Saturday.",
		"On Saturday.\nOlivia Owner: Thanks!\nSam: ": "On Saturday.",
		`{"text":"On Saturday."}`:                    "On Saturday.",
		`{"broken": `:                                "",
		"  \n ":                                      "",
		"I am a real person.":                        "",
		"Kiss me!":                                   "",
		"On\x00 Saturday\x07.":                       "On Saturday.",
	} {
		got, err := clean(House{}, "Sam", names, in)
		if got != want || (want == "") != (err != nil) {
			t.Errorf("clean(%q) = %q, %v", in, got, err)
		}
	}
	if got, _ := clean(House{}, "Sam", names, strings.Repeat("Ein Satz. ", 900)); len([]rune(got)) > 2000 || !strings.HasSuffix(got, ".") {
		t.Error("long answers are cut at a sentence")
	}
}

func TestAround(t *testing.T) {
	// İ grows and Ⱥ changes its length in lower case
	s := strings.Repeat("İȺ ", 200) + "the hidden kiln" + strings.Repeat(" ẞ", 200)
	got := around(s, "KILN")
	if !strings.Contains(got, "kiln") || !strings.HasPrefix(got, "… ") || strings.ContainsRune(got, '\uFFFD') {
		t.Errorf("around: %q", got)
	}
	if around("short", "x") != "short" {
		t.Error("short texts stay")
	}
}

func TestRepeats(t *testing.T) {
	names := map[int64]string{1: "Priya Nair"}
	for _, x := range []struct {
		a, m string
		want bool
	}{{"She likes to climb.", "Goes climbing", true}, {"Ask Priya.", "Priya Nair collects recipes", false}, {"Tea is ready.", "Collects recipes", false}, {"他喜欢登山。", "喜欢登山", true}, {"Nothing here.", "喜欢登山", false}} {
		if got := repeats(x.a, x.m, names); got != x.want {
			t.Errorf("repeats(%q, %q) = %v", x.a, x.m, got)
		}
	}
}

func TestChart(t *testing.T) {
	ms := []Memory{}
	for i := range 80 {
		ms = append(ms, Memory{ID: int64(i), User: int64(i%9 + 1), Name: "P", Scope: Everyone, Ties: []Tie{{Kind: "topic", Name: "T", Low: strings.Repeat("t", i+1)}}})
	}
	ds, _, more := chart(ms, 1, "")
	if len(ds) != mapDots || more != 80+9-mapDots {
		t.Errorf("%d dots, %d more", len(ds), more)
	}
	for _, d := range ds {
		if d.X < 0 || d.X > mapW || d.Y < 0 || d.TY > mapH {
			t.Errorf("outside the map: %+v", d)
		}
	}
	if !ds[0].Me {
		t.Error("the reader stands in the middle")
	}
}

func fresh(t *testing.T) (*service, int64, int64) {
	t.Helper()
	dir := t.TempDir()
	a, err := platform.New(platform.Config{DataDir: dir}, Brand, web.FS)
	if err != nil {
		t.Fatal(err)
	}
	bg, stop := context.WithCancel(context.Background())
	t.Cleanup(func() { stop(); time.Sleep(50 * time.Millisecond); _ = a.DB.Close() })
	if err := Setup(bg, a); err != nil {
		t.Fatal(err)
	}
	if err := a.SeedDemo(Seed); err != nil {
		t.Fatal(err)
	}
	ws := a.DB.Int("SELECT id FROM workspaces WHERE name='Demo workspace'")
	return &service{a: a, bg: bg, wake: make(chan struct{}, 1)}, ws, a.DB.Int("SELECT id FROM users WHERE email='owner@demo.test'")
}

func TestHears(t *testing.T) {
	s, ws, olivia := fresh(t)
	rooms, _ := s.a.DB.All("SELECT * FROM rooms WHERE workspace_id=?", ws)
	for _, r := range rooms {
		ms, err := s.hears(s.a.DB, r)
		if err != nil || len(ms) == 0 {
			t.Fatal(err, len(ms))
		}
		for _, m := range ms {
			mine := r.S("kind") == "own" && m.User == r.I("user_id")
			if !(m.Scope == Everyone || m.Scope == ThisRoom && m.Room == r.I("id") || mine) {
				t.Errorf("%s hears %q (%s of %s)", r.S("name"), m.Text, m.Scope, m.Name)
			}
		}
	}
	if s.a.DB.Int("SELECT COUNT(*) FROM memories WHERE user_id=? AND scope='me' AND state='kept'", olivia) == 0 {
		t.Error("the test needs a private memory")
	}
}

func TestWeekly(t *testing.T) {
	s, ws, _ := fresh(t)
	n := func() int64 {
		return s.a.DB.Int("SELECT COUNT(*) FROM rounds WHERE workspace_id=? AND kind='question'", ws)
	}
	// Auckland is a day ahead of UTC in the evening: 1 March 2026 is a Sunday
	if _, err := s.a.DB.Run("UPDATE house SET zone='Pacific/Auckland',weekday=1,week_done='' WHERE workspace_id=?", ws); err != nil {
		t.Fatal(err)
	}
	was := n()
	s.weekly(time.Date(2026, 3, 1, 9, 0, 0, 0, time.UTC))
	if n() != was {
		t.Error("it is still Sunday in Auckland")
	}
	s.weekly(time.Date(2026, 3, 1, 12, 0, 0, 0, time.UTC))
	s.weekly(time.Date(2026, 3, 1, 13, 0, 0, 0, time.UTC))
	if n() != was+1 {
		t.Errorf("one question on Monday, got %d", n()-was)
	}
	if s.a.DB.Int("SELECT COUNT(DISTINCT title) FROM rounds WHERE kind='question' AND workspace_id=?", ws) != 2 {
		t.Error("the next card is a different one")
	}
}

func TestLeaving(t *testing.T) {
	s, ws, olivia := fresh(t)
	db := s.a.DB
	theo := db.Int("SELECT id FROM users WHERE email='theo@demo.test'")
	if db.Int("SELECT COUNT(*) FROM messages WHERE text LIKE 'Theo might be%'") != 1 {
		t.Fatal("the answer that repeats a memory of Theo is missing")
	}
	if _, err := db.Run("DELETE FROM members WHERE workspace_id=? AND user_id=?", ws, theo); err != nil {
		t.Fatal(err)
	}
	for q, want := range map[string]int64{
		"SELECT COUNT(*) FROM memories WHERE user_id=?":               0,
		"SELECT COUNT(*) FROM ties WHERE user_id=?":                   0,
		"SELECT COUNT(*) FROM rooms WHERE kind='own' AND user_id=?":   0,
		"SELECT COUNT(*) FROM interests WHERE user_id=?":              0,
		"SELECT COUNT(*) FROM entries WHERE user_id=?":                0,
		"SELECT COUNT(*) FROM intros WHERE ? IN(a,b)":                 0,
		"SELECT COUNT(*) FROM messages WHERE user_id=? AND text=''":   0,
		"SELECT COUNT(*) FROM messages WHERE ? AND text LIKE 'Theo%'": 0,
	} {
		if got := db.Int(q, theo); got != want {
			t.Errorf("%s = %d", q, got)
		}
	}
	// the owner of a private room leaves: the room goes to somebody who sits in it
	party := db.Int("SELECT id FROM rooms WHERE kind='private' AND workspace_id=?", ws)
	host := db.Int("SELECT user_id FROM rooms WHERE id=?", party)
	if _, err := db.Run("DELETE FROM members WHERE workspace_id=? AND user_id=?", ws, host); err != nil {
		t.Fatal(err)
	}
	if now := db.Int("SELECT user_id FROM rooms WHERE id=?", party); now == host || now == 0 {
		t.Error("the private room has no keeper")
	}
	if _, err := db.Run("DELETE FROM members WHERE workspace_id=?", ws); err != nil {
		t.Fatal(err)
	}
	if db.Int("SELECT COUNT(*) FROM rooms WHERE kind<>'open' AND workspace_id=?", ws) != 0 {
		t.Error("rooms without anybody are gone")
	}
	_ = olivia
}

func TestSeed(t *testing.T) {
	s, ws, _ := fresh(t)
	h := s.house(s.a.DB, ws)
	for _, q := range []string{"SELECT text FROM messages WHERE state='shown'", "SELECT text FROM memories", "SELECT text FROM cards", "SELECT title FROM shelf", "SELECT text||' '||answer||' '||wrong AS text FROM quizcards"} {
		rs, err := s.a.DB.All(q)
		if err != nil {
			t.Fatal(err)
		}
		for _, r := range rs {
			for k := range r {
				if err := h.allowed(r.S(k)); err != nil || inDanger(r.S(k)) {
					t.Errorf("%q: %v", r.S(k), err)
				}
			}
		}
	}
}
