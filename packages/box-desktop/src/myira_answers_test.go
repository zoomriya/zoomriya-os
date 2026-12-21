package main

import (
	"encoding/json"
	"io/fs"
	"strings"
	"testing"
)

func TestAHowToIsSaidAsWritten(t *testing.T) {
	for _, c := range []struct{ lang, question, where string }{
		{"en", "Where do I change the wallpaper?", "Control Panel > Appearance"},
		{"en", "How do I pair a phone?", "Control Panel > Devices"},
		{"en", "How do I install an app?", "App Center > Add from file"},
		{"fr", "Comment faire une sauvegarde ?", "Gestionnaire de stockage > Sauvegardes"},
		{"fr", "Comment changer le fond d'écran ?", "Panneau de configuration > Apparence"},
		{"fr", "Comment ajouter un compte pour mon fils ?", "Panneau de configuration > Personnes"},
	} {
		if _, err := fs.Stat(built, "dist/words/fr.json"); err != nil && c.lang == "fr" {
			t.Skip("the page isn't built here: no French")
		}
		raw, _ := json.Marshal(guideFor(c.question, c.lang))
		said := doneWords(Step{App: toolApp, Name: "guide", Result: string(raw)}, c.lang)
		if said == "" {
			said = string(raw) // no topic clearly ahead: the model words the nearest
			t.Logf("%q goes to the model: %.200s", c.question, said)
		}
		if !strings.Contains(strings.ReplaceAll(said, `\u003e`, ">"), c.where) {
			t.Errorf("%q: %.300s", c.question, said)
		}
	}
	if found := guideFor("How do I boil an egg?", "en"); found["topics"] != nil {
		t.Errorf("an egg isn't in the guide: %v", found)
	}
}

func TestIsEverythingOKIsAnsweredByCode(t *testing.T) {
	for result, want := range map[string]string{
		`{"everything_ok":true,"needs_attention":[],"fine":["the drives","the space"]}`:                         "Everything is fine.\nChecked, with no issues: the drives, the space.",
		`{"everything_ok":false,"needs_attention":["The firewall is off."],"fine":["the drives"]}`:              "This needs your attention:\n- The firewall is off.\nChecked, with no issues: the drives.",
		`{"everything_ok":false,"needs_attention":[],"fine":["the drives"],"could_not_check":["the security"]}`: "Checked, with no issues: the drives.\nI couldn't check: the security.",
	} {
		if said := healthWords(result, "en"); said != want {
			t.Errorf("%s\n%q", result, said)
		}
	}
}

func TestCodePicksPlainQuestions(t *testing.T) {
	for _, c := range []struct{ lang, question, tool string }{
		{"en", "Is everything ok with the box?", "health"}, {"en", "how is the box doing today?", "health"}, {"fr", "Est-ce que tout va bien ?", "health"},
		{"en", "How much space is left?", "storage"}, {"en", "how full is the disk", "storage"}, {"fr", "Combien d'espace reste-t-il ?", "storage"},
		{"en", "What's eating the processor?", "resources"}, {"en", "open the logs", "open_page"},
		{"en", "How do I pair a phone?", "guide"}, {"en", "Where do I change the wallpaper?", "guide"}, {"en", "What is Control Panel for?", "guide"},
		// Ordinary conversation, or for the model to read.
		{"en", "How do I boil an egg?", ""}, {"en", "Where is the Eiffel Tower?", ""}, {"en", "How do I clean the bathroom?", ""},
		{"en", "What is a computer virus?", ""}, {"en", "Is everything ok with Sam?", ""}, {"en", "How much space is there between stars?", ""},
		{"en", "Make it dark", ""}, {"fr", "Comment cuire du riz ?", ""}, {"en", "What is the capital of Peru?", ""}, {"en", "open the folder /data", ""},
		{"en", "What's wrong with my car?", ""}, {"en", "What's the IP address?", ""}, {"en", "What is Log Center?", "guide"}, {"fr", "À quoi sert le Panneau de configuration ?", "guide"}, {"en", "How do I open a jar?", ""}, {"en", "Where can I buy a drive?", ""},
	} {
		if name, _ := codePick(c.question, c.lang); name != c.tool {
			t.Errorf("%q: %q, not %q", c.question, name, c.tool)
		}
	}
}

func TestPlainQuestionsAreAnsweredFromTheFigures(t *testing.T) {
	storage := `{"system":{"size_bytes":"250 GB","free_bytes":"209 GB"},"library":{"size_bytes":"4.0 TB","free_bytes":"2.7 TB"}}`
	if said := codeWords(Step{App: toolApp, Name: "storage", Result: storage}, "How much space is left?", "en"); said !=
		"The family's library: 2.7 TB free of 4.0 TB.\nThe box's own disk: 209 GB free of 250 GB." {
		t.Errorf("%q", said)
	}
	if said := codeWords(Step{App: toolApp, Name: "storage", Result: storage}, "Will a 3 TB film fit?", "en"); said != "" {
		t.Errorf("for the model: %q", said)
	}
}
