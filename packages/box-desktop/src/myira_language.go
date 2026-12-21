package main

// Myira supports English and French. A question in any other language gets one
// fixed reply, by code and without the model; the apps' Myira does the same
// (zoomriya_common.languages, which explains the rules).

import (
	"regexp"
	"strings"
	"unicode"
)

// everyday: each language's everyday words that are not also English or French.
var everyday = wordLists(
	// es
	"ayuda buenas buenos como cuando cuál cuándo cuánto cómo dime donde días dónde el estoy "+
		"está están favor gracias hace hay hola hoy las los mañana mi mis muy necesito para por "+
		"puede puedes quiero qué también tengo tiempo una",
	// de
	"auf bitte danke das der ein eine für geht gibt guten habe haben hallo heute ich ist kann "+
		"kannst mein meine mir mit morgen nicht und von wann warum welche wetter wie wo zu",
	// it
	"buongiorno che ciao cosa della di domani dove gli grazie mia mio oggi per perché posso "+
		"puoi quando questa questo sono tempo una voglio è",
	// pt
	"amanhã bom como dia está fazer hoje isso meu minha não obrigada obrigado olá onde para por "+
		"preciso qual quando quero tempo uma você",
	// nl
	"alsjeblieft dank een goedemorgen hallo het hij hoe ik jij kan kun mijn niet van vandaag "+
		"voor waar wanneer wat weer zijn",
	// pl
	"co cześć czy dobry dzień dzisiaj dziękuję gdzie jak jaka jest kiedy mam moja mój nie "+
		"pogoda proszę się",
	// ro
	"azi bună care cum este mulțumesc mâine sunt unde vreau vremea și",
	// sv
	"det hej hur idag inte jag och tack vad vädret är",
	// tr
	"bir bu bugün hava için merhaba nasıl nasılsın nerede teşekkürler",
	// vi
	"bạn chào cảm của gì hôm không là nay thời tiết tôi xin ơn",
	// tl
	"ako ang ano ba kailan ko kumusta mga ng ngayon po saan salamat",
	// id
	"apa bagaimana cuaca dan hari ini itu kasih saya selamat terima tidak yang",
	// hi
	"aaj aap hai hain kaise kya mera meri mujhe nahi",
	// ta
	"enna eppadi inniku irukkinga irukku naan vanakkam",
)

var (
	// Everyday English and French words that the languages above don't share.
	oursWords = wordLists("add ajoute ajouter and are aujourd'hui avec c'est can ce cette comment dans demain des did " +
		"do does du elle est et fais find for from has have how i il it it's j'ai je le les list ma " +
		"make mes mon montre my nous of our où please pour qu'est quand quel quelle quels qui " +
		"rappelle remind show sur ta tell that the they this to ton trouve tu vous we what what's " +
		"when where which who with you your")[0]
	// A whole short message that is only a greeting.
	otherGreetings = wordLists("cześć danke grazie hallo hej hola kumusta merhaba namaste obrigada obrigado olá salamat vanakkam")[0]

	languageWord  = regexp.MustCompile(`[\p{L}]+(?:'[\p{L}]+)?`)
	quotedWords   = regexp.MustCompile(`"[^"]*"|“[^”]*”|«[^»]*»`)
	otherNames    = `(?:spanish|german|italian|portuguese|dutch|polish|romanian|swedish|turkish|vietnamese|tagalog|filipino|indonesian|hindi|tamil|punjabi|urdu|bengali|gujarati|telugu|malayalam|sinhala|arabic|persian|farsi|hebrew|russian|ukrainian|greek|chinese|mandarin|cantonese|japanese|korean|espagnol|allemand|italien|portugais|néerlandais|polonais|roumain|suédois|turc|vietnamien|indonésien|tamoul|pendjabi|ourdou|arabe|persan|hébreu|russe|ukrainien|grec|chinois|japonais|coréen)`
	aboutLanguage = regexp.MustCompile(`(?i)\b` + otherNames + `\b|\btranslat|\btradui|\btraduct|\bmeans?\b|\bmeaning\b|` +
		`\bsignifie|\bveut dire\b|\bhow do (?:you|i) say\b|\bcomment dit-on\b`)
	speakAnother = regexp.MustCompile(`(?i)\b(?:do|can|could|will) you (?:speak|understand|talk|(?:reply|answer)(?: me)? in)\s+(?:in )?` + otherNames + `\b` +
		`|^(?:please )?(?:speak|talk|reply|answer|respond)(?: to me| me)? (?:in )?` + otherNames + `\b` +
		`|\b(?:parles-tu|parlez-vous|tu parles|vous parlez|comprends-tu|comprenez-vous)\s+(?:l'|le |en )?` + otherNames + `\b` +
		`|^(?:réponds|répondez|parle|parlez)(?:-moi)? (?:en )?` + otherNames + `\b`)
)

func wordLists(lists ...string) []map[string]bool {
	var out []map[string]bool
	for _, list := range lists {
		words := map[string]bool{}
		for _, w := range strings.Fields(list) {
			words[w] = true
		}
		out = append(out, words)
	}
	return out
}

// Words only French, and only English, has among the everyday ones.
var (
	frenchOnly  = wordLists("ai au aux avec bonjour bonsoir c'est ce cette combien comment dans de des du elle est et fais faire il j'ai je la le les ma mes merci moi mon montre mets ne nous ouvre où pas peux pour pourquoi qu'est quand que quel quelle qui raconte salut se ses si son sont sur ta te ton trouve tu un une vous y à ça écris")[0]
	englishOnly = wordLists("a an and are can could did do does for from get have hello help how i i'm is it make me my not of open please show tell thank thanks that the there these this to turn was what what's when where which who why will with would write you your")[0]
)

// askedIn: French or English, as the question is written; lang when it
// doesn't say (a name, a number). A French question gets a French answer on
// an English desktop too.
func askedIn(question, lang string) string {
	french, english := 0, 0
	for _, w := range languageWord.FindAllString(strings.ToLower(strings.ReplaceAll(question, "’", "'")), -1) {
		if i := strings.IndexByte(w, '\''); i > 0 && i <= 2 && !englishOnly[w] {
			switch w[:i] {
			case "l", "d", "n", "s", "m", "t", "qu", "j", "c":
				french++
			}
		}
		if frenchOnly[w] {
			french++
		}
		if englishOnly[w] {
			english++
		}
	}
	switch {
	case french > english:
		return "fr"
	case english > french:
		return "en"
	}
	return lang
}

// otherLanguage: the question is in, or asks Myira to speak, another language.
func otherLanguage(question string) bool {
	text := strings.TrimSpace(strings.ReplaceAll(question, "’", "'"))
	if speakAnother.MatchString(text) {
		return true
	}
	if aboutLanguage.MatchString(text) {
		return false
	}
	text = quotedWords.ReplaceAllString(text, " ")
	letters, others := 0, 0
	for _, c := range text {
		if unicode.IsLetter(c) {
			letters++
			if !unicode.Is(unicode.Latin, c) {
				others++
			}
		}
	}
	if others >= 2 && others*2 > letters {
		return true
	}
	words := languageWord.FindAllString(strings.ToLower(text), -1)
	if len(words) > 0 && len(words) <= 2 && otherGreetings[words[0]] {
		return true
	}
	most, ours := 0, 0
	for _, known := range everyday {
		found := 0
		for _, w := range words {
			if known[w] {
				found++
			}
		}
		most = max(most, found)
	}
	for _, w := range words {
		if oursWords[w] {
			ours++
		}
	}
	return most >= 2 && most > 2*ours
}
