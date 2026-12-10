package stack

import (
	"cmp"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"maps"
	"path"
	"slices"
	"strconv"
	"strings"
	"text/template"

	"github.com/empus/dockarr/internal/catalog"
)

// Paths says where the stack's files live.
type Paths struct {
	Dir         string // stack directory as dockarr sees it, e.g. /config/stack
	AppData     string // app data directory as dockarr sees it, e.g. /config/appdata
	HostAppData string // the same directory as the Docker host sees it, e.g. /opt/dockarr/appdata
	Backups     string // backups directory as dockarr sees it, e.g. /config/backups
	HostBackups string // the same directory as the Docker host sees it
	// Self is dockarr's web UI as the stack's containers reach it, e.g.
	// http://host.docker.internal:8484, so it gets a name on the domain too.
	// Empty when dockarr serves HTTPS with its own certificate.
	Self string
	// NoHostNetwork is set when Docker runs in a VM (Docker Desktop), where
	// the host's network is the VM's and can't be reached from the LAN.
	// Services that want the host's network get published ports instead.
	NoHostNetwork bool
	// Arch is the Docker host's CPU architecture, e.g. "arm64": dockarr's
	// own, as it runs on the same machine. It picks images published per
	// architecture (catalog.Manifest.ARM64Tag).
	Arch string
}

// Issue is a problem that blocks applying a service.
type Issue struct {
	Service string `json:"service" doc:"Service ID, or 'global'"`
	Message string `json:"message"`
}

// Rendered is the full desired stack.
type Rendered struct {
	File    File
	Secrets map[string][]byte            // env file per service that has secret values
	Files   map[string]map[string][]byte // service → config file path → content
	INI     map[string]INIPatch          // service → keys to set in its own config
	Issues  []Issue
}

// INIPatch is a service's rendered catalog.INIPatch.
type INIPatch struct {
	File, Section string
	Set, Add      map[string]string
}

// IssuesFor returns the issues affecting the given services.
func (r Rendered) IssuesFor(ids map[string]bool) []Issue {
	var out []Issue
	for _, is := range r.Issues {
		if is.Service == "global" || ids[is.Service] {
			out = append(out, is)
		}
	}
	return out
}

