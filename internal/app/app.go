package app

import (
	"context"
	"fmt"
	"time"

	"github.com/imranbru99/nomi-ai-alternative-source-code/internal/agent"
	"github.com/imranbru99/nomi-ai-alternative-source-code/internal/platform"
)

const schema = `
CREATE TABLE IF NOT EXISTS house(workspace_id INTEGER PRIMARY KEY REFERENCES workspaces(id) ON DELETE CASCADE, about TEXT NOT NULL DEFAULT '', rules TEXT NOT NULL DEFAULT '', rules_n INTEGER NOT NULL DEFAULT 1, help TEXT NOT NULL DEFAULT '', words TEXT NOT NULL DEFAULT '', zone TEXT NOT NULL DEFAULT 'UTC', weekday INTEGER NOT NULL DEFAULT -1, week_room INTEGER NOT NULL DEFAULT 0, week_done TEXT NOT NULL DEFAULT '');
CREATE TABLE IF NOT EXISTS joined(workspace_id INTEGER NOT NULL REFERENCES workspaces(id) ON DELETE CASCADE, user_id INTEGER NOT NULL, rules_n INTEGER NOT NULL, offers INTEGER NOT NULL DEFAULT 1, at INTEGER NOT NULL, PRIMARY KEY(workspace_id,user_id));
CREATE TABLE IF NOT EXISTS hosts(workspace_id INTEGER PRIMARY KEY REFERENCES workspaces(id) ON DELETE CASCADE, name TEXT NOT NULL, n INTEGER NOT NULL DEFAULT 1);
CREATE TABLE IF NOT EXISTS sheets(id INTEGER PRIMARY KEY AUTOINCREMENT, workspace_id INTEGER NOT NULL REFERENCES workspaces(id) ON DELETE CASCADE, n INTEGER NOT NULL, doc TEXT NOT NULL, note TEXT NOT NULL DEFAULT '', user_id INTEGER NOT NULL, created_at INTEGER NOT NULL, UNIQUE(workspace_id,n));
CREATE TABLE IF NOT EXISTS rooms(id INTEGER PRIMARY KEY AUTOINCREMENT, workspace_id INTEGER NOT NULL REFERENCES workspaces(id) ON DELETE CASCADE, user_id INTEGER NOT NULL, kind TEXT NOT NULL DEFAULT 'open', name TEXT NOT NULL, about TEXT NOT NULL DEFAULT '', speaks TEXT NOT NULL DEFAULT 'named', every_min INTEGER NOT NULL DEFAULT 60, quiet_from TEXT NOT NULL DEFAULT '', quiet_to TEXT NOT NULL DEFAULT '', closed INTEGER NOT NULL DEFAULT 0, created_at INTEGER NOT NULL);
CREATE INDEX IF NOT EXISTS ix_rooms ON rooms(workspace_id);
CREATE UNIQUE INDEX IF NOT EXISTS ux_corner ON rooms(workspace_id,user_id) WHERE kind='own';
CREATE TABLE IF NOT EXISTS seats(room_id INTEGER NOT NULL REFERENCES rooms(id) ON DELETE CASCADE, user_id INTEGER NOT NULL, at INTEGER NOT NULL, PRIMARY KEY(room_id,user_id));
CREATE INDEX IF NOT EXISTS ix_seats ON seats(user_id);
CREATE TABLE IF NOT EXISTS seen(room_id INTEGER NOT NULL REFERENCES rooms(id) ON DELETE CASCADE, user_id INTEGER NOT NULL, message_id INTEGER NOT NULL, PRIMARY KEY(room_id,user_id));
CREATE TABLE IF NOT EXISTS messages(id INTEGER PRIMARY KEY AUTOINCREMENT, room_id INTEGER NOT NULL REFERENCES rooms(id) ON DELETE CASCADE, user_id INTEGER NOT NULL, origin TEXT NOT NULL DEFAULT 'person', text TEXT NOT NULL, low TEXT NOT NULL, state TEXT NOT NULL DEFAULT 'shown', reason TEXT NOT NULL DEFAULT '', round_id INTEGER NOT NULL DEFAULT 0, created_at INTEGER NOT NULL);
CREATE INDEX IF NOT EXISTS ix_messages ON messages(room_id,id);
CREATE TABLE IF NOT EXISTS memories(id INTEGER PRIMARY KEY AUTOINCREMENT, workspace_id INTEGER NOT NULL REFERENCES workspaces(id) ON DELETE CASCADE, user_id INTEGER NOT NULL, grp INTEGER NOT NULL DEFAULT 0, scope TEXT NOT NULL, room_id INTEGER NOT NULL DEFAULT 0, text TEXT NOT NULL, low TEXT NOT NULL, message_id INTEGER NOT NULL DEFAULT 0, state TEXT NOT NULL DEFAULT 'kept', by_user INTEGER NOT NULL DEFAULT 0, created_at INTEGER NOT NULL, updated_at INTEGER NOT NULL);
CREATE INDEX IF NOT EXISTS ix_memories ON memories(workspace_id,user_id);
CREATE INDEX IF NOT EXISTS ix_memories_from ON memories(message_id);
CREATE TABLE IF NOT EXISTS ties(memory_id INTEGER NOT NULL REFERENCES memories(id) ON DELETE CASCADE, kind TEXT NOT NULL, name TEXT NOT NULL, low TEXT NOT NULL, user_id INTEGER NOT NULL DEFAULT 0, PRIMARY KEY(memory_id,kind,low));
CREATE TABLE IF NOT EXISTS asks(id INTEGER PRIMARY KEY AUTOINCREMENT, workspace_id INTEGER NOT NULL REFERENCES workspaces(id) ON DELETE CASCADE, room_id INTEGER NOT NULL REFERENCES rooms(id) ON DELETE CASCADE, user_id INTEGER NOT NULL, kind TEXT NOT NULL DEFAULT 'answer', message_id INTEGER NOT NULL DEFAULT 0, status TEXT NOT NULL DEFAULT 'waiting', why TEXT NOT NULL DEFAULT '', prompt TEXT NOT NULL DEFAULT '', answer TEXT NOT NULL DEFAULT '', answer_id INTEGER NOT NULL DEFAULT 0, note TEXT NOT NULL DEFAULT '', more INTEGER NOT NULL DEFAULT 0, more_user INTEGER NOT NULL DEFAULT 0, model TEXT NOT NULL DEFAULT '', sheet_n INTEGER NOT NULL DEFAULT 0, created_at INTEGER NOT NULL, ended_at INTEGER NOT NULL DEFAULT 0);
CREATE INDEX IF NOT EXISTS ix_asks ON asks(status);
CREATE INDEX IF NOT EXISTS ix_asks_room ON asks(room_id,id);
CREATE INDEX IF NOT EXISTS ix_asks_answer ON asks(answer_id);
CREATE UNIQUE INDEX IF NOT EXISTS ux_asks ON asks(room_id) WHERE kind='answer' AND status IN('waiting','asking','void');
CREATE UNIQUE INDEX IF NOT EXISTS ux_missed ON asks(room_id,user_id) WHERE kind='missed' AND status IN('waiting','asking','void');
CREATE TABLE IF NOT EXISTS used(ask_id INTEGER NOT NULL REFERENCES asks(id) ON DELETE CASCADE, memory_id INTEGER NOT NULL, said INTEGER NOT NULL DEFAULT 0, PRIMARY KEY(ask_id,memory_id));
CREATE INDEX IF NOT EXISTS ix_used ON used(memory_id);
CREATE TABLE IF NOT EXISTS heard(ask_id INTEGER NOT NULL REFERENCES asks(id) ON DELETE CASCADE, message_id INTEGER NOT NULL, said INTEGER NOT NULL DEFAULT 0, PRIMARY KEY(ask_id,message_id));
CREATE INDEX IF NOT EXISTS ix_heard ON heard(message_id);
CREATE TABLE IF NOT EXISTS rounds(id INTEGER PRIMARY KEY AUTOINCREMENT, workspace_id INTEGER NOT NULL REFERENCES workspaces(id) ON DELETE CASCADE, room_id INTEGER NOT NULL REFERENCES rooms(id) ON DELETE CASCADE, user_id INTEGER NOT NULL, kind TEXT NOT NULL, title TEXT NOT NULL, doc TEXT NOT NULL DEFAULT '[]', status TEXT NOT NULL DEFAULT 'open', closes_at INTEGER NOT NULL, created_at INTEGER NOT NULL);
CREATE INDEX IF NOT EXISTS ix_rounds ON rounds(workspace_id,status);
CREATE TABLE IF NOT EXISTS entries(id INTEGER PRIMARY KEY AUTOINCREMENT, round_id INTEGER NOT NULL REFERENCES rounds(id) ON DELETE CASCADE, user_id INTEGER NOT NULL, doc TEXT NOT NULL, at INTEGER NOT NULL, UNIQUE(round_id,user_id));
CREATE TABLE IF NOT EXISTS marks(entry_id INTEGER NOT NULL REFERENCES entries(id) ON DELETE CASCADE, user_id INTEGER NOT NULL, val INTEGER NOT NULL, PRIMARY KEY(entry_id,user_id));
CREATE TABLE IF NOT EXISTS interests(workspace_id INTEGER NOT NULL REFERENCES workspaces(id) ON DELETE CASCADE, user_id INTEGER NOT NULL, name TEXT NOT NULL, low TEXT NOT NULL, PRIMARY KEY(workspace_id,user_id,low));
CREATE TABLE IF NOT EXISTS intros(id INTEGER PRIMARY KEY AUTOINCREMENT, workspace_id INTEGER NOT NULL REFERENCES workspaces(id) ON DELETE CASCADE, topic TEXT NOT NULL, low TEXT NOT NULL, a INTEGER NOT NULL, b INTEGER NOT NULL, a_says TEXT NOT NULL DEFAULT '', b_says TEXT NOT NULL DEFAULT '', room_id INTEGER NOT NULL DEFAULT 0, until INTEGER NOT NULL, created_at INTEGER NOT NULL, UNIQUE(workspace_id,a,b));
CREATE TABLE IF NOT EXISTS reports(id INTEGER PRIMARY KEY AUTOINCREMENT, workspace_id INTEGER NOT NULL REFERENCES workspaces(id) ON DELETE CASCADE, message_id INTEGER NOT NULL, user_id INTEGER NOT NULL, about INTEGER NOT NULL, reason TEXT NOT NULL, note TEXT NOT NULL DEFAULT '', text TEXT NOT NULL, created_at INTEGER NOT NULL, UNIQUE(message_id,user_id));
CREATE TABLE IF NOT EXISTS decisions(id INTEGER PRIMARY KEY AUTOINCREMENT, workspace_id INTEGER NOT NULL REFERENCES workspaces(id) ON DELETE CASCADE, user_id INTEGER NOT NULL, about INTEGER NOT NULL, action TEXT NOT NULL, reason TEXT NOT NULL, created_at INTEGER NOT NULL);
CREATE TABLE IF NOT EXISTS mutes(workspace_id INTEGER NOT NULL REFERENCES workspaces(id) ON DELETE CASCADE, user_id INTEGER NOT NULL, until INTEGER NOT NULL, PRIMARY KEY(workspace_id,user_id));

CREATE TRIGGER IF NOT EXISTS memory_gone AFTER DELETE ON memories BEGIN
 UPDATE messages SET text='',low='',state='withdrawn' WHERE state='shown' AND id IN(SELECT a.answer_id FROM asks a JOIN used u ON u.ask_id=a.id WHERE u.memory_id=old.id AND u.said=1);
 UPDATE asks SET prompt='',status=CASE status WHEN 'asking' THEN 'void' ELSE status END WHERE id IN(SELECT ask_id FROM used WHERE memory_id=old.id);
 DELETE FROM used WHERE memory_id=old.id;
END;
CREATE TRIGGER IF NOT EXISTS memory_changed AFTER UPDATE OF text,scope,room_id,state ON memories WHEN old.state='kept' AND (new.text<>old.text OR new.state<>'kept' OR (new.scope<>'all' AND (new.scope<>old.scope OR new.room_id<>old.room_id))) BEGIN
 UPDATE messages SET text='',low='',state='withdrawn' WHERE state='shown' AND id IN(SELECT a.answer_id FROM asks a JOIN used u ON u.ask_id=a.id WHERE u.memory_id=old.id AND u.said=1) AND (new.text<>old.text OR new.state<>'kept' OR room_id NOT IN(SELECT r.id FROM rooms r WHERE (r.kind='own' AND r.user_id=new.user_id) OR (new.scope='room' AND r.id=new.room_id)));
 UPDATE asks SET prompt='',status=CASE status WHEN 'asking' THEN 'void' ELSE status END WHERE id IN(SELECT ask_id FROM used WHERE memory_id=old.id) AND (new.text<>old.text OR new.state<>'kept' OR room_id NOT IN(SELECT r.id FROM rooms r WHERE (r.kind='own' AND r.user_id=new.user_id) OR (new.scope='room' AND r.id=new.room_id)));
END;
CREATE TRIGGER IF NOT EXISTS message_gone AFTER UPDATE OF state ON messages WHEN old.state='shown' AND new.state<>'shown' BEGIN
 UPDATE messages SET text='',low='',state='withdrawn' WHERE state='shown' AND id IN(SELECT a.answer_id FROM asks a JOIN heard h ON h.ask_id=a.id WHERE h.message_id=old.id AND h.said=1);
 UPDATE asks SET prompt='',answer='',status=CASE status WHEN 'asking' THEN 'void' ELSE status END WHERE id IN(SELECT ask_id FROM heard WHERE message_id=old.id);
END;
CREATE TRIGGER IF NOT EXISTS room_gone BEFORE DELETE ON rooms BEGIN
 DELETE FROM memories WHERE grp=1 AND scope='room' AND room_id=old.id;
 UPDATE memories SET scope='me',room_id=0 WHERE grp=0 AND scope='room' AND room_id=old.id;
END;
CREATE TRIGGER IF NOT EXISTS seat_gone AFTER DELETE ON seats BEGIN
 UPDATE memories SET scope='me',room_id=0 WHERE grp=0 AND scope='room' AND room_id=old.room_id AND user_id=old.user_id;
 UPDATE asks SET status='void' WHERE room_id=old.room_id AND user_id=old.user_id AND status='asking';
 DELETE FROM asks WHERE room_id=old.room_id AND user_id=old.user_id AND kind='missed';
END;
CREATE TRIGGER IF NOT EXISTS member_gone AFTER DELETE ON members BEGIN
 DELETE FROM memories WHERE workspace_id=old.workspace_id AND user_id=old.user_id AND (grp=0 OR state='held');
 UPDATE asks SET status=CASE status WHEN 'asking' THEN 'void' ELSE 'dropped' END WHERE workspace_id=old.workspace_id AND user_id=old.user_id AND status IN('waiting','asking');
 DELETE FROM asks WHERE workspace_id=old.workspace_id AND user_id=old.user_id AND kind='missed';
 DELETE FROM rooms WHERE workspace_id=old.workspace_id AND user_id=old.user_id AND kind='own';
 DELETE FROM seats WHERE user_id=old.user_id AND room_id IN(SELECT id FROM rooms WHERE workspace_id=old.workspace_id);
 UPDATE rooms SET user_id=COALESCE((SELECT s.user_id FROM seats s WHERE s.room_id=rooms.id ORDER BY s.at,s.user_id LIMIT 1),0) WHERE workspace_id=old.workspace_id AND user_id=old.user_id AND kind='private';
 DELETE FROM rooms WHERE workspace_id=old.workspace_id AND kind='private' AND user_id=0;
 DELETE FROM ties WHERE user_id=old.user_id AND memory_id IN(SELECT id FROM memories WHERE workspace_id=old.workspace_id);
 DELETE FROM interests WHERE workspace_id=old.workspace_id AND user_id=old.user_id;
 DELETE FROM intros WHERE workspace_id=old.workspace_id AND (a=old.user_id OR b=old.user_id);
 DELETE FROM joined WHERE workspace_id=old.workspace_id AND user_id=old.user_id;
 DELETE FROM marks WHERE user_id=old.user_id AND entry_id IN(SELECT e.id FROM entries e JOIN rounds r ON r.id=e.round_id WHERE r.workspace_id=old.workspace_id);
 DELETE FROM entries WHERE user_id=old.user_id AND round_id IN(SELECT id FROM rounds WHERE workspace_id=old.workspace_id);
 DELETE FROM seen WHERE user_id=old.user_id AND room_id IN(SELECT id FROM rooms WHERE workspace_id=old.workspace_id);
END;
`

