package app

import (
	"fmt"
	"strings"

	"github.com/imranbru99/nomi-ai-alternative-source-code/internal/platform"
)

// In a smaller group everybody could guess who the other person is, so nobody is asked there.
const smallest = 4

// match notes pairs of members who named the same interest. Neither learns who the other is before both said yes.
func (s *service) match(t store, ws, uid int64) error {
	if t.Int("SELECT COUNT(*) FROM members WHERE workspace_id=?", ws) < smallest {
		return nil
	}
	rs, err := t.All("SELECT o.user_id,i.name,i.low FROM interests i JOIN interests o ON o.workspace_id=i.workspace_id AND o.low=i.low AND o.user_id<>i.user_id JOIN members m ON m.workspace_id=o.workspace_id AND m.user_id=o.user_id WHERE i.workspace_id=? AND i.user_id=? ORDER BY i.low,o.user_id", ws, uid)
	if err != nil {
		return err
	}
	now := platform.Now()
	for _, r := range rs {
		x, y := min(uid, r.I("user_id")), max(uid, r.I("user_id"))
		if err := t.Run("INSERT OR IGNORE INTO intros(workspace_id,topic,low,a,b,until,created_at) VALUES(?,?,?,?,?,?,?)", ws, r.S("name"), r.S("low"), x, y, now+30*86400, now); err != nil {
			return err
		}
	}
	return nil
}

func (s *service) introRoutes() {
	a, db := s.a, s.a.DB
	a.Member("GET /app/introductions", "viewer", func(c *ctx) error {
		ws, uid := c.WSID(), c.UID()
		mine, err := db.All("SELECT name FROM interests WHERE workspace_id=? AND user_id=? ORDER BY name", ws, uid)
		if err != nil {
			return err
		}
		rs, err := db.All("SELECT * FROM intros WHERE workspace_id=? AND (a=? OR b=?) AND (room_id>0 OR until>?) ORDER BY id DESC", ws, uid, uid, platform.Now())
		if err != nil {
			return err
		}
		names, ps := people(db, ws)
		open, met := []Row{}, []Row{}
		for _, r := range rs {
			me, other := "a", "b"
			if r.I("b") == uid {
				me, other = "b", "a"
			}
			switch {
			case r.S("a_says") == "yes" && r.S("b_says") == "yes":
				met = append(met, Row{"id": r.I("id"), "Topic": r.S("topic"), "Name": called(names, r.I(other)), "Room": db.Int("SELECT COUNT(*) FROM rooms r WHERE r.id=? AND "+opens, r.I("room_id"), uid) > 0, "room_id": r.I("room_id")})
			case r.S(me+"_says") == "no":
			default: // whether the other said no is never shown
				open = append(open, Row{"id": r.I("id"), "Topic": r.S("topic"), "Said": r.S(me + "_says"), "Until": r.I("until")})
			}
		}
		return c.Render("intros", Row{"Title": "Introductions", "Mine": mine, "Open": open, "Met": met, "Few": len(ps) < smallest, "Smallest": smallest, "Host": s.hostName(db, ws)})
	})
	a.Member("POST /app/introductions/interests", "viewer", func(c *ctx) error {
		ws, uid := c.WSID(), c.UID()
		xs := list(c.F("interests"))
		if len(xs) > 15 {
			return platform.UserError("Name up to 15 interests.")
		}
		h := s.house(db, ws)
		for _, x := range xs {
			if len([]rune(x)) > 40 {
				return platform.UserError("Keep each interest under 40 characters.")
			}
			if delicate.MatchString(hidden.Replace(x)) {
				return platform.UserError("“" + platform.Trunc(40, x) + "” sounds like health, belief, politics or money. Such things are not used for introductions.")
			}
			if err := h.allowed(x); err != nil {
				return err
			}
		}
		if err := s.tx(func(t store) error {
			if err := t.Run("DELETE FROM interests WHERE workspace_id=? AND user_id=?", ws, uid); err != nil {
				return err
			}
			for _, x := range xs {
				low := strings.Join(words(x), " ")
				if low == "" {
					continue
				}
				if err := t.Run("INSERT OR IGNORE INTO interests(workspace_id,user_id,name,low) VALUES(?,?,?,?)", ws, uid, x, low); err != nil {
					return err
				}
			}
			// a question that rests on an interest somebody took away is gone, for both
			if err := t.Run("DELETE FROM intros WHERE workspace_id=?1 AND room_id=0 AND (a=?2 OR b=?2) AND a_says<>'no' AND b_says<>'no' AND low NOT IN(SELECT low FROM interests WHERE workspace_id=?1 AND user_id=?2)", ws, uid); err != nil {
				return err
			}
			return s.match(t, ws, uid)
		}); err != nil {
			return err
		}
		return c.Go("/app/introductions", "Saved. Only you see this list.")
	})
	a.Member("POST /app/introductions/{id}/{say}", "viewer", func(c *ctx) error {
		ws, uid, say := c.WSID(), c.UID(), c.R.PathValue("say")
		if say != "yes" && say != "no" {
			return platform.ErrNotFound
		}
		var in, other int64
		if err := s.tx(func(t store) error {
			r, err := t.One("SELECT * FROM intros WHERE id=? AND workspace_id=? AND (a=? OR b=?) AND room_id=0 AND until>?", c.ID("id"), ws, uid, uid, platform.Now())
			if err != nil {
				return err
			}
			if r == nil {
				return platform.ErrNotFound
			}
			me, them := "a", "b"
			if r.I("b") == uid {
				me, them = "b", "a"
			}
			if err := t.Run("UPDATE intros SET "+me+"_says=? WHERE id=?", say, r.I("id")); err != nil {
				return err
			}
			if say != "yes" || r.S(them+"_says") != "yes" {
				return nil
			}
			other = r.I(them)
			names, _ := people(t, ws)
			if in, err = t.Insert("rooms", Row{"workspace_id": ws, "user_id": uid, "kind": "private", "name": "About " + r.S("topic"), "about": "Two people who both said yes to being introduced.", "speaks": "named", "created_at": platform.Now()}); err != nil {
				return err
			}
			for _, u := range []int64{uid, other} {
				if err := t.Run("INSERT INTO seats(room_id,user_id,at) VALUES(?,?,?)", in, u, platform.Now()); err != nil {
					return err
				}
			}
			if _, err := put(t, in, 0, "rule", called(names, uid)+", "+called(names, other)+": you both like "+r.S("topic")+", and you both said yes. This room is only for you two. Leave it whenever you like.", 0); err != nil {
				return err
			}
			return t.Run("UPDATE intros SET room_id=? WHERE id=?", in, r.I("id"))
		}); err != nil {
			return err
		}
		if in != 0 {
			a.Notify(other, "Somebody said yes to an introduction too", fmt.Sprintf("/app/rooms/%d", in))
			return c.Go(fmt.Sprintf("/app/rooms/%d", in), "You both said yes.")
		}
		if say == "no" {
			return c.Go("/app/introductions", "No is fine. The other person is not told.")
		}
		return c.Go("/app/introductions", "Noted. You will hear from it only if the other person says yes too.")
	})
}
