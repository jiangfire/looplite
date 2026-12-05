// Command walkseed creates one walk account in an existing, migrated
// datastore. Walk-run helper for the Checkpoint A real-machine walkthroughs;
// not part of the shipped platform (the platform has no in-code seeding).
package main

import (
	"flag"
	"fmt"
	"log"

	"looplite/internal/credcrypt"
	"looplite/internal/domain"
	"looplite/internal/repo"
)

func main() {
	dsn := flag.String("db", "", "datastore DSN (SQLite file)")
	login := flag.String("login", "", "login name")
	password := flag.String("password", "", "login password")
	name := flag.String("name", "走查账号", "display name")
	flag.Parse()
	if *dsn == "" || *login == "" || *password == "" {
		log.Fatal("-db, -login and -password are required")
	}
	keyring, err := credcrypt.FromEnv()
	if err != nil {
		log.Fatal(err)
	}
	store, err := repo.Connect(*dsn)
	if err != nil {
		log.Fatal(err)
	}
	defer store.Close()
	store.SetCredentialKeyring(keyring)
	user := domain.User{LoginName: *login, ChineseName: *name}
	if err := store.PutUser(user); err != nil {
		log.Fatal(err)
	}
	saved, _ := store.UserByLoginName(*login)
	if err := store.SetUserCredential(saved.ID, *password); err != nil {
		log.Fatal(err)
	}
	fmt.Println("seeded user", saved.ID, saved.LoginName)
}
