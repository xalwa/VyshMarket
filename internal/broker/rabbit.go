package broker

import (
	"context"
	"errors"
	"fmt"
	"log"
	"os"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	amqp "github.com/rabbitmq/amqp091-go"
)

var Invalid = errors.New("invalid event")

func Run(db *pgxpool.Pool, in, out string, receive func(context.Context, []byte) error) {
	go reconnect(in, func(ch *amqp.Channel) error { return consume(ch, in, receive) })
	go reconnect(out, func(ch *amqp.Channel) error { return publish(ch, out, db) })
}

func reconnect(queue string, work func(*amqp.Channel) error) {
	for {
		err := session(queue, work)
		log.Printf("%s: %v, reconnecting", queue, err)
		time.Sleep(2 * time.Second)
	}
}

func session(queue string, work func(*amqp.Channel) error) error {
	conn, err := amqp.Dial(os.Getenv("AMQP_URL"))
	if err != nil {
		return err
	}
	defer conn.Close()
	ch, err := conn.Channel()
	if err != nil {
		return err
	}
	_, err = ch.QueueDeclare(queue, true, false, false, false, nil)
	if err != nil {
		return err
	}
	return work(ch)
}

func consume(ch *amqp.Channel, queue string, receive func(context.Context, []byte) error) error {
	if err := ch.Qos(8, 0, false); err != nil {
		return err
	}
	deliveries, err := ch.Consume(queue, "", false, false, false, false, nil)
	if err != nil {
		return err
	}
	for d := range deliveries {
		ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		err = receive(ctx, d.Body)
		cancel()
		if errors.Is(err, Invalid) {
			log.Printf("%s: rejected invalid event", queue)
			err = d.Reject(false)
		} else if err == nil {
			err = d.Ack(false)
		}
		if err != nil {
			return err
		}
	}
	return amqp.ErrClosed
}

func publish(ch *amqp.Channel, queue string, db *pgxpool.Pool) error {
	if err := ch.Confirm(false); err != nil {
		return err
	}
	returns := ch.NotifyReturn(make(chan amqp.Return, 1))
	closed := ch.NotifyClose(make(chan *amqp.Error, 1))
	for {
		ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		err := pgx.BeginFunc(ctx, db, func(tx pgx.Tx) error {
			var id string
			var data []byte
			err := tx.QueryRow(ctx, `SELECT event_id::text,payload FROM outbox WHERE published_at IS NULL
 ORDER BY created_at LIMIT 1 FOR UPDATE SKIP LOCKED`).Scan(&id, &data)
			if err != nil {
				return err
			}
			confirmation, err := ch.PublishWithDeferredConfirmWithContext(ctx, "", queue, true, false, amqp.Publishing{
				ContentType: "application/json", DeliveryMode: amqp.Persistent, MessageId: id, Body: data,
			})
			if err != nil {
				return err
			}
			if confirmation == nil {
				return errors.New("missing publisher confirm")
			}
			ack, err := confirmation.WaitContext(ctx)
			if err != nil {
				return err
			}
			if !ack {
				return errors.New("publication not confirmed")
			}
			select {
			case <-returns:
				return fmt.Errorf("unroutable event %s", id)
			default:
			}
			_, err = tx.Exec(ctx, "UPDATE outbox SET published_at=now() WHERE event_id=$1", id)
			return err
		})
		cancel()
		if errors.Is(err, pgx.ErrNoRows) {
			select {
			case <-closed:
				return amqp.ErrClosed
			case <-time.After(300 * time.Millisecond):
			}
		} else if err != nil {
			return err
		}
	}
}
