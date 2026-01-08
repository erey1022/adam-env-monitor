package adam

import (
	"encoding/binary"
	"fmt"
	"math"
)

type Data6024 struct {
	AI0Raw      uint16
	AI0Pressure float64
	AI0Status   string // Normal or Disconnected

	AI1Raw      uint16
	AI1Pressure float64
	AI1Status   string

	AI2Raw    uint16
	AI2Angle  float64
	AI2Status string

	AO0Raw   uint16
	AO0Angle float64
}

func (c *Client) Read6024Data() (*Data6024, error) {
	data := &Data6024{}

	// 1. 讀取 AI0-AI2 (40001~40003 -> Start 0, Len 3)
	aiRes, err := c.client.ReadHoldingRegisters(0, 3)
	if err != nil {
		return nil, fmt.Errorf("6024 讀取AI失敗: %v", err)
	}
	// 2. 讀取 AO0 (40011 -> Start 10, Len 1)
	aoRes, err := c.client.ReadHoldingRegisters(10, 1)
	if err != nil {
		return nil, fmt.Errorf("6024 讀取AO失敗: %v", err)
	}
	// 3. 讀取 Status (40021~40023 -> Start 20, Len 3)
	stRes, err := c.client.ReadHoldingRegisters(20, 3)
	if err != nil {
		return nil, fmt.Errorf("6024 讀取狀態失敗: %v", err)
	}

	// 數值解析
	data.AI0Raw = binary.BigEndian.Uint16(aiRes[0:2])
	data.AI1Raw = binary.BigEndian.Uint16(aiRes[2:4])
	data.AI2Raw = binary.BigEndian.Uint16(aiRes[4:6])
	data.AO0Raw = binary.BigEndian.Uint16(aoRes[0:2])

	// 狀態解析 (值為2代表斷線)
	data.AI0Status = checkStatus(binary.BigEndian.Uint16(stRes[0:2]))
	data.AI1Status = checkStatus(binary.BigEndian.Uint16(stRes[2:4]))
	data.AI2Status = checkStatus(binary.BigEndian.Uint16(stRes[4:6]))

	// 數值換算
	data.AI0Pressure = scale(float64(data.AI0Raw), 0, 65535, -750, 750)
	data.AI1Pressure = scale(float64(data.AI1Raw), 0, 65535, -750, 750)
	data.AI2Angle = scale(float64(data.AI2Raw), 33427, 65016, 90, 0)
	data.AO0Angle = scale(float64(data.AO0Raw), 0, 4095, 90, 0) // 0->90度, 4095->0度

	return data, nil
}

// WriteAO0Angle 寫入角度 (0-90度 -> 4095-0 Raw)
func (c *Client) WriteAO0Angle(angle float64) error {
	if angle < 0 || angle > 90 {
		return fmt.Errorf("角度 %.2f 超出範圍", angle)
	}
	// 換算: 0度=4095, 90度=0
	raw := uint16(math.Round((90 - angle) * 4095 / 90))
	_, err := c.client.WriteSingleRegister(10, raw) // 40011 -> 10
	return err
}

func scale(val, inMin, inMax, outMin, outMax float64) float64 {
	return (val-inMin)*(outMax-outMin)/(inMax-inMin) + outMin
}

func checkStatus(val uint16) string {	
	//if val == 2 {
	//	return "Disconnected"
	//} else if val == 0 {
	//	return "Normal"
	//}
	//return "Abnormal"
	switch val {
    case 2:
        return "Disconnected"
    case 0:
        return "Normal"
    default:
        return "Abnormal"
    }
}