type service struct {
	a    *platform.App
	bg   context.Context
	wake chan struct{}
}

func nudge(c chan struct{}) {
	select {
	case c <- struct{}{}:
	default:
	}
}

// opens says which rooms a person may open: open rooms, and those where the person has a seat. Nobody else can,
// whatever their role. The mark is the person.
const opens = "(r.kind='open' OR EXISTS(SELECT 1 FROM seats i WHERE i.room_id=r.id AND i.user_id=?))"

// room loads a room for a person, or says that it does not exist.
func room(db reader, ws, uid, id int64) (Row, error) {
	r, err := db.One("SELECT r.* FROM rooms r WHERE r.id=? AND r.workspace_id=? AND "+opens, id, ws, uid)
	if err == nil && r == nil {
		err = platform.ErrNotFound
	}
	return r, err
}

// tell lets the open pages of everyone in a room know that something changed. It never carries text.
func (s *service) tell(id int64) {
	r, _ := s.a.DB.One("SELECT id,workspace_id,kind FROM rooms WHERE id=?", id)
	if r == nil {
		return
	}
	if r.S("kind") == "open" {
		s.a.Hub.Publish(fmt.Sprintf("ws:%d", r.I("workspace_id")), "room", Row{"id": id})
		return
	}
	who, _ := s.a.DB.All("SELECT user_id FROM seats WHERE room_id=?", id)
	for _, w := range who {
		s.a.Hub.Publish(fmt.Sprintf("user:%d", w.I("user_id")), "room", Row{"id": id})
	}
}

