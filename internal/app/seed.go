package app

import (
	"fmt"
	"strings"

	"github.com/imranbru99/nomi-ai-alternative-source-code/internal/platform"
)

// table shows the way into the house: rooms, and what waits for this person.
func (s *service) table(c *ctx) (string, Row, error) {
	db, ws, uid := s.a.DB, c.WSID(), c.UID()
	if !s.agreed(db, ws, uid) {
		h := s.house(db, ws)
		return "welcome", Row{"Title": "Welcome to " + c.WS.S("name"), "H": h, "Agreed": false, "Host": s.hostName(db, ws), "Help": h.help(), "Rooms": openRooms(db, ws), "First": db.Int("SELECT COUNT(*) FROM joined WHERE workspace_id=? AND user_id=?", ws, uid) == 0, "Nature": nature}, nil
	}
	if err := s.tx(func(t store) error { _, err := corner(t, ws, uid); return err }); err != nil {
		return "", nil, err
	}
	rs := s.roomsOf(db, ws, uid, true)
	names, _ := people(db, ws)
	host := s.hostName(db, ws)
	for _, r := range rs {
		if m, _ := db.One("SELECT user_id,origin,text FROM messages WHERE room_id=? AND state='shown' ORDER BY id DESC LIMIT 1", r.I("id")); m != nil {
			r["Last"], r["By"] = platform.Trunc(110, m.S("text")), called(names, m.I("user_id"))
			if m.S("origin") != "person" {
				r["By"] = host
			}
		}
	}
	rounds, err := db.All("SELECT o.id,o.title,o.kind,o.closes_at,r.name AS room FROM rounds o JOIN rooms r ON r.id=o.room_id WHERE o.workspace_id=? AND o.status='open' AND "+opens+" AND NOT EXISTS(SELECT 1 FROM entries e WHERE e.round_id=o.id AND e.user_id=?) ORDER BY o.closes_at LIMIT 5", ws, uid, uid)
	if err != nil {
		return "", nil, err
	}
	for _, r := range rounds {
		r["Kind"] = roundNames[r.S("kind")]
	}
	counts := func(scope string) int64 {
		return db.Int("SELECT COUNT(*) FROM memories WHERE workspace_id=? AND user_id=? AND grp=0 AND state='kept' AND scope=?", ws, uid, scope)
	}
	return "desk", Row{"Title": c.WS.S("name"), "Rooms": rs, "Rounds": rounds, "Host": host, "Model": s.model(ws).Ready(),
		"Me": counts(OnlyMe), "Room": counts(ThisRoom), "All": counts(Everyone),
		"Offers":  db.Int("SELECT COUNT(*) FROM memories WHERE workspace_id=? AND user_id=? AND grp=0 AND state='offered'", ws, uid),
		"Held":    db.Int("SELECT COUNT(*) FROM memories WHERE workspace_id=? AND user_id=? AND state='held'", ws, uid),
		"Intros":  db.Int("SELECT COUNT(*) FROM intros WHERE workspace_id=?1 AND room_id=0 AND until>?3 AND (a=?2 AND a_says='' OR b=?2 AND b_says='')", ws, uid, platform.Now()),
		"Reports": map[bool]int64{true: db.Int("SELECT COUNT(DISTINCT message_id) FROM reports WHERE workspace_id=?", ws)}[c.Can("manager")]}, nil
}

// starter gives a new group a host, one room and a few questions.
func (s *service) starter(ws, owner int64) error {
	now := platform.Now()
	return s.tx(func(t store) error {
		if _, err := s.saveSheet(t, ws, owner, "Sam", "First version", firstSheet); err != nil {
			return err
		}
		id, err := t.Insert("rooms", Row{"workspace_id": ws, "user_id": owner, "name": "The long table", "about": "The room everybody passes through.", "created_at": now})
		if err != nil {
			return err
		}
		if _, err := put(t, id, 0, "rule", "This is the first room of the group. I am Sam, the host, and I am software. Say my name when you want an answer from me.", 0); err != nil {
			return err
		}
		for _, q := range firstCards[:4] {
			if _, err := t.Insert("cards", Row{"workspace_id": ws, "created_by": owner, "text": q, "created_at": now}); err != nil {
				return err
			}
		}
		return nil
	})
}

