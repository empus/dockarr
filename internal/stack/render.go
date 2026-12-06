package stack

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"path"
	"strings"
	"text/template"

	"github.com/empus/dockarr/internal/catalog"
)

// Paths says where the stack's files live.
type Paths struct {
	Dir         string // stack directory as dockarr sees it, e.g. /config/stack
	AppData     string // app data directory as dockarr sees it, e.g. /config/appdata
	HostAppData string // the same directory as the Docker host sees it, e.g. /opt/dockarr/appdata
}

// Issue is a problem that blocks applying a service.
type Issue struct {
	Service string `json:"service" doc:"Service ID, or 'global'"`
	Message string `json:"message"`
}

// Rendered is the full desired stack.
type Rendered struct {
	File    File
	Secrets map[string][]byte // env file per service that has secret values
	Issues  []Issue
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
	r := Rendered{File: File{Name: Project, Services: map[string]Service{}}, Secrets: map[string][]byte{}}
	issue := func(svc, format string, args ...any) {
		r.Issues = append(r.Issues, Issue{svc, fmt.Sprintf(format, args...)})
	}
	for _, s := range cat.Global {
		if s.Required && cfg.Global[s.Key] == "" {
			issue("global", "%s is required", s.Label)
		}
	}

	hostPorts := map[string]string{} // "8080/tcp" -> service
	extraPorts := map[string][]string{}
	for i := range cat.Services {
		mf := &cat.Services[i]
		sc := cfg.Services[mf.ID]
		if !sc.Enabled {
			continue
		}
		for _, s := range mf.Settings {
			if s.Required && sc.Values[s.Key] == "" {
				issue(mf.ID, "%s is required", s.Label)
			}
		}
		for _, k := range mf.NeedsGlobal {
			if s, _ := cat.GlobalSetting(k); cfg.Global[k] == "" {
				issue(mf.ID, "%s is required (shared settings)", s.Label)
			}
		}
		for _, dep := range mf.Requires {
			if !cfg.Services[dep].Enabled {
				dm, _ := cat.Get(dep)
				issue(mf.ID, "needs %s, which is turned off", dm.Name)
			}
		}

		svc := Service{
			Image:         mf.Image + ":" + mf.Tag,
			ContainerName: mf.ID,
			Restart:       "unless-stopped",
			Init:          mf.Init,
			CapAdd:        mf.CapAdd,
			Devices:       mf.Devices,
			Sysctls:       mf.Sysctls,
			Command:       mf.Command,
			Environment:   map[string]string{},
			Labels:        map[string]string{"io.dockarr.service": mf.ID},
			Logging:       Logging{Driver: "json-file", Options: map[string]string{"max-size": "10m", "max-file": "3"}},
		}
		if len(mf.Files) > 0 {
			// Recreate the container when its config files change.
			svc.Labels["io.dockarr.config"] = filesHash(mf.Files)
		}
		if mf.RunAsUser {
			svc.User = cfg.Global["puid"] + ":" + cfg.Global["pgid"]
		}
		if mf.PUIDEnv {
			svc.Environment["PUID"] = cfg.Global["puid"]
			svc.Environment["PGID"] = cfg.Global["pgid"]
			svc.Environment["TZ"] = cfg.Global["tz"]
		}
		if mf.Network != "" {
			svc.NetworkMode = "service:" + mf.Network
		}
		for _, dep := range mf.Requires {
			dm, _ := cat.Get(dep)
			d := Dependency{Condition: "service_started", Restart: dep == mf.Network}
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
			val, secret, err := execEnv(cat, mf, key, cfg)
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

		owner := mf.ID
		if mf.Network != "" {
			owner = mf.Network // ports of a shared network are published by its owner
		}
		for _, port := range mf.Ports {
			proto := port.Protocol
			if proto == "" {
				proto = "tcp"
			}
			host := sc.Values[catalog.PortKey(port)]
			if prev, dup := hostPorts[host+"/"+proto]; dup {
				issue(mf.ID, "host port %s/%s is also used by %s", host, proto, prev)
			}
			hostPorts[host+"/"+proto] = mf.ID
			extraPorts[owner] = append(extraPorts[owner], fmt.Sprintf("%s:%d/%s", host, port.Container, proto))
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
func filesHash(files []catalog.ConfigFile) string {
	h := sha256.New()
	for _, f := range files {
		fmt.Fprintf(h, "%s\x00%s\x00", f.Path, f.Content)
	}
	return hex.EncodeToString(h.Sum(nil))[:12]
}

// execEnv renders one env template. secret reports whether it used a secret,
// in which case the whole variable goes to the service's private env file.
func execEnv(cat *catalog.Catalog, mf *catalog.Manifest, key string, cfg *Config) (val string, secret bool, err error) {
	sc := cfg.Services[mf.ID]
	t, err := mf.Template(key).Clone()
	if err != nil {
		return "", false, err
	}
	t.Funcs(template.FuncMap{
		"setting": func(k string) (string, error) {
			if _, ok := mf.Setting(k); !ok {
				return "", fmt.Errorf("unknown setting %q", k)
			}
			return sc.Values[k], nil
		},
		"secret": func(k string) (string, error) {
			secret = true
			if s, ok := mf.Setting(k); !ok || s.Type != catalog.TypeSecret {
				return "", fmt.Errorf("%q is not a secret setting", k)
			}
			return sc.Values[k], nil
		},
		// Another service's secret, e.g. Sonarr's API key for Unpackerr.
		"secretOf": func(id, k string) (string, error) {
			secret = true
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
				secret = true // keep shared secrets out of compose.yaml too
			}
			return cfg.Global[k]
		},
		"enabled": func(id string) bool { s, ok := cfg.Services[id]; return ok && s.Enabled },
	})
	var b strings.Builder
	if err := t.Execute(&b, nil); err != nil {
		return "", false, err
	}
	return strings.TrimSpace(b.String()), secret, nil
}
