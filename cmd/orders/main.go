package main

import (
	"vyshmarket/internal/api"
	"vyshmarket/internal/broker"
	"vyshmarket/internal/orders"
)

func main() {
	db := api.Database()
	s := orders.Service{DB: db}
	broker.Run(db, broker.Results, broker.Requests, s.Apply)
	api.Run(":8081", s.Routes())
}
