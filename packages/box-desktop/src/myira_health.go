package main

// "Is everything OK with the box?": code looks at the drives, the space, the
// OS's files, the certificate and the last backup, and says what needs
// attention, in the admin's language. No model.

import (
	"encoding/json"
	"fmt"
	"strings"
)

// nearlyFull: from this much of a disk used, it is worth saying.
const nearlyFull = 0.9

func (s *Server) boxHealth(by string, args map[string]any) (any, error) {
	lang := textArg(args, "lang")
	wrong, fine, unread := []string{}, []string{}, []string{}
	// look asks the box one thing; say gives what needs attention, if anything.
	look := func(what, op string, into any, say func() []string) {
		answer, err := s.askAgent(by, op, nil)
		if err == nil {
			raw, _ := json.Marshal(answer)
			err = json.Unmarshal(raw, into)
		}
		if err != nil {
			unread = append(unread, tr(lang, what))
			return
		}
		if found := say(); len(found) > 0 {
			wrong = append(wrong, found...)
		} else {
			fine = append(fine, tr(lang, what))
		}
	}

	var drives struct {
		Drives []struct{ Name, Model, Health string }
	}
	look(N_("the drives"), "disk-health", &drives, func() (found []string) {
		for _, d := range drives.Drives {
			switch d.Health {
			case "check-soon":
				found = append(found, fill(tr(lang, N_("The drive {drive} should be checked soon.")), "drive", d.Model))
			case "replace-now":
				found = append(found, fill(tr(lang, N_("The drive {drive} is failing. Replace it now.")), "drive", d.Model))
			}
		}
		return
	})

	type space struct {
		Size float64 `json:"size_bytes"`
		Used float64 `json:"used_bytes"`
	}
	var storage struct{ System, Library space }
	look(N_("the space"), "storage", &storage, func() (found []string) {
		for _, d := range []struct {
			full string
			space
		}{{N_("The box's own disk is {percent}% full."), storage.System}, {N_("The family's library is {percent}% full."), storage.Library}} {
			if d.Size > 0 && d.Used/d.Size >= nearlyFull {
				found = append(found, fill(tr(lang, d.full), "percent", fmt.Sprintf("%.0f", 100*d.Used/d.Size)))
			}
		}
		return
	})

	var security struct {
		Integrity struct {
			Checked string
			Clean   *bool
		}
		Certificate struct{ Problems []string }
		Firewall    struct{ On *bool }
	}
	look(N_("the security"), "security", &security, func() (found []string) {
		if i := security.Integrity; i.Checked != "" && i.Clean != nil && !*i.Clean {
			found = append(found, tr(lang, N_("Some of the OS's files changed. Control Panel > Security shows which.")))
		}
		if on := security.Firewall.On; on != nil && !*on {
			found = append(found, tr(lang, N_("The firewall is off.")))
		}
		if len(security.Certificate.Problems) > 0 {
			found = append(found, tr(lang, N_("The certificate has a problem. Control Panel > Security says what.")))
		}
		return
	})

	var backups struct {
		Last *struct {
			Done, OK bool
			Error    string
		}
	}
	look(N_("the backups"), "backups", &backups, func() (found []string) {
		if l := backups.Last; l != nil && l.Done && !l.OK {
			found = append(found, strings.TrimSpace(tr(lang, N_("The last backup didn't work."))+" "+l.Error))
		}
		return
	})

	said := map[string]any{"everything_ok": len(wrong) == 0 && len(unread) == 0, "needs_attention": wrong, "fine": fine}
	if len(unread) > 0 {
		said["could_not_check"] = unread
	}
	return said, nil
}

// healthWords: what boxHealth found, as she says it.
func healthWords(result, lang string) string {
	var found struct {
		OK     *bool    `json:"everything_ok"`
		Wrong  []string `json:"needs_attention"`
		Fine   []string `json:"fine"`
		Unread []string `json:"could_not_check"`
	}
	if json.Unmarshal([]byte(result), &found) != nil || found.OK == nil {
		return ""
	}
	said := []string{}
	switch {
	case *found.OK:
		said = append(said, tr(lang, N_("Everything is fine.")))
	case len(found.Wrong) > 0:
		said = append(said, tr(lang, N_("This needs your attention:")))
		for _, w := range found.Wrong {
			said = append(said, "- "+w)
		}
	}
	if len(found.Fine) > 0 {
		said = append(said, fill(tr(lang, N_("Checked, with no issues: {list}.")), "list", strings.Join(found.Fine, ", ")))
	}
	if len(found.Unread) > 0 {
		said = append(said, fill(tr(lang, N_("I couldn't check: {list}.")), "list", strings.Join(found.Unread, ", ")))
	}
	return strings.Join(said, "\n")
}
