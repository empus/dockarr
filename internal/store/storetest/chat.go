package storetest

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/empus/dockarr/internal/store"
)

func chat(t *testing.T, s store.Store) {
	ctx := context.Background()
	id, err := s.CreateChatBot(ctx, store.ChatBot{Name: "Libera", Enabled: true, Config: `{"a":1}`, Secrets: `{}`})
	if err != nil {
		t.Fatalf("CreateChatBot: %v", err)
	}
	if _, err := s.CreateChatBot(ctx, store.ChatBot{Name: "libera", Config: `{}`, Secrets: `{}`}); !errors.Is(err, store.ErrExists) {
		t.Fatalf("CreateChatBot(taken) err = %v, want ErrExists", err)
	}
	other, err := s.CreateChatBot(ctx, store.ChatBot{Name: "OFTC", Config: `{}`, Secrets: `{}`})
	if err != nil {
		t.Fatalf("CreateChatBot(second): %v", err)
	}
	if err := s.UpdateChatBot(ctx, store.ChatBot{ID: other, Name: "LIBERA", Config: `{}`, Secrets: `{}`}); !errors.Is(err, store.ErrExists) {
		t.Fatalf("UpdateChatBot(taken name) err = %v, want ErrExists", err)
	}
	if err := s.UpdateChatBot(ctx, store.ChatBot{ID: 999, Name: "x", Config: `{}`, Secrets: `{}`}); !errors.Is(err, store.ErrNotFound) {
		t.Fatalf("UpdateChatBot(missing) err = %v, want ErrNotFound", err)
	}
	if err := s.UpdateChatBot(ctx, store.ChatBot{ID: id, Name: "Libera", Enabled: false, Config: `{"a":2}`, Secrets: `{"k":"v"}`}); err != nil {
		t.Fatalf("UpdateChatBot: %v", err)
	}
	bots, err := s.ChatBots(ctx)
	if err != nil || len(bots) != 2 || bots[0].Name != "Libera" || bots[0].Enabled || bots[0].Config != `{"a":2}` || bots[0].Secrets != `{"k":"v"}` {
		t.Fatalf("ChatBots = %+v, %v", bots, err)
	}

	uid, err := s.CreateChatUser(ctx, store.ChatUser{BotID: id, Handle: "Empus", Data: `{"role":"owner"}`})
	if err != nil {
		t.Fatalf("CreateChatUser: %v", err)
	}
	if _, err := s.CreateChatUser(ctx, store.ChatUser{BotID: id, Handle: "empus", Data: `{}`}); !errors.Is(err, store.ErrExists) {
		t.Fatalf("CreateChatUser(taken) err = %v, want ErrExists", err)
	}
	if _, err := s.CreateChatUser(ctx, store.ChatUser{BotID: other, Handle: "empus", Data: `{}`}); err != nil {
		t.Fatalf("CreateChatUser(same handle, other bot): %v", err)
	}
	if err := s.UpdateChatUser(ctx, store.ChatUser{ID: uid, BotID: other, Handle: "x", Data: `{}`}); !errors.Is(err, store.ErrNotFound) {
		t.Fatalf("UpdateChatUser(wrong bot) err = %v, want ErrNotFound", err)
	}
	if err := s.UpdateChatUser(ctx, store.ChatUser{ID: uid, BotID: id, Handle: "mike", Data: `{"role":"admin"}`}); err != nil {
		t.Fatalf("UpdateChatUser: %v", err)
	}
	if us, err := s.ChatUsers(ctx, id); err != nil || len(us) != 1 || us[0].Handle != "mike" || us[0].Data != `{"role":"admin"}` {
		t.Fatalf("ChatUsers = %+v, %v", us, err)
	}
	if err := s.DeleteChatUser(ctx, other, uid); !errors.Is(err, store.ErrNotFound) {
		t.Fatalf("DeleteChatUser(wrong bot) err = %v, want ErrNotFound", err)
	}
	if err := s.DeleteChatUser(ctx, id, uid); err != nil {
		t.Fatalf("DeleteChatUser: %v", err)
	}

	at := time.Unix(time.Now().Unix(), 0)
	for i := range 3 {
		if err := s.AddChatAudit(ctx, store.ChatAudit{BotID: id, Time: at, Who: "mike", Command: "restart sonarr", Result: string(rune('a' + i))}); err != nil {
			t.Fatalf("AddChatAudit: %v", err)
		}
	}
	log, err := s.ChatAuditLog(ctx, id, 2)
	if err != nil || len(log) != 2 || log[0].Result != "c" || !log[0].Time.Equal(at) || log[0].Who != "mike" {
		t.Fatalf("ChatAuditLog = %+v, %v", log, err)
	}

	if err := s.DeleteChatBot(ctx, id); err != nil {
		t.Fatalf("DeleteChatBot: %v", err)
	}
	if err := s.DeleteChatBot(ctx, id); !errors.Is(err, store.ErrNotFound) {
		t.Fatalf("DeleteChatBot(again) err = %v, want ErrNotFound", err)
	}
	if us, _ := s.ChatUsers(ctx, id); len(us) != 0 {
		t.Fatalf("users outlived their bot: %+v", us)
	}
}
