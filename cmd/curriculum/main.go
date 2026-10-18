package main

import (
	"github.com/hashemiw/BazarakBackend/internal/config"
	"github.com/hashemiw/BazarakBackend/internal/curriculum"
	"github.com/hashemiw/BazarakBackend/internal/database"
	"log"
)

func main() {
	cfg := config.Load()
	if err := cfg.Validate(); err != nil {
		log.Fatal(err)
	}
	db := database.Connect(cfg)
	if err := curriculum.Install(db); err != nil {
		log.Fatal(err)
	}
	log.Print("Curriculum 0.1 ready: 18 learning units, 60 questions; repeat imports are safe.")
}
