package adam

import (
	"encoding/binary"
	"fmt"
	"sync"
	"time"

	"github.com/goburrow/modbus"
)

// Data7088 儲存 M-7088D 的讀取結果
type Data7088 struct {
	IsRunning   [5]bool
	DutyCycles  [5]float64
	Frequencies [5]uint32
}

// ClientRTU 封裝 Modbus RTU Client
type ClientRTU struct {
	handler *modbus.RTUClientHandler
	client  modbus.Client
	mu      sync.Mutex
}

// NewClientRTU 建立 RTU 連線設定
func NewClientRTU(comPort string, baudRate int) *ClientRTU {
	handler := modbus.NewRTUClientHandler(comPort)
	handler.BaudRate = baudRate
	handler.DataBits = 8
	handler.Parity = "N"
	handler.StopBits = 1
	handler.Timeout = 1 * time.Second
	// SlaveId 會在讀寫時動態切換

	return &ClientRTU{
		handler: handler,
		client:  modbus.NewClient(handler),
	}
}

// Connect 開啟串列埠
func (c *ClientRTU) Connect() error {
	return c.handler.Connect()
}

// Close 關閉串列埠
func (c *ClientRTU) Close() error {
	return c.handler.Close()
}

// Read7088Data 讀取 M-7088D (假設 ID=2)
func (c *ClientRTU) Read7088Data() (*Data7088, error) {
	c.mu.Lock()
	defer c.mu.Unlock()

	// ★★★ 切換 Slave ID (請確認您的 M-7088D ID) ★★★
	c.handler.SlaveId = 3 // 切換 ID 為 3 

	data := &Data7088{}

	// 1. PWM Status (Coils 00001~00005 -> Index 0)
	coilResults, err := c.client.ReadCoils(0, 5)
	if err != nil {
		return nil, fmt.Errorf("7088 PWM Status Error: %v", err)
	}
	for i := 0; i < 5; i++ {
		data.IsRunning[i] = (coilResults[0]>>uint(i))&0x01 == 1
	}

	// 2. Duty Cycle (40705 -> Index 704)
	dutyResults, err := c.client.ReadHoldingRegisters(704, 5)
	if err != nil {
		return nil, fmt.Errorf("7088 Duty Error: %v", err)
	}
	for i := 0; i < 5; i++ {
		raw := binary.BigEndian.Uint16(dutyResults[i*2 : i*2+2])
		data.DutyCycles[i] = float64(raw) / 10.0
	}

	// 3. Frequency (40737 -> Index 736)
	freqResults, err := c.client.ReadHoldingRegisters(736, 10)
	if err != nil {
		return nil, fmt.Errorf("7088 Freq Error: %v", err)
	}
	for i := 0; i < 5; i++ {
		idx := i * 4
		lowWord := binary.BigEndian.Uint16(freqResults[idx : idx+2])
		highWord := binary.BigEndian.Uint16(freqResults[idx+2 : idx+4])
		data.Frequencies[i] = (uint32(highWord) << 16) | uint32(lowWord)
	}

	return data, nil
}

// SetPWMStatus (ID=2)
func (c *ClientRTU) SetPWMStatus(channel int, enable bool) error {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.handler.SlaveId = 3 // 切換 ID

	address := uint16(channel)
	value := uint16(0x0000)
	if enable {
		value = 0xFF00
	}
	_, err := c.client.WriteSingleCoil(address, value)
	return err
}

// SetDutyCycle (ID=2)
func (c *ClientRTU) SetDutyCycle(channel int, value float64) error {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.handler.SlaveId = 3 // 切換 ID

	address := uint16(704 + channel)
	writeVal := uint16(value * 10)
	_, err := c.client.WriteSingleRegister(address, writeVal)
	return err
}

// SetFrequency (ID=2)
func (c *ClientRTU) SetFrequency(channel int, hz uint32) error {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.handler.SlaveId = 3 // 切換 ID

	startAddr := uint16(736 + channel*2)
	lowWord := uint16(hz & 0xFFFF)
	highWord := uint16(hz >> 16)
	
	payload := make([]byte, 4)
	binary.BigEndian.PutUint16(payload[0:2], lowWord)
	binary.BigEndian.PutUint16(payload[2:4], highWord)

	_, err := c.client.WriteMultipleRegisters(startAddr, 2, payload)
	return err
}