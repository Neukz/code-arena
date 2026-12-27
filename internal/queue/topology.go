package queue

import (
	"fmt"

	amqp "github.com/rabbitmq/amqp091-go"
)

const (
	ExchangeName    = "jobs"
	DLXExchangeName = "jobs.dlx"
	QueueName       = "jobs"
	DLQQueueName    = "jobs.dlq"
	RoutingKey      = "jobs"
	DLQRoutingKey   = "jobs.dlq"
)

// MaxRetries is how many times a failed job is delivered again before it is
// dead-lettered. It is the jobs queue's delivery limit, so the broker also
// enforces it when a worker dies without acknowledging the job.
const MaxRetries = 3

// DeclareTopology creates the jobs exchange and queue, and the jobs.dlx
// dead-letter exchange with its jobs.dlq queue, if they do not already exist.
// Both queues are quorum queues.
// It is safe to call multiple times because all declarations are idempotent.
func DeclareTopology(ch *amqp.Channel) error {
	for _, name := range []string{ExchangeName, DLXExchangeName} {
		if err := ch.ExchangeDeclare(
			name,
			"direct",
			true,  // durable
			false, // autoDelete
			false, // internal
			false, // noWait
			nil,
		); err != nil {
			return fmt.Errorf("declare exchange %q: %w", name, err)
		}
	}

	if _, err := ch.QueueDeclare(
		DLQQueueName,
		true,  // durable
		false, // autoDelete
		false, // exclusive
		false, // noWait
		amqp.Table{"x-queue-type": "quorum"},
	); err != nil {
		return fmt.Errorf("declare dlq %q: %w", DLQQueueName, err)
	}

	args := amqp.Table{
		"x-queue-type":              "quorum",
		"x-delivery-limit":          MaxRetries,
		"x-dead-letter-exchange":    DLXExchangeName,
		"x-dead-letter-routing-key": DLQRoutingKey,
		// Keep a dead-lettered message in jobs until jobs.dlq has confirmed it.
		// At-least-once dead-lettering requires the reject-publish overflow mode.
		"x-dead-letter-strategy": "at-least-once",
		"x-overflow":             "reject-publish",
	}
	if _, err := ch.QueueDeclare(
		QueueName,
		true,  // durable
		false, // autoDelete
		false, // exclusive
		false, // noWait
		args,
	); err != nil {
		return fmt.Errorf("declare queue %q: %w", QueueName, err)
	}

	if err := ch.QueueBind(
		QueueName,
		RoutingKey,
		ExchangeName,
		false, // noWait
		nil,
	); err != nil {
		return fmt.Errorf("bind queue %q to exchange %q: %w", QueueName, ExchangeName, err)
	}

	if err := ch.QueueBind(
		DLQQueueName,
		DLQRoutingKey,
		DLXExchangeName,
		false,
		nil,
	); err != nil {
		return fmt.Errorf("bind dlq %q to exchange %q: %w", DLQQueueName, DLXExchangeName, err)
	}

	return nil
}
