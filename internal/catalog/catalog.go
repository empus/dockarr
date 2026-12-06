// Package catalog holds the service manifests dockarr can deploy. Each service
// is one YAML file in manifests/, embedded in the binary. Adding a service
// means adding a manifest; no Go changes are needed.
package catalog

import (
	"cmp"
	"embed"
	"fmt"
	"io/fs"
	"path"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"text/template"

	"go.yaml.in/yaml/v3"
)

//go:embed manifests/*.yaml global.yaml
var files embed.FS

// Setting types.
const (
	TypeString  = "string"
	TypeSecret  = "secret" // sealed at rest, never sent to the browser, written to a 0600 env file
	TypeBool    = "bool"
	TypeInt     = "int"
	TypeEnum    = "enum"
	TypePath    = "path"    // absolute host path
	TypeRelPath = "relpath" // folder inside the data share, e.g. "tv"
)

// Volume sources other than an absolute host path.
const (
	SourceAppData = "appdata" // <appdata>/<service id>, created and owned by PUID:PGID
	SourceData    = "data"    // the media/download share, e.g. /data
	SourceScratch = "scratch" // local fast disk for in-progress downloads
)

// Setting is one user-configurable value.
type Setting struct {
	Key      string   `yaml:"key" json:"key"`
	Label    string   `yaml:"label" json:"label"`
	Help     string   `yaml:"help" json:"help,omitempty"`
	Type     string   `yaml:"type" json:"type" enum:"string,secret,bool,int,enum,path,relpath"`
	Default  string   `yaml:"default" json:"default,omitempty"`
	Options  []string `yaml:"options" json:"options,omitempty"`
	Required bool     `yaml:"required" json:"required,omitempty"`
	Generate bool     `yaml:"generate" json:"generate,omitempty" doc:"A random value is created automatically; no need to enter one"`
}

// Port is a published container port. Its host side is a setting named
// "port_<container>", added automatically.
type Port struct {
	Container int    `yaml:"container" json:"container"`
	Host      int    `yaml:"host" json:"host"`
	Protocol  string `yaml:"protocol" json:"protocol,omitempty" enum:"tcp,udp"`
	Name      string `yaml:"name" json:"name"`
}

// Volume mounts a source (see Source* constants, or an absolute host path).
type Volume struct {
	Source   string `yaml:"source"`
	Target   string `yaml:"target"`
	ReadOnly bool   `yaml:"read_only"`
}

// ConfigFile is a file dockarr writes into a service's app data folder on
// every apply of that service, e.g. an access policy the image reads at start.
// Its content is a template, like env values, but may not use secrets: keep
// those in env vars the file refers to.
type ConfigFile struct {
	Path    string `yaml:"path"` // relative to the app data folder
	Content string `yaml:"content"`
}

// Manifest describes one deployable service.
type Manifest struct {
	ID          string    `yaml:"id" json:"id"`
	Name        string    `yaml:"name" json:"name"`
	Description string    `yaml:"description" json:"description"`
	Category    string    `yaml:"category" json:"category"`
	Image       string    `yaml:"image" json:"image"`
	Tag         string    `yaml:"tag" json:"tag"`
	Default     bool      `yaml:"default" json:"default" doc:"Enabled on a new install"`
	Requires    []string  `yaml:"requires" json:"requires"`
	NeedsGlobal []string  `yaml:"needs_global" json:"-"` // shared settings that must be set before it's applied, e.g. app_password
	Network     string    `yaml:"network" json:"network,omitempty" doc:"Service whose network this one shares (e.g. gluetun)"`
	HostNetwork bool      `yaml:"host_network" json:"hostNetwork,omitempty" doc:"Runs on the host's network; its ports are the host's"`
	Public      bool      `yaml:"public" json:"public,omitempty" doc:"Published to the internet through the Cloudflare tunnel when that's on"`
	WebPort     int       `yaml:"web_port" json:"webPort,omitempty" doc:"Container port of the web UI"`
	Subdomain   string    `yaml:"subdomain" json:"-"` // default for the "subdomain" setting of a service with a web UI; its ID if empty
	Aliases     []string  `yaml:"aliases" json:"-"`   // default for the "aliases" setting: more names for the same app
	Ports       []Port    `yaml:"ports" json:"ports"`
	Settings    []Setting `yaml:"settings" json:"settings"`
	Notes       string    `yaml:"notes" json:"notes,omitempty"`

	// Rendering only; not part of the API.
	PUIDEnv     bool              `yaml:"puid_env" json:"-"`    // image takes PUID, PGID and TZ env vars (LinuxServer style)
	RunAsUser   bool              `yaml:"run_as_user" json:"-"` // set compose user: PUID:PGID
	Healthcheck bool              `yaml:"healthcheck" json:"-"` // image has a HEALTHCHECK; dependents wait for healthy
	Init        bool              `yaml:"init" json:"-"`
	Command     []string          `yaml:"command" json:"-"`
	Hostname    string            `yaml:"hostname" json:"-"`
	ExtraHosts  []string          `yaml:"extra_hosts" json:"-"`
	CapAdd      []string          `yaml:"cap_add" json:"-"`
	Devices     []string          `yaml:"devices" json:"-"`
	Sysctls     map[string]string `yaml:"sysctls" json:"-"`
	Volumes     []Volume          `yaml:"volumes" json:"-"`
	Env         map[string]string `yaml:"env" json:"-"` // values are text/template; see stack.Render
	Files       []ConfigFile      `yaml:"files" json:"-"`

	templates map[string]*template.Template
	files     map[string]*template.Template
}

