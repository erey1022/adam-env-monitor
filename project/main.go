package main

	import (
	"fmt"
	"log"
	"net/http"
	"sync"
	"time"

	"github.com/gorilla/websocket"
	"project/adam"
)

// ==========================================
// 資料結構定義
// ==========================================

// Payload 傳送給網頁的完整資料包
type Payload struct {
	Type       string          `json:"type"`
	Timestamp  string          `json:"timestamp"`
	
	// TCP Devices
	Data6015   []adam.Data6015 `json:"data_6015"`
	Status6015 bool            `json:"status_6015"`
	Data6024   *adam.Data6024  `json:"data_6024"`
	Status6024 bool            `json:"status_6024"`
	Data6052   *adam.Data6052  `json:"data_6052"`
	Status6052 bool            `json:"status_6052"`

	// RTU Device (M-7088D) - 新增
	Data7088   *adam.Data7088  `json:"data_7088"`
	Status7088 bool            `json:"status_7088"`

	DataTHS17   *adam.DataTHS17 `json:"data_ths17"` // 新增
	StatusTHS17 bool            `json:"status_ths17"` // 新增

	DataEPT1    *adam.DataEPT1  `json:"data_ept1"`  // 新增
	StatusEPT1  bool            `json:"status_ept1"` // 新增
}

type Command struct {
	Action  string  `json:"action"` 
	Channel int     `json:"channel"`
	Value   float64 `json:"value"` // 用於 AO, Duty
	Value32 int     `json:"value32"` // 用於 Frequency (因為是整數)
	State   bool    `json:"state"` // 用於 DO, PWM Start
}

// ==========================================
// 全域變數
// ==========================================

var (
	upgrader = websocket.Upgrader{CheckOrigin: func(r *http.Request) bool { return true }}
	clients   = make(map[*websocket.Conn]bool)
	clientsMu sync.Mutex

	// TCP Clients
	client15 *adam.Client
	client24 *adam.Client
	client52 *adam.Client
	// RTU Client (新增)
	clientRTU *adam.ClientRTU

	// 互斥鎖：保護 ADAM-6024，避免同時「讀取迴圈」與「寫入指令」衝突
	mu6024 sync.Mutex
	mu6052 sync.Mutex
	// 7088 的鎖已經內建在 ClientRTU struct 中，這裡不需要額外的外部鎖

	state6052 adam.State6052
)

// ==========================================
// 邏輯處理
// ==========================================

func handleWebSocket(w http.ResponseWriter, r *http.Request) {
	// 升級 HTTP 連線為 WebSocket
	ws, err := upgrader.Upgrade(w, r, nil)
	if err != nil { return }
	defer ws.Close()

	// 加入連線池
	clientsMu.Lock()
	clients[ws] = true
	clientsMu.Unlock()

	log.Println("新用戶端已連線")

	// 監聽來自網頁的訊息 (寫入指令)
	for {
		var cmd Command
		if err := ws.ReadJSON(&cmd); err != nil {
			clientsMu.Lock()
			delete(clients, ws)
			clientsMu.Unlock()
			break
		}

		switch cmd.Action {
		case "set_ao":
			handleWriteAO(cmd.Value)
		case "set_do":
			handleWriteDO(cmd.Channel, cmd.State)
		
		// --- M-7088D 控制指令 ---
		case "set_pwm_start":
			if clientRTU != nil {
				if err := clientRTU.SetPWMStatus(cmd.Channel, cmd.State); err != nil {
					log.Printf("PWM Start 失敗: %v", err)
				}
			}
		case "set_pwm_duty":
			if clientRTU != nil {
				if err := clientRTU.SetDutyCycle(cmd.Channel, cmd.Value); err != nil {
					log.Printf("PWM Duty 失敗: %v", err)
				}
			}
		case "set_pwm_freq":
			if clientRTU != nil {
				if err := clientRTU.SetFrequency(cmd.Channel, uint32(cmd.Value32)); err != nil {
					log.Printf("PWM Freq 失敗: %v", err)
				}
			}
		}
	}
}

