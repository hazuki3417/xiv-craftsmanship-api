package main

import (
	"log"
	"net/http"

	"github.com/hazuki3417/xiv-craftsmanship-api/internal/bootstrap"
)

func main() {
	api, close := bootstrap.NewAPI()
	defer close()

	log.Fatal(http.ListenAndServe(":"+api.Port, api.Handler))
}
