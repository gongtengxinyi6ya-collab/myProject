package mq

import (
	"log"
	"time"

	"github.com/nats-io/nats.go"
)

// 事件主题
const (
	SubjectResourceAudited = "resource.audited"
)

// Client NATS 客户端封装
type Client struct {
	nc *nats.Conn
}

// Connect 连接 NATS（失败自动重连，不阻塞启动）
func Connect(url string) (*Client, error) {
	nc, err := nats.Connect(url,
		nats.Timeout(5*time.Second),
		nats.RetryOnFailedConnect(true),
		nats.MaxReconnects(-1),
		nats.ReconnectWait(3*time.Second),
		nats.DisconnectErrHandler(func(_ *nats.Conn, err error) {
			if err != nil {
				log.Printf("[mq] disconnected: %v", err)
			}
		}),
		nats.ReconnectHandler(func(c *nats.Conn) {
			log.Printf("[mq] reconnected to %s", c.ConnectedUrl())
		}),
	)
	if err != nil {
		return nil, err
	}
	return &Client{nc: nc}, nil
}

// Publish 发布消息（Flush 确保到达 Broker，避免连接缓冲丢弃）
func (c *Client) Publish(subject string, data []byte) error {
	if err := c.nc.Publish(subject, data); err != nil {
		return err
	}
	return c.nc.FlushTimeout(2 * time.Second)
}

// Subscribe 订阅消息
func (c *Client) Subscribe(subject string, fn func(*nats.Msg)) (*nats.Subscription, error) {
	return c.nc.Subscribe(subject, fn)
}

// QueueSubscribe 以队列组方式订阅：同组多副本中每条消息只投递给其中一个实例
func (c *Client) QueueSubscribe(subject, queue string, fn func(*nats.Msg)) (*nats.Subscription, error) {
	return c.nc.QueueSubscribe(subject, queue, fn)
}

// Close 关闭连接
func (c *Client) Close() {
	_ = c.nc.Flush()
	c.nc.Close()
}