// Render builds the compose file for every enabled service. It never fails;
// problems are returned as issues so the UI can show them all at once.
func Render(cat *catalog.Catalog, cfg *Config, p Paths) Rendered {
	r := Rendered{File: File{Name: Project, Services: map[string]Service{}}, Secrets: map[string][]byte{}, Files: map[string]map[string][]byte{}, INI: map[string]INIPatch{}}
	issue := func(svc, format string, args ...any) {
		r.Issues = append(r.Issues, Issue{svc, fmt.Sprintf(format, args...)})
	}
	for _, s := range cat.Global {
		if s.Required && cfg.Global[s.Key] == "" && catalog.Visible(s, cfg.Global) {
			issue("global", "%s is required", s.Label)
		}
	}

	hostPorts := map[string]string{} // "8080/tcp" -> service
	names := map[string]string{}     // container name -> service
	extraPorts := map[string][]string{}
	for i := range cat.Services {
		mf := &cat.Services[i]
		sc := cfg.Services[mf.ID]
		if !sc.Enabled {
			continue
		}
		for _, s := range mf.Settings {
			if s.Required && sc.Values[s.Key] == "" && catalog.Visible(s, sc.Values) {
				issue(mf.ID, "%s is required", s.Label)
			}
		}
		for _, k := range mf.NeedsGlobal {
			if s, _ := cat.GlobalSetting(k); cfg.Global[k] == "" {
				issue(mf.ID, "%s is required (in Settings)", s.Label)
			}
		}
		network, requires := NetworkOf(mf, cfg), RequiresOf(mf, cfg)
		for _, dep := range requires {
			if !cfg.Services[dep].Enabled {
				dm, _ := cat.Get(dep)
				issue(mf.ID, "needs %s, which is turned off", dm.Name)
			}
		}

		name := ContainerNameOf(mf, cfg)
		if prev, dup := names[name]; dup {
			issue(mf.ID, "container name %s is also %s's", name, prev)
			issue(prev, "container name %s is also %s's", name, mf.ID)
		}
		names[name] = mf.ID
		svc := Service{
			Image:         mf.Image + ":" + TagOf(mf, cfg.Services[mf.ID], p.Arch),
			ContainerName: name,
			Restart:       "unless-stopped",
			Init:          mf.Init,
			CapAdd:        mf.CapAdd,
			Devices:       mf.Devices,
			Sysctls:       mf.Sysctls,
			Command:       mf.Command,
			Hostname:      mf.Hostname,
			ExtraHosts:    mf.ExtraHosts,
			Tmpfs:         mf.Tmpfs,
			Environment:   map[string]string{},
			Labels:        map[string]string{"io.dockarr.service": mf.ID},
			Logging:       Logging{Driver: "json-file", Options: map[string]string{"max-size": "10m", "max-file": "3"}},
		}
		if len(mf.Files) > 0 {
			files, err := renderFiles(cat, mf, cfg, p)
			if err != nil {
				issue(mf.ID, "%v", err)
			}
			r.Files[mf.ID] = files
			// Recreate the container when its config files change.
			svc.Labels["io.dockarr.config"] = filesHash(files)
		}
		if network != "" {
			svc.Hostname = "" // a shared network has its owner's name
		}
		if mf.INI != nil {
			patch, err := renderINI(cat, mf, cfg, p)
			if err != nil {
				issue(mf.ID, "%v", err)
			}
			r.INI[mf.ID] = patch
		}
		if mf.RunAsUser {
			svc.User = cfg.Global["puid"] + ":" + cfg.Global["pgid"]
		}
		if mf.PUIDEnv {
			svc.Environment["PUID"] = cfg.Global["puid"]
			svc.Environment["PGID"] = cfg.Global["pgid"]
			svc.Environment["TZ"] = cfg.Global["tz"]
		}
		switch {
		case network != "":
			svc.NetworkMode = "service:" + network
		case mf.HostNetwork && !p.NoHostNetwork:
			svc.NetworkMode = "host"
		}
		for _, dep := range requires {
			dm, _ := cat.Get(dep)
			d := Dependency{Condition: "service_started", Restart: dep == network}
			if dm.Healthcheck {
				d.Condition = "service_healthy"
			}
			if svc.DependsOn == nil {
				svc.DependsOn = map[string]Dependency{}
			}
			svc.DependsOn[dep] = d
		}

		secrets := map[string]string{}
		for key := range mf.Env {
			val, secret, err := execTemplate(mf.Template(key), funcs(cat, mf, cfg, p))
			if err != nil {
				issue(mf.ID, "env %s: %v", key, err)
				continue
			}
			switch {
			case val == "":
			case secret:
				secrets[key] = val
			default:
				svc.Environment[key] = strings.ReplaceAll(val, "$", "$$")
			}
		}
		if len(secrets) > 0 {
			svc.EnvFile = []string{secretRef(mf.ID)}
			r.Secrets[mf.ID] = envFile(secrets)
		}

		owner := cmp.Or(network, mf.ID) // ports of a shared network are published by its owner
		for _, port := range mf.Ports {
			if port.WithoutVPN && Routed(mf, cfg) {
				continue // the VPN's forwarded port is used instead
			}
			host := sc.Values[catalog.PortKey(port)]
			if mf.HostNetwork {
				host = strconv.Itoa(port.Container)
			}
			inside := strconv.Itoa(port.Container)
			switch {
			case port.SameInside:
				inside = host
			case port.Container == mf.WebPort:
				inside = strconv.Itoa(WebPortOf(mf, cfg))
			}
			for _, proto := range port.Protocols() {
				if prev, dup := hostPorts[host+"/"+proto]; dup {
					issue(mf.ID, "host port %s/%s is also used by %s", host, proto, prev)
				}
				hostPorts[host+"/"+proto] = mf.ID
				if !mf.HostNetwork || p.NoHostNetwork { // else it's already the host's
					extraPorts[owner] = append(extraPorts[owner], fmt.Sprintf("%s:%s/%s", host, inside, proto))
				}
			}
		}

		for _, v := range mf.Volumes {
			src := v.Source
			switch v.Source {
			case catalog.SourceAppData:
				src = path.Join(p.HostAppData, mf.ID)
			case catalog.SourceData:
				src = cfg.Global["data_dir"]
			case catalog.SourceScratch:
				src = cfg.Global["scratch_dir"]
			}
			spec := src + ":" + v.Target
			if v.ReadOnly {
				spec += ":ro"
			}
			svc.Volumes = append(svc.Volumes, spec)
		}
		r.File.Services[mf.ID] = svc
	}
	for owner, ports := range extraPorts {
		if svc, ok := r.File.Services[owner]; ok {
			svc.Ports = append(svc.Ports, ports...)
			r.File.Services[owner] = svc
		}
	}
	return r
}

// filesHash is a short, stable fingerprint of a service's config files.
func filesHash(files map[string][]byte) string {
	h := sha256.New()
	for _, p := range slices.Sorted(maps.Keys(files)) {
		fmt.Fprintf(h, "%s\x00%s\x00", p, files[p])
	}
	return hex.EncodeToString(h.Sum(nil))[:12]
}

// renderFiles renders a service's config files. They may not use secrets.
func renderFiles(cat *catalog.Catalog, mf *catalog.Manifest, cfg *Config, p Paths) (map[string][]byte, error) {
	out := map[string][]byte{}
	for _, f := range mf.Files {
		val, secret, err := execTemplate(mf.FileTemplate(f.Path), funcs(cat, mf, cfg, p))
		switch {
		case err != nil:
			return out, fmt.Errorf("file %s: %w", f.Path, err)
		case secret:
			return out, fmt.Errorf("file %s uses a secret; pass it in an env var instead", f.Path)
		}
		out[f.Path] = []byte(val + "\n")
	}
	return out, nil
}

