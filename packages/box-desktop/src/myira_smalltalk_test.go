package main

import "testing"

func TestSmallTalkIsAnsweredByCode(t *testing.T) {
	b := myiraBox(t, &fakeModel{loaded: false}, &fakeApp{}) // the model is never asked
	for q, say := range map[string]string{
		"hi": sayHello, "Hello there!": sayHello, "Bonjour": sayHello,
		"thank you so much": sayThanks, "merci beaucoup": sayThanks, "ok": sayThanks, "How are you?": sayHowAreYou, "Ça va ?": sayHowAreYou,
		"Comment vas-tu ?": sayHowAreYou, "who are you?": sayWhoAndWhat, "Qui es-tu ?": sayWhoAndWhat, "What can you do?": sayWhoAndWhat, "Bye!": sayBye,
	} {
		w, _ := b.do("POST", "/api/myira/ask", map[string]any{"question": q, "help": help})
		if done := last(events(t, w)); done["say"] != say {
			t.Errorf("%q: %v", q, done)
		}
	}
	for _, q := range []string{"hi, how much space is left?", "thanks, now open the logs", "In Control Panel: what is this?", "help me with the network", "there", ""} {
		if say := smallTalk(q); say != "" {
			t.Errorf("%q is a question, not %s", q, say)
		}
	}
}
