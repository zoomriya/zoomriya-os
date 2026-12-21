package main

import (
	"strings"
	"testing"
)

func TestChatNeverReachesTheBoxsTools(t *testing.T) {
	chat, box, unsure := 0.03, 0.97, 0.4
	for _, c := range []struct {
		box  *float64
		tool bool // a tool is picked, though the model would rather say "other"
		pick bool // the model is asked to pick
		none bool // and may pick none
	}{{&chat, false, false, false}, {&box, false, true, false}, {&unsure, false, true, true}, {nil, false, true, true}} {
		model := &fakeModel{loaded: true, box: c.box}
		b := myiraBox(t, model, &fakeApp{})
		w, _ := b.do("POST", "/api/myira/ask", map[string]any{"question": "My vacuum lost suction", "help": help})
		if done := last(events(t, w)); done["answer"] != "The library is half full." {
			t.Errorf("no answer: %v", done)
		}
		schema, _ := model.asked[0]["json_schema"].(map[string]any)
		if (schema != nil) != c.pick {
			t.Fatalf("asked to pick: %v", model.asked[0])
		}
		if schema == nil {
			continue
		}
		choices := schema["properties"].(map[string]any)["pick"].(map[string]any)["enum"].([]any)
		if none := choices[len(choices)-1] == "other"; none != c.none {
			t.Errorf("may pick none: %v", none)
		}
	}
}

func TestTheAppIsToldWhatItIsAbout(t *testing.T) {
	chat := 0.02
	model, app := &fakeModel{loaded: true, box: &chat}, &fakeApp{on: true}
	b := myiraBox(t, model, app)
	b.do("POST", "/api/myira/ask", map[string]any{"question": "and for a soft one?", "earlier": []any{
		map[string]any{"role": "user", "content": "how do I boil an egg?"}, map[string]any{"role": "assistant", "content": "Ten minutes."}}})
	if app.last["about"] != aboutChat {
		t.Fatalf("%v", app.last["about"])
	}
	asked := model.routed[0]["messages"].([]any)[1].(map[string]any)["content"].(string)
	if !strings.Contains(asked, "boil an egg") || !strings.HasSuffix(asked, "The message: and for a soft one?") {
		t.Errorf("%q", asked)
	}
	for _, q := range []string{"hi", "what time is it?", "How much space is left?", "/web cats", "my son is bleeding"} {
		b.do("POST", "/api/myira/ask", map[string]any{"question": q})
		if app.last["about"] != nil {
			t.Errorf("%q needs no word of the model's", q)
		}
	}
	if len(model.routed) != 1 {
		t.Errorf("asked %d times", len(model.routed))
	}
}