func (s *service) model(ws int64) agent.Model {
	t := .6
	w, _ := s.a.DB.One("SELECT * FROM workspaces WHERE id=?", ws)
	if w.S("llm_base") != "" && w.S("llm_model") != "" {
		return agent.Model{Base: w.S("llm_base"), Name: w.S("llm_model"), Key: s.a.Open(w.S("llm_key")), AllowPrivate: s.a.Cfg.AllowPrivateNet, Temperature: &t, MaxTokens: 600}
	}
	return agent.Model{Base: s.a.Cfg.LLMBase, Name: s.a.Cfg.LLMModel, Key: s.a.Cfg.LLMKey, AllowPrivate: true, Temperature: &t, MaxTokens: 600}
}

const left = "Someone who left"

// people returns the members of a workspace and their names.
func people(db reader, ws int64) (map[int64]string, []Row) {
	rs, _ := db.All("SELECT u.id,u.name,m.role FROM members m JOIN users u ON u.id=m.user_id WHERE m.workspace_id=? ORDER BY u.name,u.id", ws)
	m := map[int64]string{}
	for _, r := range rs {
		m[r.I("id")] = r.S("name")
	}
	return m, rs
}

func called(names map[int64]string, id int64) string {
	if n, ok := names[id]; ok {
		return n
	}
	return left
}

