package main

// What code can tell from the words alone: which tool a plain question about
// the box is for, so the small model isn't asked to pick, and the answer
// from that tool's figures. Both Myiras use it (the app gets it as "picked").

import (
	"encoding/json"
	"fmt"
	"regexp"
	"strings"
)

var (
	withBox = `(?: (?:with|on|in) (?:the|my|our) box)?(?: today| now| right now)?`
	// "Is everything OK?", about the box as a whole.
	asksHealth = regexp.MustCompile(`(?i)^(?:(?:is|are) (?:everything|all|things) (?:ok|okay|fine|good|well|alright|all right|working)` + withBox +
		`|is (?:the|my|our) box (?:ok|okay|fine|healthy|well|working)(?: well)?|how(?:'s| is) (?:the|my|our) box(?: doing)?(?: today)?` +
		`|(?:is there )?(?:anything wrong|something wrong|a problem|any problems?)` + withBox + `|does (?:anything|the box) need (?:my )?attention` +
		`|(?:est-ce que )?tout va bien(?: (?:avec|sur) la box)?|comment va la box|(?:est-ce qu'il )?y a(?:-t-il)? (?:un|des) problèmes?(?: (?:avec|sur) la box)?)$`)
	asksSpace = regexp.MustCompile(`(?i)^(?:how much (?:free )?(?:space|storage|room|disk space) (?:is |do (?:i|we) |does (?:it|the box) )?(?:still )?(?:have )?(?:left|free|available|remaining)?` + withBox +
		`|how full (?:is|are) (?:the |my |our )?(?:box|disks?|drives?|storage|it)` +
		`|(?:il reste )?combien d'espace (?:reste-t-il|il reste|libre|est libre|disponible)?(?: ?sur la box)?|quel espace reste-t-il(?: sur la box)?)$`)
	asksBusy = regexp.MustCompile(`(?i)^(?:what(?:'s| is)|which app is|who is) (?:using|eating|hogging|taking|slowing)(?: up| down)? (?:all )?(?:the |my |our )?(?:processor|cpu|memory|ram|box)(?: up| down)?` + withBox +
		`|(?:qu'est-ce qui|quelle appli) (?:utilise|occupe|ralentit) (?:le processeur|la mémoire|la box)$`)
	asksWhat = regexp.MustCompile(`(?i)^(?:what|à quoi|c'est quoi|qu'est-ce)`)
	asksHow  = regexp.MustCompile(`(?i)^(?:how (?:do|can|could|should|to)\b|where\b|what (?:is|does|can i do in)\b|what's\b|comment\b|où\b|à quoi\b|c'est quoi\b|qu'est-ce que\b)`)
)

// A question is never a change: "when does the box restart by itself?" must
// not move the hour. Unless it is a request put as a question ("can you…",
// "how about…").
var (
	asksToKnow = regexp.MustCompile(`^(?:(?:and|so|hey|hi|ok|okay|myira|et|alors|dis|salut|bonjour)[ ,]+)*(?:when|which|who|why|how|where|what|what's|is|are|was|were|am i|does|did|do (?:we|i|you|they)|have (?:we|i|you)|has|quand|quel|quels|quelle|quelles|à quel|à quelle|de quelle?|qui|pourquoi|combien|comment|où|que|qu'est-ce|est-ce|y a-t-il|il y a|c'est)\b`)
	asksToDo   = regexp.MustCompile(`\b(?:(?:how|what) about|(?:can|could|would|will) you|why don't (?:you|we)|do you mind|(?:peux|pourrais|veux)-tu|tu (?:peux|pourrais|veux)|(?:pouvez|pourriez|voulez)-vous|vous (?:pouvez|pourriez)|possible de|possible to|et si)\b`)
)

// asksOnly: the question only wants to know something.
func asksOnly(question string) bool {
	q := plainly(question)
	return asksToKnow.MatchString(q) && !asksToDo.MatchString(q)
}

// plainly: the question without its ending and politeness.
func plainly(question string) string {
	q := strings.ToLower(strings.Join(strings.Fields(strings.ReplaceAll(question, "’", "'")), " "))
	return strings.TrimSpace(strings.Trim(strings.TrimSuffix(strings.TrimRight(q, " ?!."), " please"), " ?!.,"))
}

// codePick: the tool the words alone ask for, or "".
func codePick(question, lang string) (name string, args map[string]any) {
	q := plainly(question)
	switch {
	case asksHealth.MatchString(q):
		return "health", map[string]any{}
	case asksSpace.MatchString(q):
		return "storage", map[string]any{}
	case asksBusy.MatchString(q):
		return "resources", map[string]any{}
	case asksWeather(question) && !elsewhere.MatchString(question):
		return "weather", map[string]any{}
	}
	if m := openWords.FindStringSubmatch(question); m != nil && !folderWords.MatchString(question) && !moreAsked.MatchString(question) {
		if page := pageFor(m[1]); page != nil {
			return "open_page", map[string]any{"page": page.key()}
		}
	}
	if asksHow.MatchString(q) {
		found := guideFor(q, lang)
		// "What is…" is about a window only: "what's the IP address?" asks
		// for the address, not for its page.
		if found["covered"] == true && (!asksWhat.MatchString(q) || found["window"] == true) {
			return "guide", map[string]any{"about": question}
		}
	}
	return "", nil
}

// figures: the answer from a tool's figures, for the plain questions above.
func figures(step Step, question, lang string) string {
	q := plainly(question)
	switch {
	case step.Name == "weather" && asksWeather(question):
		return weatherSaid(step.Result, question, lang)
	case step.Name == "storage" && asksSpace.MatchString(q):
		type space struct {
			Size any `json:"size_bytes"`
			Free any `json:"free_bytes"`
		}
		var s struct{ System, Library space }
		if json.Unmarshal([]byte(step.Result), &s) != nil {
			return ""
		}
		said := []string{}
		for _, d := range []struct {
			words string
			space
		}{{N_("The family's library: {free} free of {size}."), s.Library}, {N_("The box's own disk: {free} free of {size}."), s.System}} {
			if d.Size != nil && d.Free != nil {
				said = append(said, fill(tr(lang, d.words), "free", fmt.Sprint(d.Free), "size", fmt.Sprint(d.Size)))
			}
		}
		return strings.Join(said, "\n")
	case step.Name == "resources" && asksBusy.MatchString(q):
		var r struct {
			CPU      float64 `json:"cpu_percent"`
			Total    any     `json:"memory_total_bytes"`
			Used     any     `json:"memory_used_bytes"`
			Services []struct {
				Name   string
				CPU    float64 `json:"cpu_percent"`
				Memory any     `json:"memory_bytes"`
			}
		}
		if json.Unmarshal([]byte(step.Result), &r) != nil || len(r.Services) == 0 {
			return ""
		}
		said := []string{fill(tr(lang, N_("Processor: {percent}% busy. Memory: {used} of {total} used.")),
			"percent", decimal(r.CPU, lang), "used", fmt.Sprint(r.Used), "total", fmt.Sprint(r.Total)), tr(lang, N_("The busiest now:"))}
		for i, svc := range r.Services {
			if i == 3 {
				break
			}
			said = append(said, "- "+fill(tr(lang, N_("{name}: processor {percent}%, memory {memory}")),
				"name", svc.Name, "percent", decimal(svc.CPU, lang), "memory", fmt.Sprint(svc.Memory)))
		}
		return strings.Join(said, "\n")
	}
	return ""
}

func decimal(n float64, lang string) string {
	said := fmt.Sprintf("%.1f", n)
	if lang == "fr" {
		said = strings.Replace(said, ".", ",", 1)
	}
	return said
}
