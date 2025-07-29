package main

import (
	"bytes"
	"encoding/binary"
	"flag"
	"fmt"
	"io"
	"log"
	"net"
	"os"
	"strings"
	"time"
)

// CI Protocol constants
const (
	SOM = byte(1)
	EOM = byte(4)
	FSP = byte(30)
)

type MediaHeader struct {
	MagicCode          uint32   // 4 bytes - Protocol identifier
	HeaderVersion      uint8    // 1 byte - Header format version
	ProductType        uint8    // 1 byte - Product/device type
	MediaFrmLen        uint32   // 4 bytes - Media data length
	TimeStampSec       uint32   // 4 bytes - Timestamp seconds
	TimeStampMsec      uint16   // 2 bytes - Timestamp milliseconds
	Blank              uint8    // 1 byte - Reserved for future use
	StreamType         uint8    // 1 byte - Stream type identifier
	CodecType          uint8    // 1 byte - Video codec (H.264/H.265)
	FPS                uint8    // 1 byte - Frames per second
	FrmType            uint8    // 1 byte - Frame type (I/P/B)
	VidResolution      uint8    // 1 byte - Video resolution code
	VidFormat          uint8    // 1 byte - Video format
	ScanType           uint8    // 1 byte - Progressive/Interlaced
	PlayBackStatus     uint8    // 1 byte - Playback status
	VidLoss            uint8    // 1 byte - Video loss indicator
	AudSampleFrq       uint16   // 2 bytes - Audio sample frequency
	PlaybackSynNum     uint8    // 1 byte - Playback sync number
	ReserveByte        [4]uint8 // 4 bytes - Reserved                    |
	PreReserveMediaLen uint32   // 4 bytes - Pre-reserved media length   | Total 8 bytes reserved
	CameraSeqNo        uint16   // 2 bytes - Camera sequence number
	FrameHeaderSize    uint8    // 1 byte - Size of the frame header (40 bytes)
}

func main() {
	inputFile := flag.String("input", "videos/output.h265", "Input H.264/H.265 file path")
	cameraNumber := flag.Int("cameraNumber", 1, "Camera Number")
	serverAddr := flag.String("server", "127.0.0.1:9876", "TCP server address")
	fps := flag.Int("fps", 25, "Frames per second")
	codec := flag.String("codec", "h265", "Codec type: h264 or h265")
	loop := flag.Bool("loop", true, "Loop the video file")
	verbose := flag.Bool("verbose", false, "Verbose output")
	mac := flag.String("mac", "00:1b:09:0d:80:4c", "Camera MAC address")
	model := flag.String("model", "MIBR50FL40CWP", "Camera model")
	productName := flag.String("product", "Matrix IP Camera", "Product name")
	flag.Parse()

	if *inputFile == "" {
		log.Fatal("Please specify input file with -input flag")
	}

	// Connect to server
	conn, err := net.Dial("tcp", *serverAddr)
	if err != nil {
		log.Fatal("TCP connect error:", err)
	}
	defer conn.Close()

	log.Printf("Connected to server: %s", *serverAddr)

	// Send REG_LOG
	loginReq := buildLoginRequest(*mac, *productName, *model)
	conn.Write(loginReq)
	log.Println("Sent REG_LOG")

	// Wait for login response
	resp := make([]byte, 256)
	n, err := conn.Read(resp)
	if err != nil {
		log.Fatal("Error reading login response:", err)
	}
	log.Printf("Login response: %q", resp[:n])
	loginStatus, did := parseLoginResponse(resp[:n])
	if loginStatus != 0 {
		log.Fatalf("Login failed, status=%d", loginStatus)
	}

	time.Sleep(5 * time.Second) // Wait for server to process login

	// Send REQ_POLL
	pollReq := buildPollRequest(did)
	conn.Write(pollReq)
	log.Println("Sent REQ_POLL")

	// Wait for poll response
	n, err = conn.Read(resp)
	if err != nil {
		log.Fatal("Error reading poll response:", err)
	}
	log.Printf("Poll response: %q", resp[:n])
	status := parsePollResponse(resp[:n])
	if status == 1 {
		// Open new socket for ACK_POLL
		ackConn, err := net.Dial("tcp", *serverAddr)
		if err != nil {
			log.Fatal("ACK_POLL TCP connect error:", err)
		}
		ackDid := buildAckDid(did)
		ackConn.Write(ackDid)
		log.Println("Sent ACK_POLL from new socket")
	}

	// Listen for commands
	// go listenForCommands(conn, did)
	// Start long polling and handle ACK_DID/stream on new connection when status=1
	pollInterval := 5 // default
	streamConn := ackDidAndGetStreamConn(conn, *serverAddr, did, &pollInterval)
	if streamConn == nil {
		log.Fatal("Failed to get streaming connection")
	}
	defer streamConn.Close()

	// Listen for commands and start streaming after SRT_LV_STRM on streamConn
	waitForStreamAndServe(streamConn, did, *inputFile, *fps, *cameraNumber, *codec, *loop, *verbose, &pollInterval)

	// Continue long polling in background
	go longPoller(conn, did, &pollInterval)
}

