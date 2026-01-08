package main

import (
	//"encoding/json"
	"fmt"
	"log"
	"net/http"
	"sync"
	"time"

	"github.com/gorilla/websocket"
	
	// 請依據您的專案名稱修改路徑
	"project/adam"
)

// ==========================================
// 資料結構定義
// ==========================================

// Payload 傳送給網頁的完整資料包
type Payload struct {
	Type      	string         	`json:"type"` // "update" or "error"
	Timestamp 	string         	`json:"timestamp"`
	Data6015  	[]adam.Data6015 `json:"data_6015"`
	Data6024  	*adam.Data6024  `json:"data_6024"`
	Status6015 	bool		  	`json:"status_6015"`
	Status6024 	bool		  	`json:"status_6024"`
}

// Command 接收網頁傳來的指令
type Command struct {
	Action string  `json:"action"` // e.g., "set_ao"
	Value  float64 `json:"value"`
}

// ==========================================
// 全域變數與鎖
// ==========================================

var (
	// WebSocket 升級器
	upgrader = websocket.Upgrader{
		CheckOrigin: func(r *http.Request) bool { return true },
	}

	// 連線池 (管理所有連線的瀏覽器)
	clients   = make(map[*websocket.Conn]bool)
	clientsMu sync.Mutex

	// Modbus 客戶端 (全域以便不同 Func 存取)
	client15 *adam.Client
	client24 *adam.Client

	// 互斥鎖：保護 ADAM-6024，避免同時「讀取迴圈」與「寫入指令」衝突
	mu6024 sync.Mutex
)

// ==========================================
// WebSocket 處理邏輯
// ==========================================

func handleWebSocket(w http.ResponseWriter, r *http.Request) {
	// 升級 HTTP 連線為 WebSocket
	ws, err := upgrader.Upgrade(w, r, nil)
	if err != nil {
		log.Printf("WebSocket 升級失敗: %v", err)
		return
	}
	defer ws.Close()

	// 加入連線池
	clientsMu.Lock()
	clients[ws] = true
	clientsMu.Unlock()

	log.Println("新用戶端已連線")

	// 監聽來自網頁的訊息 (寫入指令)
	for {
		var cmd Command
		// 讀取 JSON
		err := ws.ReadJSON(&cmd)
		if err != nil {
			//log.Printf("用戶端斷線: %v", err)
			clientsMu.Lock()
			delete(clients, ws)
			clientsMu.Unlock()
			break
		}

		// 處理指令
		if cmd.Action == "set_ao" {
			handleWriteCommand(cmd.Value)
		}
	}
}

// 處理寫入指令
func handleWriteCommand(angle float64) {
	//fmt.Printf("收到寫入指令: 設定 AO0 為 %.2f 度\n", angle)

	// 加鎖，確保此時沒有人在讀取 6024
	mu6024.Lock()
	defer mu6024.Unlock()

	if client24 != nil {
		err := client24.WriteAO0Angle(angle)
		if err != nil {
			//log.Printf("寫入失敗: %v", err)
		} else {
			//log.Println("寫入成功")
		}
	}
}

// 推播資料給所有連線者
func broadcast(payload Payload) {
	clientsMu.Lock()
	defer clientsMu.Unlock()

	for client := range clients {
		err := client.WriteJSON(payload)
		if err != nil {
			//log.Printf("推播錯誤，移除客戶端: %v", err)
			client.Close()
			delete(clients, client)
		}
	}
}

// ==========================================
// 主程式
// ==========================================

func main() {
	// 1. Modbus 連線初始化
	ip6015 := "192.168.3.50" // 請修改為實際 IP
	ip6024 := "192.168.3.51" // 請修改為實際 IP

	client15 = adam.NewClient(ip6015, 502)
	client24 = adam.NewClient(ip6024, 502)

	// 嘗試連線 (不強制退出，讓程式繼續跑 Web Server)
	if err := client15.Connect(); err != nil {
		//log.Printf("ADAM-6015 連線失敗: %v", err)
	}
	if err := client24.Connect(); err != nil {
		//log.Printf("ADAM-6024 連線失敗: %v", err)
	}
	defer client15.Close()
	defer client24.Close()

	// 2. 啟動背景輪詢 (Polling) Goroutine
	go func() {
		ticker := time.NewTicker(1000 * time.Millisecond)
		defer ticker.Stop()

		for range ticker.C {
			payload := Payload{
				Type:      "update",
				Timestamp: time.Now().Format("15:04:05"),
			}

			// 讀取 6015
			if data15, err := client15.ReadTemperatures(); err == nil {
				payload.Data6015 = data15
				payload.Status6015 = true
			} else {
				payload.Status6015 = false
				//log.Printf("6015 讀取錯誤: %v", err)
			}

			// 讀取 6024 (需加鎖)
			mu6024.Lock()
			if data24, err := client24.Read6024Data(); err == nil {
				payload.Data6024 = data24
				payload.Status6024 = true
			} else {
				payload.Status6024 = false
				//log.Printf("6024 讀取錯誤: %v", err)
			}
			mu6024.Unlock()

			// 發送給網頁
			broadcast(payload)
		}
	}()

	// 3. 設定 HTTP 路由
	// 負責提供 HTML 頁面
	http.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		http.ServeFile(w, r, "index.html")
	})

	// 負責 WebSocket 連線
	http.HandleFunc("/ws", handleWebSocket)

	// 4. 啟動 Web Server
	port := ":8080"
	fmt.Printf("網頁伺服器啟動中 http://localhost%s\n", port)
	if err := http.ListenAndServe(port, nil); err != nil {
		log.Fatal("ListenAndServe:", err)
	}
}