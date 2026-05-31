package rabbitmq

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"time"

	"github.com/hamilton/pci-api-gateway/internal/audit/domain"
	"github.com/hamilton/pci-api-gateway/internal/messaging"
	amqp "github.com/rabbitmq/amqp091-go"
)

const defaultMaxRetries = 3

type PublishChannel interface {
	PublishWithContext(ctx context.Context, exchange, key string, mandatory, immediate bool, msg amqp.Publishing) error
	NotifyPublish(confirm chan amqp.Confirmation) chan amqp.Confirmation
	Confirm(noWait bool) error
	Close() error
}

type SetupChannel interface {
	ExchangeDeclare(name, kind string, durable, autoDelete, internal, noWait bool, args amqp.Table) error
	QueueDeclare(name string, durable, autoDelete, exclusive, noWait bool, args amqp.Table) (amqp.Queue, error)
	QueueBind(name, key, exchange string, noWait bool, args amqp.Table) error
}

type Publisher struct {
	conn     *amqp.Connection
	channel  PublishChannel
	confirms bool
}

type Consumer struct {
	conn       *amqp.Connection
	channel    *amqp.Channel
	handler    func(context.Context, []byte) error
	logger     *slog.Logger
	maxRetries int
}

func DialPublisher(url string) (*Publisher, error) {
	conn, err := amqp.Dial(url)
	if err != nil {
		return nil, err
	}
	ch, err := conn.Channel()
	if err != nil {
		conn.Close()
		return nil, err
	}
	if err := Setup(ch); err != nil {
		ch.Close()
		conn.Close()
		return nil, err
	}

	publisher := &Publisher{conn: conn, channel: ch, confirms: true}
	if err := publisher.channel.Confirm(false); err != nil {
		publisher.confirms = false
	}
	return publisher, nil
}

func NewPublisherForChannel(channel PublishChannel, confirms bool) *Publisher {
	return &Publisher{channel: channel, confirms: confirms}
}

func (p *Publisher) Publish(ctx context.Context, event domain.AuditEvent) error {
	body, err := EncodeEvent(event)
	if err != nil {
		return err
	}

	msg := amqp.Publishing{
		ContentType:  "application/json",
		DeliveryMode: amqp.Persistent,
		Timestamp:    time.Now().UTC(),
		MessageId:    event.ID.String(),
		Headers: amqp.Table{
			messaging.RetryCountHeader: int32(0),
		},
		Body: body,
	}

	var confirms <-chan amqp.Confirmation
	if p.confirms {
		confirms = p.channel.NotifyPublish(make(chan amqp.Confirmation, 1))
	}

	if err := p.channel.PublishWithContext(ctx, messaging.AuditExchange, messaging.AuditRoutingKey, false, false, msg); err != nil {
		return err
	}

	if p.confirms {
		select {
		case confirmation := <-confirms:
			if !confirmation.Ack {
				return domain.ErrMessagePublishFailed
			}
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(5 * time.Second):
			return fmt.Errorf("%w: publisher confirm timeout", domain.ErrMessagePublishFailed)
		}
	}

	return nil
}

func (p *Publisher) Close() error {
	if p == nil {
		return nil
	}
	if p.channel != nil {
		_ = p.channel.Close()
	}
	if p.conn != nil {
		return p.conn.Close()
	}
	return nil
}

func DialConsumer(url string, logger *slog.Logger, handler func(context.Context, []byte) error) (*Consumer, error) {
	conn, err := amqp.Dial(url)
	if err != nil {
		return nil, err
	}
	ch, err := conn.Channel()
	if err != nil {
		conn.Close()
		return nil, err
	}
	if err := Setup(ch); err != nil {
		ch.Close()
		conn.Close()
		return nil, err
	}
	if logger == nil {
		logger = slog.Default()
	}
	return &Consumer{
		conn:       conn,
		channel:    ch,
		handler:    handler,
		logger:     logger,
		maxRetries: defaultMaxRetries,
	}, nil
}

func (c *Consumer) Run(ctx context.Context) error {
	deliveries, err := c.channel.Consume(
		messaging.AuditQueue,
		"audit-worker",
		false,
		false,
		false,
		false,
		nil,
	)
	if err != nil {
		return err
	}

	for {
		select {
		case <-ctx.Done():
			return ctx.Err()
		case delivery, ok := <-deliveries:
			if !ok {
				return errors.New("rabbitmq delivery channel closed")
			}
			c.handleDelivery(ctx, delivery)
		}
	}
}

