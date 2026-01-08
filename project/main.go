package main

import (
	"fmt"
	"log"
	"time"

	// 請確認這裡的 module 名稱與您的 go.mod 一致
	"project/adam"
)

func main() {
	// ==========================================
	// 1. 設定與連線
	// ==========================================
	
	// 設定 ADAM-6015
	ip6015 := "192.168.3.50" // 請修改為實際 IP
	client15 := adam.NewClient(ip6015, 502)
	if err := client15.Connect(); err != nil {
		log.Printf("ADAM-6015 連線失敗: %v", err)
	} else {
		fmt.Printf("ADAM-6015 (%s) 連線成功\n", ip6015)
		defer client15.Close()
	}

	// 設定 ADAM-6024
	ip6024 := "192.168.3.51" // 請修改為實際 IP
	client24 := adam.NewClient(ip6024, 502)
	if err := client24.Connect(); err != nil {
		log.Printf("ADAM-6024 連線失敗: %v", err)
	} else {
		fmt.Printf("ADAM-6024 (%s) 連線成功\n", ip6024)
		defer client24.Close()
	}

	// ==========================================
	// 2. 初始化動作 (寫入 AO)
	// ==========================================
	// 程式啟動時，將 6024 的 AO0 設為 45 度
	fmt.Println("正在初始化 ADAM-6024 AO0 為 45.0 度...")
	if err := client24.WriteAO0Angle(45.0); err != nil {
		log.Printf("寫入 AO 失敗: %v", err)
	} else {
		fmt.Println("AO 寫入成功")
	}

	// ==========================================
	// 3. 主迴圈 (讀取與邏輯判斷)
	// ==========================================
	ticker := time.NewTicker(1 * time.Second)
	defer ticker.Stop()

	for range ticker.C {
		fmt.Printf("\n====== 讀取時間: %s ======\n", time.Now().Format("15:04:05"))

		// --- 處理 ADAM-6015 (溫度) ---
		fmt.Println(">> ADAM-6015 (Temperature):")
		data15, err := client15.ReadTemperatures()
		if err != nil {
			fmt.Printf("   讀取錯誤: %v\n", err)
		} else {
			for _, ch := range data15 {
				if ch.IsBurnout {
					fmt.Printf("   Ch%d: Disconnected\n", ch.ID)
				} else {
					fmt.Printf("   Ch%d: %.2f °C\n", ch.ID, ch.Temperature)
				}
			}
		}

		// --- 處理 ADAM-6024 (通用 I/O) ---
		fmt.Println(">> ADAM-6024 (Pressure/Angle):")
		data24, err := client24.Read6024Data()
		if err != nil {
			fmt.Printf("   讀取錯誤: %v\n", err)
		} else {
			// AI0
			if data24.AI0Status == "Disconnected" {
				fmt.Printf("   AI0: Disconnected (Raw: %d)\n", data24.AI0Raw)
			} else {
				fmt.Printf("   AI0: %.2f Pa (Status: %s)\n", data24.AI0Pressure, data24.AI0Status)
			}

			// AI1
			if data24.AI1Status == "Disconnected" {
				fmt.Printf("   AI1: Disconnected (Raw: %d)\n", data24.AI1Raw)
			} else {
				fmt.Printf("   AI1: %.2f Pa (Status: %s)\n", data24.AI1Pressure, data24.AI1Status)
			}

			// AI2
			if data24.AI2Status == "Disconnected" {
				fmt.Printf("   AI2: Disconnected (Raw: %d)\n", data24.AI2Raw)
			} else {
				fmt.Printf("   AI2: %.2f° (Status: %s)\n", data24.AI2Angle, data24.AI2Status)
			}

			// AO0 回讀
			fmt.Printf("   AO0: %.2f° (Raw: %d)\n", data24.AO0Angle, data24.AO0Raw)
		}
	}
}