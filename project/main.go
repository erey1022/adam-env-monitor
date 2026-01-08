package main

import (
	"fmt"
	"log"
	"time"

	// 引入剛剛建立的 package，路徑請依照您的 go.mod 設定調整
	// 假設您的 go.mod module 名稱是 "myproject"
	"project/adam"
)

func main() {
	// --- 設定 ADAM-6015 連線資訊 ---
	// 請將此處 IP 修改為您實際設備的 IP
	deviceIP := "192.168.3.50"
	devicePort := 502

	fmt.Printf("正在連線至 ADAM-6015 (%s)...\n", deviceIP)

	// 初始化 Client
	client := adam.NewClient(deviceIP, devicePort)

	// 建立連線
	if err := client.Connect(); err != nil {
		log.Fatalf("無法連線至設備: %v", err)
	}
	defer client.Close()

	// 為了持續監控，這裡使用一個無窮迴圈，每秒讀取一次
	// 如果只需要讀一次，可以移除 for 迴圈
	for {
		fmt.Println("--------------------------------")
		fmt.Printf("讀取時間: %s\n", time.Now().Format("15:04:05"))

		// 呼叫我們寫好的 Func 讀取資料
		data, err := client.ReadTemperatures()
		if err != nil {
			log.Printf("讀取錯誤: %v", err)
			time.Sleep(2 * time.Second)
			continue
		}

		// --- 主程式邏輯判斷 ---
		for _, ch := range data {
			// 通道顯示名稱 (Ch1 ~ Ch4)
			displayCh := ch.ID + 1

			// 邏輯判斷：如果斷線，輸出 Disconnected
			if ch.IsBurnout {
				fmt.Printf("Ch %d: Disconnected (Sensor Open)\n", displayCh)
			} else {
				// 正常連線，輸出溫度值 (取小數點後2位)
				fmt.Printf("Ch %d: %.2f °C\n", displayCh, ch.Temperature)
			}
		}

		// 休眠 1 秒後再次讀取
		time.Sleep(100 * time.Millisecond)
	}
}