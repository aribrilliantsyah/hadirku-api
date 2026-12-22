package account

import (
	"context"
	"crypto/rand"
	_ "embed"
	"encoding/base64"
	"encoding/json"
	"errors"
	"os"

	"github.com/jackc/pgx/v5"
	"golang.org/x/crypto/bcrypt"
	db "presence/internal/account/accountdb"
)

//go:embed users.json
var seeds []byte

func randomToken() string {
	var b [32]byte
	rand.Read(b[:])
	return base64.RawURLEncoding.EncodeToString(b[:])
}

func Seed(ctx context.Context, tx pgx.Tx) error {
	var users []db.SeedUserParams
	if err := json.Unmarshal(seeds, &users); err != nil {
		return err
	}
	q := db.New(tx)
	for _, u := range users {
		exists, err := q.ExistsUsername(ctx, u.Username)
		if err != nil {
			return err
		}
		if exists {
			continue
		}
		password := randomToken()
		if u.Username == "admin" {
			password = os.Getenv("SEED_ADMIN_PASSWORD")
			if len(password) < 12 || len(password) > 72 {
				return errors.New("SEED_ADMIN_PASSWORD must be 12-72 bytes for initial admin account")
			}
		}
		hash, err := bcrypt.GenerateFromPassword([]byte(password), bcrypt.DefaultCost)
		if err != nil {
			return err
		}
		u.PasswordHash = string(hash)
		if err = q.SeedUser(ctx, u); err != nil {
			return err
		}
	}
	return nil
}
