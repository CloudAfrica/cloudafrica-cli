package auth

import (
	"errors"
	"testing"
	"time"

	"github.com/CloudAfrica/cloudafrica-cli/internal/profile"
)

func TestASourceRefusesAProfileSignedInToAnotherAccount(t *testing.T) {
	store := profile.Store{Dir: t.TempDir()}
	p := &profile.Profile{Endpoint: "https://api.example", AccountID: "a2", AccessToken: "t",
		Expiry: time.Now().Add(time.Hour)}
	if err := store.Save("me", p); err != nil {
		t.Fatal(err)
	}
	src := &Source{Store: store, Name: "me", AccountID: "a1"}
	if token, err := src.Token(t.Context()); !errors.Is(err, ErrLoginRequired) {
		t.Errorf("%q, %v", token, err)
	}
}
