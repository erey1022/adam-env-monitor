package adam

import (
	"encoding/binary"
	"fmt"
	"math"
	"time"

	"github.com/goburrow/modbus"
)

// ChannelData 儲存單一通道的讀取結果
type ChannelData struct {
	ID          int     // 通道編號 0-3
	Temperature float32 // 溫度值
	IsBurnout   bool    // 是否斷線
}

// Client 封裝 Modbus Client
type Client struct {
	handler *modbus.TCPClientHandler
	client  modbus.Client
}

// NewClient 建立連線設定
func NewClient(ip string, port int) *Client {
	// 設定 Modbus TCP 連線參數
	address := fmt.Sprintf("%s:%d", ip, port)
	handler := modbus.NewTCPClientHandler(address)
	handler.Timeout = 2 * time.Second
	handler.SlaveId = 1 // ADAM 預設 Slave ID 通常為 1

	return &Client{
		handler: handler,
		client:  modbus.NewClient(handler),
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

// ReadTemperatures 讀取 Ch0~Ch3 的溫度與斷線狀態
func (c *Client) ReadTemperatures() ([]ChannelData, error) {
	results := make([]ChannelData, 4)

	// ---------------------------------------------------------
	// 步驟 1: 讀取斷線旗標 (Coils)
	// 說明書位址: 00121 ~ 00124 (通道 0~3)
	// Modbus 邏輯位址 = 121 - 1 = 120
	// ---------------------------------------------------------
	burnoutResults, err := c.client.ReadCoils(120, 4)
	if err != nil {
		return nil, fmt.Errorf("讀取斷線旗標失敗: %v", err)
	}

	// ---------------------------------------------------------
	// 步驟 2: 讀取浮點數溫度值 (Holding Registers)
	// 說明書位址: 40031 開始 (通道 0~3，每個通道 2 個 Register)
	// Modbus 邏輯位址 = 31 - 1 = 30
	// 讀取長度 = 4 個通道 * 2 個暫存器 = 8 Words
	// ---------------------------------------------------------
	tempResults, err := c.client.ReadHoldingRegisters(30, 8)
	if err != nil {
		return nil, fmt.Errorf("讀取溫度數值失敗: %v", err)
	}

	// ---------------------------------------------------------
	// 步驟 3: 解析資料
	// ---------------------------------------------------------
	for i := 0; i < 4; i++ {
		// --- 解析斷線狀態 (Bit parsing) ---
		// ReadCoils 回傳的是 byte array，我們需要檢查第 i 個 bit
		// byte 0 包含 bits 0-7
		isBurnout := (burnoutResults[0]>>uint(i))&0x01 == 1

		// --- 解析溫度 (CDAB Float parsing) ---
		// 每個通道佔用 4 bytes (2 registers)
		startIdx := i * 4
		dataBytes := tempResults[startIdx : startIdx+4]

		// 處理 CDAB 格式轉換
		// 原始讀入 (Big Endian Modbus): [Reg1_Hi, Reg1_Lo, Reg2_Hi, Reg2_Lo]
		// 假設 Reg1 是 CD, Reg2 是 AB (CDAB 格式)
		// 我們需要將其轉換為標準 IEEE754 Big Endian (ABCD) -> [Reg2_Hi, Reg2_Lo, Reg1_Hi, Reg1_Lo]
		
		// 根據手冊 CDAB 格式，通常意味著 Word Swap (字組交換)
		// 將第二個 Register (bytes 2,3) 放到前面，第一個 Register (bytes 0,1) 放到後面
		abcdBytes := []byte{
			dataBytes[2], dataBytes[3], // AB
			dataBytes[0], dataBytes[1], // CD
		}

		// 轉換 bytes 為 float32
		bits := binary.BigEndian.Uint32(abcdBytes)
		tempVal := math.Float32frombits(bits)

		results[i] = ChannelData{
			ID:          i,
			Temperature: tempVal,
			IsBurnout:   isBurnout,
		}
	}

	return results, nil
}