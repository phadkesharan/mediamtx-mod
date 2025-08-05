package main

import (
	"flag"
	"fmt"
	"log"
	"net"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/phadkeSharanMatrixComsec/mx-mediamtx/VirtualCICamera/commands"
	"github.com/phadkeSharanMatrixComsec/mx-mediamtx/VirtualCICamera/streaming"
)

// randomMAC generates a random MAC address string
func randomMAC() string {
	b := make([]byte, 4)
	// Set the first byte to a locally administered address (LAA)
	b[0] = 0x02
	for i := 1; i < 4; i++ {
		b[i] = byte(time.Now().UnixNano() >> (8 * i) % 0xFF)
	}
	return fmt.Sprintf("99:99:%02x:%02x:%02x:%02x", b[0], b[1], b[2], b[3])
}

func getSequentialMAC(n int) string {
	return fmt.Sprintf("19:99:99:99:99:%02x", n)
}

var currentDateTime string

func main() {
	// inputFile := flag.String("input", "videos/demo.h264", "Input H.264/H.265 file path")
	inputFile := flag.String("input", "videos/output_hevc.h265", "Input H.264/H.265 file path")
	// inputFile := flag.String("input", "/home/sharanphadke/Downloads/Codecs/h265/output_noB.hevc", "Input H.264/H.265 file path")

	cameraNumber := flag.Int("cameraNumber", 1, "Camera Number")
	// serverAddr := flag.String("server", "192.168.27.203:8151", "TCP server address")
	serverAddr := flag.String("server", "192.168.27.203:9151", "TCP server address")
	// serverAddr := flag.String("server", "127.0.0.1:9876", "TCP server address")
	fps := flag.Int("fps", 25, "Frames per second")
	codec := flag.String("codec", "h265", "Codec type: h264 or h265")
	loop := flag.Bool("loop", true, "Loop the video file")
	verbose := flag.Bool("verbose", false, "Verbose output")
	// mac := flag.String("mac", randomMAC(), "Camera MAC address")
	// mac := flag.String("mac", getSequentialMAC(*cameraNumber), "Camera MAC address")
	model := flag.String("model", "CIDR20FL60CW-S", "Camera model")
	productName := flag.String("product", "Matrix IP Camera", "Product name")
	flag.Parse()

	// mac := getSequentialMAC(*cameraNumber)
	mac := randomMAC() // Use a fixed MAC for simplicity, can be randomized or sequential
	mac = "99:99:02:16:0a:f8"
	if *inputFile == "" {
		log.Fatal("Please specify input file with -input flag")
	}

	log.Printf("Connected to server: %s", *serverAddr)

	// Send REG_LOG until login is successful
	var loginStatus int
	var did string
	var pollInterval int
	// var streamConn net.Conn
	var readyToReceiveCommandCh = make(chan bool, 10)
	var conn net.Conn
	sigs := make(chan os.Signal, 1)
	signal.Notify(sigs, os.Interrupt, syscall.SIGTERM)

	for {
		// Connect to server
		var err error
		conn, err = net.Dial("tcp", *serverAddr)
		if err != nil {
			log.Fatal("TCP connect error:", err)
		}
		// defer conn.Close()
		loginReq := commands.BuildLoginRequest(mac, *productName, *model)
		conn.Write(loginReq)
		log.Printf("loginReq: %q", loginReq)
		log.Println("Sent REG_LOG")

		// Wait for login response
		resp := make([]byte, 256)
		n, err := conn.Read(resp)
		if err != nil {
			log.Fatal("Error reading login response:", err)
		}
		log.Printf("Login response: %q", resp[:n])
		loginStatus, did, _, pollInterval = commands.ParseLoginResponse(resp[:n])
		if loginStatus == 0 {
			break
		}
		log.Printf("Login failed, status=%d. Retrying...", loginStatus)
		time.Sleep(6 * time.Second)
	}

	time.Sleep(5 * time.Second) // Wait for server to process login

	// resp := make([]byte, 256)

	// Send REQ_POLL
	// pollReq := buildPollRequest(did)
	// conn.Write(pollReq)
	// log.Println("Sent REQ_POLL")

	// // Wait for poll response
	// n, err := conn.Read(resp)
	// if err != nil {
	// 	log.Fatal("Error reading poll response:", err)
	// }
	// log.Printf("Poll response: %q", resp[:n])
	// status := parsePollResponse(resp[:n])

	// if status == 1 {
	// 	// Open new socket for ACK_DID
	// 	// ackConn, err := net.Dial("tcp", *serverAddr)
	// 	// if err != nil {
	// 	// 	log.Fatal("ACK_DID TCP connect error:", err)
	// 	// }
	// 	// ackDid := buildAckDid(did)
	// 	// ackConn.Write(ackDid)
	// 	// log.Println("Sent ACK_DID from new socket")
	// 	streamConn = ackDidAndGetStreamConn(conn, *serverAddr, did, &pollInterval)
	// }

	// Listen for commands
	// go listenForCommands(conn, did)
	// Start long polling and handle ACK_DID/stream on new connection when status=1
	// pollInterval := 5 // default

	// Continue long polling in background
	go longPoller(conn, did, &pollInterval, readyToReceiveCommandCh)

	// Wait for signal from longPoller before proceeding

	for range readyToReceiveCommandCh {
		// streamConn = ackDidAndGetStreamConn(*serverAddr, did, &pollInterval)

		commandConn := ackDidAndGetStreamConn(*serverAddr, did, &pollInterval)

		if commandConn == nil {
			log.Fatal("Failed to get command connection")
		}
		// defer commandConn.Close()
		waitForStreamAndServe(commandConn, did, *inputFile, *fps, *cameraNumber, *codec, *loop, *verbose, &pollInterval)
	}

	// streamConn = ackDidAndGetStreamConn(*serverAddr, did, &pollInterval)

	// // streamConn := ackDidAndGetStreamConn(conn, *serverAddr, did, &pollInterval)
	// if streamConn == nil {
	// 	log.Fatal("Failed to get streaming connection")
	// }
	// defer streamConn.Close()

	// // time.Sleep(1000 * time.Second) // Allow some time for polling to start
	// // Listen for commands and start streaming after SRT_LV_STRM on streamConn

	// waitForStreamAndServe(streamConn, did, *inputFile, *fps, *cameraNumber, *codec, *loop, *verbose, &pollInterval)

	<-sigs // Run for a long time to keep the program alive
	fmt.Println("Terminating gracefully...")
}

