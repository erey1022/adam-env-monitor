package adam

import (
	"encoding/binary"
	"fmt"
	"math"
)

type Data6015 struct {
	ID          int
	Temperature float32
	IsBurnout   bool
}

// ReadTemperatures 讀取 Ch0~Ch3 溫度
func (c *Client) ReadTemperatures() ([]Data6015, error) {
	results := make([]Data6015, 4)

	// 1. 讀取斷線旗標 (00121~00124 -> Start 120, Len 4)
	burnoutResults, err := c.client.ReadCoils(120, 4)
	if err != nil {
		return nil, fmt.Errorf("6015 讀取斷線失敗: %v", err)
	}

	// 2. 讀取溫度 (40031~40038 -> Start 30, Len 8)
	tempResults, err := c.client.ReadHoldingRegisters(30, 8)
	if err != nil {
		return nil, fmt.Errorf("6015 讀取溫度失敗: %v", err)
	}

	for i := 0; i < 4; i++ {
		// 判斷斷線
		isBurnout := (burnoutResults[0]>>uint(i))&0x01 == 1

		// 解析 CDAB 格式浮點數
		idx := i * 4
		dataBytes := tempResults[idx : idx+4]
		abcdBytes := []byte{dataBytes[2], dataBytes[3], dataBytes[0], dataBytes[1]} // Swap Word
		bits := binary.BigEndian.Uint32(abcdBytes)
		tempVal := math.Float32frombits(bits)

		results[i] = Data6015{
			ID:          i,
			Temperature: tempVal,
			IsBurnout:   isBurnout,
		}
	}
	return results, nil
}