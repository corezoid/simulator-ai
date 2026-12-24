package flowcheck

import (
	"regexp"
	"slices"
	"strings"
	"unicode"
	"unicode/utf8"
)

// role is what a block is in the flowchart.
type role string

const (
	terminal role = "terminal"
	decision role = "decision"
	data     role = "data"
	call     role = "call"
	process  role = "process"
)

// roleOfID holds the ids of the platform's own blocks, lower case; every other one is the workspace's.
var roleOfID = map[string]role{
	"startstop": terminal, "terminator": terminal, "czstart": terminal, "czendsuccess": terminal, "czenderror": terminal,
	"decision": decision, "czcondition": decision,
	"data":              data,
	"predefinedprocess": call, "czcallprocess": call,
	"process": process, "apicall": process, "database": process, "delay": process, "document": process, "documents": process,
	"manualinput": process, "manualoperation": process, "offpagereference": process, "preparation": process, "storeddata": process,
	"czapicall": process, "czcallback": process, "czcode": process, "czcopytask": process, "czdatabasecall": process, "czdelay": process,
	"czgetfromqueue": process, "czgitcall": process, "czmodifytask": process, "czqueue": process, "czreplytoprocess": process,
	"czsetparameters": process, "czsum": process,
}

// NeedsKind reports a block id only the workspace's catalog explains: Block.Kind is read for no other.
func NeedsKind(blockID string) bool {
	return blockID != "" && roleOfID[strings.ToLower(blockID)] == "" && !actorGraphSign.MatchString(blockID)
}

type roleRule struct {
	words *regexp.Regexp
	role  role
}

// roleOfKind is what a workspace's own block is by its title in the catalog, whole.
var roleOfKind = []roleRule{
	{regexp.MustCompile(`(?i)^(start ?/ ?(stop|end)|terminator|start|end|початок ?/ ?кінець|початок|кінець|термінатор)$`), terminal},
	{regexp.MustCompile(`(?i)^(decision|condition|рішення|умова)$`), decision},
	{regexp.MustCompile(`(?i)^(data|input ?/ ?output|дані|введення ?/ ?виведення)$`), data},
	{regexp.MustCompile(`(?i)^(predefined process|subprocess|визначений процес|підпроцес)$`), call},
}

// roleOfPrefix: the import from Git draws a role the workspace has no block for as a step with one of
// these before its title.
var roleOfPrefix = []roleRule{
	{regexp.MustCompile(`(?i)^(start|end|початок|кінець):`), terminal},
	{regexp.MustCompile(`(?i)^(decision|рішення):`), decision},
	{regexp.MustCompile(`(?i)^(input|output|введення|виведення):`), data},
	{regexp.MustCompile(`(?i)^(call|виклик):`), call},
}

func roleBy(rules []roleRule, text string) role {
	for _, r := range rules {
		if r.words.MatchString(text) {
			return r.role
		}
	}
	return ""
}

var (
	startWords = []string{"start", "begin", "початок", "старт", "начало"}
	endWords   = []string{"end", "finish", "stop", "кінець", "фініш", "конец"}
)

// beginsWith reports a title whose first word is one of these: «Start», «End: refused», not «Startup».
func beginsWith(title string, words []string) bool {
	title = strings.ToLower(strings.TrimSpace(title))
	return slices.ContainsFunc(words, func(word string) bool {
		rest, ok := strings.CutPrefix(title, word)
		next, _ := utf8.DecodeRuneInString(rest)
		return ok && (rest == "" || unicode.IsSpace(next) || strings.ContainsRune(":.,!?", next))
	})
}

// named reports a title that is one of these words, or one before a colon: «End», «End: refused», not
// «End customer».
func named(title string, words []string) bool {
	word, _, _ := strings.Cut(title, ":")
	return slices.Contains(words, strings.ToLower(strings.Trim(word, " \t\n.,!?")))
}

func (b Block) blockID() string { return strings.ToLower(b.BlockID) }

// isDrawn reports a block of the platform's or the workspace's flowchart blocks.
func (b Block) isDrawn() bool { return b.BlockID != "" && b.aside() != Foreign }

// soundsTerminal reports a plain actor whose title only begins like a Start's or an End's: its place tells.
func (b Block) soundsTerminal() bool {
	return b.BlockID == "" && b.aside() == "" && (beginsWith(b.Title, startWords) || beginsWith(b.Title, endWords)) &&
		!named(b.Title, startWords) && !named(b.Title, endWords)
}

// isPlainTerminal reports a plain actor drawn as a Start or an End: by the word alone, or by its place.
func (b Block) isPlainTerminal() bool {
	return b.BlockID == "" && (named(b.Title, startWords) || named(b.Title, endWords) ||
		b.Opens && beginsWith(b.Title, startWords) || b.Closes && beginsWith(b.Title, endWords))
}

// retyped is the block as a step of retype leaves it.
func (b Block) retyped(name string) Block {
	b.BlockID, b.Kind = stepRoles[name].blockID, ""
	return b
}

// takes reports whether a retype gives the block a role it does not have: a title prefix goes before
// the block id, so one that has it keeps its role.
func (b Block) takes(name string) bool {
	return b.role() != stepRoles[name].role && b.retyped(name).role() == stepRoles[name].role
}

// role is a title prefix, then the block id, then that id's title; a plain actor's is in its own title.
func (b Block) role() role {
	known := roleBy(roleOfPrefix, strings.TrimSpace(b.Title))
	if known == "" {
		known = roleOfID[b.blockID()]
	}
	if known == "" {
		known = roleBy(roleOfKind, strings.TrimSpace(b.Kind))
	}
	switch {
	case known != "":
		return known
	case b.isPlainTerminal():
		return terminal
	}
	return process
}

func (b Block) saysStart() bool { return b.blockID() == "czstart" || beginsWith(b.Title, startWords) }
func (b Block) saysEnd() bool {
	return strings.HasPrefix(b.blockID(), "czend") || beginsWith(b.Title, endWords)
}

var actorGraphSign = regexp.MustCompile(`^ag[A-Z]`)

// aside is why no rule can judge the block, so it is never reported and never makes its neighbours
// look wrong; "" — it is a step.
func (b Block) aside() Aside {
	switch {
	case b.Aside != "":
		return b.Aside
	case b.blockID() == "offpagereference":
		return Unseen
	case actorGraphSign.MatchString(b.BlockID):
		return Foreign
	}
	return ""
}