// Poll until status=1, then open new conn for ACK_DID and streaming

func ackDidAndGetStreamConn(serverAddr, did string, pollInterval *int) net.Conn {
	streamConn, err := net.Dial("tcp", serverAddr)
	if err != nil {
		log.Fatal("ACK_DID TCP connect error:", err)
	}
	ackDid := commands.BuildAckDid(did)
	streamConn.Write(ackDid)
	log.Println("Sent ACK_DID from new conn, ready for streaming")
	return streamConn
}

// Wait for SRT_LV_STRM command, then start streaming
func waitForStreamAndServe(conn net.Conn, did, inputFile string, fps, cameraNumber int, codec string, loop, verbose bool, pollInterval *int) {
	isStreaming := false
	stopLiveStreamCh := make(chan bool)
	// for {
	cmdBuf := make([]byte, 256)
	n, err := conn.Read(cmdBuf)
	if err != nil {
		log.Println("Error reading command:", err)
		return
		// continue
	}
	cmd := commands.ParseCommand(cmdBuf[:n])
	if cmd.Name == commands.SRT_LV_STRM {
		resp := commands.BuildCommandResponse(commands.SRT_LV_STRM, "0", "OK")
		conn.Write(resp)
		log.Println("Responded to SRT_LV_STRM")
		if !isStreaming {
			// streaming = true
			go streaming.StreamVideo(inputFile, fps, cameraNumber, codec, loop, verbose, conn, stopLiveStreamCh)
		}
	} else if cmd.Name == commands.STP_LV_STRM {
		resp := commands.BuildCommandResponse(commands.STP_LV_STRM, "0", "OK")
		conn.Write(resp)
		log.Println("Responded to STP_LV_STRM")
		// Optionally stop streaming (not implemented)
		if isStreaming {
			stopLiveStreamCh <- true
			log.Println("Stopping live stream")
			isStreaming = false
		}
	} else if cmd.Name == commands.GET_DATE_TIME {
		currentDateTime := time.Now().Format("02012006150405")
		resp := commands.BuildCommandResponse(commands.GET_DATE_TIME, "0", currentDateTime)
		conn.Write(resp)
		log.Println("Responded to GET_DATE_TIME with current time:", currentDateTime)
	} else if cmd.Name == commands.SET_DATE_TIME {
		currentDateTime := cmd.Args[0]
		resp := commands.BuildCommandResponse(commands.SET_DATE_TIME, "0", currentDateTime)
		conn.Write(resp)
		log.Println("Responded to SET_DATE_TIME with new time:", currentDateTime)
	} else {
		log.Printf("Unknown command: %s", cmd.Name)
	}
	// }
}

// Long polling loop
func longPoller(conn net.Conn, did string, pollInterval *int, startCommandChannel chan bool) {
	// var isReadyToReceiveCommand bool = false
	for {
		pollReq := commands.BuildPollRequest(did)
		conn.Write(pollReq)
		resp := make([]byte, 256)
		n, err := conn.Read(resp)
		if err != nil {
			log.Println("Long poll error:", err)
			return
		}
		status := commands.ParsePollResponse(resp[:n])

		// if status == 1 && !isReadyToReceiveCommand {
		if status > 0 {
			log.Println("Received status=", status, ", ready for streaming")
			for i := 0; i < status; i++ {
				startCommandChannel <- true // Signal that we are ready to receive commands
			}
			// isReadyToReceiveCommand = true
		}
		log.Printf("Long poll response: %q, status=%d", resp[:n], status)
		// Sleep for poll interval
		time.Sleep(time.Duration(*pollInterval) * time.Second)
	}
}