// ... handleWriteAO, handleWriteDO, broadcast 保持不變 (省略以節省空間) ...
func handleWriteAO(angle float64) {
	mu6024.Lock()
	defer mu6024.Unlock()
	if client24 != nil { client24.WriteAO0Angle(angle) }
}

func handleWriteDO(ch int, state bool) {
	mu6052.Lock()
	defer mu6052.Unlock()
	if client52 != nil { client52.WriteDO(ch, state) }
}

// 推播資料給所有連線者
func broadcast(payload Payload) {
	clientsMu.Lock()
	defer clientsMu.Unlock()

	for client := range clients {
		client.WriteJSON(payload)
	}
}

// ==========================================
// 主程式
// ==========================================

func main() {
	// TCP 設定
	client15 = adam.NewClient("192.168.3.50", 502)
	client24 = adam.NewClient("192.168.3.51", 502)
	client52 = adam.NewClient("192.168.3.52", 502)

	// RTU 設定 (請修改 COM Port)
	// Windows: "COM1", "COM3" 等
	// Linux/RPi: "/dev/ttyUSB0", "/dev/ttyS0"
	comPort := "COM3" 
	clientRTU = adam.NewClientRTU(comPort, 9600) // 預設 Baud 9600

	// 連線嘗試
	if err := client15.Connect(); err != nil { log.Println("6015 Fail:", err) }
	if err := client24.Connect(); err != nil { log.Println("6024 Fail:", err) }
	if err := client52.Connect(); err != nil { log.Println("6052 Fail:", err) }
	if err := clientRTU.Connect(); err != nil { log.Println("RTU Fail:", err) }

	defer client15.Close()
	defer client24.Close()
	defer client52.Close()
	defer clientRTU.Close()

	// 輪詢 Goroutine
	go func() {
		ticker := time.NewTicker(1 * time.Second)
		defer ticker.Stop()

		for range ticker.C {
			payload := Payload{
				Type:      "update",
				Timestamp: time.Now().Format("15:04:05"),
			}

			// --- 6015 (Client 內無鎖，主程式無需鎖) ---
			if data, err := client15.ReadTemperatures(); err == nil {
				payload.Data6015 = data
				payload.Status6015 = true
			} else {
				payload.Status6015 = false
			}

			// --- 6024 (需要鎖) ---
			mu6024.Lock()
			if data, err := client24.Read6024Data(); err == nil {
				payload.Data6024 = data
				payload.Status6024 = true
			} else {
				payload.Status6024 = false
			}
			mu6024.Unlock()

			// --- 6052 (需要鎖) ---
			mu6052.Lock() // ★★★ 務必確認這裡有 Lock ★★★
			if data, err := client52.Read6052Data(&state6052); err == nil {
				payload.Data6052 = data
				payload.Status6052 = true
			} else {
				payload.Status6052 = false
			}
			mu6052.Unlock()

			// --- RTU 設備讀取 (序列化執行) ---
			// 由於共用 COM Port，這裡的順序很重要，且內部的 Mutex 會保護
			
			// 1. 讀取 M-7088D (ID=3)
			if data, err := clientRTU.Read7088Data(); err == nil {
				payload.Data7088 = data
				payload.Status7088 = true
			} else {
				payload.Status7088 = false
			}

			// 2. 讀取 THS17 (ID=2) - 新增
			if data, err := clientRTU.ReadTHS17Data(); err == nil {
				payload.DataTHS17 = data
				payload.StatusTHS17 = true
			} else {
				// log.Printf("THS17 Error: %v", err)
				payload.StatusTHS17 = false
			}

			// 3. EPT1 (ID=1) - 新增
			if data, err := clientRTU.ReadEPT1Data(); err == nil {
				payload.DataEPT1 = data
				payload.StatusEPT1 = true
			} else {
				// log.Printf("EPT1 Error: %v", err) // Debug用
				payload.StatusEPT1 = false
			}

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

	fmt.Println("Server started at http://localhost:8080")
	log.Fatal(http.ListenAndServe(":8080", nil))
}