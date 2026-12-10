package chat

import (
	"context"
	"errors"
	"strings"
	"time"

	"github.com/empus/dockarr/internal/irc"
)

// CheckStep is one part of a connection test.
type CheckStep struct {
	Name   string `json:"name"`
	OK     bool   `json:"ok"`
	Detail string `json:"detail"`
}

// CheckResult is what a connection test found.
type CheckResult struct {
	OK         bool        `json:"ok"`
	Steps      []CheckStep `json:"steps"`
	Connection irc.Status  `json:"connection"`
	Notes      []string    `json:"notes"`
}

// Check connects with unsaved settings (and the saved secrets of bot id,
// when it isn't 0), registers, waits for the services login, reports what
// the server offers, and quits. It joins no channels.
func (m *Manager) Check(ctx context.Context, id int64, cfg BotConfig, changes map[string]*string) (CheckResult, error) {
	if err := cfg.Validate(); err != nil {
		return CheckResult{}, &InputError{err.Error()}
	}
	var old map[string]string
	if id != 0 {
		b, err := m.bot(id)
		if err != nil {
			return CheckResult{}, err
		}
		b.mu.Lock()
		old = b.secrets
		b.mu.Unlock()
	}
	sec, err := mergeSecrets(cfg, old, changes)
	if err != nil {
		return CheckResult{}, &InputError{err.Error()}
	}
	cfg.Channels = nil
	tb := newBot(m, 0, "test", true, cfg, sec)
	if cfg.ConnectVia == "gluetun" {
		if _, _, _, err := m.d.System.GluetunProxy(ctx); err != nil {
			return CheckResult{Steps: []CheckStep{{Name: "Route", Detail: err.Error()}}, Notes: []string{}}, nil
		}
	}
	ic := tb.ircConfig()
	ic.Servers = ic.Servers[:1]
	ic.Quit = "connection test"

	events := make(chan irc.Event, 16)
	client := irc.New(ic, irc.Handler{Message: func(irc.Msg) {}, Event: func(e irc.Event) {
		select {
		case events <- e:
		default:
		}
	}})
	ctx, cancel := context.WithTimeout(ctx, 40*time.Second)
	defer cancel()
	runCtx, stop := context.WithCancel(ctx)
	done := make(chan struct{})
	go func() {
		defer close(done)
		client.Run(runCtx)
	}()
	defer func() {
		stop()
		<-done
	}()

	var failure error
	connected := false
wait:
	for {
		select {
		case <-ctx.Done():
			failure = errors.New("no answer within 40 seconds")
			break wait
		case e := <-events:
			switch e.Kind {
			case irc.EvDisconnected:
				failure = e.Err
				if failure == nil {
					failure = errors.New("the server closed the connection")
				}
				break wait
			case irc.EvConnected:
				connected = true
				break wait
			}
		}
	}
	if connected && wantsLogin(cfg, sec) {
		// Give services a moment to log the bot in.
		deadline := time.Now().Add(8 * time.Second)
		for time.Now().Before(deadline) && client.Status().Account == "" && client.Status().SASLError == "" {
			select {
			case <-ctx.Done():
			case <-time.After(250 * time.Millisecond):
			}
		}
	}
	st := client.Status()
	if st.LastError == "" && failure != nil {
		st.LastError = failure.Error()
	}
	return checkReport(cfg, sec, st, connected, failure), nil
}

func wantsLogin(cfg BotConfig, sec map[string]string) bool {
	return cfg.SASL != "none" || sec[SecretServices] != ""
}

func checkReport(cfg BotConfig, sec map[string]string, st irc.Status, connected bool, failure error) CheckResult {
	r := CheckResult{Connection: st, Notes: notes(st)}
	server := cfg.Servers[0]
	how := "plain text"
	if server.TLS {
		how = "TLS"
	}
	if cfg.ConnectVia != "direct" && cfg.ConnectVia != "" {
		how += " via " + cfg.ConnectVia
	}
	connect := CheckStep{Name: "Connect", OK: connected || st.Nick != "" || st.State == irc.Registering, Detail: server.Host + " (" + how + ")"}
	if !connected && failure != nil {
		connect.Detail += ": " + failure.Error()
	}
	r.Steps = append(r.Steps, connect)
	if !connected {
		r.Steps = append(r.Steps, CheckStep{Name: "Register", Detail: "didn't get that far"})
		return r
	}
	reg := CheckStep{Name: "Register", OK: true, Detail: "as " + st.Nick}
	if !strings.EqualFold(st.Nick, cfg.Nick) {
		reg.Detail += " (" + cfg.Nick + " was taken; the running bot may have it)"
	}
	if st.Network != "" {
		reg.Detail += " on " + st.Network
	}
	r.Steps = append(r.Steps, reg)
	if wantsLogin(cfg, sec) {
		login := CheckStep{Name: "Log in", OK: st.Account != "", Detail: "as " + st.Account}
		switch {
		case st.SASLError != "":
			login.Detail = st.SASLError
		case st.Account == "":
			login.Detail = "no login confirmed within a few seconds; check the account and password"
		}
		r.Steps = append(r.Steps, login)
	}
	caps := CheckStep{Name: "Features", OK: true, Detail: "all the features dockarr uses"}
	if len(st.MissingCaps) > 0 {
		caps.Detail = "missing " + strings.Join(st.MissingCaps, ", ")
	}
	r.Steps = append(r.Steps, caps)
	r.OK = true
	for _, s := range r.Steps {
		r.OK = r.OK && s.OK
	}
	return r
}
