package main

import (
	"fmt"
	"net/http"

	"github.com/iwwwanow/owo/internal"
)

func recoveryMiddleware(next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		defer func() {
			if err := recover(); err != nil {
				fmt.Printf("panic: %v\n", err)
				http.Error(w, "internal server error", http.StatusInternalServerError)
			}
		}()
		next(w, r)
	}
}

var (
	newRenderer   = internal.NewRenderer
	getServerPort = internal.GetServerPort
	launchServer  = internal.LaunchServer
	rootMux       = http.DefaultServeMux
)

func main() {

	repository := internal.NewRepository()
	renderer, err := newRenderer()
	if err != nil {
		fmt.Printf("Renderer not initialized")
		return
	}
	handler := internal.NewHandler(*renderer, *repository)
	controller := internal.NewController(*handler)

	port := getServerPort()

	rootMux.HandleFunc("/", recoveryMiddleware(controller.ProcessRequest()))

	launchServer(port)
}
