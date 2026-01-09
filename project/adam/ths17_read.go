package adam

import (
	"encoding/binary"
	"fmt"
	"math"
)

// DataTHS17 儲存溫濕度資料
type DataTHS17 struct {
	Temperature float32 // 溫度 (C)
	Humidity    float32 // 濕度 (%)
}

// ReadTHS17Data 讀取 THS17 溫濕度 (Slave ID: 1)
// 注意：此函式會共用 ClientRTU，並自動切換 Slave ID
func (c *ClientRTU) ReadTHS17Data() (*DataTHS17, error) {
	c.mu.Lock()
	defer c.mu.Unlock()

	// 1. 切換 Slave ID 為 1 (THS17 預設 ID)
	c.handler.SlaveId = 2

	data := &DataTHS17{}

	// ---------------------------------------------------------
	// 讀取溫度 (Address 1 -> Index 0, Length 2 Registers)
	// 格式: IEEE754 CDAB (Little Endian Word Swap)
	// ---------------------------------------------------------
	// Address 1 (Modbus Index 0)
	tempRes, err := c.client.ReadHoldingRegisters(0, 2)
	if err != nil {
		return nil, fmt.Errorf("讀取溫度失敗: %v", err)
	}
	data.Temperature = parseFloat32CDAB(tempRes)

	// ---------------------------------------------------------
	// 讀取濕度 (Address 5 -> Index 4, Length 2 Registers)
	// ---------------------------------------------------------
	// Address 5 (Modbus Index 4)
	humiRes, err := c.client.ReadHoldingRegisters(4, 2)
	if err != nil {
		return nil, fmt.Errorf("讀取濕度失敗: %v", err)
	}
	data.Humidity = parseFloat32CDAB(humiRes)

	return data, nil
}

// parseFloat32CDAB 解析 CDAB 格式 (Mid-Little Endian)
// Modbus 標準讀取為 Big Endian (AB, CD)，但 THS17 手冊指出低位字在前 (CD, AB)
// 我們需要將 [CD, AB] 轉換為 [AB, CD] (Standard IEEE754 Big Endian)
func parseFloat32CDAB(b []byte) float32 {
	if len(b) < 4 {
		return 0
	}
	// b[0], b[1] 是 Register 1 (Low Word: CD)
	// b[2], b[3] 是 Register 2 (High Word: AB)
	
	// 重組為 ABCD (Big Endian): [b[2], b[3], b[0], b[1]]
	abcd := []byte{b[2], b[3], b[0], b[1]}
	
	bits := binary.BigEndian.Uint32(abcd)
	return math.Float32frombits(bits)
}