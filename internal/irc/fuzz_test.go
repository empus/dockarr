package irc

import (
	"testing"

	"github.com/ergochat/irc-go/ircmsg"
)

// FuzzHandle feeds arbitrary server lines to a client: none may crash it.
func FuzzHandle(f *testing.F) {
	for _, s := range []string{
		":srv 005 me PREFIX=(qaohv)~&@%+ CHANMODES=beI,k,l,imnpst EXTBAN=~,a :ok",
		":a!b@c MODE #ops +ov-k x y z",
		":srv 353 me = #ops :@+a!b@c d",
		":srv 354 me 152 n u h 0 H",
		"@account=x;batch=1 :n!u@h PRIVMSG #ops :\x01PING 1\x01",
		":srv CAP * LS * :sts=port=6697,duration=100",
		"BATCH +1 chathistory", ":n!u@h KICK #ops me :bye", ":srv 474 me #ops :banned", "ERROR :K-lined",
	} {
		f.Add(s)
	}
	f.Fuzz(func(t *testing.T, line string) {
		c := New(Config{Nick: "me", Ident: "me", Channels: []Channel{{Name: "#ops"}}}, Handler{
			Message: func(Msg) {}, Event: func(Event) {},
		})
		c.nick = "me"
		c.st.State = Connected
		c.chans["#ops"].joined = true
		m, err := ircmsg.ParseLine(line)
		if err != nil {
			return
		}
		c.handle(&m)
		c.Status()
	})
}