// renderINI renders a service's INI patch. It may not use secrets.
func renderINI(cat *catalog.Catalog, mf *catalog.Manifest, cfg *Config, p Paths) (INIPatch, error) {
	out := INIPatch{File: mf.INI.File, Section: mf.INI.Section, Set: map[string]string{}, Add: map[string]string{}}
	each := func(kind string, keys, dst map[string]string) error {
		for k := range keys {
			val, secret, err := execTemplate(mf.INITemplate(kind, k), funcs(cat, mf, cfg, p))
			switch {
			case err != nil:
				return fmt.Errorf("%s %s: %w", mf.INI.File, k, err)
			case secret:
				return fmt.Errorf("%s %s uses a secret", mf.INI.File, k)
			}
			dst[k] = val
		}
		return nil
	}
	if err := each("set", mf.INI.Set, out.Set); err != nil {
		return out, err
	}
	return out, each("add", mf.INI.Add, out.Add)
}

// execTemplate renders an env value or config file. secret reports whether
// it used a secret, in which case an env var goes to the service's private
// env file.
func execTemplate(tmpl *template.Template, fm func(*bool) template.FuncMap) (val string, secret bool, err error) {
	t, err := tmpl.Clone()
	if err != nil {
		return "", false, err
	}
	t.Funcs(fm(&secret))
	var b strings.Builder
	if err := t.Execute(&b, nil); err != nil {
		return "", false, err
	}
	return strings.TrimSpace(b.String()), secret, nil
}

// funcs are the template functions for one service; they set *secret when a
// secret is used.
func funcs(cat *catalog.Catalog, mf *catalog.Manifest, cfg *Config, p Paths) func(*bool) template.FuncMap {
	sc := cfg.Services[mf.ID]
	return func(secret *bool) template.FuncMap {
		return template.FuncMap{
			// A setting that doesn't apply (see catalog.Setting.When) is empty.
			"setting": func(k string) (string, error) {
				s, ok := mf.Setting(k)
				if !ok {
					return "", fmt.Errorf("unknown setting %q", k)
				}
				if !catalog.Visible(s, sc.Values) {
					return "", nil
				}
				return sc.Values[k], nil
			},
			"secret": func(k string) (string, error) {
				*secret = true
				s, ok := mf.Setting(k)
				if !ok || s.Type != catalog.TypeSecret {
					return "", fmt.Errorf("%q is not a secret setting", k)
				}
				if !catalog.Visible(s, sc.Values) {
					return "", nil
				}
				return sc.Values[k], nil
			},
			// Another service's secret, e.g. Sonarr's API key for Unpackerr.
			"secretOf": func(id, k string) (string, error) {
				*secret = true
				om, ok := cat.Get(id)
				if !ok {
					return "", fmt.Errorf("unknown service %q", id)
				}
				if s, ok := om.Setting(k); !ok || s.Type != catalog.TypeSecret {
					return "", fmt.Errorf("%q is not a secret setting of %s", k, id)
				}
				return cfg.Services[id].Values[k], nil
			},
			"global": func(k string) string {
				if s, ok := cat.GlobalSetting(k); ok && s.Type == catalog.TypeSecret {
					*secret = true // keep shared secrets out of compose.yaml too
				}
				return cfg.Global[k]
			},
			"enabled": func(id string) bool { s, ok := cfg.Services[id]; return ok && s.Enabled },
			"routes":  func() []Route { return Routes(cat, cfg, p) },
			"pbkdf2":  func(password string) (string, error) { return pbkdf2Hash(cfg.SaltKey, password) },
			// Whether a service is enabled and routed through its VPN.
			"routed": func(id string) bool {
				om, ok := cat.Get(id)
				return ok && cfg.Services[id].Enabled && Routed(om, cfg)
			},
			"webPort":   func() int { return WebPortOf(mf, cfg) },
			"hasSuffix": strings.HasSuffix,
			"perMinute": catalog.PerMinute,
			// A field of the VPN provider chosen by the service's provider
			// setting; "type" is the chosen connection type, if it has it.
			"provider": func(field string) (string, error) {
				pv, ok := cat.VPNProvider(sc.Values[catalog.VPNProviderKey])
				if !ok {
					return "", fmt.Errorf("unknown VPN provider %q", sc.Values[catalog.VPNProviderKey])
				}
				switch t := sc.Values[catalog.VPNTypeKey]; field {
				case "type":
					if !pv.HasType(t) {
						return "", fmt.Errorf("%s doesn't support %s; choose %s", pv.Name, t, strings.Join(pv.Types, " or "))
					}
					return t, nil
				case "port_forwarding":
					return pv.PortForwarding, nil
				case "locations":
					return pv.Locations, nil
				}
				return "", fmt.Errorf("unknown provider field %q", field)
			},
		}
	}
}
