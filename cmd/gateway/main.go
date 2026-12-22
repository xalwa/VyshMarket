package main

import (
	"log"
	"net/http"
	"net/http/httputil"
	"net/url"
	"os"
	"time"
	"vyshmarket/internal/api"
)

func proxy(key string) http.Handler {
	target, err := url.Parse(os.Getenv(key))
	if err != nil || target.Host == "" {
		log.Fatal("Invalid ", key)
	}
	p := httputil.NewSingleHostReverseProxy(target)
	p.Transport = &http.Transport{ResponseHeaderTimeout: 8 * time.Second}
	p.ErrorHandler = func(w http.ResponseWriter, r *http.Request, err error) {
		log.Print(err)
		api.Error(w, 503, "Сервис временно недоступен")
	}
	return p
}

func main() {
	mux := http.NewServeMux()
	for prefix, key := range map[string]string{"/orders": "ORDERS_URL", "/accounts": "PAYMENTS_URL"} {
		h := proxy(key)
		mux.Handle(prefix, h)
		mux.Handle(prefix+"/", h)
	}
	api.Run(":8080", mux)
}