var firstCards = []string{"What have you made with your hands that you still use?", "Which smell takes you back at once?", "What did you believe about grown-ups when you were small?", "Which small skill would you like to learn from somebody here?", "What is the best thing you ever found on a street?", "Which book did you give away more than once?"}

type saidBy struct {
	who, text string
	ago       int64 // minutes
}

// Seed fills the demo workspace.
func Seed(a *platform.App, ws, owner int64) error {
	s := &service{a: a}
	now := platform.Now()
	id := func(mail string) int64 { return a.DB.Int("SELECT id FROM users WHERE email=?", mail+"@demo.test") }
	who := map[string]int64{"Olivia": owner, "Mahin": id("manager"), "Elena": id("editor"), "Victor": id("viewer")}
	for _, n := range []string{"Noor Haddad", "Theo Lind", "Priya Nair", "Sasha Brook"} {
		first := strings.Fields(n)[0]
		u, err := a.CreateUser(n, strings.ToLower(first)+"@demo.test", platform.Token(20), "user")
		if err != nil {
			return err
		}
		if err := a.AddMember(ws, u, "editor"); err != nil {
			return err
		}
		who[first] = u
	}
	last := map[string]int64{}
	err := s.tx(func(t store) error {
		if err := t.Run("INSERT INTO house(workspace_id,about,rules,help,zone) VALUES(?,?,?,?,'UTC')", ws, "A neighbourhood club. We share a garden, a kiln and a film projector.", "Be kind. Ask before you repeat what somebody told you.\nNew here? Say hello, or just read. Both are fine.\nPhotos of people only with their yes.\nQuarrels go to Mahin, not into the room.", ""); err != nil {
			return err
		}
		if _, err := s.saveSheet(t, ws, owner, "Sam", "First version", firstSheet); err != nil {
			return err
		}
		if _, err := s.saveSheet(t, ws, owner, "Sam", "Less talkative, knows the house", Sheet{Role: "Host of the Kiln Lane club", Manner: "Warm and brief. One or two sentences are enough. Knows when to be quiet.", Likes: []string{"What people make, grow and repair", "Films older than thirty years"}, Knows: []string{"The kiln is fired on the first Saturday of each month.", "The projector lives in the shed. Its remote does not work."}, Avoids: []string{"Gives medical, legal or financial advice", "Jokes about somebody's work"}, Lines: []string{"I only know what people here allowed me to know.", "Good question for the garden people."}}); err != nil {
			return err
		}
		add := func(name, about, kind, speaks string, by int64, every int64) (int64, error) {
			r := Row{"workspace_id": ws, "user_id": by, "name": name, "about": about, "kind": kind, "speaks": speaks, "every_min": every, "created_at": now - 19*86400}
			if speaks == "open" {
				r["quiet_from"], r["quiet_to"] = "22:00", "07:00"
			}
			return t.Insert("rooms", r)
		}
		long, err := add("The long table", "The room everybody passes through.", "open", "open", owner, 60)
		if err != nil {
			return err
		}
		garden, err := add("Garden", "Beds, seeds and the question who waters on Sunday.", "open", "named", who["Elena"], 60)
		if err != nil {
			return err
		}
		film, err := add("Film night", "Every second Friday in the shed.", "open", "never", who["Theo"], 60)
		if err != nil {
			return err
		}
		party, err := add("Priya's surprise", "Ten years at the kiln. She must not know.", "private", "named", who["Mahin"], 60)
		if err != nil {
			return err
		}
		for _, n := range []string{"Olivia", "Mahin", "Elena"} {
			if err := t.Run("INSERT INTO seats(room_id,user_id,at) VALUES(?,?,?)", party, who[n], now-9*86400); err != nil {
				return err
			}
		}
		for _, n := range []string{"Olivia", "Mahin", "Elena", "Victor", "Noor", "Theo", "Priya", "Sasha"} {
			u := who[n]
			if err := t.Run("INSERT INTO joined(workspace_id,user_id,rules_n,offers,at) VALUES(?,?,1,1,?)", ws, u, now-20*86400); err != nil {
				return err
			}
			c, err := corner(t, ws, u)
			if err != nil {
				return err
			}
			last["corner "+n] = c
		}
		remember := func(n, scope string, in int64, text string, from int64, topics, places []string) (int64, error) {
			d := Draft{About: who[n], Text: text, Scope: scope, Room: in, Topics: topics, Places: places}
			r := Row{"workspace_id": ws, "user_id": who[n], "scope": scope, "room_id": in, "text": text, "low": strings.ToLower(text), "message_id": from, "created_at": now - 8*86400, "updated_at": now - 8*86400}
			if n == "" {
				r["grp"], r["user_id"] = 1, owner
			}
			m, err := t.Insert("memories", r)
			if err != nil {
				return 0, err
			}
			return m, tie(t, ws, m, d.About, d)
		}
		talk := func(room int64, xs []saidBy) error {
			for _, x := range xs {
				origin, u := "person", who[x.who]
				if x.who == "Sam" {
					origin, u = "host", 0
				}
				m, err := put(t, room, u, origin, x.text, 0)
				if err != nil {
					return err
				}
				if err := t.Run("UPDATE messages SET created_at=? WHERE id=?", now-x.ago*60, m); err != nil {
					return err
				}
				last[x.text[:min(len(x.text), 14)]] = m
			}
			return nil
		}
		if err := talk(long, []saidBy{
			{"Priya", "I collect old glaze recipes. My favourite one is from a potter who wrote “add ash until it looks right”.", 3010},
			{"Theo", "That is also how I cook.", 3004},
			{"Noor", "Hello, I am new here. I moved to Kiln Lane two weeks ago, and I still get lost on the way home.", 1610},
			{"Olivia", "Welcome, Noor. Everybody gets lost at the blue gate. You are in good company.", 1602},
			{"Noor", "Does somebody here repair radios? I have one that only whispers.", 220},
			{"Sam", "Theo might be the right person: he repairs radios, and he let me say so. The shed also has a table with good light.", 219},
			{"Theo", "Bring it on Friday. Whispering is usually a tired capacitor.", 190},
			{"Elena", "Sam, when is the kiln fired next?", 62},
			{"Sam", "On the first Saturday of the month. Priya knows how much space is left on the shelves.", 61},
		}); err != nil {
			return err
		}
		if err := talk(garden, []saidBy{
			{"Elena", "The beans are up. All of them, even the ones I had given up on.", 1500},
			{"Mahin", "I can water on Sunday morning, but not next week.", 1440},
			{"Priya", "I take next week then.", 1432},
			{"Elena", "Does anybody have a spare rain barrel?", 400},
			{"Mahin", "I am learning to graft apple trees. Two of five have survived me so far.", 95},
			{"Elena", "Two of five is what my grandfather called a good year.", 90},
		}); err != nil {
			return err
		}
		if err := talk(film, []saidBy{
			{"Theo", "The projector runs again. The remote is still a mystery.", 2900},
			{"Sasha", "Could we watch something without subtitles for once? I always miss half of the picture.", 2870},
			{"Noor", "I love silent films. No subtitles, only a few cards.", 300},
		}); err != nil {
			return err
		}
		if err := talk(party, []saidBy{
			{"Mahin", "Priya has worked at the kiln for ten years in May. I would like to surprise her.", 5000},
			{"Elena", "A shelf with one bowl from each of us?", 4990},
			{"Olivia", "Lovely. I will ask Theo for the wood, without saying why.", 4980},
		}); err != nil {
			return err
		}
		if err := talk(last["corner Olivia"], []saidBy{
			{"Olivia", "I would like to step back as chair next year, but I have not told anybody yet.", 700},
			{"Sam", "Understood. That stays between us: I only use it here, in your corner. Would a list of what the chair does help you to hand it over?", 699},
		}); err != nil {
			return err
		}
		type m struct {
			n, scope string
			in       int64
			text     string
			from     string
			topics   []string
			places   []string
		}
		ids := map[string]int64{}
		for _, x := range []m{
			{"Theo", Everyone, 0, "Repairs radios and small machines", "", []string{"Radios", "Repair"}, []string{"The shed"}},
			{"Theo", Everyone, 0, "Runs the projector on film nights", "", []string{"Film"}, []string{"The shed"}},
			{"Priya", Everyone, 0, "Collects old glaze recipes", "I collect old ", []string{"Glazes", "Pottery"}, []string{"The kiln"}},
			{"Priya", Everyone, 0, "Knows how much space is left in the kiln", "", []string{"Pottery"}, []string{"The kiln"}},
			{"Elena", Everyone, 0, "Keeps the plan of the garden beds", "", []string{"Garden"}, []string{"The garden"}},
			{"Elena", ThisRoom, garden, "Learned grafting from her grandfather", "", []string{"Apple trees", "Garden"}, nil},
			{"Mahin", Everyone, 0, "Settles quarrels in the group", "", []string{"House rules"}, nil},
			{"Olivia", OnlyMe, 0, "Wants to step back as chair next year", "I would like t", []string{"Chair"}, nil},
			{"Olivia", OnlyMe, 0, "Is nervous before speaking to the whole group", "", []string{"Speaking"}, nil},
			{"Olivia", ThisRoom, party, "Asks Theo for the wood", "Lovely. I will", []string{"Surprise"}, nil},
			{"Olivia", Everyone, 0, "Bakes bread on Thursdays and brings some", "", []string{"Bread"}, []string{"The shed"}},
			{"Olivia", Everyone, 0, "Knows where the key of the shed is", "", []string{"Repair"}, []string{"The shed"}},
			{"Olivia", ThisRoom, garden, "Plants too many pumpkins, every year", "", []string{"Garden"}, []string{"The garden"}},
			{"Noor", Everyone, 0, "Loves silent films", "", []string{"Film"}, nil},
			{"", Everyone, 0, "The spare projector lamp is in the blue tin", "", []string{"Film"}, []string{"The shed"}},
			{"", Everyone, 0, "The garden tap is turned off from November to March", "", []string{"Garden"}, []string{"The garden"}},
		} {
			k, err := remember(x.n, x.scope, x.in, x.text, last[x.from], x.topics, x.places)
			if err != nil {
				return fmt.Errorf("%s: %w", x.text, err)
			}
			ids[x.text] = k
		}
		// two offers that wait for their person
		for _, x := range []struct{ n, text, from, topic, place string }{{"Mahin", "Is learning to graft apple trees", "I am learning ", "Apple trees", ""}, {"Olivia", "Brings the big coffee pot on film nights", "", "Film", ""}} {
			r := Row{"workspace_id": ws, "user_id": who[x.n], "scope": OnlyMe, "text": x.text, "low": strings.ToLower(x.text), "message_id": last[x.from], "state": "offered", "created_at": now - 5000, "updated_at": now - 5000}
			if x.from == "" {
				r["by_user"] = who["Theo"]
			}
			k, err := t.Insert("memories", r)
			if err != nil {
				return err
			}
			if err := tie(t, ws, k, who[x.n], Draft{Text: r.S("text"), Topics: []string{x.topic}}); err != nil {
				return err
			}
		}
		for _, x := range []struct {
			room     int64
			by       string
			ask, ans string
			why      string
			known    []string
			ago      int64
		}{{long, "Noor", "Does somebody ", "Theo might be ", "Somebody asked the room a question, and it had been silent long enough.", []string{"Repairs radios and small machines", "Knows where the key of the shed is"}, 219}, {long, "Elena", "Sam, when is t", "On the first S", "It was called by name.", []string{"Knows how much space is left in the kiln"}, 61}, {last["corner Olivia"], "Olivia", "I would like t", "Understood. Th", "You wrote to it in your corner.", []string{"Wants to step back as chair next year"}, 699}} {
			k, err := t.Insert("asks", Row{"workspace_id": ws, "room_id": x.room, "user_id": who[x.by], "message_id": last[x.ask], "status": "done", "why": x.why, "answer_id": last[x.ans], "model": "demo", "sheet_n": 2, "created_at": now - x.ago*60, "ended_at": now - x.ago*60})
			if err != nil {
				return err
			}
			for i, y := range x.known {
				if err := t.Run("INSERT INTO used(ask_id,memory_id,said) VALUES(?,?,?)", k, ids[y], i == 0); err != nil {
					return err
				}
			}
		}
		for i, q := range firstCards {
			if _, err := t.Insert("cards", Row{"workspace_id": ws, "created_by": owner, "text": q, "created_at": now, "used_at": map[bool]int64{true: now - 7*86400}[i == 0]}); err != nil {
				return err
			}
		}
		for _, q := range [][5]string{{"How hot does our kiln get for stoneware?", "About 1,250 degrees Celsius", "About 800 degrees Celsius", "About 2,000 degrees Celsius", "Stoneware needs roughly 1,200 to 1,300 degrees."}, {"Which day is film night?", "Every second Friday", "Every Monday", "The last Sunday", ""}, {"What stops the garden tap from freezing?", "It is turned off in November", "A wool hat", "", ""}, {"What is under the blue gate?", "The spare key for the tool box", "A time capsule", "Nothing at all", "It was the time capsule until 2019."}} {
			if _, err := t.Insert("quizcards", Row{"workspace_id": ws, "created_by": owner, "text": q[0], "answer": q[1], "wrong": q[2], "also": q[3], "why": q[4], "created_at": now}); err != nil {
				return err
			}
		}
		for _, b := range [][4]string{{"The Lantern Makers", "film", "A silent film from our own archive", "Short, and with live piano."}, {"Ferry to Nowhere", "film", "Suggested by Theo", ""}, {"A Year of Small Repairs", "book", "Suggested by Priya", "Twelve chapters, one for each month."}, {"The Orchard Atlas", "book", "Suggested by Mahin", ""}, {"Walk to the old brickworks", "outing", "Two hours, flat", ""}} {
			if _, err := t.Insert("shelf", Row{"workspace_id": ws, "created_by": owner, "title": b[0], "kind": b[1], "by": b[2], "note": b[3], "created_at": now}); err != nil {
				return err
			}
		}
		rm := func(id int64) Row { r, _ := t.One("SELECT * FROM rooms WHERE id=?", id); return r }
		vote, err := s.openRound(t, rm(film), who["Theo"], Vote, 5, "What do we watch next?", []Item{{Text: "The Lantern Makers"}, {Text: "Ferry to Nowhere"}, {Text: "Something without subtitles"}})
		if err != nil {
			return err
		}
		old, err := s.openRound(t, rm(film), who["Theo"], Vote, 5, "Tea or lemonade at film night?", []Item{{Text: "Tea"}, {Text: "Lemonade"}})
		if err != nil {
			return err
		}
		tales, err := s.openRound(t, rm(long), who["Elena"], Tales, 6, "Which of my three sentences is not true?", []Item{})
		if err != nil {
			return err
		}
		if _, err := s.openRound(t, rm(long), 0, Question, 6, firstCards[0], []Item{{Text: firstCards[0]}}); err != nil {
			return err
		}
		for _, e := range []struct {
			round int64
			n     string
			e     Entry
		}{{vote, "Theo", Entry{Picks: []int{1}}}, {vote, "Noor", Entry{Picks: []int{0, 2}}}, {vote, "Sasha", Entry{Picks: []int{2}}}, {old, "Theo", Entry{Picks: []int{0}}}, {old, "Noor", Entry{Picks: []int{0, 1}}}, {old, "Sasha", Entry{Picks: []int{0}}}, {old, "Elena", Entry{Picks: []int{1}}}, {tales, "Elena", Entry{Tales: []string{"I once slept in a lighthouse.", "I have never eaten a banana.", "My first job was painting eyes on dolls."}, Tale: 1}}, {tales, "Theo", Entry{Tales: []string{"I can fold a paper boat with my feet.", "I was on local radio, by accident.", "I own eleven left gloves."}, Tale: 2}}} {
			if _, err := t.Insert("entries", Row{"round_id": e.round, "user_id": who[e.n], "doc": pack(e.e), "at": now}); err != nil {
				return err
			}
		}
		if err := s.closeRound(t, old); err != nil {
			return err
		}
		for _, y := range []struct {
			n  string
			xs []string
		}{{"Olivia", []string{"Bread", "Board games"}}, {"Noor", []string{"Radios", "Silent films"}}, {"Theo", []string{"Radios", "Board games"}}, {"Priya", []string{"Bread"}}} {
			n := y.n
			for _, x := range y.xs {
				if err := t.Run("INSERT INTO interests(workspace_id,user_id,name,low) VALUES(?,?,?,?)", ws, who[n], x, strings.Join(words(x), " ")); err != nil {
					return err
				}
			}
			if err := s.match(t, ws, who[n]); err != nil {
				return err
			}
		}
		spam := "Cheap kiln shelves, best price, write to me quickly!!"
		k, err := put(t, garden, who["Sasha"], "person", spam, 0)
		if err != nil {
			return err
		}
		if err := t.Run("INSERT INTO reports(workspace_id,message_id,user_id,about,reason,note,text,created_at) VALUES(?,?,?,?,'spam','Third time this week. Maybe the account was taken over?',?,?)", ws, k, who["Elena"], who["Sasha"], spam, now-1800); err != nil {
			return err
		}
		if err := decide(t, ws, who["Mahin"], who["Sasha"], "message hidden", "Advertising is not for this room. No hard feelings."); err != nil {
			return err
		}
		for n, r := range map[string]int64{"Olivia": long} {
			if err := t.Run("INSERT INTO seen(room_id,user_id,message_id) VALUES(?,?,?)", r, who[n], last["Welcome, Noor."]); err != nil {
				return err
			}
		}
		return t.Run("UPDATE house SET weekday=0,week_room=?,week_done=? WHERE workspace_id=?", long, s.house(t, ws).local(timeNow()).Format("2006-01-02"), ws)
	})
	if err != nil {
		return err
	}
	a.Meter(ws, "asks", 3)
	_, err = a.DB.Insert("posts", Row{"slug": "who-is-within-earshot", "title": "Who is within earshot?", "summary": "Three questions to ask before a group gives software a memory.", "created_at": now - 4*86400, "body": "People in a group keep track of something that software often ignores: who heard what. You tell one person that you are looking for a new job. You tell the whole table that you have started to bake. Nobody writes these rules down, and yet everybody notices when they are broken.\n\nIf your group wants an assistant that remembers, ask three questions first.\n\nWho said yes? A person can agree for themselves, not for a neighbour. If somebody suggests a note about another member, that member should decide. And no answer means no.\n\nHow far does it carry? One permission for everything is too coarse. Some things are for the room where they were said, some are for everyone, and some are only for the person. It helps to choose this for each thing, at the moment it comes up.\n\nWhat happens after a change of mind? Erasing a note is only half of the work if ten answers still repeat it. Ask where copies live: in old answers, in summaries, in the text that was sent to a model, in exports. A good system can name these places. It should also be honest about the ones it cannot reach, such as a provider that already received a request.\n\nTry it on paper. Write down five things you know about people in your group, and draw one, two or three rings around each. Then look at the tools you use and check whether they know about the rings."})
	return err
}
