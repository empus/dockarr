package wiring

import (
	"fmt"
	"html"
	"regexp"
	"slices"
	"strings"
)

// IndexerField is one setting a tracker asks for.
type IndexerField struct {
	Name     string         `json:"name"`
	Label    string         `json:"label"`
	Type     string         `json:"type" enum:"text,secret,checkbox,number,select,multiselect,info"`
	Help     string         `json:"help,omitempty"`
	Value    any            `json:"value" doc:"Default value, or the current one when editing (never a secret's)"`
	Saved    bool           `json:"saved,omitempty" doc:"A secret that has a value; leave it empty to keep it"`
	Options  []IndexerOpt   `json:"options,omitempty"`
	original map[string]any // the schema field
}

// IndexerOpt is a choice of a select field.
type IndexerOpt struct {
	Value any    `json:"value"`
	Name  string `json:"name"`
}

// IndexerForm is what adding one tracker needs.
type IndexerForm struct {
	IndexerDef
	Fields      []IndexerField `json:"fields"`
	Unsupported string         `json:"unsupported,omitempty" doc:"Why it can't be added from dockarr (add it in Prowlarr)"`
}

var (
	tags     = regexp.MustCompile(`<[^>]*>`)
	acronyms = regexp.MustCompile(`\b(Url|Api)\b`)
)

// form is an indexer's fields, starting with its name in Prowlarr (the
// site's own by default; the custom indexer's is the user's to choose).
func form(p provider) IndexerForm {
	f := IndexerForm{IndexerDef: def(p), Fields: []IndexerField{}}
	name := str(p["name"])
	if p[customKey] == true {
		name = ""
	}
	f.Fields = append(f.Fields, IndexerField{Name: nameField, Label: "Name", Type: "text", Value: name,
		Help: "How it's listed in Prowlarr, Sonarr and Radarr", original: map[string]any{}})
	for _, raw := range p.fields() {
		m, _ := raw.(map[string]any)
		if m == nil || m["advanced"] == true || m["hidden"] == "hidden" {
			continue
		}
		label := acronyms.ReplaceAllStringFunc(str(m["label"]), strings.ToUpper)
		fd := IndexerField{Name: str(m["name"]), Label: label, Help: str(m["helpText"]), Value: m["value"], original: m}
		switch t := str(m["type"]); {
		case t == "cardigannCaptcha":
			f.Unsupported = "It asks for a captcha when it signs in. Add it in Prowlarr instead."
			continue
		case t == "info":
			fd.Type, fd.Value = "info", strings.TrimSpace(html.UnescapeString(tags.ReplaceAllString(str(m["value"]), "")))
		case t == "checkbox", t == "number":
			fd.Type = t
		case fd.Name == "baseUrl" && len(urls(p)) == 0:
			fd.Type = "text" // an API indexer: its address, the user's for a custom one
			if p[customKey] == true {
				fd.Help = "The site's address, e.g. https://api.example.com"
			}
		case fd.Name == "baseUrl":
			fd.Type = "select"
			urls := urls(p)
			for _, u := range urls {
				fd.Options = append(fd.Options, IndexerOpt{u, str(u)})
			}
			if len(fd.Options) > 0 && fd.Value == nil {
				fd.Value = fd.Options[0].Value
				m["value"] = fd.Value // the site's main address unless another is picked
			}
		case t == "select":
			fd.Type = "select"
			if _, multi := m["value"].([]any); multi {
				fd.Type = "multiselect"
			}
			opts, _ := m["selectOptions"].([]any)
			for _, o := range opts {
				om, _ := o.(map[string]any)
				fd.Options = append(fd.Options, IndexerOpt{om["value"], str(om["name"])})
			}
			if len(fd.Options) == 0 {
				continue // Prowlarr fills its options in later (e.g. a Newznab site's categories); keep its default
			}
		case t == "password", m["privacy"] == "password", m["privacy"] == "apiKey":
			fd.Type = "secret"
		default:
			fd.Type = "text"
		}
		f.Fields = append(f.Fields, fd)
	}
	prio := defaultPriority(p)
	if p["id"] != nil { // editing: its own, within the range dockarr offers
		prio = min(max(priority(p), 1), maxPriority)
	}
	f.Fields = append(f.Fields, IndexerField{Name: priorityField, Label: "Priority", Type: "number", Value: prio,
		Help:     "1 to 25; 1 is highest. Sonarr and Radarr prefer releases from higher-priority indexers when they're otherwise equal.",
		original: map[string]any{}})
	return f
}

// maxPriority is the lowest priority offered (Prowlarr allows up to 50).
const maxPriority = 25

// defaultPriority favours Usenet indexers (1) over private trackers (10):
// Usenet downloads are faster and need no seeding. Public trackers, with
// more fakes and malware, come last (25).
func defaultPriority(p provider) int {
	switch {
	case protocol(p) == "usenet":
		return 1
	case public(p):
		return maxPriority
	}
	return 10
}

// urls are a site's addresses to choose from. Prowlarr's API indexers list
// one empty address: theirs is typed in.
func urls(p provider) []any {
	u, _ := p["indexerUrls"].([]any)
	return slices.DeleteFunc(slices.Clone(u), func(x any) bool { return str(x) == "" })
}

// apply validates submitted values against an indexer's form and sets them
// on it. When editing, an empty secret keeps the saved one.
func apply(p provider, values map[string]any, editing bool) error {
	f := form(p)
	if f.Unsupported != "" {
		return &Rejected{f.Unsupported}
	}
	for name, v := range values {
		i := slices.IndexFunc(f.Fields, func(fd IndexerField) bool { return fd.Name == name && fd.Type != "info" })
		if i < 0 {
			return &Rejected{"unknown field " + name}
		}
		fd := f.Fields[i]
		if editing && fd.Type == "secret" && v == "" {
			continue
		}
		if err := fd.set(v); err != nil {
			return err
		}
		if name == nameField {
			s := strings.TrimSpace(str(v))
			if s == "" || len(s) > 100 {
				return &Rejected{"give it a name"}
			}
			p["name"] = s
		}
		if name == priorityField {
			n := num(v)
			if n != float64(int(n)) || n < 1 || n > maxPriority {
				return &Rejected{fmt.Sprintf("Priority: a whole number from 1 to %d", maxPriority)}
			}
			p["priority"] = int(n)
		}
	}
	if p[customKey] == true && values[nameField] == nil {
		return &Rejected{"give it a name"}
	}
	if !editing && values[priorityField] == nil {
		p["priority"] = defaultPriority(p)
	}
	return nil
}

// set validates one submitted value against its field and stores it.
func (fd IndexerField) set(v any) error {
	bad := &Rejected{fd.Label + ": invalid value"}
	if v == nil {
		return nil // keeps the definition's default
	}
	switch fd.Type {
	case "checkbox":
		if _, ok := v.(bool); !ok {
			return bad
		}
	case "number":
		if _, ok := v.(float64); !ok {
			return bad
		}
	case "select":
		if !slices.ContainsFunc(fd.Options, func(o IndexerOpt) bool { return o.Value == v }) {
			return bad
		}
	case "multiselect":
		list, ok := v.([]any)
		if !ok {
			return bad
		}
		for _, x := range list {
			if !slices.ContainsFunc(fd.Options, func(o IndexerOpt) bool { return o.Value == x }) {
				return bad
			}
		}
	case "text", "secret":
		s, ok := v.(string)
		if !ok || len(s) > 8192 {
			return bad
		}
	default:
		return bad
	}
	fd.original["value"] = v
	return nil
}
