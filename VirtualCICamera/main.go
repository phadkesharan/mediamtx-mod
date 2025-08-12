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
	return fmt.Sprintf("99:99:99:99:99:%02x", n)
}

var currentDateTime string

func main() {
	// inputFile := flag.String("input", "videos/demo.h264", "Input H.264/H.265 file path")
	inputFile := flag.String("input", "videos/demo_2MP_hevc_clock.h265", "Input H.264/H.265 file path")
	// inputFile := flag.String("input", "/home/sharanphadke/Downloads/Codecs/h265/output_noB.hevc", "Input H.264/H.265 file path")

	numCameras := flag.Int("numCameras", 50, "Number of virtual cameras to run")
	// serverAddr := flag.String("server", "192.168.27.203:8151", "TCP server address")
	// serverAddr := flag.String("server", "192.168.27.203:9151", "TCP server address")
	serverAddr := flag.String("server", "192.168.27.173:8151", "TCP server address")
	// serverAddr := flag.String("server", "127.0.0.1:9876", "TCP server address")
	fps := flag.Int("fps", 25, "Frames per second")
	codec := flag.String("codec", "h265", "Codec type: h264 or h265")
	loop := flag.Bool("loop", true, "Loop the video file")
	verbose := flag.Bool("verbose", false, "Verbose output")
	model := flag.String("model", "CIDR20FL60CW-S", "Camera model")
	productName := flag.String("product", "Matrix IP Camera", "Product name")
	flag.Parse()

	if *inputFile == "" {
		log.Fatal("Please specify input file with -input flag")
	}

	log.Printf("Starting %d virtual cameras connecting to server: %s", *numCameras, *serverAddr)

	// Parse NAL units and group into frames at startup
	var framesH264 [][]streaming.NALUnitH264
	var framesH265 [][]streaming.NALUnitH265

	framesH264, framesH265, err := streaming.ReadFileandParseNALUnits(inputFile, codec)
	if err != nil {
		log.Fatalf("Failed to read and parse NAL units: %v", err)
		return
	}

	// Setup signal handling
	sigs := make(chan os.Signal, 1)
	signal.Notify(sigs, os.Interrupt, syscall.SIGTERM)

	// Start each virtual camera in a separate goroutine
	for i := 1; i <= *numCameras; i++ {
		if *codec == "h264" {
			go runVirtualCamera(i, *inputFile, *serverAddr, *fps, *codec, *loop, *verbose, *model, *productName, framesH264, nil)
		} else {
			go runVirtualCamera(i, *inputFile, *serverAddr, *fps, *codec, *loop, *verbose, *model, *productName, nil, framesH265)
		}
		time.Sleep(100 * time.Millisecond)
	}

	log.Printf("All %d virtual cameras started", *numCameras)

	<-sigs // Wait for termination signal
	fmt.Println("Terminating gracefully...")
}

// runVirtualCamera runs a single virtual camera instance
func runVirtualCamera(cameraNumber int, inputFile, serverAddr string, fps int, codec string, loop, verbose bool, model, productName string, framesH264 [][]streaming.NALUnitH264, framesH265 [][]streaming.NALUnitH265) {
	mac := getSequentialMAC(cameraNumber)

	log.Printf("Camera %d: Starting with MAC %s", cameraNumber, mac)

	// Send REG_LOG until login is successful
	var loginStatus int
	var did string
	var pollInterval int
	var readyToReceiveCommandCh = make(chan bool, 10)
	var conn net.Conn

	for {
		// Connect to server
		var err error
		conn, err = net.Dial("tcp", serverAddr)
		if err != nil {
			log.Printf("Camera %d: TCP connect error: %v", cameraNumber, err)
			time.Sleep(5 * time.Second)
			continue
		}

		loginReq := commands.BuildLoginRequest(mac, productName, model)
		conn.Write(loginReq)
		log.Printf("Camera %d: loginReq: %q", cameraNumber, loginReq)
		log.Printf("Camera %d: Sent REG_LOG", cameraNumber)

		// Wait for login response
		resp := make([]byte, 256)
		n, err := conn.Read(resp)
		if err != nil {
			log.Printf("Camera %d: Error reading login response: %v", cameraNumber, err)
			conn.Close()
			time.Sleep(5 * time.Second)
			continue
		}
		log.Printf("Camera %d: Login response: %q", cameraNumber, resp[:n])
		loginStatus, did, _, pollInterval = commands.ParseLoginResponse(resp[:n])
		if loginStatus == 0 {
			break
		}
		log.Printf("Camera %d: Login failed, status=%d. Retrying...", cameraNumber, loginStatus)
		conn.Close()
		time.Sleep(6 * time.Second)
	}

	time.Sleep(5 * time.Second) // Wait for server to process login

	// Continue long polling in background
	go longPoller(conn, did, &pollInterval, readyToReceiveCommandCh)

	// Wait for signal from longPoller before proceeding
	for range readyToReceiveCommandCh {
		commandConn := ackDidAndGetStreamConn(serverAddr, did, &pollInterval)

		if commandConn == nil {
			log.Printf("Camera %d: Failed to get command connection", cameraNumber)
			continue
		}
		waitForStreamAndServe(commandConn, did, inputFile, fps, cameraNumber, codec, loop, verbose, &pollInterval, framesH264, framesH265)
	}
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
func waitForStreamAndServe(conn net.Conn, did, inputFile string, fps, cameraNumber int, codec string, loop, verbose bool, pollInterval *int, framesH264 [][]streaming.NALUnitH264, framesH265 [][]streaming.NALUnitH265) {
	isStreaming := false
	stopLiveStreamCh := make(chan bool)
	cmdBuf := make([]byte, 256)
	n, err := conn.Read(cmdBuf)
	if err != nil {
		log.Println("Error reading command:", err)
		return
	}
	cmd := commands.ParseCommand(cmdBuf[:n])
	if cmd.Name == commands.SRT_LV_STRM {
		resp := commands.BuildCommandResponse(commands.SRT_LV_STRM, "0", "OK")
		conn.Write(resp)
		log.Println("Responded to SRT_LV_STRM")
		if !isStreaming {
			go streaming.StreamVideoFromFrames(fps, cameraNumber, codec, loop, verbose, conn, stopLiveStreamCh, framesH264, framesH265)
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
	} else if cmd.Name == commands.INC_LV_AUD {
		resp := commands.BuildCommandResponse(commands.INC_LV_AUD, "0", "")
		conn.Write(resp)
		log.Println("Responded to INC_LV_AUD")
	} else if cmd.Name == commands.PLYBCK_SRCH_DAY {
		resp := commands.BuildCommandResponse(commands.PLYBCK_SRCH_DAY, "0", commands.GetMockTimeLines(), commands.GetMockTimeLines(), commands.GetMockTimeLines())
		conn.Write(resp)
		log.Println("Responded to PLYBCK_SRCH_DAY")
	} else {
		log.Printf("Unknown command: %s", cmd.Name)
	}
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
