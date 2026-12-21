package main

// The words box-desktopd says itself, in the admin's language: the page's own
// translations (po/<lang>.po, made into dist/words/<lang>.json by the web
// build), so a new language needs its po file and nothing here.

import (
	"encoding/json"
	"io/fs"
	"strings"
	"sync"
)

// N_ marks words for scripts/i18n.py to collect; tr says them.
func N_(english string) string { return english }

var (
	wordsMu   sync.Mutex
	wordsRead = map[string]map[string]string{}
)

// tr: the words in lang, or as they are in English when it has none.
func tr(lang, english string) string {
	if lang == "" || lang == "en" {
		return english
	}
	wordsMu.Lock()
	defer wordsMu.Unlock()
	words, read := wordsRead[lang]
	if !read {
		words = map[string]string{}
		if raw, err := fs.ReadFile(built, "dist/words/"+lang+".json"); err == nil {
			var all map[string]any
			json.Unmarshal(raw, &all)
			for k, v := range all {
				if said, ok := v.(string); ok && k != "" {
					words[k] = said
				}
			}
		}
		wordsRead[lang] = words
	}
	if said := words[english]; said != "" {
		return said
	}
	return english
}

// trPage: "Control Panel > Network", each part as the screen names it.
func trPage(lang, where string) string {
	parts := strings.Split(where, " > ")
	for i := range parts {
		parts[i] = tr(lang, parts[i])
	}
	return strings.Join(parts, " > ")
}

// fill puts the parts in: fill("In {page}: {text}", "page", p, "text", t).
func fill(words string, parts ...string) string {
	for i := 0; i+1 < len(parts); i += 2 {
		parts[i] = "{" + parts[i] + "}"
	}
	return strings.NewReplacer(parts...).Replace(words)
}