// Poll until status=1, then open new conn for ACK_DID and streaming

func ackDidAndGetStreamConn(conn net.Conn, serverAddr, did string, pollInterval *int) net.Conn {
	for {
		streamConn, err := net.Dial("tcp", serverAddr)
		if err != nil {
			log.Fatal("ACK_DID TCP connect error:", err)
		}
		ackDid := buildAckDid(did)
		streamConn.Write(ackDid)
		log.Println("Sent ACK_DID from new conn, ready for streaming")
		conn.Close()
		return streamConn
	}
}

func buildLoginRequest(mac, product, model string) []byte {
	var buf bytes.Buffer
	buf.WriteByte(SOM)
	buf.WriteString("REG_LOG")
	buf.WriteByte(FSP)
	fields := []string{
		"001", "02", "13", "1", "1", "1", "1", "1", // login fields
		mac,
		product,
		model,
		"4", "1", "1", "1", "1", "1", "1", "1", // flags
		strings.Repeat("0", 34), // reserved
	}
	for _, f := range fields {
		buf.WriteString(f)
		buf.WriteByte(FSP)
	}
	buf.WriteByte(EOM)
	return buf.Bytes()
}

func parseLoginResponse(resp []byte) (int, string) {
	// Example: SOM ACK_LOG FSP LOGIN_STATUS FSP DID FSP ... EOM
	parts := bytes.Split(resp, []byte{FSP})
	if len(parts) < 3 {
		return -1, ""
	}
	status := string(parts[1])
	did := string(parts[2])
	var statusInt int
	fmt.Sscanf(status, "%d", &statusInt)
	return statusInt, did
}

func buildPollRequest(did string) []byte {
	var buf bytes.Buffer
	buf.WriteByte(SOM)
	buf.WriteString("REQ_POLL")
	buf.WriteByte(FSP)
	buf.WriteString(did)
	buf.WriteByte(FSP)
	buf.WriteByte(EOM)
	return buf.Bytes()
}

func parsePollResponse(resp []byte) int {
	// Example: SOM ACK_POLL FSP STATUS FSP EOM
	parts := bytes.Split(resp, []byte{FSP})
	if len(parts) < 2 {
		return -1
	}
	status := string(parts[1])
	var statusInt int
	fmt.Sscanf(status, "%d", &statusInt)
	return statusInt
}

func buildAckDid(did string) []byte {
	var buf bytes.Buffer
	buf.WriteByte(SOM)
	buf.WriteString("ACK_DID")
	buf.WriteByte(FSP)
	buf.WriteString(did)
	buf.WriteByte(FSP)
	buf.WriteByte(EOM)
	return buf.Bytes()
}

