package main

import (
	"context"
	"errors"
	"log"
	"time"

	"github.com/jackc/pgx/v5"
	"vyshmarket/internal/api"
	"vyshmarket/internal/broker"
	"vyshmarket/internal/payments"
)

func main() {
	db := api.Database()
	s := payments.Service{DB: db}
	broker.Run(db, broker.Requests, broker.Results, s.Receive)
	go processInbox(s)
	api.Run(":8082", s.Routes())
}

func processInbox(s payments.Service) {
	for {
		ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		err := s.Process(ctx)
		cancel()
		if errors.Is(err, pgx.ErrNoRows) {
			time.Sleep(250 * time.Millisecond)
		} else if err != nil {
			log.Print(err)
			time.Sleep(time.Second)
		}
	}
}
