package payments

import (
	"context"
	"encoding/json"
	"os"
	"testing"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
	"vyshmarket/internal/broker"
)

func TestConcurrentPayments(t *testing.T) {
	url := os.Getenv("TEST_DATABASE_URL")
	if url == "" {
		t.Skip("set TEST_DATABASE_URL to run with PostgreSQL")
	}
	ctx := context.Background()
	cfg, err := pgxpool.ParseConfig(url)
	if err != nil {
		t.Fatal(err)
	}
	schema := "test_" + uuid.New().String()[:8]
	cfg.ConnConfig.RuntimeParams["search_path"] = schema
	db, err := pgxpool.NewWithConfig(ctx, cfg)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	exec := func(sql string) {
		t.Helper()
		if _, err := db.Exec(ctx, sql); err != nil {
			t.Fatal(err)
		}
	}
	exec("CREATE SCHEMA " + schema)
	defer exec("DROP SCHEMA " + schema + " CASCADE")
	for _, name := range []string{"payments", "outbox"} {
		sql, err := os.ReadFile("../../migrations/" + name + ".sql")
		if err != nil {
			t.Fatal(err)
		}
		exec(string(sql))
	}
	s := Service{DB: db}
	exec("INSERT INTO accounts VALUES (1,100000),(2,200000)")
	send := func(req broker.Request) {
		t.Helper()
		data, _ := json.Marshal(req)
		if err := s.Receive(ctx, data); err != nil {
			t.Fatal(err)
		}
	}
	req := broker.Request{EventID: uuid.New(), OrderID: uuid.New(), UserID: 2, Amount: 50000}
	send(req)
	send(req)
	req.EventID = uuid.New()
	send(req)
	for i := 0; i < 2; i++ {
		send(broker.Request{EventID: uuid.New(), OrderID: uuid.New(), UserID: 1, Amount: 70000})
	}
	send(broker.Request{EventID: uuid.New(), OrderID: uuid.New(), UserID: 3, Amount: 1})
	errs := make(chan error, 5)
	for i := 0; i < 5; i++ {
		go func() { errs <- s.Process(ctx) }()
	}
	for i := 0; i < 5; i++ {
		if err := <-errs; err != nil {
			t.Fatal(err)
		}
	}
	for query, want := range map[string]int{
		"SELECT balance FROM accounts WHERE user_id=1":                    30000,
		"SELECT balance FROM accounts WHERE user_id=2":                    150000,
		"SELECT count(*) FROM payments WHERE success":                     2,
		"SELECT count(*) FROM payments WHERE reason='NO_ACCOUNT'":         1,
		"SELECT count(*) FROM payments WHERE reason='INSUFFICIENT_FUNDS'": 1,
		"SELECT count(*) FROM outbox":                                     4,
		"SELECT count(*) FROM inbox WHERE processed_at IS NOT NULL":       5,
	} {
		var got int
		if err := db.QueryRow(ctx, query).Scan(&got); err != nil {
			t.Fatal(err)
		}
		if got != want {
			t.Errorf("%s: got %d, want %d", query, got, want)
		}
	}
}