// Wait for SRT_LV_STRM command, then start streaming
func waitForStreamAndServe(conn net.Conn, did, inputFile string, fps, cameraNumber int, codec string, loop, verbose bool, pollInterval *int) {
	streaming := false
	for {
		cmdBuf := make([]byte, 256)
		n, err := conn.Read(cmdBuf)
		if err != nil {
			log.Println("Error reading command:", err)
			return
		}
		cmd := parseCommand(cmdBuf[:n])
		if cmd.Name == "SRT_LV_STRM" {
			resp := buildCommandResponse("SRT_LV_STRM", "0", "OK")
			conn.Write(resp)
			log.Println("Responded to SRT_LV_STRM")
			if !streaming {
				streaming = true
				go streamVideo(inputFile, fps, cameraNumber, codec, loop, verbose, conn)
			}
		} else if cmd.Name == "STP_LV_STRM" {
			resp := buildCommandResponse("STP_LV_STRM", "0", "OK")
			conn.Write(resp)
			log.Println("Responded to STP_LV_STRM")
			// Optionally stop streaming (not implemented)
		} else {
			log.Printf("Unknown command: %s", cmd.Name)
		}
	}
}

// Long polling loop
func longPoller(conn net.Conn, did string, pollInterval *int) {
	for {
		pollReq := buildPollRequest(did)
		conn.Write(pollReq)
		resp := make([]byte, 256)
		n, err := conn.Read(resp)
		if err != nil {
			log.Println("Long poll error:", err)
			return
		}
		status := parsePollResponse(resp[:n])
		log.Printf("Long poll response: %q, status=%d", resp[:n], status)
		// Sleep for poll interval
		time.Sleep(time.Duration(*pollInterval) * time.Second)
	}
}

type Command struct {
	Name string
	Args []string
}

func parseCommand(data []byte) Command {
	// Example: SOM SET_CMD FSP CMDNAME FSP CMD_VALUE1 FSP ... EOM
	parts := bytes.Split(data, []byte{FSP})
	if len(parts) < 2 {
		return Command{"", nil}
	}
	name := string(parts[1])
	var args []string
	for i := 2; i < len(parts)-1; i++ {
		args = append(args, string(parts[i]))
	}
	return Command{name, args}
}

func buildCommandResponse(cmdName, status, value string) []byte {
	var buf bytes.Buffer
	buf.WriteByte(SOM)
	buf.WriteString("RPL_CMD")
	buf.WriteByte(FSP)
	buf.WriteString(status)
	buf.WriteByte(FSP)
	buf.WriteString(value)
	buf.WriteByte(FSP)
	buf.WriteByte(EOM)
	return buf.Bytes()
}

