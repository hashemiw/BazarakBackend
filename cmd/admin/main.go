// Admin promotion is an operator command, never a public registration option.
package main

import (
	"flag"
	"github.com/hashemiw/BazarakBackend/internal/config"
	"github.com/hashemiw/BazarakBackend/internal/database"
	"github.com/hashemiw/BazarakBackend/internal/models"
	"log"
	"strings"
)

func main() {
	email := flag.String("email", "", "existing account email")
	role := flag.String("role", "editor", "editor, admin, or student")
	flag.Parse()
	if *email == "" || (*role != "editor" && *role != "admin" && *role != "student") {
		log.Fatal("use -email and -role editor|admin|student")
	}
	cfg := config.Load()
	if err := cfg.Validate(); err != nil {
		log.Fatal(err)
	}
	db, err := database.Open(cfg.DBUrl)
	if err != nil {
		log.Fatal(err)
	}
	r := db.Model(&models.User{}).Where("LOWER(email) = ?", strings.ToLower(strings.TrimSpace(*email))).Update("role", *role)
	if r.Error != nil {
		log.Fatal(r.Error)
	}
	if r.RowsAffected != 1 {
		log.Fatal("account not found")
	}
	log.Print("role updated")
}
