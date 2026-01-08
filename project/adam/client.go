package adam

import (
	"fmt"
	"time"

	"github.com/goburrow/modbus"
)

// Client 封裝 Modbus Client
type Client struct {
	handler *modbus.TCPClientHandler
	client  modbus.Client
	IP      string
}

// NewClient 建立連線設定
func NewClient(ip string, port int) *Client {
	address := fmt.Sprintf("%s:%d", ip, port)
	handler := modbus.NewTCPClientHandler(address)
	handler.Timeout = 2 * time.Second
	handler.SlaveId = 1

	return &Client{
		handler: handler,
		client:  modbus.NewClient(handler),
		IP:      ip,
	}
}

// Connect 建立連線
func (c *Client) Connect() error {
	return c.handler.Connect()
}

// Close 關閉連線
func (c *Client) Close() error {
	return c.handler.Close()
}