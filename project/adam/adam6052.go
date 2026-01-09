package adam

import (
	"encoding/binary"
	"fmt"
	"time"
)

// Data6052 儲存 ADAM-6052 的讀取結果
type Data6052 struct {
	// 計數器與 RPM (DI0~DI4)
	Counters [5]uint32
	RPMs     [5]float64

	// DI 狀態 (DI5~DI7)
	DIs [3]bool

	// DO 狀態 (DO0~DO2)
	DOs [3]bool
}

// State6052 用於計算 RPM 的狀態記憶 (儲存上一次的數值與時間)
type State6052 struct {
	LastCounts [5]uint32
	LastTime   time.Time
	Initialized bool
}

// Read6052Data 讀取資料並計算 RPM
// state 參數用於計算 RPM (傳入指標以更新狀態)
func (c *Client) Read6052Data(state *State6052) (*Data6052, error) {
	data := &Data6052{}

	// ---------------------------------------------------------
	// 1. 讀取計數器值 (Holding Registers 40001~40010)
	// DI0~DI4，每個通道 2 個 Register (32-bit)，共 10 個 Register
	// Modbus Address: 40001 -> Index 0
	// ---------------------------------------------------------
	cntResults, err := c.client.ReadHoldingRegisters(0, 10)
	if err != nil {
		return nil, fmt.Errorf("讀取計數器失敗: %v", err)
	}

	currentTime := time.Now()

	for i := 0; i < 5; i++ {
		// 修正索引：每個通道佔用 4 bytes (2 registers)
		idx := i * 4
		
		// 取得該通道的 4 個 bytes: [Reg1_Hi, Reg1_Lo, Reg2_Hi, Reg2_Lo]
		// Modbus 順序讀取：cntResults[idx]~[idx+3]
		rawBytes := cntResults[idx : idx+4]

		// --- 處理 CDAB 格式 (Word Swap) ---
		// 說明：
		// Modbus 讀到的前兩個 Byte (Register 1) 是 Low Word (CD)
		// Modbus 讀到的後兩個 Byte (Register 2) 是 High Word (AB)
		// Go 的 binary.BigEndian.Uint32 需要 [High Word, Low Word] (ABCD)
		// 因此我們將 Register 2 (bytes 2,3) 放到前面，Register 1 (bytes 0,1) 放到後面
		abcdBytes := []byte{
			rawBytes[2], rawBytes[3], // AB (High Word)
			rawBytes[0], rawBytes[1], // CD (Low Word)
		}

		data.Counters[i] = binary.BigEndian.Uint32(abcdBytes)

		// --- 計算 RPM ---
		// 公式: RPM = (Delta_Count / 2 pulse) / Delta_Time_Minute
		if state.Initialized {
			deltaCount := int64(data.Counters[i]) - int64(state.LastCounts[i])
			// 處理計數器溢位 (Overflow) 狀況
			if deltaCount < 0 {
				deltaCount += 4294967296 // + 2^32
			}

			duration := currentTime.Sub(state.LastTime).Minutes()
			if duration > 0 {
				// 每轉 2 pulse
				revs := float64(deltaCount) / 2.0
				data.RPMs[i] = revs / duration
			}
		}
		
		// 更新狀態
		state.LastCounts[i] = data.Counters[i]
	}
	state.LastTime = currentTime
	state.Initialized = true

	// ---------------------------------------------------------
	// 2. 讀取 DI5~DI7 (Coils 00006~00008)
	// Modbus Address: 00006 -> Index 5
	// Length: 3
	// ---------------------------------------------------------
	diResults, err := c.client.ReadCoils(5, 3)
	if err != nil {
		return nil, fmt.Errorf("讀取 DI 失敗: %v", err)
	}
	// 解析 byte array 到 bool (byte 0 的 bit 0,1,2)
	for i := 0; i < 3; i++ {
		data.DIs[i] = (diResults[0]>>uint(i))&0x01 == 1
	}

	// ---------------------------------------------------------
	// 3. 讀取 DO0~DO2 (Coils 00017~00019)
	// Modbus Address: 00017 -> Index 16
	// Length: 3
	// ---------------------------------------------------------
	doResults, err := c.client.ReadCoils(16, 3)
	if err != nil {
		return nil, fmt.Errorf("讀取 DO 失敗: %v", err)
	}
	for i := 0; i < 3; i++ {
		data.DOs[i] = (doResults[0]>>uint(i))&0x01 == 1
	}

	return data, nil
}

// WriteDO 控制 DO 輸出
// channel: 0~2 (對應 DO0~DO2)
// value: true(ON) / false(OFF)
func (c *Client) WriteDO(channel int, value bool) error {
	if channel < 0 || channel > 2 {
		return fmt.Errorf("DO 通道 %d 超出範圍 (0-2)", channel)
	}

	// Modbus Address: 00017 -> Index 16
	coilAddress := 16 + uint16(channel)
	
	var val uint16
	if value {
		val = 0xFF00 // ON
	} else {
		val = 0x0000 // OFF
	}

	_, err := c.client.WriteSingleCoil(coilAddress, val)
	return err
}