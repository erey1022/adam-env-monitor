package adam

import (
	"encoding/binary"
	"fmt"
	"math"
)

// DataEPT1 儲存 EPT1 的讀取結果
type DataEPT1 struct {
	Temperature  float32 // 溫度 (C)
	FlowVelocity float32 // 流速 (cm/s)
}

// ReadEPT1Data 讀取 EPT1 溫度與流速
func (c *ClientRTU) ReadEPT1Data() (*DataEPT1, error) {
	c.mu.Lock()
	defer c.mu.Unlock()

	// ★★★ 切換 Slave ID (請確認您的 EPT1 ID) ★★★
	// 假設 EPT1 的 Slave ID 設定為 3
	c.handler.SlaveId = 1

	data := &DataEPT1{}

	// ---------------------------------------------------------
	// 1. 讀取溫度 (Address 4139 -> Index 4138, Length 2)
	// ---------------------------------------------------------
	tempRes, err := c.client.ReadHoldingRegisters(4139, 2)
	if err != nil {
		return nil, fmt.Errorf("EPT1 讀取溫度失敗: %v", err)
	}
	// 使用 CDAB 格式解析
	data.Temperature = parseFloat32CDAB_EPT(tempRes)

	// ---------------------------------------------------------
	// 2. 讀取流速 (Address 4145 -> Index 4144, Length 2)
	// ---------------------------------------------------------
	flowRes, err := c.client.ReadHoldingRegisters(4145, 2)
	if err != nil {
		return nil, fmt.Errorf("EPT1 讀取流速失敗: %v", err)
	}
	// 使用 CDAB 格式解析
	data.FlowVelocity = parseFloat32CDAB_EPT(flowRes)

	return data, nil
}

// parseFloat32CDAB_EPT 解析 CDAB 格式 (Word Swap)
// EPT1 回傳順序為: [Register 1 (Low Word), Register 2 (High Word)]
// 我們需要將其重組為 IEEE754 標準 Big Endian: [Register 2, Register 1]
func parseFloat32CDAB_EPT(b []byte) float32 {
	if len(b) < 4 {
		return 0
	}
	// 原始 bytes: [b0, b1, b2, b3] -> [CD, AB]
	// 目標 bytes: [b2, b3, b0, b1] -> [AB, CD]
	abcd := []byte{b[2], b[3], b[0], b[1]}
	
	bits := binary.BigEndian.Uint32(abcd)
	return math.Float32frombits(bits)
}