// Catalog is the loaded, validated set of manifests.
type Catalog struct {
	Services []Manifest // sorted by category order, then name
	Global   []Setting  // settings shared by all services
	byID     map[string]*Manifest
}

// Categories in display order.
var Categories = []string{"vpn", "download", "indexer", "media", "server", "subtitles", "requests", "edge", "monitoring", "maintenance"}

var idPattern = regexp.MustCompile(`^[a-z][a-z0-9_]*$`)

// TemplateFuncs are the names usable in env templates. stack.Render supplies
// the implementations; these stubs let manifests be parsed and checked here.
var TemplateFuncs = template.FuncMap{
	"setting":  func(string) string { return "" },
	"secret":   func(string) string { return "" },
	"secretOf": func(string, string) string { return "" },
	"global":   func(string) string { return "" },
	"enabled":  func(string) bool { return false },
	"routes":   func() any { return nil },
	"pbkdf2":   func(string) string { return "" },
}

// Load parses and validates the embedded catalog.
func Load() (*Catalog, error) { return LoadFS(files) }

// LoadFS parses and validates a catalog from fsys (global.yaml + manifests/*.yaml).
func LoadFS(fsys fs.FS) (*Catalog, error) {
	c := &Catalog{byID: map[string]*Manifest{}}
	raw, err := fs.ReadFile(fsys, "global.yaml")
	if err != nil {
		return nil, err
	}
	if err := yaml.Unmarshal(raw, &c.Global); err != nil {
		return nil, fmt.Errorf("global.yaml: %w", err)
	}
	if err := checkSettings("global", c.Global); err != nil {
		return nil, err
	}

	names, _ := fs.Glob(fsys, "manifests/*.yaml")
	for _, name := range names {
		raw, err := fs.ReadFile(fsys, name)
		if err != nil {
			return nil, err
		}
		var m Manifest
		dec := yaml.NewDecoder(bytesReader(raw))
		dec.KnownFields(true)
		if err := dec.Decode(&m); err != nil {
			return nil, fmt.Errorf("%s: %w", name, err)
		}
		if m.ID+".yaml" != path.Base(name) {
			return nil, fmt.Errorf("%s: id %q must match the file name", name, m.ID)
		}
		c.Services = append(c.Services, m)
	}
	slices.SortFunc(c.Services, func(a, b Manifest) int {
		if d := slices.Index(Categories, a.Category) - slices.Index(Categories, b.Category); d != 0 {
			return d
		}
		return cmpString(a.Name, b.Name)
	})
	for i := range c.Services {
		c.byID[c.Services[i].ID] = &c.Services[i]
	}
	for i := range c.Services {
		if err := c.prepare(&c.Services[i]); err != nil {
			return nil, fmt.Errorf("manifest %s: %w", c.Services[i].ID, err)
		}
	}
	return c, nil
}

// Get returns a manifest by ID.
func (c *Catalog) Get(id string) (*Manifest, bool) {
	m, ok := c.byID[id]
	return m, ok
}

// Template returns the parsed template for an env var.
func (m *Manifest) Template(key string) *template.Template { return m.templates[key] }

// FileTemplate returns the parsed template for a config file.
func (m *Manifest) FileTemplate(path string) *template.Template { return m.files[path] }

// Setting returns one of the manifest's settings.
func (m *Manifest) Setting(key string) (Setting, bool) { return findSetting(m.Settings, key) }

// SubdomainKey is the setting that holds a web app's name on the domain.
const SubdomainKey = "subdomain"

// AliasesKey is the setting that holds a web app's other names on the
// domain, comma-separated.
const AliasesKey = "aliases"

// PortKey is the setting that holds a port's host side.
func PortKey(p Port) string { return "port_" + strconv.Itoa(p.Container) }

