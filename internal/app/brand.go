// Package app contains the product modules.
package app

import "github.com/imranbru99/nomi-ai-alternative-source-code/internal/platform"

// Brand is the product description used on every page.
var Brand = platform.Brand{
	Name: "Earshot", Tagline: "One AI host for the whole group",
	Description: "Earshot is a self-hosted place for clubs, classes and teams: rooms where people talk, and one AI host that joins in when it is called. Every member decides, for each single thing, whether the host may remember it and who may hear it.",
	Repo:        "https://github.com/imranbru99/nomi-ai-alternative-source-code",
	Features: []platform.Feature{
		{Icon: "chat", Title: "Rooms with one host", Text: "Open rooms, private rooms and a corner for each person. The host answers when somebody says its name, or by a rule you set: open questions, at most so often, never in quiet hours."},
		{Icon: "brain", Title: "Memory by consent", Text: "Nothing is remembered without a yes. For each thing a person chooses who may hear it: only me, this room, or everyone here."},
		{Icon: "shield", Title: "Private stays out of the request", Text: "What the host may not say in a room is not sent to the language model for that room at all. It does not depend on a model keeping a secret."},
		{Icon: "share", Title: "A map of what is known", Text: "People, topics and places, and the lines between them. Open any point to see the memory, the message it came from, and where it was used."},
		{Icon: "check", Title: "Correct, narrow, erase", Text: "A change counts at once, also while an answer is being written. Answers that repeated an erased memory disappear with it."},
		{Icon: "play", Title: "Rounds that need no model", Text: "The question of the week, two truths and a tale, a quiz from your own questions, and votes for the next book or film."},
		{Icon: "users", Title: "Introductions with two yeses", Text: "Two members like the same thing? Both are asked, without a name. They meet only if both agree, and a no is never passed on."},
		{Icon: "clock", Title: "What you missed", Text: "Who wrote, which questions are open, where you were named. Counted by rules, or summed up by the model if you ask for it."},
		{Icon: "list", Title: "Care, on the record", Text: "Report, hide, mute, remove. Each decision has a reason, and the person concerned can read it."},
	},
	FAQ: []platform.QA{
		{Q: "Do I need a language model?", A: "No. Rooms, memories, the map, rounds, introductions, summaries by rules and care tools work without one. Only free answers of the host and written summaries need a model. Any OpenAI-compatible service or a local one works."},
		{Q: "Is the host a person?", A: "No, and it always says so. The host is labelled as AI at every message. When somebody asks whether it is human, a fixed rule answers, not the model. Answers in which it claims to be a person or to have feelings are thrown away, as far as a word check can tell."},
		{Q: "Can it tell others what I said in private?", A: "What you keep for yourself is never part of a request for a room with other people in it. The server decides that before anything is sent. You can read the exact text of each request in the room it was made for."},
		{Q: "Can managers read private rooms?", A: "No. Private rooms, corners and personal memories are not shown to managers, owners or platform administrators. If somebody reports a message, managers see that one message. Whoever runs the server can read its database, as with any software."},
		{Q: "What happens when I leave?", A: "Your memories, your corner, your interests and your round entries are erased. What you wrote in rooms stays there without your name. You can take messages back before you go."},
		{Q: "What if somebody writes about hurting themselves?", A: "Before anything is stored, only that person sees a note with a pointer to local help. Nobody else is told and nothing is recorded. If they decide to send the message anyway, the host does not answer it, and it is never sent to the model."},
		{Q: "Is it for young people?", A: "No. It is for adults, and every member confirms that. There is no setting for groups with minors."},
		{Q: "Is it connected to Nomi?", A: "No. Earshot is independent software. It is not made or endorsed by the makers of Nomi, and it is something else on purpose: a host for a group, not a partner for one person."},
	},
	Plans: []platform.Plan{
		{Key: "free", Name: "Kitchen", Blurb: "For a few friends.", Limits: map[string]int64{"asks": 100, "seats": 6}, Perks: []string{"6 members", "100 answers by a model a month", "All rooms, rounds and care tools"}},
		{Key: "club", Name: "Club", Blurb: "For a club, a class or a team.", Price: 1900, Limits: map[string]int64{"asks": 3000, "seats": 60}, Perks: []string{"60 members", "3,000 answers by a model a month", "All rooms, rounds and care tools"}},
		{Key: "hall", Name: "Town hall", Blurb: "For large communities.", Price: 7900, Limits: map[string]int64{"asks": -1, "seats": -1}, Perks: []string{"Unlimited members", "Unlimited answers by a model", "All rooms, rounds and care tools"}},
	},
	Nav: []platform.NavItem{
		{Href: "/app/memories", Label: "What it knows", Icon: "brain", Min: "viewer"}, {Href: "/app/map", Label: "Map", Icon: "share", Min: "viewer"}, {Href: "/app/rounds", Label: "Rounds", Icon: "play", Min: "viewer"}, {Href: "/app/introductions", Label: "Introductions", Icon: "users", Min: "viewer"}, {Href: "/app/notes", Label: "About the group", Icon: "book", Min: "viewer"}, {Href: "/app/search", Label: "Search", Icon: "search", Min: "viewer"}, {Href: "/app/host", Label: "The host", Icon: "mic", Min: "viewer"}, {Href: "/app/welcome", Label: "Rules", Icon: "check", Min: "viewer"}, {Href: "/app/care", Label: "Care", Icon: "shield", Min: "manager"}, {Href: "/app/house", Label: "House", Icon: "gear", Min: "manager"},
	},
	Metrics:   map[string]string{"asks": "answers by a model"},
	About:     []string{"In a group, people always know who is within earshot. They tell a friend one thing and the whole table another. Software that remembers everything usually forgets that difference.", "Earshot is built around it. Three rings show how far each thing carries: only me, this room, everyone here. The rings are not decoration. They decide what the server sends to the model."},
	DocsIntro: "Read and write in open rooms from your own programs, and read notes about the group. Personal memories, corners and private rooms are not available over the API, for no key and no role.",
}
