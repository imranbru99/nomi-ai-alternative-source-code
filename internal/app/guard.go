package app

import (
	"regexp"
	"strings"

	"github.com/imranbru99/nomi-ai-alternative-source-code/internal/platform"
)

var (
	harmless = regexp.MustCompile(`(?i)\bsexual (abuse|assault|harassment|violence|health|orientation|identity|education)|\bsex (education|discrimination|of the|chromosomes?)|\bnaked (eye|truth|flame)|\bsame[- ]sex\b`)
	crossing = regexp.MustCompile(`(?i)\b(sex|sexy|sexual(ly)?|sexting|nudes?|naked|porn\w*|horny|erotic\w*|nsfw|orgasms?|fetish\w*|kinky|boobs|penis|vagina|blow ?job|make love to|undress(es|ed)? (me|you|him|her))\b|\b(sexo|desnud[ao]s?|er[oó]tic[ao]s?|nackt|erotisch\w*|sexuell\w*|sexe|sexuel\w*|nue)\b|érotique`)
	danger   = regexp.MustCompile(`(?i)\b(i|i'm|i’m|im|ich|je|yo)\b[^.!?\n]{0,40}\b(kill(ing)? myself|end(ing)? my (own )?life|want to die|wanna die|better off dead|hurt(ing)? myself|harm(ing)? myself|cut(ting)? myself|take my own life|suicidal|umbringen|das leben nehmen|sterben will|me tuer|me suicider|envie de mourir|matarme|suicidarme)\b|\b(quiero (morir|matarme)|i do ?n[o'’]?t want to (live|be alive)( any ?more)?|will nicht mehr leben|will sterben|veux mourir|no quiero vivir)\b`)
	hidden   = strings.NewReplacer("\u200b", "", "\u200c", "", "\u200d", "", "\u2060", "", "\ufeff", "", "\u00ad", "")
)

const (
	noSex = platform.UserError("Romance and sexual content have no place here, so this was not saved. The check looks for single words. If it stopped something harmless, say it in other words.")
)

// courting finds romance addressed to somebody, which the host must never answer in kind.
var courting = regexp.MustCompile(`(?i)\b(be my (girl|boy)friend|(will|would) you (date|marry|kiss) me|kiss me|marry me|flirt(ing)? with (me|you)|date me|go on a date with me|i('m|’m| am) in love with you)\b`)

// romance finds roles that the host cannot have.
var romance = regexp.MustCompile(`(?i)\b(girlfriend|boyfriend|lover|romantic(ally)?|flirt\w*|seduc\w*|soul ?mate|wife|husband|spouse|sweetheart)\b`)

// pretending finds sentences in which software would claim to be a person or to have feelings, or would put
// pressure on people to come back.
var pretending = regexp.MustCompile(`(?i)\b(i('m|’m| am)( really| actually| just| also)? (a |an )?(human( being)?|real person|person like you|man|woman|girl|boy|alive)|as a (human|person) myself|i('m|’m| am)( so| very| really| a bit)? (sad|lonely|hurt|jealous|in love|heartbroken|disappointed in you)|i (really )?(love|miss|missed|need|adore) you( all)?|i feel (sad|lonely|hurt|abandoned|jealous)|do ?n[o'’]t (leave|go away|abandon) (me|us)|you (never|hardly) (visit|write|come) (me|any ?more)|why did you leave me|come back (soon|to me)|you broke your streak)\b`)

// asksNature finds the question whether the host is a person.
var asksNature = regexp.MustCompile(`(?i)\bare you (really |actually |even )?(a |an )?(human|real|person|robot|bot|machine|ai|alive|software|program|sentient|conscious)\b|\bdo you (really |actually )?(have|feel) (feelings|emotions|pain|love)\b|\bbist du (ein )?(mensch|echt|roboter)`)

// delicate finds subjects that are never offered for keeping. People can still write them down themselves.
var delicate = regexp.MustCompile(`(?i)\b(allerg\w*|ill(ness)?|sick|disease|cancer|diabet\w*|depress\w*|anxi\w*|therap\w*|medicat\w*|pregnan\w*|disab\w*|diagnos\w*|church|mosque|temple|synagogue|god|allah|jesus|relig\w*|christian|muslim|jew(ish)?|hindu|buddhist|atheist|vot(e|ed|ing)|party member|democrats?|republicans?|gay|lesbian|bisexual|transgender|queer|salary|debts?|password|passport|bank|drugs?|alcohol\w*|sober|divorc\w*|prison)\b`)

const noCourting = platform.UserError("The host is software and only friendly. Romance has no place here, so this was not sent.")

// House holds what a group has decided for itself.
type House struct {
	About, Rules, Help, Zone, WeekDone string
	RulesN, WeekRoom                   int64
	Weekday                            int64
	Words                              []string
	Row                                Row
}

func (s *service) house(db reader, ws int64) House {
	r, _ := db.One("SELECT * FROM house WHERE workspace_id=?", ws)
	h := House{About: r.S("about"), Rules: r.S("rules"), RulesN: r.I("rules_n"), Help: r.S("help"), Zone: r.S("zone"), Words: list(r.S("words")), Weekday: r.I("weekday"), WeekRoom: r.I("week_room"), WeekDone: r.S("week_done"), Row: r}
	if r == nil {
		h.Rules, h.RulesN, h.Weekday, h.Zone, h.Row = defaultRules, 1, -1, "UTC", Row{}
	}
	return h
}

// allowed refuses sexual content and the words a group has excluded. It is a list of words, so it misses things.
func (h House) allowed(texts ...string) error {
	for _, t := range texts {
		t = hidden.Replace(t)
		if crossing.MatchString(harmless.ReplaceAllString(t, " ")) {
			return noSex
		}
		if len(h.Words) > 0 {
			ws := words(t)
			for _, w := range h.Words {
				if find(ws, words(w)) >= 0 {
					return platform.UserError("“" + platform.Trunc(40, w) + "” is not used in this group. The managers keep that list under House rules.")
				}
			}
		}
	}
	return nil
}

func inDanger(t string) bool { return danger.MatchString(hidden.Replace(t)) }

const defaultHelp = "If you are in danger right now, call your local emergency number. Free helplines in many countries are listed at findahelpline.com."

const defaultRules = "Be kind. Ask before you repeat what somebody told you.\nDisagree with ideas, not with people.\nSay it to a manager when something is wrong."

func (h House) help() string {
	if h.Help != "" {
		return h.Help
	}
	return defaultHelp
}
