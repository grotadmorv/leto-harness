package main

import (
	"log"

	"parcel/internal/server"
)

func main() {
	if err := server.Start("config/app.conf"); err != nil {
		log.Fatal(err)
	}
}