func (c *Catalog) prepare(m *Manifest) error {
	switch {
	case !idPattern.MatchString(m.ID):
		return fmt.Errorf("invalid id")
	case m.Name == "" || m.Image == "" || m.Tag == "":
		return fmt.Errorf("name, image and tag are required")
	case !slices.Contains(Categories, m.Category):
		return fmt.Errorf("unknown category %q", m.Category)
	}
	for _, dep := range append(slices.Clone(m.Requires), m.Network) {
		if _, ok := c.byID[dep]; dep != "" && (!ok || dep == m.ID) {
			return fmt.Errorf("unknown or self dependency %q", dep)
		}
	}
	for _, k := range m.NeedsGlobal {
		if _, ok := findSetting(c.Global, k); !ok {
			return fmt.Errorf("needs unknown global setting %q", k)
		}
	}
	if m.Network != "" && !slices.Contains(m.Requires, m.Network) {
		m.Requires = append(m.Requires, m.Network)
	}
	if m.HostNetwork && m.Network != "" {
		return fmt.Errorf("host_network and network are exclusive")
	}
	for _, p := range m.Ports {
		if p.Container <= 0 || p.Host <= 0 || p.Host > 65535 || (p.Protocol != "" && p.Protocol != "tcp" && p.Protocol != "udp") {
			return fmt.Errorf("invalid port %+v", p)
		}
		if m.HostNetwork {
			if p.Host != p.Container {
				return fmt.Errorf("port %d: on the host network, host and container ports are the same", p.Container)
			}
			continue // not published, so there's no host side to set
		}
		m.Settings = append(m.Settings, Setting{
			Key: PortKey(p), Label: "Host port: " + p.Name, Type: TypeInt, Default: strconv.Itoa(p.Host), Required: true,
			Help: fmt.Sprintf("Port on the host that maps to %d inside the container.", p.Container),
		})
	}
	if m.WebPort > 0 {
		m.Settings = append(m.Settings, Setting{
			Key: SubdomainKey, Label: "Subdomain", Type: TypeString, Default: cmp.Or(m.Subdomain, m.ID),
			Help: "Its address on your domain, e.g. " + cmp.Or(m.Subdomain, m.ID) + ".example.com. dockarr creates the DNS record and certificate in Setup → Domain.",
		}, Setting{
			Key: AliasesKey, Label: "Other names", Type: TypeString, Default: strings.Join(m.Aliases, ", "),
			Help: "More subdomains for the same app, separated by commas, e.g. requests. Each gets a DNS record too.",
		})
	}
	for _, v := range m.Volumes {
		if !path.IsAbs(v.Target) || (v.Source != SourceAppData && v.Source != SourceData && v.Source != SourceScratch && !path.IsAbs(v.Source)) {
			return fmt.Errorf("invalid volume %+v", v)
		}
	}
	for _, f := range m.Files {
		hasAppData := slices.ContainsFunc(m.Volumes, func(v Volume) bool { return v.Source == SourceAppData })
		if p := path.Clean(f.Path); !hasAppData || path.IsAbs(p) || p != f.Path || p == "." || strings.HasPrefix(p, "..") {
			return fmt.Errorf("invalid file %q (needs a clean relative path and an appdata volume)", f.Path)
		}
	}
	if err := checkSettings(m.ID, m.Settings); err != nil {
		return err
	}
	m.templates, m.files = map[string]*template.Template{}, map[string]*template.Template{}
	for k, v := range m.Env {
		t, err := template.New(k).Funcs(TemplateFuncs).Option("missingkey=error").Parse(v)
		if err != nil {
			return fmt.Errorf("env %s: %w", k, err)
		}
		m.templates[k] = t
	}
	for _, f := range m.Files {
		t, err := template.New(f.Path).Funcs(TemplateFuncs).Option("missingkey=error").Parse(f.Content)
		if err != nil {
			return fmt.Errorf("file %s: %w", f.Path, err)
		}
		m.files[f.Path] = t
	}
	return nil
}

func checkSettings(owner string, settings []Setting) error {
	seen := map[string]bool{}
	for _, s := range settings {
		valid := []string{TypeString, TypeSecret, TypeBool, TypeInt, TypeEnum, TypePath, TypeRelPath}
		switch {
		case !idPattern.MatchString(s.Key) || seen[s.Key]:
			return fmt.Errorf("%s: invalid or duplicate setting %q", owner, s.Key)
		case !slices.Contains(valid, s.Type):
			return fmt.Errorf("%s: setting %s has unknown type %q", owner, s.Key, s.Type)
		case s.Type == TypeEnum && !slices.Contains(s.Options, s.Default):
			return fmt.Errorf("%s: enum %s default must be one of its options", owner, s.Key)
		case s.Generate && (s.Type != TypeSecret || s.Default != ""):
			return fmt.Errorf("%s: only secrets without a default can be generated (%s)", owner, s.Key)
		case s.Default != "" && Validate(s, s.Default) != nil:
			return fmt.Errorf("%s: setting %s: bad default: %w", owner, s.Key, Validate(s, s.Default))
		}
		seen[s.Key] = true
	}
	return nil
}

func findSetting(settings []Setting, key string) (Setting, bool) {
	i := slices.IndexFunc(settings, func(s Setting) bool { return s.Key == key })
	if i < 0 {
		return Setting{}, false
	}
	return settings[i], true
}

// GlobalSetting returns one of the global settings.
func (c *Catalog) GlobalSetting(key string) (Setting, bool) { return findSetting(c.Global, key) }

// SetGlobalDefault changes a global setting's default, for platforms where
// the built-in one doesn't fit (e.g. no /data on a Mac).
func (c *Catalog) SetGlobalDefault(key, value string) error {
	i := slices.IndexFunc(c.Global, func(s Setting) bool { return s.Key == key })
	if i < 0 {
		return fmt.Errorf("no global setting %q", key)
	}
	if err := Validate(c.Global[i], value); err != nil {
		return fmt.Errorf("default for %s: %w", key, err)
	}
	c.Global[i].Default = value
	return nil
}
