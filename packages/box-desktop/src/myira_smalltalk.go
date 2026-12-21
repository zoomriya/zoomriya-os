package main

// "Hi", "thanks", "who are you?": a whole message that is only small talk is
// answered by code, at once, never by the model or a tool. The apps' Myira
// does the same with her own words (zoomriya_common.small_talk).

import (
	"strings"
)

// What the page says for each (the SAY table in MyiraPanel.svelte).
const (
	sayHello      = "hello"
	sayThanks     = "thanks"
	sayBye        = "bye"
	sayHowAreYou  = "how_are_you"
	sayWhoAndWhat = "who_and_what"
)

var (
	smallWords = map[string]string{}
	// Words that may ride along: "hi there", "thank you so much".
	riding = wordLists("there myira again so very much a lot beaucoup")[0]
)

func init() {
	for say, phrases := range map[string]string{
		sayHello: "hi|hello|hey|hiya|howdy|greetings|good morning|good afternoon|good evening|bonjour|bonsoir|salut|allo|allô|coucou",
		sayThanks: "thanks|thank you|thx|cheers|great|awesome|cool|nice|perfect|ok|okay|got it|ok thanks|okay thanks|great thanks|" +
			"good job|well done|merci|parfait|super|d'accord",
		sayBye:       "bye|goodbye|bye bye|see you|good night|au revoir|à bientôt|bonne nuit",
		sayHowAreYou: "how are you|how are you today|how are you doing|how's it going|what's up|ça va|comment ça va|comment vas-tu|comment allez-vous",
		sayWhoAndWhat: "who are you|what are you|what's your name|what is your name|what can you do|what can i ask|what can i ask you|help|" +
			"qui es-tu|qui êtes-vous|que peux-tu faire|aide",
	} {
		for _, p := range strings.Split(phrases, "|") {
			smallWords[strings.Join(languageWord.FindAllString(p, -1), " ")] = say
		}
	}
}

// smallTalk: what to say to a message that is only small talk; "" for anything
// with a request in it.
func smallTalk(question string) string {
	words := languageWord.FindAllString(strings.ToLower(strings.ReplaceAll(question, "’", "'")), -1)
	for n := len(words); n > 0; n-- {
		if say := smallWords[strings.Join(words[:n], " ")]; say != "" {
			return say
		}
		if !riding[words[n-1]] {
			break
		}
	}
	return ""
}