func streamVideo(inputFile string, fps, cameraNumber int, codec string, loop, verbose bool, conn net.Conn) {
	file, err := os.Open(inputFile)
	if err != nil {
		log.Fatal("Error opening input file:", err)
	}
	defer file.Close()

	frameDuration := time.Duration(1000/fps) * time.Millisecond
	frameNum := 0

	for {
		if frameNum > 0 && loop {
			file.Seek(0, 0)
		}
		var nalUnitsH264 []NALUnitH264
		var nalUnitsH265 []NALUnitH265
		if codec == "h264" {
			nalUnitsH264, err = ParseNALUnitsH264(file)
		} else {
			nalUnitsH265, err = ParseNALUnitsH265(file)
		}
		if err != nil {
			if err == io.EOF {
				if loop {
					log.Println("End of file reached, looping...")
					continue
				} else {
					log.Println("End of file reached, stopping...")
					break
				}
			}
			log.Fatal("Error parsing NAL units:", err)
		}
		if codec == "H264" && len(nalUnitsH264) == 0 {
			if loop {
				continue
			} else {
				break
			}
		}
		if codec == "H265" && len(nalUnitsH265) == 0 {
			if loop {
				continue
			} else {
				break
			}
		}

		var framesH264 [][]NALUnitH264
		var framesH265 [][]NALUnitH265

		if codec == "h264" {
			framesH264 = GroupNALUnitsIntoFramesH264(nalUnitsH264)
			log.Printf("Parsed %d NAL units into %d frames", len(nalUnitsH264), len(framesH264))
		} else {
			framesH265 = GroupNALUnitsIntoFramesH265(nalUnitsH265)
			log.Printf("Parsed %d NAL units into %d frames", len(nalUnitsH265), len(framesH265))
		}
		startTime := time.Now()

		if codec == "h264" {
			for i, frame := range framesH264 {
				currentFrameNum := frameNum + i
				var frameType uint8
				frameType = DetermineFrameTypeH264(frame)
				var frameData bytes.Buffer
				for _, nal := range frame {
					frameData.Write(nal.Data)
				}
				frameTime := startTime.Add(time.Duration(currentFrameNum) * frameDuration)
				header := MediaHeader{
					MagicCode:          0x000001ff,
					HeaderVersion:      1,
					ProductType:        2,
					MediaFrmLen:        uint32(frameData.Len()) + 40,
					TimeStampSec:       uint32(frameTime.Unix()),
					TimeStampMsec:      uint16(frameTime.Nanosecond() / 1e6),
					Blank:              0xff, // Placeholder for blank field
					StreamType:         1,
					CodecType:          map[string]uint8{"h264": 2, "h265": 5}[codec],
					FPS:                uint8(fps),
					FrmType:            frameType,
					VidResolution:      5,
					VidFormat:          1,
					ScanType:           0,
					PlayBackStatus:     0,
					VidLoss:            0,
					AudSampleFrq:       48000,
					PlaybackSynNum:     0,
					ReserveByte:        [4]uint8{},
					PreReserveMediaLen: 0,
					CameraSeqNo:        uint16(cameraNumber),
					FrameHeaderSize:    40,
				}

				var packet bytes.Buffer
				binary.Write(&packet, binary.LittleEndian, header)
				packet.Write(frameData.Bytes())
				_, err := conn.Write(packet.Bytes())
				if err != nil {
					log.Fatal("Error sending frame:", err)
				}
				if verbose || frameType == 1 {
					frameTypeStr := map[uint8]string{1: "I-frame", 2: "P-frame", 3: "B-frame"}[frameType]
					log.Printf("Sent frame %d: %s, %d bytes, %d NAL units", currentFrameNum, frameTypeStr, frameData.Len(), len(frame))
				}
				time.Sleep(frameDuration)
			}
		}

		if codec == "h265" {
			for i, frame := range framesH265 {
				currentFrameNum := frameNum + i
				var frameType uint8
				frameType = DetermineFrameTypeH265(frame)
				var frameData bytes.Buffer
				for _, nal := range frame {
					frameData.Write(nal.Data)
				}
				frameTime := startTime.Add(time.Duration(currentFrameNum) * frameDuration)
				header := MediaHeader{
					MagicCode:          0x000001ff,
					HeaderVersion:      1,
					ProductType:        2,
					MediaFrmLen:        uint32(frameData.Len()) + 40,
					TimeStampSec:       uint32(frameTime.Unix()),
					TimeStampMsec:      uint16(frameTime.Nanosecond() / 1e6),
					Blank:              0xff, // Placeholder for blank field
					StreamType:         1,
					CodecType:          map[string]uint8{"h264": 2, "h265": 5}[codec],
					FPS:                uint8(fps),
					FrmType:            frameType,
					VidResolution:      5,
					VidFormat:          1,
					ScanType:           0,
					PlayBackStatus:     0,
					VidLoss:            0,
					AudSampleFrq:       48000,
					PlaybackSynNum:     0,
					ReserveByte:        [4]uint8{},
					PreReserveMediaLen: 0,
					CameraSeqNo:        uint16(cameraNumber),
					FrameHeaderSize:    40,
				}

				var packet bytes.Buffer
				binary.Write(&packet, binary.LittleEndian, header)
				packet.Write(frameData.Bytes())
				_, err := conn.Write(packet.Bytes())
				if err != nil {
					log.Fatal("Error sending frame:", err)
				}
				if verbose || frameType == 1 {
					frameTypeStr := map[uint8]string{1: "I-frame", 2: "P-frame", 3: "B-frame"}[frameType]
					log.Printf("Sent frame %d: %s, %d bytes, %d NAL units", currentFrameNum, frameTypeStr, frameData.Len(), len(frame))
				}
				time.Sleep(frameDuration)
			}
		}

		if codec == "h264" {
			frameNum += len(framesH264)
		} else if codec == "h265" {
			frameNum += len(framesH265)
		}
		if !loop {
			break
		}
	}
	log.Printf("Streaming completed. Total frames sent: %d", frameNum)
}