func (c *Consumer) Close() error {
	if c == nil {
		return nil
	}
	if c.channel != nil {
		_ = c.channel.Close()
	}
	if c.conn != nil {
		return c.conn.Close()
	}
	return nil
}

func (c *Consumer) handleDelivery(ctx context.Context, delivery amqp.Delivery) {
	if err := c.handler(ctx, delivery.Body); err != nil {
		retryCount := RetryCount(delivery.Headers)
		if retryCount >= c.maxRetries {
			if pubErr := c.publishFailure(ctx, delivery.Body, retryCount, err); pubErr != nil {
				c.logger.Error("audit message dlq publish failed", "error", pubErr)
				_ = delivery.Nack(false, true)
				return
			}
			_ = delivery.Ack(false)
			return
		}

		if pubErr := c.publishRetry(ctx, delivery.Body, retryCount+1); pubErr != nil {
			c.logger.Error("audit message retry publish failed", "error", pubErr)
			_ = delivery.Nack(false, true)
			return
		}
		_ = delivery.Ack(false)
		return
	}

	_ = delivery.Ack(false)
}

func (c *Consumer) publishRetry(ctx context.Context, body []byte, retryCount int) error {
	return c.channel.PublishWithContext(ctx, messaging.AuditExchange, messaging.AuditRoutingKey, false, false, amqp.Publishing{
		ContentType:   "application/json",
		DeliveryMode:  amqp.Persistent,
		Timestamp:     time.Now().UTC(),
		CorrelationId: "",
		Headers: amqp.Table{
			messaging.RetryCountHeader: int32(retryCount),
		},
		Body: body,
	})
}

func (c *Consumer) publishFailure(ctx context.Context, body []byte, retryCount int, cause error) error {
	return c.channel.PublishWithContext(ctx, messaging.AuditExchange, messaging.AuditDLQRoutingKey, false, false, amqp.Publishing{
		ContentType:  "application/json",
		DeliveryMode: amqp.Persistent,
		Timestamp:    time.Now().UTC(),
		Headers: amqp.Table{
			messaging.RetryCountHeader: int32(retryCount),
			"error":                    cause.Error(),
		},
		Body: body,
	})
}

func Setup(ch SetupChannel) error {
	if err := ch.ExchangeDeclare(messaging.AuditExchange, "topic", true, false, false, false, nil); err != nil {
		return err
	}
	if _, err := ch.QueueDeclare(messaging.AuditDLQ, true, false, false, false, nil); err != nil {
		return err
	}
	if err := ch.QueueBind(messaging.AuditDLQ, messaging.AuditDLQRoutingKey, messaging.AuditExchange, false, nil); err != nil {
		return err
	}
	if _, err := ch.QueueDeclare(messaging.AuditQueue, true, false, false, false, amqp.Table{
		"x-dead-letter-exchange":    messaging.AuditExchange,
		"x-dead-letter-routing-key": messaging.AuditDLQRoutingKey,
	}); err != nil {
		return err
	}
	return ch.QueueBind(messaging.AuditQueue, messaging.AuditRoutingKey, messaging.AuditExchange, false, nil)
}

func EncodeEvent(event domain.AuditEvent) ([]byte, error) {
	return json.Marshal(event)
}

func DecodeEvent(body []byte) (domain.AuditEvent, error) {
	var event domain.AuditEvent
	if err := json.Unmarshal(body, &event); err != nil {
		return domain.AuditEvent{}, fmt.Errorf("%w: %v", domain.ErrInvalidPayload, err)
	}
	return event, nil
}

func RetryCount(headers amqp.Table) int {
	if headers == nil {
		return 0
	}
	value, ok := headers[messaging.RetryCountHeader]
	if !ok {
		return 0
	}
	switch v := value.(type) {
	case int:
		return v
	case int32:
		return int(v)
	case int64:
		return int(v)
	case float64:
		return int(v)
	default:
		return 0
	}
}

func ShouldDeadLetter(headers amqp.Table, maxRetries int) bool {
	if maxRetries <= 0 {
		maxRetries = defaultMaxRetries
	}
	return RetryCount(headers) >= maxRetries
}

func HealthCheck(url string) error {
	conn, err := amqp.Dial(url)
	if err != nil {
		return err
	}
	return conn.Close()
}