// Setup adds the product to the platform.
func Setup(bg context.Context, a *platform.App) error {
	s := &service{a: a, bg: bg, wake: make(chan struct{}, 1)}
	if _, err := a.DB.Exec(schema); err != nil {
		return err
	}
	check := func(c *ctx, r Row) error {
		h := s.house(a.DB, c.WSID())
		for _, k := range []string{"text", "title", "by", "note", "answer", "wrong", "also", "why"} {
			if err := h.allowed(r.S(k)); err != nil {
				return err
			}
			if len([]rune(r.S(k))) > 1000 {
				return platform.UserError("Please keep each field under 1,000 characters.")
			}
		}
		return nil
	}
	for _, r := range []*platform.Resource{
		{Key: "cards", Title: "Question cards", Singular: "question card", Icon: "help", Check: check,
			Desc: "Open questions that get people talking. A question round uses the card that has rested longest.",
			Fields: []platform.Field{
				{Name: "text", Label: "Question", Type: "text", Required: true, List: true},
				{Name: "used_at", Label: "Last used", Type: "number", Internal: true},
			}},
		{Key: "quizcards", Title: "Quiz questions", Singular: "quiz question", Icon: "check", Check: check,
			Desc: "Your own questions with one right answer. A quiz round takes a few of them.",
			Fields: []platform.Field{
				{Name: "text", Label: "Question", Type: "text", Required: true, List: true},
				{Name: "answer", Label: "Right answer", Type: "text", Required: true, List: true, Min: "editor"},
				{Name: "wrong", Label: "Wrong answer", Type: "text", Required: true},
				{Name: "also", Label: "Another wrong answer", Type: "text"},
				{Name: "why", Label: "Why it is right", Type: "text", Min: "editor", Help: "Shown when the round is closed."},
			}},
		{Key: "shelf", Title: "Shelf", Singular: "title", Icon: "book", Check: check,
			Desc: "Books, films and anything else you want to do together. A vote round lets people choose from here.",
			Fields: []platform.Field{
				{Name: "title", Label: "Title", Type: "text", Required: true, List: true},
				{Name: "kind", Label: "Kind", Type: "select", Options: []string{"book", "film", "game", "outing"}, List: true, Default: "book"},
				{Name: "by", Label: "By", Type: "text", List: true},
				{Name: "note", Label: "Why this one", Type: "textarea"},
			}},
	} {
		if err := a.AddResource(r); err != nil {
			return err
		}
	}
	s.roomRoutes()
	s.sayRoutes()
	s.careRoutes()
	s.memoryRoutes()
	s.askRoutes()
	s.roundRoutes()
	s.introRoutes()
	s.houseRoutes()
	s.outRoutes()
	s.apiRoutes()
	a.Dashboard = s.table
	a.Starter = s.starter
	s.start(bg)
	return nil
}

// local is a time in the zone of the group.
func (h House) local(t time.Time) time.Time {
	z, err := time.LoadLocation(h.Zone)
	if err != nil {
		z = time.UTC
	}
	return t.In(z)
}
